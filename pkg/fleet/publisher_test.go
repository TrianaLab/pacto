package fleet

import (
	"strings"
	"testing"
	"time"
)

func TestPublisherLabelGitHubOwner(t *testing.T) {
	for _, st := range []string{SignatureVerified, SignatureUnverified, SignatureUnknown} {
		sig := BundleSignature{Status: st, Signer: "https://github.com/TrianaLab/pacto/.github/workflows/release.yml@refs/heads/main", Issuer: "https://token.actions.githubusercontent.com"}
		if got := PublisherLabel(sig); got != "trianalab" {
			t.Errorf("%s: label = %q, want trianalab", st, got)
		}
	}
}

func TestPublisherLabelEmailKeyUnsignedUnknown(t *testing.T) {
	hint := strings.Repeat("ab12", 16)
	for _, c := range []struct {
		sig  BundleSignature
		want string
	}{
		{BundleSignature{Status: SignatureVerified, Signer: "me@example.com"}, "me@example.com"},
		{BundleSignature{Status: SignatureUnverified, Signer: hint}, "claims key:ab12ab12ab12, not verified"},
		{BundleSignature{Status: SignatureUnknown, Signer: hint}, "claims key:ab12ab12ab12, not verified"},
		{BundleSignature{Status: SignatureVerified, Signer: hint}, "key:ab12ab12ab12"},
		{BundleSignature{Status: SignatureVerified, Signer: "spiffe://acme/ci"}, "spiffe://acme/ci"},
		{BundleSignature{Status: SignatureUnsigned}, "unsigned"},
		{BundleSignature{Status: SignatureUnknown}, "not checked"},
		{BundleSignature{Status: SignatureUnverified, ExpectedSigner: "x@y"}, "signature invalid"},
	} {
		if got := PublisherLabel(c.sig); got != c.want {
			t.Errorf("%+v: label = %q, want %q", c.sig, got, c.want)
		}
	}
}

// TestPublisherMarkNeverSaysAccepted: the label names who signed; whether
// an installation accepts it is the status, so no label carries that word.
func TestPublisherMarkNeverSaysAccepted(t *testing.T) {
	for _, st := range []string{SignatureVerified, SignatureUnverified, SignatureUnsigned, SignatureUnknown} {
		for _, signer := range []string{"", "me@example.com", "https://github.com/acme/x/.github/workflows/a.yml@refs/heads/main", strings.Repeat("0", 64)} {
			// "not verified" says the opposite of accepted, so it is left out of the check.
			l := strings.ReplaceAll(strings.ToLower(PublisherLabel(BundleSignature{Status: st, Signer: signer})), "not verified", "")
			for _, w := range []string{"accepted", "verified", "trusted", "approved"} {
				if strings.Contains(l, w) {
					t.Errorf("%s/%q: label %q says %q", st, signer, l, w)
				}
			}
		}
	}
}

func TestOfferingProviderCarriesSignature(t *testing.T) {
	pg := ociRev(acme, svc24("pg", "16.1.0", "postgresql"), nil)
	pg.Provenance = &BundleProvenance{Source: "oci", Signature: BundleSignature{Status: SignatureVerified, Source: "rule", Signer: "https://github.com/Acme/pg/.github/workflows/r.yml@refs/heads/main"}}
	q := buildDomainSnap(t, "oci", &Collection{Revisions: []RawRevision{pg, ociRev(acme, svc24("pg-ha", "1.0.0", "postgresql"), nil)}})
	byLabel := map[string]OfferingProvider{}
	for _, p := range offeringData(t, q, "postgresql").Providers.Items {
		byLabel[p.Service.Label] = p
	}
	if p := byLabel["pg"]; p.Signature == nil || p.Signature.Status != SignatureVerified || p.Publisher != "acme" {
		t.Errorf("pg = %+v / %q", p.Signature, p.Publisher)
	}
	if p := byLabel["pg-ha"]; p.Signature == nil || p.Signature.Status != SignatureUnknown || p.Publisher != "not checked" {
		t.Errorf("pg-ha = %+v / %q", p.Signature, p.Publisher)
	}
	// A provider only targets report has no current revision to sign.
	q = buildDomainSnap(t, SourceKindKubernetes, &Collection{Targets: []RawTarget{{Scope: "a", Kind: "k8s", Name: "pg", Service: "pg", Offering: "postgresql"}}})
	if p := offeringData(t, q, "postgresql").Providers.Items[0]; p.Signature != nil || p.Publisher != "" {
		t.Errorf("target-only = %+v / %q", p.Signature, p.Publisher)
	}
	if r := offeringRows(t, q, EntityFilter{})["postgresql"]; r.Publishers != nil || r.Signature != "" {
		t.Errorf("target-only row = %v / %q", r.Publishers, r.Signature)
	}
}

func TestOfferingRowPublishersBounded(t *testing.T) {
	var revs []RawRevision
	for i, signer := range []string{"d@x", "a@x", "c@x", "b@x", "a@x"} {
		r := ociRev(acme, svc24("p"+string(rune('0'+i)), "1.0.0", "postgresql"), nil)
		r.Provenance = &BundleProvenance{Source: "oci", Signature: BundleSignature{Status: SignatureVerified, Signer: signer}}
		revs = append(revs, r)
	}
	revs[2].Provenance.Signature.Status = SignatureUnverified
	r := offeringRows(t, buildDomainSnap(t, "oci", &Collection{Revisions: revs}), EntityFilter{})["postgresql"]
	if strings.Join(r.Publishers, ",") != "a@x,b@x,c@x" || r.PublishersMore != 1 {
		t.Errorf("publishers = %v +%d", r.Publishers, r.PublishersMore)
	}
	if r.Signature != SignatureUnverified {
		t.Errorf("row signature = %q, want the worst: unverified", r.Signature)
	}
	// Every provider verified: the row reads verified.
	revs = revs[:2]
	revs[0].Provenance.Signature.Status = SignatureVerified
	if r := offeringRows(t, buildDomainSnap(t, "oci", &Collection{Revisions: revs}), EntityFilter{})["postgresql"]; r.Signature != SignatureVerified || r.PublishersMore != 0 {
		t.Errorf("row = %q +%d", r.Signature, r.PublishersMore)
	}
}

