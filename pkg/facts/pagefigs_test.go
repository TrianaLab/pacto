package facts_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestPageFigures holds each page fact (pagefigs.go) to the total the page's
// own detail answer reports for the same list (its preview's Total, counted
// by the fleet's detail builder), on a generated fleet: the contract,
// service, target and history figures a page draws are the server's lists,
// never a page of them, and a fact the server cannot tell is unknown.
func TestPageFigures(t *testing.T) {
	in, _, _ := everyKeyFleet(t)
	q := in.Q
	snap := q.SnapshotForSerialization()
	get := func(k, obj string) facts.Fact {
		t.Helper()
		f, err := facts.Compute(in, k, facts.Scope{Object: obj})
		if err != nil {
			t.Fatalf("%s %s: %v", k, obj, err)
		}
		return f
	}
	revs, svcs, targets := 0, 0, 0
	for _, k := range slices.Sorted(func(yield func(fleet.RevisionKey) bool) {
		for k := range snap.Revisions {
			if !yield(k) {
				return
			}
		}
	})[:20] {
		if checkRevisionFigures(t, q, get, k) {
			revs++
		}
	}
	for _, sv := range snap.Services {
		if sv.Template || svcs >= 20 {
			continue
		}
		n, ok := checkServiceFigures(t, q, get, sv)
		if ok {
			svcs++
		}
		targets += n
	}
	if revs == 0 || svcs == 0 || targets == 0 {
		t.Fatalf("the fixture is too thin: %d revisions, %d services, %d targets", revs, svcs, targets)
	}
	// a contract with no source text and a box with no reader are unknown, never 0
	if f := get("contract.lines", "nope@1"); f.Known {
		t.Errorf("contract.lines of no revision is known: %+v", f)
	}
	if f := get("databox.backupsKept", "svc/unread"); f.Known {
		t.Errorf("databox.backupsKept with no reader is known: %+v", f)
	}
}

// pageFact is one page fact over one object.
type pageFact func(k, obj string) facts.Fact

// checkRevisionFigures holds the contract figures of revision k to its detail; false when k has no detail.
func checkRevisionFigures(t *testing.T, q *fleet.Query, get pageFact, k fleet.RevisionKey) bool {
	t.Helper()
	d, err := q.EntityDetail(fleet.KindRevision, string(k))
	if err != nil || d.Revision == nil {
		return false
	}
	r := d.Revision
	for key, want := range map[string]int{"contract.interfaces": r.Interfaces.Total, "contract.environments": r.Environments.Total,
		"contract.configurations": r.Configurations.Total, "contract.policies": r.Policies.Total, "contract.findings": r.Validation.Total,
		"contract.dependenciesUnresolved": r.UnresolvedDependencies.Total} {
		if f := get(key, string(k)); !f.Known || f.Total != want {
			t.Errorf("%s %s = %d (known %v), the detail lists %d", key, k, f.Total, f.Known, want)
		}
	}
	// the parts partition their whole: declared sections of every section, persistent + temporary + not declared
	if d, a := get("contract.sectionsDeclared", string(k)).Total, get("contract.sections", string(k)).Total; d > a {
		t.Errorf("%s: %d declared of %d sections", k, d, a)
	}
	in, out, unk := get("contract.dependenciesInRange", string(k)).Total, get("contract.dependenciesOutOfRange", string(k)).Total, get("contract.dependenciesRangeUnknown", string(k)).Total
	if in+out+unk != get("contract.dependencies", string(k)).Total {
		t.Errorf("%s: dependency ranges %d+%d+%d do not partition %d", k, in, out, unk, get("contract.dependencies", string(k)).Total)
	}
	return true
}

