package delivery

import (
	"fmt"
	"slices"
	"testing"
)

func docFn(m map[ManifestObject]map[string]any) func(ManifestObject) (map[string]any, bool) {
	return func(o ManifestObject) (map[string]any, bool) { d, ok := m[o]; return d, ok }
}

var (
	deploy = ManifestObject{Kind: "Deployment", Namespace: "payments", Name: "api"}
	svc    = ManifestObject{Kind: "Service", Namespace: "payments", Name: "api"}
	cm     = ManifestObject{Kind: "ConfigMap", Namespace: "payments", Name: "cfg"}
)

func TestDiffObjectsIdentity(t *testing.T) {
	from := DiffSide{Objects: []ManifestObject{deploy, svc}, Doc: docFn(map[ManifestObject]map[string]any{
		deploy: {"spec": map[string]any{"replicas": 2}}, svc: {"spec": map[string]any{"port": 80}}})}
	to := DiffSide{Objects: []ManifestObject{deploy, cm}, Doc: docFn(map[ManifestObject]map[string]any{
		deploy: {"spec": map[string]any{"replicas": 3}}, cm: {}})}
	d := DiffObjects(from, to, true)
	if d.AddedCount != 1 || d.Added[0] != (ObjectRef{"ConfigMap", "payments", "cfg"}) || d.RemovedCount != 1 || d.Removed[0].Kind != "Service" ||
		d.ChangedCount != 1 || !slices.Equal(d.Changed[0].Paths, []string{"spec.replicas"}) || d.Completeness != "complete" {
		t.Fatalf("%+v", d)
	}
	if d.Line() != "1 added, 1 removed, 1 changed, 0 unknown (complete)" || d.Added[0].String() != "ConfigMap payments/cfg" || (ObjectRef{Kind: "Namespace", Name: "x"}).String() != "Namespace x" {
		t.Fatal(d.Line())
	}
	// Exact also reads what the new side dropped.
	from.Doc = docFn(map[ManifestObject]map[string]any{deploy: {"spec": map[string]any{"replicas": 3, "paused": true}}, svc: {}})
	if d := DiffObjects(from, to, true); d.ChangedCount != 1 || !slices.Equal(d.Changed[0].Paths, []string{"spec.paused"}) {
		t.Fatalf("dropped field: %+v", d)
	}
	if d := DiffObjects(from, to, false); d.ChangedCount != 0 || d.Unchanged != 1 {
		t.Fatalf("subset ignores what the live side adds: %+v", d)
	}
}

func TestDiffObjectsSubsetIgnoresDefaults(t *testing.T) {
	live := map[string]any{"metadata": map[string]any{"name": "api", "uid": "u"}, "status": map[string]any{"ready": 1},
		"spec": map[string]any{"replicas": int64(2), "template": map[string]any{"spec": map[string]any{"containers": []any{
			map[string]any{"name": "api", "image": "a:1", "terminationMessagePath": "/dev/termination-log"}}}}}}
	bundle := map[string]any{"metadata": map[string]any{"name": "api"},
		"spec": map[string]any{"replicas": 2, "template": map[string]any{"spec": map[string]any{"containers": []any{
			map[string]any{"name": "api", "image": "a:1"}}}}}}
	from := DiffSide{Objects: []ManifestObject{deploy}, Doc: docFn(map[ManifestObject]map[string]any{deploy: live})}
	to := DiffSide{Objects: []ManifestObject{deploy}, Doc: docFn(map[ManifestObject]map[string]any{deploy: bundle})}
	if d := DiffObjects(from, to, false); d.Unchanged != 1 || d.ChangedCount != 0 {
		t.Fatalf("defaults read as a change: %+v", d)
	}
	bundle["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)["containers"].([]any)[0].(map[string]any)["image"] = "a:2"
	bundle["spec"].(map[string]any)["paused"] = true
	if d := DiffObjects(from, to, false); d.ChangedCount != 1 || !slices.Equal(d.Changed[0].Paths, []string{"spec.paused", "spec.template.spec.containers[0].image"}) {
		t.Fatalf("%+v", d)
	}
	// A list of another length, and a mapping where a scalar was, compare
	// whole.
	if got := subsetPaths(map[string]any{"a": []any{1, 2}, "b": map[string]any{"c": 1}}, map[string]any{"a": []any{1}, "b": "x"}, 20); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatal(got)
	}
	if got := subsetPaths(map[string]any{"a": 1, "b": 2, "c": 3}, map[string]any{}, 2); len(got) != 2 {
		t.Fatal(got)
	}
	var out []string
	walkSubset("", map[string]any{"a": 1}, "x", &out, 20)
	walkSubset("", []any{1}, "x", &out, 20)
	walkSubset("", 1, 2, &out, 20)
	walkSubset("x", 1, 1, &out, 0)
	if !slices.Equal(out, []string{".", ".", "."}) {
		t.Fatal(out)
	}
}

