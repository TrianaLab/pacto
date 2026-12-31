package main

import (
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// offeringRef is the pinned reference byRef holds the offering name at.
func offeringRef(t *testing.T, byRef map[string]*contract.Bundle, name string) string {
	t.Helper()
	var refs []string
	for ref, b := range byRef {
		if b.Contract != nil && b.Contract.Service.Name == name && b.Contract.Service.Offering == name && strings.Contains(ref, "@sha256:") {
			refs = append(refs, ref)
		}
	}
	if len(refs) == 0 {
		t.Fatalf("the tab holds no offering %s", name)
	}
	slices.Sort(refs)
	return refs[len(refs)-1]
}

// TestDemoComposedOffering (D3): Combine plans an offering of offerings in
// the tab as the app plans it, with parts and no adapter; a person
// publishes it and teams can request it, and a service that adds it claims
// one configuration per part, <claim>-<part> with partOf.
func TestDemoComposedOffering(t *testing.T) {
	snap, byRef, err := buildDemoFleet(bundlesFS(t), mustPartners(t))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	pg, route := offeringRef(t, byRef, "postgresql"), offeringRef(t, byRef, "http-route")
	var revs []fleet.RawRevision
	tab := &tabPublished{onRevision: func(r fleet.RawRevision) error { revs = append(revs, r); return nil }}
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q }), who: func(*http.Request) string { return "pat@example.com" }, tab: tab}
	c := block.Change{Kind: block.KindOffering, Name: "data-stack", Owner: "platform", Edit: &block.Edit{Set: map[string]any{block.PartsPath: []any{
		map[string]any{"name": "db", "ref": pg, "open": []any{"storageGi"}},
		map[string]any{"name": "web", "ref": route},
	}}}}
	p, intent, err := w.Plan(nil, nil, c)
	if err != nil || intent == "" || !strings.Contains(string(p.Declarations), "parts:") || strings.Contains(string(p.Declarations), "implements") {
		t.Fatalf("plan: %v (intent %q)\n%s", err, intent, p.Declarations)
	}
	if _, draft, err := w.Publish(nil, nil, p, ""); err != nil || draft || len(revs) != 1 {
		t.Fatalf("publish: %v %v (%d revisions)", draft, err, len(revs))
	}
	snap, byRef, err = buildDemoFleet(bundlesFS(t), mustPartners(t), revs...)
	if err != nil {
		t.Fatal(err)
	}
	l, err := fleet.NewQuery(snap).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Consumable: true})
	if err != nil || !slices.ContainsFunc(l.Entities, func(e fleet.EntityRef) bool { return e.Key == "data-stack" }) {
		t.Fatalf("data-stack is not requestable after a person published it: %v", err)
	}
	pl := demoServicePlanner{q: func() *fleet.Query { return fleet.NewQuery(snap) }, byRef: byRef}
	got, err := pl.claimParts(block.Change{Kind: block.KindService, Name: "shop", Edit: &block.Edit{Set: map[string]any{"add_configuration_refs": []any{
		map[string]any{"name": "data", "ref": offeringRef(t, byRef, "data-stack"), "required": true}}}}})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range got.Edit.Set["add_configuration_refs"].([]any) {
		m := e.(map[string]any)
		if m["partOf"] != "data" || m["required"] != true {
			t.Errorf("%v", m)
		}
		names = append(names, m["name"].(string))
	}
	if !reflect.DeepEqual(names, []string{"data-db", "data-web"}) {
		t.Fatalf("claimed %v", names)
	}
}

// TestDemoCombineOverHTTP (D3): the Combine result's call over the tab's
// HTTP API, as the dashboard sends it: parts named by the pinned refs the
// consumable offerings' snippets serve, planned and published as one
// offering; a service then adds it and its plan claims each part.
func TestDemoCombineOverHTTP(t *testing.T) {
	h, _ := reachDemo(t)
	var l struct {
		Entities []struct {
			Label      string `json:"label"`
			Consumable *struct {
				Providers []struct {
					Snippet struct {
						YAML string `json:"yaml"`
					} `json:"snippet"`
				} `json:"providers"`
			} `json:"consumable"`
		} `json:"entities"`
	}
	pinned := regexp.MustCompile(`configurations:\n  - name: \S+\n    ref: (oci://\S+@sha256:[0-9a-f]{64})`)
	getJSON(t, h, "/api/fleet/entities?kinds=offering&consumable=true&limit=200", &l)
	// the pinned ref the offering's configuration entry names, the one the builder's Combine sends
	refOf := func(name string) string {
		for _, e := range l.Entities {
			if e.Label == name && e.Consumable != nil && len(e.Consumable.Providers) > 0 {
				if m := pinned.FindStringSubmatch(e.Consumable.Providers[0].Snippet.YAML); m != nil {
					return m[1]
				}
			}
		}
		t.Fatalf("no consumable %s", name)
		return ""
	}
	change := dashboard.BlockChangeInput{Kind: "offering", Name: "payments-stack", Owner: "platform", Edit: map[string]any{block.PartsPath: []any{
		map[string]any{"name": "postgresql", "ref": refOf("postgresql"), "values": map[string]any{"class": "small"}, "open": []any{"storageGi"}},
		map[string]any{"name": "cache", "ref": refOf("cache")},
	}}}
	if v := publishChange(t, h, change); v == "" {
		t.Fatal("published no version")
	}
	getJSON(t, h, "/api/fleet/entities?kinds=offering&consumable=true&limit=200", &l)
	var plan struct {
		Declarations string `json:"declarations"`
	}
	post(t, h, "/api/block/plan", dashboard.BlockChangeInput{Kind: "service", Name: "payments-webhooks", Edit: map[string]any{"add_configuration_refs": []any{
		map[string]any{"name": "stack", "ref": refOf("payments-stack"), "required": true, "values": map[string]any{"postgresql": map[string]any{"storageGi": 20}}}}}}, &plan)
	for _, want := range []string{"name: stack-postgresql", "name: stack-cache", "partOf: stack"} {
		if !strings.Contains(plan.Declarations, want) {
			t.Fatalf("want %q in\n%s", want, plan.Declarations)
		}
	}
}
