package dashboard

import (
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestMapStepGates: each gate kind the planned map writes on a step says
// where it stands: the published map sets it, only this plan adds it, or the
// caller's open ask holds it too; a gate block resolves to its published
// type, else to the kind its made name names.
func TestMapStepGates(t *testing.T) {
	base := []byte("ladders:\n- name: main\n  gates:\n    test>prod: [freeze]\n")
	planned := []byte("ladders:\n- name: main\n  gates:\n    test>prod: [freeze, readiness-into-prod, approval]\n    dev>test: [window-into-test]\n")
	asked := []byte("ladders:\n- name: main\n  gates:\n    test>prod: [readiness-into-prod]\n")
	kindOf := func(n string) string {
		if n == "freeze" {
			return "window"
		}
		return facts.GateKindOf(n)
	}
	want := []MapStepGate{
		{Ladder: "main", Step: "dev>test", Kind: "window", State: "added"},
		{Ladder: "main", Step: "test>prod", Kind: "person", State: "added"},
		{Ladder: "main", Step: "test>prod", Kind: "readiness", State: "asked"},
		{Ladder: "main", Step: "test>prod", Kind: "window", State: "published"},
	}
	if got := mapStepGates(planned, base, asked, kindOf); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if got := mapStepGates([]byte("{"), nil, nil, kindOf); got != nil {
		t.Errorf("a document that does not parse sets %+v", got)
	}
	var out BlockPlan
	(&Server{}).planMapGates(t.Context(), block.Change{Kind: block.KindOffering, Name: "pg"}, &out)
	out.Declarations = string(planned)
	(&Server{}).planMapGates(t.Context(), block.Change{Kind: block.KindLadder, Name: platformMapName}, &out)
	if len(out.StepGates) != 4 || out.StepGates[1].Kind != "freeze" || out.StepGates[1].State != "added" {
		t.Errorf("no published map and no drafts: %+v", out.StepGates)
	}
}
