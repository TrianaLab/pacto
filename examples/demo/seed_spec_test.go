package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// The seed spec (#600 M16): the facts the redesigned dashboard's journeys
// start from, each asserted against the demo world itself.
//
//   - ladder main is test then prod, the default; staging is an environment
//     on another ladder, so J2 can add it to main with "Use it here"
//   - payments-service 2.2.0 waits at prod for a person of team
//     payments-leads, and alice may answer (J1)
//   - chargebacks-service 1.3.0 waits at prod on readiness 50 of 80
//   - one payments-team service uses no PostgreSQL (J3 requests one)
//   - no environment shares a name with a cluster, and no cluster is called
//     production
func TestSeedSpec(t *testing.T) {
	t.Run("main is test then prod and staging is on another ladder", seedLadders)
	t.Run("payments-service 2.2.0 waits at prod for payments-leads", seedPaymentsWaits)
	t.Run("chargebacks-service 1.3.0 waits at prod on readiness 50 of 80", seedChargebacksWaits)
	t.Run("a payments-team service uses no PostgreSQL", seedServiceWithoutPostgres)
	t.Run("no environment shares a name with a cluster", seedDistinctNames)
}

func seedLadders(t *testing.T) {
	m := demoPlatformMapFacts()
	main, staging := -1, ""
	for i, l := range m.Ladders {
		if l.Name == "main" {
			main = i
		} else if slices.Contains(l.Path, "staging") {
			staging = l.Name
		}
	}
	if main < 0 || !slices.Equal(m.Ladders[main].Path, []string{story.Test, story.Prod}) {
		t.Fatalf("ladders %+v: want main = [test prod]", m.Ladders)
	}
	if !slices.ContainsFunc(m.Assignments, func(a block.MapAssignment) bool { return a.Ladder == "main" && a.Default }) {
		t.Errorf("assignments %+v: main is not the default", m.Assignments)
	}
	if staging == "" {
		t.Errorf("no ladder other than main climbs staging: %+v", m.Ladders)
	}
	// every payments-team service follows main, so J2's staging reaches them
	if i := slices.IndexFunc(m.Assignments, func(a block.MapAssignment) bool { return a.Team == "payments" || a.Domain == "payments" }); i >= 0 {
		t.Errorf("assignment %+v moves team payments off main", m.Assignments[i])
	}
}

func seedPaymentsWaits(t *testing.T) {
	src, _ := demoNarrativeFleet(t)
	d, h := demoServer(t)
	d.flagship(src, time.Now())
	if err := d.SetPersona(story.Alice.Name, true); err != nil {
		t.Fatal(err)
	}
	for _, it := range inbox(t, h) {
		if it.Stage == "payments-service" && it.Namespace == story.Prod {
			if it.Type != delivery.TypePromote || it.ToVersion != "2.2.0" || it.FromVersion != "2.1.3" || !slices.Equal(it.Owners, []string{"payments-leads"}) {
				t.Fatalf("payments-service in prod waits for %+v", it)
			}
			if !slices.Contains(story.Alice.Groups, story.Policy.TeamGroupPrefix+"payments-leads") {
				t.Errorf("alice (%v) cannot answer for payments-leads", story.Alice.Groups)
			}
			return
		}
	}
	t.Fatal("nothing waits at prod for payments-service")
}

func seedChargebacksWaits(t *testing.T) {
	const svc = "chargebacks-service"
	d, h := demoServer(t)
	w := d.orgDelivery(time.Now())
	if err := d.SetPersona(story.Alice.Name, true); err != nil {
		t.Fatal(err)
	}
	s, _ := orgByName(svc)
	if v := orgVersionOf(svc, d.stage(story.Test, svc).Status.Pointer); v != "1.3.0" {
		t.Fatalf("test runs %s, want 1.3.0", v)
	}
	if v := orgVersionOf(svc, d.stage(story.Prod, svc).Status.Pointer); v == "1.3.0" || v == "" {
		t.Fatalf("prod runs %q, want the version before 1.3.0", v)
	}
	// what waits at prod is the version test verified and offers: 1.3.0, never an older one
	d.mu.Lock()
	cand := d.view(d.stage(story.Prod, svc)).Status.Candidate
	d.mu.Unlock()
	if v := orgVersionOf(svc, cand); v != "1.3.0" {
		t.Fatalf("prod's candidate is %q, want 1.3.0", v)
	}
	b, _, err := s.Bundle("1.3.0", "", demoNow())
	if err != nil {
		t.Fatal(err)
	}
	v := delivery.ReadinessVerdict(b.Contract, demoNow())
	if v.Result != delivery.Fail || v.Citation["score"] != "50" || v.Citation["minScore"] != "80" {
		t.Fatalf("readiness verdict %+v, want 50 of 80 failing", v)
	}
	// it waits on the gate, never on a person, and the promoter does not move it
	for _, it := range inbox(t, h) {
		if it.Stage == svc {
			t.Errorf("%s waits for a person: %+v", svc, it)
		}
	}
	seedStaysOutOfProd(t, d, w, svc)
}

// seedStaysOutOfProd: the live promoter never admits svc into prod.
func seedStaysOutOfProd(t *testing.T, d *demoDelivery, w *orgWorld, svc string) {
	t.Helper()
	for range 3 * len(orgDelivered) {
		w.tick(time.Now())
	}
	for _, o := range d.ops {
		if o.Spec.Stage == svc && o.Metadata.Namespace == story.Prod && o.Status.Phase != delivery.PhaseConcluded {
			t.Fatalf("the promoter moves %s into prod past its readiness: %s %s", svc, o.Metadata.Name, o.Status.Phase)
		}
	}
}

func seedServiceWithoutPostgres(t *testing.T) {
	for _, s := range orgServices() {
		if s.Team != "payments" {
			continue
		}
		b, _, err := s.Bundle(s.Version(0), "", demoNow())
		if err != nil {
			t.Fatal(err)
		}
		uses := false
		for _, dep := range b.Contract.Dependencies {
			uses = uses || strings.Contains(dep.Ref, "postgresql")
		}
		for _, c := range b.Contract.Configurations {
			uses = uses || strings.Contains(c.Ref, "postgresql")
		}
		if !uses {
			return
		}
	}
	t.Fatal("every payments-team service uses PostgreSQL")
}

func seedDistinctNames(t *testing.T) {
	src, snap := demoNarrativeFleet(t)
	envs := map[string]string{}
	for _, e := range demoPlatformMapFacts().Environments {
		envs[e.Name] = "the platform map"
	}
	for _, tr := range snap.Targets {
		if tr.Environment != "" {
			envs[tr.Environment] = "target " + string(tr.Key)
		}
	}
	d, _ := demoServer(t)
	d.orgDelivery(time.Now())
	d.flagship(src, time.Now())
	for _, s := range d.stages {
		envs[s.Metadata.Namespace] = "Stage " + s.Metadata.Name
	}
	for k, r := range snap.Revisions {
		if r.Contract == nil {
			continue
		}
		for _, e := range r.Contract.Environments {
			envs[e.Name] = "contract " + string(k)
		}
	}
	for _, c := range snap.Clusters {
		if c.Name == "production" {
			t.Errorf("cluster %s is called production", c.ID)
		}
		if from, ok := envs[c.Name]; ok {
			t.Errorf("cluster %s (%s) shares its name with an environment of %s", c.Name, c.ID, from)
		}
	}
}
