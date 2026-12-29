package dashboard

import (
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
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
	// a published gate block resolves by its type, and the caller's open ask on the map holds a gate too
	freeze := block.Block{Kind: block.KindPolicy, Name: "freeze", Ref: block.Ref{Repo: "reg.io/acme/freeze", Digest: "sha256:f"}, Files: map[string][]byte{"policy.yaml": []byte("type: window\n")}}
	ask := blockdraft.Draft{ID: "9", Author: "local", Kind: block.KindLadder, Name: platformMapName,
		Change: block.Change{Kind: block.KindLadder, Name: platformMapName, Edit: &block.Edit{Values: map[string]any{"ladders": []any{map[string]any{"name": "main", "gates": map[string]any{"test>prod": []any{"readiness-into-prod"}}}}}}}}
	srv := NewServer(Options{Blocks: block.NewKernel(block.Options{Registry: &testBlocks{blocks: []block.Block{freeze}}}), Drafts: &fakeDrafts{pending: []blockdraft.Draft{ask}}})
	out = BlockPlan{Declarations: string(planned), Base: string(base)}
	srv.planMapGates(t.Context(), block.Change{Kind: block.KindLadder, Name: platformMapName}, &out)
	if !reflect.DeepEqual(out.StepGates, want) {
		t.Errorf("published gate block and open ask: %+v", out.StepGates)
	}
}
