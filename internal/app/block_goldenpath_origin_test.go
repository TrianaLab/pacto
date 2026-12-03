package app

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// webAndData is a platform map with two ladders, data the default.
var webAndData = block.PlatformMap{
	Environments: []block.MapEnvironment{{Name: "dev"}, {Name: "production", Upstreams: []string{"dev"}}},
	Ladders:      []block.MapLadder{{Name: "web", Path: []string{"dev", "production"}}, {Name: "data", Path: []string{"dev", "production"}}},
	Assignments:  []block.MapAssignment{{Ladder: "data", Origin: "springboot-service"}, {Ladder: "data", Default: true}},
}

// TestGoldenPathPublishWritesItsOriginRule: a template accepted as a golden
// path with values.ladder plans that ladder against the map read (refused
// with no map, NotFound for a ladder the map lacks), and its publish writes
// the map with the golden path's one origin rule first, then the golden
// path; an agent's publish writes neither.
func TestGoldenPathPublishWritesItsOriginRule(t *testing.T) {
	e := newDeclareEnv(t)
	base := e.templateReq()
	base.Service, base.TemplateSubject = "", ""
	c := block.Change{Kind: block.KindGoldenPath, Registry: e.host + "/acme", Start: &block.Start{Inferred: &block.Ref{Repo: "default/springboot-service"}},
		Edit: &block.Edit{Values: map[string]any{"ladder": "web"}}}
	k := e.svc.BlockKernel()
	if _, err := k.PlanChange(kernelCtx(t.Context(), base), c); refusedWith(err) != refusal.ArgumentInvalid {
		t.Fatalf("no map: %v", err)
	}
	if r, err := originRule(t.Context(), block.Change{Start: c.Start, Edit: &block.Edit{Values: map[string]any{}}}, "x"); r != nil || err != nil {
		t.Fatalf("no ladder named: %+v %v", r, err)
	}
	m := webAndData
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: base, Map: &m})
	c.Edit.Values["ladder"] = "nope"
	if _, err := k.PlanChange(ctx, c); refusedWith(err) != refusal.NotFound {
		t.Fatalf("a ladder the map lacks: %v", err)
	}
	c.Edit.Values["ladder"] = "web"
	p, err := k.PlanChange(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	originPublishRefused(t, e, base, &m, p)
	if _, err := k.Publish(ctx, p, block.Approval{Agent: true, OnBehalfOf: "ana@acme.com"}); err == nil {
		t.Fatal("an agent wrote the platform map")
	}
	if tags := e.springbootTags(t); len(tags) != 0 {
		t.Fatalf("a refused map write still wrote the golden path: %v", tags)
	}
	e.login(personToken("ana@acme.com"))
	if _, err := k.Publish(ctx, p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	got, _, err := e.svc.InstalledMap(t.Context(), e.host+"/acme")
	if err != nil || got == nil || len(got.Assignments) != 2 || got.Assignments[0] != (block.MapAssignment{Ladder: "web", Origin: "springboot-service"}) {
		t.Fatalf("%+v %v", got, err)
	}
	if tags := e.springbootTags(t); len(tags) == 0 {
		t.Fatal("the golden path was not written")
	}
}

// originPublishRefused checks the golden path plan p publishes nothing
// over a map that moved or when it cannot be planned again.
func originPublishRefused(t *testing.T, e *declareEnv, base DeclareRequest, m *block.PlatformMap, p block.Plan) {
	t.Helper()
	moved := WithBlockCaller(t.Context(), BlockCaller{Declare: base, Map: m, MapBase: "sha256:moved"})
	if _, err := (goldenPathPlanner{e.svc}).Publish(moved, p, block.Approval{}); refusedWith(err) != refusal.PlanStale {
		t.Fatalf("a map that moved: %v", err)
	}
	noTemplate := base
	noTemplate.Template = nil
	if _, err := (goldenPathPlanner{e.svc}).Publish(WithBlockCaller(t.Context(), BlockCaller{Declare: noTemplate, Map: m}), p, block.Approval{}); err == nil {
		t.Fatal("a golden path that cannot be planned again was published")
	}
}
