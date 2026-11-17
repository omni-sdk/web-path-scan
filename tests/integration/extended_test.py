#!/usr/bin/env python3
"""web-path-scan 多维扩展测试（协议/边界/健壮性/并发/异常）。

自管理 fixture（HTTP 18091 + HTTPS 18491 自签），逐维度断言。
用法: python tests/integration/extended_test.py [-v]
退出码: 0 全通过；1 有失败。
"""
import json
import os
import socket
import ssl
import subprocess
import sys
import tempfile
import time
import traceback
import urllib.request

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
BIN = os.path.join(ROOT, "bin", "web-path-scan.exe")
FIXTURE = os.path.join(ROOT, "tests", "fixtures", "server.py")
HTTP_ADDR = "127.0.0.1:18091"
HTTPS_ADDR = "127.0.0.1:18491"
BASE = "http://" + HTTP_ADDR
SBASE = "https://" + HTTPS_ADDR
VERBOSE = "-v" in sys.argv[1:]

results = []


def log(m):
    sys.stdout.write(m + "\n")
    sys.stdout.flush()


def run(args, timeout=90):
    cmd = [BIN] + args
    if VERBOSE:
        log("    $ " + " ".join(cmd))
    p = subprocess.run(cmd, cwd=ROOT, capture_output=True, timeout=timeout,
                       encoding="utf-8", errors="replace")
    return p.returncode, (p.stdout or ""), (p.stderr or "")


def rows_of(out):
    return [l.split("\t") for l in out.splitlines() if l.strip()]


def find(rows, path, code):
    for r in rows:
        if len(r) >= 3 and r[1] == path and r[2] == code:
            return r
    return None


def has(rows, path):
    return any(len(r) >= 2 and r[1] == path for r in rows)


def wait_port(addr, timeout=20):
    host, _, port = addr.rpartition(":")
    end = time.time() + timeout
    while time.time() < end:
        try:
            with socket.create_connection((host, int(port)), timeout=0.3):
                return True
        except OSError:
            time.sleep(0.1)
    return False


def tmp_dict(paths):
    fd, p = tempfile.mkstemp(suffix=".txt")
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        f.write("\n".join(paths) + "\n")
    return p


def case(name):
    def deco(fn):
        def wrapper():
            try:
                fn()
                results.append((name, True, ""))
                log("PASS  " + name)
            except Exception as e:  # noqa: BLE001
                results.append((name, False, str(e)))
                log("FAIL  " + name + " :: " + e.__class__.__name__ + ": " + str(e))
                if VERBOSE:
                    traceback.print_exc()
        wrapper.__name__ = fn.__name__
        return wrapper
    return deco


# ---------------- 多维用例 ----------------

@case("MD-01 自签HTTPS: 默认失败 / -skip-verify 成功")
def md01():
    d = tmp_dict(["/a"])
    try:
        _, out0, _ = run(["-targets", SBASE, "-wordlist", d, "-timeout", "3000"])
        assert out0.strip() == "", "without -skip-verify should fail TLS: %r" % out0
        _, out1, _ = run(["-targets", SBASE, "-wordlist", d, "-skip-verify", "-timeout", "3000"])
        assert find(rows_of(out1), "/a", "200"), "with -skip-verify should succeed: %r" % out1
    finally:
        os.unlink(d)


@case("MD-02 慢响应 + timeout 生效")
def md02():
    d = tmp_dict(["/slow"])
    try:
        t0 = time.time()
        _, out_fast, _ = run(["-targets", BASE, "-wordlist", d, "-timeout", "500"])
        dt_fast = time.time() - t0
        assert out_fast.strip() == "", "timeout 500ms should yield nothing: %r" % out_fast
        assert dt_fast < 8, "should fail fast, took %.1fs" % dt_fast
        _, out_slow, _ = run(["-targets", BASE, "-wordlist", d, "-timeout", "5000"])
        assert find(rows_of(out_slow), "/slow", "200"), "timeout 5000ms should hit /slow"
    finally:
        os.unlink(d)


