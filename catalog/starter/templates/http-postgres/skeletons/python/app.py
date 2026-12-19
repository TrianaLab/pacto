"""The service's HTTP API: replace the items handlers with its own.

Pacto wires the database the postgresql offering provisions for the
configuration database into DATABASE_URI (and DATABASE_HOST, DATABASE_PORT,
DATABASE_DBNAME, DATABASE_USER and DATABASE_PASSWORD).

    GET /healthz     200 when the database answers, 503 otherwise
    PUT /items/{id}  stores the request body as item id
    GET /items/{id}  answers item id, 404 when there is none
"""
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import psycopg

# The table the items handlers read; replace it with the service's migrations.
SCHEMA = "CREATE TABLE IF NOT EXISTS items (id text PRIMARY KEY, value text NOT NULL)"


def connect():
    return psycopg.connect(os.environ["DATABASE_URI"], connect_timeout=5)


class Handler(BaseHTTPRequestHandler):
    def answer(self, code, body=b""):
        self.send_response(code)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def item(self):
        prefix = "/items/"
        return self.path[len(prefix):] if self.path.startswith(prefix) and len(self.path) > len(prefix) else None

    def do_GET(self):
        try:
            if self.path == "/healthz":
                with connect() as db:
                    db.execute("SELECT 1")
                self.answer(200, b"ok\n")
            elif (item_id := self.item()) is not None:
                with connect() as db:
                    db.execute(SCHEMA)
                    row = db.execute("SELECT value FROM items WHERE id = %s", (item_id,)).fetchone()
                if row:
                    self.answer(200, row[0].encode())
                else:
                    self.answer(404)
            else:
                self.answer(404)
        except psycopg.Error as e:
            self.answer(503 if self.path == "/healthz" else 502, str(e).encode())

    def do_PUT(self):
        item_id = self.item()
        if item_id is None:
            self.answer(404)
            return
        value = self.rfile.read(int(self.headers.get("Content-Length", 0))).decode()
        try:
            with connect() as db:
                db.execute(SCHEMA)
                db.execute("INSERT INTO items (id, value) VALUES (%s, %s) ON CONFLICT (id) DO UPDATE SET value = excluded.value", (item_id, value))
            self.answer(204)
        except psycopg.Error as e:
            self.answer(502, str(e).encode())


if __name__ == "__main__":
    ThreadingHTTPServer(("", 8080), Handler).serve_forever()
