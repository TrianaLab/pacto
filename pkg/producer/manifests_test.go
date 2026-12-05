package producer

import (
	"strings"
	"testing"
)

func TestManifestsPinPackagesWithDependencyResolutionOff(t *testing.T) {
	d := Doc{Name: "provider-aws", Version: "1.14.0", Spec: Spec{Type: TypeProvider, Package: "x/provider-aws:v1@sha256:a",
		Dependencies: []Package{{Type: TypeProvider, Package: "x/provider-family-aws:v1@sha256:b"}, {Type: TypeFunction, Package: "x/fn@sha256:c"}}}}
	objs, err := Manifests(d, nil, "r@sha256:d")
	if err != nil || len(objs) != 5 {
		t.Fatalf("%d objects, %v", len(objs), err)
	}
	var kinds []string
	for _, o := range objs {
		kinds = append(kinds, o["kind"].(string)+"/"+o["metadata"].(map[string]any)["name"].(string))
		if o["kind"] == "DeploymentRuntimeConfig" {
			continue
		}
		if spec := o["spec"].(map[string]any); spec["skipDependencyResolution"] != true {
			t.Fatalf("%v resolves its dependencies", o)
		}
		meta := o["metadata"].(map[string]any)
		if meta["labels"].(map[string]any)[labelBlock] != "provider-aws" || meta["annotations"].(map[string]any)[AnnotationSource] != "r@sha256:d" {
			t.Fatalf("metadata %v", meta)
		}
	}
	want := "DeploymentRuntimeConfig/pacto-provider-family-aws Provider/provider-family-aws Function/fn DeploymentRuntimeConfig/pacto-provider-aws Provider/provider-aws"
	if strings.Join(kinds, " ") != want {
		t.Fatalf("objects %v", kinds)
	}
	if y := ManifestsYAML(objs); strings.Count(y, "---\n") != 4 || !strings.Contains(y, "skipDependencyResolution: true") {
		t.Fatalf("yaml %s", y)
	}
}

func TestManifestsByType(t *testing.T) {
	for typ, n := range map[string]int{TypeFunction: 1, TypeConfiguration: 1, TypeChart: 0} {
		objs, err := Manifests(Doc{Name: "p", Spec: Spec{Type: typ, Package: "x/p@sha256:a"}}, nil, "s")
		if err != nil || len(objs) != n {
			t.Fatalf("%s: %d objects, %v", typ, len(objs), err)
		}
	}
	chart := Doc{Name: "h", Spec: Spec{Type: TypeHosted, Hosted: &Hosted{Base: "chart", Files: []string{"Chart.yaml"}}}}
	if objs, err := Manifests(chart, nil, "s"); err != nil || len(objs) != 0 {
		t.Fatalf("a hosted chart installs %v (%v)", objs, err)
	}
}

func TestManifestsHostedFiles(t *testing.T) {
	d := Doc{Name: "q", Spec: Spec{Type: TypeHosted, Hosted: &Hosted{Base: "composition", Files: []string{"xrd.yaml", "c.yaml"}}}}
	files := map[string][]byte{
		"xrd.yaml": []byte("apiVersion: apiextensions.crossplane.io/v1\nkind: CompositeResourceDefinition\nmetadata: {name: xqueues.acme.io}\n"),
		"c.yaml": []byte("apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\n" +
			"metadata: {name: queue, labels: {tier: small, pacto.trianalab.io/block: other}, annotations: {pacto.trianalab.io/offering: queue}}\n"),
	}
	objs, err := Manifests(d, files, "s")
	if err != nil || len(objs) != 2 {
		t.Fatalf("%d objects, %v", len(objs), err)
	}
	// A hosted file's own labels and annotations stay; Pacto's are set over them.
	meta := objs[1]["metadata"].(map[string]any)
	labels, anns := meta["labels"].(map[string]any), meta["annotations"].(map[string]any)
	if labels["tier"] != "small" || labels[labelBlock] != "q" || anns["pacto.trianalab.io/offering"] != "queue" || anns[AnnotationSource] != "s" {
		t.Fatalf("metadata %v", meta)
	}
	own := Doc{Name: "q", Spec: Spec{Type: TypeHosted, Hosted: &Hosted{Base: BaseOwn, Files: d.Spec.Hosted.Files}}}
	if objs, err := Manifests(own, files, "s"); err != nil || len(objs) != 2 {
		t.Fatalf("a hosted producer with its own files installs %d objects, %v", len(objs), err)
	}
	for name, file := range map[string]string{
		"not yaml":   "[",
		"empty":      "",
		"other kind": "apiVersion: rbac.authorization.k8s.io/v1\nkind: ClusterRole\nmetadata: {name: x}\n",
		"other api":  "apiVersion: example.io/v1\nkind: Composition\nmetadata: {name: x}\n",
		"unnamed":    "apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\n",
		"namespaced": "apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nmetadata: {name: x, namespace: y}\n",
	} {
		files["xrd.yaml"] = []byte(file)
		if _, err := Manifests(d, files, "s"); err == nil {
			t.Fatalf("%s: a hosted file installs", name)
		}
	}
}
