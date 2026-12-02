package architecture

import (
	"context"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// filesPlanner drafts an offering holding files.
type filesPlanner map[string][]byte

func (f filesPlanner) Plan(context.Context, block.Change) (block.Plan, error) {
	return block.Plan{Files: f, IntentDigest: "sha256:i"}, nil
}

func (filesPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, nil
}

// TestEveryStoredReferenceIsADigest: a reference a published declaration
// stores names a digest, so what it resolves to never changes. Each row
// refuses a tag-only reference with BlockRefNotPinned and keeps a pinned
// one.
func TestEveryStoredReferenceIsADigest(t *testing.T) {
	const (
		tagged = "xpkg.upbound.io/upbound/provider-aws:v1.14.0"
		pinned = tagged + "@sha256:4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a"
	)
	pins := func(rs []refusal.Refusal) bool {
		return !slices.ContainsFunc(rs, func(r refusal.Refusal) bool { return r.Code == refusal.BlockRefNotPinned })
	}
	declaration := func(pkg, dep string) producer.Doc {
		return producer.Doc{Kind: "Producer", Name: "provider-aws", Version: "1.14.0", Spec: producer.Spec{Type: producer.TypeProvider, Package: pkg,
			Dependencies: []producer.Package{{Type: producer.TypeFunction, Package: dep}}, Install: []producer.Install{{Member: "eu-dev"}}}}
	}
	for _, row := range []struct {
		name string
		pins func(ref string) bool
	}{
		{"producer package", func(ref string) bool { return pins(producer.Check(declaration(ref, pinned))) }},
		{"producer dependency", func(ref string) bool { return pins(producer.Check(declaration(pinned, ref))) }},
		{"offering producers.yaml", func(ref string) bool {
			k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{
				block.KindOffering: filesPlanner{block.ProducersFile: []byte("producers:\n  production: " + ref + "\n")}}})
			p, _ := k.PlanChange(t.Context(), block.Change{Kind: block.KindOffering, Name: "pg"})
			return pins(p.Refusals)
		}},
	} {
		if row.pins(tagged) {
			t.Errorf("%s: a tag-only reference was kept", row.name)
		}
		if row.pins("https://charts.example.com/stable/nginx-1.2.3.tgz") {
			t.Errorf("%s: an https chart URL was kept: a Helm https chart is imported by digest", row.name)
		}
		if !row.pins(pinned) {
			t.Errorf("%s: a pinned reference was refused as unpinned", row.name)
		}
	}
}
