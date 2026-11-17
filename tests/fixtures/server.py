#!/usr/bin/env python3
"""集成测试用本地 HTTP/HTTPS fixture 服务器（纯 Python，无需编译，避免杀软误报）。

用法:
    python server.py [http_addr] [https_addr]
    默认 http=127.0.0.1:18080  https=127.0.0.1:18443（需 certs/cert.pem + certs/key.pem）
"""
import gzip
import json
import os
import ssl
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HERE = os.path.dirname(os.path.abspath(__file__))


class QuietServer(ThreadingHTTPServer):
    daemon_threads = True
    allow_reuse_address = True

    def handle_error(self, request, client_address):
        exc = sys.exc_info()[1]
        if isinstance(exc, (ConnectionResetError, BrokenPipeError, ssl.SSLError)):
            return
        super().handle_error(request, client_address)


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def _send(self, code, body=b"", ctype="text/html; charset=utf-8", extra=None):
        if isinstance(body, str):
            body = body.encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        if extra:
            for k, v in extra.items():
                self.send_header(k, v)
        self.end_headers()
        if body:
            self.wfile.write(body)

    def _html(self, body):
        self._send(200, body)

    def _page(self, title, body_extra=""):
        return "<html><title>%s</title>%s</html>" % (title, body_extra)

    # ---------- 路由 ----------
    def do_GET(self):
        p = self.path.split("?")[0]

        if p == "/":
            self._html("""<html><title>Root Page</title>
<a href="/a">A</a>
<a href="/redir">R</a>
<a href="/soft404">S</a>
<a href="/needle">N</a>
<a href="/many">M</a>
<img src="/img.png">
<a href="#frag">skip</a>
<a href="javascript:void(0)">skip</a>
</html>""")
        elif p == "/a":
            self._html(self._page("Page A", "body-a"))
        elif p == "/redir":
            self._send(302, b"", extra={"Location": "/target"})
        elif p == "/target":
            self._html(self._page("Target Page", "body-target"))
        elif p == "/soft404":
            self._html("NOT FOUND PAGE")
        elif p == "/needle":
            self._html(self._page("Needle", "SECRET_NEEDLE"))
        elif p == "/headers":
            self._send(200, '{"ua":%s}' % json.dumps(self.headers.get("User-Agent", "")),
                       ctype="application/json")
        elif p == "/post":
            self._send(405, b"", extra={"Allow": "POST"})
        elif p == "/img.png":
            self._send(200, b"\x89PNG\r\n\x1a\n", ctype="image/png")

        # ---- 多维扩展端点 ----
        elif p == "/slow":
            time.sleep(2.0)
            self._html(self._page("Slow Page", "slow"))
        elif p == "/big":
            filler = "x" * 1024
            self._html(self._page("Big Page", filler * 2048))  # ~2MB
        elif p == "/gzip":
            raw = self._page("Gzip Page", "gzip-body-" * 200).encode("utf-8")
            gz = gzip.compress(raw)
            self._send(200, gz, extra={"Content-Encoding": "gzip"})
        elif p == "/chunked":
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Transfer-Encoding", "chunked")
            self.end_headers()
            for part in [b"<html><title>Chunked</title>", b"body-", b"chunked</html>"]:
                self.wfile.write(("%x\r\n" % len(part)).encode() + part + b"\r\n")
            self.wfile.write(b"0\r\n\r\n")
        elif p == "/loop1":
            self._html('<html><title>Loop1</title><a href="/loop2">2</a></html>')
        elif p == "/loop2":
            self._html('<html><title>Loop2</title><a href="/loop1">1</a></html>')
        elif p == "/empty":
            self._send(200, b"")
        elif p == "/special-title":
            self._html("<html><title>a &amp; b &lt;x&gt; \"q\" 中文</title>ok</html>")
        elif p == "/long-title":
            self._html("<html><title>" + "L" * 300 + "</title>ok</html>")
        elif p == "/nonutf8":
            body = b"<html><title>\xff\xfe bad</title>ok</html>"
            self._send(200, body, ctype="text/html; charset=iso-8859-1")
        elif p.startswith("/deep/"):
            depth = p.count("/")
            self._html('<html><title>Deep%d</title><a href="%snext">n</a></html>'
                       % (depth, p.rstrip("/") + "/"))
        elif p == "/many":
            links = "".join('<a href="/m%d">m</a>' % i for i in range(300))
            self._html("<html><title>Many</title>%s</html>" % links)
        elif p.startswith("/m"):
            self._html(self._page(p, "many-child"))
        elif p == "/e500":
            self._send(500, b"server error", ctype="text/plain")
        elif p == "/e403":
            self._send(403, b"forbidden", ctype="text/plain")
        else:
            self._send(404, b"not found", ctype="text/plain")

    def do_POST(self):
        p = self.path.split("?")[0]
        length = int(self.headers.get("Content-Length") or 0)
        if length:
            self.rfile.read(length)
        if p == "/post":
            self._html(self._page("Posted", "ok"))
        else:
            self._send(404, b"not found", ctype="text/plain")

    def do_HEAD(self):
        p = self.path.split("?")[0]
        if p == "/a":
            self._send(200, b"")
        else:
            self._send(404, b"")

    def log_message(self, fmt, *args):
        sys.stderr.write("[fixture] " + (fmt % args) + "\n")


def serve(addr, use_tls):
    host, _, port = addr.rpartition(":")
    host = host or "127.0.0.1"
    srv = QuietServer((host, int(port)), Handler)
    if use_tls:
        ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        ctx.load_cert_chain(os.path.join(HERE, "certs", "cert.pem"),
                            os.path.join(HERE, "certs", "key.pem"))
        srv.socket = ctx.wrap_socket(srv.socket, server_side=True)
    sys.stderr.write("fixture %s listening on %s\n" % ("https" if use_tls else "http", addr))
    sys.stderr.flush()
    srv.serve_forever()


def main():
    http_addr = sys.argv[1] if len(sys.argv) > 1 else "127.0.0.1:18080"
    https_addr = sys.argv[2] if len(sys.argv) > 2 else "127.0.0.1:18443"
    threads = [threading.Thread(target=serve, args=(http_addr, False), daemon=True)]
    cert = os.path.join(HERE, "certs", "cert.pem")
    if os.path.exists(cert):
        threads.append(threading.Thread(target=serve, args=(https_addr, True), daemon=True))
    for t in threads:
        t.start()
    try:
        while True:
            time.sleep(1)
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    main()