"""Static file server for the browser suite: `python3 e2e/serve.py PORT DIR`.

`python3 -m http.server` listens with a backlog of 5 (socketserver's default
request_queue_size). Every Playwright worker opens a fresh browser at once, each
asking for the page's scripts in parallel, so the accept queue overflows; macOS
answers the overflow with a reset, Linux by dropping the SYN until a retry. A
reset module script leaves the app unmounted: the page shows only the demo strip
and the test times out waiting for a heading that will never render. A real
backlog is the whole fix.
"""
import functools
import gzip
import http.server
import io
import os
import sys
import threading


class Server(http.server.ThreadingHTTPServer):
    request_queue_size = 1024  # the kernel clamps this to its own ceiling (somaxconn)


class Handler(http.server.SimpleHTTPRequestHandler):
    """Serves app.wasm gzipped to a client that accepts it, as the docs host does, so
    the story's timing budget (e2e/story-timing.spec.ts) downloads what a visitor
    downloads. Compressed once per file version and kept in memory."""

    cache = {}
    lock = threading.Lock()

    def send_head(self):
        path = self.translate_path(self.path)
        if not path.endswith(".wasm") or "gzip" not in self.headers.get("Accept-Encoding", "") or not os.path.isfile(path):
            return super().send_head()
        key = (path, os.stat(path).st_mtime_ns)
        with self.lock:
            if key not in self.cache:
                with open(path, "rb") as f:
                    self.cache[key] = gzip.compress(f.read(), compresslevel=6)
            body = self.cache[key]
        self.send_response(200)
        self.send_header("Content-Type", "application/wasm")
        self.send_header("Content-Encoding", "gzip")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        return io.BytesIO(body)


port, directory = int(sys.argv[1]), sys.argv[2]
handler = functools.partial(Handler, directory=directory)
with Server(("127.0.0.1", port), handler) as httpd:
    httpd.serve_forever()
