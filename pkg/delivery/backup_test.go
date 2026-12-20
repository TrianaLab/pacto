package delivery

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// backupIn is an agent backing up invoices' database now in staging.
func backupIn(schema string, r *RestoreParams) PlanInput {
	in := restoreIn(schema, RestoreParams{}, NamespaceView{})
	in.Spec.Type, in.Spec.Params.Restore, in.RestoreTarget, in.Class = TypeBackup, r, nil, ClassAgent
	return in
}

// TestBackupHandsTheAdapterOneBackupChange: a backup of a configuration
// whose offering keeps a backup passes pacto.backup, asks no person of its
// own (it replaces nothing) and carries the one backup change.
func TestBackupHandsTheAdapterOneBackupChange(t *testing.T) {
	for name, r := range map[string]*RestoreParams{"named": {Configuration: "database"}, "the one kept": nil} {
		p := planOf(backupIn(pgRestoreSchema, r))
		if v := verdictOf(t, p, GateBackup); v.Result != Pass || len(p.Verdicts) != 1 || p.Floor.Human {
			t.Fatalf("%s: plan = %+v", name, p)
		}
		c := p.Provision.Changes[0]
		if c.Action != ProvisionBackup || c.Configuration != "database" || c.Restore != nil || c.Destructive {
			t.Fatalf("%s: change = %+v", name, c)
		}
	}
	if !HandsOffIntent(TypeBackup) {
		t.Fatal("a backup hands the adapter a signed intent")
	}
}

// TestBackupRefusedOrUnknown: a configuration whose offering keeps no
// backup is refused, and a running revision Pacto cannot tell asks a
// person.
func TestBackupRefusedOrUnknown(t *testing.T) {
	p := planOf(backupIn(pgSchema, &RestoreParams{Configuration: "database"}))
	if v := verdictOf(t, p, GateBackup); v.Result != Fail || v.Citation["code"] != string(refusal.BackupNotAllowed) || p.Predicted != PredictRejected {
		t.Fatalf("no backup kept: %+v", v)
	}
	// a configuration the running version lacks (the version that adds it is
	// not delivered yet) is a backup refusal of its own, which names the
	// version that runs and what to do, never a restore code or a cut digest
	p = planOf(backupIn(pgRestoreSchema, &RestoreParams{Configuration: "cache"}))
	if v := verdictOf(t, p, GateBackup); v.Citation["code"] != string(refusal.BackupNotAllowed) ||
		v.Message != "configuration cache is not in invoices 0.3.0, the version running in staging" ||
		v.Citation["next"] != "deliver the version that adds cache to staging first, then back it up" || strings.Contains(v.Message, "…") {
		t.Fatalf("not delivered: %+v", v)
	}
	in := backupIn(pgRestoreSchema, nil)
	in.RunningWhy = "no Pacto"
	p = planOf(in)
	if v := verdictOf(t, p, GateBackup); v.Result != Unknown || !p.Floor.Human || p.Floor.Decision != AcceptUnknown ||
		!strings.HasPrefix(p.Question, "Back up the data of invoices now. pacto.backup: ") {
		t.Fatalf("unknown: %+v", p)
	}
}

// TestBackupStaleOrSnapshot: a stale plan digest is refused and a backup
// that names a snapshot is rejected before any gate.
func TestBackupStaleOrSnapshot(t *testing.T) {
	in := backupIn(pgRestoreSchema, nil)
	in.Spec.Params.PlanDigest = "sha256:0000000000000000"
	if v := verdictOf(t, planOf(in), GateBackup); v.Result != Fail || v.Citation["code"] != string(refusal.PlanStale) {
		t.Fatalf("stale: %+v", v)
	}
	p := planOf(backupIn(pgRestoreSchema, &RestoreParams{Snapshot: "nightly"}))
	if p.Predicted != PredictRejected || !strings.HasPrefix(p.Conflicts[0], "NoBackup") {
		t.Fatalf("snapshot: %+v", p)
	}
}

// TestAssemblePlanInputBackup: a backup reads the revision running, never
// the target namespace a restore reads.
func TestAssemblePlanInputBackup(t *testing.T) {
	to := consumer(c2, "", offeringRef(c3, pgRestoreSchema, true))
	stage := StageObject{Metadata: ObjectMeta{Namespace: "team-billing", Name: "invoices-staging"},
		Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}, Status: StageStatus{Pointer: dA}}
	src := &fakeSources{to: Revision{Digest: dA, ContractRef: to.ContractRef}, contracts: map[string]Revision{to.ContractRef: to}}
	spec := OperationSpec{Type: TypeBackup, Facet: FacetRestore, Params: Params{To: to.ContractRef, Restore: &RestoreParams{Configuration: "database"}}}
	in, err := AssemblePlanInput(context.Background(), src, spec, stage, ClassHuman, now, false)
	if err != nil || in.Running != to.ContractRef || in.RestoreTarget != nil {
		t.Fatalf("got %+v %v", in, err)
	}
}

