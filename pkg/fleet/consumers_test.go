package fleet

import (
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// consumersFleet holds the lgtm interface serving otlp under allow
// (ingest.allow, any or none), obs-platform (domain platform, its stack's
// list allowList, nil for none) and checkout (domain payments, in dev on
// cluster B, and an older revision that uses it too) whose two collectors'
// backend is backend.
func consumersFleet(t *testing.T, allow string, allowList []any, backend string) *Query {
	t.Helper()
	iface := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "lgtm", Version: "1.0.0"},
		Interface: &contract.CanonicalInterface{Serves: []contract.InterfaceServe{{Name: "ui"}, {Name: "otlp", Protocol: "grpc", Port: 4317, Allow: allow}}}}
	offering := svc24("lgtm-offering", "1.0.0", "lgtm")
	offering.Service.Implements = &contract.Implements{Ref: "oci://" + acme + "/lgtm@" + testDigest(acme, "lgtm", "1.0.0")}
	collector := svc24("collector", "1.0.0", "collector")
	collector.Configurations = []contract.Configuration{{Name: "provisioning", Schema: "s.json", Required: true}}
	obs := svc24("obs-platform", "1.0.0", "")
	obs.Service.Domain = "platform"
	values := map[string]any{}
	if allowList != nil {
		values["ingest"] = map[string]any{"allow": allowList}
	}
	obs.Configurations = []contract.Configuration{
		{Name: "plain", Ref: "oci://" + acme + "/collector@" + testDigest(acme, "collector", "1.0.0")},
		{Name: "stack", Ref: "oci://" + acme + "/lgtm-offering@" + testDigest(acme, "lgtm-offering", "1.0.0"), Values: values},
	}
	checkout := svc24("checkout", "1.0.0", "")
	checkout.Service.Domain = "payments"
	checkout.Configurations = []contract.Configuration{
		{Name: "tracing", Ref: "oci://" + acme + "/collector@" + testDigest(acme, "collector", "1.0.0"), Values: map[string]any{"backend": backend}},
		{Name: "telemetry", Ref: "oci://" + acme + "/collector@" + testDigest(acme, "collector", "1.0.0"), Values: map[string]any{"backend": backend}},
	}
	older := *checkout
	older.Service.Version = "0.9.0"
	target := func(name, cluster string) RawTarget {
		return RawTarget{Scope: "payments", Kind: SourceKindKubernetes, Name: name, Service: name, Domain: acme, Digest: testDigest(acme, name, "1.0.0"),
			Compliance: StatusCompliant, EvidenceAt: new(fixedNow()), Labels: map[string]string{TargetEnvironmentLabel: "dev"}, Cluster: clusterOf(cluster, cluster, ClusterNameFromContext)}
	}
	return NewQuery(buildProviders(t,
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{ociRev(acme, iface, nil), ociRev(acme, offering, nil),
			ociRev(acme, collector, fstest.MapFS{"s.json": {Data: []byte(collectorSchema)}}), ociRev(acme, obs, nil), ociRev(acme, &older, nil), ociRev(acme, checkout, nil)}}),
		NewMemorySource("k8s", SourceKindKubernetes, &Collection{Targets: []RawTarget{target("checkout", "B"), target("obs-platform", "A")}})))
}

// TestUseConsumersNameTenantAndAdmission: checkout in dev on cluster B
// sends to obs-platform's stack from two collectors, sorted by via,, admitted by the entry for dev with its
// tenant; a list that refuses it answers false, one never read inline
// unknown, allow any true with no tenant.
func TestUseConsumersNameTenantAndAdmission(t *testing.T) {
	yes, no := true, false
	for name, c := range map[string]struct {
		allow   string
		list    []any
		backend string
		tenant  string
		want    *bool
	}{
		"admitted":  {"ingest.allow", []any{"payments/checkout@dev"}, "obs-platform@ops", "payments.checkout.dev", &yes},
		"same env":  {"ingest.allow", []any{"payments/checkout"}, "obs-platform/stack", "payments.checkout", &yes},
		"refused":   {"ingest.allow", []any{"payments/refunds"}, "obs-platform", "", &no},
		"unread":    {"ingest.allow", nil, "obs-platform", "", nil},
		"any":       {contract.ServeAllowAny, nil, "obs-platform", "", &yes},
		"other cfg": {"ingest.allow", []any{"payments/checkout"}, "obs-platform/plain", "", nil},
		"own only":  {"", nil, "obs-platform", "", &no},
	} {
		checkConsumers(t, name, consumersFleet(t, c.allow, c.list, c.backend).UseConsumers("obs-platform"), c.tenant, c.want)
	}
	if env, cluster := ConsumerPlace(&FleetSnapshot{}, &ServiceRecord{}, "uid"); env != "" || cluster != "uid" {
		t.Errorf("no target: %q %q", env, cluster)
	}
	q := consumersFleet(t, "ingest.allow", nil, "obs-platform")
	if got := q.UseConsumers("nowhere"); got != nil {
		t.Errorf("an unknown service: %+v", got)
	}
	// the service page names the same consumers: who sends here
	d, err := consumersFleet(t, "ingest.allow", []any{"payments/checkout@dev"}, "obs-platform@ops").serviceDetail("obs-platform")
	if err != nil {
		t.Fatal(err)
	}
	checkConsumers(t, "detail", d.Service.SendsHere, "payments.checkout.dev", &yes)
	if tenant, admitted := q.admission(nil, "obs-platform", nil, nil, "", "otlp", "dev"); tenant != "" || admitted != nil {
		t.Errorf("no provider revision: %q %v", tenant, admitted)
	}
	for want, rec := range map[string]*ServiceRecord{"reg/x": {Key: NewServiceKeyDomain("reg", "x")}, "x": {Key: NewServiceKeyDomain("", "x")}} {
		if got := entryLabel(rec); got != want {
			t.Errorf("label %q, want %q", got, want)
		}
	}
}

