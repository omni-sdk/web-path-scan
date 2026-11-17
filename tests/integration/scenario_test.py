#!/usr/bin/env python3
"""web-path-scan 多场景端到端测试脚本（纯 Python，标准库）。

自管理 Python fixture 服务器与被测二进制，逐场景断言，输出通过/失败汇总。
用法:
    python tests/integration/scenario_test.py
    python tests/integration/scenario_test.py -v          # 打印每条命令
退出码: 0 全部通过；1 有失败。
"""
import json
import os
import socket
import subprocess
import sys
import tempfile
import time
import traceback

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
BIN = os.path.join(ROOT, "bin", "web-path-scan.exe")
FIXTURE = os.path.join(ROOT, "tests", "fixtures", "server.py")
ADDR = "127.0.0.1:18081"
BASE = "http://" + ADDR
VERBOSE = "-v" in sys.argv[1:]

results = []  # (name, ok, detail)


def log(msg):
    sys.stdout.write(msg + "\n")
    sys.stdout.flush()


def run(args, timeout=60):
    cmd = [BIN] + args
    if VERBOSE:
        log("    $ " + " ".join(cmd))
    p = subprocess.run(cmd, cwd=ROOT, capture_output=True, timeout=timeout,
                       encoding="utf-8", errors="replace")
    return p.returncode, (p.stdout or ""), (p.stderr or "")


def rows_of(stdout):
    rows = []
    for line in stdout.splitlines():
        if not line.strip():
            continue
        rows.append(line.split("\t"))
    return rows


def find(rows, path, code):
    for r in rows:
        if len(r) >= 3 and r[1] == path and r[2] == code:
            return r
    return None


def has(rows, path):
    return any(len(r) >= 2 and r[1] == path for r in rows)


def wait_port(addr, timeout=20):
    host, _, port = addr.rpartition(":")
    deadline = time.time() + timeout
    while time.time() < deadline:
        try:
            with socket.create_connection((host, int(port)), timeout=0.3):
                return True
        except OSError:
            time.sleep(0.1)
    return False


def case(name):
    def deco(fn):
        def wrapper(*a, **k):
            try:
                fn(*a, **k)
                results.append((name, True, ""))
                log("PASS  " + name)
            except Exception as e:  # noqa: BLE001
                detail = str(e)
                results.append((name, False, detail))
                log("FAIL  " + name + " :: " + detail)
                if VERBOSE:
                    traceback.print_exc()
        wrapper.__name__ = fn.__name__
        return wrapper
    return deco


def tmp_dict(paths):
    fd, p = tempfile.mkstemp(suffix=".txt")
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        f.write("\n".join(paths) + "\n")
    return p


# ---------------- 场景 ----------------

@case("SC-01 帮助输出含全部参数")
def sc01():
    rc, out, err = run(["-h"])
    text = out + err
    for flag in ["-targets", "-file", "-wordlist", "-method", "-ua", "-skip-verify",
                 "-status-code", "-timeout", "-concurrency", "-delay", "-outfile",
                 "-crawl-depth", "-verbose", "-exclude-size", "-filter-string",
                 "-match-string", "-title", "-format", "-follow-redirect"]:
        assert flag in text, "missing " + flag
    assert rc == 0


@case("SC-02 字典模式 tsv 7 列")
def sc02():
    d = tmp_dict(["/a", "/target"])
    try:
        rc, out, _ = run(["-targets", BASE, "-wordlist", d, "-concurrency", "4"])
        assert rc == 0
        rows = rows_of(out)
        assert len(rows) == 2, "rows=%d %r" % (len(rows), out)
        assert all(len(r) == 7 for r in rows), "not 7 cols: %r" % rows
        assert find(rows, "/a", "200") and find(rows, "/target", "200")
    finally:
        os.unlink(d)


@case("SC-03 状态码默认过滤与显式放行")
def sc03():
    d = tmp_dict(["/nope"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d])
        assert out.strip() == "", "404 should be filtered: %r" % out
        _, out2, _ = run(["-targets", BASE, "-wordlist", d, "-status-code", "404"])
        assert find(rows_of(out2), "/nope", "404"), out2
    finally:
        os.unlink(d)


