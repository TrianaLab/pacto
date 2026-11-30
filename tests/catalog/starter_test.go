// Package catalog holds the static tests of the starter catalog source tree
// (catalog/starter) and of the builder that packs it (cmd/gencatalogpack):
// every offering closed and tiered, everything pinned by digest, no
// credential, golden paths that validate against the tree and declare
// readiness, a manifest that lists every entry. make ci-gates runs them;
// ci-test drops every /tests/ package.
package catalog

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/catalogpack"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

const tree = "../../catalog/starter"

func source(t *testing.T) *catalogsrc.Source {
	t.Helper()
	s, err := catalogsrc.Load(tree)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// entries are the tree's entries of kind.
func entries(s *catalogsrc.Source, kind string) []catalogsrc.Entry {
	var out []catalogsrc.Entry
	for _, e := range s.Entries {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

// yamlDocs decodes the one YAML document in path.
func yamlDoc(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return m
}

// compositionNames are the names of the Compositions in the package dir.
func compositionNames(t *testing.T, dir string) []string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "composition-*.yaml"))
	var out []string
	for _, f := range files {
		m := yamlDoc(t, f)
		meta, _ := m["metadata"].(map[string]any)
		n, _ := meta["name"].(string)
		if "composition-"+n+".yaml" != filepath.Base(f) {
			t.Errorf("%s: Composition %q is not named after its file", f, n)
		}
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// offeringSchema is the provisioning schema of the offering entry e.
func offeringSchema(t *testing.T, e catalogsrc.Entry) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(tree, e.Path, "configuration", "provisioning.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// leaves calls fn with the path of every property under the object schema
// node and the property's schema.
func leaves(node map[string]any, path []string, fn func(path []string, prop map[string]any)) {
	props, _ := node["properties"].(map[string]any)
	for k, v := range props {
		p, _ := v.(map[string]any)
		at := append(slices.Clone(path), k)
		fn(at, p)
		leaves(p, at, fn)
	}
}

func TestStarterOfferingsClosedAndTiered(t *testing.T) {
	s := source(t)
	seen := map[string]string{}
	for _, e := range entries(s, catalogpack.KindOffering) {
		doc := offeringSchema(t, e)
		if open := schemax.OpenPaths(doc); len(open) > 0 {
			t.Errorf("%s: the parameter schema is open at %v", e.Name, open)
		}
		leaves(doc, nil, func(path []string, prop map[string]any) {
			at := e.Name + "." + strings.Join(path, ".")
			if _, declared := schemax.TierAt(doc, path); !declared {
				t.Errorf("%s: no %s", at, schemax.TierKeyword)
			}
			switch prop["type"] {
			case "string":
				if prop["enum"] == nil && prop["maxLength"] == nil {
					t.Errorf("%s: a string with no enum and no maxLength", at)
				}
			case "integer", "number":
				if prop["minimum"] == nil || prop["maximum"] == nil {
					t.Errorf("%s: a number with no minimum or maximum", at)
				}
			}
		})
		props, _ := doc["properties"].(map[string]any)
		class, _ := props[schemax.ClassProperty].(map[string]any)
		var enum []string
		for _, v := range class["enum"].([]any) {
			enum = append(enum, v.(string))
		}
		pkg := filepath.Join(tree, "crossplane", e.Name)
		if names := compositionNames(t, pkg); !slices.Equal(enum, names) {
			t.Errorf("%s: class enum %v, Compositions %v", e.Name, enum, names)
		}
		// Compositions are cluster-scoped: a class name is the catalog's.
		for _, c := range enum {
			if other, ok := seen[c]; ok {
				t.Errorf("class %s of %s is also a class of %s", c, e.Name, other)
			}
			seen[c] = e.Name
		}
	}
}

// walkFiles calls fn on every file under the tree.
func walkFiles(t *testing.T, fn func(path string, data []byte)) {
	t.Helper()
	err := filepath.WalkDir(tree, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		fn(p, b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

var (
	imageLine = regexp.MustCompile(`(?m)^\s*(?:-\s+)?image:[ \t]*(\S+)`)
	imageRef  = regexp.MustCompile(`"([a-z0-9.-]+\.[a-z]+(?:/[a-z0-9._-]+)+:[\w.-]+[^"]*)"`)
	pinned    = regexp.MustCompile(`@sha256:[0-9a-f]{64}$`)
	digestPin = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	// A mirrored upstream chart: an OCIRepository on the release's mirror,
	// pinned by digest.
	mirrorRef = regexp.MustCompile(`url: oci://ghcr\.io/trianalab/pacto/mirror/([a-z0-9-]+)\n\s*ref: \{digest: (sha256:[0-9a-f]{64})\}`)
)

func TestCatalogPinsByDigest(t *testing.T) {
	walkFiles(t, func(p string, b []byte) {
		if !strings.Contains(p, "/crossplane/") {
			return
		}
		for _, m := range imageLine.FindAllStringSubmatch(string(b), -1) {
			if !pinned.MatchString(m[1]) {
				t.Errorf("%s: image %s is not pinned by digest", p, m[1])
			}
		}
		for _, m := range imageRef.FindAllStringSubmatch(string(b), -1) {
			if !pinned.MatchString(m[1]) {
				t.Errorf("%s: %s is not pinned by digest", p, m[1])
			}
		}
		// The one reference no entry pins: the vcluster composition's
		// member operator chart, read from the host install's ConfigMap
		// (pacto-operator-idp-member), so the inner operator matches the
		// host and an operator release never changes a published entry.
		// Every other upstream chart is pinned by OCI digest: a Git commit
		// or a tag is not a pin, and a chart with no OCI release is
		// mirrored byte for byte (release/mirror/<chart>).
		if strings.Contains(string(b), "kind: GitRepository\n") {
			t.Errorf("%s: an upstream chart comes from a GitRepository; pin it by OCI digest", p)
		}
		for _, m := range mirrorRef.FindAllStringSubmatch(string(b), -1) {
			raw, err := os.ReadFile(filepath.Join("..", "..", "release", "mirror", m[1], "manifest.json"))
			if err != nil || fmt.Sprintf("sha256:%x", sha256.Sum256(raw)) != m[2] {
				t.Errorf("%s: mirror %s pins %s, release/mirror/%s/manifest.json is another digest (%v)", p, m[1], m[2], m[1], err)
			}
		}
	})
	for _, e := range entries(source(t), catalogpack.KindPackage) {
		m := yamlDoc(t, filepath.Join(tree, e.Path, "crossplane.yaml"))
		spec, _ := m["spec"].(map[string]any)
		deps, _ := spec["dependsOn"].([]any)
		for _, d := range deps {
			dep, _ := d.(map[string]any)
			if v, _ := dep["version"].(string); !digestPin.MatchString(v) {
				t.Errorf("%s: dependency %v is not pinned by digest", e.Name, dep)
			}
		}
	}
}

var (
	literalSecret = regexp.MustCompile(`(?i)\b(access_?key|secret_?key|password)[a-z_]*"?\s*[:=]\s*["']?[^\s"'{]`)
	cloudProvider = regexp.MustCompile(`(?i)providerConfigRef|provider-(aws|gcp|azure|upjet|family)|^\s*-\s*provider:`)
)

func TestCatalogHasNoCredentials(t *testing.T) {
	walkFiles(t, func(p string, b []byte) {
		if !strings.HasSuffix(p, ".yaml") && !strings.HasSuffix(p, ".json") {
			return
		}
		for _, line := range strings.Split(string(b), "\n") {
			if literalSecret.MatchString(line) || cloudProvider.MatchString(line) {
				t.Errorf("%s: %s", p, strings.TrimSpace(line))
			}
		}
	})
	for _, line := range []string{`password: hunter22`, `accessKey: AKIA0000`, `- provider: xpkg.upbound.io/upbound/provider-aws-rds`, `  providerConfigRef: {name: default}`} {
		if !literalSecret.MatchString(line) && !cloudProvider.MatchString(line) {
			t.Errorf("the scan misses %q", line)
		}
	}
}

// TestGoldenPathsDeclareReadiness: every golden path declares readiness
// with a tls-certificate claim and a closed template variables schema
// (KB-S8-1), which the block suite renders at each variable's bounds.
func TestGoldenPathsDeclareReadiness(t *testing.T) {
	s := source(t)
	paths := entries(s, catalogpack.KindTemplate)
	if len(paths) == 0 {
		t.Fatal("the tree holds no golden path")
	}
	for _, e := range paths {
		b, err := s.Bundle(t.Context(), e)
		if err != nil {
			t.Fatal(err)
		}
		var vars map[string]any
		if data, err := fs.ReadFile(b.FS, block.VariablesFile); err != nil || json.Unmarshal(data, &vars) != nil || vars["additionalProperties"] != false {
			t.Errorf("%s: no closed %s (%v)", e.Name, block.VariablesFile, err)
		}
		r := b.Contract.Readiness
		if r == nil || r.MinScore == nil || len(r.Claims) == 0 {
			t.Errorf("%s: no readiness section with minScore and claims", e.Name)
			continue
		}
		if !slices.ContainsFunc(r.Claims, func(c contract.ReadinessClaim) bool { return c.ID == "tls-certificate" }) {
			t.Errorf("%s: no tls-certificate claim", e.Name)
		}
	}
}

// fakeXpkg writes a random image as the package file: the build needs no
// crossplane CLI to be tested.
func fakeXpkg(_, out string) error {
	img, _ := random.Image(64, 1)
	return tarball.WriteToFile(out, name.MustParseReference("pkg.test/x:1"), img)
}

func TestCatalogManifestListsEveryEntry(t *testing.T) {
	s := source(t)
	listed := map[string]bool{}
	for _, e := range s.Entries {
		listed[e.Path] = true
	}
	for _, kind := range []string{"offerings", "templates", "crossplane"} {
		dirs, _ := os.ReadDir(filepath.Join(tree, kind))
		for _, d := range dirs {
			if !listed[kind+"/"+d.Name()] {
				t.Errorf("%s/%s is not in catalog.yaml", kind, d.Name())
			}
			delete(listed, kind+"/"+d.Name())
		}
	}
	for p := range listed {
		t.Errorf("catalog.yaml lists %s, which does not exist", p)
	}

	const base = "registry.test/acme"
	built, err := s.Build(t.Context(), base, "1.2.0", t.TempDir(), fakeXpkg)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(built.Pack)
	p, err := catalogpack.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	digests := map[string]string{}
	for _, e := range p.Entries {
		kinds[e.Kind]++
		digests[e.Kind+"/"+e.Name] = e.Digest()
		if !strings.HasPrefix(e.Ref, base+"/catalog/"+e.Path()+"@") {
			t.Errorf("%s: published at %s", e.Name, e.Ref)
		}
	}
	if kinds[catalogpack.KindOffering] != 14 || kinds[catalogpack.KindTemplate] != 3 || kinds[catalogpack.KindPackage] != 14 || p.Name != "starter-catalog" {
		t.Fatalf("pack %s lists %v", p.Name, kinds)
	}
	// A golden path names each offering it consumes at the digest the pack
	// lists, and says so in its references.
	gp := built.Bundles["http-postgres"]
	for _, ref := range []string{"postgresql", "bucket"} {
		want := "oci://" + base + "/catalog/" + ref + ":1.0.0@" + digests["offering/"+ref]
		if !strings.Contains(string(gp.RawYAML), want) {
			t.Errorf("http-postgres does not reference %s", want)
		}
	}
	for _, e := range p.Entries {
		if e.Name == "http-postgres" && !slices.Equal(e.References, []string{"postgresql", "bucket"}) {
			t.Errorf("http-postgres references %v", e.References)
		}
	}
}

func TestGoldenPathsValidateAgainstPack(t *testing.T) {
	s := source(t)
	if err := s.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries(s, catalogpack.KindTemplate) {
		r, err := s.Check(t.Context(), e, true)
		if err != nil || !r.Valid {
			t.Fatalf("%s: %v %v", e.Name, err, r.Errors)
		}
		// Without the tree's resolver the references do not resolve: that
		// is why the builder resolves them in the tree.
		r, err = s.Check(t.Context(), e, false)
		if err != nil || r.Valid || !slices.ContainsFunc(r.Errors, func(v contract.ValidationError) bool { return v.Code == "CONFIG_REF_UNRESOLVED" }) {
			t.Errorf("%s without the tree's resolver: %v %v", e.Name, err, r.Errors)
		}
	}
}

// voice is what the catalog's copy never says: "impossible" and "proves"
// (#452 D9) and a serial comma.
var voice = regexp.MustCompile(`(?i)\bimpossible\b|\bproves?\b|, \w+(?: \w+)?, (?:and|or) `)

func TestCatalogDocsVoice(t *testing.T) {
	walkFiles(t, func(p string, b []byte) {
		if !strings.HasSuffix(p, ".md") {
			return
		}
		for _, line := range strings.Split(string(b), "\n") {
			if voice.MatchString(line) {
				t.Errorf("%s: %s", p, line)
			}
		}
	})
	for _, line := range []string{"this proves it", "uri, host, and port", "a, b, or c"} {
		if !voice.MatchString(line) {
			t.Errorf("the voice check misses %q", line)
		}
	}
}
