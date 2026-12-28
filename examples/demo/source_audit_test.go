package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
)

// TestDemoAuditCarriesEveryState: the demo's Audit log shows each state the
// page draws: an unknown registry, a dangling referrer and each verdict.
func TestDemoAuditCarriesEveryState(t *testing.T) {
	services := auditServices(fleet.NewQuery(demoFleet(t)))
	if len(services) == 0 {
		t.Fatal("the demo fleet declares no services")
	}
	rd, check := demoAudit(time.Now(), services, nil)
	p, err := rd.Read(auditlog.Filter{Limit: auditlog.MaxLimit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Completeness != auditlog.Partial || p.Total < 50 {
		t.Fatalf("completeness %s total %d", p.Completeness, p.Total)
	}
	seen := map[string]bool{}
	for _, e := range p.Events {
		seen[e.Verdict] = true
		if e.Dangling {
			seen["dangling"] = true
		}
	}
	for _, want := range []string{auditlog.VerdictVerified, auditlog.VerdictInvalid, auditlog.VerdictUntrusted, auditlog.VerdictUnsigned, "dangling"} {
		if !seen[want] {
			t.Errorf("no %s event", want)
		}
	}
	e := p.Events[0]
	if present, verdict, err := check(t.Context(), e); !present || verdict != e.Verdict || err != nil {
		t.Fatalf("check = %v %s %v", present, verdict, err)
	}
	if present, _, err := check(t.Context(), auditlog.Event{Registry: "ghcr.io", Repository: "acme/billing", Digest: "sha256:none"}); present || err != nil {
		t.Fatalf("a missing manifest = %v %v", present, err)
	}
	if _, _, err := check(t.Context(), auditlog.Event{Registry: "harbor.labs.acme.io", Repository: "platform/catalogs", Digest: "x"}); err == nil {
		t.Fatal("an unreachable registry is an error, never absent")
	}
}

// TestDemoAuditKeepsEachCatalogObject: every offering and the golden path of
// the demo history keep their own events (one repository each, so one
// object's versions never replace another's).
func TestDemoAuditKeepsEachCatalogObject(t *testing.T) {
	rd, _ := demoAudit(time.Now(), auditServices(fleet.NewQuery(demoFleet(t))), nil)
	for _, o := range []string{"postgresql", "bucket", "queue", "http-service"} {
		p, err := rd.Read(auditlog.Filter{Objects: []string{o}, Limit: auditlog.MaxLimit}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if p.Total < 6 {
			t.Errorf("%s: %d events, want its own history", o, p.Total)
		}
	}
}

// TestDemoAuditHasTheSignedInPersonsDay: each persona the demo signs in as
// did something today, so Home's Done today fold has what it lists.
func TestDemoAuditHasTheSignedInPersonsDay(t *testing.T) {
	now := time.Now()
	rd, _ := demoAudit(now, auditServices(fleet.NewQuery(demoFleet(t))), nil)
	day := now.UTC().Truncate(24 * time.Hour)
	for actor, want := range map[string]int{story.Alice.User: 2, story.PayAgent.User: 1, story.Carol.User: 1} {
		p, err := rd.Read(auditlog.Filter{Actors: []string{actor}, Since: day, Limit: auditlog.MaxLimit}, nil)
		if err != nil || p.Total != want {
			t.Errorf("%d events by %s today (%v), want %d", p.Total, actor, err, want)
		}
	}
}

// TestDemoAuditPublishesFleetVersions: a service publishes the newest of the
// versions the fleet holds for it, so each version the Audit log names opens
// its revision (D-213).
func TestDemoAuditPublishesFleetVersions(t *testing.T) {
	rd, _ := demoAudit(time.Now(), []string{"a", "orders"}, map[string][]string{"orders": {"0.9.0", "1.4.0", "2.0.0"}})
	p, err := rd.Read(auditlog.Filter{Objects: []string{"orders"}, Actions: []string{"published"}, Limit: auditlog.MaxLimit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var tags []string
	for _, e := range p.Events {
		tags = append(tags, e.Tags...)
	}
	slices.Sort(tags)
	if !slices.Equal(tags, []string{"0.9.0", "1.4.0", "2.0.0"}) {
		t.Fatalf("published %v, want the fleet's three versions", tags)
	}
}

// TestDemoAuditRecordsVulnerabilityEvidence: the SBOM, scan and VEX statement
// the demo attaches to its images are Audit log events with their action ids.
func TestDemoAuditRecordsVulnerabilityEvidence(t *testing.T) {
	rd, _ := demoAudit(time.Now(), []string{"orders"}, nil)
	p, err := rd.Read(auditlog.Filter{Actions: []string{"sbomAttached", "scanAttached", "vexAttached"}, Limit: auditlog.MaxLimit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for _, e := range p.Events {
		n[e.Action]++
	}
	if n["sbomAttached"] != 3 || n["scanAttached"] != 3 || n["vexAttached"] != 1 {
		t.Fatalf("evidence events %v, want 3 SBOMs, 3 scans and 1 VEX statement", n)
	}
}

// TestDemoAuditHidesASubjectByItsObject: the evidence recorded today on the
// first object's runtime image is read about that object, while the image,
// which names no object, is not: an entity page's chain draws it as a
// referrer whose subject the filters hide, never as dangling.
func TestDemoAuditHidesASubjectByItsObject(t *testing.T) {
	rd, _ := demoAudit(time.Now(), []string{"orders"}, nil)
	p, err := rd.Read(auditlog.Filter{Objects: []string{"orders"}, Limit: auditlog.MaxLimit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	in := map[string]bool{}
	for _, e := range p.Events {
		in[e.Digest] = true
	}
	n := 0
	for _, e := range p.Events {
		if e.Subject != "" && !in[e.Subject] {
			if e.Dangling {
				t.Errorf("%s reads dangling; its subject exists", e.Digest)
			}
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d referrers about orders whose subject the object filter hides, want 1", n)
	}
}

// TestDemoAuditNamesNoMadeUpVersion: a referrer is filed under the referrers
// tag schema, as a registry without the Referrers API holds it, so no event
// reads object@ref-1.1.0-2 and every event names who wrote it (delivery-26).
func TestDemoAuditNamesNoMadeUpVersion(t *testing.T) {
	rd, _ := demoAudit(time.Now(), auditServices(fleet.NewQuery(demoFleet(t))), nil)
	p, err := rd.Read(auditlog.Filter{Limit: auditlog.MaxLimit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range p.Events {
		for _, tag := range e.Tags {
			if strings.HasPrefix(tag, "ref-") || strings.HasPrefix(tag, "sha256-") {
				t.Errorf("%s@%s: a tag no registry would show", e.Object, tag)
			}
		}
		if e.Actor == "" || e.Action == "" {
			t.Errorf("%s %s: an event with no actor or action", e.Repository, e.Digest)
		}
	}
}

// TestDemoAuditRevisionsInDateOrder: every object's later revision is published
// after its earlier one, so a revision timeline reads in date order
// (catalog-11).
func TestDemoAuditRevisionsInDateOrder(t *testing.T) {
	rd, _ := demoAudit(time.Now(), []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"}, nil)
	p, err := rd.Read(auditlog.Filter{Actions: []string{"published"}, Limit: auditlog.MaxLimit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	at := map[string]time.Time{}
	for _, e := range p.Events {
		for _, v := range e.Tags {
			at[e.Registry+"/"+e.Repository+"@"+v] = e.Time
		}
	}
	checked := 0
	for k, tm := range at {
		var r int
		repo, ver, _ := strings.Cut(k, "@")
		if _, err := fmt.Sscanf(ver, "1.%d.0", &r); err != nil || r == 0 {
			continue
		}
		prev, ok := at[fmt.Sprintf("%s@1.%d.0", repo, r-1)]
		if !ok {
			continue
		}
		checked++
		if !prev.Before(tm) {
			t.Errorf("%s published %s, not after 1.%d.0 at %s", k, tm, r-1, prev)
		}
	}
	if checked == 0 {
		t.Fatal("no revision pair checked")
	}
}

// TestDemoAuditNamesTheEnvironmentOfEachStageDecision: an environment's Audit
// log counts the Stage decisions about it, approvals into test and promotions
// into production and today's decisions (D-195).
func TestDemoAuditNamesTheEnvironmentOfEachStageDecision(t *testing.T) {
	rd, _ := demoAudit(time.Now(), []string{"orders"}, nil)
	for env, action := range map[string]string{story.Test: "approved", story.Prod: "promoted"} {
		p, err := rd.Read(auditlog.Filter{Environments: []string{env}, Limit: auditlog.MaxLimit}, nil)
		if err != nil || !slices.ContainsFunc(p.Facets.Actions, func(c auditlog.Count) bool { return c.Value == action }) {
			t.Errorf("events about %s = %d (%v), actions %+v, want %s", env, p.Total, err, p.Facets.Actions, action)
		}
	}
}

// TestDemoAuditTimesHoldAcrossReloads: a reload a few minutes later reads
// the same event times (cold test 2, C9): the seed anchors to the start of
// the day and of the hour, never to the second the demo loaded.
func TestDemoAuditTimesHoldAcrossReloads(t *testing.T) {
	h := time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	times := func(now time.Time) []string {
		rd, _ := demoAudit(now, []string{"a", "orders"}, nil)
		p, err := rd.Read(auditlog.Filter{Limit: auditlog.MaxLimit}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range p.Events {
			out = append(out, e.Digest+" "+e.Time.UTC().Format(time.RFC3339))
		}
		return out
	}
	if a, b := times(h.Add(time.Minute)), times(h.Add(12*time.Minute)); !slices.Equal(a, b) {
		t.Errorf("event times moved between two loads in the same hour (%d events)", len(a))
	}
}

// TestDemoAuditServicesHaveAServicePage: an event about one of the demo
// history's services links to #/services/<name>, which the page resolves by
// that name among the services, so each one is listed there (a starter
// adapter, a canonical record, and an outside system's contract list as their own kind and are not).
func TestDemoAuditServicesHaveAServicePage(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	for _, s := range auditServices(q) {
		if s == "" {
			continue
		}
		res, err := q.Entities(fleet.EntityFilter{Name: s, Kinds: []fleet.EntityKind{fleet.KindService}})
		if err != nil || !slices.ContainsFunc(res.Entities, func(e fleet.EntityRef) bool { return e.Label == s }) {
			t.Errorf("%s: no service page (%v)", s, err)
		}
	}
}

// TestDemoAuditAgreesWithRunRecords (round 3 W10, RC33; R11-02, RC13): every
// promotion the run records hold is in the Audit log in its environment; each
// one whose record waited on a person has that person's approval as its
// subject and no other has one, so the approvals in prod are the prod waits
// Metrics count; the newest prod promotion is the run records'.
func TestDemoAuditAgreesWithRunRecords(t *testing.T) {
	now := time.Now()
	read, err := demoStats(now, nil)
	if err != nil {
		t.Fatal(err)
	}
	set, err := read(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	a := newDemoAudit(now, auditServices(fleet.NewQuery(demoFleet(t))), nil)
	var recs []runrecord.Record
	for _, e := range set.Entries {
		recs = append(recs, e.Record)
	}
	newest := newestProdPromotion(recs)
	if newest.IsZero() {
		t.Fatal("the run records hold no prod promotion")
	}
	if err := a.promotions(recs, []string{story.Alice.User}, nil); err != nil {
		t.Fatal(err)
	}
	p, err := a.reader.Read(auditlog.Filter{Actions: []string{"promoted", "approved"}, Environments: []string{story.Prod}, Limit: auditlog.MaxLimit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	latest := latestApprovedPromotion(t, p.Events)
	waits, approvals := prodWaits(recs), runApprovals(p.Events)
	if waits == 0 || approvals != waits {
		t.Errorf("prod holds %d approvals and the run records %d promotes that waited on a person: one per wait", approvals, waits)
	}
	if !latest.Equal(newest.UTC().Truncate(time.Second)) {
		t.Fatalf("newest prod promotion in the Audit log %s, in the run records %s", latest, newest)
	}
	assertProdIsSearchable(t, a)
}

// prodWaits is how many prod promote operations in recs waited on a person.
func prodWaits(recs []runrecord.Record) int {
	n := 0
	for _, r := range recs {
		if r.Kind == runrecord.KindOperation && r.Type == "promote" && r.Environment == story.Prod && r.HeldFor != "" {
			n++
		}
	}
	return n
}

// runApprovals is how many approvals among events a run record's wait wrote (a run- tag).
func runApprovals(events []auditlog.Event) int {
	n := 0
	for _, e := range events {
		if e.Action == "approved" && slices.ContainsFunc(e.Tags, func(t string) bool { return strings.HasPrefix(t, "run-") }) {
			n++
		}
	}
	return n
}

// newestProdPromotion is the time of the newest prod promote operation in recs.
func newestProdPromotion(recs []runrecord.Record) time.Time {
	var newest time.Time
	for _, r := range recs {
		if r.Kind == runrecord.KindOperation && r.Type == "promote" && r.Environment == story.Prod && r.RecordedAt.After(newest) {
			newest = r.RecordedAt
		}
	}
	return newest
}

// latestApprovedPromotion fails unless every promoter promotion that names a
// subject names an approval among events, and returns the newest promotion
// time.
func latestApprovedPromotion(t *testing.T, events []auditlog.Event) time.Time {
	t.Helper()
	approvals := map[string]bool{}
	for _, e := range events {
		if e.Action == "approved" {
			approvals[e.Digest] = true
		}
	}
	var latest time.Time
	for _, e := range events {
		if e.Action != "promoted" || e.Actor != "pacto-promoter" {
			continue
		}
		if e.Subject != "" && (!approvals[e.Subject] || e.Dangling) {
			t.Fatalf("promotion %s names no approval in prod", e.Digest)
		}
		if e.Time.After(latest) {
			latest = e.Time
		}
	}
	return latest
}

// assertProdIsSearchable: Where is built from the events, and a search for an
// environment finds the events about it.
func assertProdIsSearchable(t *testing.T, a *demoAuditStore) {
	t.Helper()
	all, err := a.reader.Read(auditlog.Filter{Limit: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(all.Facets.Environments, func(c auditlog.Count) bool { return c.Value == story.Prod && c.Count > 0 }) {
		t.Fatalf("Where offers %v, no prod", all.Facets.Environments)
	}
	found, err := a.reader.Read(auditlog.Filter{Match: story.Prod, Limit: auditlog.MaxLimit}, nil)
	if err != nil || found.Total == 0 {
		t.Fatalf("a search for %s finds %d events (%v)", story.Prod, found.Total, err)
	}
}

// R4-18 (RC33): an operation record names its exact object: a restore of one data box is about <service>/<box>, so it
// shows on that box's page alone; every other operation is about the service
func TestOperationRecordNamesItsExactObject(t *testing.T) {
	o := &delivery.OperationObject{}
	if got := auditObjectOf(o, "subscriptions"); got != "subscriptions" {
		t.Fatalf("a restart is about %q", got)
	}
	o.Spec.Params.Restore = &delivery.RestoreParams{Configuration: "subscriptions-db"}
	if got := auditObjectOf(o, "subscriptions"); got != "subscriptions/subscriptions-db" {
		t.Fatalf("a restore is about %q", got)
	}
}

// TestDemoPromotionNamesItsVersion (R17-24, RC33): a promotion record names the version it moved to, resolved from its
// run's digest through the fleet's version/digest map, so History reads the version, never a run number.
func TestDemoPromotionNamesItsVersion(t *testing.T) {
	now := time.Now()
	read, err := demoStats(now, nil)
	if err != nil {
		t.Fatal(err)
	}
	set, err := read(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(demoFleet(t))
	a := newDemoAudit(now, auditServices(q), nil)
	var recs []runrecord.Record
	versions := map[string]string{}
	for _, e := range set.Entries {
		recs = append(recs, e.Record)
		if e.Record.Contract != "" {
			versions[e.Record.Contract] = "1.2.3"
		}
	}
	if err := a.promotions(recs, []string{story.Alice.User}, versions); err != nil {
		t.Fatal(err)
	}
	p, err := a.reader.Read(auditlog.Filter{Actions: []string{"promoted"}, Limit: auditlog.MaxLimit}, nil)
	if err != nil || len(p.Events) == 0 {
		t.Fatalf("%d %v", len(p.Events), err)
	}
	named := 0
	for _, e := range p.Events {
		if e.Version == "1.2.3" {
			named++
		}
	}
	if named == 0 {
		t.Fatalf("no promotion names its version: %+v", p.Events[0])
	}
	if got := auditDigestVersions(q); len(got) == 0 {
		t.Error("the fleet's version/digest map is empty")
	}
}
