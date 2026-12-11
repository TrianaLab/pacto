"""The service's HTTP API: replace the handlers with its own.

DATABASE_URL names the database the postgresql offering provisions.
"""
import os
from http.server import BaseHTTPRequestHandler, HTTPServer


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/healthz":
            self.send_error(404)
            return
        self.send_response(200 if os.environ.get("DATABASE_URL") else 503)
        self.end_headers()


if __name__ == "__main__":
    HTTPServer(("", 8080), Handler).serve_forever()
