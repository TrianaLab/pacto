package pactify

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/override"
)

// skeletonPath is a golden path offering a go and a python skeleton, with
// extra files added to it.
func skeletonPath(extra fstest.MapFS) fstest.MapFS {
	fsys := fstest.MapFS{
		"pacto.yaml": {Data: []byte(`pactoVersion: "2.6"
service:
  name: http-postgres
  version: 1.0.0
  owner: {team: platform}
  template:
    skeletons:
      - {id: go, ref: skeletons/go}
      - {id: python, ref: skeletons/python}
`)},
		"docs/runbook.md":         {Data: []byte("# Runbook\n")},
		"skeletons/go/main.go":    {Data: []byte("package main\n")},
		"skeletons/python/app.py": {Data: []byte("print('hi')\n")},
	}
	for k, v := range extra {
		fsys[k] = v
	}
	return fsys
}

func TestTemplatePicksSkeleton(t *testing.T) {
	r, c := mustFromPath(t, skeletonPath(nil), Options{Template: &Template{Skeleton: "go"}}, override.Overrides{})
	if got := file(t, r, "main.go"); got.Action != Add || got.Content != "package main\n" {
		t.Errorf("main.go: %+v", got)
	}
	for _, f := range r.Files {
		if strings.HasPrefix(f.Path, "skeletons/") || f.Path == "app.py" {
			t.Errorf("copied %s", f.Path)
		}
	}
	if c.Service.Origin == nil || c.Service.Origin.Skeleton != "go" {
		t.Errorf("origin: %+v", c.Service.Origin)
	}
}

func TestTemplateSkeletonRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, skeleton string
		extra          fstest.MapFS
		want           string
	}{
		{"none picked", "", nil, "pick one with --language"},
		{"collides", "go", fstest.MapFS{"main.go": {Data: []byte("x\n")}}, "a file the golden path also writes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := fromPath(t, skeletonPath(tc.extra), Options{Template: &Template{Skeleton: tc.skeleton}}, override.Overrides{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}
