package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

func TestZZProbe(t *testing.T) {
	w := testStoryWorld(t)
	var folded []fleet.RawRevision
	tab := &tabPublished{taken: w.delivery.versionsOf, onRevision: func(r fleet.RawRevision) error { folded = append(folded, r); return nil }}
	wr := demoBlockWriter{k: demoTabKernel(w.fold.byRef, w.fold.cur.Load, tab), who: func(*http.Request) string { return story.Alice.User }, tab: tab}
	edit := block.Change{Kind: block.KindService, Name: "payments-service", Edit: &block.Edit{Set: map[string]any{"service.owner.team": "payments"}}}
	nw := block.Change{Kind: block.KindService, Name: "shop", Start: &block.Start{Scratch: &block.Scratch{Interfaces: []block.InlineInterface{{Name: "api", Port: 8080, Protocol: "http"}}}}}
	for _, c := range []block.Change{edit, nw} {
		p, _, err := wr.Plan(nil, nil, c)
		t.Logf("plan %s: %v", c.Name, err)
		if err != nil {
			continue
		}
		p.Change = c
		pv, err := block.RunPreview([]block.Plan{p}, contract.EnvironmentOffering{Ref: "oci://x/vcluster", Compatibility: "^1"}, 0, "cs", time.Now(),
			func(i int, c block.Change) (block.Plan, error) { p, _, err := wr.Plan(nil, nil, c); p.Kind, p.Change = c.Kind, c; return p, err },
			func(i int, p block.Plan) (block.Ref, error) { r, _, err := wr.Publish(nil, nil, p, "cs"); return r, err })
		t.Logf("preview %s: %+v %v folded=%d", c.Name, pv, err, len(folded))
		for _, f := range folded {
			t.Logf("folded %s %s envs=%+v", f.Bundle.Contract.Service.Name, f.Bundle.Contract.Service.Version, f.Bundle.Contract.Environments)
		}
	}
}
