package testutil

import (
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// CanonicalPrerequisites is orders 1.0.0 (a route through edge, running in prod) and
// 1.1.0, edge with a certificate for *.acme.io and no target, and gone, a
// route through a gateway the view does not hold: what
// GET /api/fleet/prerequisites reads (pkg/prereq).
func CanonicalPrerequisites(t testing.TB) *fleet.Collection {
	t.Helper()
	at := canonicalNow
	rev := func(name, digest, yml string) fleet.RawRevision {
		ref := "oci://registry.acme.io/" + name + "@" + digest
		return fleet.RawRevision{Bundle: mapBundle(t, yml, fstest.MapFS{}), Domain: "registry.acme.io",
			RequestedRef: ref, ResolvedRef: ref, Digest: digest, FetchedAt: &at}
	}
	route := func(host string) string {
		return "  - {name: http-route-edge, required: true, ref: \"oci://registry.acme.io/http-route@" + canonicalDigest("a", "a") + "\", values: {gateway: edge, visibility: public, host: " + host + "}}\n"
	}
	orders := func(version, host string) string {
		return "pactoVersion: \"2.6\"\nservice: {name: orders, version: " + version + ", owner: {team: shop}}\nconfigurations:\n" + route(host) +
			"  - {name: lost, required: false, ref: \"oci://registry.acme.io/x@" + canonicalDigest("b", "b") + "\", values: {gateway: gone}}\n" +
			"  - {name: plain, required: false, ref: \"oci://registry.acme.io/y@" + canonicalDigest("f", "f") + "\"}\n"
	}
	edge := "pactoVersion: \"2.6\"\nservice: {name: edge, version: 1.0.0, owner: {team: edge}}\nconfigurations:\n" +
		"  - {name: edge-tls, required: true, ref: \"oci://registry.acme.io/certificate@" + canonicalDigest("c", "c") + "\", values: {host: \"*.acme.io\", issuer: letsencrypt}}\n"
	return &fleet.Collection{Revisions: []fleet.RawRevision{
		rev("orders", canonicalDigest("1", "1"), orders("1.0.0", "orders.acme.io")),
		rev("orders", canonicalDigest("2", "2"), orders("1.1.0", "orders.other.io")),
		rev("edge", canonicalDigest("e", "e"), edge),
	}, Targets: []fleet.RawTarget{{Scope: "shop", Kind: fleet.SourceKindKubernetes, Name: "orders", Service: "orders", Domain: "registry.acme.io",
		Digest: canonicalDigest("1", "1"), Compliance: fleet.StatusCompliant, Labels: map[string]string{fleet.TargetEnvironmentLabel: "prod"}}}}
}
