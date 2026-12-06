package fleet

import (
	"fmt"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// ciRun is an impact run of service, naming repo, state, at hours before
// fixedNow.
func ciRun(service, repo, state string, hours int) CIRun {
	return CIRun{Kind: "impact", Service: service, Repository: repo, Ref: "refs/heads/main", State: state,
		At: fixedNow().Add(-time.Duration(hours) * time.Hour), RunURL: fmt.Sprintf("https://ci/%s/%d", service, hours)}
}

// runsOf is a whole read holding runs.
func runsOf(runs ...CIRun) *CIRuns {
	r := &CIRuns{Runs: map[string][]CIRun{}, Completeness: CompletenessComplete}
	for _, run := range runs {
		r.Runs[run.Service] = append(r.Runs[run.Service], run)
	}
	return r
}

func invoicesFleet(t *testing.T) *Query {
	return ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)})
}

func planIn(t *testing.T, q *Query, runs *CIRuns) CIPlan {
	t.Helper()
	r := oneRepo(t, q.WithCIRuns(runs))
	if r.Status != r.RepositoryFacts.Plan.State {
		t.Errorf("status %s != plan %s", r.Status, r.RepositoryFacts.Plan.State)
	}
	return r.RepositoryFacts.Plan
}

func TestRepositoryPlanFromImpactRun(t *testing.T) {
	p := planIn(t, invoicesFleet(t), runsOf(ciRun("invoices", "acme/x", PlanClear, 1)))
	if p.State != PlanClear || p.Ref != "refs/heads/main" || p.Kind != "impact" || p.Service != "invoices" || p.RunURL != "https://ci/invoices/1" || !p.At.Equal(fixedNow().Add(-time.Hour)) {
		t.Fatalf("plan = %+v", p)
	}
	if p := planIn(t, invoicesFleet(t), runsOf(ciRun("invoices", "acme/x", PlanUnverified, 1))); p.State != PlanUnverified {
		t.Fatalf("unverified plan = %+v", p)
	}
}

func TestRepositoryPlanRefusedPublishIsBlocked(t *testing.T) {
	run := ciRun("invoices", "acme/x", PlanBlocked, 1)
	run.Kind = "publish"
	if p := planIn(t, invoicesFleet(t), runsOf(run)); p.State != PlanBlocked || p.Kind != "publish" {
		t.Fatalf("plan = %+v", p)
	}
}

func TestRepositoryPlanNewestWins(t *testing.T) {
	published := ciRun("invoices", "acme/x", "", 0)
	published.Kind = "publish"
	p := planIn(t, invoicesFleet(t), runsOf(ciRun("invoices", "acme/x", PlanClear, 5), published, ciRun("invoices", "acme/x", PlanBlocked, 2)))
	if p.State != PlanBlocked {
		t.Fatalf("plan = %+v", p)
	}
}

func TestRepositoryPlanUnknownWhenReadPartial(t *testing.T) {
	runs := runsOf()
	runs.Completeness, runs.Limitations = CompletenessPartial, []Limitation{{Code: "RUN_RECORDS_TRUNCATED"}}
	q := invoicesFleet(t).WithCIRuns(runs)
	l := repoList(t, q, EntityFilter{})
	if l.Entities[0].RepositoryFacts.Plan.State != PlanUnknown || l.Meta.Completeness != CompletenessPartial || !hasLimitation(l.Meta.Limitations, "RUN_RECORDS_TRUNCATED") {
		t.Fatalf("answer = %+v %+v", l.Meta, l.Entities[0].RepositoryFacts.Plan)
	}
	// A run found in a partial read still speaks.
	runs.Runs["invoices"] = []CIRun{ciRun("invoices", "acme/x", PlanClear, 1)}
	if p := planIn(t, invoicesFleet(t), runs); p.State != PlanClear {
		t.Fatalf("plan = %+v", p)
	}
}

func TestRepositoryPlanNoneOnlyWhenReadComplete(t *testing.T) {
	if p := planIn(t, invoicesFleet(t), runsOf(ciRun("other", "acme/other", PlanClear, 1))); p.State != PlanUnknown {
		t.Fatalf("an unmatched run leaves the read partial: %+v", p)
	}
	l := repoList(t, invoicesFleet(t).WithCIRuns(runsOf()), EntityFilter{})
	if l.Entities[0].RepositoryFacts.Plan.State != PlanNone || l.Meta.Completeness != CompletenessComplete || len(l.Meta.Limitations) != 0 {
		t.Fatalf("answer = %+v %+v", l.Meta, l.Entities[0].RepositoryFacts.Plan)
	}
	if l := repoList(t, invoicesFleet(t).WithCIRuns(runsOf()), EntityFilter{Plan: PlanNone}); len(l.Entities) != 1 || l.Aggregate.Repositories.ByPlan.None != 1 {
		t.Fatalf("plan filter = %+v", l.Entities)
	}
}

