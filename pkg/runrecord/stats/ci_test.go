package stats

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
)

// ciRec is an impact run of service on repository at ref, gated verdict.
func ciRec(service, newRev, verdict string, at time.Time) runrecord.Record {
	r := of(service, gated(rec(runrecord.KindImpact, newRev, at), verdict, 0, 0))
	r.Repository, r.Ref, r.CIRunURL = "acme/"+service, "refs/heads/main", "https://ci/"+newRev
	return r
}

func ciRuns(s RecordSet, sc Scope) *fleet.CIRuns { return CIRunsOf(s, sc, aggNow) }

func TestCIRunsOfScopeHidesOtherServices(t *testing.T) {
	runs := ciRuns(set(ciRec("catalog", "sha256:a", runrecord.VerdictClear, hoursAgo(1)), ciRec("billing", "sha256:b", runrecord.VerdictBlocked, hoursAgo(1))), restrictedScope(t))
	if len(runs.Runs) != 1 || len(runs.Runs["catalog"]) != 1 || runs.Completeness != fleet.CompletenessComplete {
		t.Fatalf("runs = %+v", runs)
	}
	r := runs.Runs["catalog"][0]
	if r.State != fleet.PlanClear || r.Repository != "acme/catalog" || r.Ref != "refs/heads/main" || r.RunURL != "https://ci/sha256:a" || !r.At.Equal(hoursAgo(1)) {
		t.Errorf("run = %+v", r)
	}
}

// Records whose service shares a bare name with a hidden one never land.
func TestCIRunsOfHiddenNamesakeNeverLands(t *testing.T) {
	full := buildFleet(t, "")
	sc := Scope{Restricted: true, Place: FleetPlacement(full, full.Restrict(func(_, ns string) bool { return shopOnly(ns) }, nil))}
	if runs := ciRuns(set(ciRec("orders", "sha256:a", runrecord.VerdictClear, hoursAgo(1))), sc); len(runs.Runs) != 0 {
		t.Fatalf("runs = %+v", runs.Runs)
	}
}

func TestCIRunsOfPartialOnTruncation(t *testing.T) {
	s := set(ciRec("catalog", "sha256:a", runrecord.VerdictClear, hoursAgo(1)))
	s.Truncated = "max-records"
	runs := ciRuns(s, Scope{})
	if runs.Completeness != fleet.CompletenessPartial || len(runs.Limitations) != 1 || runs.Limitations[0].Code != LimitationTruncated {
		t.Fatalf("runs = %+v", runs)
	}
	missing := ciRuns(RecordSet{RepositoryMissing: true}, Scope{})
	if missing.Completeness != fleet.CompletenessPartial || missing.Limitations[0].Code != LimitationRepositoryMissing {
		t.Fatalf("missing = %+v", missing)
	}
}

func TestCIRunsOfBoundsPerService(t *testing.T) {
	var recs []runrecord.Record
	for i := range fleet.MaxCIRunsPerService + 5 {
		recs = append(recs, ciRec("catalog", fmt.Sprintf("sha256:%02d", i), runrecord.VerdictClear, hoursAgo(30-i)))
	}
	runs := ciRuns(set(recs...), Scope{}).Runs["catalog"]
	if len(runs) != fleet.MaxCIRunsPerService || !runs[0].At.Equal(hoursAgo(30-fleet.MaxCIRunsPerService-4)) {
		t.Fatalf("runs = %d, newest %v", len(runs), runs[0].At)
	}
}

func TestCIRunsOfDropsFutureDated(t *testing.T) {
	runs := ciRuns(set(ciRec("catalog", "sha256:a", runrecord.VerdictClear, time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC))), Scope{})
	if len(runs.Runs) != 0 || runs.Completeness != fleet.CompletenessPartial || runs.Limitations[0].Code != LimitationSkipped {
		t.Fatalf("runs = %+v", runs)
	}
}

// Every run kind maps to its plan state; diff runs are left out.
func TestCIRunsOfStates(t *testing.T) {
	published := of("catalog", rec(runrecord.KindPublish, "1.0.0", hoursAgo(2)))
	published.Outcome, published.BundleDigest = runrecord.OutcomePublished, "sha256:pub"
	refused := of("catalog", rec(runrecord.KindPublish, "1.0.1", hoursAgo(3)))
	refused.Outcome = runrecord.OutcomeRefused
	noGate := of("catalog", rec(runrecord.KindImpact, "sha256:n", hoursAgo(4)))
	recs := []runrecord.Record{
		ciRec("catalog", "sha256:c", runrecord.VerdictClear, hoursAgo(1)), published, refused, noGate,
		ciRec("catalog", "sha256:b", runrecord.VerdictBlocked, hoursAgo(5)), ciRec("catalog", "sha256:r", runrecord.VerdictRefused, hoursAgo(6)),
		ciRec("catalog", "sha256:u", runrecord.VerdictUnverified, hoursAgo(7)), of("catalog", rec(runrecord.KindDiff, "sha256:d", hoursAgo(8))),
	}
	var got []string
	for _, r := range ciRuns(set(recs...), Scope{}).Runs["catalog"] {
		got = append(got, r.Kind+":"+r.State)
	}
	want := "[impact:clear publish: publish:blocked impact:unverified impact:blocked impact:blocked impact:unverified]"
	if fmt.Sprint(got) != want {
		t.Fatalf("states = %v\nwant     %s", got, want)
	}
}

// A future-dated clear run never reaches the ci-plan badge: the older
// blocked run speaks.
func TestBadgeFutureDatedRunIsNotChecked(t *testing.T) {
	c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: "catalog", Version: "1.0.0", Owner: contract.Owner{Team: "shop"}}}
	repo := "https://github.com/acme/catalog"
	prov := &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule",
		Signer: repo + "/.github/workflows/ci.yml@refs/heads/main", SignerRepository: repo}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return aggNow }},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{{
			Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: "sha256:" + strings.Repeat("a", 64), Provenance: prov}}}))
	if err != nil {
		t.Fatal(err)
	}
	runs := ciRuns(set(ciRec("catalog", "sha256:f", runrecord.VerdictClear, time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)),
		ciRec("catalog", "sha256:b", runrecord.VerdictBlocked, hoursAgo(2))), Scope{})
	v, ok := fleet.NewQuery(snap).WithCIRuns(runs).Badge("catalog", fleet.BadgeCIPlan, func(_, service string) bool { return service == "catalog" })
	if !ok || v.Word != "blocked" || v.Tone != fleet.BadgeToneErr {
		t.Fatalf("badge = %+v %v", v, ok)
	}
}

// TestCIRunsOfServesOnlyAWebRunURL (SEC-C2-WEB-04): an unsigned record's
// ciRunUrl is served by the rule pacto ci writes it by: a protocol handler,
// a URL with credentials and one with no host read as no link, and a query
// is dropped.
func TestCIRunsOfServesOnlyAWebRunURL(t *testing.T) {
	for raw, want := range map[string]string{"search-ms:x": "", "javascript:alert(1)": "", "https://u:p@ci/x": "", "https://": "",
		"https://ci/run/1?token=s#l": "https://ci/run/1"} {
		r := ciRec("catalog", "sha256:a", runrecord.VerdictClear, hoursAgo(1))
		r.CIRunURL = raw
		if got := ciRuns(set(r), Scope{}).Runs["catalog"][0].RunURL; got != want {
			t.Errorf("ciRunUrl %q is served as %q, want %q", raw, got, want)
		}
	}
}
