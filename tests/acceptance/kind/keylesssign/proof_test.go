package main

import (
	"bytes"
	"io"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/signing"
	"github.com/trianalab/pacto/v4/pkg/signing/testutil"
)

// pushDir pushes the bundle in dir, its pacto.yaml with old replaced by
// new, to host/repo; it returns the digest.
func pushDir(t *testing.T, host, repo, dir, old, new string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.ReplaceAll(raw, []byte(old), []byte(new))
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{}
	for name, data := range adapterkit.FilesOf(os.DirFS(dir)) {
		fsys[name] = &fstest.MapFile{Data: data}
	}
	fsys["pacto.yaml"] = &fstest.MapFile{Data: raw}
	b := &contract.Bundle{Contract: c, RawYAML: raw, FS: fsys}
	d, err := oci.NewClient(authn.DefaultKeychain, oci.WithInsecureRegistries(host)).Push(t.Context(), host+"/"+repo+":1.0.0", b)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// With -proof the command attests the starter cloudnativepg adapter's
// conformance proof as the CI identity, which an installation listing that
// identity with attests: [adapter] reads back as a proof of the adapter;
// an adapter whose implements ref pins no digest gets none.
func TestRunAttestsAnAdapterProof(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	reg := publish.NewClient(authn.DefaultKeychain, host)
	starter := filepath.Join("..", "..", "..", "..", "catalog", "starter")
	const upstream = "oci://ghcr.io/trianalab/pacto/catalog/interfaces/postgresql:1.0.0"
	id := pushDir(t, host, "acme/interfaces/postgresql", filepath.Join(starter, "interfaces", "postgresql"), "", "")
	ad := pushDir(t, host, "acme/adapters/postgresql/cloudnativepg", filepath.Join(starter, "adapters", "postgresql", "cloudnativepg"),
		upstream, "oci://registry.acme.test/acme/interfaces/postgresql:1.0.0@"+id)
	const subject = "https://github.com/acme/platform/.github/workflows/adapters.yml@refs/heads/main"
	rootFile := filepath.Join(t.TempDir(), "trusted_root.json")
	if err := run(t.Context(), testutil.New(t), rootFile, host, subject, "https://token.actions.githubusercontent.com", "https://github.com/acme/platform",
		"refs/heads/main", true, "", []string{"acme/adapters/postgresql/cloudnativepg@" + ad}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(rootFile)
	tr, err := root.NewTrustedRootFromJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	v := publish.PolicyVerifier(signing.Policy{Identity: subject, Issuer: "https://token.actions.githubusercontent.com", Root: tr})
	proofs, err := publish.ConformanceProofs(t.Context(), reg, host+"/acme/adapters/postgresql/cloudnativepg", ad, []publish.Attester{{Name: "ci", Verify: v}})
	if err != nil || len(proofs) != 1 || !proofs[0].Attests || proofs[0].Proof.Interface.Slug != "postgresql" || proofs[0].Proof.Adapter == "" {
		t.Fatalf("%+v %v", proofs, err)
	}
	unpinned := pushDir(t, host, "acme/adapters/postgresql/unpinned", filepath.Join(starter, "adapters", "postgresql", "cloudnativepg"), "", "")
	if err := run(t.Context(), testutil.New(t), rootFile, host, subject, "i", "r", "refs/heads/main", true, "", []string{"acme/adapters/postgresql/unpinned@" + unpinned}); err == nil {
		t.Error("an adapter whose implements ref pins no digest got a proof")
	}
	// A proof: argument in a signing call is attested by -attester, so the
	// adapter's signer (-subject) does not attest its own adapter.
	const attester = "https://github.com/acme/platform/.github/workflows/conformance.yml@refs/heads/main"
	ss := testutil.New(t)
	if err := run(t.Context(), ss, rootFile, host, subject, "https://token.actions.githubusercontent.com", "https://github.com/acme/platform",
		"refs/heads/main", false, attester, []string{"acme/adapters/postgresql/cloudnativepg@" + ad, "proof:acme/adapters/postgresql/cloudnativepg@" + ad}); err != nil {
		t.Fatal(err)
	}
	by := func(id string) publish.Attester {
		return publish.Attester{Name: id, Verify: publish.PolicyVerifier(signing.Policy{Identity: id, Issuer: "https://token.actions.githubusercontent.com", Root: ss.Root})}
	}
	proofs, err = publish.ConformanceProofs(t.Context(), reg, host+"/acme/adapters/postgresql/cloudnativepg", ad, []publish.Attester{by(subject), by(attester)})
	// The referrers come back in digest order, which says nothing of which
	// call attached them: the first run's proof verifies under no attester
	// of this root, the second's under -attester.
	if err != nil || len(proofs) != 2 || !slices.ContainsFunc(proofs, func(p adapterkit.SignedProof) bool { return p.Signer == attester && p.Attests }) {
		t.Fatalf("the proof: argument's proof: %+v %v", proofs, err)
	}
	if publish.VerifyDigest(t.Context(), reg, by(subject).Verify, host+"/acme/adapters/postgresql/cloudnativepg", ad) != nil {
		t.Error("the plain argument in the same call was not signed by -subject")
	}
}
