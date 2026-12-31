package main

import (
	"errors"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDemoServiceLifecycle: the tab's kernel plans the Deprecate, Retire
// and Delete claim dialogs of a service page from its current revision, as
// the app's planner does from the newest published one: retiring a version
// some consumer accepts alone is VersionInUse naming it, and a publish
// answers what a live host answers.
func TestDemoServiceLifecycle(t *testing.T) {
	partners, err := NewEmbedSource(treeFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
	retire := block.Change{Kind: block.KindService, Name: "payments", Action: block.ActionRetire, Version: "2.1.0"}
	// The tab's fleet is read in part by design and holds every service
	// there is: VersionInUse names the consumer that exists, never a gap.
	_, _, err = w.Plan(nil, nil, retire)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.VersionInUse || !strings.Contains(r.Message, "checkout") || strings.Contains(r.Message, "could not be read") {
		t.Fatalf("retire: want VersionInUse naming checkout: %v", err)
	}
	deprecate := block.Change{Kind: block.KindService, Name: "payments", Edit: &block.Edit{Set: map[string]any{"service.lifecycle.deprecated": "2026-12-03"}}}
	p, _, err := w.Plan(nil, nil, deprecate)
	if err != nil || !strings.Contains(string(p.Declarations), "deprecated: \"2026-12-03\"") || !strings.Contains(string(p.Declarations), `pactoVersion: "2.4"`) {
		t.Fatalf("deprecate: %s %v", p.Declarations, err)
	}
	if _, _, err := w.Publish(nil, nil, p, ""); err == nil || !strings.Contains(err.Error(), "pacto publish") {
		t.Fatalf("publish: %v", err)
	}
	if _, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindService, Name: "nobody", Edit: deprecate.Edit}); err == nil {
		t.Fatal("a service the fleet does not show planned")
	}
}

// TestDemoServiceNobodyUsesRetires: the tab's fleet is read in part by
// design, yet a service version nobody uses retires: who uses it is every
// consumer the fleet shows, never unknown.
func TestDemoServiceNobodyUsesRetires(t *testing.T) {
	partners, err := NewEmbedSource(treeFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	if fleet.ReadGap(snap) == "" {
		t.Fatal("the tab's fleet is no longer read in part: this test proves nothing")
	}
	uses := demoUses(func() *fleet.Query { return q })
	free := ""
	for _, key := range slices.Sorted(maps.Keys(snap.Services)) {
		domain, name := fleet.ParseServiceKey(key)
		if u, err := fleet.BlockUses(snap, block.KindService, block.Ref{Repo: path.Join(domain, name)}); len(u) == 0 && errors.Is(err, fleet.ErrReadInPart) {
			free = name
			break
		}
	}
	if u, err := uses(nil, block.KindService, block.Ref{Repo: "demo.pacto.local/" + free}); free == "" || len(u) != 0 || err != nil {
		t.Fatalf("a service nobody uses (%q): %+v %v", free, u, err)
	}
}

// TestDemoOfferingRetire: retiring an offering in use plans its next
// version, deprecated and sunset, from its current revision: its users keep
// running, so what uses it never refuses the retire; a publish answers
// that nobody signs in the demo, so it is held as a person's pending draft
// (block.Decide, R12-13), naming DestructiveNeedsPerson, and nothing is written.
func TestDemoOfferingRetire(t *testing.T) {
	partners, err := NewEmbedSource(treeFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
	p, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindOffering, Name: "postgresql", Action: block.ActionRetire, Version: "17.0.1"})
	if err != nil || !strings.Contains(string(p.Declarations), "sunset:") || p.IntentDigest == "" {
		t.Fatalf("retire: %s %v", p.Declarations, err)
	}
	// nobody signs in the demo: the one write gate (block.Decide) holds the retire as a person's pending draft
	var held *block.HeldForPerson
	if _, _, err := w.Publish(nil, nil, p, ""); !errors.As(err, &held) || !slices.Contains(held.Plan.NeedsPerson, refusal.DestructiveNeedsPerson) {
		t.Fatalf("publish: %v", err)
	}
}

