package architecture

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/catalog/starter"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// TestNoReaderOfPartVariables: a part's connection reaches only its head's
// adapter (delivery.Connections skips parts), so nothing in the starter
// catalog or the examples may read the variable a part's key would land in.
// For every part of every starter golden path (delivery.Parts) it greps every
// tracked file, docs included, for each EnvName(part, key).
func TestNoReaderOfPartVariables(t *testing.T) {
	root := repoRoot(t)
	starter := filepath.Join(root, "catalog", "starter")
	var templates []string
	for _, e := range starterGoldenPaths(t) {
		templates = append(templates, filepath.Join(starter, e.Path, "pacto.yaml"))
	}
	needles := map[string]string{} // variable -> golden path/part
	for _, tpl := range templates {
		for part, keys := range goldenPathParts(t, starter, tpl) {
			for _, k := range keys {
				needles[delivery.EnvName(part, k)] = filepath.Base(filepath.Dir(tpl)) + "/" + part
			}
		}
	}
	if len(needles) == 0 {
		t.Fatal("no starter golden path has a part: the test reads nothing")
	}
	// every source file of the starter catalog and the examples, Markdown included (a doc that tells a reader to read
	// a part's variable is a reader): git's tracked files, so a build output made from these sources (the demo's .wasm
	// under its gitignored dist/) is never read twice
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--", "catalog/starter", "examples").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	files := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	if len(files) < 2 {
		t.Fatal("git ls-files listed no starter or example file: the test reads nothing")
	}
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(root, rel)) //nolint:gosec // a tracked path under the repository root
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range slices.Sorted(maps.Keys(needles)) {
			if bytes.Contains(data, []byte(v)) {
				t.Errorf("%s reads %s, a key of the part %s, which only its head's adapter receives", rel, v, needles[v])
			}
		}
	}
}

// goldenPathParts are the parts of the golden path at tpl in each of its
// environments, each with the keys its interface's outputs declare. Each
// configuration resolves to the starter offering of the interface it
// references.
// starterGoldenPaths are the starter catalog's golden path entries, read
// through the one reader of its kinds (starter.Entries).
func starterGoldenPaths(t *testing.T) []starter.Entry {
	t.Helper()
	var out []starter.Entry
	for _, e := range starter.Entries() {
		if e.Kind == catalogpack.KindGoldenPath {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		t.Fatal("the starter catalog lists no golden path")
	}
	return out
}

func goldenPathParts(t *testing.T, starter, tpl string) map[string][]string {
	t.Helper()
	c := parseContract(t, tpl)
	refs, keys := validation.ConfigRefs{}, map[string][]string{}
	for _, cfg := range c.Configurations {
		slug, ok := block.InterfaceOf(cfg.Ref)
		if !ok {
			continue
		}
		dir := filepath.Join(starter, "offerings", slug)
		o := parseContract(t, filepath.Join(dir, "pacto.yaml"))
		fsys := os.DirFS(dir)
		refs[cfg.Name] = validation.ResolvedConfigRef{Name: cfg.Name, Ref: cfg.Ref, Provider: o, Offering: o,
			OfferingFS: fsys, ProviderFS: fsys, SchemaPath: o.SchemaOf(cfg.ProviderConfiguration)}
		if iface := parseContract(t, filepath.Join(starter, "interfaces", slug, "pacto.yaml")); iface.Interface != nil {
			keys[cfg.Name] = iface.Interface.Outputs.Keys
		}
	}
	rev := delivery.Revision{Digest: "sha256:golden", ContractRef: "oci://golden", ConfigRefs: refs,
		Bundle: &contract.Bundle{Contract: c, FS: os.DirFS(filepath.Dir(tpl))}}
	envs := []string{"default"}
	for _, e := range c.Environments {
		envs = append(envs, e.Name)
	}
	out := map[string][]string{}
	for _, env := range envs {
		idx, unread := delivery.Parts(rev, env)
		if unread != "" {
			t.Fatalf("%s in %s: %s", tpl, env, unread)
		}
		for _, part := range slices.Concat(slices.Collect(maps.Keys(idx.Head)), slices.Collect(maps.Keys(idx.Shared))) {
			out[part] = keys[part]
		}
	}
	return out
}

// parseContract parses the contract at p.
func parseContract(t *testing.T, p string) *contract.Contract {
	t.Helper()
	f, err := os.Open(p) //nolint:gosec // a path under the repository root
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	c, err := contract.Parse(f)
	if err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return c
}
