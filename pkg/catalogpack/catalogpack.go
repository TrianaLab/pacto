// Package catalogpack is the public format of a catalog pack: one signed
// OCI artifact listing, pinned by digest, the blocks a catalog holds
// (offerings, golden paths, canonical interfaces and their adapters) and
// the packages behind them. An organization
// copies a pack into its own registry with the catalog start of pacto block
// plan; any pack works, whoever publishes it.
package catalogpack

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"

	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/strictjson"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// ArtifactType is the pack manifest's artifactType and its one layer's
// media type.
const ArtifactType = "application/vnd.pacto.catalog.v1+json"

// The bounds of a pack: its entries and its encoded size.
const (
	MaxEntries = 128
	MaxBytes   = 64 << 10
)

// The kinds of an entry: a Pacto bundle declaring an offering, a golden
// path, a canonical interface or one adapter of it, a package a
// provisioner installs (an interface's XRD, an adapter's compositions), or
// the values of an installation document an installation publishes as its
// own: a gate (a policy block) or a ladder (the path to production).
const (
	KindOffering   = "offering"
	KindGoldenPath = "golden-path"
	KindPackage    = "package"
	KindInterface  = "interface"
	KindAdapter    = "adapter"
	KindGate       = "gate"
	KindLadder     = "ladder"
)

// kindTemplate is the name a golden path entry had before golden-path:
// still read, never written.
const kindTemplate = "template"

// kinds are the entry kinds, in the order Validate names them.
var kinds = []string{KindOffering, KindGoldenPath, KindPackage, KindInterface, KindAdapter, KindGate, KindLadder}

// DeclarationType is the artifact type, and its one layer's media type, of
// a gate or ladder entry: the document's values as YAML, signed by the
// catalog's publisher like every other entry.
const DeclarationType = "application/vnd.pacto.catalog.declaration.v1+yaml"

// DeclarationArtifact is the artifact of a gate or ladder entry whose
// values are the YAML document values: the same bytes always build the
// same digest, which the pack pins before the publisher signs it.
func DeclarationArtifact(values []byte) ocireferrer.Artifact {
	return ocireferrer.Build(DeclarationType, DeclarationType, values, nil, nil)
}

// Declaration says kind is a gate or a ladder, whose entry holds an
// installation document's values rather than a bundle or a package.
func Declaration(kind string) bool { return kind == KindGate || kind == KindLadder }

// Kind is the entry kind k reads as, and a warning when k is a name it had
// before (template is now golden-path); any other k is returned as it is.
func Kind(k string) (string, string) {
	if k == kindTemplate {
		return KindGoldenPath, "catalog kind template is now golden-path"
	}
	return k, ""
}

// Pack is a named, versioned list of entries.
type Pack struct {
	Name    string  `json:"name"`
	Version string  `json:"version"`
	Entries []Entry `json:"entries"`
	// Warnings are what Decode read under an older name, once each.
	Warnings []string `json:"-"`
}

// Entry is one artifact of a pack: its name, its kind, its source pinned
// by digest (repo@sha256:...), its version (the tag it is copied under)
// and the paths (Path) of the entries it references, whose references are
// rewritten on copy. An adapter entry also names the interface it
// implements and its adapter key.
type Entry struct {
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	Ref        string   `json:"ref"`
	Version    string   `json:"version"`
	References []string `json:"references,omitempty"`
	Interface  string   `json:"interface,omitempty"`
	Adapter    string   `json:"adapter,omitempty"`
}

var (
	// adapterKey is a lowerCamelCase adapter key.
	adapterKey = regexp.MustCompile(`^[a-z][a-zA-Z0-9]{0,62}$`)
	upper      = regexp.MustCompile(`[A-Z]`)
)

// Kebab is the catalog path segment of an adapter key: its lowerCamelCase
// in kebab case (awsRds is aws-rds).
func Kebab(adapter string) string {
	return upper.ReplaceAllStringFunc(adapter, func(s string) string { return "-" + strings.ToLower(s) })
}

// Repo is the repository of e's source.
func (e Entry) Repo() string {
	repo, _, _ := strings.Cut(e.Ref, "@")
	return repo
}

// Path is where e lands under a registry: <name>, a package under
// crossplane/<name>, so an offering and the package behind it share a
// name, an interface under interfaces/<name>, an adapter under
// adapters/<interface>/<kebab adapter key>, a gate under gates/<name> and
// a ladder under ladders/<name>.
func (e Entry) Path() string {
	switch e.Kind {
	case KindPackage:
		return "crossplane/" + e.Name
	case KindInterface:
		return "interfaces/" + e.Name
	case KindGate:
		return "gates/" + e.Name
	case KindLadder:
		return "ladders/" + e.Name
	case KindAdapter:
		return "adapters/" + e.Interface + "/" + Kebab(e.Adapter)
	}
	return e.Name
}