// TestEntitiesServesKeepsTheServicesThatServeIt: the serves filter keeps
// the services whose newest revision has a configuration whose interface
// serves the name (obs-platform's stack serves otlp and ui), never one that
// only uses it, and applies to services alone.
func TestEntitiesServesKeepsTheServicesThatServeIt(t *testing.T) {
	q := consumersFleet(t, "ingest.allow", nil, "obs-platform")
	for name, want := range map[string]int{"otlp": 1, "ui": 1, "metrics": 0} {
		res, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindService}, Serves: name})
		if err != nil || len(res.Entities) != want || want == 1 && res.Entities[0].Label != "obs-platform" {
			t.Errorf("%s: %+v %v", name, res, err)
		}
	}
	if _, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindTarget}, Serves: "otlp"}); err == nil {
		t.Error("serves on targets is no query")
	}
	if q.servesName(&ServiceRecord{}, "otlp") {
		t.Error("a service with no revision serves nothing")
	}
}

// checkConsumers checks that got is checkout's two collectors, sorted by
// via, in dev on cluster B with tenant and admitted state want.
func checkConsumers(t *testing.T, name string, got []UseConsumer, tenant string, want *bool) {
	t.Helper()
	if len(got) != 2 || got[1].Via != "tracing.backend" || got[0].Service != NewServiceKeyDomain(acme, "checkout") || got[0].Via != "telemetry.backend" ||
		got[0].Serves != "otlp" || got[0].Environment != "dev" || got[0].Cluster != "B" || got[0].Tenant != tenant || got[0].Label != "payments/checkout" {
		t.Errorf("%s: %+v", name, got)
		return
	}
	if (got[0].Admitted == nil) != (want == nil) || want != nil && *got[0].Admitted != *want {
		t.Errorf("%s: admitted %v, want %v", name, got[0].Admitted, want)
	}
}

// TestUseAdmitsReadsTheSignedProvider (SEC-C2-SUPPLY-03): delivery's
// allow-list check reads only the provider's signature-verified revision in
// the consumer's registry: an unsigned provider or another registry's is
// unknown, and the signed list that refuses checkout answers false.
func TestUseAdmitsReadsTheSignedProvider(t *testing.T) {
	q := consumersFleet(t, "ingest.allow", []any{"payments/refunds"}, "obs-platform")
	u := block.UseValue{Service: "obs-platform"}
	if got := q.UseAdmits(acme, u, "otlp", "payments", "checkout", "dev"); got != nil {
		t.Fatalf("an unsigned provider answered %v", *got)
	}
	for _, r := range q.snap.Revisions {
		if r.Contract != nil && r.Contract.Service.Name == "obs-platform" {
			r.Provenance = &BundleProvenance{Signature: BundleSignature{Status: SignatureVerified}}
		}
	}
	if got := q.UseAdmits(acme, u, "otlp", "payments", "checkout", "dev"); got == nil || *got {
		t.Fatalf("the signed list that refuses checkout answered %v", got)
	}
	if got := q.UseAdmits(acme, u, "otlp", "payments", "refunds", "dev"); got == nil || !*got {
		t.Fatalf("the signed list that admits refunds answered %v", got)
	}
	if got := q.UseAdmits("ghcr.io/other", u, "otlp", "payments", "checkout", "dev"); got != nil {
		t.Fatalf("another registry's provider answered %v", *got)
	}
	if got := q.UseAdmits(acme, u, "metrics", "payments", "checkout", "dev"); got != nil {
		t.Fatalf("a name nothing serves answered %v", *got)
	}
}

// TestSignedRevisionSaysWhetherItJudged (SEC-C2-SUPPLY-03): a service whose
// revisions carry no verdict is not judged, one whose revisions are judged
// unsigned is judged with no signed revision, and a verified one answers.
func TestSignedRevisionSaysWhetherItJudged(t *testing.T) {
	q := consumersFleet(t, "ingest.allow", []any{"payments/refunds"}, "obs-platform")
	if rev, judged := q.SignedRevision(acme, "obs-platform"); rev != nil || judged {
		t.Fatalf("no verdict read: %v %v", rev, judged)
	}
	for _, status := range []string{SignatureUnsigned, SignatureVerified} {
		for _, r := range q.snap.Revisions {
			if r.Contract != nil && r.Contract.Service.Name == "obs-platform" {
				r.Provenance = &BundleProvenance{Signature: BundleSignature{Status: status}}
			}
		}
		rev, judged := q.SignedRevision(acme, "obs-platform")
		if !judged || (rev != nil) != (status == SignatureVerified) {
			t.Fatalf("%s: %v %v", status, rev, judged)
		}
	}
}
