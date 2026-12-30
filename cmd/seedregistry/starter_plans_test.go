package main

import (
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/registry"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// starterDir is the starter catalog source tree, from this package.
const starterDir = "../../catalog/starter"

// TestStarterInstallPlansItsOwnExamples (product review B11): on a
// starter install (the seed: the real starter import into an organization,
// no Docker), every golden path the catalog ships plans a new service with
// its variable defaults, a gateway variable naming the seed's gateway (and
// is refused GatewayUnknown when it names a gateway the seed lacks), and
// every gate the catalog ships plans onto the staging>production step of
// the imported ladder. The entries come from the catalog source, so a new
// golden path or gate is covered with no edit.
func TestStarterInstallPlansItsOwnExamples(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: registry.New(registry.Logger(log.New(io.Discard, "", 0)), registry.WithReferrersSupport(true)), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	t.Setenv("PACTO_INSECURE_REGISTRIES", "")
	t.Setenv("DOCKER_CONFIG", "")
	s, err := seed(t.Context(), ln.Addr().String(), opts{org: "acme", dir: starterDir, keys: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PACTO_DELIVERY_TRUST", s.trust)
	t.Setenv("KUBECONFIG", filepath.Join(filepath.Dir(s.trust), "no-cluster"))
	src, err := catalogsrc.Load(starterDir)
	if err != nil {
		t.Fatal(err)
	}
	sd := seedCLI{t: t, registry: s.registry}
	var gates, step []string
	routed := 0 // golden paths whose start names a gateway
	for _, e := range src.Entries {
		switch e.Kind {
		case catalogpack.KindGoldenPath:
			args := []string{"golden-path/" + e.Name + "-example", "--start", "golden-path:" + sd.refOf("golden-path", e.Name), "--owner", "payments"}
			c, err := src.Bundle(t.Context(), e)
			if err != nil {
				t.Fatal(err)
			}
			if sk := c.Contract.Service.Template.Skeletons; len(sk) > 0 {
				args = append(args, "--language", sk[0].ID)
			}
			schema := filepath.Join(starterDir, e.Path, block.VariablesFile)
			if missing := gatewayVariables(t, schema, "no-such-gateway"); missing != "" {
				routed++
				// the start is judged as the service it writes: a route
				// through a gateway the registry does not hold is refused
				f, err := sd.planFile(append(slices.Clone(args), "--variables", missing)...)
				if r, ok := refusal.As(err); !ok || r.Code != refusal.GatewayUnknown {
					raw, _ := os.ReadFile(f)
					t.Errorf("golden path %s: a start naming a missing gateway is not refused GatewayUnknown: %v\n%s", e.Name, err, raw)
				}
				args = append(args, "--variables", gatewayVariables(t, schema, ExampleGateway))
			}
			if f, err := sd.planFile(args...); err != nil {
				raw, _ := os.ReadFile(f)
				t.Errorf("golden path %s: the starter install refuses its plan: %v\n%s", e.Name, err, raw)
			}
		case catalogpack.KindGate:
			gates = append(gates, e.Name)
		case catalogpack.KindLadder:
			if e.Name == SeedLadder {
				step = ladderStep(t, src, e)
			}
		}
	}
	if routed == 0 {
		t.Fatal("no starter golden path names a gateway: the GatewayUnknown check reads nothing")
	}
	if len(gates) == 0 {
		t.Fatal("the starter catalog ships no gate")
	}
	for _, g := range gates {
		list, _ := json.Marshal(append(slices.DeleteFunc(slices.Clone(step), func(s string) bool { return s == g }), g))
		if f, err := sd.planFile("ladder/"+SeedLadder, "--set", "ladders."+SeedLadder+".gates.staging>production="+string(list)); err != nil {
			raw, _ := os.ReadFile(f)
			t.Errorf("gate %s: the starter install refuses adding it to staging>production: %v\n%s", g, err, raw)
		}
	}
}

// gatewayVariables is a variables file setting the golden path's gateway
// variable to gateway, "" when its variables (at schema) declare no
// gateway: the other variables keep their defaults.
func gatewayVariables(t *testing.T, schema, gateway string) string {
	t.Helper()
	raw, err := os.ReadFile(schema)
	if os.IsNotExist(err) {
		return ""
	}
	var doc struct {
		Properties map[string]any `json:"properties"`
	}
	if err == nil {
		err = json.Unmarshal(raw, &doc)
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := doc.Properties["gateway"]; !ok {
		return ""
	}
	f := filepath.Join(t.TempDir(), "variables.json")
	if err := os.WriteFile(f, []byte(`{"gateway":"`+gateway+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

// ladderStep is the staging>production gate list of the ladder entry e as
// the catalog ships it, which the import publishes.
func ladderStep(t *testing.T, src *catalogsrc.Source, e catalogsrc.Entry) []string {
	t.Helper()
	raw, err := src.Declaration(t.Context(), e)
	var doc struct {
		Ladders []struct {
			Name  string              `yaml:"name"`
			Gates map[string][]string `yaml:"gates"`
		} `yaml:"ladders"`
	}
	if err == nil {
		err = yaml.Unmarshal(raw, &doc)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range doc.Ladders {
		if l.Name == SeedLadder {
			return l.Gates["staging>production"]
		}
	}
	t.Fatalf("the ladder entry %s holds no ladder %s", e.Name, SeedLadder)
	return nil
}
