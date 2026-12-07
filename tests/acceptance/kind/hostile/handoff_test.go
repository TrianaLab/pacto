package main

import (
	"io"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/registry"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// TestHandoffPushesIntentsTheHubVerifies: each member's hand-off intent
// verifies under the hand-off trust the command writes, on that member's
// stream, and names what the hub's placement and registry refuse.
func TestHandoffPushesIntentsTheHubVerifies(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0))))
	defer srv.Close()
	dir, records := t.TempDir(), strings.TrimPrefix(srv.URL, "http://")+"/acme/records"
	if err := run([]string{"handoff", dir, records, "hub", "127.0.0.1:5313/acme"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "member-handoff.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	trust, err := delivery.ParseTrust(b)
	if err != nil {
		t.Fatal(err)
	}
	verify, err := signing.TrustVerifier(trust.HandoffKeys("hub"))
	if err != nil {
		t.Fatal(err)
	}
	repo, err := ocireferrer.Open(records, ocireferrer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{handoffOutOfScope: handoffOther, handoffForeignRepo: handoffPlaced}
	for m, ns := range want {
		var rd deliveryrecord.Reader
		got, _, err := rd.ListProvisionIntents(t.Context(), repo, delivery.ProvisionHandoffStream("hub", m), verify, 0)
		if err != nil || len(got) != 1 || got[0].Intent.Changes[0].Namespace != ns || got[0].Intent.Hub != "hub" {
			t.Fatalf("%s: %v %+v", m, err, got)
		}
		if repo := got[0].Intent.Changes[0].OfferingRepository; (repo == handoffForeignOffer) != (m == handoffForeignRepo) {
			t.Errorf("%s offers %s", m, repo)
		}
	}
	for _, f := range []string{"records-trust.yaml", "member-handoff-placement.yaml", "key.pem"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	if err := run([]string{"handoff", filepath.Join(dir, "missing"), records, "hub", "r"}, io.Discard); err == nil {
		t.Error("an unwritable directory was no error")
	}
}