// TestDemoCatalogInUse: removing the catalog postgresql-ha was imported from
// is refused with CatalogInUse, and no planner is needed to say so; the
// tab's fleet is read in part, so what uses it is unknown, never "nothing".
func TestDemoCatalogInUse(t *testing.T) {
	partners, err := NewEmbedSource(treeFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
	_, _, err = w.Plan(nil, nil, block.Change{Kind: block.KindCatalog, Name: demoImportCatalog, Action: block.ActionDelete})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.CatalogInUse {
		t.Fatalf("want CatalogInUse: %v", err)
	}
	snap.Completeness, snap.Limitations = fleet.CompletenessComplete, nil
	uses, err := fleet.BlockUses(snap, block.KindCatalog, block.Ref{Repo: demoImportCatalog})
	if err != nil || len(uses) == 0 || uses[0].Service != demoKeySigned {
		t.Fatalf("uses: %+v %v", uses, err)
	}
}

// TestDemoContractEdits: the next version of a published offering or golden
// path that sets its summary or owner plans from its current revision, as
// the app's planners do; publishing it happens from the block's folder.
func TestDemoContractEdits(t *testing.T) {
	partners, err := NewEmbedSource(treeFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
	for _, c := range []block.Change{
		{Kind: block.KindOffering, Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"service.summary": "Managed PostgreSQL, edited"}}},
		{Kind: block.KindGoldenPath, Name: "http-service", Edit: &block.Edit{Set: map[string]any{"service.owner.team": "platform-e2e"}}},
	} {
		p, _, err := w.Plan(nil, nil, c)
		want := "Managed PostgreSQL, edited"
		if c.Kind == block.KindGoldenPath {
			want = "team: platform-e2e"
		}
		if err != nil || !strings.Contains(string(p.Declarations), want) {
			t.Fatalf("%s: %s %v", c.Kind, p.Declarations, err)
		}
	}
}

// TestDemoRequest (#600 M16 phase 10): the tab plans a request from
// Offerings as the app's pacto_edit engine plans it: the service's next
// minor version with the dependency and the configuration added, an
// environment's values in its file; asking again for an offering it already
// uses is refused, and a person's publish folds the next revision in.
func TestDemoRequest(t *testing.T) {
	w, folded := newDemoRequestWriter(t)
	set := map[string]any{
		"add_dependencies":       demoRequestPostgres,
		"add_configuration_refs": []any{map[string]any{"name": "database", "ref": "oci://ghcr.io/trianalab/pacto/postgresql:17.1.0", "required": true, "values": map[string]any{"size": "medium"}}},
		"add_environments":       []any{map[string]any{"name": "test", "file": "environments/test.yaml"}},
		"set_environment_values": []any{map[string]any{"environment": "test", "configuration": "database", "values": map[string]any{"size": "small"}}},
	}
	p, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindService, Name: "payments-api", Edit: &block.Edit{Set: set}})
	d := string(p.Declarations)
	if err != nil || !strings.Contains(d, "version: 4.3.0") || !strings.Contains(d, "compatibility: ^17.0.0") || !strings.Contains(d, "size: medium") || !strings.Contains(d, "file: environments/test.yaml") {
		t.Fatalf("plan: %s %v", d, err)
	}
	if got := string(p.Files["environments/test.yaml"]); !strings.Contains(got, "database:\n    size: small") {
		t.Fatalf("test values: %q", got)
	}
	ref, draft, err := w.Publish(nil, nil, p, "")
	if err != nil || draft || len(*folded) != 1 || (*folded)[0].Bundle.Contract.Service.Version != "4.3.0" || ref.Version != "4.3.0" {
		t.Fatalf("publish: %v %v %v %d", ref, draft, err, len(*folded))
	}
}

// TestDemoRequestFromInvalidRelease: a published release whose contract reads Invalid (obs-trial left its stack's bucket
// unset) is the one a change starts from, the change that fills the need included; the fleet's current revision, which
// skips a revision that does not validate, never decides whether a plan has one to start from.
func TestDemoRequestFromInvalidRelease(t *testing.T) {
	w, _ := newDemoRequestWriter(t)
	_, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindService, Name: obsTrial, Edit: &block.Edit{Set: map[string]any{"domain": "platform"}}})
	if err != nil && strings.Contains(err.Error(), "no published revision") {
		t.Fatalf("obs-trial has a published release to start from: %v", err)
	}
}

var demoRequestPostgres = []any{map[string]any{"name": "postgresql", "ref": "oci://ghcr.io/trianalab/pacto/postgresql", "required": true, "compatibility": "^17.0.0"}}

// newDemoRequestWriter builds the tab's block writer over the demo fleet and
// returns it with the revisions a publish folds in.
func newDemoRequestWriter(t *testing.T) (demoBlockWriter, *[]fleet.RawRevision) {
	t.Helper()
	partners, err := NewEmbedSource(treeFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	folded := &[]fleet.RawRevision{}
	return demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q }), who: func(*http.Request) string { return "alice@acme.io" },
		tab: &tabPublished{onRevision: func(r fleet.RawRevision) error { *folded = append(*folded, r); return nil }}}, folded
}

// TestDemoRequestRefusesSecond: asking again for an offering the service
// already uses is refused with a pointer to its settings.
func TestDemoRequestRefusesSecond(t *testing.T) {
	w, _ := newDemoRequestWriter(t)
	again := block.Change{Kind: block.KindService, Name: "gift-cards", Edit: &block.Edit{Set: map[string]any{"add_dependencies": demoRequestPostgres}}}
	if _, _, err := w.Plan(nil, nil, again); err == nil || !strings.Contains(err.Error(), "change its settings") {
		t.Fatalf("a second postgresql planned: %v", err)
	}
}