// checkServiceFigures holds the service, target and history figures of sv to its details: the targets it checked,
// and false when sv has no detail.
func checkServiceFigures(t *testing.T, q *fleet.Query, get pageFact, sv *fleet.ServiceRecord) (int, bool) {
	t.Helper()
	d, err := q.EntityDetail(fleet.KindService, string(sv.Key))
	if err != nil || d.Service == nil {
		return 0, false
	}
	if f := get("service.targets", sv.Name); f.Total != d.Service.Deployments.Total {
		t.Errorf("service.targets %s = %d, deployments %d", sv.Name, f.Total, d.Service.Deployments.Total)
	}
	if f := get("service.sources", sv.Name); f.Total != d.Service.Sources.Total {
		t.Errorf("service.sources %s = %d, sources %d", sv.Name, f.Total, d.Service.Sources.Total)
	}
	checkServicePlaces(t, get, sv.Name, d.Service.Deployments.Total)
	obs, none := get("service.environmentsObserved", sv.Name).Total, get("service.targetsNoEnvironment", sv.Name).Total
	if (obs == 0 && none == 0) != (d.Service.Deployments.Total == 0) {
		t.Errorf("%s: %d observed environments and %d targets without one over %d targets", sv.Name, obs, none, d.Service.Deployments.Total)
	}
	targets := 0
	for _, tk := range sv.Targets {
		if checkTargetFigures(t, q, get, tk) {
			targets++
		}
	}
	checkHistoryFigures(t, q, get, sv)
	return targets, true
}

// checkTargetFigures holds the target figures of tk to its detail; false when tk has no detail.
func checkTargetFigures(t *testing.T, q *fleet.Query, get pageFact, tk fleet.TargetKey) bool {
	t.Helper()
	td, err := q.EntityDetail(fleet.KindTarget, string(tk))
	if err != nil || td.Target == nil {
		return false
	}
	if f := get("target.findings", string(tk)); f.Total != td.Target.Findings.Total {
		t.Errorf("target.findings %s = %d, the detail lists %d", tk, f.Total, td.Target.Findings.Total)
	}
	if e, w, all := get("target.errors", string(tk)).Total, get("target.warnings", string(tk)).Total, get("target.findings", string(tk)).Total; e+w > all {
		t.Errorf("%s: %d errors + %d warnings over %d findings", tk, e, w, all)
	}
	return true
}

// checkHistoryFigures: the strip's marks list every breaking and held revision: the history facts count the same ones.
func checkHistoryFigures(t *testing.T, q *fleet.Query, get pageFact, sv *fleet.ServiceRecord) {
	t.Helper()
	w, err := q.History(fleet.HistoryQuery{Service: string(sv.Key)})
	if err != nil {
		return
	}
	marks := map[string]int{}
	for _, m := range w.Marks {
		marks[m.Class]++
	}
	if f := get("history.breaking", sv.Name); f.Total != marks[fleet.HistoryBreaking] {
		t.Errorf("history.breaking %s = %d, the strip marks %d", sv.Name, f.Total, marks[fleet.HistoryBreaking])
	}
	if f := get("history.held", sv.Name); f.Total != marks[fleet.HistoryHeld] {
		t.Errorf("history.held %s = %d, the strip marks %d", sv.Name, f.Total, marks[fleet.HistoryHeld])
	}
	bins := 0
	for _, b := range w.Bins {
		bins += b.Revisions
	}
	if all := len(func() []string { f := get("history.unknown", sv.Name); return f.Rows }()); all > w.Revisions || bins+w.Undated != w.Revisions {
		t.Errorf("history %s: %d unknown, %d binned + %d undated of %d revisions", sv.Name, all, bins, w.Undated, w.Revisions)
	}
}

// TestBoxFacts: a data box's backups kept are its succeeded runs, and its
// failures are only those newer than its newest success (a later backup
// supersedes the notes before it); an unread box is unknown.
func TestBoxFacts(t *testing.T) {
	in, _, _ := everyKeyFleet(t)
	runs := map[string][]fleet.BackupRun{
		"a": {{Name: "1", Status: "succeeded"}, {Name: "2", Status: "failed", Reason: "the WAL archive did not answer"}},
		"b": {{Name: "1", Status: "failed", Reason: "b"}, {Name: "2", Status: "succeeded"}, {Name: "3", Status: "failed", Reason: "a"}},
	}
	in.Live.Box = func(svc, cfg, env string) (*fleet.BackupsView, error) {
		if r, ok := runs[cfg]; ok {
			return &fleet.BackupsView{Runs: r, Pending: []fleet.PendingOperation{{Name: "r", Type: "restore"}, {Name: "b", Type: "backup"}}}, nil
		}
		return &fleet.BackupsView{Unread: "no reader"}, nil
	}
	for obj, want := range map[string][2]int{"svc/a": {1, 0}, "svc/b@prod": {1, 1}} {
		k, _ := facts.Compute(in, "databox.backupsKept", facts.Scope{Object: obj})
		f, _ := facts.Compute(in, "databox.failedSinceSuccess", facts.Scope{Object: obj})
		if k.Total != want[0] || f.Total != want[1] {
			t.Errorf("%s: kept %d failed %d, want %v", obj, k.Total, f.Total, want)
		}
	}
	if f, _ := facts.Compute(in, "databox.failedSinceSuccess", facts.Scope{Object: "svc/b"}); f.Rows[0] != "b" {
		t.Errorf("the newest failure is listed first: %v", f.Rows)
	}
	if f, _ := facts.Compute(in, "databox.backupsKept", facts.Scope{Object: "svc/c"}); f.Known {
		t.Errorf("an unread box is unknown: %+v", f)
	}
	// every operation but a backup asked and not done counts, once per environment it waits in
	if f, _ := facts.Compute(in, "databox.asked", facts.Scope{Object: "svc/a"}); !f.Known || f.Total == 0 || slices.Contains(f.Rows, "/b") {
		t.Errorf("databox.asked = %+v", f)
	}
}

