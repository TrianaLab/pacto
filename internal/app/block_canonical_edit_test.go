package app

import (
	"encoding/json"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// starterDir is the starter catalog's folder rel.
func starterDir(rel string) string { return filepath.Join("..", "..", "catalog", "starter", rel) }

// TestInterfaceCoreEditPublishes: a property set on a published
// interface's core lands in its core schema and on the spec of its
// embedded XRD, so the interface-core suite still passes; the edit is
// graded against the revision it edits, raised to the version it needs and
// published signed. A core it cannot find is ArgumentInvalid at the path.
func TestInterfaceCoreEditPublishes(t *testing.T) {
	e := newRevisionEnv(t)
	repo := e.registry + "/cache"
	e.pushFiles(t, repo, "1.0.0", dirFiles(t, starterDir("interfaces/cache")), e.vendor)
	ctx := e.ctx(t, nil)
	k := e.svc.BlockKernel()
	c := block.Change{Kind: block.KindInterface, Name: "cache", Edit: &block.Edit{Set: map[string]any{
		"core.properties.maxClients": map[string]any{"type": "integer", "minimum": 1, "default": 100, "x-pacto-tier": "tunable"},
		"summary":                    "A cache with a client ceiling",
	}}}
	p, err := k.PlanChange(ctx, c)
	if err != nil || len(p.Refusals) != 0 {
		t.Fatalf("%v %v", p.Refusals, err)
	}
	var core map[string]any
	if err := json.Unmarshal(p.Files["configuration/provisioning.schema.json"], &core); err != nil || core["properties"].(map[string]any)["maxClients"] == nil {
		t.Fatalf("the core: %s %v", p.Files["configuration/provisioning.schema.json"], err)
	}
	if !strings.Contains(string(p.Files["crossplane/xrd.yaml"]), "maxClients") || !strings.Contains(string(p.Declarations), "version: 1.1.0") {
		t.Fatalf("the XRD or the version: %s\n%s", p.Files["crossplane/xrd.yaml"], p.Declarations)
	}
	p.Change = c
	ref, err := k.Publish(ctx, p, block.Approval{})
	if err != nil || ref.Repo != repo || ref.Version != "1.1.0" {
		t.Fatalf("%+v %v", ref, err)
	}
	b, err := e.reg.Pull(t.Context(), ref.Repo+"@"+ref.Digest)
	if err != nil || b.Contract.Service.Summary != "A cache with a client ceiling" {
		t.Fatalf("the published interface: %+v %v", b, err)
	}
	e.pushFiles(t, e.registry+"/bare", "1.0.0", map[string][]byte{DefaultContractPath: []byte(invoicesYAML("1.0.0", ""))}, e.vendor)
	bare := block.Change{Kind: block.KindInterface, Name: "bare", Edit: &block.Edit{Set: map[string]any{"core.required": []any{"x"}}}}
	if _, err := k.PlanChange(ctx, bare); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatalf("an interface with no core: %v", err)
	}
}

