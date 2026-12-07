package delivery

import (
	"errors"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/vuln"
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
		"ranges":        {ranges, ana, "sha256:ab", "1.6.0"},
		"unreadable":    {nil, ana, "sha256:ab", "1.6.0"},
	} {
		if x, ok := JudgeException(tc.b, tc.verify, tc.subject, "reports", tc.version, nil, owner, asOf); ok {
			t.Errorf("%s counted: %+v", name, x)
		}
	}
}

// TestJudgeExceptionSupersedes: the owner's expired, over-the-cap or
// withdrawn record covers nothing, yet it is judged, so it supersedes an
// older record of the same id.
func TestJudgeExceptionSupersedes(t *testing.T) {
	ana := func([]byte) (PublisherIdentity, time.Time, error) { return anaSigner, asOf, nil }
	owner := DeclaredAcceptanceOwner(ownerOfAna)
	for name, b := range map[string][]byte{
		"expired":      exceptionBundle(t, "2026-11-01"),
		"past the cap": exceptionBundle(t, "2026-12-21"),
		"withdrawn":    withdrawalBundle(t),
	} {
		x, ok := JudgeException(b, ana, "sha256:ab", "reports", "1.6.0", nil, owner, asOf)
		if !ok || !x.Until.IsZero() || x.ID != "CVE-2026-0001" {
			t.Errorf("%s: judged %+v %v, want a record that covers nothing", name, x, ok)
		}
	}
}

// withdrawalBundle withdraws reports 1.6.0's exception of CVE-2026-0001.
func withdrawalBundle(t *testing.T) []byte {
	t.Helper()
	st := acceptanceStatement(AcceptKindRanges)
	st.Predicate.Kind, st.Predicate.Ranges = AcceptKindVulnerability, nil
	st.Predicate.Vulnerability = &AcceptedVulnerability{ID: "CVE-2026-0001", Reason: "fixed in 1.6.1", Withdrawn: true}
	b, _, err := signStatement(t.Context(), plainSigner{}, st)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestNewestExceptions: the newest record per id wins; a withdrawal or an
// expired newest record leaves no exception, even over an older live one.
func TestNewestExceptions(t *testing.T) {
	day := func(d int) time.Time { return asOf.AddDate(0, 0, d) }
	ex := func(id string, signed, until int, withdrawn bool) JudgedException {
		j := JudgedException{Exception: vuln.Exception{ID: id, Signer: "ana"}, SignedAt: day(signed), Withdrawn: withdrawn}
		if until != 0 {
			j.Until = day(until)
		}
		return j
	}
	got := NewestExceptions([]JudgedException{
		ex("A", 0, 10, false), ex("A", 1, 20, false), // extended
		ex("B", 1, 0, true), ex("B", 0, 10, false), // withdrawn, read out of order
		ex("C", 0, 30, false), ex("C", 2, 0, false), // shortened to an expired record
		ex("D", 0, 5, false),
	})
	if len(got) != 2 || got[0].ID != "A" || !got[0].Until.Equal(day(20)) || got[1].ID != "D" {
		t.Fatalf("%+v", got)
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