func TestRunRecordNeverCreatesRepository(t *testing.T) {
	q := invoicesFleet(t).WithCIRuns(runsOf(ciRun("invoices", "https://github.com/acme/elsewhere", PlanClear, 1)))
	l := repoList(t, q, EntityFilter{})
	if len(l.Entities) != 1 || l.Entities[0].Key != acmeXKey || l.Entities[0].RepositoryFacts.Plan.State != PlanUnknown {
		t.Fatalf("repositories = %+v", l.Entities)
	}
}

func TestRunJoinByFullURL(t *testing.T) {
	if p := planIn(t, invoicesFleet(t), runsOf(ciRun("other", "https://github.com/acme/X.git", PlanClear, 1))); p.State != PlanClear || p.JoinedBy != JoinedByRepository {
		t.Fatalf("plan = %+v", p)
	}
}

func TestRunJoinByOwnerRepoSuffix(t *testing.T) {
	if p := planIn(t, invoicesFleet(t), runsOf(ciRun("other", "acme/x", PlanBlocked, 1))); p.State != PlanBlocked || p.JoinedBy != JoinedByRepository {
		t.Fatalf("plan = %+v", p)
	}
}

func twoHostFleet(t *testing.T) *Query {
	return ciRepoFleet(t,
		ciRepoSvc{name: "a", ns: "shop", prov: ciRepoSigned("https://github.com/acme/x", v2Signer)},
		ciRepoSvc{name: "b", ns: "shop", prov: ciRepoSigned("https://gitlab.com/acme/x", "https://gitlab.com/acme/x//.gitlab-ci.yml@refs/heads/main")})
}

func TestRunJoinAmbiguousSuffixFallsBackToService(t *testing.T) {
	q := twoHostFleet(t).WithCIRuns(runsOf(ciRun("a", "acme/x", PlanClear, 1), ciRun("nobody", "acme/x", PlanBlocked, 1)))
	plans := map[string]CIPlan{}
	l := repoList(t, q, EntityFilter{})
	for _, r := range l.Entities {
		plans[r.Key] = r.RepositoryFacts.Plan
	}
	if p := plans["github.com/acme/x"]; p.State != PlanClear || p.JoinedBy != JoinedByService {
		t.Fatalf("github = %+v", p)
	}
	if p := plans["gitlab.com/acme/x"]; p.State != PlanUnknown {
		t.Fatalf("gitlab = %+v", p)
	}
	if !hasLimitation(l.Meta.Limitations, LimitationRunRecordsUnmatched) {
		t.Fatalf("limitations = %+v", l.Meta.Limitations)
	}
}

func TestUnmatchedRunCountedInLimitation(t *testing.T) {
	l := repoList(t, invoicesFleet(t).WithCIRuns(runsOf(ciRun("ghost", "", PlanClear, 1), ciRun("ghost", "", PlanClear, 2))), EntityFilter{})
	if l.Meta.Completeness != CompletenessPartial || !hasLimitation(l.Meta.Limitations, LimitationRunRecordsUnmatched) {
		t.Fatalf("meta = %+v", l.Meta)
	}
	for _, lim := range l.Meta.Limitations {
		if lim.Code == LimitationRunRecordsUnmatched && lim.Message[:2] != "2 " {
			t.Errorf("message = %s", lim.Message)
		}
	}
}

func TestRunJoinRecordsJoinedBy(t *testing.T) {
	if p := planIn(t, invoicesFleet(t), runsOf(ciRun("invoices", "", PlanClear, 1))); p.JoinedBy != JoinedByService {
		t.Fatalf("by service: %+v", p)
	}
	if p := planIn(t, invoicesFleet(t), runsOf(ciRun("invoices", acmeX, PlanClear, 1))); p.JoinedBy != JoinedByRepository {
		t.Fatalf("by repository: %+v", p)
	}
}

func TestWithCIRunsLeavesOriginalQueryUnchanged(t *testing.T) {
	q := invoicesFleet(t)
	with := q.WithCIRuns(runsOf(ciRun("invoices", "acme/x", PlanClear, 1)))
	if p := oneRepo(t, with).RepositoryFacts.Plan; p.State != PlanClear {
		t.Fatalf("with = %+v", p)
	}
	if p := oneRepo(t, q).RepositoryFacts.Plan; p.State != PlanUnknown {
		t.Fatalf("original = %+v", p)
	}
}

