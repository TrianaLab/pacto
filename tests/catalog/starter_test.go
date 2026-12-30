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
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/schemax"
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
	for _, e := range entries(s, catalogpack.KindOffering) {
		doc := offeringSchema(t, e)
		if open := schemax.OpenPaths(doc); len(open) > 0 {
			t.Errorf("%s: the parameter schema is open at %v", e.Name, open)
		}
		leaves(doc, nil, func(path []string, prop map[string]any) {
			at := e.Name + "." + strings.Join(path, ".")
			if len(path) == 1 && path[0] == schemax.ExtensionsProperty && schemax.ReservedExtensions(prop) {
				return // each adapter's extensions schema closes and tiers it
			}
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
		for _, v := range anyList(class["enum"]) {
			enum = append(enum, v.(string))
		}
		if served, ok := servedClasses(t, s, e); ok {
			// An implementing offering serves every class of its core through
			// the adapters it binds; a core with no class enum (a model name)
			// serves the classes its adapters map.
			if names := slices.Sorted(maps.Keys(served)); enum != nil && !slices.Equal(enum, names) || len(names) == 0 {
				t.Errorf("%s: class enum %v, classes its adapters serve %v", e.Name, enum, names)
			}
			continue
		}
		if names := compositionNames(t, filepath.Join(tree, "crossplane", e.Name)); !slices.Equal(enum, names) {
			t.Errorf("%s: class enum %v, Compositions %v", e.Name, enum, names)
		}
	}
}

// TestCompositionNamesUnique: Compositions are cluster-scoped, so no two
// starter Compositions, legacy or adapter, share a name.
func TestCompositionNamesUnique(t *testing.T) {
	seen := map[string]string{}
	for _, f := range compositionFiles(t) {
		n, _ := yamlDoc(t, f)["metadata"].(map[string]any)["name"].(string)
		if other, ok := seen[n]; ok {
			t.Errorf("Composition %s is in %s and %s", n, f, other)
		}
		seen[n] = f
	}
}

// compositionFiles are the tree's Composition files: the interface and
// standalone packages' (crossplane/<x>) and the adapters'
// (adapters/<x>/<adapter>/crossplane).
func compositionFiles(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, glob := range []string{"crossplane/*/composition-*.yaml", "adapters/*/*/crossplane/composition-*.yaml"} {
		files, _ := filepath.Glob(filepath.Join(tree, glob))
		out = append(out, files...)
	}
	if len(out) == 0 {
		t.Fatal("no starter composition found")
	}
	return out
}

// servedClasses is, for the implementing offering e, each class an adapter
// it binds serves, with the Composition that adapter picks for it, read
// from the bound adapters' producers files; false for a standalone
// offering.
func servedClasses(t *testing.T, s *catalogsrc.Source, e catalogsrc.Entry) (map[string]string, bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(tree, e.Path, producer.OfferingFile))
	if err != nil {
		return nil, false
	}
	b, err := producer.ParseBinding(raw)
	if err != nil || !b.Implementing() {
		return nil, false
	}
	out := map[string]string{}
	for _, ref := range b.AdapterRefs() {
		ad := adapterBinding(t, s, ref)
		for class, comp := range ad.Classes {
			out[class] = comp
		}
	}
	return out, true
}

