// Command hostile is the release-C kind attack scenarios' hostile endpoint,
// run in the cluster from a scratch image (plan SEC-C, phase P10):
//
//	hostile sink ADDR      serve HTTP on ADDR, print "HIT <method> <path>" for
//	                       every request and answer {}; the scenario asserts
//	                       which paths reached it.
//	hostile resolve NAME   print the addresses NAME resolves to, one per line,
//	                       so the scenario can wait on the cluster DNS answer.
//	hostile handoff DIR RECORDS HUB REGISTRY
//	                       write a hub adapter's trust and key under DIR and
//	                       push two member hand-off intents to RECORDS that
//	                       the hub's placement and registry refuse (handoff).
//
// ponytail: only the roles a live case uses; the slow, huge and redirecting
// provider and the federation child come with the cases that need them.
package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "hostile:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 5 && args[0] == "handoff" {
		return handoff(context.Background(), args[1], args[2], args[3], args[4])
	}
	if len(args) != 2 {
		return fmt.Errorf("usage: hostile sink ADDR | hostile resolve NAME | hostile handoff DIR RECORDS HUB REGISTRY")
	}
	switch args[0] {
	case "sink":
		srv := &http.Server{Addr: args[1], Handler: sink(out), ReadHeaderTimeout: 10 * time.Second}
		return srv.ListenAndServe()
	case "resolve":
		addrs, err := net.DefaultResolver.LookupHost(context.Background(), args[1])
		if err != nil {
			return err
		}
		for _, a := range addrs {
			_, _ = fmt.Fprintln(out, a)
		}
		return nil
	}
	return fmt.Errorf("unknown role %q", args[0])
}

// sink records every request it receives and answers an empty JSON object,
// which a gate reads as no verdict.
func sink(out io.Writer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(out, "HIT %s %s\n", r.Method, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{}")
	})
}
