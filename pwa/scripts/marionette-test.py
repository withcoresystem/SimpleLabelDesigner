#!/usr/bin/env python3
"""Minimal Firefox Marionette probe for the SLD PWA smoke-test pages.

Usage:
  python3 scripts/marionette-test.py [url] [port]

Firefox must be running with Marionette enabled, for example:
  firefox --headless --marionette --profile /tmp/sldff/profile

The script uses only the Python standard library.
"""

import json
import socket
import sys
import time


class Marionette:
    def __init__(self, host="127.0.0.1", port=2828, timeout=60):
        self.sock = socket.create_connection((host, port), timeout=timeout)
        self.sock.settimeout(timeout)
        self.handshake = self._read()
        self.next_id = 0

    def _read(self):
        length = b""
        while True:
            chunk = self.sock.recv(1)
            if not chunk:
                raise RuntimeError("Marionette connection closed")
            if chunk == b":":
                break
            length += chunk
        size = int(length)
        data = b""
        while len(data) < size:
            data += self.sock.recv(size - len(data))
        return json.loads(data.decode("utf-8"))

    def _send(self, message):
        data = json.dumps(message).encode("utf-8")
        self.sock.sendall(str(len(data)).encode("ascii") + b":" + data)

    def command(self, name, parameters=None):
        self.next_id += 1
        # Marionette protocol 3 uses array messages: [type, id, name, params].
        self._send([0, self.next_id, name, parameters or {}])
        while True:
            response = self._read()
            if not isinstance(response, list) or len(response) < 4:
                continue
            if response[1] != self.next_id:
                continue
            if response[2]:
                raise RuntimeError(f"{name}: {response[2]}")
            return response[3]

    def quit(self):
        try:
            self.command("WebDriver:DeleteSession")
        except Exception:
            pass
        try:
            self.sock.close()
        except Exception:
            pass


def value_of(result):
    if isinstance(result, dict) and "value" in result:
        return result["value"]
    return result


def main():
    url = sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:18080/test/pwa-ui.html?code=123456"
    port = int(sys.argv[2]) if len(sys.argv) > 2 else 2828
    client = Marionette(port=port)
    print("handshake:", client.handshake)
    try:
        client.command(
            "WebDriver:NewSession",
            {"acceptInsecureCerts": True, "strictFileInteractability": True},
        )
        client.command("WebDriver:Navigate", {"url": url})
        state = ""
        deadline = time.time() + 45
        while time.time() < deadline:
            state = value_of(
                client.command(
                    "WebDriver:ExecuteScript",
                    {"script": "return document.body?.dataset?.state || '';", "args": []},
                )
            )
            if state in ("done", "error"):
                break
            time.sleep(0.5)
        title = value_of(
            client.command(
                "WebDriver:ExecuteScript",
                {"script": "return document.title;", "args": []},
            )
        )
        output = value_of(
            client.command(
                "WebDriver:ExecuteScript",
                {"script": "return document.querySelector('#out')?.textContent || '';", "args": []},
            )
        )
        print("state:", state)
        print("title:", title)
        print(output)
        return 0 if state == "done" else 1
    finally:
        client.quit()


if __name__ == "__main__":
    raise SystemExit(main())