// TestDemoRequestDetach: the builder's Detach of a configuration a service
// uses plans in the tab as its next version without it.
func TestDemoRequestDetach(t *testing.T) {
	w, _ := newDemoRequestWriter(t)
	p, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindService, Name: "gift-cards", Edit: &block.Edit{Set: map[string]any{"remove_configuration_refs": []any{"database"}}}})
	if d := string(p.Declarations); err != nil || strings.Contains(d, "name: database") {
		t.Fatalf("plan: %s %v", d, err)
	}
}

// TestDemoRequestDetachEnvValues: a detached configuration leaves the
// environment values files with it, so the next version stays valid.
func TestDemoRequestDetachEnvValues(t *testing.T) {
	files := map[string][]byte{contractFile: []byte("pactoVersion: \"2.4\"\nservice:\n  name: shop\n  version: 1.0.0\nconfigurations:\n  - name: route\n    ref: oci://r/route:1.0.0\nenvironments:\n  - name: test\n    file: environments/test.yaml\n"),
		"environments/test.yaml": []byte("route:\n  host: a.example.com\nother:\n  x: 1\n")}
	p, err := requestDraft(files, block.Change{Kind: block.KindService, Name: "shop", Edit: &block.Edit{Set: map[string]any{"remove_configuration_refs": []any{"route"}}}}, nil, nil)
	if got := string(p.Files["environments/test.yaml"]); err != nil || strings.Contains(got, "route") || !strings.Contains(got, "other") || strings.Contains(string(p.Declarations), "name: route") {
		t.Fatalf("plan: %q %s %v", got, p.Declarations, err)
	}
}

// TestDemoRequestOwnFields (cold test 5 C12): the builder's edit of a
// service's own fields (owner, domain and interfaces) plans in the tab as
// pacto_edit plans it.
func TestDemoRequestOwnFields(t *testing.T) {
	w, _ := newDemoRequestWriter(t)
	set := map[string]any{"owner": "billing", "domain": "finance", "remove_interfaces": []any{"none-such"},
		"add_interfaces": []any{map[string]any{"name": "rpc", "type": "grpc", "port": 9090}}}
	p, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindService, Name: "payments-api", Edit: &block.Edit{Set: set}})
	d := string(p.Declarations)
	if err != nil || !strings.Contains(d, "team: billing") || !strings.Contains(d, "domain: finance") || !strings.Contains(d, "name: rpc") || !strings.Contains(d, "port: 9090") || !strings.Contains(d, "ref: interfaces/rpc.yaml") {
		t.Fatalf("plan: %s %v", d, err)
	}
	if p.Files["interfaces/rpc.yaml"] == nil {
		t.Fatal("the new interface has no spec file")
	}
}

// TestDemoRequestTemplate (composable blocks Phase 11): the combine flow's
// edit sets a template, which makes the service a golden path new services
// start from; clear drops it again.
func TestDemoRequestTemplate(t *testing.T) {
	w, _ := newDemoRequestWriter(t)
	plan := func(tmpl map[string]any) string {
		t.Helper()
		p, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindService, Name: "payments-api", Edit: &block.Edit{Set: map[string]any{"template": tmpl}}})
		if err != nil {
			t.Fatal(err)
		}
		return string(p.Declarations)
	}
	if d := plan(map[string]any{}); !strings.Contains(d, "template: {}") {
		t.Fatalf("no template: %s", d)
	}
	if d := plan(map[string]any{"plugins": []any{map[string]any{"name": "dockerfile"}}}); !strings.Contains(d, "name: dockerfile") {
		t.Fatalf("no plugin: %s", d)
	}
	if d := plan(map[string]any{"clear": true}); strings.Contains(d, "template:") {
		t.Fatalf("a cleared template stays: %s", d)
	}
}

// TestDemoScratchDomain (cold test 5 C12): a scratch start's domain lands on
// the new service's first version in the tab too.
func TestDemoScratchDomain(t *testing.T) {
	w, _ := newDemoRequestWriter(t)
	c := block.Change{Kind: block.KindService, Name: "e2e-dom", Owner: "payments", Start: &block.Start{Scratch: &block.Scratch{Domain: "payments", Interfaces: []block.InlineInterface{{Name: "api", Port: 8080, Protocol: "http"}}}}}
	if p, _, err := w.Plan(nil, nil, c); err != nil || !strings.Contains(string(p.Declarations), "domain: payments") {
		t.Fatalf("plan: %s %v", p.Declarations, err)
	}
	c.Start.Scratch.Domain = "Not A Slug"
	if _, _, err := w.Plan(nil, nil, c); err == nil {
		t.Fatal("a domain that is no slug planned")
	}
}
