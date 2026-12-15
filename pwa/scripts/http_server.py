#!/usr/bin/env python3
"""Threaded HTTP(S) static server for local PWA/agent testing.

Usage:
  http_server.py [root] [port] [--bind ADDRESS] [--cert PEM] [--key PEM]

Default binding remains 127.0.0.1 for local development. Use
`--bind 0.0.0.0` only for a LAN demo. A certificate + key switch the server
to HTTPS, which is required for service worker/PWA installation on LAN IPs.
"""

import argparse
import functools
import http.server
import os
import ssl


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("root", nargs="?", default=".")
    parser.add_argument("port", nargs="?", type=int, default=8080)
    parser.add_argument("--bind", default="127.0.0.1")
    parser.add_argument("--cert")
    parser.add_argument("--key")
    args = parser.parse_args()

    root = os.path.abspath(args.root)
    handler = functools.partial(http.server.SimpleHTTPRequestHandler, directory=root)
    server = http.server.ThreadingHTTPServer((args.bind, args.port), handler)
    scheme = "http"
    if args.cert:
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        context.load_cert_chain(args.cert, args.key or args.cert)
        server.socket = context.wrap_socket(server.socket, server_side=True)
        scheme = "https"
    host = "127.0.0.1" if args.bind in ("0.0.0.0", "::") else args.bind
    print(f"{scheme}://{host}:{args.port}/ (bound {args.bind})", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
