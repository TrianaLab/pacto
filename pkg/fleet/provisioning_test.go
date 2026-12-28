package fleet

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
)

const acme = "ghcr.io/acme"

// pgRef pins the postgresql provider revision a consumer references.
func pgRef(name string) string {
	return "oci://" + acme + "/" + name + "@" + testDigest(acme, name, "16.1.0")
}

// provider is a postgresql offering provider with one configuration.
func provider(name string) RawRevision {
	c := svc24(name, "16.1.0", "postgresql")
	c.Configurations = []contract.Configuration{{Name: "db", Schema: "s.json"}}
	return ociRev(acme, c, nil)
}

// consumer is a revision of name that references providerName's configuration
// as db and depends on postgresql.
func consumer(name, version, providerName string) RawRevision {
	c := svc24(name, version, "")
	c.Configurations = []contract.Configuration{{Name: "db", Ref: pgRef(providerName)}}
	c.Dependencies = []contract.Dependency{{Name: "postgresql", Ref: "oci://" + acme + "/postgresql", Required: true, Compatibility: "^16.0.0"}}
	return ociRev(acme, c, nil)
}

// report is a fresh, signed Ready report for orders 1.3.0's db in production.
func report(mods ...func(*RawProvisioning)) RawProvisioning {
	at := fixedNow().Add(-time.Hour)
	r := RawProvisioning{
		Service: "orders", Domain: acme, Digest: testDigest(acme, "orders", "1.3.0"), Kind: "configuration", Name: "db",
		Environment: "production", Provider: "aws", ExternalRef: "orders-db", Phase: "Ready", Outcome: "Observed",
		Producer: "adapter", ProducerKeyID: "k1", ObservedAt: at, AcceptedAt: &at, Verified: true,
	}
	for _, m := range mods {
		m(&r)
	}
	return r
}

func provisioningSnap(t *testing.T, window time.Duration, base *Collection, reports ...[]RawProvisioning) *FleetSnapshot {
	t.Helper()
	sources := []Source{NewMemorySource("oci", "oci", base)}
	for i, recs := range reports {
		sources = append(sources, NewMemorySource(fmt.Sprintf("evidence-%d", i), "evidence-http", &Collection{Provisioning: recs}))
	}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow, FreshnessWindow: window}, sources...)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func ordersFleet() *Collection {
	return &Collection{Revisions: []RawRevision{provider("postgresql"), consumer("orders", "1.2.0", "postgresql"), consumer("orders", "1.3.0", "postgresql")}}
}

// use is the offering use of consumer by via on the postgresql offering, and
// the detail's meta limitations.
func use(t *testing.T, q *Query, consumer, providerName, via string) (OfferingUse, []Limitation) {
	t.Helper()
	d, err := q.EntityDetail(KindOffering, "postgresql")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range d.Offering.Consumers.Items {
		if u.Consumer.Label == consumer && u.Provider.Label == providerName && u.Via == via {
			return u, d.Meta.Limitations
		}
	}
	t.Fatalf("no %s use of %s by %s in %+v", via, providerName, consumer, d.Offering.Consumers.Items)
	return OfferingUse{}, nil
}

// statusLine is the part of a status the table compares.
func statusLine(s ProvisioningStatus) string {
	rev := ""
	if s.Revision != nil {
		rev = s.Revision.Version
	}
	return fmt.Sprintf("%s %s reported=%s stale=%v conflict=%v verified=%v source=%s/%s rev=%s reason=%s",
		s.Environment, s.Phase, s.ReportedPhase, s.Stale, s.Conflict, s.Verified, s.Source, s.SourceKind, rev, s.Reason)
}

