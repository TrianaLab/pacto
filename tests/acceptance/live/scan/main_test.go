package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/trianalab/pacto/v5/internal/authn"
)

// listener is a public listener in a test: the recipe's shape (one name,
// HTTPS answering only behind sign-in, HTTP redirecting but for the ACME
// solver, credential checks slowed per address) with one leak switched on,
// and the credential check unlimited ("POST /mcp") never slowed.
func listener(t *testing.T, host string, leak func(*http.Request) bool, unlimited string) target {
	var mu sync.Mutex
	attempts := map[string]int{}
	limited := func(r *http.Request) bool { // each route that checks a credential, after its burst
		mu.Lock()
		defer mu.Unlock()
		key := r.Method + " " + r.URL.Path
		attempts[key]++
		return key != unlimited && attempts[key] > 5 &&
			slices.ContainsFunc(floodRoutes, func(f struct{ method, path string }) bool { return f.method+" "+f.path == key })
	}
	https := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case leak(r):
			_, _ = w.Write([]byte(`{"services":["web"]}`))
		case r.Host != host:
			http.NotFound(w, r)
		case r.URL.Path == "/health" || r.URL.Path == "/api/session":
			_, _ = w.Write([]byte("ok"))
		case limited(r):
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
	if failures, _ := listener(t, host, func(*http.Request) bool { return false }, "").scan(); len(failures) > 0 {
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
			tg := listener(t, host, leak, "")
			if name == "never slowed with 429" {
				tg.floods = 3 // fewer than the listener's burst
			}
			if failures, _ := tg.scan(); len(failures) == 0 {
				t.Fatalf("the scan passes a listener that leaks %s", name)
			}
		})
	}
}

// TestScanFloodsEveryCredentialCheck: a listener that limits every route
// that checks a credential but one fails the scan, for each of them.
func TestScanFloodsEveryCredentialCheck(t *testing.T) {
	for _, r := range floodRoutes {
		key := r.method + " " + r.path
		if failures, _ := listener(t, "example.com", func(*http.Request) bool { return false }, key).scan(); !slices.ContainsFunc(failures, func(f string) bool {
			return strings.Contains(f, "never slowed with 429") && strings.Contains(f, key)
		}) {
			t.Errorf("the scan passes a listener that never slows %s: %v", key, failures)
		}
	}
}

// TestJudgeLog: a dashboard log passes when it holds a limiter refusal and
// every one names a public client address, in slog's text and JSON forms
// alike, and fails with none, or with one naming a private, loopback,
// link-local, CGNAT or unspecified address, or naming none.
func TestJudgeLog(t *testing.T) {
	if limitRefusal != authn.LimitRefusal {
		t.Fatalf("the judge looks for %q, the limiter logs %q", limitRefusal, authn.LimitRefusal)
	}
	text := func(client string) string {
		return `time=2026-12-31T12:00:00.000Z level=WARN msg="dashboard refused a sign-in" reason="` + authn.LimitRefusal + `" client_addr=` + client + ` remote=10.42.0.9:51234 method=POST path=/auth/token`
	}
	json := func(client string) string {
		return `{"time":"2026-12-31T12:00:00Z","level":"WARN","msg":"dashboard refused a bearer reader","reason":"` + authn.LimitRefusal + `","client_addr":"` + client + `","remote":"10.42.0.9:51234","method":"GET","path":"/mcp"}`
	}
	other := `time=2026-12-31T12:00:00.000Z level=WARN msg="dashboard refused a sign-in" reason="this sign-in was not started here" client=pacto-dashboard remote=10.42.0.9:1`
	for name, log := range map[string]string{
		"text":       other + "\n" + text("198.51.100.7") + "\n",
		"json":       json("2001:db8:1:2::/64"),
		"text+json":  text("8.8.8.8") + "\n" + json("1.1.1.1"),
		"mixed tail": "I1231 kubectl noise\n" + json("9.9.9.9") + "\n\n",
	} {
		if n, failures := judgeLog(log); n == 0 || len(failures) > 0 {
			t.Errorf("%s: %d refusals, failures %v", name, n, failures)
		}
	}
	for name, log := range map[string]string{
		"no refusal":  other,
		"private":     text("198.51.100.7") + "\n" + text("10.42.0.9"),
		"loopback":    json("127.0.0.1"),
		"link-local":  text("169.254.1.1"),
		"cgnat":       json("100.64.3.4"),
		"unspecified": text("0.0.0.0"),
		"ula /64":     json("fd00:1:2:3::/64"),
		"no client":   `level=WARN msg="dashboard refused a sign-in" reason="` + authn.LimitRefusal + `" remote=10.42.0.9:1`,
	} {
		if _, failures := judgeLog(log); len(failures) == 0 {
			t.Errorf("%s: the judge passes a log whose limiter hid the caller", name)
		}
	}
}