// TestOfferingRowUnreadProviderNeverVerified: a provider whose revisions
// cannot be read beside a verified one leaves the row not verified, with
// a not checked publisher.
func TestOfferingRowUnreadProviderNeverVerified(t *testing.T) {
	pg := ociRev(acme, svc24("pg", "16.1.0", "postgresql"), nil)
	pg.Provenance = &BundleProvenance{Source: "oci", Signature: BundleSignature{Status: SignatureVerified, Signer: "a@x"}}
	q := buildDomainSnap(t, SourceKindKubernetes, &Collection{Revisions: []RawRevision{pg},
		Targets: []RawTarget{{Scope: "a", Kind: "k8s", Name: "pg-ha", Service: "pg-ha", Offering: "postgresql"}}})
	r := offeringRows(t, q, EntityFilter{})["postgresql"]
	if r.Signature != SignatureUnknown || strings.Join(r.Publishers, ",") != "a@x,not checked" {
		t.Errorf("row = %v / %q", r.Publishers, r.Signature)
	}
}

// TestOfferingImportedFields: a provider whose current revision carries an
// accepted import record shows where it came from and both suite verdicts;
// the offering row names the catalog once, a provider imported by its ref
// by that ref, and a provider with no record shows none.
func TestOfferingImportedFields(t *testing.T) {
	at := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	var revs []RawRevision
	for _, c := range []struct{ name, catalog string }{{"pg", "acme-platform"}, {"pg-eu", "acme-platform"}, {"pg-ha", ""}, {"pg-local", "-"}} {
		r := ociRev(acme, svc24(c.name, "1.0.0", "postgresql"), nil)
		r.Provenance = &BundleProvenance{Source: "oci", Signature: BundleSignature{Status: SignatureVerified, Signer: "a@x"}}
		if c.catalog != "-" {
			r.Provenance.Import = &BlockImport{Catalog: c.catalog, Source: "a.example/blocks/" + c.name + "@sha256:1", PublisherVerdict: "passed", LocalVerdict: "incomplete", AsOf: at}
		}
		revs = append(revs, r)
	}
	q := buildDomainSnap(t, "oci", &Collection{Revisions: revs})
	byLabel := map[string]OfferingProvider{}
	for _, p := range offeringData(t, q, "postgresql").Providers.Items {
		byLabel[p.Service.Label] = p
	}
	if im := byLabel["pg"].Import; im == nil || im.Catalog != "acme-platform" || im.PublisherVerdict != "passed" || im.LocalVerdict != "incomplete" || !im.AsOf.Equal(at) {
		t.Errorf("pg import = %+v", im)
	}
	if im := byLabel["pg-local"].Import; im != nil {
		t.Errorf("pg-local import = %+v, want none", im)
	}
	r := offeringRows(t, q, EntityFilter{})["postgresql"]
	if strings.Join(r.ImportedFrom, ",") != "a.example/blocks/pg-ha@sha256:1,acme-platform" {
		t.Errorf("row importedFrom = %v", r.ImportedFrom)
	}
	if got := q.ImportedFrom("acme-platform"); len(got) != 2 {
		t.Errorf("services imported from acme-platform = %v", got)
	}
}

// TestStarterCatalogPublisher: a provider whose current revision was copied
// from the Pacto starter catalog reads as its publisher on the offering
// page and row, whoever signed the copy; any other catalog keeps its
// signer's label.
func TestStarterCatalogPublisher(t *testing.T) {
	var revs []RawRevision
	for _, c := range []struct{ name, catalog string }{{"pg", StarterCatalog}, {"pg-eu", "acme-platform"}} {
		r := ociRev(acme, svc24(c.name, "1.0.0", "postgresql"), nil)
		r.Provenance = &BundleProvenance{Source: "oci", Signature: BundleSignature{Status: SignatureVerified, Signer: "a@x"},
			Import: &BlockImport{Catalog: c.catalog, Source: "ghcr.io/trianalab/pacto/starter-catalog/" + c.name + "@sha256:1"}}
		revs = append(revs, r)
	}
	q := buildDomainSnap(t, "oci", &Collection{Revisions: revs})
	byLabel := map[string]OfferingProvider{}
	for _, p := range offeringData(t, q, "postgresql").Providers.Items {
		byLabel[p.Service.Label] = p
	}
	if byLabel["pg"].Publisher != PublisherStarterCatalog || byLabel["pg-eu"].Publisher != "a@x" {
		t.Errorf("publishers = %q, %q", byLabel["pg"].Publisher, byLabel["pg-eu"].Publisher)
	}
	if r := offeringRows(t, q, EntityFilter{})["postgresql"]; strings.Join(r.Publishers, ",") != "Pacto starter catalog,a@x" {
		t.Errorf("row publishers = %v", r.Publishers)
	}
}
