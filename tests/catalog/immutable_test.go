package catalog

import (
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// TestCatalogImmutable: gencatalogpack check, the PR gate, passes a pack
// none of whose entries is published, fails (exit 1) when an entry's
// version is published with other bytes and exits 75 when it cannot read
// the registry, which CI reads as a warning and never as a pass.
func TestCatalogImmutable(t *testing.T) {
	crossplaneCLI(t)
	bin := filepath.Join(t.TempDir(), "gencatalogpack")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/gencatalogpack").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	srv := httptest.NewServer(quietRegistry())
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	check := func(base, insecure string) (string, int) {
		cmd := exec.Command(bin, "check", "--dir", tree, "--base", base)
		cmd.Env = append(os.Environ(), "PACTO_INSECURE_REGISTRIES="+insecure)
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return string(out), exit.ExitCode()
		}
		if err != nil {
			t.Fatal(err)
		}
		return string(out), 0
	}

	if out, code := check(host+"/pacto", host); code != 0 || !strings.Contains(out, "absent    "+host+"/pacto/catalog/bucket:2.1.0") {
		t.Fatalf("nothing published: exit %d\n%s", code, out)
	}

	img, _ := random.Image(64, 1)
	ref, err := name.ParseReference(host+"/pacto/catalog/bucket:2.1.0", name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(ref, img); err != nil {
		t.Fatal(err)
	}
	out, code := check(host+"/pacto", host)
	if code != 1 || !strings.Contains(out, "conflict  "+host+"/pacto/catalog/bucket:2.1.0") || !strings.Contains(out, "raise each entry's version") {
		t.Fatalf("bucket 2.1.0 published with other bytes: exit %d\n%s", code, out)
	}

	closed := httptest.NewServer(quietRegistry())
	gone := strings.TrimPrefix(closed.URL, "http://")
	closed.Close()
	if out, code := check(gone+"/pacto", gone); code != 75 {
		t.Fatalf("unreadable registry: exit %d, want 75\n%s", code, out)
	}
}

// TestCatalogPassesTheBlockSuite: every bundle entry of the built pack
// passes the block conformance suite (no check fails; check 1 stays not
// run, as no signature is verified at build), and an entry that changes to
// carry a credential in a file fails check 15 (no secrets).
func TestCatalogPassesTheBlockSuite(t *testing.T) {
	built, err := source(t).Build(t.Context(), "registry.test/acme", "1.2.0", t.TempDir(), fakeXpkg)
	if err != nil {
		t.Fatal(err)
	}
	reports, err := built.Test(t.Context(), nil)
	if err != nil || len(reports) != len(source(t).Bundles()) {
		t.Fatalf("%d reports: %v", len(reports), err)
	}
	for _, r := range reports {
		if r.Verdict != "incomplete" || r.Checks[0].Verdict != "not run" {
			t.Errorf("%s: %s, check 1 %s", r.Ref, r.Verdict, r.Checks[0].Verdict)
		}
	}

	for i, e := range built.Pack.Entries {
		if e.Name != "bucket" || e.Kind != catalogpack.KindOffering {
			continue
		}
		b := built.Bundles[e.Path()]
		files := fstest.MapFS{"docs/leak.md": {Data: []byte("see https://admin:hunter2@db.example.com\n")}}
		for p, d := range walk(t, b) {
			files[p] = &fstest.MapFile{Data: d}
		}
		changed := &contract.Bundle{Contract: b.Contract, RawYAML: b.RawYAML, FS: files}
		d, err := oci.BundleDigest(changed)
		if err != nil {
			t.Fatal(err)
		}
		built.Bundles[e.Path()] = changed
		built.Pack.Entries[i].Ref = e.Repo() + "@" + d
	}
	if _, err := built.Test(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "bucket: check 15 (no secrets) [SecretInBlock] The path docs/leak.md:1") {
		t.Fatalf("a credential in bucket's files: %v", err)
	}
}

// walk is every file of b's bundle.
func walk(t *testing.T, b *contract.Bundle) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := fs.WalkDir(b.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		out[p], err = fs.ReadFile(b.FS, p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// quietRegistry is an in-memory registry that logs nothing.
func quietRegistry() http.Handler { return registry.New(registry.Logger(log.New(io.Discard, "", 0))) }