func TestDiffObjectsTemplatedIsUnknown(t *testing.T) {
	// No document (a template) on a side, and a document that is no JSON.
	from := DiffSide{Objects: []ManifestObject{deploy, svc}, Doc: docFn(map[ManifestObject]map[string]any{svc: {"x": func() {}}})}
	to := DiffSide{Objects: []ManifestObject{deploy, svc}, Doc: docFn(map[ManifestObject]map[string]any{deploy: {}, svc: {}})}
	d := DiffObjects(from, to, true)
	if d.UnknownCount != 2 || d.Unchanged != 0 || d.Completeness != "partial" {
		t.Fatalf("%+v", d)
	}
	if d := DiffObjects(DiffSide{Objects: []ManifestObject{deploy}}, to, true); d.UnknownCount != 1 || d.AddedCount != 1 {
		t.Fatalf("nil doc func: %+v", d)
	}
	// A side not read whole turns what only the other applies unknown.
	d = DiffObjects(DiffSide{Unread: []string{"registry down"}}, DiffSide{Objects: []ManifestObject{deploy}}, true)
	if d.AddedCount != 0 || d.UnknownCount != 2 || d.Completeness != "partial" {
		t.Fatalf("unread from: %+v", d)
	}
	d = DiffObjects(DiffSide{Objects: []ManifestObject{deploy}}, DiffSide{Unread: []string{"x"}}, true)
	if d.RemovedCount != 0 || d.UnknownCount != 2 {
		t.Fatalf("unread to: %+v", d)
	}
}

func many(n int, kind string) ([]ManifestObject, map[ManifestObject]map[string]any) {
	out, m := make([]ManifestObject, n), map[ManifestObject]map[string]any{}
	for i := range out {
		out[i] = ManifestObject{Kind: kind, Namespace: "p", Name: fmt.Sprint(i)}
		m[out[i]] = map[string]any{"v": i}
	}
	return out, m
}

func TestDiffObjectsBounded(t *testing.T) {
	want := map[string]any{}
	for i := range 30 {
		want[fmt.Sprint("k", i)] = i
	}
	if got := subsetPaths(want, map[string]any{}, MaxChangedPaths); len(got) != MaxChangedPaths {
		t.Fatal(len(got))
	}
	have := map[string]any{"x": 1}
	from := DiffSide{Objects: []ManifestObject{deploy}, Doc: docFn(map[ManifestObject]map[string]any{deploy: have})}
	to := DiffSide{Objects: []ManifestObject{deploy}, Doc: docFn(map[ManifestObject]map[string]any{deploy: want})}
	if d := DiffObjects(from, to, true); len(d.Changed[0].Paths) != MaxChangedPaths {
		t.Fatal(d.Changed[0].Paths)
	}
	from.Doc = docFn(map[ManifestObject]map[string]any{deploy: {"y": 1}})
	to.Doc = docFn(map[ManifestObject]map[string]any{deploy: {"z": 1}})
	if d := DiffObjects(from, to, true); !slices.Equal(d.Changed[0].Paths, []string{"z", "y"}) {
		t.Fatal(d.Changed[0].Paths)
	}
}

func TestDiffObjectsStatusBounded(t *testing.T) {
	added, _ := many(1000, "ConfigMap")
	removed, _ := many(1000, "Secret")
	changed, oldDocs := many(1000, "Service")
	_, newDocs := many(1000, "Service")
	for k := range newDocs {
		newDocs[k] = map[string]any{"v": "changed"}
	}
	from := DiffSide{Objects: slices.Concat(removed, changed), Doc: docFn(oldDocs)}
	to := DiffSide{Objects: slices.Concat(added, changed), Doc: docFn(newDocs)}
	d := DiffObjects(from, to, true)
	if len(d.Added) != 50 || len(d.Removed) != 50 || len(d.Changed) != 50 || d.AddedCount != 1000 || d.RemovedCount != 1000 ||
		d.ChangedCount != 1000 || d.Completeness != "partial" {
		t.Fatalf("added %d/%d removed %d/%d changed %d/%d %s", len(d.Added), d.AddedCount, len(d.Removed), d.RemovedCount, len(d.Changed), d.ChangedCount, d.Completeness)
	}
	unread := make([]string, 1000)
	if d := DiffObjects(DiffSide{Unread: unread}, DiffSide{}, true); len(d.Unknown) != 50 || d.UnknownCount != 1000 || d.Completeness != "partial" {
		t.Fatalf("unknown %d/%d", len(d.Unknown), d.UnknownCount)
	}
}
