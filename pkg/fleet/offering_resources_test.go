package fleet

import (
	"slices"
	"testing"
	"time"
)

// xpostgres is an XR of the XRD behind offering xpostgres in shop on
// cluster, writing its connection to shop/<name>-conn.
func xpostgres(cluster, name, ready string) RawOfferingResource {
	at := fixedNow().Add(-time.Minute)
	return RawOfferingResource{Offering: "xpostgres", Type: "platform.acme.io/XPostgres", Cluster: cluster, Namespace: "shop", Name: name,
		Ready: ready, ConnectionSecrets: []string{"shop/" + name + "-conn"}, ObservedAt: &at}
}

func TestOfferingResourcesJoinConsumers(t *testing.T) {
	snap := buildManaged(t, managedK8s("k8s", nil, "shop", "orders", "invoices"),
		NewMemorySource("detected", SourceKindDetection, &Collection{
			OfferingResources: []RawOfferingResource{xpostgres("", "orders-db", "True"), xpostgres("", "invoices-db", "")},
			SecretRefs:        []RawSecretRef{ordersRef("", "orders")}}))
	p := NewQuery(snap).offeringResources("xpostgres", MaxDetailPreview)
	if p.Total != 2 || p.Completeness != CompletenessComplete || p.AsOf == nil {
		t.Fatalf("preview = %+v", p)
	}
	inv, ord := p.Items[0], p.Items[1]
	if inv.Name != "invoices-db" || inv.Ready != readyUnknown || len(inv.Consumers) != 0 || inv.Provenance != ProvenanceObserved {
		t.Fatalf("invoices-db = %+v", inv)
	}
	if ord.Name != "orders-db" || ord.Ready != readyTrue || len(ord.Consumers) != 1 || ord.Consumers[0].Key != "orders" {
		t.Fatalf("orders-db = %+v", ord)
	}
	if other := NewQuery(snap).offeringResources("xredis", MaxRowResources); other.Total != 0 || other.Items == nil {
		t.Fatalf("another offering = %+v", other)
	}
}

func TestOfferingResourcesRestrictHidesNamespace(t *testing.T) {
	snap := buildManaged(t, managedK8s("k8s", mClusterA(), "shop", "orders"),
		NewMemorySource("detected", SourceKindDetection, &Collection{
			OfferingResources: []RawOfferingResource{xpostgres("uid-a", "orders-db", "True")},
			SecretRefs:        []RawSecretRef{ordersRef("uid-a", "orders")}}))
	q := NewQuery(snap).Restrict(func(_, ns string) bool { return ns != "shop" }, func(_, ns, _ string) bool { return ns != "shop" })
	if p := q.offeringResources("xpostgres", MaxDetailPreview); p.Total != 0 || p.Hidden != 1 {
		t.Fatalf("restricted preview = %+v", p)
	}
}

func TestOfferingResourcesCappedIsPartial(t *testing.T) {
	snap := buildManaged(t, NewMemorySource("detected", SourceKindDetection, &Collection{
		OfferingResources: []RawOfferingResource{xpostgres("", "orders-db", "False")},
		Limitations:       []Limitation{{Code: LimitationManagedResourcesCapped, Source: "detected"}}}))
	p := NewQuery(snap).offeringResources("xpostgres", MaxDetailPreview)
	if p.Completeness != CompletenessPartial || p.Items[0].Ready != readyFalse {
		t.Fatalf("capped preview = %+v", p)
	}
}

func TestOfferingResourcesLines(t *testing.T) {
	if got := (OfferingResourcesPreview{}).Lines(); got != nil {
		t.Fatalf("empty = %q", got)
	}
	p := OfferingResourcesPreview{Total: 3, Count: 1, Truncated: true, Hidden: 1, Completeness: CompletenessPartial, Items: []OfferingResource{
		{Type: "platform.acme.io/XPostgres", Namespace: "shop", Name: "orders-db", Ready: readyTrue, Consumers: []EntityRef{{Key: "orders"}}, HiddenConsumers: 2}}}
	want := []string{"Resources (observed): 3 (partial: a reader kept only some)", "  XPostgres shop/orders-db ready true, used by orders (+2 you may not see)",
		"  ... and 2 more", "Resources you may not see: 1"}
	if got := p.Lines(); !slices.Equal(got, want) {
		t.Fatalf("lines = %q", got)
	}
}

// TestOfferingResourcesRestrictKeepsWhatItShows: a resource on no cluster
// is read under the cluster-wide answer, a visible one is kept with a
// consumer the view hides counted, never named, and a viewer that may read
// everything hides no resource.
func TestOfferingResourcesRestrictKeepsWhatItShows(t *testing.T) {
	webDB := RawOfferingResource{Offering: "xpostgres", Type: "platform.acme.io/XPostgres", Cluster: "uid-a", Namespace: "web", Name: "web-db",
		ConnectionSecrets: []string{"shop/orders-db-conn"}}
	snap := buildManaged(t, managedK8s("k8s", mClusterA(), "shop", "orders"),
		NewMemorySource("detected", SourceKindDetection, &Collection{
			OfferingResources: []RawOfferingResource{webDB, xpostgres("", "local-db", "True"), xpostgres("uid-a", "orders-db", "True")},
			SecretRefs:        []RawSecretRef{ordersRef("uid-a", "orders")}}))
	all := NewQuery(snap).Restrict(func(string, string) bool { return true }, func(string, string, string) bool { return true })
	if p := all.offeringResources("xpostgres", MaxDetailPreview); p.Total != 3 || p.Hidden != 0 {
		t.Fatalf("everything visible = %+v", p)
	}
	q := NewQuery(snap).Restrict(func(_, ns string) bool { return ns != "shop" }, func(_, ns, _ string) bool { return ns != "shop" })
	p := q.offeringResources("xpostgres", MaxDetailPreview)
	if p.Total != 2 || p.Hidden != 1 {
		t.Fatalf("restricted preview = %+v", p)
	}
	for _, it := range p.Items {
		if it.Name == "web-db" && (len(it.Consumers) != 0 || it.HiddenConsumers != 1) {
			t.Fatalf("web-db = %+v", it)
		}
	}
}

// TestInferredOfferingRowCarriesItsResources: an inferred offering's row
// previews the resources of its offering.
func TestInferredOfferingRowCarriesItsResources(t *testing.T) {
	q := offFleet(t, nil, []RawRevision{xbucket(2)}, []OfferingObservation{freshObs("xbucket")},
		NewMemorySource("resources", SourceKindDetection, &Collection{OfferingResources: []RawOfferingResource{
			{Offering: "xbucket", Type: "storage.example.io/XBucket", Namespace: "shop", Name: "b1"}}}))
	res := offEntities(t, q, EntityFilter{Declaration: DeclarationInferred})
	if len(res.Entities) != 1 || res.Entities[0].InferredOffering == nil || res.Entities[0].InferredOffering.Resources == nil ||
		res.Entities[0].InferredOffering.Resources.Total != 1 {
		t.Fatalf("inferred row = %+v", res.Entities)
	}
	if NewestRevision(q.snap, nil, nil) != nil {
		t.Fatal("no service has no newest revision")
	}
}