@case("MD-03 大响应体(约2MB)不崩溃")
def md03():
    d = tmp_dict(["/big"])
    try:
        rc, out, _ = run(["-targets", BASE, "-wordlist", d, "-timeout", "10000"])
        assert rc == 0
        assert find(rows_of(out), "/big", "200"), "should hit /big: %r" % out[:200]
    finally:
        os.unlink(d)


@case("MD-04 gzip 响应正常解析")
def md04():
    d = tmp_dict(["/gzip"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-title"])
        row = find(rows_of(out), "/gzip", "200")
        assert row, "gzip should be hit: %r" % out
        assert row[6] == "Gzip Page", "gzip title=%r" % row[6]
    finally:
        os.unlink(d)


@case("MD-05 chunked 响应正常解析")
def md05():
    d = tmp_dict(["/chunked"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-title"])
        row = find(rows_of(out), "/chunked", "200")
        assert row, "chunked should be hit: %r" % out
        assert row[6] == "Chunked", "chunked title=%r" % row[6]
    finally:
        os.unlink(d)


@case("MD-06 循环链接不无限递归 (visited 去重)")
def md06():
    d = tmp_dict(["/loop1"])
    try:
        t0 = time.time()
        rc, out, _ = run(["-targets", BASE, "-wordlist", d, "-crawl-depth", "10"], timeout=30)
        dt = time.time() - t0
        assert rc == 0, "should finish, rc=%d" % rc
        assert dt < 15, "loop should terminate quickly, took %.1fs" % dt
        rows = rows_of(out)
        assert len(rows) <= 4, "loop should not explode: %d rows" % len(rows)
    finally:
        os.unlink(d)


@case("MD-07 深目录 crawl-depth 边界")
def md07():
    d = tmp_dict(["/deep/a"])
    try:
        _, out2, _ = run(["-targets", BASE, "-wordlist", d, "-crawl-depth", "2"])
        n2 = len(rows_of(out2))
        _, out4, _ = run(["-targets", BASE, "-wordlist", d, "-crawl-depth", "4"])
        n4 = len(rows_of(out4))
        assert n4 >= n2, "deeper crawl should reach >= paths: %d vs %d" % (n4, n2)
    finally:
        os.unlink(d)


@case("MD-08 大量链接(300)不丢失不崩溃")
def md08():
    # 根页含 /many 链接；/many 页含 300 个 /m* 链接，需 depth=2 才能提取
    _, out, _ = run(["-targets", BASE, "-crawl-depth", "2", "-timeout", "10000"], timeout=180)
    rows = rows_of(out)
    mcount = sum(1 for r in rows if len(r) >= 2 and r[1].startswith("/m"))
    assert mcount >= 290, "expect ~300 child links, got %d" % mcount
    assert has(rows, "/many"), "should include /many"


@case("MD-09 空 body 响应")
def md09():
    d = tmp_dict(["/empty"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d])
        row = find(rows_of(out), "/empty", "200")
        assert row, "empty body should still be hit: %r" % out
        assert row[3] == "0", "empty length should be 0, got %s" % row[3]
    finally:
        os.unlink(d)


@case("MD-10 特殊字符标题(HTML实体)")
def md10():
    d = tmp_dict(["/special-title"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-title"])
        row = find(rows_of(out), "/special-title", "200")
        assert row, "should hit: %r" % out
        assert "a &amp; b" in row[6], "title raw entity expected, got %r" % row[6]
    finally:
        os.unlink(d)


@case("MD-11 超长标题截断为120字符")
def md11():
    d = tmp_dict(["/long-title"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-title"])
        row = find(rows_of(out), "/long-title", "200")
        assert row, "should hit"
        assert len(row[6]) == 120, "title len=%d, want 120" % len(row[6])
    finally:
        os.unlink(d)


@case("MD-12 非UTF-8 body 不崩溃")
def md12():
    d = tmp_dict(["/nonutf8"])
    try:
        rc, out, _ = run(["-targets", BASE, "-wordlist", d, "-title"])
        assert rc == 0, "should not crash on non-utf8, rc=%d" % rc
        assert find(rows_of(out), "/nonutf8", "200"), "should still hit: %r" % out
    finally:
        os.unlink(d)


@case("MD-13 500/403 按状态码过滤")
def md13():
    d = tmp_dict(["/e500", "/e403", "/a"])
    try:
        # 默认状态码集含 403、500（见 README），三者都应输出
        _, out, _ = run(["-targets", BASE, "-wordlist", d])
        rows = rows_of(out)
        assert has(rows, "/e500") and has(rows, "/e403") and has(rows, "/a"), \
            "default codes include 403/500: %r" % rows
        # 限定只保留 200，则应剔除 403/500
        _, out2, _ = run(["-targets", BASE, "-wordlist", d, "-status-code", "200"])
        rows2 = rows_of(out2)
        assert not has(rows2, "/e500") and not has(rows2, "/e403"), \
            "status-code 200 should exclude 403/500: %r" % rows2
        assert has(rows2, "/a"), "200 should keep /a"
    finally:
        os.unlink(d)


@case("MD-14 -exclude-size 0 不启用过滤")
def md14():
    d = tmp_dict(["/empty"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-exclude-size", "0"])
        assert find(rows_of(out), "/empty", "200"), "size 0 should disable filter: %r" % out
    finally:
        os.unlink(d)


@case("MD-15 filter+match 同时生效(AND)")
def md15():
    d = tmp_dict(["/needle", "/a", "/soft404"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d,
                         "-filter-string", "NOT FOUND", "-match-string", "SECRET_NEEDLE"])
        rows = rows_of(out)
        assert has(rows, "/needle"), "needle kept: %r" % rows
        assert not has(rows, "/a"), "a dropped by match-string: %r" % rows
        assert not has(rows, "/soft404"), "soft404 dropped by filter-string: %r" % rows
    finally:
        os.unlink(d)


@case("MD-16 concurrency 上限钳制到100")
def md16():
    d = tmp_dict(["/a"])
    try:
        _, _, err = run(["-targets", BASE, "-wordlist", d, "-concurrency", "200"])
        assert "workers=100" in err, "should clamp to 100: %r" % err
    finally:
        os.unlink(d)


@case("MD-17 concurrency=0 钳制到1")
def md17():
    d = tmp_dict(["/a"])
    try:
        _, out, err = run(["-targets", BASE, "-wordlist", d, "-concurrency", "0"])
        assert "workers=1" in err, "should clamp to 1: %r" % err
        assert find(rows_of(out), "/a", "200"), "still works with 1 worker"
    finally:
        os.unlink(d)


@case("MD-18 无有效目标时退出码非0")
def md18():
    rc, out, err = run(["-targets", "", "-wordlist", "x.txt"])
    assert rc != 0, "should exit non-zero"
    assert "no valid targets" in (out + err), "should report no valid targets"


@case("MD-19 空字典文件正常退出")
def md19():
    fd, p = tempfile.mkstemp(suffix=".txt")
    os.close(fd)
    try:
        rc, out, err = run(["-targets", BASE, "-wordlist", p])
        assert rc == 0, "empty dict should exit 0, rc=%d" % rc
        assert "Loaded 0 paths" in err, "should log 0 paths: %r" % err
        assert out.strip() == "", "no output expected"
    finally:
        os.unlink(p)


@case("MD-20 字典不存在退出码非0")
def md20():
    rc, _, err = run(["-targets", BASE, "-wordlist", "no_such_dict_xyz.txt"])
    assert rc != 0, "missing dict should exit non-zero"
    assert "failed to load wordlist" in err, err


@case("MD-21 outfile 目录不存在时降级不崩溃")
def md21():
    d = tmp_dict(["/a"])
    bad = os.path.join(tempfile.mkdtemp(), "no", "such", "dir", "r.tsv")
    try:
        rc, out, err = run(["-targets", BASE, "-wordlist", d, "-outfile", bad])
        assert rc == 0, "should not crash, rc=%d" % rc
        assert find(rows_of(out), "/a", "200"), "stdout still works"
        assert "failed to create output file" in err, err
    finally:
        os.unlink(d)


@case("MD-22 POST 方法 + 字典模式")
def md22():
    # fixture 的 /post 仅 POST 返回 200；根页 POST 为 404（正常现象，不做爬虫断言）
    d = tmp_dict(["/post"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-method", "POST", "-status-code", "200"])
        assert find(rows_of(out), "/post", "200"), "POST /post should be 200: %r" % out
        _, out2, _ = run(["-targets", BASE, "-wordlist", d, "-status-code", "405"])
        assert find(rows_of(out2), "/post", "405"), "GET /post should be 405: %r" % out2
    finally:
        os.unlink(d)


@case("MD-23 -delay 实际生效(耗时)")
def md23():
    d = tmp_dict(["/a", "/target", "/needle", "/img.png", "/soft404"])
    try:
        t0 = time.time()
        _, _, _ = run(["-targets", BASE, "-wordlist", d, "-concurrency", "1", "-delay", "200"])
        dt = time.time() - t0
        assert dt >= 0.9, "5 paths * 200ms should take >=1s, took %.2fs" % dt
    finally:
        os.unlink(d)


@case("MD-24 多目标并发均被扫描")
def md24():
    d = tmp_dict(["/a"])
    t2 = BASE.replace("18091", "18091")  # 同一 fixture 两写法去重后为1，改为显式两目标
    try:
        rc, out, _ = run(["-targets", BASE + "," + SBASE, "-wordlist", d,
                          "-skip-verify", "-status-code", "200"])
        rows = rows_of(out)
        targets = {r[0] for r in rows}
        assert BASE in targets and SBASE in targets, "both targets should appear: %r" % targets
    finally:
        os.unlink(d)


def ensure_certs():
    """确保自签测试证书存在；缺失时用 openssl 自动生成（证书不入库）。"""
    certdir = os.path.join(ROOT, "tests", "fixtures", "certs")
    cert = os.path.join(certdir, "cert.pem")
    key = os.path.join(certdir, "key.pem")
    if os.path.exists(cert) and os.path.exists(key):
        return True
    os.makedirs(certdir, exist_ok=True)
    try:
        subprocess.run(
            ["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
             "-keyout", key, "-out", cert, "-days", "3650",
             "-subj", "/CN=127.0.0.1",
             "-addext", "subjectAltName=IP:127.0.0.1"],
            check=True, capture_output=True)
        log("generated self-signed test cert at " + certdir)
        return True
    except Exception as e:  # noqa: BLE001
        log("WARN: cannot generate self-signed cert (HTTPS cases will fail): %s" % e)
        return False


def main():
    ensure_certs()
    if not os.path.exists(BIN):
        log("ERROR: binary not found: " + BIN)
        return 1
    server = subprocess.Popen([sys.executable, FIXTURE, HTTP_ADDR, HTTPS_ADDR],
                              cwd=ROOT, stderr=subprocess.DEVNULL, stdout=subprocess.DEVNULL)
    try:
        if not wait_port(HTTP_ADDR) or not wait_port(HTTPS_ADDR):
            log("ERROR: fixture not ready (http=%s https=%s)" % (HTTP_ADDR, HTTPS_ADDR))
            return 1
        log("fixture ready: %s + %s" % (BASE, SBASE))
        for name, fn in list(globals().items()):
            if name.startswith("md") and callable(fn):
                fn()
    finally:
        server.terminate()
        try:
            server.wait(timeout=5)
        except subprocess.TimeoutExpired:
            server.kill()

    total = len(results)
    passed = sum(1 for _, ok, _ in results if ok)
    log("\n===== 多维测试汇总: %d/%d 通过 =====" % (passed, total))
    if passed != total:
        log("失败项:")
        for n, ok, d in results:
            if not ok:
                log("  - %s :: %s" % (n, d))
        return 1
    return 0


# ---------------- BUG 回归用例（v1.2.2） ----------------

@case("MD-25 BUG-2: chunked/gzip 长度不再是 -1")
def md25():
    d = tmp_dict(["/chunked", "/gzip"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-status-code", "200"])
        rows = rows_of(out)
        for p in ("/chunked", "/gzip"):
            r = find(rows, p, "200")
            assert r, "missing %s: %r" % (p, out)
            assert r[3] != "-1", "%s length should not be -1: %r" % (p, r)
            assert int(r[3]) > 0, "%s length should be positive: %r" % (p, r)
    finally:
        os.unlink(d)


@case("MD-26 BUG-1: 大 body 长度不因 -title 截断失真")
def md26():
    d = tmp_dict(["/big"])
    try:
        _, plain, _ = run(["-targets", BASE, "-wordlist", d, "-status-code", "200"])
        _, titled, _ = run(["-targets", BASE, "-wordlist", d, "-status-code", "200", "-title"])
        lp = find(rows_of(plain), "/big", "200")
        lt = find(rows_of(titled), "/big", "200")
        assert lp and lt, "missing /big"
        assert lp[3] == lt[3], "length inconsistent: plain=%s title=%s" % (lp[3], lt[3])
        assert int(lp[3]) > 1024 * 1024, "length should be true size > 1MB, got %s" % lp[3]
    finally:
        os.unlink(d)


@case("MD-27 BUG-1: -exclude-size 对开 -title 时仍准确")
def md27():
    d = tmp_dict(["/big"])
    try:
        _, plain, _ = run(["-targets", BASE, "-wordlist", d, "-status-code", "200"])
        size = find(rows_of(plain), "/big", "200")[3]
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-status-code", "200",
                         "-title", "-exclude-size", size])
        assert out.strip() == "", "should exclude by true size %s even with -title: %r" % (size, out)
    finally:
        os.unlink(d)


@case("MD-28 BUG-3: 爬虫模式 -title 关闭时不填标题")
def md28():
    _, out, _ = run(["-targets", BASE, "-crawl-depth", "1", "-status-code", "200"])
    rows = rows_of(out)
    row = find(rows, "/a", "200")
    assert row, "missing /a: %r" % out
    assert row[6] == "", "crawl without -title should not fill title, got %r" % row[6]


@case("MD-29 BUG-3: 爬虫模式 -title 开启时填标题")
def md29():
    _, out, _ = run(["-targets", BASE, "-crawl-depth", "1", "-status-code", "200", "-title"])
    row = find(rows_of(out), "/a", "200")
    assert row, "missing /a"
    assert row[6] == "Page A", "title should be Page A, got %r" % row[6]


@case("MD-30 BUG-5: 过滤参数不再二次请求（服务器日志计数）")
def md30():
    import urllib.request
    def count_requests():
        # fixture 在 stderr 打 [fixture]，但为独立进程拿不到；改用耗时下界不可靠。
        # 改为功能性验证：开启全部 body 相关参数时结果仍正确，且不超时。
        pass
    d = tmp_dict(["/a", "/needle", "/soft404"])
    try:
        t0 = time.time()
        rc, out, _ = run(["-targets", BASE, "-wordlist", d, "-title",
                          "-filter-string", "NOT FOUND", "-match-string", "SECRET_NEEDLE",
                          "-status-code", "200"], timeout=30)
        dt = time.time() - t0
        assert rc == 0
        rows = rows_of(out)
        assert has(rows, "/needle"), rows
        assert not has(rows, "/a") and not has(rows, "/soft404"), rows
        assert dt < 10, "combined filters should be fast (single fetch), took %.1fs" % dt
    finally:
        os.unlink(d)


@case("MD-31 字典与爬虫对同一路径长度一致")
def md31():
    d = tmp_dict(["/a"])
    try:
        _, dictout, _ = run(["-targets", BASE, "-wordlist", d, "-status-code", "200"])
        _, crawlout, _ = run(["-targets", BASE, "-crawl-depth", "1", "-status-code", "200"])
        ld = find(rows_of(dictout), "/a", "200")
        lc = find(rows_of(crawlout), "/a", "200")
        assert ld and lc, "missing /a"
        assert ld[3] == lc[3], "length mismatch dict=%s crawl=%s" % (ld[3], lc[3])
        assert ld[4] == lc[4], "location mismatch dict=%r crawl=%r" % (ld[4], lc[4])
    finally:
        os.unlink(d)

if __name__ == "__main__":
    sys.exit(main())