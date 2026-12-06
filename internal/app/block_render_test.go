package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestOfferingRenderHostsItsProducer: a wrapped draft renders the
// composite the adapter writes, labelled and with its deletion policy, and
// the objects its Composition composes from it, owned by the composite and
// patched from its parameters; the render checks pass on it. The objects
// wrap renders here: a wrapped Helm release names its chart by repository,
// so its producer is not inventoried and its plan is refused.
func TestOfferingRenderHostsItsProducer(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	p, err := k.PlanChange(t.Context(), objectsWrapChange(2))
	if err != nil || len(p.Render) < 2 {
		t.Fatalf("%v %+v", err, p.Render)
	}
	xr := p.Render[0]
	meta := xr["metadata"].(map[string]any)
	if meta["labels"].(map[string]any)[block.LabelBlock] != "web" || meta["annotations"].(map[string]any)[block.AnnotationDeletionPolicy] != "Orphan" ||
		stringOf(xr["spec"].(map[string]any)["deployment-web"]) != `{"spec":{"replicas":2}}` || !strings.Contains(xr["apiVersion"].(string), "/") {
		t.Fatalf("composite: %+v", xr)
	}
	composed := p.Render[1]["metadata"].(map[string]any)
	if owners := composed["ownerReferences"].([]any); len(owners) != 1 || !strings.Contains(stringOf(p.Render[1]), "\"replicas\":2") {
		t.Fatalf("composed: %s", stringOf(p.Render[1]))
	}
	rep := k.TestPlan(t.Context(), p, block.TestOptions{})
	for _, i := range []int{10, 11, 13} {
		if rep.Checks[i].Verdict != block.VerdictPassed {
			t.Errorf("check %d: %+v", i+1, rep.Checks[i])
		}
	}
	// An unlabelled composite is refused: a render that drops the labels.
	xr["metadata"].(map[string]any)["labels"] = map[string]any{}
	if got := block.CheckLabels(p.Render[:1], map[string]string{block.LabelBlock: "web"}); len(got) != 1 || got[0].Code != refusal.ObjectNotLabeled {
		t.Fatalf("labels: %+v", got)
	}
}

// TestRendererRendersOnlyHostedProducers: a service, or an offering whose
// producer is named or observed, renders nothing here; the applier sees a
// change only when an object differs.
func TestRendererRendersOnlyHostedProducers(t *testing.T) {
	for _, b := range []block.Block{{Kind: block.KindService}, {Kind: block.KindOffering, Files: map[string][]byte{xrdFile: []byte("spec: {}")}}} {
		if _, err := (blockRenderer{}).Render(t.Context(), b, nil); err != block.ErrNotRendered {
			t.Errorf("%s: %v", b.Kind, err)
		}
	}
	legacy := block.Block{Kind: block.KindOffering, Name: "db", Ref: block.Ref{Repo: "reg.io/db", Digest: "sha256:a"}, Files: map[string][]byte{
		xrdFile: []byte("spec:\n  group: x.io\n  names: {kind: XDB}\n  claimNames: {kind: DB}\n  versions: [{name: v1}]\n"),
		compositionFile: []byte("metadata: {name: small}\nspec:\n  resources:\n    - name: inst\n      base: {kind: Instance}\n" +
			"      patches:\n        - fromFieldPath: spec.size\n          toFieldPath: 'spec.forProvider.set[1].value'\n        - {type: ToCompositeFieldPath, fromFieldPath: status.x}\n" +
			"        - {fromFieldPath: spec.missing}\n    - name: skipped\n"),
	}}
	objs, err := (blockRenderer{}).Render(t.Context(), legacy, map[string]any{"size": 3})
	if err != nil || len(objs) != 2 || objs[0]["kind"] != "DB" || stringOf(objs[0]["spec"]) != `{"compositionRef":{"name":"small"},"size":3}` ||
		stringOf(objs[1]) != `{"kind":"Instance","metadata":{"name":"db-inst","ownerReferences":[{"apiVersion":"x.io/v1","controller":true,"kind":"DB","name":"db"}]},"spec":{"forProvider":{"set":[null,{"value":3}]}}}` ||
		objs[0]["metadata"].(map[string]any)["annotations"].(map[string]any)[block.AnnotationSource] != "reg.io/db@sha256:a" {
		t.Fatalf("%v %s", err, stringOf(objs))
	}
	if v, ok := valueAt(objs[1], []string{"spec", "forProvider", "set", "x"}); ok || v != nil {
		t.Fatal("a word indexed a list")
	}
	if objs, _ := (blockRenderer{}).Render(t.Context(), legacy, nil); len(objs[0]["spec"].(map[string]any)) != 1 {
		t.Fatalf("no values: %s", stringOf(objs[0]))
	}
	if changed, _ := (blockApplier{}).DryRun(t.Context(), objs, objs); changed {
		t.Fatal("the same render changed")
	}
	if changed, _ := (blockApplier{}).DryRun(t.Context(), objs, objs[:1]); !changed {
		t.Fatal("a dropped object changed nothing")
	}
}

// stringOf is v as compact JSON.
func stringOf(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

// TestRenderFieldPaths: a field path reads map keys and list indexes, and
// nothing past a missing key, a word on a list or a leaf.
func TestRenderFieldPaths(t *testing.T) {
	obj := map[string]any{"kind": "Instance"}
	setAt(obj, []string{"spec", "forProvider", "set", "1", "value"}, float64(3))
	if v, _ := valueAt(obj, []string{"spec", "forProvider", "set", "1", "value"}); v != float64(3) {
		t.Fatalf("indexed: %v", v)
	}
	if _, ok := valueAt(obj, []string{"spec", "forProvider", "set", "5"}); ok {
		t.Fatal("an index past the list held a value")
	}
	if _, ok := valueAt(obj, []string{"kind", "x"}); ok {
		t.Fatal("a string held a field")
	}
}
