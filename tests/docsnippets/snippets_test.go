// Package docsnippets holds the docs lint that reads every fenced YAML
// block of the site against the starter catalog (product review B10): a
// snippet that names a catalog artefact names one the catalog ships, at a
// version it ships, with values its schema accepts, and a service names
// the offering, never the interface (decision D4). No Docker, no network.
package docsnippets

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

const (
	repoRoot = "../.."
	// catalogBase is where every starter entry is published
	// (catalogsrc.Repo): <base>/catalog/<pack path>.
	catalogBase = catalogsrc.SourceBase + "/catalog/"
)

// generated are the docs pages a generator writes (docs_check.py's
// generated_paths): their YAML comes from code, which its own tests hold.
var generated = []string{"docs/cli-reference.md", "docs/refusal-reference.md"}

// pactoRef is a reference into the registry Pacto publishes to: its path
// and its tag, when it has one.
var pactoRef = regexp.MustCompile(`oci://` + regexp.QuoteMeta(catalogsrc.SourceBase) + `/([a-z0-9][a-z0-9._/-]*)(?::([^\s"'@,\]}]+))?`)

// snippet is one fenced YAML block: the page and line it opens on.
type snippet struct {
	at   string
	body string
}

// TestDocsSnippetsMatchTheCatalog: every fenced YAML block in docs/ that
// references Pacto's registry names a starter entry at its pack path (or
// the pack itself), at the version the catalog ships or under a
// compatibility range that version satisfies; the values a configuration
// sets on a catalog offering validate against its schema; and only a
// golden path references an interface. A new page or snippet is covered
// with no edit.
func TestDocsSnippetsMatchTheCatalog(t *testing.T) {
	src, err := catalogsrc.Load(filepath.Join(repoRoot, "catalog", "starter"))
	if err != nil {
		t.Fatal(err)
	}
	snippets := docsSnippets(t)
	if len(snippets) == 0 {
		t.Fatal("no fenced YAML found under docs/")
	}
	checked := 0
	for _, s := range snippets {
		for _, m := range pactoRef.FindAllStringSubmatch(s.body, -1) {
			checked++
			if why := checkRef(src, m[1], m[2]); why != "" {
				t.Errorf("%s: %s: %s", s.at, m[0], why)
			}
		}
		for _, why := range checkContract(t, src, s.body) {
			t.Errorf("%s: %s", s.at, why)
		}
	}
	if checked == 0 {
		t.Fatal("no snippet references the catalog: the reference pattern reads nothing")
	}
}

// checkRef is why the reference at path (tag, "" for none) names nothing
// the starter catalog ships; "" when it does. A placeholder tag (<version>)
// pins nothing to check.
func checkRef(src *catalogsrc.Source, path, tag string) string {
	if path == src.Name {
		return "" // the pack itself, published at every release's version
	}
	rest, ok := strings.CutPrefix(path, "catalog/")
	if !ok {
		return "Pacto's registry holds the starter catalog under catalog/<entry>; name a starter entry"
	}
	e, ok := entryAt(src, rest)
	if !ok {
		return "the starter catalog ships no entry at " + rest
	}
	if tag != "" && !strings.Contains(tag, "<") && tag != e.Version {
		return "the starter catalog ships " + e.Name + " at " + e.Version + ", not " + tag
	}
	return ""
}

// entryAt is the starter entry published at pack path p.
func entryAt(src *catalogsrc.Source, p string) (catalogsrc.Entry, bool) {
	i := slices.IndexFunc(src.Entries, func(e catalogsrc.Entry) bool { return e.PackPath() == p })
	if i < 0 {
		return catalogsrc.Entry{}, false
	}
	return src.Entries[i], true
}

// doc is the part of a snippet the catalog judges.
type doc struct {
	PactoVersion string `yaml:"pactoVersion"`
	Service      *struct {
		Template any `yaml:"template"`
	} `yaml:"service"`
	Dependencies []struct {
		Ref           string `yaml:"ref"`
		Compatibility string `yaml:"compatibility"`
	} `yaml:"dependencies"`
	Configurations []map[string]any `yaml:"configurations"`
}

