// The service's HTTP API: replace the items handlers with its own. Pacto
// wires the database the postgresql offering provisions for the
// configuration database into DATABASE_HOST, DATABASE_PORT,
// DATABASE_DBNAME, DATABASE_USER and DATABASE_PASSWORD (and DATABASE_URI),
// which application.properties reads.
//
//   GET /healthz     200 when the database answers, 503 otherwise
//   PUT /items/{id}  stores the request body as item id
//   GET /items/{id}  answers item id, 404 when there is none
package com.example.service;

import java.util.List;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.dao.DataAccessException;
import org.springframework.http.ResponseEntity;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;

@SpringBootApplication
@RestController
public class Application {
    // The table the items handlers read; replace it with the service's migrations.
    static final String SCHEMA = "CREATE TABLE IF NOT EXISTS items (id text PRIMARY KEY, value text NOT NULL)";

    private final JdbcTemplate db;

    public Application(JdbcTemplate db) {
        this.db = db;
    }

    @GetMapping("/healthz")
    public ResponseEntity<String> health() {
        try {
            db.queryForObject("SELECT 1", Integer.class);
            return ResponseEntity.ok("ok\n");
        } catch (DataAccessException e) {
            // the cause stays in the log: a caller learns only that the database does not answer
            org.slf4j.LoggerFactory.getLogger(Application.class).warn("health check: database unavailable", e);
            return ResponseEntity.status(503).body("database unavailable\n");
        }
    }

    @PutMapping("/items/{id}")
    public ResponseEntity<Void> put(@PathVariable String id, @RequestBody(required = false) String value) {
        db.execute(SCHEMA);
        db.update("INSERT INTO items (id, value) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET value = excluded.value",
                id, value == null ? "" : value);
        return ResponseEntity.noContent().build();
    }

    @GetMapping("/items/{id}")
    public ResponseEntity<String> get(@PathVariable String id) {
        db.execute(SCHEMA);
        List<String> values = db.queryForList("SELECT value FROM items WHERE id = ?", String.class, id);
        return values.isEmpty() ? ResponseEntity.notFound().build() : ResponseEntity.ok(values.get(0));
    }

    public static void main(String[] args) {
        SpringApplication.run(Application.class, args);
    }
}
