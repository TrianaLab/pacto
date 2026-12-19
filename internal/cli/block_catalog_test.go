package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"log"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// digestImage is an image whose streamed layer's digest is known up front.
type digestImage struct {
	v1.Image
	h v1.Hash
}

func (d digestImage) Digest() (v1.Hash, error) { return d.h, nil }

// TestCatalogStartSameAnswerOnEverySurface: pacto block plan with a catalog
// start and the in-process kernel plan the same copy, to the intent digest.
func TestCatalogStartSameAnswerOnEverySurface(t *testing.T) {
	noKube(t)
	srv := testutil.NewServer(t, registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	host := strings.TrimPrefix(srv.URL, "http://")
	t.Setenv("PACTO_INSECURE_REGISTRIES", host)
	ctx := context.Background()
	reg := publish.NewClient(authn.NewMultiKeychain(), host)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	sign := func(repo, digest, tag string) {
		t.Helper()
		if err := reg.Tag(ctx, repo, digest, tag); err != nil {
			t.Fatal(err)
		}
		if err := publish.SignDigest(ctx, reg, signing.Keyed(kp, ""), repo, digest); err != nil {
			t.Fatal(err)
		}
	}
	raw := "pactoVersion: \"2.5\"\nservice:\n  name: queue\n  version: 1.0.0\n  offering: queue\n"
	c, _ := contract.Parse(strings.NewReader(raw))
	b := &contract.Bundle{Contract: c, RawYAML: []byte(raw), FS: fstest.MapFS{"pacto.yaml": {Data: []byte(raw)}}}
	digest, _ := oci.BundleDigest(b)
	img, _ := oci.BundleImage(b)
	h, _ := v1.NewHash(digest)
	if _, err := reg.Write(ctx, host+"/vendor/queue", digestImage{img, h}); err != nil {
		t.Fatal(err)
	}
	sign(host+"/vendor/queue", digest, "1.0.0")
	payload, _ := json.Marshal(catalogpack.Pack{Name: "platform", Version: "1.0.0", Entries: []catalogpack.Entry{
		{Name: "queue", Kind: catalogpack.KindOffering, Ref: host + "/vendor/queue@" + digest, Version: "1.0.0"}}})
	art := ocireferrer.Build(catalogpack.ArtifactType, catalogpack.ArtifactType, payload, nil, nil)
	r, _ := ocireferrer.Open(host+"/vendor/platform", ocireferrer.Options{Keychain: authn.NewMultiKeychain(), Insecure: []string{host}})
	if err := ocireferrer.Push(ctx, r, art); err != nil {
		t.Fatal(err)
	}
	sign(host+"/vendor/platform", art.ManifestDesc.Digest.String(), "1.0.0")
	pem, _ := delivery.PublicKeyPEM(pub)
	trust := writeFile(t, "platform.pub", pem)

	// The entries are judged as imports, so both read them from the registry.
	svc := app.NewService(oci.NewClient(authn.NewMultiKeychain(), oci.WithInsecureRegistries(host)), nil)
	root := newRootCommand(svc, VersionInfo{Version: "dev"}, defaultDeps())
	var stdout bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(io.Discard)
	err := Execute(ctx, root, []string{"block", "plan", "offering", "--start", "catalog:oci://" + host + "/vendor/platform:1.0.0",
		"--registry", host + "/acme", "--trust-key", trust, "-o", "json"})
	out := stdout.String()
	var view app.BlockPlanDoc
	if err != nil || json.Unmarshal([]byte(out), &view) != nil {
		t.Fatal(err, out)
	}
	ref := block.Ref{Repo: host + "/vendor/platform", Version: "1.0.0"}
	p, err := svc.BlockKernel().PlanChange(app.WithBlockCaller(ctx, app.BlockCaller{RunTrust: app.RunTrust{Key: trust}}),
		block.Change{Kind: block.KindOffering, Registry: host + "/acme", Start: &block.Start{Catalog: &ref}})
	if err != nil || view.IntentDigest == "" || view.IntentDigest != p.IntentDigest || !strings.Contains(view.Declarations, "action: copy") {
		t.Fatalf("%v\ncli %s\nkernel %s\n%s", err, view.IntentDigest, p.IntentDigest, out)
	}
	// --require-post-quantum refuses the classical key that signed the pack.
	stdout.Reset()
	err = Execute(ctx, root, []string{"block", "plan", "offering", "--start", "catalog:oci://" + host + "/vendor/platform:1.0.0",
		"--registry", host + "/acme", "--trust-key", trust, "--require-post-quantum", "-o", "json"})
	if err == nil || !strings.Contains(stdout.String()+err.Error(), "PostQuantumSignatureRequired") {
		t.Fatalf("--require-post-quantum: %v\n%s", err, stdout.String())
	}
}
