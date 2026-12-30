package sandbox

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/plugin"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// noPacto is a pacto that reaches no registry.
func noPacto(context.Context, io.Writer, ...string) error { return errors.New("no registry") }

// TestShippedStarterIsTheCatalog: the starter catalog Pacto ships is the
// whole source tree a seed builds, written fresh over what a run left.
func TestShippedStarterIsTheCatalog(t *testing.T) {
	keys := t.TempDir()
	if err := os.MkdirAll(keys+"/starter/stale", 0o700); err != nil {
		t.Fatal(err)
	}
	dir, err := shippedStarter(keys)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir + "/stale"); !os.IsNotExist(err) {
		t.Errorf("a stale tree survives: %v", err)
	}
	for _, f := range []string{"catalog.yaml", "charts.yaml", "templates/agent-service/.github"} {
		if _, err := os.Stat(dir + "/" + f); err != nil {
			t.Errorf("the shipped starter lacks %s: %v", f, err)
		}
	}
}

func TestRunRefusesABusyAddress(t *testing.T) {
	if err := Run(t.Context(), Options{Addr: "256.0.0.1:1"}, nil); err == nil {
		t.Fatal("listened on no address")
	}
	if err := Run(t.Context(), Options{Addr: "127.0.0.1:0", Dir: t.TempDir()}, nil); err == nil {
		t.Fatal("seeded from an empty tree")
	}
}

// TestSeedRefusesAKeysFile: keys that name a file are refused.
func TestTrustConfigNeedsItsKeys(t *testing.T) {
	if _, err := trustConfig(t.TempDir()+"/missing.pub", ""); err == nil {
		t.Fatal("a trust config from a missing key")
	}
}

func TestSeedRefusesAKeysFile(t *testing.T) {
	f := t.TempDir() + "/file"
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Seed(t.Context(), "127.0.0.1:1", Options{Keys: f}); err == nil {
		t.Fatal("seeded into a file")
	}
}

// TestPushServicesNeedsTheRegistry: with no registry to read, no service
// is published.
func TestPushServicesNeedsTheRegistry(t *testing.T) {
	if err := pushServices(t.Context(), noPacto, "127.0.0.1:1/acme", t.TempDir()+"/k", t.TempDir()); err == nil {
		t.Fatal("published to no registry")
	}
}

// TestSeedPlatformAndTrustNeedTheirInputs: no installation key, no registry
// to declare into, or a public key that does not read seeds nothing.
func TestSeedPlatformAndTrustNeedTheirInputs(t *testing.T) {
	dir := t.TempDir()
	if err := seedPlatform(t.Context(), "127.0.0.1:1/acme", dir+"/missing.key"); err == nil {
		t.Fatal("declared with no key")
	}
	if err := writeKey(dir+"/install.key", dir+"/install.pub"); err != nil {
		t.Fatal(err)
	}
	if err := seedPlatform(t.Context(), "127.0.0.1:1/acme", dir+"/install.key"); err == nil || !strings.Contains(err.Error(), "declaring ") {
		t.Fatalf("declared into no registry: %v", err)
	}
	if err := writeBlocksTrust(dir+"/trust.yaml", dir+"/missing.pub", dir+"/install.pub"); err == nil {
		t.Fatal("trusted a missing key")
	}
}

// TestSeedProducerNeedsTheRegistry: a package that cannot be pushed, an
// adapter package the registry does not hold, or a producer the registry
// refuses, seeds no producer and says which step failed.
func TestSeedProducerNeedsTheRegistry(t *testing.T) {
	dir := t.TempDir()
	if err := writeKey(dir+"/install.key", dir+"/install.pub"); err != nil {
		t.Fatal(err)
	}
	kp, err := signing.LoadKey(dir + "/install.key")
	if err != nil {
		t.Fatal(err)
	}
	reg := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
	srv := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/platform/producers/") {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		reg.ServeHTTP(w, r)
	}))
	host := strings.TrimPrefix(srv.URL, "http://")
	t.Setenv("PACTO_INSECURE_REGISTRIES", host)
	svc := app.NewService(oci.NewCachedStore(oci.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.WithInsecureRegistries(host))), &plugin.SubprocessRunner{})
	if err := seedProducer(t.Context(), svc, "127.0.0.1:1/acme", signing.Keyed(kp, "")); err == nil || !strings.Contains(err.Error(), "pushing the package") {
		t.Fatalf("pushed to no registry: %v", err)
	}
	if err := seedProducer(t.Context(), svc, host+"/acme", signing.Keyed(kp, "")); err == nil || !strings.Contains(err.Error(), "reading the package") {
		t.Fatalf("published with no adapter package: %v", err)
	}
	pc := publish.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), host)
	img, _ := random.Image(64, 1)
	digest, err := pc.Write(t.Context(), host+"/acme/crossplane/"+SeedAdapterPackage, img)
	if err == nil {
		err = pc.Tag(t.Context(), host+"/acme/crossplane/"+SeedAdapterPackage, digest, "1.1.0")
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := seedProducer(t.Context(), svc, host+"/acme", signing.Keyed(kp, "")); err == nil || !strings.Contains(err.Error(), "publishing the producer") {
		t.Fatalf("published a refused producer: %v", err)
	}
}
