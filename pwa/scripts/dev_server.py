#!/usr/bin/env python3
"""Local dev/test static server.

Serves the built PWA from `web/` at `/` and the browser test pages from
`test/` at `/test/`, matching the production root deployment layout.

Usage:
  dev_server.py [port] [--bind ADDRESS] [--cert PEM] [--key PEM]
"""

import argparse
import http.server
import os
import ssl
import urllib.parse

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WEB_ROOT = os.path.join(ROOT, "web")
TEST_ROOT = os.path.join(ROOT, "test")


class DevHandler(http.server.SimpleHTTPRequestHandler):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, directory=WEB_ROOT, **kwargs)

    def log_message(self, fmt, *args):
        super().log_message(fmt, *args)

    def translate_path(self, path):
        parsed = urllib.parse.urlparse(path)
        rel = urllib.parse.unquote(parsed.path)
        if rel == "/":
            rel = "/index.html"
        if rel.startswith("/test/"):
            base = TEST_ROOT
            rel = rel[len("/test/"):]
        else:
            base = WEB_ROOT
            rel = rel.lstrip("/")
        full = os.path.normpath(os.path.join(base, rel))
        if os.path.commonpath([base, full]) != base:
            return os.path.join(WEB_ROOT, "__missing__")
        return full

    def end_headers(self):
        path = urllib.parse.urlparse(self.path).path
        if path in ("/sw.js", "/index.html"):
            self.send_header("Cache-Control", "no-store")
        super().end_headers()


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("port", nargs="?", type=int, default=8080)
    parser.add_argument("--bind", default="127.0.0.1")
    parser.add_argument("--cert")
    parser.add_argument("--key")
    args = parser.parse_args()
    server = http.server.ThreadingHTTPServer((args.bind, args.port), DevHandler)
    scheme = "http"
    if args.cert:
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        context.load_cert_chain(args.cert, args.key or args.cert)
        server.socket = context.wrap_socket(server.socket, server_side=True)
        scheme = "https"
    host = "127.0.0.1" if args.bind in ("0.0.0.0", "::") else args.bind
    print(f"{scheme}://{host}:{args.port}/ (PWA root, /test/ pages)", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
