package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/door"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestBootstrapRecipeVerifiesItsSignature: a recipe signed by a publisher
// the installation trusts is read; an unsigned one, or one with no digest,
// is refused before a byte of it is used.
func TestBootstrapRecipeVerifiesItsSignature(t *testing.T) {
	e := newImportEnv(t)
	// A recipe is an adapter: only a publisher that names the kind is trusted for it.
	ctx := e.trusting(t, block.Publisher{Key: e.vendorPEM, Kinds: []block.Kind{block.KindAdapter}})
	if _, err := e.svc.BootstrapRecipe(e.ctx(t), e.src.String()); codeOf(err) != refusal.BlockSignatureUnverified {
		t.Fatalf("a publisher not trusted for adapters: %v", err)
	}
	b, err := e.svc.BootstrapRecipe(ctx, e.src.String())
	if err != nil || b.Ref.Digest != e.src.Digest {
		t.Fatalf("signed recipe: %+v %v", b.Ref, err)
	}
	repo := e.host + "/unsigned/recipe"
	unsigned := block.Ref{Repo: repo, Version: "1.0.0", Digest: e.pushDir(t, repo, "1.0.0", filepath.Join(conformanceDir, "conformance", "pg"), nil)}
	if _, err := e.svc.BootstrapRecipe(ctx, unsigned.String()); codeOf(err) != refusal.BlockSignatureUnverified {
		t.Fatalf("unsigned recipe: %v", err)
	}
	if _, err := e.svc.BootstrapRecipe(ctx, repo+":1.0.0"); codeOf(err) != refusal.BlockRefNotPinned {
		t.Fatalf("unpinned recipe: %v", err)
	}
}

// TestBootstrapRecipeDevBuildNamesTheFlag: a build with no release version
// has no starter catalog, so the default recipe asks for --recipe.
func TestBootstrapRecipeDevBuildNamesTheFlag(t *testing.T) {
	if _, err := NewService(nil, nil).BootstrapRecipe(t.Context(), ""); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("dev build: %v", err)
	}
}

// starterHome serves defaultCatalogPack from repo, as the release registry
// would at this binary's version.
type starterHome struct {
	publish.Registry
	repo string
}

func (h starterHome) at(s string) string { return strings.Replace(s, defaultCatalogPack, h.repo, 1) }
func (h starterHome) Head(ctx context.Context, ref string) (*publish.Remote, error) {
	return h.Registry.Head(ctx, h.at(ref))
}
func (h starterHome) Referrers(ctx context.Context, repo, digest, artifactType string) ([]string, error) {
	return h.Registry.Referrers(ctx, h.at(repo), digest, artifactType)
}
func (h starterHome) Layer(ctx context.Context, repo, digest string) ([]byte, map[string]string, error) {
	return h.Registry.Layer(ctx, h.at(repo), digest)
}

// TestStarterRecipeReadsTheReleasePack: a release build reads the
// StarterRecipe adapter from its own signed starter catalog, says so when
// the catalog holds none and refuses one it cannot read.
func TestStarterRecipeReadsTheReleasePack(t *testing.T) {
	e := newCatEnv(t, false)
	e.svc.Version = "v5.0.0"
	e.svc.sys.publishRegistry = func() publish.Registry { return starterHome{e.reg, e.host + "/vendor/starter-catalog"} }
	if _, err := e.svc.starterRecipe(e.ctx(t)); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("no pack at this version: %v", err)
	}
	src := e.host + "/vendor/catalog/postgresql@" + e.pg
	e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "5.0.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: src, Version: "1.0.0"}}}, e.vendor)
	if _, err := e.svc.starterRecipe(e.ctx(t)); codeOf(err) != refusal.NotFound {
		t.Fatalf("no %s in the pack: %v", StarterRecipe, err)
	}
	e.svc.Version = "v5.0.1"
	e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "5.0.1", Entries: []catalogpack.Entry{
		{Name: StarterRecipe, Kind: catalogpack.KindAdapter, Interface: "cluster", Adapter: "k3s", Ref: src, Version: "1.0.0"}}}, e.vendor)
	r, err := e.svc.starterRecipe(e.ctx(t))
	if err != nil || r != (block.Ref{Repo: e.host + "/vendor/catalog/postgresql", Version: "1.0.0", Digest: e.pg}) {
		t.Fatalf("%+v %v", r, err)
	}
}

