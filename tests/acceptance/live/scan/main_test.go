package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// listener is a public listener in a test: the recipe's shape (one name,
// HTTPS answering only behind sign-in, HTTP redirecting but for the ACME
// solver, sign-ins slowed per address) with one leak switched on.
func listener(t *testing.T, host string, leak func(*http.Request) bool) target {
	var signIns atomic.Int32
	https := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case leak(r):
			_, _ = w.Write([]byte(`{"services":["web"]}`))
		case r.Host != host:
			http.NotFound(w, r)
		case r.URL.Path == "/health" || r.URL.Path == "/api/session":
			_, _ = w.Write([]byte("ok"))
		case r.URL.Path == "/auth/token" && signIns.Add(1) > 5:
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	t.Cleanup(https.Close)
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if leak(r) {
			_, _ = w.Write([]byte(`{"services":["web"]}`))
			return
		}
		if r.Host != host {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "https://"+host+r.URL.Path, http.StatusPermanentRedirect)
	}))
	t.Cleanup(plain.Close)
	_, sp, _ := net.SplitHostPort(https.Listener.Addr().String())
	_, pp, _ := net.SplitHostPort(plain.Listener.Addr().String())
	return target{host: host, ip: "127.0.0.1", httpsPort: sp, httpPort: pp, issuer: "Acme", plain: true, viaIP: true, floods: 30}
}

// TestScanFindsWhatTheScannerWins: the recipe's listener passes, and each
// thing the internet-scanner actor wins (data by raw IP, by a forged Host,
// with forged X-Forwarded-*, on plain HTTP, an unslowed sign-in flood)
// fails the scan.
func TestScanFindsWhatTheScannerWins(t *testing.T) {
	const host = "example.com" // a name httptest's certificate holds
	if failures, _ := listener(t, host, func(*http.Request) bool { return false }).scan(); len(failures) > 0 {
		t.Fatalf("the recipe's listener fails the scan: %v", failures)
	}
	for name, leak := range map[string]func(*http.Request) bool{
		"by raw IP":                 func(r *http.Request) bool { return r.Host == "127.0.0.1" && r.TLS != nil },
		"by forged Host":            func(r *http.Request) bool { return r.Host == "scanner.invalid" && r.TLS != nil },
		"by 127.0.0.1.sslip.io":     func(r *http.Request) bool { return r.Host == "127.0.0.1.sslip.io" },
		"with forged X-Forwarded-*": func(r *http.Request) bool { return r.Header.Get("X-Forwarded-For") == "127.0.0.1" },
		"plain HTTP by Host":        func(r *http.Request) bool { return r.TLS == nil && r.Host == "127.0.0.1" },
		"ACME challenge path":       func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/.well-known/") },
		"never slowed with 429":     func(r *http.Request) bool { return false },
	} {
		t.Run(name, func(t *testing.T) {
			tg := listener(t, host, leak)
			if name == "never slowed with 429" {
				tg.floods = 3 // fewer than the listener's burst
			}
			if failures, _ := tg.scan(); len(failures) == 0 {
				t.Fatalf("the scan passes a listener that leaks %s", name)
			}
		})
	}
}