func TestOfferingUseProvisioning(t *testing.T) {
	stale := fixedNow().Add(-25 * time.Hour)
	old := fixedNow().Add(-2 * time.Hour)
	const (
		ready   = "production Ready reported=Ready stale=false conflict=[] verified=true source=evidence-0/evidence-http rev=1.3.0 reason="
		none    = " Unknown reported= stale=false conflict=[] verified=false source=/ rev= reason=no provider has reported provisioning for this use"
		stale13 = "production Unknown reported=Ready stale=true conflict=[] verified=true source=evidence-0/evidence-http rev=1.3.0 reason=the last report is older than the provisioning window"
		clash   = "production Unknown reported= stale=false conflict=[Failed Ready] verified=false source=/ rev= reason=the providers that report on this use disagree"
	)
	cases := []struct {
		name      string
		window    time.Duration
		reports   [][]RawProvisioning
		via       string
		want      []string
		conflicts int
	}{
		{name: "no report", want: []string{none}},
		{name: "fresh Ready", reports: [][]RawProvisioning{{report()}}, want: []string{ready}},
		{name: "stale Ready", window: 2 * time.Hour, reports: [][]RawProvisioning{{report(func(r *RawProvisioning) { r.ObservedAt, r.AcceptedAt = old.Add(-time.Hour), &old })}},
			want: []string{stale13}},
		{name: "window 0 defaults to a day", reports: [][]RawProvisioning{{report(func(r *RawProvisioning) { r.ObservedAt, r.AcceptedAt = stale, &stale })}}, want: []string{stale13}},
		{name: "outcome Insufficient", reports: [][]RawProvisioning{{report(func(r *RawProvisioning) {
			r.Outcome, r.Phase, r.Provider, r.ExternalRef, r.Environment = "Insufficient", "", "", "", ""
		})}}, want: []string{" Unknown reported= stale=false conflict=[] verified=true source=evidence-0/evidence-http rev=1.3.0 reason=the provider reported insufficient"}},
		{name: "a newer non-Observed report keeps its environment", reports: [][]RawProvisioning{{
			report(func(r *RawProvisioning) { r.ObservedAt, r.AcceptedAt = old, &old }),
			report(func(r *RawProvisioning) { r.Outcome, r.Phase, r.Provider, r.ExternalRef = "Failed", "", "", "" }),
		}}, want: []string{"production Unknown reported= stale=false conflict=[] verified=true source=evidence-0/evidence-http rev=1.3.0 reason=the provider reported failed"}},
		{name: "two sources disagree", reports: [][]RawProvisioning{{report()}, {report(func(r *RawProvisioning) { r.Phase = "Failed" })}}, want: []string{clash}, conflicts: 1},
		{name: "two producers in one source disagree", reports: [][]RawProvisioning{{report(), report(func(r *RawProvisioning) { r.Phase, r.Producer = "Failed", "other" })}},
			want: []string{clash}, conflicts: 1},
		{name: "one producer's newest report wins", reports: [][]RawProvisioning{{report(func(r *RawProvisioning) { r.Phase, r.ObservedAt, r.AcceptedAt = "Provisioning", old, &old }), report()}},
			want: []string{ready}},
		{name: "agreeing reporters: the newest speaks", reports: [][]RawProvisioning{
			{report(func(r *RawProvisioning) { r.ObservedAt, r.AcceptedAt, r.Verified = old, nil, false })},
			{report(func(r *RawProvisioning) { r.ObservedAt, r.AcceptedAt = old.Add(-time.Hour), &old })},
			{report()},
		}, want: []string{strings.Replace(ready, "evidence-0", "evidence-2", 1)}},
		{name: "two environments", reports: [][]RawProvisioning{{report(), report(func(r *RawProvisioning) { r.Environment, r.Phase = "staging", "Provisioning" })}},
			want: []string{ready, "staging Provisioning reported=Provisioning stale=false conflict=[] verified=true source=evidence-0/evidence-http rev=1.3.0 reason="}},
		{name: "dependency form", via: RelationshipDependency, reports: [][]RawProvisioning{{report(func(r *RawProvisioning) { r.Kind, r.Name = "dependency", "postgresql" })}},
			want: []string{ready}},
		{name: "the dependency use ignores a configuration report", via: RelationshipDependency, reports: [][]RawProvisioning{{report()}}, want: []string{none}},
		{name: "a report for another name never matches", reports: [][]RawProvisioning{{report(func(r *RawProvisioning) { r.Kind, r.Name = "dependency", "postgresql" })}},
			want: []string{none}},
		{name: "report for an older consumer revision", reports: [][]RawProvisioning{{report(func(r *RawProvisioning) { r.Digest = testDigest(acme, "orders", "1.2.0") })}},
			want: []string{"production Unknown reported=Ready stale=false conflict=[] verified=true source=evidence-0/evidence-http rev=1.2.0 reason=last report is for 1.2.0; 1.3.0 has no report yet"}},
		{name: "file-sourced report is unverified", reports: [][]RawProvisioning{{report(func(r *RawProvisioning) { r.AcceptedAt, r.Verified = nil, false })}},
			want: []string{"production Ready reported=Ready stale=false conflict=[] verified=false source=evidence-0/evidence-http (unsigned) rev=1.3.0 reason="}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u, lims := use(t, NewQuery(provisioningSnap(t, tc.window, ordersFleet(), tc.reports...)), "orders", "postgresql", cmp.Or(tc.via, RelationshipConfigRef))
			var got []string
			for _, s := range u.Provisioning {
				got = append(got, statusLine(s))
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("statuses:\n got %q\nwant %q", got, tc.want)
			}
			if n := countLimitations(lims, LimitationProvisioningConflict); n != tc.conflicts {
				t.Errorf("%d conflicts in %+v", n, lims)
			}
		})
	}
}

func countLimitations(ls []Limitation, code string) int {
	n := 0
	for _, l := range ls {
		if l.Code == code {
			n++
		}
	}
	return n
}

// A consumer that switched provider under the same configuration name never
// shows the old provider's Ready on the new provider's row.
func TestOfferingUseProvisioning_ProviderSwitch(t *testing.T) {
	base := &Collection{Revisions: []RawRevision{provider("postgresql"), provider("aurora"),
		consumer("orders", "1.2.0", "postgresql"), consumer("orders", "1.3.0", "aurora")}}
	q := NewQuery(provisioningSnap(t, 0, base, []RawProvisioning{report(func(r *RawProvisioning) { r.Digest = testDigest(acme, "orders", "1.2.0") })}))
	if u, _ := use(t, q, "orders", "aurora", RelationshipConfigRef); u.Provisioning[0].Phase != StatusUnknown || u.Provisioning[0].Source != "" {
		t.Errorf("aurora status = %+v", u.Provisioning)
	}
	if u, _ := use(t, q, "orders", "postgresql", RelationshipConfigRef); u.Provisioning[0].Phase != "Ready" {
		t.Errorf("postgresql status = %+v", u.Provisioning)
	}
}

// A policy reference provisions nothing, and a service's consumed offerings
// carry the same statuses and conflicts as the offering page.
func TestOfferingUseProvisioning_PolicyAndServiceDetail(t *testing.T) {
	p := svc24("postgresql", "16.1.0", "postgresql")
	p.Policies = []contract.Policy{{Name: "p", Schema: "p.json"}}
	c := svc24("orders", "1.3.0", "")
	c.Policies = []contract.Policy{{Name: "guard", Ref: pgRef("postgresql")}}
	c.Dependencies = []contract.Dependency{{Name: "postgresql", Ref: "oci://" + acme + "/postgresql", Required: true}}
	base := &Collection{Revisions: []RawRevision{ociRev(acme, p, nil), ociRev(acme, c, nil)}}
	dep := func(r *RawProvisioning) { r.Kind, r.Name = "dependency", "postgresql" }
	q := NewQuery(provisioningSnap(t, 0, base, []RawProvisioning{report(dep)}, []RawProvisioning{report(dep, func(r *RawProvisioning) { r.Phase = "Failed" })}))
	if u, _ := use(t, q, "orders", "postgresql", RelationshipPolicyRef); u.Provisioning != nil {
		t.Errorf("policy status = %+v", u.Provisioning)
	}
	d, err := q.EntityDetail(KindService, string(NewServiceKeyDomain(acme, "orders")))
	if err != nil {
		t.Fatal(err)
	}
	var dependency *OfferingUse
	for i, u := range d.Service.ConsumedOfferings.Items {
		if u.Via == RelationshipDependency {
			dependency = &d.Service.ConsumedOfferings.Items[i]
		}
	}
	if dependency == nil || dependency.Provisioning[0].Conflict == nil || countLimitations(d.Meta.Limitations, LimitationProvisioningConflict) != 1 {
		t.Errorf("service detail = %+v, meta %+v", d.Service.ConsumedOfferings.Items, d.Meta.Limitations)
	}
}

