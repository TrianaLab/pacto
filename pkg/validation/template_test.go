package validation

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

func TestValidateTemplate(t *testing.T) {
	var r ValidationResult
	validateTemplate(&contract.Contract{}, &r)
	if len(r.Errors) != 0 {
		t.Fatalf("nil template: %v", r.Errors)
	}
	c := &contract.Contract{Service: contract.Service{Template: &contract.Template{Plugins: []contract.TemplatePlugin{{Name: "dockerfile"}, {Name: "dockerfile"}, {Name: "ci"}}}}}
	validateTemplate(c, &r)
	if len(r.Errors) != 1 || r.Errors[0].Code != "DUPLICATE_TEMPLATE_PLUGIN" || r.Errors[0].Path != "service.template.plugins[1].name" {
		t.Fatalf("duplicate: %v", r.Errors)
	}
}

// TestValidateTemplateSkeletons: a golden path's ladder, skeletons and a
// service's origin skeleton (2.6) parse and pass the schema, a repeated
// skeleton id is DUPLICATE_TEMPLATE_SKELETON, and a skeleton ref pinned
// by neither digest nor commit is refused by the schema.
func TestValidateTemplateSkeletons(t *testing.T) {
	var r ValidationResult
	c := &contract.Contract{Service: contract.Service{Template: &contract.Template{Skeletons: []contract.TemplateSkeleton{{ID: "go"}, {ID: "python"}, {ID: "go"}}}}}
	validateTemplate(c, &r)
	if len(r.Errors) != 1 || r.Errors[0].Code != "DUPLICATE_TEMPLATE_SKELETON" || r.Errors[0].Path != "service.template.skeletons[2].id" {
		t.Fatalf("duplicate: %v", r.Errors)
	}
	doc := func(ref string) string {
		return "pactoVersion: \"2.6\"\nservice:\n  name: p\n  version: 1.0.0\n  owner: {team: t}\n  template:\n    ladder: data\n    skeletons:\n      - {id: go, name: Go, ref: " + ref + "}\n"
	}
	for ref, want := range map[string]bool{
		"skeletons/go": true, "oci://ghcr.io/a/go@sha256:" + strings.Repeat("a", 64): true, "https://git.example/a/go#" + strings.Repeat("b", 40): true,
		"oci://ghcr.io/a/go:1.0.0": false, "https://git.example/a/go#main": false, "../go": false,
	} {
		raw := doc(ref)
		c, err := contract.Parse(strings.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		res := Validate(c, []byte(raw), nil)
		if res.IsValid() != want || c.Service.Template.Ladder != "data" || c.Service.Template.Skeletons[0].Name != "Go" {
			t.Errorf("%s: valid=%v %+v", ref, res.IsValid(), res.Errors)
		}
	}
	o, err := contract.Parse(strings.NewReader("pactoVersion: \"2.6\"\nservice:\n  name: s\n  version: 1.0.0\n  owner: {team: t}\n  origin: {ref: ../p, digest: sha256:" + strings.Repeat("a", 64) + ", skeleton: dotnet}\n"))
	if err != nil || o.Service.Origin.Skeleton != "dotnet" {
		t.Fatal(o, err)
	}
}

func TestValidateOrigin(t *testing.T) {
	for ref, wantErr := range map[string]bool{
		"oci://ghcr.io/a/b:1.0.0":                             false,
		"oci://ghcr.io/a/b@sha256:" + strings.Repeat("a", 64): false,
		"../paths/x":  false,
		"oci://":      true,
		"https://x/y": true,
	} {
		var r ValidationResult
		validateOrigin(&contract.Contract{Service: contract.Service{Origin: &contract.Origin{Ref: ref}}}, &r)
		if got := len(r.Errors) == 1 && r.Errors[0].Code == "INVALID_ORIGIN_REF" && r.Errors[0].Path == "service.origin.ref"; got != wantErr || (!wantErr && len(r.Errors) != 0) {
			t.Errorf("%q: %v", ref, r.Errors)
		}
	}
	var r ValidationResult
	validateOrigin(&contract.Contract{}, &r)
	if len(r.Errors) != 0 {
		t.Fatalf("nil origin: %v", r.Errors)
	}
}
