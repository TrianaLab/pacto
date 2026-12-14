package fleet_test

import (
	"path"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// attachBundle is the bundle of the contract yml and the files of fsys.
func attachBundle(t *testing.T, yml string, fsys fstest.MapFS) *contract.Bundle {
	t.Helper()
	c, err := contract.Parse(strings.NewReader(yml))
	if err != nil {
		t.Fatal(err)
	}
	fsys["pacto.yaml"] = &fstest.MapFile{Data: []byte(yml)}
	return &contract.Bundle{Contract: c, RawYAML: []byte(yml), FS: fsys}
}

// TestAttachments: the canonical fleet with a certificate offering whose
// interface attaches to gateways, relational databases, services and
// environments (hint gateway), a gateway offering whose core takes a
// certificate and the acmeXpostgres adapter, bound in staging, taking one
// in its extensions: the certificate lands on the gateway's core input
// (hinted), on postgresql in staging alone, on the service's claim and on
// an environment; nothing attaches to the certificate, and offerings whose
// interface declares no attaches attach nothing.
func TestAttachments(t *testing.T) {
	col := testutil.CanonicalCollection(t)
	tls := `{"type":"object","properties":{"tls":{"type":"object","properties":{"certificate":{"type":"string","x-pacto-dependency":"certificate"}}}}}`
	acme := col.Revisions[testutil.CanonicalAcmeRev].Bundle
	acme.Contract.Configurations = append(acme.Contract.Configurations, contract.Configuration{Name: contract.ExtensionsConfiguration, Schema: "ext.json"})
	acme.FS = testutil.Overlay(acme.FS, map[string]string{"ext.json": tls})
	iface := func(name, family, attaches, core string) string {
		return "pactoVersion: \"2.6\"\nservice: {name: " + name + ", version: 1.0.0, owner: {team: platform}}\ninterface:\n  apiVersion: catalog.pacto.trianalab.io/v1\n" +
			"  kind: X\n  xrd: crossplane/xrd.yaml\n  category: platform\n  family: " + family + "\n  outputs: {keys: [uri]}\n  conditions: [Ready]\n  creates: [{group: x.io}]\n" + attaches +
			"configurations:\n  - {name: provisioning, schema: core.json, required: true}\n"
	}
	offering := func(name, ref string) string {
		return "pactoVersion: \"2.6\"\nservice: {name: " + name + ", version: 1.0.0, offering: " + name + ", owner: {team: platform}, implements: {ref: '" + ref + "'}}\n"
	}
	digest := "@sha256:" + strings.Repeat("c", 64)
	gdigest := "@sha256:" + strings.Repeat("d", 64)
	certRef, gwRef := "oci://registry.acme.io/catalog/interfaces/certificate"+digest, "oci://registry.acme.io/catalog/interfaces/gateway"+gdigest
	at := col.Revisions[0].FetchedAt
	rev := func(b *contract.Bundle, ref string) fleet.RawRevision {
		repo, dgst, _ := strings.Cut(contract.TrimOCIScheme(ref), "@")
		return fleet.RawRevision{Bundle: b, Domain: path.Dir(repo), RequestedRef: ref, ResolvedRef: ref, Digest: dgst, FetchedAt: at}
	}
	col.Revisions = append(col.Revisions,
		rev(attachBundle(t, iface("certificate", "certificate", "  attaches: {to: [gateway, relational, service, environment], hint: gateway}\n", ""),
			fstest.MapFS{"core.json": {Data: []byte(`{"type":"object"}`)}}), certRef),
		rev(attachBundle(t, iface("gateway", "gateway", "", ""), fstest.MapFS{"core.json": {Data: []byte(tls)}}), gwRef),
		rev(attachBundle(t, offering("certificate", certRef), fstest.MapFS{}), "oci://registry.acme.io/catalog/certificate@sha256:"+strings.Repeat("e", 64)),
		rev(attachBundle(t, offering("gateway", gwRef), fstest.MapFS{}), "oci://registry.acme.io/catalog/gateway@sha256:"+strings.Repeat("f", 64)),
	)
	got := fleet.NewQuery(testutil.BuildCanonical(t, col)).Attachments()
	want := []fleet.AttachPair{
		{Attachable: "certificate", Target: "gateway", Input: "tls.certificate", Hint: true},
		{Attachable: "certificate", Target: "postgresql", Input: "extensions.acmeXpostgres.tls.certificate", Environments: []string{"staging"}},
		{Attachable: "certificate", Target: "service", Input: "configurations"},
		{Attachable: "certificate", Target: "environment", Input: "environments.<env>.offerings"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("attachments\n%+v\nwant\n%+v", got, want)
	}
}