func TestOfferingUseProvisioningRestricted(t *testing.T) {
	billing := func(r *RawProvisioning) {
		r.Service, r.Digest, r.ExternalRef, r.Producer = "billing", testDigest(acme, "billing", "1.0.0"), "billing-db-secret-ref", "billing-adapter"
	}
	base := ordersFleet()
	base.Revisions = append(base.Revisions, consumer("billing", "1.0.0", "postgresql"))
	base.Targets = []RawTarget{
		{Scope: "open", Kind: SourceKindKubernetes, Name: "orders", Service: "orders", Domain: acme, Digest: testDigest(acme, "orders", "1.3.0")},
		{Scope: "secret", Kind: SourceKindKubernetes, Name: "billing", Service: "billing", Domain: acme, Digest: testDigest(acme, "billing", "1.0.0")},
	}
	snap := provisioningSnap(t, 0, base, []RawProvisioning{report(), report(billing)}, []RawProvisioning{report(billing, func(r *RawProvisioning) { r.Phase = "Failed" })})
	q := NewQuery(snap)
	if _, lims := use(t, q, "billing", "postgresql", RelationshipConfigRef); countLimitations(lims, LimitationProvisioningConflict) != 1 {
		t.Fatalf("the unrestricted view raises the billing conflict: %+v", lims)
	}
	// A report about a service the snapshot does not hold is dropped by Restrict too.
	snap.Provisioning = append(snap.Provisioning, ProvisioningRecord{ServiceKey: NewServiceKeyDomain(acme, "ghost"), Service: "ghost", Producer: "ghost-adapter", ExternalRef: "ghost-ref"})
	r := q.Restrict(anyCluster(func(ns string) bool { return ns != "secret" }), anyClusterKind(nil))
	d, err := r.EntityDetail(KindOffering, "postgresql")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range d.Offering.Consumers.Items {
		if u.Consumer.Label == "billing" {
			t.Errorf("hidden consumer use %+v", u)
		}
	}
	if countLimitations(d.Meta.Limitations, LimitationProvisioningConflict) != 0 {
		t.Errorf("restricted conflicts %+v", d.Meta.Limitations)
	}
	if u, _ := use(t, r, "orders", "postgresql", RelationshipConfigRef); u.Provisioning[0].Phase != "Ready" {
		t.Errorf("orders status = %+v", u.Provisioning)
	}
	data, err := json.Marshal(r.SnapshotForSerialization())
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"billing-db-secret-ref", "billing-adapter", "ghost", testDigest(acme, "billing", "1.0.0")} {
		if strings.Contains(string(data), leak) {
			t.Errorf("restricted snapshot leaks %q", leak)
		}
	}
}

// Restrict drops an orphaned report even when nothing else is hidden.
func TestRestrict_OrphanedProvisioningDropped(t *testing.T) {
	snap := provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report()})
	snap.Provisioning = append(snap.Provisioning, ProvisioningRecord{ServiceKey: "ghost", Service: "ghost"})
	r := NewQuery(snap).Restrict(anyCluster(func(string) bool { return true }), anyClusterKind(nil))
	if got := r.SnapshotForSerialization().Provisioning; len(got) != 1 || got[0].Service != "orders" {
		t.Errorf("provisioning = %+v", got)
	}
}

// A restricted view reports only the truncated reports about the consumers it
// shows, never the fleet-wide count.
func TestProvisioningTruncatedRestricted(t *testing.T) {
	base := ordersFleet()
	base.Revisions = append(base.Revisions, consumer("billing", "1.0.0", "postgresql"))
	base.Targets = []RawTarget{
		{Scope: "open", Kind: SourceKindKubernetes, Name: "orders", Service: "orders", Domain: acme, Digest: testDigest(acme, "orders", "1.3.0")},
		{Scope: "secret", Kind: SourceKindKubernetes, Name: "billing", Service: "billing", Domain: acme, Digest: testDigest(acme, "billing", "1.0.0")},
	}
	build := func(ordersAge time.Duration) *Query {
		recs := make([]RawProvisioning, 0, MaxProvisioningRecords+2)
		for i := range MaxProvisioningRecords {
			at := fixedNow().Add(-time.Duration(i+1) * time.Millisecond)
			recs = append(recs, report(func(r *RawProvisioning) {
				r.Service, r.Digest, r.ObservedAt, r.AcceptedAt = "billing", testDigest(acme, "billing", "1.0.0"), at, &at
			}))
		}
		for i := range 2 {
			at := fixedNow().Add(-ordersAge - time.Duration(i)*time.Millisecond)
			recs = append(recs, report(func(r *RawProvisioning) { r.ObservedAt, r.AcceptedAt = at, &at }))
		}
		return NewQuery(provisioningSnap(t, 0, base, recs))
	}
	truncated := func(q *Query) []string {
		var msgs []string
		for _, l := range q.snap.Limitations {
			if l.Code == LimitationProvisioningTruncated {
				msgs = append(msgs, l.Message)
			}
		}
		return msgs
	}
	open := func(ns string) bool { return ns != "secret" }

	q := build(time.Hour) // orders' reports are the oldest: both dropped
	if got := truncated(q); len(got) != 1 || !strings.HasPrefix(got[0], "10002 provisioning reports exceed") {
		t.Errorf("unrestricted = %q", got)
	}
	if got := truncated(q.Restrict(anyCluster(open), anyClusterKind(nil))); len(got) != 1 || !strings.HasPrefix(got[0], "2 provisioning reports about the services you can see") {
		t.Errorf("restricted = %q", got)
	}
	q = build(0) // orders' reports are the newest: only billing's dropped
	if got := truncated(q.Restrict(anyCluster(open), anyClusterKind(nil))); len(got) != 0 {
		t.Errorf("restricted view with none of its reports dropped = %q", got)
	}
}

