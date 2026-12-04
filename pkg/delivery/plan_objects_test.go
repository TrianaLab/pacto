package delivery

import (
	"context"
	"slices"
	"testing"
)

func flux(t *testing.T, files map[string]string) ManifestInspection {
	t.Helper()
	return InspectArtifact(FluxContentMediaType, tgz(t, files), ManifestTarget{Namespace: "prod"}, BuiltinScope)
}

func TestPromotePlanCarriesObjectsDiff(t *testing.T) {
	var reads int
	in := inspectedInput(t, flux(t, map[string]string{"a.yaml": obj("apps/v1", "Deployment", "api", "", "spec:\n  replicas: 3\n"),
		"b.yaml": obj("v1", "ConfigMap", "new", "")}), &reads)
	in.FromManifests = func(context.Context) ManifestInspection {
		return flux(t, map[string]string{"a.yaml": obj("apps/v1", "Deployment", "api", "", "spec:\n  replicas: 2\n"), "c.yaml": obj("v1", "Secret", "old", "prod")})
	}
	p := PlanFor(context.Background(), in)
	d := p.Objects
	if d == nil || d.AddedCount != 1 || d.Added[0] != (ObjectRef{"ConfigMap", "prod", "new"}) || d.RemovedCount != 1 || d.Removed[0].Name != "old" ||
		d.ChangedCount != 1 || !slices.Equal(d.Changed[0].Paths, []string{"spec.replicas"}) || d.Completeness != "complete" || reads != 1 {
		t.Fatalf("%+v (reads %d)", d, reads)
	}
	// No From: everything To applies is added.
	noFrom := in
	noFrom.Spec.Params.From = ""
	if d := objectsDiff(context.Background(), noFrom); d.AddedCount != 2 || d.Completeness != "complete" {
		t.Fatalf("%+v", d)
	}
	// A rejected plan reads no artifact for a diff, and an uninspected To
	// has none.
	in.Status.Published = nil
	reads = 0
	if p := PlanFor(context.Background(), in); p.Objects != nil || reads != 0 {
		t.Fatalf("rejected: %+v (reads %d)", p.Objects, reads)
	}
	in.Status.Published, in.Manifests = []string{dB}, nil
	if p := PlanFor(context.Background(), in); p.Objects != nil {
		t.Fatalf("no To: %+v", p.Objects)
	}
}

func TestPromotePlanUnreadableFromIsUnknown(t *testing.T) {
	var reads int
	in := inspectedInput(t, flux(t, map[string]string{"a.yaml": obj("v1", "ConfigMap", "cfg", "")}), &reads)
	d := PlanFor(context.Background(), in).Objects
	if d.AddedCount != 0 || d.UnknownCount != 2 || d.Completeness != "partial" {
		t.Fatalf("no FromManifests: %+v", d)
	}
	in.FromManifests = func(context.Context) ManifestInspection {
		return ManifestInspection{Unread: []string{"Pacto could not read the artifact sha256:aaaa: timeout"}}
	}
	if d := PlanFor(context.Background(), in).Objects; d.AddedCount != 0 || d.UnknownCount != 2 || d.Completeness != "partial" {
		t.Fatalf("unread From: %+v", d)
	}
}

func TestInspectionSideKeepsPlainDocuments(t *testing.T) {
	ins := flux(t, map[string]string{"a.yaml": obj("v1", "ConfigMap", "a", "", "data:\n  k: v\n"),
		"b.yaml": obj("v1", "ConfigMap", "b", "") + "---\n" + obj("v1", "ConfigMap", "b", "")})
	s := ins.Side()
	a, b := ManifestObject{"ConfigMap", "prod", "a"}, ManifestObject{"ConfigMap", "prod", "b"}
	if !slices.Equal(s.Objects, []ManifestObject{a, b}) {
		t.Fatal(s.Objects)
	}
	if d, ok := s.Doc(a); !ok || d["data"].(map[string]any)["k"] != "v" {
		t.Fatal(d)
	}
	if _, ok := s.Doc(b); ok {
		t.Fatal("two documents of one object keep a document")
	}
	// A kustomization that transforms its resources, and a chart, keep
	// identities only.
	k := flux(t, map[string]string{"kustomization.yaml": "resources: [a.yaml]\nnamePrefix: x-\n", "a.yaml": obj("v1", "ConfigMap", "a", "")})
	if _, ok := k.Doc(k.Side().Objects[0]); ok || len(k.Side().Objects) != 1 {
		t.Fatal("patched kustomize keeps a document")
	}
	k = flux(t, map[string]string{"kustomization.yaml": "resources: [a.yaml]\nnamespace: prod\n", "a.yaml": obj("v1", "ConfigMap", "a", "")})
	if _, ok := k.Doc(a); !ok {
		t.Fatal("an unpatched kustomize resource keeps its document")
	}
	c := inspectChart(t, map[string]string{"templates/cm.yaml": obj("v1", "ConfigMap", "a", "")})
	if _, ok := c.Doc(a); ok || len(c.Side().Objects) != 1 {
		t.Fatal("a chart template keeps a document")
	}
	// A document that does not decode into a mapping keeps none.
	var in ManifestInspection
	in.keep(a, nil)
	if _, ok := in.Doc(a); ok {
		t.Fatal("nil node")
	}
}

func TestAssemblePlanInputReadsBothSidesForTheDiff(t *testing.T) {
	src := &fakeSources{from: rev(dA, c1, bundle("payments", "1.0.0")), to: rev(dB, c2, bundle("payments", "1.1.0"))}
	stage := StageObject{Metadata: ObjectMeta{Namespace: "prod"}, Spec: stageSpec(), Status: StageStatus{Pointer: dA}}
	for _, spec := range []OperationSpec{promote(dA, dB), {Type: TypeRollback, Stage: "payments-prod", Facet: FacetPointer, Params: Params{From: dB, To: dA}}} {
		in, err := AssemblePlanInput(context.Background(), src, spec, stage, ClassController, now, false)
		if err != nil || in.Manifests == nil || in.FromManifests == nil || src.inspected != 0 {
			t.Fatalf("%s: %v", spec.Type, err)
		}
		in.FromManifests(context.Background())
		if src.inspected != 1 {
			t.Fatalf("%s: From read %d", spec.Type, src.inspected)
		}
		src.inspected = 0
	}
	if in, _ := AssemblePlanInput(context.Background(), src, promote("", dB), stage, ClassAgent, now, false); in.Manifests == nil || in.FromManifests != nil {
		t.Fatal("a promote with no From reads To only")
	}
}
