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

// TestTeardownSweepsWithoutTheStateFolder: a run whose state folder is
// missing (it stopped early, or its path does not match) still signs in
// through the plan's own step and runs the recipe's name-based Tear down,
// so nothing it launched stays up; only a run with neither state nor plan
// created nothing.
func TestTeardownSweepsWithoutTheStateFolder(t *testing.T) {
	d := t.TempDir()
	t.Setenv("D", d)
	bin := filepath.Join(d, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	setup := "#!/bin/sh\ncat <<'EOF'\n# r\n\n## Tear down\n\n```bash\n. \"$D/s/oci-login\"\necho \"$REGION\" > \"$D/swept\"\n```\nEOF\n"
	if err := os.WriteFile(filepath.Join(bin, "pacto"), []byte(setup), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	planFile := filepath.Join(d, "plan.json")
	p := `{"block":"b","digest":"sha256:1","provider":"oracle","inputs":{"region":"eu-madrid-1"},"steps":[` +
		`{"n":1,"command":"true"},{"n":3,"command":"S=\"$D/s\"; mkdir -p \"$S\"; echo : > \"$S/oci-login\""}]}`
	if err := os.WriteFile(planFile, []byte(p), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := teardown(filepath.Join(d, "no-state"), planFile); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(d, "swept")); err != nil || strings.TrimSpace(string(b)) != "eu-madrid-1" {
		t.Fatalf("a missing state folder skipped the recipe's sweep: %q %v", b, err)
	}
	if err := teardown(filepath.Join(d, "no-state"), filepath.Join(d, "no-plan.json")); err != nil {
		t.Fatalf("a run with neither state nor plan created nothing, and teardown failed: %v", err)
	}
}
