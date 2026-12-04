package block

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/producer"
)

const hostedSrc = "reg.example/platform/producers/team-queue@sha256:aa"

// hostedArtifact is the hosted producer team-queue: its declaration, one
// XRD and one Composition.
func hostedArtifact() map[string][]byte {
	return map[string][]byte{
		producer.File: []byte("kind: Producer\nname: team-queue\nversion: 0.1.0\nspec:\n  type: hosted\n  hosted:\n    base: composition\n    files: [xrd.yaml, composition.yaml]\n  install: [{member: hub}]\n"),
		"xrd.yaml": []byte("apiVersion: apiextensions.crossplane.io/v1\nkind: CompositeResourceDefinition\nmetadata: {name: xqueues.e2e.pacto.run}\n" +
			"spec: {group: e2e.pacto.run, names: {kind: XQueue, plural: xqueues}, versions: [{name: v1, served: true, referenceable: true}]}\n"),
		"composition.yaml": []byte("apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nmetadata: {name: queue}\n" +
			"spec: {compositeTypeRef: {apiVersion: e2e.pacto.run/v1, kind: XQueue}, mode: Pipeline, pipeline: [{step: pt, functionRef: {name: function-patch-and-transform}}]}\n"),
	}
}

// hostedLive is team-queue's objects as the API server holds them
// (defaults added), annotated with src; a step other than pt sets the
// Composition's content apart.
func hostedLive(src, step string) HostedObjects {
	md := func(name string) map[string]any {
		return map[string]any{"name": name, "labels": map[string]any{"app.kubernetes.io/managed-by": "pacto"}, "annotations": map[string]any{producer.AnnotationSource: src}}
	}
	return HostedObjects{
		"CompositeResourceDefinition": {"xqueues.e2e.pacto.run": {"metadata": md("xqueues.e2e.pacto.run"), "spec": map[string]any{"group": "e2e.pacto.run", "scope": "Namespaced",
			"names":    map[string]any{"kind": "XQueue", "plural": "xqueues", "singular": "xqueue"},
			"versions": []any{map[string]any{"name": "v1", "served": true, "referenceable": true}}}}},
		"Composition": {"queue": {"metadata": md("queue"), "spec": map[string]any{"compositeTypeRef": map[string]any{"apiVersion": "e2e.pacto.run/v1", "kind": "XQueue"},
			"mode": "Pipeline", "writeConnectionSecretsToNamespace": "crossplane-system",
			"pipeline": []any{map[string]any{"step": step, "functionRef": map[string]any{"name": "function-patch-and-transform"}}}}}},
	}
}

// TestHostedInstalledByContentDigest: a hosted producer is installed, with
// its artifact as Source, when its XRD and Composition hold the content the
// artifact the Composition names carries, server defaults aside; objects
// labelled and annotated as Pacto's whose content differs are no install;
// an artifact that cannot be read leaves the inventory unread.
func TestHostedInstalledByContentDigest(t *testing.T) {
	var read []string
	files := func(_ context.Context, repo, digest string) (map[string][]byte, error) {
		read = append(read, repo+"@"+digest)
		return hostedArtifact(), nil
	}
	got, err := HostedInstalled(t.Context(), hostedLive(hostedSrc, "pt"), files)
	if err != nil || !reflect.DeepEqual(got, []InstalledProducer{{Name: "team-queue", Health: "unknown", Source: hostedSrc}}) || !reflect.DeepEqual(read, []string{hostedSrc}) {
		t.Fatalf("installed %+v %v (read %v)", got, err, read)
	}
	if got, err := HostedInstalled(t.Context(), hostedLive(hostedSrc, "spoofed"), files); err != nil || len(got) != 0 {
		t.Fatalf("a spoofed Composition read installed: %+v %v", got, err)
	}
	down := func(context.Context, string, string) (map[string][]byte, error) {
		return nil, errors.New("registry down")
	}
	if _, err := HostedInstalled(t.Context(), hostedLive(hostedSrc, "pt"), down); err == nil {
		t.Fatal("an unreadable producer artifact read as an inventory")
	}
}

