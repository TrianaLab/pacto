package cli

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"log"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/registry"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// TestServicePlanReadsThePlatformMap: a service plan reads the platform
// map published under its registry (the caller's when the change names
// none), so its NetworkPolicies render where an environment denies by
// default; a registry that does not read leaves the map unread, never the
// plan refused.
func TestServicePlanReadsThePlatformMap(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	t.Setenv("PACTO_INSECURE_REGISTRIES", host)
	reg := host + "/acme"
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	r, err := remote.NewRepository(reg + "/" + oci.LadderRepository)
	if err != nil {
		t.Fatal(err)
	}
	r.PlainHTTP = true
	bundle, err := delivery.SignSettings(t.Context(), signing.Keyed(kp, ""), delivery.SettingsDeclaration{Kind: "ladder", Tag: delivery.LadderTagPrefix + "1",
		Values: "environments: [{name: staging, offerings: [], limits: {defaultDeny: true}}]\nladders: []\n"})
	if err == nil {
		err = ocireferrer.PushWriteOnce(t.Context(), r, ocireferrer.Build(delivery.SettingsArtifactType, delivery.BundleMediaType, bundle, nil, nil), delivery.LadderTagPrefix+"1")
	}
	if err != nil {
		t.Fatal(err)
	}
	svc := app.NewService(nil, nil)
	bc := app.BlockCaller{Declare: app.DeclareRequest{Registry: reg}}
	if err := installedPlatform(t.Context(), svc, block.Change{Kind: block.KindService, Name: "checkout"}, &bc); err != nil || bc.Map == nil || !bc.Map.Denies("staging") {
		t.Fatalf("%v %+v", err, bc.Map)
	}
	bc = app.BlockCaller{}
	if err := installedPlatform(t.Context(), svc, block.Change{Kind: block.KindService, Name: "checkout", Registry: "127.0.0.1:1/acme"}, &bc); err != nil || bc.Map != nil {
		t.Fatalf("unreadable: %v %+v", err, bc.Map)
	}
}
