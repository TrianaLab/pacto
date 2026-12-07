package main

import (
	"context"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// storyFleet is the story collection alone, as buildDemoFleet adds it to the
// browser demo's fleet.
func storyFleet(t *testing.T) *fleet.FleetSnapshot {
	t.Helper()
	revs, _, err := storyRevisions()
	if err != nil {
		t.Fatal(err)
	}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("story-registry", "oci", &fleet.Collection{Revisions: revs}))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// TestStoryRevisionsJoinStages: every digest a demo Stage runs or offers
// names a contract the demo fleet holds as a revision of the same service,
// so the dashboard links each Stage row to its revision page.
func TestStoryRevisionsJoinStages(t *testing.T) {
	revs, byRef, err := storyRevisions()
	if err != nil {
		t.Fatal(err)
	}
	service := map[string]string{} // contract digest -> service
	for _, r := range revs {
		service[r.Digest] = r.Bundle.Contract.Service.Name
		if byRef[r.ResolvedRef] != r.Bundle {
			t.Errorf("%s is not indexed by its resolved ref", r.ResolvedRef)
		}
	}
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	stages, _ := d.Stages(t.Context(), "")
	joined := 0
	for _, st := range stages {
		for _, dg := range []string{st.Status.Pointer, st.Status.Candidate} {
			if dg == "" {
				continue
			}
			r := d.Describe(t.Context(), &st, dg)
			if r.Repository == "" { // the dashboard copies its pull reference
				t.Errorf("%s/%s %s names no repository", st.Metadata.Namespace, st.Metadata.Name, dg)
			}
			if synthetic(t, st, r, dg) {
				continue
			}
			if got := service[delivery.ContractDigest(r.ContractRef)]; got != st.Spec.Service.Name {
				t.Errorf("%s/%s %s names contract %q, which the story fleet holds for %q", st.Metadata.Namespace, st.Metadata.Name, dg, r.ContractRef, got)
			}
			joined++
		}
	}
	if joined == 0 {
		t.Fatal("no demo Stage runs or offers anything")
	}

	rowsLinkRevisions(t, d, storyFleet(t))
}

// rowsLinkRevisions: with the story fleet wired, every payments row that
// runs a version links to its revision.
func rowsLinkRevisions(t *testing.T, d *demoDelivery, snap *fleet.FleetSnapshot) {
	t.Helper()
	for _, l := range snap.Limitations {
		if l.Code == fleet.LimitationSourceRecordInvalid {
			t.Errorf("%s: %s", l.Code, l.Message)
		}
	}
	for k, s := range snap.Services {
		if s.Name == "payments" {
			t.Logf("the story payments service key: %s", k)
		}
	}
	q := fleet.NewQuery(snap)
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }}
	d.wire(&opts)
	mux := demoHandler(opts)
	var out struct {
		Environments []dashboard.EnvironmentRow `json:"environments"`
	}
	if code := call(t, mux, "GET", "/api/delivery/environments?service=payments", "", &out); code != 200 || len(out.Environments) == 0 {
		t.Fatalf("payments environments %d %+v", code, out)
	}
	for _, row := range out.Environments {
		if row.Pointer != "" && row.Revision == "" {
			t.Errorf("payments %s runs %s with no revision link", row.Namespace, row.Version)
		}
	}
}

// synthetic reports whether st runs no story bundle, and checks the contract
// its revision r of dg carries: Pacto's own Stages carry their release, and
// search-indexer (source_delivery_rollout.go), shipping-rates and
// carrier-gateway (source_delivery_waves.go) each version they published.
func synthetic(t *testing.T, st delivery.StageObject, r delivery.Revision, dg string) bool {
	t.Helper()
	switch {
	case st.Spec.Service.Name == rolloutService || st.Spec.Service.Name == wavesService || st.Spec.Service.Name == budgetService:
		if r.Bundle == nil || r.Bundle.Contract.Service.Name != st.Spec.Service.Name {
			t.Errorf("%s/%s %s carries no contract of its service", st.Metadata.Namespace, st.Metadata.Name, dg)
		}
	case st.Metadata.Namespace == selfNamespace:
		if r.Bundle == nil || r.Bundle.Contract.Service.Name != st.Spec.Service.Name || r.Bundle.Contract.Service.Version != selfVersion {
			t.Errorf("%s/%s %s carries no %s contract of its service", st.Metadata.Namespace, st.Metadata.Name, dg, selfVersion)
		}
	default:
		return false
	}
	return true
}

// TestStoryRevisionsAreDatedAndSigned: the story's revisions carry a read
// date, so a story service's history draws its strip and window, and the
// newest of each service names its verified signer, so Signed by lists it
// (contracts-33).
func TestStoryRevisionsAreDatedAndSigned(t *testing.T) {
	revs, _, err := storyRevisions()
	if err != nil {
		t.Fatal(err)
	}
	signed := map[string]bool{}
	for _, r := range revs {
		if r.FetchedAt == nil {
			t.Errorf("%s@%s has no read date", r.Bundle.Contract.Service.Name, r.Bundle.Contract.Service.Version)
		}
		if r.Provenance != nil && len(r.Provenance.Signers) > 0 {
			signed[r.Bundle.Contract.Service.Name] = true
		}
	}
	for _, r := range revs {
		if n := r.Bundle.Contract.Service.Name; !signed[n] {
			t.Errorf("%s names no verified signer", n)
		}
	}
}