// checkContract is why each YAML document of body that declares
// dependencies or configurations on the starter catalog is wrong: a range
// the catalog's version misses, an interface where a service names the
// offering (D4), and values the offering's schema refuses, read by pacto
// validate over the catalog tree. A fragment with no service is read the
// same way.
func checkContract(t *testing.T, src *catalogsrc.Source, body string) []string {
	t.Helper()
	var out []string
	dec := yaml.NewDecoder(strings.NewReader(body))
	for {
		var d doc
		if dec.Decode(&d) != nil {
			return out // the end, or YAML docs_check.py and the page's reader judge
		}
		goldenPath := d.Service != nil && d.Service.Template != nil
		var deps []map[string]any
		for _, dep := range d.Dependencies {
			e, ok := catalogEntry(src, dep.Ref)
			if !ok {
				continue
			}
			v := semver.MustParse(e.Version)
			if c, err := semver.NewConstraint(dep.Compatibility); err != nil || !c.Check(v) {
				out = append(out, "dependency "+dep.Ref+": compatibility "+dep.Compatibility+" misses "+e.Name+" "+e.Version+", the version the catalog ships")
			}
			deps = append(deps, map[string]any{"name": e.Name, "ref": dep.Ref, "required": true, "compatibility": dep.Compatibility})
		}
		var cfgs []map[string]any
		for _, cfg := range d.Configurations {
			ref, _ := cfg["ref"].(string)
			e, ok := catalogEntry(src, ref)
			if !ok {
				continue
			}
			if e.Kind == catalogpack.KindInterface && !goldenPath {
				out = append(out, "configuration "+ref+": a service references the offering, pinned (D4), never the interface "+e.Name)
				continue
			}
			cfgs = append(cfgs, cfg)
		}
		if len(cfgs) > 0 || len(deps) > 0 {
			out = append(out, validated(t, src, d.PactoVersion, deps, cfgs)...)
		}
	}
}

// catalogEntry is the starter entry ref names under the catalog's base.
func catalogEntry(src *catalogsrc.Source, ref string) (catalogsrc.Entry, bool) {
	repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	p, ok := strings.CutPrefix(repo, catalogBase)
	if !ok {
		return catalogsrc.Entry{}, false
	}
	return entryAt(src, p)
}

// validated is pacto validate's errors on a service declaring only the
// snippet's catalog dependencies and configurations, over the catalog tree.
func validated(t *testing.T, src *catalogsrc.Source, version string, deps, cfgs []map[string]any) []string {
	t.Helper()
	c := map[string]any{"pactoVersion": version, "service": map[string]any{"name": "docs-snippet", "version": "0.1.0", "owner": map[string]any{"team": "docs"}}}
	if version == "" {
		c["pactoVersion"] = "2.6"
	}
	if len(deps) > 0 {
		c["dependencies"] = deps
	}
	if len(cfgs) > 0 {
		c["configurations"] = cfgs
	}
	raw, err := yaml.Marshal(c)
	dir := t.TempDir()
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "pacto.yaml"), raw, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	r, err := src.Service().Validate(t.Context(), app.ValidateOptions{Path: dir})
	if err != nil {
		return []string{err.Error()}
	}
	var out []string
	for _, e := range r.Errors {
		out = append(out, e.Path+" ["+e.Code+"] "+e.Message)
	}
	return out
}

// docsSnippets are the fenced YAML blocks of every page under docs/, the
// generated pages and the maintainers' plans aside.
func docsSnippets(t *testing.T) []snippet {
	t.Helper()
	var out []snippet
	root := filepath.Join(repoRoot, "docs")
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(repoRoot, p)
		if d.IsDir() && d.Name() == "superpowers" {
			return filepath.SkipDir
		}
		if d.IsDir() || filepath.Ext(p) != ".md" || slices.Contains(generated, filepath.ToSlash(rel)) {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err == nil {
			out = append(out, fenced(rel, raw)...)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// fenceOpen opens a YAML fence (``` or ~~~, any indent).
var fenceOpen = regexp.MustCompile("^([ \t]*)(```|~~~)ya?ml\\b")

// fenced are the YAML blocks of page (at rel), each de-indented to its
// fence, as docs_check.py reads them.
func fenced(rel string, page []byte) []snippet {
	var out []snippet
	sc := bufio.NewScanner(bytes.NewReader(page))
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	line, open, indent, fence := 0, 0, "", ""
	var body strings.Builder
	for sc.Scan() {
		line++
		l := sc.Text()
		if fence == "" {
			if m := fenceOpen.FindStringSubmatch(l); m != nil {
				open, indent, fence = line, m[1], m[2]
				body.Reset()
			}
			continue
		}
		if strings.HasPrefix(l, indent+fence) {
			out = append(out, snippet{at: rel + ":" + strconv.Itoa(open), body: body.String()})
			fence = ""
			continue
		}
		body.WriteString(strings.TrimPrefix(l, indent) + "\n")
	}
	return out
}
