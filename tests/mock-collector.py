#!/usr/bin/env python3
"""mock-collector.py — an OTLP/HTTP server for the tests. It listens on 127.0.0.1 only.

  python3 -B tests/mock-collector.py <folder> [<port>]

It writes its port to <folder>/port once it listens (port 0 or none: the system picks one).
For each request, in this order, it:
  1. reads <folder>/answer, which holds "<status> [<delay ms>]" (default "200 0");
  2. appends one JSON line to <folder>/requests.jsonl and flushes it: the method, the path,
     the headers (names in small letters), the length of the raw body, whether the raw body
     is JSON as it is, the body decoded (gunzipped when Content-Encoding is gzip) as text
     and as parsed JSON, and the status it will answer;
  3. sleeps the delay;
  4. answers with the status and a body of "{}" (a 3xx points to /elsewhere; a GET, which only
     a client that followed a redirect sends, is always answered 200).
So a request is in the log while its answer is held back, and a request answered 503 is in
the log too. A client that gave up during the delay is ignored.
"""
import gzip
import json
import os
import socketserver
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

FOLDER = sys.argv[1]
PORT = int(sys.argv[2]) if len(sys.argv) > 2 else 0
LOG = threading.Lock()


def read_answer():
    try:
        with open(os.path.join(FOLDER, "answer"), encoding="utf-8") as handle:
            parts = handle.read().split()
        status = int(parts[0])
        delay = int(parts[1]) if len(parts) > 1 else 0
        return status, delay
    except (OSError, ValueError, IndexError):
        return 200, 0


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_POST(self):
        self.handle_request()

    def do_GET(self):
        self.handle_request()

    def handle_request(self):
        length = int(self.headers.get("Content-Length") or 0)
        raw = self.rfile.read(length) if length else b""
        status, delay = read_answer()
        if self.command == "GET":
            # Only a client that followed a redirect asks with GET: it gets a plain 200.
            status, delay = 200, 0
        text, parsed, raw_json = "", None, False
        try:
            json.loads(raw.decode("utf-8"))
            raw_json = True
        except ValueError:
            pass
        try:
            data = raw
            if self.headers.get("Content-Encoding", "").lower() == "gzip":
                data = gzip.decompress(raw)
            text = data.decode("utf-8")
            parsed = json.loads(text)
        except (OSError, EOFError, ValueError):
            pass
        entry = {
            "method": self.command,
            "path": self.path,
            "headers": {name.lower(): value for name, value in self.headers.items()},
            "length": length,
            "raw_is_json": raw_json,
            "text": text,
            "body": parsed,
            "status": status,
        }
        with LOG:
            with open(os.path.join(FOLDER, "requests.jsonl"), "a", encoding="utf-8") as handle:
                handle.write(json.dumps(entry) + "\n")
                handle.flush()
        if delay:
            time.sleep(delay / 1000.0)
        try:
            body = b"{}"
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            if 300 <= status < 400:
                self.send_header("Location", "/elsewhere")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
        except (BrokenPipeError, ConnectionResetError):
            pass


class Server(ThreadingHTTPServer):
    allow_reuse_address = True
    daemon_threads = True

    def server_bind(self):
        # Not HTTPServer.server_bind: it asks a resolver for the name of the address, which takes
        # half a minute on some machines, and the port is not written until it has the answer.
        socketserver.TCPServer.server_bind(self)
        self.server_name, self.server_port = self.server_address[:2]

    def handle_error(self, request, client_address):
        pass


def main():
    os.makedirs(FOLDER, exist_ok=True)
    server = Server(("127.0.0.1", PORT), Handler)
    tmp = os.path.join(FOLDER, "port.tmp")
    with open(tmp, "w", encoding="utf-8") as handle:
        handle.write(str(server.server_address[1]))
    os.replace(tmp, os.path.join(FOLDER, "port"))
    server.serve_forever()


if __name__ == "__main__":
    main()
