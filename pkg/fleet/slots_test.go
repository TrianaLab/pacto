package fleet

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// slotPaths is the Path of each slot.
func slotPaths(slots []schemax.Slot) []string {
	var out []string
	for _, s := range slots {
		out = append(out, s.Path)
	}
	return out
}

// pactoConsumerFleet holds the starter pacto offering's schema in a pacto
// offering revision, and app, whose configuration child refs it.
func pactoConsumerFleet(t *testing.T, files fstest.MapFS) (*Query, *ContractRevision) {
	t.Helper()
	pacto := svc24("pacto", "2.0.0", "pacto")
	pacto.Configurations = []contract.Configuration{{Name: "provisioning", Schema: "configuration/provisioning.schema.json", Required: true}}
	app := svc24("app", "1.0.0", "")
	app.Configurations = []contract.Configuration{{Name: "child", Ref: "oci://" + acme + "/pacto@" + testDigest(acme, "pacto", "2.0.0")}}
	q := buildDomainSnap(t, "oci", &Collection{Revisions: []RawRevision{ociRev(acme, pacto, files), ociRev(acme, app, nil)}})
	return q, q.snap.Revisions[acmeService(q, "app").Revisions[0]]
}

func TestConfigurationSlotsReadsRefSchema(t *testing.T) {
	data, err := os.ReadFile("../../catalog/starter/offerings/pacto/configuration/provisioning.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	q, app := pactoConsumerFleet(t, fstest.MapFS{"configuration/provisioning.schema.json": {Data: data}})
	slots, unread := ConfigurationSlots(q.snap, app, "child")
	var ui []string
	for _, p := range slotPaths(slots) {
		if strings.HasPrefix(p, "ui.") {
			ui = append(ui, p)
		}
	}
	if unread != "" || len(ui) != 4 || ui[0] != "ui.hostname" || ui[1] != "ui.login" || ui[2] != "ui.route" || ui[3] != "ui.tls" {
		t.Fatalf("slots %v, unread %q", slotPaths(slots), unread)
	}
}

func TestConfigurationSlotsUnreadNamesWhy(t *testing.T) {
	q, app := pactoConsumerFleet(t, nil)
	if slots, unread := ConfigurationSlots(q.snap, app, "child"); slots != nil || unread == "" {
		t.Fatalf("slots %v, unread %q", slots, unread)
	}
	if _, unread := ConfigurationSlots(q.snap, app, "nope"); unread == "" {
		t.Fatal("an unknown configuration read")
	}
	app.Contract.Configurations[0].Ref = "oci://" + acme + "/missing@sha256:00"
	if _, unread := ConfigurationSlots(q.snap, app, "child"); unread == "" {
		t.Fatal("an unresolved ref read")
	}
}

func TestConfigurationSlotsUnparseable(t *testing.T) {
	q, app := pactoConsumerFleet(t, fstest.MapFS{"configuration/provisioning.schema.json": {Data: []byte("{")}})
	if slots, unread := ConfigurationSlots(q.snap, app, "child"); slots != nil || unread == "" {
		t.Fatalf("slots %v, unread %q", slots, unread)
	}
}

// TestConfigurationSlotsFromAdapter: a core with no slot of its own reads
// the slots of the first adapter whose extensions declare any, under the
// adapter's key; an adapter whose extensions do not read is passed over.
func TestConfigurationSlotsFromAdapter(t *testing.T) {
	ifaceRef := "oci://ghcr.io/acme/secrets-store:1.0.0@" + testDigest(acme, "secrets-store", "1.0.0")
	bao := svc24("secrets-store-openbao", "1.0.0", "")
	bao.Service.Implements = &contract.Implements{Ref: ifaceRef, Adapter: "openbao"}
	bao.Configurations = []contract.Configuration{{Name: contract.ExtensionsConfiguration, Schema: "e.json"}}
	store := svc24("vault", "1.0.0", "vault")
	store.Service.Implements = &contract.Implements{Ref: ifaceRef}
	store.Configurations = []contract.Configuration{{Name: contract.CoreConfiguration, Schema: "s.json", Required: true}}
	baoRef := "oci://ghcr.io/acme/secrets-store-openbao:1.0.0@" + testDigest(acme, "secrets-store-openbao", "1.0.0")
	storeFiles := fstest.MapFS{"s.json": {Data: []byte(`{"properties":{"region":{"type":"string"}}}`)}, "producers.yaml": {Data: []byte("adapter: " + baoRef + "\n")}}
	for name, tc := range map[string]struct {
		ext  fstest.MapFS
		want []string
	}{
		"read":   {fstest.MapFS{"e.json": {Data: []byte(`{"properties":{"ui":{"properties":{"route":{"x-pacto-dependency":"http-route"}}}}}`)}}, []string{"ui.route"}},
		"unread": {nil, nil},
	} {
		q := buildDomainSnap(t, "oci", &Collection{Revisions: []RawRevision{ociRev(acme, bao, tc.ext), ociRev(acme, store, storeFiles)}})
		slots, unread := ConfigurationSlots(q.snap, q.snap.Revisions[acmeService(q, "vault").Revisions[0]], contract.CoreConfiguration)
		if got := slotPaths(slots); unread != "" || strings.Join(got, ",") != strings.Join(tc.want, ",") || len(slots) > 0 && slots[0].Adapter != "openbao" {
			t.Errorf("%s: slots %+v, unread %q", name, slots, unread)
		}
	}
}
