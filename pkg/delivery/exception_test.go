package delivery

import (
	"errors"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// exceptionBundle is a vulnerability exception of reports 1.6.0 on
// sha256:ab until until, unsigned (the tests' verify decides).
func exceptionBundle(t *testing.T, until string) []byte {
	t.Helper()
	st := acceptanceStatement(AcceptKindRanges)
	st.Predicate.Kind, st.Predicate.Ranges = AcceptKindVulnerability, nil
	st.Predicate.Vulnerability = &AcceptedVulnerability{ID: "CVE-2026-0001", Until: until, Reason: "r"}
	b, _, err := signStatement(t.Context(), plainSigner{}, st)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestJudgeException: the owner's DRI's unexpired exception of the subject,
// service and version counts; one that does not verify, belongs elsewhere,
// is signed by someone else, has expired, ends more than MaxExceptionDays
// after its signing or is no vulnerability record covers nothing.
func TestJudgeException(t *testing.T) {
	ana := func([]byte) (PublisherIdentity, time.Time, error) { return anaSigner, asOf, nil }
	owner := DeclaredAcceptanceOwner(ownerOfAna)
	b := exceptionBundle(t, "2026-12-20") // the last day MaxExceptionDays allows when signed on asOf
	if x, ok := JudgeException(b, ana, "sha256:ab", "reports", "1.6.0", nil, owner, asOf); !ok || x.ID != "CVE-2026-0001" || x.Signer != anaSigner.Subject {
		t.Fatalf("%+v %v", x, ok)
	}
	bob := func([]byte) (PublisherIdentity, time.Time, error) {
		return PublisherIdentity{Issuer: anaSigner.Issuer, Subject: "bob@acme.com"}, asOf, nil
	}
	ranges, _, _ := signStatement(t.Context(), plainSigner{}, acceptanceStatement(AcceptKindRanges))
	for name, tc := range map[string]struct {
		b       []byte
		verify  func([]byte) (PublisherIdentity, time.Time, error)
		subject string
		version string
	}{
		"unverified": {b, func([]byte) (PublisherIdentity, time.Time, error) {
			return PublisherIdentity{}, time.Time{}, errors.New("no")
		}, "sha256:ab", "1.6.0"},
		"other digest":  {b, ana, "sha256:cd", "1.6.0"},
		"other version": {b, ana, "sha256:ab", "1.7.0"},
		"not the owner": {b, bob, "sha256:ab", "1.6.0"},
		"expired":       {exceptionBundle(t, "2026-11-01"), ana, "sha256:ab", "1.6.0"},
		"past the cap":  {exceptionBundle(t, "2026-12-21"), ana, "sha256:ab", "1.6.0"},
		"ranges":        {ranges, ana, "sha256:ab", "1.6.0"},
		"unreadable":    {nil, ana, "sha256:ab", "1.6.0"},
	} {
		if x, ok := JudgeException(tc.b, tc.verify, tc.subject, "reports", tc.version, nil, owner, asOf); ok {
			t.Errorf("%s counted: %+v", name, x)
		}
	}
}

// TestDeclaredOwner: the contract's owner, unless its record says the
// owner was inferred.
func TestDeclaredOwner(t *testing.T) {
	c := &contract.Contract{Service: contract.Service{Owner: ownerOfAna}}
	if got := DeclaredOwner(c, nil); got.DRI != ownerOfAna.DRI {
		t.Fatalf("%+v", got)
	}
	rec := &contract.InferredRecord{Fields: []contract.Inferred{{Field: "service.owner.team"}}}
	if got := DeclaredOwner(c, rec); !got.IsEmpty() {
		t.Fatalf("an inferred owner: %+v", got)
	}
}
