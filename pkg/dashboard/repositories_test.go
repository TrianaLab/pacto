package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/runrecord"
	"github.com/trianalab/pacto/v4/pkg/runrecord/stats"
)

const invoicesRepo = "github.com/acme/invoices"

// repoList GETs path from a server over o and decodes the entity list.
func repoList(t *testing.T, o Options, path string) (int, ProductEntityList) {
	t.Helper()
	rec := badgeGet(o, path)
	var l ProductEntityList
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil {
			t.Fatalf("%v\n%s", err, rec.Body)
		}
	}
	return rec.Code, l
}

// planOf is the plan state of repository key in l, "" when l lacks it.
func planOf(l ProductEntityList, key string) string {
	for _, e := range l.Entities {
		if e.Key == key && e.RepositoryFacts != nil {
			return e.RepositoryFacts.Plan.State
		}
	}
	return ""
}

// TestDashboardRepositoriesReadRuns: the repository listing, a repository
// filter on services and the repository detail join the stats repository's
// runs; with no kinds a caller filter lists repositories.
func TestDashboardRepositoriesReadRuns(t *testing.T) {
	set := recordSet(planRec("invoices", "acme/invoices", "refs/heads/main", runrecord.VerdictBlocked, ago(2)))
	o := badgeOpts(badgeFleet(t), &set)
	for _, path := range []string{"/api/fleet/entities?kinds=repository", "/api/fleet/entities?caller=workflow"} {
		if code, l := repoList(t, o, path); code != http.StatusOK || planOf(l, invoicesRepo) != fleet.PlanBlocked {
			t.Errorf("%s: %d %+v", path, code, l.Entities)
		}
	}
	reads := 0
	o.Stats = func(context.Context, []string) (stats.RecordSet, error) { reads++; return set, nil }
	if code, _ := repoList(t, o, "/api/fleet/entities?kinds=service&repository="+url.QueryEscape(invoicesRepo)); code != http.StatusOK || reads != 1 {
		t.Errorf("a repository filter: %d, %d reads", code, reads)
	}
	if code, _ := repoList(t, o, "/api/fleet/entities?kinds=service"); code != http.StatusOK || reads != 1 {
		t.Errorf("a service listing read runs: %d, %d reads", code, reads)
	}
	d := repoDetail(t, o, invoicesRepo)
	if d.Repository == nil || d.Repository.Facts.Plan.State != fleet.PlanBlocked || len(d.Repository.Runs) != 1 {
		t.Fatalf("detail %+v", d.Repository)
	}
}

func repoDetail(t *testing.T, o Options, key string) ProductEntityDetail {
	t.Helper()
	rec := badgeGet(o, "/api/fleet/entities/repository?key="+url.QueryEscape(key))
	var d ProductEntityDetail
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &d) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return d
}

// TestDashboardRepositoriesWithoutStatsUnknown: with no stats repository
// every plan is unknown and the answer says why.
func TestDashboardRepositoriesWithoutStatsUnknown(t *testing.T) {
	code, l := repoList(t, badgeOpts(badgeFleet(t), nil), "/api/fleet/entities?kinds=repository")
	if code != http.StatusOK || planOf(l, invoicesRepo) != fleet.PlanUnknown || l.Meta.Completeness == fleet.CompletenessComplete ||
		!slices.ContainsFunc(l.Meta.Limitations, func(lim fleet.Limitation) bool { return lim.Code == fleet.LimitationRunRecordsNotConfigured }) {
		t.Fatalf("%d %+v %+v", code, l.Entities, l.Meta)
	}
}

