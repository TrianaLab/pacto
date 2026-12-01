// The service's HTTP API: replace the handlers with its own. DATABASE_URL
// names the database the postgresql offering provisions.
import { createServer } from "node:http";

createServer((req, res) => {
  if (req.url !== "/healthz") {
    res.writeHead(404).end();
    return;
  }
  res.writeHead(process.env.DATABASE_URL ? 200 : 503).end();
}).listen(8080);
