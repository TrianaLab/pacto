package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDemoOfferingImplementsTheCatalogInterface: postgresql 17.2.0
// implements the catalog's postgresql interface, its producers.yaml pins
// resolve inside the demo snapshot, and its three bindings read each
// conformance state: cloudnativepg 1.1.0 conformant by default,
// cloudnativepg 1.1.1 not conformant in test (its live leg failed) and
// awsRds unknown in prod (no proof is attached).
func TestDemoOfferingImplementsTheCatalogInterface(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	im := q.OfferingImplementation("postgresql")
	if im == nil {
		t.Fatal("postgresql implements no interface")
	}
	if !im.Interface.Read || im.Interface.Name != "postgresql" || im.Interface.Category != "database" || im.Interface.Family != "relational" {
		t.Errorf("interface = %+v, want the read postgresql interface, database/relational", im.Interface)
	}
	if im.Unread != "" {
		t.Errorf("producers file unread: %s", im.Unread)
	}
	want := map[string][2]string{"": {"cloudnativepg", fleet.ConformanceConformant}, "test": {"cloudnativepg", fleet.ConformanceNotConformant},
		"prod": {"awsRds", fleet.ConformanceUnknown}}
	if len(im.Adapters) != len(want) {
		t.Fatalf("adapters = %+v, want %d bindings", im.Adapters, len(want))
	}
	for _, b := range im.Adapters {
		w, ok := want[b.Environment]
		if !ok || b.Adapter != w[0] || b.Conformance.State != w[1] {
			t.Errorf("binding %s = adapter %q %s (%s), want %v", b.At, b.Adapter, b.Conformance.State, b.Conformance.Reason, w)
		}
	}
	assertCatalogRows(t, q)
}

// assertCatalogRows: the catalog lists the postgresql interface and its two
// adapters, and every other starter interface and adapter (18 and 24).
func assertCatalogRows(t *testing.T, q *fleet.Query) {
	t.Helper()
	rows, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindInterface, fleet.KindAdapter}})
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[fleet.EntityKind]int{}
	for _, r := range rows.Entities {
		kinds[r.Kind]++
	}
	if kinds[fleet.KindInterface] != 18 || kinds[fleet.KindAdapter] != 24 {
		t.Errorf("catalog rows = %v, want 18 interfaces and 24 adapters", kinds)
	}
}

// TestDemoStarterOfferingsAreBuilt: every starter offering the platform
// imported implements its starter interface, which Pacto reads, and binds an
// adapter in every environment; it records the starter catalog it came from.
func TestDemoStarterOfferingsAreBuilt(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	for _, n := range []string{"agent-sandbox", "backup", "bucket", "cache", "certificate", "dns-record", "http-route", "model", "observability", "oidc-auth", "pacto", "queue", "secrets-store", "vcluster"} {
		im := q.OfferingImplementation(n)
		if im == nil || !im.Interface.Read || im.Interface.Name != n || im.Unread != "" {
			t.Errorf("%s: implementation = %+v, want its read starter interface", n, im)
			continue
		}
		if !slices.ContainsFunc(im.Adapters, func(b fleet.AdapterBinding) bool { return b.Environment == "" && b.Adapter != "" }) {
			t.Errorf("%s: adapters = %+v, want a default adapter for every environment", n, im.Adapters)
		}
		if got := q.ImportedFrom(starterCatalog); !slices.ContainsFunc(got, func(k fleet.ServiceKey) bool { return strings.HasSuffix(string(k), n) }) {
			t.Errorf("%s: not imported from %s (%v)", n, starterCatalog, got)
		}
	}
}

// TestDemoOfferingBindingEdit: Change adapter plans postgresql's next patch
// with the binding path set on its producers.yaml, from the fleet's current
// revision, and the tab publishes no binding: the plan needs no person (the
// platform map the kernel reads says every environment offers it), so the
// one write gate hands it to the planner, which refuses it: nobody signs in
// the demo (PersonSigningUnavailable), and nothing is written.
func TestDemoOfferingBindingEdit(t *testing.T) {
	w, ref := bindingWriter(t), cnpgRef
	p, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindOffering, Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"adapters.test.ref": ref}}})
	if err != nil {
		t.Fatal(err)
	}
	if prod := string(p.Files["producers.yaml"]); !strings.Contains(prod, "test:\n    ref: "+ref) || !strings.Contains(string(p.Declarations), "version: 17.2.1") {
		t.Fatalf("plan:\n%s\n%s", p.Declarations, prod)
	}
	if len(p.NeedsPerson) != 0 {
		t.Fatalf("a binding whose environments all offer it needs no person: %v", p.NeedsPerson)
	}
	_, _, err = w.Publish(nil, nil, p, "")
	if r, ok := refusal.As(err); !ok || r.Code != refusal.PersonSigningUnavailable || !strings.Contains(r.Message, "nobody signs in the demo") {
		t.Fatalf("publish: %v", err)
	}
	if _, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindOffering, Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"adapter": ""}}}); err == nil || !strings.Contains(err.Error(), "names no digest") {
		t.Fatalf("an empty default adapter: %v", err)
	}
	// builder round 10 B7: the cloud accounts the offering's claims may reach are one path of its binding
	acc, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindOffering, Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"allowedAccounts": []any{"123456789012"}}}})
	if err != nil || !strings.Contains(string(acc.Files["producers.yaml"]), "allowedAccounts:\n  - \"123456789012\"") {
		t.Fatalf("%v\n%s", err, acc.Files["producers.yaml"])
	}
}

