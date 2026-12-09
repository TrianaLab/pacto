package fleet

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/vuln"
)

func secRevision(t *testing.T, q *Query, service, version string) *ContractRevision {
	t.Helper()
	for _, r := range q.snap.Revisions {
		if r.Service == service && r.Version == version {
			return r
		}
	}
	t.Fatalf("no revision %s@%s", service, version)
	return nil
}

func TestSecuritySummaryOnRevision(t *testing.T) {
	q := securityFleet(t)
	pay := secRevision(t, q, "payments", "1.0.0").Security
	if pay == nil || pay.Status != vuln.SecurityScanned || pay.Packages != 1 || pay.Open.High != 1 ||
		!pay.LastScan.Equal(secScanned()) || pay.Scanner != "grype 0.84.0" || pay.SBOMFormat != vuln.FormatSPDX {
		t.Errorf("payments 1.0.0 security = %+v", pay)
	}
	if chk := secRevision(t, q, "checkout", "2.0.0").Security; chk.Open.Critical != 0 || chk.VEX.NotAffected != 1 {
		t.Errorf("a trusted VEX takes the finding off: %+v", chk)
	}
	// A revision no source read evidence for carries no summary.
	if s := secRevision(t, q, "ledger", "1.0.0").Security; s != nil {
		t.Errorf("ledger security = %+v", s)
	}
}

func serviceSecurityOf(t *testing.T, q *Query, name string) *ServiceSecurity {
	t.Helper()
	d, err := q.EntityDetail(KindService, string(NewServiceKeyDomain("ghcr.io/acme", name)))
	if err != nil {
		t.Fatal(err)
	}
	return d.Service.Security
}

func TestServiceSecurityWorstRunningFirst(t *testing.T) {
	col := securityCollection()
	col.Targets = append(col.Targets, secTarget("payments-dev", "dev", "payments", "1.1.0"))
	q := buildDomainSnap(t, "oci", col)
	s := serviceSecurityOf(t, q, "payments")
	if s == nil || s.RunningTotal != 2 || len(s.Running) != 2 {
		t.Fatalf("payments security = %+v", s)
	}
	if s.Running[0].Revision.Version != "1.0.0" || s.Running[0].Security.Open.High != 1 {
		t.Errorf("the worst running revision leads: %+v", s.Running)
	}
	if s.Newest == nil || s.Newest.Revision.Version != "1.1.0" {
		t.Errorf("newest = %+v", s.Newest)
	}
	// No revision with evidence: no security state.
	if s := serviceSecurityOf(t, q, "ledger"); s != nil {
		t.Errorf("ledger security = %+v", s)
	}
}

func TestCompareWorst(t *testing.T) {
	rs := func(status string, open vuln.Counts) RevisionSecurity {
		return RevisionSecurity{Security: SecuritySummary{Status: status, Open: open}}
	}
	got := []RevisionSecurity{
		rs(vuln.SecurityScanned, vuln.Counts{}),
		rs(vuln.SecurityUnknown, vuln.Counts{}),
		rs(vuln.SecurityScanned, vuln.Counts{Low: 1}),
		rs(vuln.SecurityScanned, vuln.Counts{Medium: 1}),
		rs(vuln.SecurityScanned, vuln.Counts{High: 1}),
		rs(vuln.SecurityScanned, vuln.Counts{Unknown: 1}),
		rs(vuln.SecurityScanned, vuln.Counts{Critical: 1}),
	}
	slices.SortStableFunc(got, compareWorst)
	want := []vuln.Counts{{Critical: 1}, {Unknown: 1}, {High: 1}, {Medium: 1}, {Low: 1}, {}, {}}
	for i, r := range got {
		if r.Security.Open != want[i] {
			t.Errorf("%d = %+v, want %+v", i, r.Security.Open, want[i])
		}
	}
	if got[5].Security.Status != vuln.SecurityUnknown {
		t.Errorf("unknown before scanned: %+v", got[5:])
	}
}

// A revision with no source evidence reads its bundle SBOM, as trusted as
// the bundle's signature, and a service with a revision that has evidence
// shows it.
func TestBundleSBOMIsTheFallbackInventory(t *testing.T) {
	sbomFS := func() fstest.MapFS {
		return fstest.MapFS{"sbom/sbom.spdx.json": {Data: []byte(`{"spdxVersion":"SPDX-2.3","packages":[{"name":"openssl","versionInfo":"3.0.7"}]}`)}}
	}
	signed := ociRev("ghcr.io/acme", svc24("ledger", "2.0.0", ""), sbomFS())
	signed.Provenance = &BundleProvenance{Signature: BundleSignature{Status: SignatureVerified}}
	unsigned := ociRev("ghcr.io/acme", svc24("ledger", "2.1.0", ""), sbomFS())
	scanned := secEvidence(ociRev("ghcr.io/acme", svc24("ledger", "2.2.0", ""), sbomFS()))
	scanned.Provenance = signed.Provenance
	col := securityCollection()
	col.Revisions = append(col.Revisions, signed, unsigned, scanned)
	q := buildDomainSnap(t, "oci", col)
	a := secAffected(t, q, AffectedQuery{Query: "openssl@<3.0.8"})
	for version, want := range map[string]string{"2.0.0": "affected", "2.1.0": "unknown:evidenceUnsigned", "2.2.0": "affected"} {
		if got := secLine(secItem(t, a, "ledger", version)); got != "ledger@"+version+":"+want {
			t.Errorf("ledger %s = %s", version, got)
		}
	}
	s := serviceSecurityOf(t, q, "ledger")
	if s == nil || s.Newest == nil || s.Newest.Security.Packages != 1 || s.Newest.Security.Status != vuln.SecurityUnknown {
		t.Errorf("ledger security = %+v", s)
	}
	if s.RunningTotal != 1 || s.Running[0].Security.Reason != vuln.ReasonNoSbom {
		t.Errorf("a running revision with nothing reads noSbom: %+v", s.Running)
	}
}

