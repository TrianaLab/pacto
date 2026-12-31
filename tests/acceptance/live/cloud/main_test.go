package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestEveryLiveRecipeHasATearDown: each setup file a live-cloud leg runs has
// a Tear down fence teardown can run, and it stops at the fence's end.
func TestEveryLiveRecipeHasATearDown(t *testing.T) {
	for _, p := range []string{"oracle", "hetzner"} {
		b, err := os.ReadFile(filepath.Join("../../../../catalog/starter/adapters/pacto/k3s/docs/setup", p+".md"))
		if err != nil {
			t.Fatal(err)
		}
		s, err := tearDownSection(string(b))
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if strings.Contains(s, "```") || strings.Contains(s, "## Check the setup") {
			t.Fatalf("%s: the Tear down script runs past its fence:\n%s", p, s)
		}
	}
	if _, err := tearDownSection("# x\n\n## Risks\n\n- r\n"); err == nil {
		t.Fatal("a setup file with no Tear down section passes")
	}
}

// TestTunnelCreateAndDelete: create posts the tunnel, its ingress and the
// proxied CNAME and keeps the token at mode 600; delete removes the record
// and the tunnel by name. The fake answers in Cloudflare's envelope.
func TestTunnelCreateAndDelete(t *testing.T) {
	var calls []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"message":"auth"}]}`))
			return
		}
		calls = append(calls, r.Method+" "+r.URL.RequestURI())
		result := any(map[string]string{})
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/cfd_tunnel"):
			result = map[string]string{"id": "t1", "token": "run-token"}
		case r.Method == http.MethodGet:
			result = []map[string]string{{"id": "x1"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": result})
	}))
	defer api.Close()
	t.Setenv("CF_ACCOUNT_ID", "acc")
	t.Setenv("CF_ZONE_ID", "zone")
	t.Setenv("RUNNER_TEMP", t.TempDir())
	c := cloudflare{token: "tok", base: api.URL}
	if err := tunnel(c, "create", "run-7.e2e.example"); err != nil {
		t.Fatal(err)
	}
	tokenFile := filepath.Join(os.Getenv("RUNNER_TEMP"), "tunnel", "token")
	if b, err := os.ReadFile(tokenFile); err != nil || string(b) != "run-token" {
		t.Fatalf("token file: %q %v", b, err)
	}
	if fi, _ := os.Stat(tokenFile); fi.Mode().Perm() != 0o600 {
		t.Fatalf("token file mode %v", fi.Mode().Perm())
	}
	if err := tunnel(c, "delete", "run-7.e2e.example"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"POST /accounts/acc/cfd_tunnel", "PUT /accounts/acc/cfd_tunnel/t1/configurations", "POST /zones/zone/dns_records",
		"GET /zones/zone/dns_records?name=run-7.e2e.example", "DELETE /zones/zone/dns_records/x1",
		"GET /accounts/acc/cfd_tunnel?is_deleted=false&name=run-7", "DELETE /accounts/acc/cfd_tunnel/x1"} {
		if !slices.Contains(calls, want) {
			t.Errorf("no %s in %v", want, calls)
		}
	}
	if err := tunnel(cloudflare{token: "bad", base: api.URL}, "create", "h.example"); err == nil {
		t.Fatal("a refused token passes")
	}
}
