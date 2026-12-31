// The service's HTTP API: replace the handlers with its own. DATABASE_URL
// names the database the postgresql offering provisions.
package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		if os.Getenv("DATABASE_URL") == "" {
			http.Error(w, "no database", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
