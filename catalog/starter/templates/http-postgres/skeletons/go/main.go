// The service's HTTP API: replace the items handlers with its own. Pacto
// wires the database the postgresql offering provisions for the
// configuration database into DATABASE_URI (and DATABASE_HOST,
// DATABASE_PORT, DATABASE_DBNAME, DATABASE_USER and DATABASE_PASSWORD).
//
//	GET /healthz     200 when the database answers, 503 otherwise
//	PUT /items/{id}  stores the request body as item id
//	GET /items/{id}  answers item id, 404 when there is none
package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// db is the database pool every handler reads.
var db *pgxpool.Pool

// schema creates the table the items handlers read; replace it with the
// service's migrations.
const schema = "CREATE TABLE IF NOT EXISTS items (id text PRIMARY KEY, value text NOT NULL)"

func main() {
	pool, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URI"))
	if err != nil {
		log.Fatalf("DATABASE_URI: %v", err)
	}
	db = pool
	http.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := db.Ping(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, "ok\n")
	})
	http.HandleFunc("PUT /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err == nil {
			_, err = db.Exec(r.Context(), schema)
		}
		if err == nil {
			_, err = db.Exec(r.Context(), "INSERT INTO items (id, value) VALUES ($1, $2) ON CONFLICT (id) DO UPDATE SET value = $2",
				r.PathValue("id"), string(body))
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	http.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		var value string
		_, err := db.Exec(r.Context(), schema)
		if err == nil {
			err = db.QueryRow(r.Context(), "SELECT value FROM items WHERE id = $1", r.PathValue("id")).Scan(&value)
		}
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			http.NotFound(w, r)
		case err != nil:
			http.Error(w, err.Error(), http.StatusBadGateway)
		default:
			_, _ = io.WriteString(w, value)
		}
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