@case("SC-04 爬虫模式 depth=1 默认不跟随 302")
def sc04():
    _, out, _ = run(["-targets", BASE, "-crawl-depth", "1"])
    rows = rows_of(out)
    for p in ["/", "/a", "/redir", "/soft404", "/needle", "/img.png"]:
        assert has(rows, p), "crawl missing " + p
    assert not has(rows, "/target"), "302 should not be followed by default"


@case("SC-05 -follow-redirect 深入 302 目标")
def sc05():
    _, out, _ = run(["-targets", BASE, "-crawl-depth", "2", "-follow-redirect"])
    assert has(rows_of(out), "/target"), out


@case("SC-06 -title 填充标题列")
def sc06():
    d = tmp_dict(["/a"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-title"])
        row = find(rows_of(out), "/a", "200")
        assert row and row[6] == "Page A", "title=%r" % (row,)
    finally:
        os.unlink(d)


@case("SC-07 json 格式合法且字段正确")
def sc07():
    d = tmp_dict(["/a"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-format", "json", "-title"])
        line = out.strip()
        obj = json.loads(line)
        assert obj["path"] == "/a" and obj["status_code"] == 200 and obj["title"] == "Page A", obj
    finally:
        os.unlink(d)


@case("SC-08 csv 格式 7 字段")
def sc08():
    d = tmp_dict(["/a"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-format", "csv", "-title"])
        parts = out.strip().split(",")
        assert len(parts) == 7, parts
        assert parts[1] == "/a" and parts[2] == "200" and parts[6] == "Page A", parts
    finally:
        os.unlink(d)


@case("SC-09 -exclude-size 剔除软404")
def sc09():
    d = tmp_dict(["/soft404"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d])
        row = find(rows_of(out), "/soft404", "200")
        assert row, "baseline missing: %r" % out
        size = row[3]
        assert size not in ("", "0"), row
        _, out2, _ = run(["-targets", BASE, "-wordlist", d, "-exclude-size", size])
        assert out2.strip() == "", "should be excluded: %r" % out2
    finally:
        os.unlink(d)


@case("SC-10 -filter-string 关键字排除")
def sc10():
    d = tmp_dict(["/soft404", "/a"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-filter-string", "NOT FOUND"])
        rows = rows_of(out)
        assert not has(rows, "/soft404") and has(rows, "/a"), rows
    finally:
        os.unlink(d)


@case("SC-11 -match-string 关键字保留")
def sc11():
    d = tmp_dict(["/needle", "/a"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-match-string", "SECRET_NEEDLE"])
        rows = rows_of(out)
        assert has(rows, "/needle") and not has(rows, "/a"), rows
    finally:
        os.unlink(d)


@case("SC-12 -verbose 开关 DEBUG")
def sc12():
    d = tmp_dict(["/a"])
    try:
        _, _, err0 = run(["-targets", BASE, "-wordlist", d])
        assert "[DEBUG]" not in err0, "DEBUG should be off by default"
        _, _, err1 = run(["-targets", BASE, "-wordlist", d, "-verbose"])
        assert "[DEBUG]" in err1, "DEBUG should appear: %r" % err1
    finally:
        os.unlink(d)


@case("SC-13 -outfile 与 stdout 一致")
def sc13():
    d = tmp_dict(["/a", "/target"])
    outfile = os.path.join(tempfile.mkdtemp(), "r.tsv")
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-outfile", outfile])
        with open(outfile, encoding="utf-8") as f:
            saved = f.read()
        assert saved.strip() == out.strip(), "mismatch\nstdout=%r\nfile=%r" % (out, saved)
    finally:
        os.unlink(d)


@case("SC-14 -concurrency 回显 workers")
def sc14():
    d = tmp_dict(["/a"])
    try:
        _, _, err = run(["-targets", BASE, "-wordlist", d, "-concurrency", "7"])
        assert "workers=7" in err, err
    finally:
        os.unlink(d)


@case("SC-15 -timeout 对不可达目标快速失败")
def sc15():
    d = tmp_dict(["/a"])
    try:
        t0 = time.time()
        _, out, _ = run(["-targets", "http://10.255.255.1:9", "-wordlist", d, "-timeout", "300"], timeout=30)
        dt = time.time() - t0
        assert out.strip() == "", out
        assert dt < 20, "too slow: %.1fs" % dt
    finally:
        os.unlink(d)


@case("SC-16 -ua 真实送达服务端")
def sc16():
    d = tmp_dict(["/headers"])
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d, "-ua", "MyTestUA/9.9",
                         "-match-string", "MyTestUA/9.9"])
        assert has(rows_of(out), "/headers"), "UA not received: %r" % out
        _, out2, _ = run(["-targets", BASE, "-wordlist", d, "-match-string", "MyTestUA/9.9"])
        assert out2.strip() == "", "without -ua should be empty: %r" % out2
    finally:
        os.unlink(d)


@case("SC-17 -method POST 生效")
def sc17():
    d = tmp_dict(["/post"])
    try:
        _, g, _ = run(["-targets", BASE, "-wordlist", d, "-status-code", "405"])
        assert find(rows_of(g), "/post", "405"), g
        _, p, _ = run(["-targets", BASE, "-wordlist", d, "-method", "POST", "-status-code", "200"])
        assert find(rows_of(p), "/post", "200"), p
    finally:
        os.unlink(d)


@case("SC-18 多目标与 -file 去重")
def sc18():
    d = tmp_dict(["/a"])
    tf = os.path.join(tempfile.mkdtemp(), "t.txt")
    with open(tf, "w", encoding="utf-8") as f:
        f.write(BASE + "\n" + BASE.replace("http://", "", 1) + "\n")
    try:
        _, out, _ = run(["-targets", BASE, "-file", tf, "-wordlist", d])
        rows = rows_of(out)
        assert len(rows) == 1, "dedup failed: %r" % rows
    finally:
        os.unlink(d)


@case("SC-19 字典注释与无斜杠自动补全")
def sc19():
    fd, d = tempfile.mkstemp(suffix=".txt")
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        f.write("# comment\n\na\n")
    try:
        _, out, _ = run(["-targets", BASE, "-wordlist", d])
        rows = rows_of(out)
        assert has(rows, "/a"), "/a should be auto-prefixed: %r" % rows
        assert len(rows) == 1, rows
    finally:
        os.unlink(d)


@case("SC-20 组合场景: json+title+filter+concurrency+verbose")
def sc20():
    d = tmp_dict(["/a", "/soft404", "/needle"])
    try:
        _, out, err = run(["-targets", BASE, "-wordlist", d,
                           "-format", "json", "-title",
                           "-filter-string", "NOT FOUND",
                           "-concurrency", "3", "-verbose"])
        lines = [l for l in out.splitlines() if l.strip()]
        objs = [json.loads(l) for l in lines]
        paths = {o["path"] for o in objs}
        assert "/soft404" not in paths, paths
        assert "/a" in paths and "/needle" in paths, paths
        assert "workers=3" in err and "[DEBUG]" in err
    finally:
        os.unlink(d)


def main():
    if not os.path.exists(BIN):
        log("ERROR: binary not found: " + BIN + "\n  run: go build -o bin/web-path-scan.exe ./cmd/web-path-scan")
        return 1
    server = subprocess.Popen([sys.executable, FIXTURE, ADDR],
                              cwd=ROOT, stderr=subprocess.DEVNULL)
    try:
        if not wait_port(ADDR):
            log("ERROR: fixture server not ready on " + ADDR)
            return 1
        log("fixture ready on " + BASE)
        for name, fn in list(globals().items()):
            if name.startswith("sc") and callable(fn):
                fn()
    finally:
        server.terminate()
        try:
            server.wait(timeout=5)
        except subprocess.TimeoutExpired:
            server.kill()

    total = len(results)
    passed = sum(1 for _, ok, _ in results if ok)
    log("\n===== 汇总: %d/%d 通过 =====" % (passed, total))
    if passed != total:
        log("失败项:")
        for n, ok, d in results:
            if not ok:
                log("  - %s :: %s" % (n, d))
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())