// TestBackupReader: Day2Facts' runs read as fleet runs, a failed backup a
// failed run with why, and the point-in-time window as days; runs Pacto
// could not read, or a read that fails, is the error.
func TestBackupReader(t *testing.T) {
	days := int32(7)
	logs := []fleet.ContinuousLog{{Name: "shop-db", Days: 7, Since: "2026-12-10T00:00:00Z"}}
	facts := Day2Facts{Runs: []Backup{{Name: "a", Kind: "VolumeSnapshot", Taken: "2026-12-14T02:00:00Z"}, {Name: "b", Kind: "VolumeSnapshot", Failed: "no space"}}, PointInTimeDays: &days, Logs: logs}
	read := BackupReader(func(_ context.Context, ns, stage string) (Day2Facts, error) {
		if ns != "shop" || stage != "" {
			t.Fatalf("read %s %s", ns, stage)
		}
		return facts, nil
	})
	runs, n, err := read(context.Background(), "shop")
	want := []fleet.BackupRun{{Name: "a", Kind: "VolumeSnapshot", At: "2026-12-14T02:00:00Z", Status: fleet.BackupSucceeded},
		{Name: "b", Kind: "VolumeSnapshot", Status: fleet.BackupFailed, Reason: "no space"}}
	if err != nil || !reflect.DeepEqual(n, logs) || !reflect.DeepEqual(runs, want) {
		t.Fatalf("got %+v %v %v", runs, n, err)
	}
	if c := Completed(facts.Runs); len(c) != 1 || c[0].Name != "a" {
		t.Fatalf("completed %+v", c)
	}
	facts = Day2Facts{Runs: []Backup{}}
	if runs, n, err = read(context.Background(), "shop"); err != nil || n != nil || len(runs) != 0 {
		t.Fatalf("none: %+v %v %v", runs, n, err)
	}
	facts = Day2Facts{Why: "the backups: forbidden"}
	if _, _, err = read(context.Background(), "shop"); err == nil || err.Error() != "the backups: forbidden" {
		t.Fatalf("unread: %v", err)
	}
	failing := BackupReader(func(context.Context, string, string) (Day2Facts, error) { return Day2Facts{}, errors.New("no Stage") })
	if _, _, err = failing(context.Background(), "shop"); err == nil {
		t.Fatal("a failed read is the error")
	}
}

// TestBackupNamesWhatItProtects is cold test 12 C10: a backup that names
// the backup policy attached to a database is said as a backup of the
// database, never "a backup of backup"; a configuration nothing names is
// said as itself.
func TestBackupNamesWhatItProtects(t *testing.T) {
	rev := Revision{Bundle: &contract.Bundle{Contract: &contract.Contract{Configurations: []contract.Configuration{
		{Name: "postgresql", Values: map[string]any{"backup": "backup", "class": "small"}},
		{Name: "backup", Values: map[string]any{"schedule": "0 2 * * *"}},
		{Name: "cache"},
	}}}}
	for conf, want := range map[string]string{"backup": "postgresql", "cache": "cache", "postgresql": "postgresql"} {
		if got := protectedBy(rev, conf); got != want {
			t.Errorf("protectedBy(%q) = %q, want %q", conf, got, want)
		}
	}
	if got := protectedBy(Revision{}, "backup"); got != "backup" {
		t.Errorf("an unread revision: %q", got)
	}
	in := backupIn(pgRestoreSchema, &RestoreParams{Configuration: "database"})
	in.RunningWhy = "no Pacto"
	if p := planOf(in); !strings.HasPrefix(p.Question, "Back up database of invoices now. ") {
		t.Errorf("question %q", p.Question)
	}
}

// TestRestoreQuestionNamesTheData: a restore Pacto cannot judge asks about
// the data by its name and the service, never "configuration <name>"
// (cold test 12 C11), and one that names none asks about the service's data.
func TestRestoreQuestionNamesTheData(t *testing.T) {
	for conf, want := range map[string]string{"database": "Restore database of invoices from ", "": "Restore the data of invoices from "} {
		in := restoreIn(pgRestoreSchema, RestoreParams{}, NamespaceView{})
		in.Spec.Params.Restore.Configuration, in.RunningWhy = conf, "no Pacto"
		if p := planOf(in); !strings.HasPrefix(p.Question, want) {
			t.Errorf("%q: %q, want prefix %q", conf, p.Question, want)
		}
	}
}