// TestTeamDomains: a team's domains are its services' domains, most services first.
func TestTeamDomains(t *testing.T) {
	in, _, _ := everyKeyFleet(t)
	snap := in.Q.SnapshotForSerialization()
	for _, sv := range snap.Services {
		if sv.Owner.Team == "" || sv.BusinessDomain == "" {
			continue
		}
		f, err := facts.Compute(in, "team.domains", facts.Scope{Object: contract.Owner{Team: sv.Owner.Team}.KeyString()})
		if err != nil || !slices.Contains(f.Rows, sv.BusinessDomain) {
			t.Fatalf("team %s: %v %v, want %s among them", sv.Owner.Team, f.Rows, err, sv.BusinessDomain)
		}
		return
	}
	t.Fatal("no owned service with a domain")
}

// checkServicePlaces holds the service page's Targets fold to one population (RC12-unpaged-rows): the clusters its By
// cluster facet offers count, through service.targetsOn, every target once; the places By Stage and cluster lists count
// every target once, their state counts within them; and the observed environments name a target that is the service's.
func checkServicePlaces(t *testing.T, get pageFact, name string, targets int) {
	t.Helper()
	on := 0
	for _, c := range get("service.clusters", name).Rows {
		on += get("service.targetsOn", name+"@"+c).Total
	}
	if on != targets {
		t.Errorf("%s: its clusters count %d targets through service.targetsOn, service.targets %d", name, on, targets)
	}
	placed := 0
	for _, r := range get("service.placements", name).Rows {
		f := strings.Split(r, "\t")
		if len(f) != 8 {
			t.Fatalf("%s: placement row %q has %d fields", name, r, len(f))
		}
		n, _ := strconv.Atoi(f[4])
		nc, _ := strconv.Atoi(f[5])
		w, _ := strconv.Atoi(f[6])
		u, _ := strconv.Atoi(f[7])
		if n < 1 || nc+w+u > n || f[3] == "" {
			t.Errorf("%s: placement row %q", name, r)
		}
		placed += n
	}
	if placed != targets {
		t.Errorf("%s: its places count %d targets, service.targets %d", name, placed, targets)
	}
	all := get("service.targets", name).Rows
	for _, r := range get("service.environmentsObserved", name).Rows {
		if f := strings.Split(r, "\t"); len(f) != 3 || f[0] == "" || !slices.Contains(all, f[2]) {
			t.Errorf("%s: observed environment row %q names no target of it", name, r)
		}
	}
}

// TestSourceNamespaces holds source.namespaces to every namespace each source of the snapshot read, never the sources
// read's list capped at fleet.MaxSourceNamespaces: the Namespaces fold of a source's page counts and pages these.
func TestSourceNamespaces(t *testing.T) {
	in, _, _ := everyKeyFleet(t)
	srcs := in.Q.SnapshotForSerialization().Sources
	if len(srcs) == 0 {
		t.Fatal("the fleet reads no source")
	}
	for _, src := range srcs {
		f, err := facts.Compute(in, "source.namespaces", facts.Scope{Object: src.ID})
		if err != nil || f.Total != len(src.Namespaces) {
			t.Errorf("%s: %d namespaces (%v), the source read %d", src.ID, f.Total, err, len(src.Namespaces))
		}
	}
	if f, _ := facts.Compute(in, "source.namespaces", facts.Scope{Object: "no-such-source"}); f.Total != 0 {
		t.Errorf("a source the snapshot holds not reads %d namespaces", f.Total)
	}
}