// Two entries that reference one provider each keep their own status, so one
// entry's Ready never hides another's Failed or missing report.
func TestOfferingUseProvisioning_EntriesKeptApart(t *testing.T) {
	c := svc24("orders", "1.3.0", "")
	c.Configurations = []contract.Configuration{{Name: "primary", Ref: pgRef("postgresql")}, {Name: "replica", Ref: pgRef("postgresql")}}
	base := &Collection{Revisions: []RawRevision{provider("postgresql"), ociRev(acme, c, nil)}}
	old := fixedNow().Add(-2 * time.Hour)
	primaryFailed := report(func(r *RawProvisioning) { r.Name, r.Phase, r.ObservedAt, r.AcceptedAt = "primary", "Failed", old, &old })
	replicaReady := report(func(r *RawProvisioning) { r.Name = "replica" })
	line := func(s ProvisioningStatus) string { return s.Environment + "/" + s.Entry + " " + s.Phase }
	for _, tc := range []struct {
		name    string
		reports []RawProvisioning
		want    []string
	}{
		{"one entry failed", []RawProvisioning{primaryFailed, replicaReady}, []string{"production/primary Failed", "production/replica Ready"}},
		{"one entry unreported", []RawProvisioning{replicaReady}, []string{"/primary Unknown", "production/replica Ready"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, lims := use(t, NewQuery(provisioningSnap(t, 0, base, tc.reports)), "orders", "postgresql", RelationshipConfigRef)
			var got []string
			for _, s := range u.Provisioning {
				got = append(got, line(s))
			}
			if !slices.Equal(got, tc.want) || countLimitations(lims, LimitationProvisioningConflict) != 0 {
				t.Errorf("statuses = %q, want %q (limitations %+v)", got, tc.want, lims)
			}
		})
	}
}

// Every environment the current consumer revision declares has a status, so
// one reported environment never reads as the use's whole state.
func TestOfferingUseProvisioning_EveryDeclaredEnvironment(t *testing.T) {
	base := ordersFleet()
	cur := consumer("orders", "1.3.0", "postgresql")
	cur.Bundle.Contract.Environments = []contract.Environment{{Name: "dev", File: "dev.yaml"}, {Name: "staging", File: "staging.yaml"}, {Name: "production", File: "production.yaml"}}
	base.Revisions[2] = cur
	u, _ := use(t, NewQuery(provisioningSnap(t, 0, base, []RawProvisioning{report()})), "orders", "postgresql", RelationshipConfigRef)
	var got []string
	for _, s := range u.Provisioning {
		got = append(got, s.Environment+" "+s.Phase+" "+s.Reason)
	}
	want := []string{"dev Unknown " + noProvisioningReport, "production Ready ", "staging Unknown " + noProvisioningReport}
	if !slices.Equal(got, want) {
		t.Errorf("statuses = %q, want %q", got, want)
	}
}

// Only current reports disagree: a stale report or one about an older consumer
// revision never raises a conflict against a current one.
func TestOfferingUseProvisioning_OnlyCurrentReportsConflict(t *testing.T) {
	month := fixedNow().Add(-30 * 24 * time.Hour)
	failed := report(func(r *RawProvisioning) { r.Phase = "Failed" })
	for _, tc := range []struct {
		name string
		old  RawProvisioning
	}{
		{"stale producer", report(func(r *RawProvisioning) { r.Producer, r.ObservedAt, r.AcceptedAt = "retired", month, &month })},
		{"older consumer revision", report(func(r *RawProvisioning) {
			at := fixedNow().Add(-time.Minute) // newer than the current report
			r.Producer, r.Digest, r.ObservedAt, r.AcceptedAt = "retired", testDigest(acme, "orders", "1.2.0"), at, &at
		})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, lims := use(t, NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{tc.old, failed})), "orders", "postgresql", RelationshipConfigRef)
			if len(u.Provisioning) != 1 || u.Provisioning[0].Phase != "Failed" || u.Provisioning[0].Conflict != nil || countLimitations(lims, LimitationProvisioningConflict) != 0 {
				t.Errorf("statuses = %+v, limitations %+v", u.Provisioning, lims)
			}
		})
	}
}

// A use whose relationships name no known revision, or name one twice, has no
// report to join and reads one Unknown status.
func TestProvisioningForWithoutReports(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, ordersFleet()))
	var rev *ContractRevision
	for _, r := range q.snap.Revisions {
		rev = r
		break
	}
	known := &Relationship{FromRevision: rev.Key, FromService: rev.ServiceKey, Type: RelationshipConfigRef, To: "db"}
	for name, rels := range map[string][]*Relationship{
		"unknown revision": {{FromRevision: "missing", Type: RelationshipConfigRef, To: "db"}},
		"repeated":         {known, known},
	} {
		got, lims := q.provisioningFor(OfferingUse{}, rels, nil, nil, provisioningHint{})
		if len(got) != 1 || got[0].Phase != StatusUnknown || got[0].Reason != noProvisioningReport || len(lims) != 0 {
			t.Errorf("%s: %+v %+v", name, got, lims)
		}
	}
}