// adapterBinding is the producers file of the tree's adapter ref names.
func adapterBinding(t *testing.T, s *catalogsrc.Source, ref string) producer.Binding {
	t.Helper()
	repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	for _, a := range entries(s, catalogpack.KindAdapter) {
		if strings.HasSuffix(repo, "/catalog/"+a.PackPath()) {
			raw, err := os.ReadFile(filepath.Join(tree, a.Path, producer.OfferingFile))
			b, perr := producer.ParseBinding(raw)
			if err != nil || perr != nil {
				t.Fatalf("%s: %v %v", a.Name, err, perr)
			}
			return b
		}
	}
	t.Fatalf("%s names no adapter of the tree", ref)
	return producer.Binding{}
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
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
			if c, _ := dep["configuration"].(string); strings.HasPrefix(c, catalogsrc.SourceBase+"/catalog/crossplane/") {
				continue // a package of the tree: the build pins it to the digest it built
			}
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

// adapterProvider is the one cloud provider line the tree holds: an
// adapter package declaring the Crossplane provider it composes through
// (an upbound provider, or the Terraform provider that runs a vendor's
// own Terraform provider), pinned by digest on the next line
// (TestCatalogPinsByDigest).
var adapterProvider = regexp.MustCompile(`^\s*-\s*provider: (xpkg\.upbound\.io/upbound/provider-[a-z0-9-]+|xpkg\.crossplane\.io/crossplane-contrib/provider-terraform)$`)

// TestEveryStarterAdapterDeclaresCost: every adapter the tree lists states
// what an instance costs, and whether it says none follows from what it
// composes (billedBy), never from what it declares. A billed adapter (a
// cloud provider package, a secret store a provider serves, or the recipe
// pacto bootstrap runs on a host it creates) is never none; any other runs
// on the installation's own nodes and is none, or fits a free tier as
// producer.Cost.Scalar says it (every class 0 from an allowance checked within a year), so
// it cannot carry a price. Any adapter that is not none prices every class
// it serves (the recipe, its bootstrap targets alone), each price, empty
// price where the provider's page shows none, and allowance citing the
// https page it was read on and the date. A new adapter is covered with
// no edit here.
func TestEveryStarterAdapterDeclaresCost(t *testing.T) {
	adapters := entries(source(t), catalogpack.KindAdapter)
	if len(adapters) == 0 {
		t.Fatal("the tree lists no adapter")
	}
	for _, e := range adapters {
		b, err := os.ReadFile(filepath.Join(tree, e.Path, "producers.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := producer.ParseBinding(b)
		if err != nil {
			t.Fatalf("%s: %v", e.Name, err)
		}
		c, billed := doc.Cost, billedBy(t, e)
		switch {
		case c.IsZero():
			t.Errorf("%s declares no cost: none when it runs on the installation's own nodes, else a price per class", e.Name)
			continue
		case billed != "" && c.None:
			t.Errorf("%s is billed by %s and says cost none", e.Name, billed)
		case billed == "" && c.Scalar(time.Now()) != block.CostNone:
			t.Errorf("%s composes nothing a provider bills, so it runs on the installation's own nodes: cost none, or every class 0 from a dated allowance, not %+v", e.Name, c)
		case e.Name == app.StarterRecipe && len(c.Targets) == 0:
			t.Errorf("%s is the recipe pacto bootstrap runs and prices no bootstrap target", e.Name)
		case c.None:
			continue
		}
		classes := slices.Sorted(maps.Keys(doc.Classes))
		if got := slices.Sorted(maps.Keys(c.Classes)); !slices.Equal(got, classes) && (len(got) > 0 || len(c.Targets) == 0) {
			t.Errorf("%s prices classes %v, want every class %v", e.Name, got, classes)
		}
		priced := map[string]producer.ClassPrice{}
		for k, p := range c.Classes {
			priced["classes."+k] = p
		}
		for k, p := range c.Targets {
			priced["targets."+k] = p
		}
		for at, p := range priced {
			if !cited(p.Source, p.Checked) && (p.Allowance == nil || !cited(p.Allowance.Source, p.Allowance.Checked)) {
				t.Errorf("%s cost.%s cites no https page with the date it was read: %+v", e.Name, at, p)
			}
			if a := p.Allowance; a != nil && !cited(a.Source, a.Checked) {
				t.Errorf("%s cost.%s.allowance cites no https page with the date it was read: %+v", e.Name, at, a)
			}
		}
	}
}

// cited is whether source is an https page and checked the date it was
// read on.
func cited(source, checked string) bool {
	_, err := time.Parse(producer.CheckedLayout, checked)
	return strings.HasPrefix(source, "https://") && err == nil
}

// inClusterStores are the External Secrets providers a store on the
// installation's own nodes uses (OpenBao answers the vault API); every
// other provider is a service someone bills.
var inClusterStores = []string{"vault", "kubernetes"}

// billedBy is who bills the adapter e's instances, "" when no one does:
// the cloud provider package its package declares (adapterProvider), the
// External Secrets provider any SecretStore it composes reads from when
// that is no in-cluster store, or the host provider when e is the recipe
// pacto bootstrap runs.
func billedBy(t *testing.T, e catalogsrc.Entry) string {
	if e.Name == app.StarterRecipe {
		return "the host each bootstrap target creates"
	}
	dir := filepath.Join(tree, e.Path, "crossplane")
	b, err := os.ReadFile(filepath.Join(dir, "crossplane.yaml"))
	if err != nil {
		t.Fatalf("%s: %v", e.Name, err)
	}
	if slices.ContainsFunc(strings.Split(string(b), "\n"), adapterProvider.MatchString) {
		return "its cloud provider package"
	}
	files, err := filepath.Glob(filepath.Join(dir, "composition-*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if p := storeProvider(string(b)); p != "" && !slices.Contains(inClusterStores, p) {
			return "the secret store provider " + p
		}
	}
	return ""
}

var (
	kindLine     = regexp.MustCompile(`^\s*kind:\s*(\S+)\s*$`)
	providerLine = regexp.MustCompile(`^\s*provider:\s*$`)
	keyLine      = regexp.MustCompile(`^\s*([A-Za-z0-9]+):`)
)

// storeProvider is the provider key under spec.provider of the first
// External Secrets SecretStore or ClusterSecretStore composition holds,
// "" when it composes none.
func storeProvider(composition string) string {
	lines := strings.Split(composition, "\n")
	store := false
	for i, l := range lines {
		if m := kindLine.FindStringSubmatch(l); m != nil {
			store = m[1] == "SecretStore" || m[1] == "ClusterSecretStore"
		}
		if !store || !providerLine.MatchString(l) || i+1 == len(lines) {
			continue
		}
		if m := keyLine.FindStringSubmatch(lines[i+1]); m != nil {
			return m[1]
		}
	}
	return ""
}

func TestCatalogHasNoCredentials(t *testing.T) {
	walkFiles(t, func(p string, b []byte) {
		if !strings.HasSuffix(p, ".yaml") && !strings.HasSuffix(p, ".json") {
			return
		}
		for _, line := range strings.Split(string(b), "\n") {
			if adapterProvider.MatchString(line) && strings.Contains(p, "/adapters/") && filepath.Base(p) == "crossplane.yaml" {
				continue
			}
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
	paths := entries(s, catalogpack.KindGoldenPath)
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
	var dirs []string
	for _, glob := range []string{"offerings/*", "golden-paths/*", "crossplane/*", "interfaces/*", "adapters/*/*", "adapters/*/*/crossplane", "gates/*", "ladders/*"} {
		found, _ := filepath.Glob(filepath.Join(tree, glob))
		for _, d := range found {
			rel, _ := filepath.Rel(tree, d)
			dirs = append(dirs, filepath.ToSlash(rel))
		}
	}
	for _, d := range dirs {
		if !listed[d] {
			t.Errorf("%s is not in catalog.yaml", d)
		}
		delete(listed, d)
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
	if kinds[catalogpack.KindOffering] != 18 || kinds[catalogpack.KindGoldenPath] != 5 || kinds[catalogpack.KindPackage] != 47 ||
		kinds[catalogpack.KindInterface] != 18 || kinds[catalogpack.KindAdapter] != 29 || kinds[catalogpack.KindGate] != 4 || kinds[catalogpack.KindLadder] != 1 || p.Name != "starter-catalog" {
		t.Fatalf("pack %s lists %v", p.Name, kinds)
	}
	// A golden path names each canonical interface it consumes (MQ1) at
	// the digest the pack lists, and says so in its references.
	gp := built.Bundles["http-postgres"]
	for ref, version := range map[string]string{"postgresql": "1.1.0", "bucket": "1.0.0", "backup": "1.2.0"} {
		want := "oci://" + base + "/catalog/interfaces/" + ref + ":" + version + "@" + digests["interface/"+ref]
		if !strings.Contains(string(gp.RawYAML), want) {
			t.Errorf("http-postgres does not reference %s", want)
		}
	}
	for _, e := range p.Entries {
		if e.Name == "http-postgres" && !slices.Equal(e.References, []string{"interfaces/postgresql", "interfaces/bucket", "interfaces/backup"}) {
			t.Errorf("http-postgres references %v", e.References)
		}
	}
}

func TestGoldenPathsValidateAgainstPack(t *testing.T) {
	s := source(t)
	if err := s.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries(s, catalogpack.KindGoldenPath) {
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

// TestFieldDescriptionsSayNoAdapterKind (cold test r2 C4): a consumer reads
// an interface's or an offering's field descriptions (the form's help, an
// agent's input schema), so they speak in plain words; an adapter's own
// object kind, such as cert-manager's ClusterIssuer, stays in its adapter.
func TestFieldDescriptionsSayNoAdapterKind(t *testing.T) {
	walkFiles(t, func(p string, b []byte) {
		field := strings.HasSuffix(p, ".schema.json") || strings.HasSuffix(p, "xrd.yaml")
		if field && !strings.Contains(filepath.ToSlash(p), "/adapters/") && strings.Contains(string(b), "ClusterIssuer") {
			t.Errorf("%s names ClusterIssuer: say an issuer from the installation's allowed list", p)
		}
		// cold test 5 M7: the form's help says cache servers; Valkey is its adapter's (the XRD stays the one its
		// Valkey package publishes)
		portable := strings.Contains(filepath.ToSlash(p), "/interfaces/") || strings.Contains(filepath.ToSlash(p), "/offerings/")
		if strings.HasSuffix(p, ".schema.json") && portable && strings.Contains(string(b), "Valkey") {
			t.Errorf("%s names Valkey: say what the field means in plain words", p)
		}
	})
}
