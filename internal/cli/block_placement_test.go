package cli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
)

// TestPlacementReadsTheTargetClusterOpenAPI: a placement plan reads the
// OpenAPI of the kubeconfig context named like its target cluster; no
// target cluster, or no such context, reads none, and a group version the
// cluster does not serve says so.
func TestPlacementReadsTheTargetClusterOpenAPI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/openapi/v3":
			_, _ = w.Write([]byte(`{"paths": {"api/v1": {"serverRelativeURL": "/openapi/v3/api/v1?hash=1"}}}`))
		case "/openapi/v3/api/v1":
			_, _ = w.Write([]byte(`{"components": {"schemas": {}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	kc := "apiVersion: v1\nkind: Config\ncurrent-context: team-a\ncontexts:\n- context:\n    cluster: team-a\n  name: team-a\n" +
		"clusters:\n- cluster:\n    server: " + srv.URL + "\n  name: team-a\n"
	path := filepath.Join(t.TempDir(), "kubeconfig")
	if err := os.WriteFile(path, []byte(kc), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBECONFIG", path)
	t.Run("target", func(t *testing.T) { assertPlacementTarget(t) })
	t.Run("openapi", func(t *testing.T) { assertPlacementOpenAPI(t, srv) })
}

func assertPlacementTarget(t *testing.T) {
	t.Helper()
	c := block.Change{Kind: block.KindPlacement, Edit: &block.Edit{Values: map[string]any{"target": map[string]any{"cluster": "team-a"}}}}
	if placementCluster(c) != "team-a" || placementCluster(block.Change{}) != "" {
		t.Fatal("the target cluster of a placement change")
	}
	if placementObjects("team-a") == nil || placementObjects("") != nil || placementObjects("team-b") != nil {
		t.Fatal("the target cluster's objects are read through the context named like it, and only that one")
	}
	if placementOpenAPI("") != nil || placementOpenAPI("team-b") != nil {
		t.Fatal("no context named like the target reads nothing")
	}
}

func assertPlacementOpenAPI(t *testing.T, srv *httptest.Server) {
	t.Helper()
	read := placementOpenAPI("team-a")
	if doc, err := read(t.Context(), "api/v1"); err != nil || !strings.Contains(string(doc), "components") {
		t.Fatalf("%s %v", doc, err)
	}
	if _, err := read(t.Context(), "apis/networking.k8s.io/v1"); err == nil || !strings.Contains(err.Error(), "serves no apis/networking.k8s.io/v1") {
		t.Fatalf("%v", err)
	}
	srv.Close()
	if _, err := read(t.Context(), "api/v1"); err == nil {
		t.Fatal("a cluster that does not answer is an error")
	}
}