// The phase filter lists exactly the consumers a phase count stands for: the
// same bucketing as the tally, and only with consumes.
func TestEntitiesConsumesPhase(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report()}))
	keys := func(phase string) []string {
		t.Helper()
		l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindService}, Consumes: "postgresql", Phase: phase})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range l.Entities {
			out = append(out, e.Label)
		}
		return out
	}
	if got := keys(PhaseBucketReady); !slices.Equal(got, []string{"orders"}) {
		t.Errorf("ready consumers = %v, want orders", got)
	}
	if got := keys(PhaseBucketFailed); len(got) != 0 {
		t.Errorf("failed consumers = %v, want none", got)
	}
	for _, f := range []EntityFilter{
		{Kinds: []EntityKind{KindService}, Consumes: "postgresql", Phase: "Ready"},
		{Kinds: []EntityKind{KindService}, Phase: PhaseBucketReady},
	} {
		if _, err := q.Entities(f); err == nil {
			t.Errorf("%+v is an invalid query", f)
		}
	}
	for phase, want := range map[string]string{"Requested": "requested", "Provisioning": "provisioning", "Ready": "ready", "Failed": "failed", "Deleting": "deleting", "Unknown": "unknown", "": "unknown", "weird": "unknown"} {
		if got := phaseBucket(phase); got != want {
			t.Errorf("phaseBucket(%q) = %q, want %q", phase, got, want)
		}
	}
}

// A status keeps every current reporter, on agreement and on conflict, and
// the newest report per reporter when none is current.
func TestProvisioningStatusReporters(t *testing.T) {
	old := fixedNow().Add(-3 * time.Hour)
	other := func(r *RawProvisioning) { r.Provider, r.Producer = "file", "file-adapter" }
	stale := func(r *RawProvisioning) { r.ObservedAt, r.AcceptedAt = old, &old }
	for _, tc := range []struct {
		name    string
		window  time.Duration
		reports []RawProvisioning
		want    []string
	}{
		{"agreement", 0, []RawProvisioning{report(), report(other)}, []string{"aws/adapter", "file/file-adapter"}},
		{"conflict", 0, []RawProvisioning{report(), report(other, func(r *RawProvisioning) { r.Phase = "Failed" })}, []string{"aws/adapter", "file/file-adapter"}},
		{"every report stale", 2 * time.Hour, []RawProvisioning{report(stale), report(other, stale)}, []string{"aws/adapter", "file/file-adapter"}},
		{"one current, one stale", 2 * time.Hour, []RawProvisioning{report(), report(other, stale)}, []string{"aws/adapter"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := NewQuery(provisioningSnap(t, tc.window, ordersFleet(), tc.reports))
			uses, _ := q.offeringUses(func(p *ServiceRecord) bool { return p.Offering == "postgresql" }, "")
			i := slices.IndexFunc(uses, func(u OfferingUse) bool { return u.Via == RelationshipConfigRef })
			var got []string
			for _, r := range uses[i].Provisioning[0].reporters {
				got = append(got, r.Provider+"/"+r.Producer)
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Errorf("reporters %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNoReportStaysUnknown(t *testing.T) {
	u, _ := use(t, NewQuery(provisioningSnap(t, 0, ordersFleet())), "orders", "postgresql", RelationshipConfigRef)
	if len(u.Provisioning) != 1 {
		t.Fatalf("statuses = %+v", u.Provisioning)
	}
	st := u.Provisioning[0]
	if st.Phase != StatusUnknown || st.Conformance != "" || st.Mismatches != nil || st.Reason != noProvisioningReport {
		t.Errorf("status = %+v", st)
	}
	if strings.Contains(st.Text(), "conformance") {
		t.Errorf("text = %q", st.Text())
	}
	// A statement on a report with no payload, or a mismatch with a value, drops the report.
	for name, mod := range map[string]func(*RawProvisioning){
		"failed with a statement": func(r *RawProvisioning) {
			r.Outcome, r.Phase, r.Provider, r.ExternalRef, r.UsageNotReported = "Failed", "", "", "", true
		},
		"mismatch with a value": func(r *RawProvisioning) { r.Mismatches = []string{"spec.size=20"} },
	} {
		snap := provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(mod)})
		if len(snap.Provisioning) != 0 || countLimitations(snap.Limitations, LimitationSourceRecordInvalid) != 1 {
			t.Errorf("%s: kept %+v, limitations %+v", name, snap.Provisioning, snap.Limitations)
		}
	}
}

func TestMismatchRaisesNonconformant(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(func(r *RawProvisioning) {
		r.Mismatches = []string{"spec.storageGi", "spec.version"}
	})}))
	u, _ := use(t, q, "orders", "postgresql", RelationshipConfigRef)
	st := u.Provisioning[0]
	if st.Phase != "Ready" || st.Conformance != "mismatch" || !slices.Equal(st.Mismatches, []string{"spec.storageGi", "spec.version"}) {
		t.Fatalf("status = %+v", st)
	}
	if !strings.Contains(st.Text(), "conformance: mismatch (spec.storageGi, spec.version)") {
		t.Errorf("text = %q", st.Text())
	}
	items := provisioningItems(t, q)
	if len(items) != 1 || items[0].Code != codeProvisioningNonconformant || items[0].Severity != severityWarning ||
		items[0].Label != "orders: postgresql in production differs from its request at spec.storageGi, spec.version" {
		t.Errorf("items = %+v", items)
	}
	if !strings.Contains(items[0].Reason, "differs from what orders asked for") || !strings.HasPrefix(items[0].NextStep, "Change the request") {
		t.Errorf("words = %q / %q", items[0].Reason, items[0].NextStep)
	}
	// A stale mismatch is stale, never nonconformant: the phase is Unknown.
	q = NewQuery(provisioningSnap(t, 2*time.Hour, ordersFleet(), []RawProvisioning{report(staleAt, func(r *RawProvisioning) { r.Mismatches = []string{"spec.storageGi"} })}))
	if items := provisioningItems(t, q); len(items) != 1 || items[0].Code != codeProvisioningStale {
		t.Errorf("stale items = %+v", items)
	}
}