func TestBundleSBOMTooLarge(t *testing.T) {
	var pkgs []string
	for i := range vuln.MaxPackages + 1 {
		pkgs = append(pkgs, fmt.Sprintf(`{"name":"p%d","versionInfo":"1.0.0"}`, i))
	}
	body := `{"spdxVersion":"SPDX-2.3","packages":[` + strings.Join(pkgs, ",") + `]}`
	r := ociRev("ghcr.io/acme", svc24("big", "1.0.0", ""), fstest.MapFS{"sbom/sbom.spdx.json": {Data: []byte(body)}})
	r.Provenance = &BundleProvenance{Signature: BundleSignature{Status: SignatureVerified}}
	q := buildDomainSnap(t, "oci", &Collection{Revisions: []RawRevision{r}})
	a := secAffected(t, q, AffectedQuery{Query: "p1@=1.0.0"})
	if got := secLine(secItem(t, a, "big", "1.0.0")); got != "big@1.0.0:unknown:sbomTooLarge" {
		t.Errorf("big = %s", got)
	}
}

// Two revisions that ship one image hold one copy of its documents, and
// the snapshot never aliases the source's memory.
func TestEvidenceDedupedByDigest(t *testing.T) {
	a := secImage("sha256:shared", []vuln.Package{vOpenSSL}, []vuln.Finding{vCVE1})
	b := secImage("sha256:shared", []vuln.Package{vOpenSSL}, []vuln.Finding{vCVE1})
	b.Inventories[0].Value.Packages = slices.Clone(b.Inventories[0].Value.Packages)
	noDigest := secImage("sha256:other", []vuln.Package{vLodash}, nil)
	noDigest.Inventories[0].Digest = ""
	col := &Collection{Revisions: []RawRevision{
		secEvidence(ociRev("ghcr.io/acme", svc24("one", "1.0.0", ""), nil), a, noDigest),
		secEvidence(ociRev("ghcr.io/acme", svc24("two", "1.0.0", ""), nil), b),
	}}
	q := buildDomainSnap(t, "oci", col)
	one, two := secRevision(t, q, "one", "1.0.0").evidence, secRevision(t, q, "two", "1.0.0").evidence
	p1, p2 := &one.Images[0].Inventories[0].Value.Packages[0], &two.Images[0].Inventories[0].Value.Packages[0]
	if p1 != p2 {
		t.Error("one image digest, two copies of its SBOM")
	}
	if p1 == &a.Inventories[0].Value.Packages[0] {
		t.Error("the snapshot aliases the source's SBOM")
	}
	if one.Images[1].Inventories[0].Value.Packages[0] != vLodash {
		t.Errorf("a document with no digest is still copied: %+v", one.Images[1])
	}
}

// A second source contributing the same revision adds its evidence when the
// first read none, and never replaces evidence already read.
func TestEvidenceMergedAcrossSources(t *testing.T) {
	plain := ociRev("ghcr.io/acme", svc24("pay", "1.0.0", ""), nil)
	withScan := secEvidence(ociRev("ghcr.io/acme", svc24("pay", "1.0.0", ""), nil), secImage("sha256:p1", []vuln.Package{vOpenSSL}, []vuln.Finding{vCVE1}))
	clean := secEvidence(ociRev("ghcr.io/acme", svc24("pay", "1.0.0", ""), nil), secImage("sha256:p2", []vuln.Package{vOpenSSLF}, nil))
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow},
		NewMemorySource("a", "oci", &Collection{Revisions: []RawRevision{plain}}),
		NewMemorySource("b", "oci", &Collection{Revisions: []RawRevision{withScan}}),
		NewMemorySource("c", "oci", &Collection{Revisions: []RawRevision{clean}}))
	if err != nil {
		t.Fatal(err)
	}
	if s := secRevision(t, NewQuery(snap), "pay", "1.0.0").Security; s == nil || s.Open.High != 1 {
		t.Errorf("merged security = %+v", s)
	}
}

func TestSecurityBounds(t *testing.T) {
	many := make([]vuln.Image, MaxEvidenceImages+1)
	for i := range many {
		many[i] = secImage(fmt.Sprintf("sha256:i%d", i), []vuln.Package{vOpenSSLF}, nil)
	}
	crowded := secImage("sha256:crowded", []vuln.Package{vOpenSSLF}, nil)
	for len(crowded.Reports) < MaxEvidencePerImage {
		crowded.Reports = append(crowded.Reports, crowded.Reports[0])
	}
	q := buildDomainSnap(t, "oci", &Collection{Revisions: []RawRevision{
		secEvidence(ociRev("ghcr.io/acme", svc24("wide", "1.0.0", ""), nil), many...),
		secEvidence(ociRev("ghcr.io/acme", svc24("crowded", "1.0.0", ""), nil), crowded),
	}})
	for _, name := range []string{"wide", "crowded"} {
		r := secRevision(t, q, name, "1.0.0")
		if r.Security.Status != vuln.SecurityUnknown || r.Security.Reason != vuln.ReasonEvidenceUnreadable || len(r.evidence.Images) != 0 {
			t.Errorf("%s over its bound = %+v", name, r.Security)
		}
	}
}
