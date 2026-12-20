package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"

	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestCallerNeedsPerKind (R2.5, go-internal-05) pins, for every block kind,
// what the caller reads beyond the kernel: why it reads the cluster (with and
// without a k8s detection), whether it reads the hub's members and whether
// it reads the installed platform map and gates.
func TestCallerNeedsPerKind(t *testing.T) {
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	want := map[block.Kind][3]string{
		block.KindProducer:      {"resolving the producer's members", "resolving the producer's members", "joins"},
		block.KindClusterMember: {"reading the hub's members", "reading the hub's members", "joins"},
		block.KindSettings:      {"", "reading who applies the release of k8s:pacto/pacto", ""},
	}
	platform := map[block.Kind]bool{block.KindLadder: true, block.KindPolicy: true, block.KindPlacement: true}
	for _, spec := range block.Kinds() {
		c := block.Change{Kind: spec.Kind, Name: "x"}
		w := want[spec.Kind]
		got := [3]string{ClusterNeed(c, DeclareRequest{}), ClusterNeed(c, DeclareRequest{Detected: "k8s:pacto/pacto"}), ""}
		if producerJoins(c, dyn, "zot/acme") != nil {
			got[2] = "joins"
		}
		if got != w {
			t.Errorf("%s: needs %q, want %q", spec.Kind, got, w)
		}
		if g := readsPlatform(c); g != platform[spec.Kind] {
			t.Errorf("%s: reads the platform %v, want %v", spec.Kind, g, platform[spec.Kind])
		}
	}
	// a golden path that names a ladder reads the platform too
	if !readsPlatform(block.Change{Kind: block.KindGoldenPath, Edit: &block.Edit{Values: map[string]any{"ladder": "web"}}}) {
		t.Error("a golden path naming a ladder reads no platform")
	}
}

// TestMemberDeleteReadsTheHub: a cluster member's delete reads the hub's
// members through the ambient cluster, as a producer does, so the plan
// names the environments placed on it instead of refusing every delete as
// unread.
func TestMemberDeleteReadsTheHub(t *testing.T) {
	del := block.Change{Kind: block.KindClusterMember, Name: "eu-prod", Action: block.ActionDelete}
	if ClusterNeed(del, DeclareRequest{}) == "" {
		t.Fatal("a member delete reads no cluster")
	}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	if producerJoins(del, dyn, "zot/acme") == nil {
		t.Fatal("a member delete reads no hub members")
	}
	if producerJoins(block.Change{Kind: block.KindOffering}, dyn, "zot/acme") != nil {
		t.Fatal("an offering change reads the hub's members")
	}
}

// TestPlacementReadsTheTargetClusterOpenAPI: a placement plan reads the
// OpenAPI of the kubeconfig context named like its target cluster; no
// target cluster, or no such context, reads none, and a group version the
// cluster does not serve says so.
func TestPlacementReadsTheTargetClusterOpenAPI(t *testing.T) {
	srv := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/openapi/v3":
			_, _ = w.Write([]byte(`{"paths": {"api/v1": {"serverRelativeURL": "/openapi/v3/api/v1?hash=1"}}}`))
		case "/openapi/v3/api/v1":
			_, _ = w.Write([]byte(`{"components": {"schemas": {}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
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

// TestTemplateTrustBarePEM: a bare PEM given to --trust is a template key; the
// same PEM in $PACTO_DELIVERY_TRUST stays a record key.
func TestTemplateTrustBarePEM(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	pem, _ := delivery.PublicKeyPEM(pub)
	file := filepath.Join(t.TempDir(), "cosign.pub")
	_ = os.WriteFile(file, []byte(pem), 0o644)
	got, err := TemplateTrust(file)
	if err != nil || len(got.Keys) != 1 || got.Keys[0].Role != delivery.RoleTemplate {
		t.Fatalf("--trust: %+v %v", got, err)
	}
	t.Setenv("PACTO_DELIVERY_TRUST", file)
	if got, err = TemplateTrust(""); err != nil || got.Keys[0].Role != "" {
		t.Errorf("$PACTO_DELIVERY_TRUST: %+v %v", got, err)
	}
	config := filepath.Join(t.TempDir(), "trust.yaml")
	_ = os.WriteFile(config, []byte("keys:\n  - {name: recorder, publicKey: "+strconv.Quote(pem)+"}\n"), 0o644)
	if got, err = TemplateTrust(config); err != nil || got.Keys[0].Role != "" {
		t.Errorf("a trust config file: %+v %v", got, err)
	}
	t.Setenv("PACTO_DELIVERY_TRUST", "")
	if got, err = TemplateTrust(""); err != nil || got != nil {
		t.Errorf("none: %+v %v", got, err)
	}
}

func TestTargetsRepository(t *testing.T) {
	if got := targetsRepository("oci://ghcr.io/acme/"); got != "ghcr.io/acme/pacto-targets" {
		t.Fatal(got)
	}
}
