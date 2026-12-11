package app

import (
	"context"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
)

// The revision answer carries the ranges and breaks accepted on its bundle,
// judged; a bundle with none attached reads none, and a checker with no
// reader or no contract reads unknown (nil).
func TestProvenanceReadsRevisionAcceptances(t *testing.T) {
	t.Parallel()
	e := newAcceptEnv(t, true)
	e.attach(t, attachment{record: e.rangesRecord(), token: personTok("ana@acme.com")})
	e.attach(t, attachment{record: delivery.AcceptanceRecord{Service: e.key("reports"), Version: "1.6.0", Kind: delivery.AcceptKindBreak,
		Break: &delivery.AcceptedBreak{Provider: e.key("ledger"), Version: "3.0.0", Announcement: "sha256:" + strings.Repeat("a", 64)}}, token: personTok("ana@acme.com")})
	c := &contract.Contract{Service: contract.Service{Name: "reports", Version: "1.6.0", Owner: contract.Owner{DRI: "ana@acme.com"}}}

	if got := checkerFor(e.prov).Check(t.Context(), "oci", "oci://"+e.subject, c).Acceptances; got != nil {
		t.Fatalf("no reader read %+v", got)
	}
	reader := func() *ProvenanceChecker {
		pc := checkerFor(e.prov)
		pc.Trust = e.trust().Trust
		pc.withAcceptances(e.svc.revisionAcceptances(pc))
		return pc
	}
	if got := reader().Check(t.Context(), "oci", "oci://"+e.subject, nil).Acceptances; got != nil {
		t.Fatalf("no contract read %+v", got)
	}
	assertJudgedAcceptances(t, reader().Check(t.Context(), "oci", "oci://"+e.subject, c).Acceptances, e.key("ledger"))
	assertNoneAttached(t, c)
}

func assertJudgedAcceptances(t *testing.T, got *fleet.RevisionAcceptances, ledger string) {
	t.Helper()
	if got == nil || got.Unavailable != "" || len(got.Ranges) != 1 || len(got.Breaks) != 1 {
		t.Fatalf("acceptances = %+v", got)
	}
	if r := got.Ranges[0]; r.State != impact.AcceptCounted || r.Signer != "ana@acme.com" || r.SignedAt == nil || len(r.Fields) != 1 {
		t.Fatalf("range = %+v", r)
	}
	// The page reads no provider's announcement, so the expiry is unknown: never counted.
	if b := got.Breaks[0]; b.Provider != fleet.ServiceKey(ledger) || b.Version != "3.0.0" || b.State != impact.AcceptExpired {
		t.Fatalf("break = %+v", b)
	}
}

func assertNoneAttached(t *testing.T, c *contract.Contract) {
	t.Helper()
	bare := newAcceptEnv(t, true)
	pc := checkerFor(bare.prov)
	pc.withAcceptances(func(context.Context, string, string, *contract.Contract) *fleet.RevisionAcceptances {
		t.Fatal("read with no acceptance attached")
		return nil
	})
	if got := pc.Check(t.Context(), "oci", "oci://"+bare.subject, c).Acceptances; got == nil || len(got.Ranges)+len(got.Breaks) != 0 || got.Unavailable != "" {
		t.Fatalf("none attached = %+v", got)
	}
}