func TestUnsignedMismatchRaisesNothing(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(func(r *RawProvisioning) {
		r.Mismatches, r.Verified, r.AcceptedAt = []string{"spec.storageGi"}, false, nil
	})}))
	u, _ := use(t, q, "orders", "postgresql", RelationshipConfigRef)
	if st := u.Provisioning[0]; st.Conformance != "" || st.Mismatches != nil {
		t.Errorf("status = %+v", st)
	}
	if items := provisioningItems(t, q); len(items) != 0 {
		t.Errorf("items = %+v", items)
	}
}

// provisionerRow is a detected provisioner row of cluster (id and name) that
// is off because the Evidence Server is off for reason.
func provisionerRow(id, name string, status SourceStatus, reason string) Provider {
	at := fixedNow()
	p := Provider{ID: ProviderProvisioner, Name: "Provisioner", Evidence: ProvisionerEvidenceOff + " (from operator, cluster " + name + ")",
		Status: status, Provenance: ProvenanceInferred, AsOf: &at, Cluster: name, ClusterID: id}
	if reason != "" {
		p.Details = []string{reason}
	}
	return p
}

func TestEvidenceOffHintNamesReason(t *testing.T) {
	reasons := func(q *Query) []string {
		u, _ := use(t, q, "orders", "postgresql", RelationshipConfigRef)
		var out []string
		for _, st := range u.Provisioning {
			out = append(out, st.Reason)
		}
		return out
	}
	off := func(reason string) string {
		return noProvisioningReport + "; provisioner off: the Evidence Server is off (" + reason + "); see Evidence storage"
	}
	// orders runs in staging (uid-1) in production: that cluster's row speaks.
	got := reasons(idpQuery(t, ordersFleet(), nil, provisionerRow("uid-1", "staging", SourceAvailable, "the registry serves no Referrers API")))
	if !slices.Equal(got, []string{off("the registry serves no Referrers API")}) {
		t.Errorf("own cluster: %q", got)
	}
	// Another cluster's row says nothing about orders, unless every visible cluster is off.
	if got := reasons(idpQuery(t, ordersFleet(), nil, provisionerRow("uid-2", "prod-eu", SourceAvailable, "x"))); !slices.Equal(got, []string{noProvisioningReport}) {
		t.Errorf("other cluster: %q", got)
	}
	got = reasons(idpQuery(t, ordersFleet(), nil, provisionerRow("uid-2", "prod-eu", SourceAvailable, ""), provisionerRow("uid-9", "", SourceAvailable, "hidden")))
	if !slices.Equal(got, []string{noProvisioningReport}) {
		t.Errorf("hidden row: %q", got)
	}
	both := idpQuery(t, ordersFleet(), nil, provisionerRow("uid-2", "prod-eu", SourceAvailable, ""), provisionerRow("uid-1", "staging", SourceStale, "y"))
	if got := reasons(both); !slices.Equal(got, []string{noProvisioningReport}) {
		t.Errorf("stale row: %q", got)
	}
	all := idpQuery(t, ordersFleet(), nil, provisionerRow("uid-2", "prod-eu", SourceAvailable, ""), provisionerRow("uid-1", "zeta", SourceAvailable, "z"))
	if got := reasons(all); !slices.Equal(got, []string{off("z")}) {
		t.Errorf("every cluster off: %q", got)
	}
	// A declared environment reads the clusters orders runs in there; a target
	// with no cluster adds none.
	base := ordersFleet()
	cur := consumer("orders", "1.3.0", "postgresql")
	cur.Bundle.Contract.Environments = []contract.Environment{{Name: "production", File: "p.yaml"}}
	base.Revisions[2], base.Targets = cur, []RawTarget{workload("edge", "orders")}
	got = reasons(idpQuery(t, base, nil, provisionerRow("uid-1", "staging", SourceAvailable, "r")))
	if !slices.Equal(got, []string{off("r")}) {
		t.Errorf("declared environment: %q", got)
	}
	// A use with no slot at all, of a consumer with no target, reads every
	// visible cluster being off.
	q := idpQuery(t, ordersFleet(), nil, provisionerRow("uid-2", "prod-eu", SourceAvailable, ""), provisionerRow("uid-1", "staging", SourceAvailable, ""))
	st, _ := q.provisioningFor(OfferingUse{Consumer: EntityRef{Key: "ghcr.io/acme/nowhere"}}, nil, nil, nil, q.provisioningHint())
	if len(st) != 1 || st[0].Reason != off("no reason given") || strings.Contains(strings.ToLower(st[0].Reason), "crossplane") {
		t.Errorf("no slot: %+v", st)
	}
}

func TestWrapMismatchRaisesWrapFinding(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(func(r *RawProvisioning) {
		r.Mismatches, r.Wrap = []string{"spec.replicas"}, "observe"
	})}))
	u, _ := use(t, q, "orders", "postgresql", RelationshipConfigRef)
	if st := u.Provisioning[0]; st.Wrap != "observe" || st.Conformance != "mismatch" {
		t.Fatalf("status = %+v", st)
	}
	items := provisioningItems(t, q)
	if len(items) != 1 || items[0].Code != "WrapWouldChangeWorkload" ||
		items[0].Label != "orders: postgresql in production stays observe-only: managing it would change spec.replicas" {
		t.Errorf("items = %+v", items)
	}
	// A wrap that matches raises nothing; a wrap state on a report with no payload drops it.
	q = NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(func(r *RawProvisioning) { r.Wrap = "ready-to-manage" })}))
	if items := provisioningItems(t, q); len(items) != 0 {
		t.Errorf("ready items = %+v", items)
	}
	snap := provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(func(r *RawProvisioning) {
		r.Outcome, r.Phase, r.Provider, r.ExternalRef, r.Wrap = "Failed", "", "", "", "observe"
	})})
	if len(snap.Provisioning) != 0 {
		t.Errorf("kept %+v", snap.Provisioning)
	}
}