// TestWithRunsHiddenNamesakeNeverLands: a hidden and a visible service share
// the bare name of a run; the run lands on neither the repository nor the
// badge of the visible one.
func TestWithRunsHiddenNamesakeNeverLands(t *testing.T) {
	q := badgeFleetOf(t,
		badgeSvc{name: "invoices", team: "billing", ns: "shop", signed: true},
		badgeSvc{name: "invoices", domain: "ghcr.io/vault", team: "billing", ns: "secret"})
	set := recordSet(planRec("invoices", "acme/invoices", "refs/heads/main", runrecord.VerdictClear, ago(2)))
	o := badgeOpts(q, &set)
	o.View = shopView
	var asked [][]string
	o.Stats = func(_ context.Context, names []string) (stats.RecordSet, error) {
		asked = append(asked, names)
		return set, nil
	}
	code, l := repoList(t, o, "/api/fleet/entities?kinds=repository")
	if code != http.StatusOK || planOf(l, invoicesRepo) == fleet.PlanClear || planOf(l, invoicesRepo) == "" {
		t.Fatalf("%d %+v", code, l.Entities)
	}
	if len(asked) != 1 || !slices.Equal(asked[0], []string{"invoices"}) {
		t.Errorf("read %q", asked)
	}
	if body := badgeGet(o, "/badge/invoices/ci-plan.svg").Body.String(); !strings.Contains(body, ">unknown</text>") {
		t.Errorf("the badge took a hidden namesake's run: %s", body)
	}
}

// TestWithRunsRestrictedReads: a viewer with nothing in view reads nothing;
// a read that fails is a 503 that names the registry only to an
// unrestricted caller; a fleet that fails is a 503.
func TestWithRunsRestrictedReads(t *testing.T) {
	q := badgeFleetOf(t, badgeSvc{name: "invoices", team: "billing", ns: "shop", signed: true})
	o := badgeOpts(q, nil)
	o.View = func(_ context.Context, q *fleet.Query) (*fleet.Query, error) {
		return q.Restrict(func(string, string) bool { return false }, nil), nil
	}
	o.Stats = func(context.Context, []string) (stats.RecordSet, error) {
		t.Error("a viewer with nothing in view read run records")
		return stats.RecordSet{}, nil
	}
	if code, _ := repoList(t, o, "/api/fleet/entities?kinds=repository"); code != http.StatusOK {
		t.Errorf("empty view: %d", code)
	}
	o = badgeOpts(q, nil)
	o.StatsRegistry = "ghcr.io/acme/stats"
	o.Stats = func(context.Context, []string) (stats.RecordSet, error) {
		return stats.RecordSet{}, errors.New("dial tcp secret.internal")
	}
	for _, view := range []func(context.Context, *fleet.Query) (*fleet.Query, error){nil, shopView} {
		o.View, o.Auth = view, nil
		if view == nil {
			o.Auth = localAuth()
		}
		rec := badgeGet(o, "/api/fleet/entities?kinds=repository")
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "ghcr.io/acme/stats") || strings.Contains(rec.Body.String(), "secret.internal") != (view == nil) {
			t.Errorf("read error (view %v): %d %s", view != nil, rec.Code, rec.Body)
		}
	}
	calls := 0
	o = badgeOpts(q, &stats.RecordSet{})
	o.Fleet = func(context.Context) (*fleet.Query, error) {
		if calls++; calls > 1 {
			return nil, errors.New("gone")
		}
		return q, nil
	}
	if rec := badgeGet(o, "/api/fleet/entities/repository?key="+url.QueryEscape(invoicesRepo)); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("fleet gone between reads: %d", rec.Code)
	}
}

// TestRepositoryDetailListsBadgeServices: the repository detail names the
// services /badge/ serves, and none without the setting.
func TestRepositoryDetailListsBadgeServices(t *testing.T) {
	q := badgeFleetOf(t,
		badgeSvc{name: "invoices", team: "billing", ns: "shop", signed: true},
		badgeSvc{name: "refunds", team: "payments", ns: "shop", signed: true})
	o := badgeOpts(q, nil)
	if d := repoDetail(t, o, invoicesRepo); !slices.Equal(d.Repository.Badges, []string{"invoices"}) {
		t.Errorf("badges = %q", d.Repository.Badges)
	}
	o.Badges = nil
	if d := repoDetail(t, o, invoicesRepo); d.Repository.Badges != nil {
		t.Errorf("no setting: badges = %q", d.Repository.Badges)
	}
}
