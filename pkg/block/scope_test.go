package block

import (
	"context"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestEveryBindingPathChangesScope (unified audit RC62, property X4): every
// edit path an offering's binding takes (OfferingEditPaths), set to another
// value, is a change BindingScopeChanges reports, so the binding planner
// asks a person for it; a path the table does not hold fails, so a new
// path cannot skip the gate. implements and parts bind no environment:
// one names the interface a new offering's core is copied from, the other
// the offerings a composed offering is made of (D3), each bound by its own
// binding.
func TestEveryBindingPathChangesScope(t *testing.T) {
	base := func() producer.Binding {
		return producer.Binding{Adapter: "a@sha256:1", AdapterValues: map[string]any{"zone": "x"}, AdapterByClass: map[string]string{"small": "a@sha256:1"},
			Adapters:        map[string]producer.AdapterBinding{"prod": {Ref: "a@sha256:1", Values: map[string]any{"zone": "x"}, Classes: map[string]string{"small": "a@sha256:1"}}},
			AllowedAccounts: []string{"111", "222"}}
	}
	change := map[string]func(*producer.Binding){
		"adapter":                func(b *producer.Binding) { b.Adapter = "b@sha256:2" },
		"adapterValues.<field>":  func(b *producer.Binding) { b.AdapterValues = map[string]any{"zone": "y"} },
		"adapterByClass.<class>": func(b *producer.Binding) { b.AdapterByClass = map[string]string{"small": "b@sha256:2"} },
		"adapters.<env>.ref": func(b *producer.Binding) {
			b.Adapters = map[string]producer.AdapterBinding{"prod": {Ref: "b@sha256:2"}}
		},
		"adapters.<env>.values.<field>": func(b *producer.Binding) {
			o := b.Adapters["prod"]
			o.Values = map[string]any{"zone": "y"}
			b.Adapters["prod"] = o
		},
		"adapters.<env>.classes.<class>": func(b *producer.Binding) {
			o := b.Adapters["prod"]
			o.Classes = map[string]string{"small": "b@sha256:2"}
			b.Adapters["prod"] = o
		},
		"allowedAccounts": func(b *producer.Binding) { b.AllowedAccounts = []string{"111"} },
		"overlay":         func(b *producer.Binding) { b.Overlay = map[string]any{"properties": map[string]any{}} },
		"adapters.<env>.overlay": func(b *producer.Binding) {
			o := b.Adapters["prod"]
			o.Overlay = map[string]any{"properties": map[string]any{}}
			b.Adapters["prod"] = o
		},
	}
	noScope := map[string]bool{"implements": true, "parts": true}
	for _, path := range OfferingEditPaths {
		if noScope[path] {
			continue
		}
		mutate, ok := change[path]
		if !ok {
			t.Errorf("%s: an offering edit path with no scope case: add it to this table, so its plan asks a person", path)
			continue
		}
		now := base()
		mutate(&now)
		if got := BindingScopeChanges(base(), now, []string{"staging", "prod"}); len(got) == 0 {
			t.Errorf("%s: a change BindingScopeChanges does not report", path)
		}
	}
	if got := BindingScopeChanges(base(), base(), []string{"staging", "prod"}); len(got) != 0 {
		t.Errorf("the same binding changes %v", got)
	}
	// an inherited default reaches every environment that overrides nothing
	now := base()
	now.Adapter = "b@sha256:2"
	if got := BindingScopeChanges(base(), now, []string{"staging", "prod"}); len(got) < 2 || got[0] != "default" || got[1] != "staging" {
		t.Errorf("a default switch reaches %v, want default and staging", got)
	}
}

// TestProducerScopeChanged (RC62, X4): a published producer's next
// declaration that changes the members it installs on or the identity it
// runs as on one changes its scope; the same members in another order, or
// a new producer, do not.
func TestProducerScopeChanged(t *testing.T) {
	doc := func(members []string, principal string) producer.Doc {
		d := producer.Doc{Name: "provider-aws"}
		for _, m := range members {
			d.Spec.Install = append(d.Spec.Install, producer.Install{Member: m})
		}
		d.Spec.Identity = []producer.Identity{{Member: "eu", Cloud: "aws", Principal: principal}}
		return d
	}
	was := doc([]string{"eu", "us"}, "arn:aws:iam::111:role/x")
	for name, tc := range map[string]struct {
		now  producer.Doc
		want bool
	}{
		"member added":     {doc([]string{"eu", "us", "ap"}, "arn:aws:iam::111:role/x"), true},
		"identity changed": {doc([]string{"eu", "us"}, "arn:aws:iam::222:role/x"), true},
		"same, reordered":  {doc([]string{"us", "eu"}, "arn:aws:iam::111:role/x"), false},
	} {
		if got := ProducerScopeChanged(was, tc.now); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	if ProducerScopeChanged(producer.Doc{}, was) {
		t.Error("a new producer changes no published scope")
	}
}

// personPlanner plans with a code that needs a person and no note.
type personPlanner struct{ fakePlanner }

func (p *personPlanner) Plan(ctx context.Context, c Change) (Plan, error) {
	out, err := p.fakePlanner.Plan(ctx, c)
	out.NeedsPerson = []refusal.Code{refusal.SettingNeedsPerson}
	return out, err
}

// TestEveryPersonCodeHasANote (unified audit R4-37): whichever planner
// asks a person, every code of the plan's needsPerson has a note saying
// why, so "the notes say where and why" never points at nothing.
func TestEveryPersonCodeHasANote(t *testing.T) {
	k := NewKernel(Options{Planners: map[Kind]Planner{KindSettings: &personPlanner{}}})
	p, _ := k.PlanChange(t.Context(), Change{Kind: KindSettings, Name: "settings", Edit: &Edit{Values: map[string]any{}}})
	for _, code := range p.NeedsPerson {
		if !slices.ContainsFunc(p.Notes, func(n Note) bool { return n.Code == code && n.Message != "" }) {
			t.Errorf("%s needs a person with no note: %+v", code, p.Notes)
		}
	}
	if len(p.NeedsPerson) == 0 {
		t.Fatalf("the plan lost its person code: %+v", p)
	}
}