// TestAdapterMappingEditPublishes: an adapter's mapping (outputs.keyMap,
// the target composite kind) and a Composition it carries change through
// a block plan over its newest published revision and publish signed; a
// null Composition removes it. A brownfield adapter drafted from an
// inferred offering takes only implements.
func TestAdapterMappingEditPublishes(t *testing.T) {
	e := newRevisionEnv(t)
	repo := e.registry + "/cache-valkey"
	e.pushFiles(t, repo, "1.0.0", dirFiles(t, starterDir("adapters/cache/valkey")), e.vendor)
	ctx := e.ctx(t, nil)
	pl := canonicalPlanner{importPlanner{e.svc, block.KindAdapter}}
	c := block.Change{Kind: block.KindAdapter, Name: "cache-valkey", Edit: &block.Edit{Set: map[string]any{
		"outputs.keyMap.password":               "valkey-password",
		"compositions.composition-extra":        map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "kind": "Composition", "metadata": map[string]any{"name": "extra"}},
		"compositions.composition-cache-valkey": nil,
	}}}
	p, err := pl.Plan(ctx, c)
	if err != nil || !strings.Contains(string(p.Files[block.ProducersFile]), "valkey-password") ||
		p.Files["crossplane/composition-extra.yaml"] == nil || p.Files["crossplane/composition-cache-valkey.yaml"] != nil {
		t.Fatalf("%v %v", slices.Sorted(maps.Keys(p.Files)), err)
	}
	p.Change = c
	ref, err := pl.Publish(ctx, p, block.Approval{})
	if err != nil || ref.Repo != repo || ref.Digest == "" {
		t.Fatalf("%+v %v", ref, err)
	}
	b, err := e.reg.Pull(t.Context(), ref.Repo+"@"+ref.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := fs.ReadFile(b.FS, block.ProducersFile); err != nil || !strings.Contains(string(raw), "valkey-password") {
		t.Fatalf("the published mapping: %s %v", raw, err)
	}
	inferred := block.ParseRef("r/acme/pacto-inferred/xrd/caches:g1")
	brown := block.Change{Kind: block.KindAdapter, Name: "cache-x", Start: &block.Start{Inferred: &inferred},
		Edit: &block.Edit{Set: map[string]any{"implements": "oci://r/i@sha256:1", "target": map[string]any{"kind": "Cache"}}}}
	if _, err := pl.Plan(ctx, brown); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatalf("a brownfield adapter that sets its mapping: %v", err)
	}
}

// TestInterfaceCoreEditRefusesAnOpenCore: a core edit that opens the core
// is refused by the interface-core suite at plan, InterfaceInvalid, and
// publishes nothing.
func TestInterfaceCoreEditRefusesAnOpenCore(t *testing.T) {
	e := newRevisionEnv(t)
	repo := e.registry + "/cache"
	e.pushFiles(t, repo, "1.0.0", dirFiles(t, starterDir("interfaces/cache")), e.vendor)
	ctx := e.ctx(t, nil)
	k := e.svc.BlockKernel()
	c := block.Change{Kind: block.KindInterface, Name: "cache", Edit: &block.Edit{Set: map[string]any{
		"core.properties.anything": map[string]any{"type": "object"}}}}
	p, err := k.PlanChange(ctx, c)
	if !isRefusal(err, refusal.InterfaceInvalid) && !slices.ContainsFunc(p.Refusals, func(r refusal.Refusal) bool { return r.Code == refusal.InterfaceInvalid }) {
		t.Fatalf("%v %v", p.Refusals, err)
	}
	p.Change = c
	if _, err := k.Publish(ctx, p, block.Approval{}); err == nil {
		t.Fatal("an open core published")
	}
	if tags := e.tags(t, repo); len(tags) != 1 {
		t.Fatalf("a refused edit tagged %v", tags)
	}
}

// TestCoreFieldError (R15-forms): a core property is named by the parameter
// name rule and its default is held by its own type; the interface field
// form shows this refusal, never a copy of the rule.
func TestCoreFieldError(t *testing.T) {
	for _, c := range []struct {
		name string
		v    any
		want string
	}{
		{"retentionDays", map[string]any{"type": "integer", "default": 7.0}, ""},
		{"retention-days", map[string]any{"type": "integer"}, `The name "retention-days" is no field name`},
		{"1st", map[string]any{"type": "string"}, `The name "1st" is no field name`},
		{"days", map[string]any{"type": "integer", "default": "seven"}, "The default of days is no integer"},
		{"days", map[string]any{"type": "integer", "default": 1.5}, "The default of days is no integer"},
		{"days", map[string]any{"type": "integer", "default": json.Number("7")}, ""},
		{"days", map[string]any{"type": "integer", "default": int64(7)}, ""},
		{"on", map[string]any{"type": "boolean", "default": "yes"}, "The default of on is no boolean"},
		{"who", map[string]any{"type": "string", "default": 3.0}, "The default of who is no string"},
		{"who", map[string]any{"type": "string", "default": nil}, ""},
		{"any", map[string]any{"type": "object", "default": 3.0}, ""},
	} {
		err := coreFieldError(c.name, c.v)
		if (c.want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %v: got %v, want %q", c.name, c.v, err, c.want)
		}
	}
}
