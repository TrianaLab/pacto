// The service's HTTP API: replace the items handlers with its own. Pacto
// wires the database the postgresql offering provisions for the
// configuration database into DATABASE_URI (and DATABASE_HOST,
// DATABASE_PORT, DATABASE_DBNAME, DATABASE_USER and DATABASE_PASSWORD).
//
//   GET /healthz     200 when the database answers, 503 otherwise
//   PUT /items/{id}  stores the request body as item id
//   GET /items/{id}  answers item id, 404 when there is none
import { createServer, type IncomingMessage } from "node:http";
import pg from "pg";

const db = new pg.Pool({ connectionString: process.env.DATABASE_URI });

// The table the items handlers read; replace it with the service's migrations.
const schema = "CREATE TABLE IF NOT EXISTS items (id text PRIMARY KEY, value text NOT NULL)";

async function body(req: IncomingMessage): Promise<string> {
  const chunks: Buffer[] = [];
  for await (const chunk of req) chunks.push(chunk as Buffer);
  return Buffer.concat(chunks).toString();
}

createServer(async (req, res) => {
  const id = req.url?.match(/^\/items\/([^/]+)$/)?.[1];
  try {
    if (req.method === "GET" && req.url === "/healthz") {
      await db.query("SELECT 1");
      res.writeHead(200).end("ok\n");
    } else if (req.method === "PUT" && id) {
      const value = await body(req);
      await db.query(schema);
      await db.query("INSERT INTO items (id, value) VALUES ($1, $2) ON CONFLICT (id) DO UPDATE SET value = $2", [id, value]);
      res.writeHead(204).end();
    } else if (req.method === "GET" && id) {
      await db.query(schema);
      const { rows } = await db.query("SELECT value FROM items WHERE id = $1", [id]);
      if (rows.length === 0) res.writeHead(404).end();
      else res.writeHead(200).end(rows[0].value);
    } else {
      res.writeHead(404).end();
    }
  } catch (e) {
    res.writeHead(req.url === "/healthz" ? 503 : 502).end(String(e));
  }
}).listen(8080);
