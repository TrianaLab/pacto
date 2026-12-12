package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// writeSkeletonPath writes a golden path that offers a go and a python
// skeleton and assigns the data ladder.
func writeSkeletonPath(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "paths", "http-postgres")
	for name, data := range map[string]string{
		"pacto.yaml": `pactoVersion: "2.6"
service:
  name: http-postgres
  version: 1.0.0
  owner: {team: platform}
  summary: An HTTP API
  template:
    ladder: data
    skeletons:
      - {id: go, name: Go, ref: skeletons/go}
      - {id: python, name: Python, ref: skeletons/python}
`,
		"docs/runbook.md":           "# Runbook\n",
		"skeletons/go/main.go":      "package main\n",
		"skeletons/go/go.mod":       "module x\n",
		"skeletons/python/app.py":   "print('hi')\n",
		"skeletons/python/sub/x.py": "x = 1\n",
	} {
		p := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestInitFromLanguage (27o, DM-08): --language copies the picked
// skeleton's files to the service root, leaves the other skeletons out and
// records the skeleton in service.origin; a path with several skeletons
// needs --language, and an id it does not offer lists the ones it does.
func TestInitFromLanguage(t *testing.T) {
	t.Parallel()
	from := writeSkeletonPath(t)
	target := filepath.Join(t.TempDir(), "orders")
	if _, err := (&Service{}).InitFrom(t.Context(), InitOptions{Dir: target, Owner: "checkout"}, InitFrom{From: from, Skeleton: "python"}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"app.py": true, "sub/x.py": true, "main.go": false, "skeletons/python/app.py": false, "docs/runbook.md": true} {
		if _, err := os.Stat(filepath.Join(target, name)); (err == nil) != want {
			t.Errorf("%s: present=%v", name, err == nil)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(target, "pacto.yaml"))
	if !strings.Contains(string(raw), "skeleton: python") || strings.Contains(string(raw), "ladder:") {
		t.Errorf("contract:\n%s", raw)
	}
	for id, want := range map[string]string{"": "pick one with --language (go, python)", "rust": "pick one of go, python"} {
		_, err := (&Service{}).InitFrom(t.Context(), InitOptions{Dir: filepath.Join(t.TempDir(), "x"), Owner: "checkout"}, InitFrom{From: from, Skeleton: id})
		if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || !strings.Contains(r.Message, want) {
			t.Errorf("%q: %v", id, err)
		}
	}
}

// TestCreateChecksBundlesAlongTheLadder (DM-09): a create from a golden
// path whose ladder has an environment that does not offer an offering the
// path bundles is OfferingNotAccepted at environments.<env>; with no
// platform map read the plan notes AVAILABILITY_UNCHECKED, never a pass;
// with every environment offering it the create plans with no note; the
// language picked reaches pacto init.
func TestCreateChecksBundlesAlongTheLadder(t *testing.T) {
	e := newCreateEnv(t, nil)
	golden := goldenHTTP(e.host, "2.6", "")
	golden["pacto.yaml"] = strings.Replace(golden["pacto.yaml"], "template: {}", "template:\n    ladder: data\n    skeletons: [{id: go, ref: skeletons/go}]", 1)
	golden["skeletons/go/main.go"] = "package main\n"
	e.path = "oci://" + e.host + "/acme/paths/go-http@" + e.publishBundle(t, e.host+"/acme/paths/go-http", "1.6.0", golden, nil)
	req := e.createReq(t)
	req.Create.Skeleton = "go"
	p, _ := e.plan(t, req)
	if !slices.ContainsFunc(p.Notes, func(n string) bool { return strings.HasPrefix(n, "AVAILABILITY_UNCHECKED service.template.ladder") }) ||
		!strings.Contains(p.Create.InitCLI, "--language go") {
		t.Fatalf("%v %s", p.Notes, p.Create.InitCLI)
	}
	e.svc.Availability = func(context.Context) (block.Availability, error) {
		return block.Availability{"data": {{Name: "dev", Offerings: []string{"postgresql"}}, {Name: "data-staging"}}}, nil
	}
	_, ce := e.planRefused(t, e.createReq(t))
	if r := ce.DeclareError; r == nil || r.Code != refusal.OfferingNotAccepted || r.Path != "environments.data-staging" {
		t.Fatalf("%+v", ce)
	}
	e.svc.Availability = func(context.Context) (block.Availability, error) {
		return block.Availability{"data": {{Name: "dev", Offerings: []string{"postgresql"}}}}, nil
	}
	if p, _ := e.plan(t, e.createReq(t)); slices.ContainsFunc(p.Notes, func(n string) bool { return strings.Contains(n, "AVAILABILITY") }) {
		t.Fatal(p.Notes)
	}
}

// TestUpgradeMergesTheSkeletonTheServiceStartedFrom: an upgrade reads each
// revision with the skeleton service.origin records at the service root
// and no skeleton folder; a revision that no longer offers it, or offers
// it from an unpinned reference, is OriginUpgradeConflict; an external
// skeleton is fetched first;
// the moved origin keeps the skeleton.
func TestUpgradeMergesTheSkeletonTheServiceStartedFrom(t *testing.T) {
	path := func(skeletons string) fstest.MapFS {
		return fstest.MapFS{
			"pacto.yaml":           {Data: []byte("pactoVersion: \"2.6\"\nservice:\n  name: p\n  version: 1.0.0\n  owner: {team: t}\n  template:\n    skeletons: " + skeletons + "\n")},
			"docs/a.md":            {Data: []byte("a")},
			"skeletons/go/main.go": {Data: []byte("go")},
			"skeletons/py/app.py":  {Data: []byte("py")},
		}
	}
	local := path("[{id: go, ref: skeletons/go}, {id: py, ref: skeletons/py}]")
	files, err := (&Service{}).skeletonFiles(t.Context(), local, "go", nil, false)
	if err != nil || len(files) != 2 || string(files["main.go"]) != "go" || files["docs/a.md"] == nil {
		t.Fatal(files, err)
	}
	if files, err := (&Service{}).skeletonFiles(t.Context(), local, "", nil, false); err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	plain := fstest.MapFS{"pacto.yaml": {Data: []byte(goldenPathYAML)}, "skeletons/go/main.go": {Data: []byte("go")}}
	if files, err := (&Service{}).skeletonFiles(t.Context(), plain, "", nil, false); err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	if _, err := (&Service{}).skeletonFiles(t.Context(), local, "rust", nil, false); codeOf(err) != refusal.OriginUpgradeConflict {
		t.Fatal(err)
	}
	remote := path("[{id: go, ref: \"oci://r/s/go@sha256:" + strings.Repeat("a", 64) + "\"}]")
	if _, err := (&Service{}).skeletonFiles(t.Context(), remote, "go", nil, false); err == nil {
		t.Fatal("an external skeleton merged with no bundle store to fetch it")
	}
	tag := path("[{id: go, ref: \"oci://r/s/go:1\"}]")
	if _, err := (&Service{}).skeletonFiles(t.Context(), tag, "go", nil, false); codeOf(err) != refusal.OriginUpgradeConflict {
		t.Fatal(err)
	}
	raw := []byte("pactoVersion: \"2.6\"\nservice:\n  name: s\n  version: 0.1.0\n  owner: {team: t}\n  origin: {ref: oci://r/p:1, digest: sha256:x, skeleton: go}\n")
	base := fstest.MapFS{"pacto.yaml": {Data: []byte(goldenPathYAML)}}
	out, _, err := upgradeContract(raw, base, base, contract.Origin{Ref: "oci://r/p:2", Digest: "sha256:y", Skeleton: "go"})
	if err != nil || !strings.Contains(string(out), "skeleton: go") {
		t.Fatalf("%s %v", out, err)
	}
}
