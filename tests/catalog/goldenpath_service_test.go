package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/internal/pactify"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/lock"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// revsSource is a fleet source of revs alone.
type revsSource []fleet.RawRevision

func (revsSource) ID() string   { return "local" }
func (revsSource) Kind() string { return "local" }
func (s revsSource) Collect(context.Context) (*fleet.Collection, error) {
	return &fleet.Collection{Revisions: s}, nil
}

// TestStarterGoldenPathsCreateValidServices (B8): a service created from
// each golden path of the starter catalog, in its first language, passes
// the validation pacto init --from runs with no registry, and the fleet
// reads its revision valid. A template added to the catalog is covered with
// no edit here.
func TestStarterGoldenPathsCreateValidServices(t *testing.T) {
	for _, e := range entries(source(t), catalogpack.KindGoldenPath) {
		t.Run(e.Name, func(t *testing.T) {
			dir := filepath.Join(tree, e.Path)
			raw, err := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			path, err := contract.Parse(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			tpl := &pactify.Template{FS: os.DirFS(dir), Ref: "oci://ghcr.io/trianalab/pacto/catalog/templates/" + e.Name + ":" + e.Version,
				Digest: "sha256:" + strings.Repeat("0", 64), Find: func(string) (string, error) { return "", os.ErrNotExist }}
			if path.Service.Template != nil && len(path.Service.Template.Skeletons) > 0 {
				tpl.Skeleton = path.Service.Template.Skeletons[0].ID
			}
			r, err := pactify.Init(t.Context(), pactify.Options{Dir: filepath.Join(t.TempDir(), "notify"), Name: "notify", Owner: "payments", Plan: true, Template: tpl}, nil)
			if err != nil {
				t.Fatal(err)
			}
			fsys := fstest.MapFS{}
			for _, f := range r.Files {
				fsys[f.Path] = &fstest.MapFile{Data: []byte(f.Content)}
			}
			created, doc, err := contract.ParseDocument(fsys["pacto.yaml"].Data)
			if err != nil {
				t.Fatal(err)
			}
			h, _ := lock.HashFS(fsys)
			rev := fleet.RawRevision{Bundle: &contract.Bundle{Contract: created, RawYAML: fsys["pacto.yaml"].Data, FS: fsys}, Document: doc,
				ResolvedRef: "oci://reg.io/acme/notify@" + h, Digest: h}
			snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, revsSource{rev})
			if err != nil {
				t.Fatal(err)
			}
			for _, got := range snap.Revisions {
				if !got.Valid || snap.Services[got.ServiceKey].Status == fleet.StatusInvalid {
					t.Errorf("the fleet reads the created service invalid: %+v", got.Validation)
				}
			}
		})
	}
}

// TestSharedGatewayServesTLS: the gateway the shared-gateway golden path
// makes serves https with a certificate configuration of its own, so a
// public route through it is accepted, never refused PublicRouteWithoutTLS
// (the kernel reads tls.certificate; cold test r11 C28).
func TestSharedGatewayServesTLS(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(tree, "golden-paths", "shared-gateway", "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	cfgs := map[string]contract.Configuration{}
	for _, cfg := range c.Configurations {
		cfgs[cfg.Name] = cfg
	}
	gw := cfgs["gateway"].Values
	tls, _ := gw["tls"].(map[string]any)
	cert, _ := tls["certificate"].(string)
	listeners, _ := gw["listeners"].([]any)
	first, _ := listeners[0].(map[string]any)
	if gw["class"] != "public" || first["protocol"] != "https" || cert == "" || !strings.Contains(cfgs[cert].Ref, "/certificate:") || cfgs[cert].Values["host"] != first["hostname"] {
		t.Fatalf("gateway %v, certificate %q %+v", gw, cert, cfgs[cert])
	}
}

// TestPreviewValuesExampleFitsVcluster: the preview values every surface
// shows (block.RulePreviewValues, {class: vcluster-small}) fit the starter
// vcluster offering with its kubernetesVersion default applied (cold test
// r11 C26).
func TestPreviewValuesExampleFitsVcluster(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(tree, "offerings", "vcluster", "configuration", "provisioning.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(block.RulePreviewValues, "{class: vcluster-small}") {
		t.Fatal("the example moved: " + block.RulePreviewValues)
	}
	if got := validation.BlockFindings(doc, map[string]any{"class": "vcluster-small"}, nil, nil, nil); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}
