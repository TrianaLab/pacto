package catalogsrc

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/catalogpack"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// fixture is a copy of the two-interface fixture tree.
func fixture(t *testing.T) (*Source, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/tree")); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

// recordingXpkg builds a random package and records the crossplane.yaml
// each package was built from, by package name.
func recordingXpkg(metas map[string]string) XpkgBuilder {
	return func(dir, out string) error {
		raw, _ := os.ReadFile(filepath.Join(dir, packageMeta))
		var m struct{ Metadata struct{ Name string } }
		_ = yaml.Unmarshal(raw, &m)
		metas[m.Metadata.Name] = string(raw)
		img, _ := random.Image(64, 1)
		return tarball.WriteToFile(out, name.MustParseReference("pkg.test/x:1"), img)
	}
}

const base = "registry.test/acme"

func build(t *testing.T, s *Source) (*Built, map[string]string) {
	t.Helper()
	metas := map[string]string{}
	b, err := s.Build(t.Context(), base, "1.0.0", t.TempDir(), recordingXpkg(metas))
	if err != nil {
		t.Fatal(err)
	}
	return b, metas
}

func entryOf(b *Built, path string) catalogpack.Entry {
	for _, e := range b.Pack.Entries {
		if e.Path() == path {
			return e
		}
	}
	return catalogpack.Entry{}
}

// TestBuildPinsInterfacesAndAdapters: the packages build first, an adapter
// package depending on its interface package pinned to that package's
// digest; an adapter's implements ref and producer, and an offering's
// interface and bound adapter, are pinned to the digests they were built
// with; references are pack paths.
func TestBuildPinsInterfacesAndAdapters(t *testing.T) {
	s, _ := fixture(t)
	b, metas := build(t, s)
	if len(b.Pack.Entries) != 10 || b.Pack.Entries[0].Kind != catalogpack.KindPackage {
		t.Fatalf("entries: %+v", b.Pack.Entries)
	}
	ifacePkg := entryOf(b, "crossplane/postgresql")
	if !strings.Contains(metas["postgresql-cloudnativepg"], "configuration: "+base+"/catalog/crossplane/postgresql\n") ||
		!strings.Contains(metas["postgresql-cloudnativepg"], "version: "+ifacePkg.Digest()) {
		t.Errorf("the adapter package does not depend on the pinned interface package:\n%s", metas["postgresql-cloudnativepg"])
	}
	if strings.Contains(metas["postgresql"], base) {
		t.Errorf("a package with no tree dependency was rewritten:\n%s", metas["postgresql"])
	}

	adapter := entryOf(b, "adapters/postgresql/cloudnativepg")
	if adapter.Interface != "postgresql" || adapter.Adapter != "cloudnativepg" ||
		!slices.Equal(adapter.References, []string{"interfaces/postgresql", "crossplane/postgresql-cloudnativepg"}) {
		t.Errorf("adapter entry: %+v", adapter)
	}
	ab := b.Bundles[adapter.Path()]
	iface := entryOf(b, "interfaces/postgresql")
	if got := ab.Contract.Service.Implements.Ref; got != "oci://"+base+"/catalog/interfaces/postgresql:1.0.0@"+iface.Digest() {
		t.Errorf("implements ref %s", got)
	}
	doc, _ := producer.ParseBinding(adapterkit.FilesOf(ab.FS)[producer.OfferingFile])
	if doc.Producer != "oci://"+base+"/catalog/crossplane/postgresql-cloudnativepg:1.0.0@"+entryOf(b, "crossplane/postgresql-cloudnativepg").Digest() {
		t.Errorf("producer %s", doc.Producer)
	}

	offering := entryOf(b, "postgresql")
	if !slices.Equal(offering.References, []string{"interfaces/postgresql", "adapters/postgresql/cloudnativepg"}) {
		t.Errorf("offering references %v", offering.References)
	}
	od, _ := producer.ParseBinding(adapterkit.FilesOf(b.Bundles["postgresql"].FS)[producer.OfferingFile])
	if od.Adapter != "oci://"+base+"/catalog/adapters/postgresql/cloudnativepg:1.0.0@"+adapter.Digest() {
		t.Errorf("bound adapter %s", od.Adapter)
	}
}

// fakeCLI is a crossplane render that prints the XR with its status and a
// connection Secret holding every key of both fixture interfaces, refuses
// a PostgreSQL composite missing any of needs (text of the XR) and a Queue
// composite rendered without the required resources its adapter ships.
func fakeCLI(needs ...string) RenderRunner {
	return func(_ context.Context, args ...string) ([]byte, error) {
		raw, err := os.ReadFile(args[1])
		if err != nil {
			return nil, err
		}
		if strings.Contains(string(raw), "kind: Queue") {
			if req, err := os.ReadFile(args[len(args)-1]); args[len(args)-2] != "-e" || err != nil || !strings.Contains(string(req), "nats-account") {
				return nil, os.ErrNotExist
			}
		}
		for _, n := range needs {
			if strings.Contains(string(raw), "kind: PostgreSQL") && !strings.Contains(string(raw), n) {
				return nil, os.ErrNotExist
			}
		}
		return append(raw, []byte("status: {secretName: fixture-conn}\n---\napiVersion: v1\nkind: Secret\ndata: {host: eA==, port: eA==, user: eA==, password: eA==, url: eA==}\n")...), nil
	}
}

// TestSuiteRunsTheKit: the block suite runs the static leg (check 15) and
// the render leg (check 9) on every adapter of the pack; an adapter that
// needs a consumer extension to render fails check 9 with
// ExtensionRequired, one that needs only its platform values passes.
func TestSuiteRunsTheKit(t *testing.T) {
	s, _ := fixture(t)
	b, _ := build(t, s)
	reports, err := b.Test(t.Context(), s.Render(fakeCLI("storageClass: standard"), false))
	if err != nil {
		t.Fatal(err)
	}
	adapters := 0
	for _, r := range reports {
		if !strings.Contains(r.Ref.Repo, "/adapters/") {
			continue
		}
		adapters++
		for _, n := range []int{9, 15} {
			if c := r.Checks[n-1]; c.Verdict != block.VerdictPassed {
				t.Errorf("%s check %d: %+v", r.Ref.Repo, n, c)
			}
		}
	}
	if adapters != 2 {
		t.Fatalf("%d adapter reports", adapters)
	}
	_, err = b.Test(t.Context(), s.Render(fakeCLI("instances:"), false))
	if err == nil || !strings.Contains(err.Error(), "postgresql-cloudnativepg: check 9 (render) [ExtensionRequired]") {
		t.Fatalf("an adapter that needs a consumer extension: %v", err)
	}
}

// TestProofs: each adapter of the pack gets a proof of its built digests
// with the render result and the platform values' hash; a renderer that
// cannot run leaves the render result empty (the leg did not run).
func TestProofs(t *testing.T) {
	s, _ := fixture(t)
	b, _ := build(t, s)
	proofs, err := b.Proofs(t.Context(), s, fakeCLI())
	if err != nil || len(proofs) != 2 {
		t.Fatalf("%v %+v", err, proofs)
	}
	pg := proofs["postgresql-cloudnativepg"]
	if pg.Render != adapterkit.ResultPassed || pg.Platform == "" || pg.Core == "" || pg.Interface.Slug != "postgresql" ||
		!slices.Equal(pg.Serves, []string{"large", "medium", "small"}) || pg.Kit != adapterkit.KitVersion {
		t.Errorf("postgresql proof %+v", pg)
	}
	if q := proofs["queue-nats-jetstream"]; !slices.Equal(q.Serves, []string{"default"}) || q.Render != adapterkit.ResultPassed {
		t.Errorf("queue proof %+v", q)
	}
	gone := func(context.Context, ...string) ([]byte, error) { return nil, adapterkit.ErrRendererUnavailable }
	none, err := b.Proofs(t.Context(), s, gone)
	if err != nil || len(none) != 2 || none["postgresql-cloudnativepg"].Render != "" {
		t.Fatalf("no renderer: %v %+v", err, none)
	}
}

// TestPublishedNamesAdapterConflicts: an interface or adapter version
// published with other bytes is a conflict, as an offering's is.
func TestPublishedNamesAdapterConflicts(t *testing.T) {
	s, _ := fixture(t)
	b, _ := build(t, s)
	adapter := base + "/catalog/adapters/postgresql/cloudnativepg:1.0.0"
	lines, conflicts, err := b.Published(t.Context(), func(_ context.Context, ref string) (string, error) {
		if ref == adapter {
			return "sha256:" + strings.Repeat("0", 64), nil
		}
		return "", nil
	})
	if err != nil || !slices.Equal(conflicts, []string{adapter}) || len(lines) != 10 {
		t.Fatalf("%v %v\n%s", err, conflicts, strings.Join(lines, "\n"))
	}
}

// TestLayoutRefuses: an adapter package that does not depend on its
// interface's package, an interface XRD its package does not publish and
// an adapter entry naming another key than its contract are refused.
func TestLayoutRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		file, old, new, want string
	}{
		"no interface dependency": {"adapters/queue/nats-jetstream/crossplane/crossplane.yaml", "crossplane/queue\n", "crossplane/other\n", "does not depend on the interface's package"},
		"xrd differs":             {"interfaces/queue/crossplane/xrd.yaml", "maximum: 168}", "maximum: 168, description: x}", ""},
		"adapter key":             {"catalog.yaml", "adapter: natsJetstream", "adapter: nats", "names the adapter key"},
	} {
		t.Run(name, func(t *testing.T) {
			s, dir := fixture(t)
			p := filepath.Join(dir, c.file)
			raw, _ := os.ReadFile(p)
			if err := os.WriteFile(p, []byte(strings.Replace(string(raw), c.old, c.new, 1)), 0o600); err != nil {
				t.Fatal(err)
			}
			if c.want == "" {
				// The package now publishes another XRD than the bundle embeds.
				if err := os.Rename(p, filepath.Join(dir, "interfaces/queue/crossplane/published.yaml")); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, raw, 0o600); err != nil {
					t.Fatal(err)
				}
				pkgOnly := filepath.Join(dir, "queue-package")
				_ = os.MkdirAll(pkgOnly, 0o755)
				_ = os.Rename(filepath.Join(dir, "interfaces/queue/crossplane/published.yaml"), filepath.Join(pkgOnly, "xrd.yaml"))
				meta, _ := os.ReadFile(filepath.Join(dir, "interfaces/queue/crossplane", packageMeta))
				_ = os.WriteFile(filepath.Join(pkgOnly, packageMeta), meta, 0o600)
				cat, _ := os.ReadFile(filepath.Join(dir, "catalog.yaml"))
				_ = os.WriteFile(filepath.Join(dir, "catalog.yaml"), []byte(strings.Replace(string(cat), "path: interfaces/queue/crossplane,", "path: queue-package,", 1)), 0o600)
				c.want = "differs from every file of its package"
			}
			s, err := Load(s.Dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Layout(t.Context()); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v, want %q", err, c.want)
			}
		})
	}
}

// TestProducerRefsOncePerAdapter: two classes binding one adapter name it
// once, so pinning rewrites it once and never doubles the digest.
func TestProducerRefsOncePerAdapter(t *testing.T) {
	const kserve = "oci://ghcr.io/trianalab/pacto/catalog/adapters/model/kserve:1.0.0"
	data := []byte("adapterByClass:\n  a: " + kserve + "\n  b: " + kserve + "\n  c: oci://x.test/envoy:1.0.0\n")
	if got, want := producerRefs(data), []string{kserve, "oci://x.test/envoy:1.0.0"}; !slices.Equal(got, want) {
		t.Errorf("producerRefs = %v, want %v", got, want)
	}
}