// TestWrapValuesUnobservableRaisesItsFinding: a Helm release's paths are
// evidence captured at draft, never a mismatch with what runs: they raise
// WrapValuesUnobservable naming the way forward; with none it raises
// nothing, since the plan offers the switch to a person.
func TestWrapValuesUnobservableRaisesItsFinding(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(func(r *RawProvisioning) {
		r.Mismatches, r.Wrap = []string{"replicaCount"}, "values-unobservable"
	})}))
	u, _ := use(t, q, "orders", "postgresql", RelationshipConfigRef)
	if st := u.Provisioning[0]; st.Wrap != "values-unobservable" || st.Conformance != "" {
		t.Fatalf("status = %+v", st)
	}
	items := provisioningItems(t, q)
	if len(items) != 1 || items[0].Code != "WrapValuesUnobservable" || items[0].NextStep == "" ||
		!strings.Contains(items[0].Label, "differs from the values captured at draft at replicaCount") ||
		!strings.Contains(items[0].Label, "re-capture the draft from what runs now, or edit the wrap's values to match") {
		t.Errorf("items = %+v", items)
	}
	q = NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(func(r *RawProvisioning) { r.Wrap = "values-unobservable" })}))
	if items := provisioningItems(t, q); len(items) != 0 {
		t.Errorf("captured values: items = %+v", items)
	}
}

// TestProvisioningRecordCarriesExpiry: ingestion copies a report's expiry and
// reason into its record and the status reads them; an invalid reason, or one
// on a report that is not Observed, drops the record.
func TestProvisioningRecordCarriesExpiry(t *testing.T) {
	at := fixedNow().Add(48 * time.Hour)
	expiring := func(r *RawProvisioning) { r.ExpiresAt, r.Reason = &at, "renewal pending" }
	snap := provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(expiring)})
	if len(snap.Provisioning) != 1 || snap.Provisioning[0].ExpiresAt == nil || !snap.Provisioning[0].ExpiresAt.Equal(at) ||
		snap.Provisioning[0].Reason != "renewal pending" {
		t.Fatalf("records = %+v", snap.Provisioning)
	}
	u, _ := use(t, NewQuery(snap), "orders", "postgresql", RelationshipConfigRef)
	st := u.Provisioning[0]
	if st.Phase != "Ready" || st.ExpiresAt == nil || !st.ExpiresAt.Equal(at) || st.Reason != "renewal pending" {
		t.Errorf("status = %+v", st)
	}
	for name, mod := range map[string]func(*RawProvisioning){
		"control reason": func(r *RawProvisioning) { r.Reason = "a\x1bb" },
		"unobserved expiry": func(r *RawProvisioning) {
			r.Outcome, r.Phase, r.Provider, r.ExternalRef, r.ExpiresAt = "Failed", "", "", "", &at
		},
		"unobserved reason": func(r *RawProvisioning) {
			r.Outcome, r.Phase, r.Provider, r.ExternalRef, r.Reason = "Failed", "", "", "", "x"
		},
	} {
		if snap := provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(mod)}); len(snap.Provisioning) != 0 {
			t.Errorf("%s: record kept", name)
		}
	}
	// A stale report's expiry and reason never speak for the use.
	old := func(r *RawProvisioning) { o := fixedNow().Add(-3 * time.Hour); r.ObservedAt, r.AcceptedAt = o, &o }
	u, _ = use(t, NewQuery(provisioningSnap(t, 2*time.Hour, ordersFleet(), []RawProvisioning{report(expiring, old)})), "orders", "postgresql", RelationshipConfigRef)
	if st := u.Provisioning[0]; st.ExpiresAt != nil || st.Reason == "renewal pending" {
		t.Errorf("stale status = %+v", st)
	}
}

// The report of an environment, under the declaring revision's entry
// "environment", keeps the produced cluster it carries; one about a revision
// that declares no environment on an offering stays unmatched.
func TestFleetKeepsProducedCluster(t *testing.T) {
	declaring := svc24("payments", "0.9.0", "")
	declaring.Environments = []contract.Environment{{Name: "pr-482", Lifetime: contract.EnvironmentTemporary,
		Offering: &contract.EnvironmentOffering{Ref: "oci://" + acme + "/environment-vcluster", Compatibility: "^1.0.0"}}}
	plain := svc24("ledger", "1.0.0", "")
	base := &Collection{Revisions: []RawRevision{ociRev(acme, declaring, nil), ociRev(acme, plain, nil)}}
	cluster := &evidence.ProducedCluster{UID: "4b2a-uid", OIDCIssuer: "https://oidc.pr-482.example", MemberKeyID: "member-1",
		KubeconfigSecret: "pacto-env-pr-482/pr-482-kubeconfig"}
	env := func(svc, version string) RawProvisioning {
		return report(func(r *RawProvisioning) {
			r.Service, r.Digest, r.Name, r.Environment, r.Provider = svc, testDigest(acme, svc, version), EnvironmentUse, "pr-482", "environment-vcluster"
			r.Cluster = cluster
		})
	}
	snap := provisioningSnap(t, 0, base, []RawProvisioning{env("payments", "0.9.0"), env("ledger", "1.0.0")})
	if len(snap.Provisioning) != 1 {
		t.Fatalf("provisioning = %+v", snap.Provisioning)
	}
	got := snap.Provisioning[0]
	if got.Service != "payments" || got.Cluster == nil || *got.Cluster != *cluster || got.Cluster == cluster {
		t.Errorf("record = %+v; want payments with a copy of the cluster", got)
	}
	cluster.UID = "changed"
	if got.Cluster.UID != "4b2a-uid" {
		t.Error("the record shares its source's cluster")
	}
	bad := env("payments", "0.9.0")
	bad.Cluster = &evidence.ProducedCluster{UID: "u"}
	if s := provisioningSnap(t, 0, base, []RawProvisioning{bad}); len(s.Provisioning) != 0 {
		t.Errorf("an incomplete cluster kept: %+v", s.Provisioning)
	}
	unobserved := env("payments", "0.9.0")
	unobserved.Outcome, unobserved.Provider, unobserved.ExternalRef, unobserved.Phase = "Failed", "", "", ""
	if s := provisioningSnap(t, 0, base, []RawProvisioning{unobserved}); len(s.Provisioning) != 0 {
		t.Errorf("a cluster on a non-Observed report kept: %+v", s.Provisioning)
	}
}

