#!/usr/bin/env python3
"""Small HTTPS static server for testing a hosted PWA against the loopback agent."""

import functools
import http.server
import os
import ssl
import sys

root = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else ".")
cert = sys.argv[2] if len(sys.argv) > 2 else ""
key = sys.argv[3] if len(sys.argv) > 3 else ""
port = int(sys.argv[4] if len(sys.argv) > 4 else "8443")

handler = functools.partial(http.server.SimpleHTTPRequestHandler, directory=root)
server = http.server.ThreadingHTTPServer(("127.0.0.1", port), handler)
context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
context.load_cert_chain(cert, key)
server.socket = context.wrap_socket(server.socket, server_side=True)
print(f"https://127.0.0.1:{port}/", flush=True)
server.serve_forever()
