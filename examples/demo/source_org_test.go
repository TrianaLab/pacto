package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoOrgIsAsFullAsARealOrganization: the default demo carries a real
// organization's density (#600, maintainer amendment 2026-12-01): about 90 services
// over about 18 domains, alice's team with work to fix and to decide, changes
// moving, held and promoted in the last day, a feed that pages, run records
// with wins and Audit events on services, sources and clusters.
func TestDemoOrgIsAsFullAsARealOrganization(t *testing.T) {
	snap := demoFleet(t)
	q := fleet.NewQuery(snap)
	checkOrgDensity(t, snap)
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetPersona("alice", false); err != nil {
		t.Fatal(err)
	}
	w := d.orgDelivery(time.Now())
	stats, err := demoStats(time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Stats: stats}
	d.wire(&opts)
	h := demoHandler(opts)

	checkTeamWork(t, h)
	checkInflight(t, h, w)
	checkFeedAndWins(t, h)
	checkOrgAudit(t, q)
	checkHeldMajor(t, q)
}

// checkHeldMajor: the showcase's next major is held
// page draws it: it breaks what its targets run and nothing runs it.
func checkHeldMajor(t *testing.T, q *fleet.Query) {
	t.Helper()
	h, err := q.History(fleet.HistoryQuery{Service: orgShowcase, Jump: orgHeldMajor})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range h.Groups {
		for _, st := range g.Steps {
			if st.Version == orgHeldMajor {
				if st.Class != fleet.HistoryHeld {
					t.Errorf("%s %s is %s, want held", orgShowcase, orgHeldMajor, st.Class)
				}
				return
			}
		}
	}
	t.Errorf("%s has no %s in its history", orgShowcase, orgHeldMajor)
}

// checkOrgDensity: about 90 services over about 18 domains and 3+ clusters.
func checkOrgDensity(t *testing.T, snap *fleet.FleetSnapshot) {
	t.Helper()
	domains, behind := map[string]bool{}, 0
	for _, s := range snap.Services {
		domains[s.BusinessDomain] = true
		if s.Origin != nil && s.Origin.GoldenPath != "" {
			behind++
		}
	}
	if behind < 10 {
		t.Errorf("%d services behind a golden path, want the generated ones", behind)
	}
	if n := len(snap.Services); n < 85 {
		t.Errorf("%d services, want about 90", n)
	}
	if n := len(domains); n < 17 {
		t.Errorf("%d business domains, want about 18", n)
	}
	if n := len(snap.Clusters); n < 3 {
		t.Errorf("%d clusters, want 3 or more", n)
	}
}

// checkTeamWork: alice's team has errors to fix.
func checkTeamWork(t *testing.T, h http.Handler) {
	t.Helper()
	var att dashboard.ProductAttentionList
	if code := call(t, h, "GET", "/api/fleet/attention?scope=teams&teams=team:payments&limit=200", "", &att); code != 200 {
		t.Fatalf("attention: %d", code)
	}
	errs := 0
	for _, it := range att.Items {
		if it.Severity == "error" {
			errs++
		}
	}
	if errs < 2 {
		t.Errorf("team payments has %d errors to fix, want the two failing services", errs)
	}
}

// checkInflight: changes stay moving, waiting at a gate, frozen and waiting on alice as the demo ticks: the served
// facts delivery.moving, decisions.waiting (the fleet's), stages.frozen and todo.own.decide, the figures Home and Delivery
// show. alice's To decide (todo.decide) lists only what she may decide (RC02), so it is never below her own.
func checkInflight(t *testing.T, h http.Handler, w *orgWorld) {
	t.Helper()
	// R12-04 (RC10): a decision on a paused Stage waits for nobody, so it counts in no To decide (alice's paused one included)
	want := map[string]int{"delivery.moving": 1, "decisions.waiting": 4, "todo.decide": 2, "stages.frozen": 1, "todo.own.decide": 2}
	for i := range 6 {
		var a facts.Answer
		if code := call(t, h, "GET", "/api/facts?keys=delivery.moving,decisions.waiting,todo.decide,stages.frozen,todo.own.decide", "", &a); code != 200 {
			t.Fatalf("facts: %d", code)
		}
		for _, f := range a.Facts {
			if !f.Known || f.Total < want[f.Key] {
				t.Fatalf("tick %d: %s = %d (known %v), want at least %d", i, f.Key, f.Total, f.Known, want[f.Key])
			}
		}
		checkOwnDecideIsTheInbox(t, h, i)
		w.tick(time.Now())
	}
}

