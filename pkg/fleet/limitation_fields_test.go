package fleet

import "testing"

// TestLimitationServedFields (R15-fields): an unreadable namespace's
// limitation serves the namespace, and one naming a revision serves its
// service, so no reader takes either out of the message.
func TestLimitationServedFields(t *testing.T) {
	l := NamespaceUnreadableLimitation("k8s", "ops", "forbidden")
	if ns, ok := unreadableNamespace(l); l.Namespace != "ops" || ns != "ops" || !ok {
		t.Fatalf("%+v", l)
	}
	if _, ok := unreadableNamespace(Limitation{Code: LimitationK8sNamespaceUnreadable}); ok {
		t.Error("a limitation with no namespace names one")
	}
	snap := &FleetSnapshot{Revisions: map[RevisionKey]*ContractRevision{"pay@sha256:1": {ServiceKey: "pay"}}, ExternalCatalogs: []ExternalCatalogRef{{Origin: "o", Digest: "sha256:c"}}}
	externalUseLimitations(snap, nil, map[[3]string]bool{{"oci", "pay@sha256:1", "sha256:x"}: true, {"oci", "", "sha256:y"}: true})
	var services []ServiceKey
	for _, l := range snap.Limitations {
		services = append(services, l.Service)
	}
	if len(services) != 2 || services[0] != "" || services[1] != "pay" {
		t.Fatalf("services %q", services)
	}
	missingCatalogLimitation(snap, &ContractRevision{Key: "pay@sha256:1", ServiceKey: "pay"}, map[string]string{"other": "sha256:z"})
	if got := snap.Limitations[len(snap.Limitations)-1]; got.Service != "pay" || got.Code != LimitationExternalCatalogMismatch {
		t.Fatalf("%+v", got)
	}
}