// TestHostedInstalledSkipsWhatIsNoHostedProducer: a source that pins no
// digest, an artifact that holds no hosted producer or whose files do not
// render is never read as installed; too many sources leave it unread.
func TestHostedInstalledSkipsWhatIsNoHostedProducer(t *testing.T) {
	for name, art := range map[string]map[string][]byte{
		"no declaration": {},
		"bad files":      {producer.File: hostedArtifact()[producer.File]},
	} {
		files := func(context.Context, string, string) (map[string][]byte, error) { return art, nil }
		if got, err := HostedInstalled(t.Context(), hostedLive(hostedSrc, "pt"), files); err != nil || len(got) != 0 {
			t.Fatalf("%s: %+v %v", name, got, err)
		}
	}
	never := func(context.Context, string, string) (map[string][]byte, error) { t.Fatal("read"); return nil, nil }
	if got, err := HostedInstalled(t.Context(), hostedLive("reg.example/platform/producers/team-queue:0.1.0", "pt"), never); err != nil || len(got) != 0 {
		t.Fatalf("a tag source: %+v %v", got, err)
	}
	many := HostedObjects{"Composition": {}}
	for i := range MaxHostedSources + 1 {
		many["Composition"][fmt.Sprint(i)] = map[string]any{"metadata": map[string]any{"annotations": map[string]any{producer.AnnotationSource: fmt.Sprintf("r/p@sha256:%d", i)}}}
	}
	if _, err := HostedInstalled(t.Context(), many, never); err == nil {
		t.Fatal("too many sources read as an inventory")
	}
}

// TestHoldsAllNeedsAHostedObject: package objects are producers of their
// own, so a want holding only those holds nothing; a missing object fails.
func TestHoldsAllNeedsAHostedObject(t *testing.T) {
	pkg := map[string]any{"kind": "Function", "metadata": map[string]any{"name": "fn"}}
	if holdsAll(HostedObjects{}, []map[string]any{pkg}) {
		t.Fatal("a want of packages only held")
	}
	if holdsAll(HostedObjects{}, []map[string]any{{"kind": "Composition", "metadata": map[string]any{"name": "queue"}}}) {
		t.Fatal("a missing Composition held")
	}
}

// TestProjectReadsWhereWantSets: a map keeps want's keys, a list of want's
// length each item, and a value of another shape is itself.
func TestProjectReadsWhereWantSets(t *testing.T) {
	for _, c := range []struct{ v, want, got any }{
		{map[string]any{"a": 1, "b": 2}, map[string]any{"a": 0, "c": 0}, map[string]any{"a": 1}},
		{"x", map[string]any{"a": 0}, "x"},
		{[]any{1, 2}, []any{0}, []any{1, 2}},
		{"x", []any{0}, "x"},
		{[]any{map[string]any{"a": 1, "b": 2}}, []any{map[string]any{"a": 0}}, []any{map[string]any{"a": 1}}},
	} {
		if got := project(c.v, c.want); !reflect.DeepEqual(got, c.got) {
			t.Errorf("project(%v, %v) = %v, want %v", c.v, c.want, got, c.got)
		}
	}
}

// TestDeclaredPackage: a hosted producer declares no package digest; an
// artifact that cannot be read, or whose declaration does not parse, is an
// error, never an empty digest.
func TestDeclaredPackage(t *testing.T) {
	files := func(_ context.Context, repo, digest string) (map[string][]byte, error) {
		switch repo {
		case "reg.example/platform/producers/team-queue":
			return hostedArtifact(), nil
		case "reg.example/bad":
			return map[string][]byte{producer.File: []byte("kind: [")}, nil
		}
		return nil, errors.New("down")
	}
	if d, err := DeclaredPackage(context.Background(), files, "oci://"+hostedSrc); err != nil || d != "" {
		t.Fatalf("hosted: %q %v", d, err)
	}
	for _, ref := range []string{"oci://reg.example/bad@sha256:b", "oci://reg.example/gone@sha256:g"} {
		if _, err := DeclaredPackage(context.Background(), files, ref); err == nil {
			t.Fatalf("%s read a package", ref)
		}
	}
}
