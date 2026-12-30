package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"log"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// starterFixture is an in-process registry holding a signed queue offering
// and the catalogs starter-catalog 1.0.0 and 1.1.0 listing it under
// vendor/, the vendor key's trust file and an installation key file.
func starterFixture(t *testing.T) (host, trust, key string) {
	srv := testutil.NewServer(t, registry.New(registry.Logger(log.New(io.Discard, "", 0)), registry.WithReferrersSupport(true)))
	host = strings.TrimPrefix(srv.URL, "http://")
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
	for _, v := range []string{"1.0.0", "1.1.0"} {
		payload, _ := json.Marshal(catalogpack.Pack{Name: "starter-catalog", Version: v, Entries: []catalogpack.Entry{
			{Name: "queue", Kind: catalogpack.KindOffering, Ref: host + "/vendor/queue@" + digest, Version: "1.0.0"}}})
		art := ocireferrer.Build(catalogpack.ArtifactType, catalogpack.ArtifactType, payload, nil, nil)
		r, _ := ocireferrer.Open(host+"/vendor/starter-catalog", ocireferrer.Options{Keychain: authn.NewMultiKeychain(), Insecure: []string{host}})
		if err := ocireferrer.Push(ctx, r, art); err != nil {
			t.Fatal(err)
		}
		sign(host+"/vendor/starter-catalog", art.ManifestDesc.Digest.String(), v)
	}
	pubPEM, _ := delivery.PublicKeyPEM(pub)
	trust = writeFile(t, "vendor.pub", pubPEM)
	_, installPriv, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(installPriv)
	key = writeFile(t, "key.pem", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})))
	return host, trust, key
}

// TestBlockStarter: pacto block starter imports a catalog once, does
// nothing on a rerun, proposes a newer one as one pending draft and
// imports nothing from a dev build that names none.
// starterProposesOnce: a newer catalog is proposed once, the same draft on
// a second run; with no catalog the command refuses (flow audit C17).
func starterProposesOnce(t *testing.T, run func(...string) (string, error), pack string) {
	t.Helper()
	var first, second struct{ Outcome, Draft string }
	for _, got := range []*struct{ Outcome, Draft string }{&first, &second} {
		out, err := run("--catalog", pack+"1.1.0", "-o", "json")
		if err != nil || json.Unmarshal([]byte(out), got) != nil {
			t.Fatal(err, out)
		}
	}
	if first.Outcome != app.StarterProposed || first.Draft == "" || second.Draft != first.Draft {
		t.Fatalf("%+v %+v", first, second)
	}
	// A build with no starter catalog of its own refuses with the flag to
	// name, and exits non-zero (flow audit C17).
	if out, err := run(); err == nil || !strings.Contains(err.Error(), "--catalog <repository>:<version>") {
		t.Fatal(err, out)
	}
	var b2 bytes.Buffer
	printStarter(&b2, app.StarterResult{Outcome: app.StarterProposed, Imported: "1.0.0", Catalog: pack + "1.1.0"}, nil)
	if !strings.Contains(b2.String(), "waits for a person") {
		t.Fatal(b2.String())
	}
}

func TestBlockStarter(t *testing.T) {
	noKube(t)
	host, trust, key := starterFixture(t)
	ctx := context.Background()
	svc := app.NewService(oci.NewClient(authn.NewMultiKeychain(), oci.WithInsecureRegistries(host)), nil)
	run := func(args ...string) (string, error) {
		root := newRootCommand(svc, VersionInfo{Version: "dev"}, defaultDeps())
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(io.Discard)
		err := Execute(ctx, root, append([]string{"block", "starter", "--registry", host + "/acme", "--sign-key", key, "--trust-key", trust}, args...))
		return out.String(), err
	}
	pack := host + "/vendor/starter-catalog:"
	// --no-cluster plans with no fleet read (cold test r12 B6), and the help
	// names the kubeconfig read it skips.
	if out, err := run("--catalog", pack+"1.0.0", "--no-cluster"); err != nil || !strings.Contains(out, "imported "+pack+"1.0.0") || !strings.Contains(out, "copy queue") {
		t.Fatal(err, out)
	}
	if help, _ := run("--help"); !strings.Contains(help, "current kubeconfig context") || !strings.Contains(help, "--no-cluster") ||
		!strings.Contains(help, positioning.StartPage) || !strings.Contains(help, "the one way to import it") || !strings.Contains(help, "keeps naming the canonical interfaces") {
		t.Fatal(help)
	}
	if out, err := run("--catalog", pack+"1.0.0"); err != nil || !strings.Contains(out, "was imported already") {
		t.Fatal(err, out)
	}
	starterProposesOnce(t, run, pack)
}

// TestProposeStarterUnreadableDrafts: a drafts repository that cannot be
// listed fails the proposal.
func TestProposeStarterUnreadableDrafts(t *testing.T) {
	ctx := context.Background()
	dead := testutil.NewServer(t, registry.New())
	deadHost := strings.TrimPrefix(dead.URL, "http://")
	dead.Close()
	t.Setenv("PACTO_INSECURE_REGISTRIES", deadHost)
	cmd := &cobra.Command{}
	cmd.SetContext(ctx)
	if _, err := proposeStarter(cmd, deadHost+"/acme", block.Plan{}); err == nil {
		t.Fatal("an unreadable drafts repository proposed")
	}
}