// The revision running in an environment speaks for its slot: orders 1.3.0
// is published but runs nowhere in production, where 1.2.0 runs with a
// Ready report, so production reads Ready; where 1.3.0 runs with no report
// of its own, the slot reads Unknown, naming the revision that has none.
func TestOfferingUseProvisioning_RunningRevision(t *testing.T) {
	runs := func(version string) *Collection {
		base := ordersFleet()
		base.Targets = []RawTarget{{Scope: "shop", Kind: "Deployment", Name: "orders", Service: "orders", Domain: acme,
			Digest: testDigest(acme, "orders", version), Labels: map[string]string{TargetEnvironmentLabel: "production"}}}
		return base
	}
	old := []RawProvisioning{report(func(r *RawProvisioning) { r.Digest = testDigest(acme, "orders", "1.2.0") })}
	for _, tc := range []struct{ runs, want string }{
		{"1.2.0", "production Ready reported=Ready stale=false conflict=[] verified=true source=evidence-0/evidence-http rev=1.2.0 reason="},
		{"1.3.0", "production Unknown reported=Ready stale=false conflict=[] verified=true source=evidence-0/evidence-http rev=1.2.0 reason=last report is for 1.2.0; 1.3.0 has no report yet"},
	} {
		u, _ := use(t, NewQuery(provisioningSnap(t, 0, runs(tc.runs), old)), "orders", "postgresql", RelationshipConfigRef)
		if len(u.Provisioning) != 1 || statusLine(u.Provisioning[0]) != tc.want {
			t.Errorf("production runs %s:\n got %+v\nwant %q", tc.runs, u.Provisioning, tc.want)
		}
	}
	// Two targets running different revisions name none: the newest speaks.
	mixed := runs("1.2.0")
	second := mixed.Targets[0]
	second.Name, second.Digest = "orders-canary", testDigest(acme, "orders", "1.3.0")
	mixed.Targets = append(mixed.Targets, second)
	u, _ := use(t, NewQuery(provisioningSnap(t, 0, mixed, old)), "orders", "postgresql", RelationshipConfigRef)
	if len(u.Provisioning) != 1 || !strings.HasSuffix(u.Provisioning[0].Reason, "1.3.0 has no report yet") {
		t.Errorf("mixed targets: %+v", u.Provisioning)
	}
}

// TestProvisioningRecordCarriesObjects: a signed report's native objects
// reach the status that speaks for the use; an invalid object, or objects
// on a report that is not Observed, drop the record.
func TestProvisioningRecordCarriesObjects(t *testing.T) {
	obj := evidence.ProvisionedObject{Kind: "HTTPRoute", Name: "orders/web", Hash: "sha256:" + strings.Repeat("a", 64),
		Condition: evidence.ConditionResolvedRefs, Status: evidence.ConditionTrue}
	with := func(r *RawProvisioning) { r.Objects = []evidence.ProvisionedObject{obj} }
	u, _ := use(t, NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(with)})), "orders", "postgresql", RelationshipConfigRef)
	if st := u.Provisioning[0]; len(st.Objects) != 1 || st.Objects[0] != obj {
		t.Fatalf("status = %+v", st)
	}
	for name, mod := range map[string]func(*RawProvisioning){
		"invalid object": func(r *RawProvisioning) { r.Objects = []evidence.ProvisionedObject{{Kind: "Pod"}} },
		"unobserved objects": func(r *RawProvisioning) {
			with(r)
			r.Outcome, r.Phase, r.Provider, r.ExternalRef = "Failed", "", "", ""
		},
	} {
		if snap := provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(mod)}); len(snap.Provisioning) != 0 {
			t.Errorf("%s: record kept", name)
		}
	}
}

// TestProvisioningRecordCarriesStatus: a report's status values reach the
// record as a copy, a report that breaks their bounds is dropped, and an
// unobserved report carrying any is dropped too.
func TestProvisioningRecordCarriesStatus(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	raw := RawProvisioning{Service: "obs-platform", Digest: testDigest(acme, "obs-platform", "1.0.0"), Kind: provisioningConfiguration, Name: "lgtm",
		Provider: "lgtm", Phase: string(evidence.PhaseReady), Outcome: string(evidence.Observed), ObservedAt: now,
		Status: map[string]string{"endpoints.otlp": "https://otlp.obs.example.io:443"}}
	tooBig := raw
	tooBig.Status = map[string]string{"endpoints.otlp": strings.Repeat("a", evidence.MaxProvisionStatusBytes+1)}
	unobserved := RawProvisioning{Service: raw.Service, Digest: raw.Digest, Kind: raw.Kind, Name: raw.Name, Outcome: string(evidence.Failed),
		ObservedAt: now, Status: raw.Status}
	snap := &FleetSnapshot{}
	lims := ingestProvisioning(snap, NewMemorySource("ev", SourceKindEvidenceHTTP, nil), []RawProvisioning{raw, tooBig, unobserved}, now)
	if len(snap.Provisioning) != 1 || len(lims) != 1 {
		t.Fatalf("records %d, limitations %v; want 1 record and the 2 invalid counted", len(snap.Provisioning), lims)
	}
	raw.Status["endpoints.otlp"] = "changed"
	if got := snap.Provisioning[0].Status["endpoints.otlp"]; got != "https://otlp.obs.example.io:443" {
		t.Errorf("record status %q, want the report's value, copied", got)
	}
}
