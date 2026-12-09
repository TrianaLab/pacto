// Command gitserver serves the bare repositories under -root over Git's smart
// HTTP protocol through `git http-backend`, which Argo CD's git CLI and Flux's
// go-git both clone from, and accepts pushes without credentials. The
// adoption kind scenarios run it in the pinned alpine/git image
// (tests/acceptance/kind/fixtures/gitserver) as the Git host an application
// is delivered from before Pacto switches it to its signed bundle.
//
// ponytail: no auth and no TLS: it lives only inside a throwaway kind
// cluster, reached by a port-forward the scenario opens to push.
package main

import (
	"flag"
	"log"
	"net/http"
	"net/http/cgi"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	root := flag.String("root", "/srv/git", "directory holding the bare repositories")
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()
	git, err := exec.LookPath("git")
	if err != nil {
		log.Fatal(err)
	}
	backend := &cgi.Handler{Path: git, Args: []string{"http-backend"},
		Env: []string{"GIT_PROJECT_ROOT=" + *root, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=kind"}}
	mux := http.NewServeMux()
	// POST /init/<name>.git creates the bare repository <name>.git, so a push
	// needs no shell in the pod.
	mux.HandleFunc("POST /init/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if !strings.HasSuffix(name, ".git") || strings.ContainsAny(name, "/\\") || strings.HasPrefix(name, ".") {
			http.Error(w, "want /init/<name>.git", http.StatusBadRequest)
			return
		}
		dir := filepath.Join(*root, name)
		if _, err := os.Stat(dir); err == nil {
			return
		}
		out, err := exec.Command(git, "init", "--bare", "--initial-branch=main", dir).CombinedOutput()
		if err == nil {
			out, err = exec.Command(git, "-C", dir, "config", "http.receivepack", "true").CombinedOutput()
		}
		if err != nil {
			http.Error(w, string(out), http.StatusInternalServerError)
		}
	})
	mux.Handle("/", backend)
	s := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(s.ListenAndServe())
}