// TestDemoOfferingBindingSwitchDropsUndeclared (builder round 10 B6): prod
// leaving Amazon RDS, for cloudnativepg or the default adapter, drops the RDS
// network values with a note each, the one rule the app's binding planner
// applies too (block.DropUndeclared).
func TestDemoOfferingBindingSwitchDropsUndeclared(t *testing.T) {
	w, ref := bindingWriter(t), cnpgRef
	for _, set := range []map[string]any{{"adapters.prod.ref": ref}, {"adapters.prod.ref": nil}} {
		p, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindOffering, Name: "postgresql", Edit: &block.Edit{Set: set}})
		if err != nil || strings.Contains(string(p.Files["producers.yaml"]), "region") {
			t.Fatalf("%v: %v\n%s", set, err, p.Files["producers.yaml"])
		}
		var at []string
		for _, n := range p.Notes {
			if n.Code == refusal.ParameterNotDeclared {
				at = append(at, n.Path)
			}
		}
		if !slices.Equal(at, []string{"adapters.prod.values.region", "adapters.prod.values.securityGroups", "adapters.prod.values.subnetGroup"}) {
			t.Fatalf("%v: %+v", set, p.Notes)
		}
	}
}

// cnpgRef is the cloudnativepg adapter the binding tests switch to.
const cnpgRef = "oci://ghcr.io/trianalab/pacto/catalog/adapters/postgresql-cloudnativepg@sha256:618e95395372459ba036a8cec7c8e3c0ee06254968da9d02bcbc72cba1856f8a"

// bindingWriter is the tab's block writer over the demo fleet.
func bindingWriter(t *testing.T) demoBlockWriter {
	t.Helper()
	snap, byRef, err := buildDemoFleet(bundlesFS(t), mustPartners(t))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	return demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
}

func mustPartners(t *testing.T) *EmbedSource {
	t.Helper()
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	return partners
}

// TestDemoStarterIsTheShippedCatalog: the demo's starter copy is byte for
// byte the catalog Pacto ships (catalog/starter), so it never drifts from it.
func TestDemoStarterIsTheShippedCatalog(t *testing.T) {
	n := 0
	err := fs.WalkDir(embeddedStarter, "starter", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		n++
		got, _ := fs.ReadFile(embeddedStarter, p)
		want, err := os.ReadFile(filepath.Join("..", "..", "catalog", filepath.FromSlash(p)))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s differs from catalog/%s (%v): copy it again", p, p, err)
		}
		return nil
	})
	if err != nil || n < 100 {
		t.Fatalf("walked %d files: %v", n, err)
	}
}

// TestDemoAttachments: the pairs GET /api/block/attachments answers on the
// demo put a backup on postgresql 17.2.0 through its core backup input and
// a certificate on it through cloudnativepg's tls.certificate, in every
// environment that binds cloudnativepg (by default and in test) and not in
// prod, where Amazon RDS takes none.
func TestDemoAttachments(t *testing.T) {
	pairs := fleet.NewQuery(demoFleet(t)).Attachments()
	for _, want := range []fleet.AttachPair{
		{Attachable: "backup", Target: "postgresql", Input: "backup", Hint: true},
		{Attachable: "certificate", Target: "postgresql", Input: "extensions.cloudnativepg.tls.certificate", Environments: []string{fleet.AnyEnvironment, "test"}},
	} {
		if !slices.ContainsFunc(pairs, func(p fleet.AttachPair) bool { return reflect.DeepEqual(p, want) }) {
			t.Errorf("no pair %+v in %+v", want, pairs)
		}
	}
	for _, p := range pairs {
		t.Logf("%s -> %s at %s %v hint=%v", p.Attachable, p.Target, p.Input, p.Environments, p.Hint)
	}
}
