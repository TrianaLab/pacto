package fleet

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// R1/B1: an offering lives in the platform's repository, rarely the
// consumer's domain. A dependency the consume snippet writes on its provider
// resolves by the repository its ref names, so the service never reads an
// offering as an unresolved service. A plain service of another domain still
// never resolves by name.
func TestOfferingDependencyResolvesAcrossDomains(t *testing.T) {
	cert := svc24("certificate", "2.1.0", "certificate")
	cert.Workload = contract.WorkloadService
	plain := svc24("ledger", "1.0.0", "")
	plain.Workload = contract.WorkloadService
	pinned := "oci://ghcr.io/platform/certificate:2.1.0@" + testDigest("ghcr.io/platform", "certificate", "2.1.0")
	web := svc24("web", "1.0.0", "")
	web.Dependencies = []contract.Dependency{
		{Name: "certificate", Ref: pinned, Required: true, Compatibility: "^2.0.0"},
		{Name: "ledger", Ref: "oci://ghcr.io/platform/ledger:1.0.0", Required: true, Compatibility: "^1.0.0"},
	}
	q := buildDomainSnap(t, "oci", &Collection{Revisions: []RawRevision{
		ociRev("ghcr.io/platform", cert, nil), ociRev("ghcr.io/platform", plain, nil), ociRev("demo.pacto.local", web, nil),
	}})
	got := map[string]Relationship{}
	for _, r := range q.snap.Relationships {
		if r.FromService == NewServiceKeyDomain("demo.pacto.local", "web") {
			got[r.To] = r
		}
	}
	if c := got["certificate"]; !c.Resolved || c.ToService != NewServiceKeyDomain("ghcr.io/platform", "certificate") || c.RangeStatus != RangeSatisfied {
		t.Errorf("the offering dependency: %+v", c)
	}
	if l := got["ledger"]; l.Resolved {
		t.Errorf("a plain service of another domain resolved by name: %+v", l)
	}
}

// A pinned reference whose digest no revision of the snapshot carries, in
// its own domain or at the repository it names, has no destination.
func TestPinnedReferenceToNothingIsUnknown(t *testing.T) {
	ref := contract.ReferenceRef{Kind: "configuration", Name: "db", Ref: "oci://ghcr.io/platform/postgresql:1.0.0@" + testDigest("ghcr.io/platform", "postgresql", "1.0.0")}
	got, why := resolveRefRevision(&FleetSnapshot{}, &ContractRevision{}, ref, nil, "")
	if got != nil || !strings.Contains(why, "not present in this snapshot") {
		t.Errorf("%v %q", got, why)
	}
}
