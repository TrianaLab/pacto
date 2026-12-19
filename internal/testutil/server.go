package testutil

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// NewServer serves h on a loopback address no earlier NewServer in this
// process had, closed when the test ends. The process prober
// (ocireferrer.Probes) remembers each registry host for the life of the
// process, so a test registry on a reused port would take what an earlier
// test's registry supported: one with the Referrers API on a port a registry
// without it held reads back a signature it just wrote as "does not support
// the Referrers API" (CI runs 44700352090 and 50427811934). A test package
// whose servers are probed starts every server here.
func NewServer(t testing.TB, h http.Handler) *httptest.Server {
	t.Helper()
	return UniqueServer(t, func() *httptest.Server { return httptest.NewServer(h) })
}

var handedOut struct {
	sync.Mutex
	addrs map[string]bool
}

// UniqueServer starts servers until one is on an address no earlier
// UniqueServer handed out, closes the rest and closes that one when the test
// ends.
func UniqueServer(t testing.TB, start func() *httptest.Server) *httptest.Server {
	t.Helper()
	for {
		srv := start()
		addr := srv.Listener.Addr().String()
		handedOut.Lock()
		used := handedOut.addrs[addr]
		if handedOut.addrs == nil {
			handedOut.addrs = map[string]bool{}
		}
		handedOut.addrs[addr] = true
		handedOut.Unlock()
		if !used {
			t.Cleanup(srv.Close)
			return srv
		}
		srv.Close()
	}
}
