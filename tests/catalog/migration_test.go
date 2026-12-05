package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/diff"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// published is where the published starter 1.0.0 offerings the migration
// moved to interfaces are kept, as they were released.
const published = "testdata/starter-1.0.0"

// migrated are the starter offerings that implement an interface since
// release C, with the version pacto diff against 1.0.0 gives each: the
// postgresql core only gains extensions; vcluster's ttlHours gains its
// default (0, never expires); model's class enum and providerAuthRef leave
// the core.
var migrated = map[string]string{"postgresql": "1.1.0", "vcluster": "2.0.0", "model": "2.0.0"}

// bundleDir reads the contract in dir and its files.
func bundleDir(t *testing.T, dir string) *contract.Contract {
	t.Helper()
	f, err := os.Open(filepath.Join(dir, "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	c, err := contract.Parse(f)
	if err != nil {
		t.Fatalf("%s: %v", dir, err)
	}
	return c
}

// TestStarterOfferingVersionsFollowTheDiff (D22): each migrated offering's
// version is at least the bump pacto diff requires over its published
// 1.0.0, and is the version recorded in migrated.
func TestStarterOfferingVersionsFollowTheDiff(t *testing.T) {
	for name, want := range migrated {
		oldDir, newDir := filepath.Join(published, name), filepath.Join(tree, "offerings", name)
		old, next := bundleDir(t, oldDir), bundleDir(t, newDir)
		r := diff.Compare(t.Context(), old, next, os.DirFS(oldDir), os.DirFS(newDir))
		need := diff.RequiredBump(r.Classification, old.Service.Version)
		if err := diff.CheckBump(old.Service.Version, next.Service.Version, need); err != nil || next.Service.Version != want {
			t.Errorf("%s %s, recorded %s, diff needs a %s bump: %v", name, next.Service.Version, want, need, err)
		}
	}
}

// TestStarterClassesStayServable: every class a published 1.0.0 offering
// served resolves, in an environment that overrides nothing, to an adapter
// the new offering binds that serves it.
func TestStarterClassesStayServable(t *testing.T) {
	s := source(t)
	for name := range migrated {
		props, _ := readJSON(t, filepath.Join(published, name, "configuration", "provisioning.schema.json"))["properties"].(map[string]any)
		class, _ := props[schemax.ClassProperty].(map[string]any)
		raw, err := os.ReadFile(filepath.Join(tree, "offerings", name, producer.OfferingFile))
		if err != nil {
			t.Fatal(err)
		}
		b, err := producer.ParseBinding(raw)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range anyList(class["enum"]) {
			ref, _ := b.AdapterFor("", c.(string))
			if ref == "" || adapterBinding(t, s, ref).Classes[c.(string)] == "" {
				t.Errorf("%s: class %v resolves to %q, which does not serve it", name, c, ref)
			}
		}
	}
}

// TestInterfaceGuaranteesMovedVerbatim (D4): each interface carries the
// state of its published 1.0.0 offering and its readiness claims, each one
// but the setup-* claims, which the adapters that need the setup carry; the
// offering keeps the same state, so consumers read one set of guarantees.
func TestInterfaceGuaranteesMovedVerbatim(t *testing.T) {
	for name := range migrated {
		old := bundleDir(t, filepath.Join(published, name))
		iface := bundleDir(t, filepath.Join(tree, "interfaces", name))
		offering := bundleDir(t, filepath.Join(tree, "offerings", name))
		if *iface.State != *old.State || offering.State == nil || *offering.State != *old.State {
			t.Errorf("%s: interface state %+v, offering %+v, published %+v", name, iface.State, offering.State, old.State)
		}
		var want []contract.ReadinessClaim
		for _, c := range old.Readiness.Claims {
			if !strings.HasPrefix(c.ID, "setup-") {
				want = append(want, c)
			}
		}
		if !slices.EqualFunc(iface.Readiness.Claims, want, func(a, b contract.ReadinessClaim) bool {
			return a.ID == b.ID && a.Category == b.Category && a.Description == b.Description && a.Weight == b.Weight
		}) || *iface.Readiness.MinScore != *old.Readiness.MinScore {
			t.Errorf("%s: interface readiness %+v, published %+v", name, iface.Readiness.Claims, want)
		}
	}
}

// TestInterfaceOutputsPinned: each interface's outputs are what every
// Composition of its 1.0.0 offering wrote: the connection Secret keys and
// the status paths, required where every Composition writes them.
func TestInterfaceOutputsPinned(t *testing.T) {
	want := map[string]string{
		"postgresql": "keys [uri host port dbname user password]; status secretName! restored!(restore)",
		"vcluster":   "keys [kubeconfig]; status kubeconfigSecret! cluster.oidcIssuer! cluster.uid cluster.memberKeyID expiresAt",
		"model":      "keys []; status endpoint! model! audience!",
	}
	for name, w := range want {
		o := bundleDir(t, filepath.Join(tree, "interfaces", name)).Interface.Outputs
		var status []string
		for _, s := range o.Status {
			p := s.Path
			if s.Required {
				p += "!"
			}
			if s.Echoes != "" {
				p += "(" + s.Echoes + ")"
			}
			status = append(status, p)
		}
		if got := "keys [" + strings.Join(o.Keys, " ") + "]; status " + strings.Join(status, " "); got != w {
			t.Errorf("%s: outputs %s, want %s", name, got, w)
		}
	}
}

// readJSON decodes the JSON object in path.
func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return m
}