func TestRepositoryDetailSections(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "invoices", version: "1.0.0", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "invoices", version: "1.1.0", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "refunds", team: "money", prov: unsignedProv(), repo: named("https://github.com/acme/x", contract.RepositoryRungImageLabel)})
	var runs []CIRun
	for i := range maxRepositoryRuns + 3 {
		runs = append(runs, ciRun("invoices", "acme/x", PlanClear, i+1))
	}
	d, err := q.WithCIRuns(runsOf(runs...)).EntityDetail(KindRepository, acmeXKey)
	if err != nil {
		t.Fatal(err)
	}
	r := d.Repository
	if r == nil || r.Facts.Provenance != ProvenanceAttested || r.ServicesTotal != 2 || len(r.Services) != 2 || r.Services[0].Key != "invoices" {
		t.Fatalf("detail = %+v", r)
	}
	if d.Status != PlanClear {
		t.Errorf("status = %s", d.Status)
	}
	assertRepositoryDetailLists(t, r)
}

func assertRepositoryDetailLists(t *testing.T, r *RepositoryDetail) {
	t.Helper()
	if len(r.Owners) != 2 || r.Owners[0].Key != "team:billing" || r.Owners[1].Key != "team:money" {
		t.Errorf("owners = %+v", r.Owners)
	}
	if len(r.Runs) != maxRepositoryRuns || r.Runs[0].At.After(fixedNow().Add(-time.Hour)) {
		t.Errorf("runs = %d %+v", len(r.Runs), r.Runs[0])
	}
	if r.PublishesTotal != 3 || len(r.Publishes) != 3 || r.Publishes[0].Version != "1.1.0" || r.Publishes[0].Ref != "refs/heads/main" || r.Publishes[0].Signature != SignatureVerified {
		t.Errorf("publishes = %+v", r.Publishes)
	}
}

func TestPublishHistoryPagedThroughRevisions(t *testing.T) {
	var svcs []ciRepoSvc
	for i := range 7 {
		svcs = append(svcs, ciRepoSvc{name: "invoices", version: fmt.Sprintf("1.%d.0", i), prov: ciRepoSigned(acmeX, v2Signer)})
	}
	svcs = append(svcs, ciRepoSvc{name: "other", prov: ciRepoSigned("https://github.com/acme/other", v2Signer)})
	q := ciRepoFleet(t, svcs...)
	seen := map[string]bool{}
	for offset := 0; ; offset += 3 {
		l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindRevision}, Repository: acmeXKey, Limit: 3, Offset: offset})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range l.Entities {
			if seen[r.Key] {
				t.Fatalf("%s listed twice", r.Key)
			}
			seen[r.Key] = true
		}
		if l.NextOffset == nil {
			break
		}
	}
	if len(seen) != 7 {
		t.Fatalf("history = %v", seen)
	}
}

func TestPublishTimeOnlyFromPublishRun(t *testing.T) {
	q := ciRepoFleet(t, ciRepoSvc{name: "invoices", version: "1.0.0", prov: ciRepoSigned(acmeX, v2Signer)}, ciRepoSvc{name: "invoices", version: "1.1.0", prov: unsignedProv(), repo: named(acmeX, contract.RepositoryRungGiven)})
	pub := ciRun("invoices", "acme/x", "", 3)
	pub.Kind, pub.BundleDigest, pub.Ref = "publish", "sha256:invoices-1.1.0", "refs/tags/v1.1.0"
	older := pub
	older.At = pub.At.Add(-time.Hour)
	impact := ciRun("invoices", "acme/x", PlanClear, 1)
	impact.BundleDigest = "sha256:invoices-1.0.0"
	d, err := q.WithCIRuns(runsOf(older, pub, impact)).EntityDetail(KindRepository, acmeXKey)
	if err != nil {
		t.Fatal(err)
	}
	byVersion := map[string]RepositoryPublish{}
	for _, p := range d.Repository.Publishes {
		byVersion[p.Version] = p
	}
	if p := byVersion["1.1.0"]; p.At == nil || !p.At.Equal(pub.At) || p.Ref != "refs/tags/v1.1.0" || p.Signature != SignatureUnsigned {
		t.Errorf("published = %+v", p)
	}
	if p := byVersion["1.0.0"]; p.At != nil || p.Ref != "refs/heads/main" {
		t.Errorf("no publish run = %+v", p)
	}
	nq := ciRepoFleet(t, ciRepoSvc{name: "invoices", repo: named(acmeX, contract.RepositoryRungGiven)})
	if d, err := nq.EntityDetail(KindRepository, acmeXKey); err != nil || d.Repository.Publishes[0].Signature != SignatureNotChecked {
		t.Fatalf("unchecked = %+v %v", d, err)
	}
}