// checkOwnDecideIsTheInbox: who is asked to decide has one answer rule, the inbox's (a person, a role or a team a gate
// names, an owner team): every change in the caller's own To decide (todo.own.decide) is one the inbox holds for them.
func checkOwnDecideIsTheInbox(t *testing.T, h http.Handler, tick int) {
	t.Helper()
	var a facts.Answer
	if code := call(t, h, "GET", "/api/facts?keys=todo.own.decide&rows=-1", "", &a); code != 200 {
		t.Fatalf("facts: %d", code)
	}
	var inbox struct {
		Held []dashboard.InboxItem `json:"held"`
	}
	if code := call(t, h, "GET", "/api/delivery/inbox?limit=200", "", &inbox); code != 200 {
		t.Fatalf("inbox: %d", code)
	}
	for _, f := range a.Facts {
		for _, r := range f.Rows {
			op, _, _ := strings.Cut(r, " ")
			if !slices.ContainsFunc(inbox.Held, func(it dashboard.InboxItem) bool { return it.Namespace+"/"+it.Name == op }) {
				t.Errorf("tick %d: todo.own.decide asks %s of the caller, and the inbox holds no such change for them", tick, op)
			}
		}
	}
}

// checkFeedAndWins: the feed pages, the team promoted in the last day and has wins.
func checkFeedAndWins(t *testing.T, h http.Handler) {
	t.Helper()
	var feed dashboard.FeedAnswer
	if code := call(t, h, "GET", "/api/fleet/feed?window=7d&pageSize=200", "", &feed); code != 200 {
		t.Fatalf("feed: %d", code)
	}
	if feed.Total <= 31 {
		t.Errorf("feed holds %d changes, want more than 31 so it pages", feed.Total)
	}
	var day dashboard.FeedAnswer
	call(t, h, "GET", "/api/fleet/feed?window=24h&type=promotion&scope=teams&teams=team:payments", "", &day)
	if day.Total == 0 {
		t.Error("team payments promoted nothing in the last 24 hours")
	}

	var st struct {
		Totals struct {
			BreakingCaught struct{ Distinct int } `json:"breakingCaught"`
			Gates          struct{ Clear int }    `json:"gates"`
		} `json:"totals"`
	}
	since := time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	if code := call(t, h, "GET", "/api/stats?scope=teams&teams=team:payments&since="+since, "", &st); code != 200 {
		t.Fatalf("stats: %d", code)
	}
	if st.Totals.BreakingCaught.Distinct == 0 || st.Totals.Gates.Clear == 0 {
		t.Errorf("team payments' last day has no wins: %+v", st.Totals)
	}
}

// checkOrgAudit: Audit events on services, sources and clusters.
func checkOrgAudit(t *testing.T, q *fleet.Query) {
	t.Helper()
	rd, _ := demoAudit(time.Now(), auditServices(q), auditVersions(q), orgAudit(q)...)
	for _, o := range []string{"payments-reconciler", "k8s-production", "teams-registry", "eu-prod"} {
		p, err := rd.Read(auditlog.Filter{Objects: []string{o}, Limit: auditlog.MaxLimit}, nil)
		if err != nil || p.Total == 0 {
			t.Errorf("%s: %d audit events (%v)", o, p.Total, err)
		}
	}
}

// TestDemoTeamsHaveMembers (W03): every persona team, team platform first,
// has the members a "who can act" link sends a reader to ask.
func TestDemoTeamsHaveMembers(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }}
	d.wire(&opts)
	opts.OwnerPolicy = demoOwnerPolicy
	h := demoHandler(opts)
	for team, want := range map[string]string{"platform": "pat@example.com", "payments": "sam@example.com", "billing": "lena@example.com"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fleet/team?owner="+contract.Owner{Team: team}.KeyString(), nil))
		var ans dashboard.TeamAnswer
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &ans) != nil {
			t.Fatalf("team %s: %d %s", team, rec.Code, rec.Body)
		}
		if !slices.ContainsFunc(ans.Members, func(m dashboard.TeamMember) bool { return m.Identity == want }) {
			t.Errorf("team %s members %+v, want %s", team, ans.Members, want)
		}
	}
}
