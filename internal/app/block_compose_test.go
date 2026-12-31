package app

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// composeEnv is catEnv holding two offerings, postgresql (storageGi and
// version) and http-route (host and gateway), each signed by the vendor.
type composeEnv struct {
	*catEnv
	pg, route string // pinned oci:// references
}

func newComposeEnv(t *testing.T) *composeEnv {
	t.Helper()
	e := &composeEnv{catEnv: newCatEnv(t, false)}
	push := func(name, props string) string {
		repo := e.registry + "/" + name
		return "oci://" + repo + "@" + e.pushFiles(t, repo, "1.0.0", map[string][]byte{
			DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: " + name + ", version: 1.0.0, owner: {team: platform}, offering: " + name + "}\n" +
				"configurations:\n  - {name: provisioning, schema: core.json, required: true}\n"),
			"core.json": []byte(`{"type":"object","additionalProperties":false,"properties":{` + props + `}}`)}, e.vendor)
	}
	e.pg = push("postgresql", `"storageGi":{"type":"integer","default":10},"version":{"type":"string","default":"16"}`)
	e.route = push("http-route", `"host":{"type":"string"},"gateway":{"type":"string"}`)
	return e
}

func (e *composeEnv) ctx(t *testing.T) context.Context {
	return WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Registry: e.registry, Signing: declareSigning{Key: e.signKey}}})
}

// composeChange is the change that plans the composed offering name of parts.
func composeChange(name string, parts ...map[string]any) block.Change {
	list := make([]any, len(parts))
	for i, p := range parts {
		list[i] = p
	}
	return block.Change{Kind: block.KindOffering, Name: name, Owner: "platform", Edit: &block.Edit{Set: map[string]any{block.PartsPath: list}}}
}

// TestComposedOfferingPlansAndAServiceClaimsItsParts (D3): an offering
// planned with parts pins each part (a bare offering name to its newest
// digest), publishes signed with no adapter, and a service that adds it
// claims one configuration per part, <claim>-<part> with partOf: the
// composer's values under the service's, and a value for a field the
// composer did not leave open refused ParameterHidden.
func TestComposedOfferingPlansAndAServiceClaimsItsParts(t *testing.T) {
	e := newComposeEnv(t)
	ctx := e.ctx(t)
	pl := offeringPlanner{e.svc}
	c := composeChange("data",
		map[string]any{"name": "db", "ref": "postgresql", "values": map[string]any{"storageGi": 20}, "open": []any{"storageGi"}},
		map[string]any{"name": "route", "ref": e.route, "values": map[string]any{"gateway": "edge"}, "open": []any{"host"}})
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if decl := string(p.Declarations); !strings.Contains(decl, e.pg) || !strings.Contains(decl, e.route) || strings.Contains(decl, "implements") ||
		!reflect.DeepEqual(p.Parts, map[string][]string{"data": {"db", "route"}}) {
		t.Fatalf("%+v\n%s", p.Parts, p.Declarations)
	}
	if _, ok := p.Files["producers.yaml"]; ok {
		t.Fatalf("a composed offering binds no adapter: %v", p.Files)
	}
	p.Change = c
	ref, err := pl.Publish(ctx, p, block.Approval{})
	if err != nil || ref.Version != "1.0.0" {
		t.Fatalf("%+v %v", ref, err)
	}
	b, err := e.reg.Pull(t.Context(), ref.Repo+"@"+ref.Digest)
	if err != nil || len(b.Contract.Service.Parts) != 2 || b.Contract.Service.Parts[0].Ref != e.pg {
		t.Fatalf("the published offering: %+v %v", b, err)
	}

	claim := func(values map[string]any) (map[string]any, error) {
		return e.svc.offeringNames(ctx, e.registry, map[string]any{"add_configuration_refs": []any{
			map[string]any{"name": "data", "ref": "data", "values": values}}})
	}
	set, err := claim(map[string]any{"db": map[string]any{"storageGi": 50}, "route": map[string]any{"host": "shop.acme.io"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []any{
		map[string]any{"name": "data-db", "ref": e.pg, "values": map[string]any{"storageGi": 50}, "partOf": "data"},
		map[string]any{"name": "data-route", "ref": e.route, "values": map[string]any{"gateway": "edge", "host": "shop.acme.io"}, "partOf": "data"},
	}
	if !reflect.DeepEqual(set["add_configuration_refs"], want) {
		t.Fatalf("%#v", set["add_configuration_refs"])
	}
	_, err = claim(map[string]any{"db": map[string]any{"version": "15"}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ParameterHidden || r.Path != "edit.add_configuration_refs[0].values.db.version" {
		t.Fatalf("a field the composer did not leave open: %v", err)
	}
	_, err = claim(map[string]any{"cache": map[string]any{"size": 1}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ParameterNotDeclared || r.Path != "edit.add_configuration_refs[0].values.cache" {
		t.Fatalf("a part the offering does not have: %v", err)
	}
}

// TestComposedOfferingRefusals (D3): an open field the part does not
// declare, a part that holds the offering itself, and a comma in
// implements, whose next step names parts.
func TestComposedOfferingRefusals(t *testing.T) {
	e := newComposeEnv(t)
	ctx := e.ctx(t)
	pl := offeringPlanner{e.svc}
	route := map[string]any{"name": "route", "ref": e.route}
	_, err := pl.Plan(ctx, composeChange("data", map[string]any{"name": "db", "ref": e.pg, "open": []any{"replicas"}}, route))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ParameterNotDeclared || r.Path != "parts[0].open[0]" {
		t.Fatalf("an open field the part lacks: %v", err)
	}
	c := composeChange("data", map[string]any{"name": "db", "ref": e.pg}, route)
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = c
	ref, err := pl.Publish(ctx, p, block.Approval{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = pl.Plan(ctx, composeChange("data", map[string]any{"name": "self", "ref": "oci://" + ref.Repo + "@" + ref.Digest}, route))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.BlockCycle || r.Path != "parts[0].ref" {
		t.Fatalf("a part that holds the offering: %v", err)
	}
	_, err = pl.Plan(ctx, bindingChange("stack", map[string]any{implementsPath: "postgresql,cache"}))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || !strings.Contains(r.CLI, "parts=") || strings.Contains(r.Message, "not in this release") {
		t.Fatalf("a comma in implements: %+v %v", r, err)
	}
}

// TestComposedOfferingThroughTheKernel (D3): the kernel plans a composed
// offering as `pacto block plan offering/<name> --set parts=[...]` does:
// no producer of its own is asked for, and the plan says what it creates
// and each part, so Review states the plan alone.
func TestComposedOfferingThroughTheKernel(t *testing.T) {
	e := newComposeEnv(t)
	c := composeChange("data",
		map[string]any{"name": "db", "ref": e.pg, "values": map[string]any{"storageGi": 20}, "open": []any{"storageGi"}},
		map[string]any{"name": "route", "ref": e.route})
	c.Registry = e.registry
	p, err := e.svc.BlockKernel().PlanChange(e.ctx(t), c)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Create data, owned by platform, one offering teams request for its parts", "Part db, a postgresql, with the values it sets; teams fill storageGi", "Part route, a http-route"}
	if !reflect.DeepEqual(p.Says, want) || len(p.Refusals) > 0 {
		t.Fatalf("%q %+v", p.Says, p.Refusals)
	}
}
