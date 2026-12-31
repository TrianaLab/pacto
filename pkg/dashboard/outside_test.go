package dashboard

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// outsideServer serves a fake Outside handler beside a session guard that
// refuses every request and counts the requests it saw.
func outsideServer(t *testing.T, guarded *int) string {
	t.Helper()
	guard := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			*guarded++
			http.Error(w, "sign in", http.StatusUnauthorized)
		})
	}
	outside := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("outside")) })
	limit := func(h http.Handler) http.Handler { return h }
	return serveOptions(t, Options{Fleet: fleetOf(viewQuery(t)), Auth: &Auth{Routes: http.NotFoundHandler(), Middleware: guard, Limit: limit},
		Outside: map[string]OutsideRoute{"/agents": {Handler: outside, Access: Bearer}}})
}

func TestOutsideRoutesSkipSessionGuard(t *testing.T) {
	var guarded int
	base := outsideServer(t, &guarded)
	resp, err := http.Post(base+"/agents", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || guarded != 0 {
		t.Fatalf("outside route: %d, guard ran %d times", resp.StatusCode, guarded)
	}
	if resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Errorf("the security headers wrap an outside route: %v", resp.Header)
	}
	expectStatus(t, base+"/api/fleet/services", http.StatusUnauthorized)
	if guarded != 1 {
		t.Errorf("the fleet API went past the session guard: %d", guarded)
	}
}

func TestOutsideRouteCrossOriginRefused(t *testing.T) {
	var guarded int
	base := outsideServer(t, &guarded)
	r, _ := http.NewRequest(http.MethodPost, base+"/agents", strings.NewReader("{}"))
	r.Header.Set("Origin", "https://evil.example")
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("a cross-origin POST to an outside route: %d", resp.StatusCode)
	}
}

func TestCapabilitiesReportsMCPServedFromOptions(t *testing.T) {
	q := installationQuery(t)
	got := capabilitiesOf(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil },
		MCPServed: true, MCPSource: "this host, beside the dashboard"}).Body.Installation.MCP
	if !got.Served || got.Source != "this host, beside the dashboard" {
		t.Errorf("mcp %+v", got)
	}
}

// TestOutsideRouteClaimingNoAccessIsRefused: a route mounted before sign-in
// that names no access is never served.
func TestOutsideRouteClaimingNoAccessIsRefused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	err = NewServer(Options{UI: testUI(), Outside: map[string]OutsideRoute{"/agents": {Handler: http.NotFoundHandler()}}}).ServeOnListener(context.Background(), ln)
	if err == nil || !strings.Contains(err.Error(), "/agents claims no access") {
		t.Fatalf("serve: %v", err)
	}
}

// TestBearerOutsideRouteGoesThroughTheLimiter: a Bearer route outside
// sign-in is served only behind the identity layer's limiter, and the
// server refuses to mount one when the identity layer has none.
func TestBearerOutsideRouteGoesThroughTheLimiter(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	bearer := map[string]OutsideRoute{"/agents": {Handler: http.NotFoundHandler(), Access: Bearer}}
	err = NewServer(Options{UI: testUI(), Auth: &Auth{Routes: http.NotFoundHandler(), Middleware: func(h http.Handler) http.Handler { return h }},
		Outside: bearer}).ServeOnListener(context.Background(), ln)
	if err == nil || !strings.Contains(err.Error(), "/agents takes a bearer") {
		t.Fatalf("serve without a limiter: %v", err)
	}
	limited := 0
	limit := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			limited++
			w.WriteHeader(http.StatusTooManyRequests)
		})
	}
	base := serveOptions(t, Options{Fleet: fleetOf(viewQuery(t)), Auth: &Auth{Routes: http.NotFoundHandler(), Middleware: func(h http.Handler) http.Handler { return h }, Limit: limit},
		Outside: bearer})
	resp, err := http.Get(base + "/agents")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests || limited != 1 {
		t.Fatalf("a Bearer route outside sign-in skips the limiter: %d, limited %d", resp.StatusCode, limited)
	}
}