// Digest is the digest e's source is pinned by.
func (e Entry) Digest() string {
	_, d, _ := strings.Cut(e.Ref, "@")
	return d
}

// Decode reads a pack strictly: at most MaxBytes, no unknown field and a
// valid pack (Validate). An entry kind under an older name (Kind) reads as
// its kind now, with a warning.
func Decode(b []byte) (Pack, error) {
	var p Pack
	if len(b) > MaxBytes {
		return p, fmt.Errorf("the pack is %s; a pack holds at most %d", words.Count(len(b), "byte", "bytes"), MaxBytes)
	}
	if err := strictjson.Unmarshal(b, &p); err != nil {
		return Pack{}, fmt.Errorf("reading the pack: %w", err)
	}
	for i := range p.Entries {
		var w string
		if p.Entries[i].Kind, w = Kind(p.Entries[i].Kind); w != "" && !slices.Contains(p.Warnings, w) {
			p.Warnings = append(p.Warnings, w)
		}
	}
	return p, p.Validate()
}

// Validate refuses a pack whose name is no DNS label, whose version is no
// semantic version, that holds no entry or more than MaxEntries, or any
// entry that is not valid.
func (p Pack) Validate() error {
	switch {
	case !k8sname.Label(p.Name):
		return fmt.Errorf("pack name %q is no DNS label", p.Name)
	case !isVersion(p.Version):
		return fmt.Errorf("pack version %q is no semantic version", p.Version)
	case len(p.Entries) == 0 || len(p.Entries) > MaxEntries:
		return fmt.Errorf("the pack lists %s; a pack lists 1 to %d", words.Count(len(p.Entries), "entry", "entries"), MaxEntries)
	}
	paths := map[string]bool{}
	for _, e := range p.Entries {
		if paths[e.Path()] {
			return fmt.Errorf("entry %s is listed twice", e.Path())
		}
		paths[e.Path()] = true
	}
	for i, e := range p.Entries {
		if err := e.validate(paths); err != nil {
			return fmt.Errorf("entries[%d]: %w", i, err)
		}
	}
	return nil
}

// validate refuses an entry whose name is no DNS label, whose kind is not
// one of kinds, an adapter that names no interface (a DNS label) and
// adapter key (lowerCamelCase) or any other entry that names either, whose
// ref is not pinned by a sha256 digest, whose version is no semantic
// version or that references itself or a path the pack does not list.
func (e Entry) validate(paths map[string]bool) error {
	adapter := e.Kind == KindAdapter
	switch {
	case !k8sname.Label(e.Name):
		return fmt.Errorf("name %q is no DNS label", e.Name)
	case !slices.Contains(kinds, e.Kind):
		return fmt.Errorf("%s: kind %q is none of %s", e.Name, e.Kind, strings.Join(kinds, ", "))
	case adapter && (!k8sname.Label(e.Interface) || !adapterKey.MatchString(e.Adapter)):
		return fmt.Errorf("%s: an adapter names the interface it implements (a DNS label) and its lowerCamelCase adapter key", e.Name)
	case !adapter && (e.Interface != "" || e.Adapter != ""):
		return fmt.Errorf("%s: only an adapter names an interface and an adapter key", e.Name)
	case !pinned(e.Ref):
		return fmt.Errorf("%s: ref %q is not pinned as repository@sha256:<digest>", e.Name, e.Ref)
	case !isVersion(e.Version):
		return fmt.Errorf("%s: version %q is no semantic version", e.Name, e.Version)
	}
	for _, r := range e.References {
		if r == e.Path() || !paths[r] {
			return fmt.Errorf("%s: references %q, which is no other entry of the pack", e.Name, r)
		}
	}
	return nil
}

// pinned says ref is repo@sha256:<64 hex> with a repository of a host and
// a path, and no tag.
func pinned(ref string) bool {
	repo, d, ok := strings.Cut(ref, "@")
	h, err := v1.NewHash(d)
	return ok && err == nil && h.Algorithm == "sha256" && strings.Contains(repo, "/") && !strings.Contains(repo[strings.LastIndex(repo, "/"):], ":")
}

// isVersion says v is a strict semantic version (no leading v).
func isVersion(v string) bool {
	_, err := semver.Parse(v, semver.Strict)
	return err == nil
}

// Keeps says an import keeps what an installation's registry holds at an
// entry's target repository (Path) instead of copying the entry: the
// repository lists the entry's version or, on the installation's own
// starter import, any version, so the platform's own block of that name
// wins. Every reader that decides what an import brings asks it.
func Keeps(held []string, version string, starterImport bool) bool {
	return slices.Contains(held, version) || starterImport && len(held) > 0
}
