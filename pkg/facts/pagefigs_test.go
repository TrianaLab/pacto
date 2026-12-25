package facts_test

import (
	"slices"
	"testing"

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
		d, err := q.EntityDetail(fleet.KindRevision, string(k))
		if err != nil || d.Revision == nil {
			continue
		}
		r := d.Revision
		revs++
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
	}
	for _, sv := range snap.Services {
		if sv.Template || svcs >= 20 {
			continue
		}
		d, err := q.EntityDetail(fleet.KindService, string(sv.Key))
		if err != nil || d.Service == nil {
			continue
		}
		svcs++
		if f := get("service.targets", sv.Name); f.Total != d.Service.Deployments.Total {
			t.Errorf("service.targets %s = %d, deployments %d", sv.Name, f.Total, d.Service.Deployments.Total)
		}
		if f := get("service.sources", sv.Name); f.Total != d.Service.Sources.Total {
			t.Errorf("service.sources %s = %d, sources %d", sv.Name, f.Total, d.Service.Sources.Total)
		}
		obs, none := get("service.environmentsObserved", sv.Name).Total, get("service.targetsNoEnvironment", sv.Name).Total
		if (obs == 0 && none == 0) != (d.Service.Deployments.Total == 0) {
			t.Errorf("%s: %d observed environments and %d targets without one over %d targets", sv.Name, obs, none, d.Service.Deployments.Total)
		}
		for _, tk := range sv.Targets {
			td, err := q.EntityDetail(fleet.KindTarget, string(tk))
			if err != nil || td.Target == nil {
				continue
			}
			targets++
			if f := get("target.findings", string(tk)); f.Total != td.Target.Findings.Total {
				t.Errorf("target.findings %s = %d, the detail lists %d", tk, f.Total, td.Target.Findings.Total)
			}
			if e, w, all := get("target.errors", string(tk)).Total, get("target.warnings", string(tk)).Total, get("target.findings", string(tk)).Total; e+w > all {
				t.Errorf("%s: %d errors + %d warnings over %d findings", tk, e, w, all)
			}
		}
		// the strip's marks list every breaking and held revision: the history facts count the same ones
		w, err := q.History(fleet.HistoryQuery{Service: string(sv.Key)})
		if err != nil {
			continue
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
		f, err := facts.Compute(in, "team.domains", facts.Scope{Object: "team:" + sv.Owner.Team})
		if err != nil || !slices.Contains(f.Rows, sv.BusinessDomain) {
			t.Fatalf("team %s: %v %v, want %s among them", sv.Owner.Team, f.Rows, err, sv.BusinessDomain)
		}
		return
	}
	t.Fatal("no owned service with a domain")
}