// TestLaptopPrimaryIsAWorkingInitFrom: the laptop primary the door hands a
// person with nothing names an owner and a --from value init resolves to the
// starter catalog's golden path at this binary's version, pinned by digest;
// a folder of that name here is still read as the folder.
func TestLaptopPrimaryIsAWorkingInitFrom(t *testing.T) {
	primary := door.Recommend(door.Laptop, 0, door.Currency, nil, time.Now())[0].Primary
	args := strings.Fields(primary)
	from := args[slices.Index(args, "--from")+1]
	if args[1] != "init" || !slices.Contains(args, "--owner") {
		t.Fatalf("primary %q is no init --from with an owner", primary)
	}
	e := newCatEnv(t, false)
	e.svc.Version = "v5.0.0"
	e.svc.sys.publishRegistry = func() publish.Registry { return starterHome{e.reg, e.host + "/vendor/starter-catalog"} }
	src := e.host + "/vendor/catalog/" + from + "@" + e.pg
	e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "5.0.0", Entries: []catalogpack.Entry{
		{Name: from, Kind: catalogpack.KindTemplate, Ref: src, Version: "1.2.0"}}}, e.vendor)
	got, err := e.svc.starterTemplate(e.ctx(t), from)
	if want := "oci://" + e.host + "/vendor/catalog/" + from + ":1.2.0@" + e.pg; err != nil || got != want {
		t.Fatalf("--from %s: %q %v, want %q", from, got, err, want)
	}
	if got, err := e.svc.starterTemplate(e.ctx(t), "worker-queue"); codeOf(err) != refusal.NotFound {
		t.Fatalf("a name the starter catalog lacks: %q %v", got, err)
	}
	t.Chdir(t.TempDir())
	if err := os.Mkdir(from, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.starterTemplate(e.ctx(t), from); err != nil || got != from {
		t.Fatalf("a folder named %s: %q %v", from, got, err)
	}
}

// TestStarterEntryDevBuildHintPerFlag: a build with no starter catalog
// suggests, for each flag, a reference that flag reads; --from reads only
// oci:// references.
func TestStarterEntryDevBuildHintPerFlag(t *testing.T) {
	for flag, want := range map[string]string{
		"--from":   "--from oci://<repository>:<version>@sha256:...",
		"--recipe": "--recipe <repository>:<version>@sha256:...",
	} {
		_, err := NewService(nil, nil).starterEntry(t.Context(), catalogpack.KindTemplate, "x", flag)
		var r *refusal.Refusal
		if !errors.As(err, &r) || r.Code != refusal.ArgumentInvalid || !strings.HasSuffix(r.Message, want) {
			t.Fatalf("%s: %v, want suffix %q", flag, err, want)
		}
	}
}

// TestBootstrapHintsParseUnderTheirFlag is the class check: every flag this
// file or a starterEntry caller suggests a reference for has a parser here,
// the suggested reference (placeholders filled) is read by it as a pinned
// reference, and no hint spells the shape out by hand.
func TestBootstrapHintsParseUnderTheirFlag(t *testing.T) {
	accepts := map[string]func(string) bool{
		// resolveTemplate reads a golden path from a registry only under oci://.
		"--from": func(s string) bool {
			return strings.HasPrefix(s, contract.OCIScheme) && block.ParseRef(s).Digest != ""
		},
		// BootstrapRecipe reads the ref with block.ParseRef and refuses no digest.
		"--recipe": func(s string) bool { return block.ParseRef(s).Digest != "" },
		// packRef reads a catalog pack by its version tag.
		"--catalog": func(s string) bool { r := block.ParseRef(s); return r.Repo != "" && r.Version != "" },
	}
	fill := strings.NewReplacer("<repository>", "ghcr.io/o/r", "<version>", "1.0.0", "sha256:...", "sha256:"+strings.Repeat("a", 64))
	src, err := os.ReadFile("bootstrap.go")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(src), "<repository>"); n != 3 {
		t.Fatalf("bootstrap.go spells <repository> %d times outside pinnedRefHint's three returns: route the hint through pinnedRefHint", n)
	}
	flags := regexp.MustCompile(`"(--[a-z-]+)"`).FindAllStringSubmatch(string(src), -1)
	tmpl, err := os.ReadFile("template.go")
	if err != nil {
		t.Fatal(err)
	}
	flags = append(flags, regexp.MustCompile(`starterEntry\([^)]*"(--[a-z-]+)"\)`).FindAllStringSubmatch(string(tmpl), -1)...)
	seen := map[string]bool{}
	for _, m := range flags {
		f := m[1]
		if seen[f] {
			continue
		}
		seen[f] = true
		ok, known := accepts[f]
		if !known {
			t.Fatalf("%s is suggested but has no parser in this check", f)
		}
		if hint := fill.Replace(pinnedRefHint(f)); !ok(hint) {
			t.Errorf("%s does not read its own hint %q", f, hint)
		}
	}
	if !seen["--from"] || !seen["--recipe"] {
		t.Fatalf("flags found %v", seen)
	}
}

// TestInitFromBareNameNeedsAStarterCatalog: a bare --from name on a build
// with no starter catalog is refused before anything is written, and a name
// whose folder cannot be resolved is passed on as is.
func TestInitFromBareNameNeedsAStarterCatalog(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := filepath.Join(t.TempDir(), "svc")
	if _, err := NewService(nil, nil).InitFrom(t.Context(), InitOptions{Dir: dir, Owner: "team"}, InitFrom{From: "http-postgres"}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a bare name on a dev build: %v", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a refused init wrote %s: %v", dir, err)
	}
	broken := &Service{sys: sysDeps{absPath: func(string) (string, error) { return "", errors.New("no working directory") }}}
	if got, err := broken.starterTemplate(t.Context(), "http-postgres"); err != nil || got != "http-postgres" {
		t.Errorf("an unresolvable name: %q %v", got, err)
	}
}
