package delivery

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// pgRestoreSchema is pgSchema for an offering that restores snapshots and
// points in time, into the namespace the backup came from only.
var pgRestoreSchema = strings.Replace(pgSchema, `"additionalProperties":false,`,
	`"additionalProperties":false,"x-pacto-restore":["pointInTime","snapshot"],`, 1)

// restoreIn is a person restoring invoices' database from snapshot nightly
// in staging, into team-billing, which holds what view lists.
func restoreIn(schema string, r RestoreParams, view NamespaceView) PlanInput {
	to := consumer(c2, "", offeringRef(c3, schema, true))
	if r.Configuration == "" {
		r.Configuration = "database"
	}
	return PlanInput{
		Spec: OperationSpec{Type: TypeRestore, Stage: "invoices-staging", Facet: FacetRestore,
			Params: Params{To: to.ContractRef, Restore: &r}, Actor: Actor{User: "ana"}},
		Stage:     StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging", ApplyRef: ApplyRef{Name: "invoices"}},
		Status:    StageStatus{Level: LevelAutonomous},
		Namespace: "team-billing", To: to, Class: ClassHuman, Running: to.ContractRef, RestoreTarget: &view,
	}
}

// TestRestoreOverNonEmptyNamespaceNeedsPersonAndListsObjects (KB-S8-5): a
// restore into the namespace the backup came from replaces what runs
// there: Unknown with DestructiveNeedsPerson, every object listed, and the
// one restore change handed to the adapter.
func TestRestoreOverNonEmptyNamespaceNeedsPersonAndListsObjects(t *testing.T) {
	in := restoreIn(pgRestoreSchema, RestoreParams{Snapshot: "nightly"},
		NamespaceView{Exists: true, Objects: []string{"StatefulSet/invoices", "PersistentVolumeClaim/data-invoices-0"}})
	p := planOf(in)
	d := verdictOf(t, p, GateDestructive)
	if d.Result != Unknown || d.Citation["code"] != string(refusal.DestructiveNeedsPerson) || strings.Contains(d.Message, "StatefulSet/") {
		t.Fatalf("destructive = %+v", d)
	}
	// cold test 11 C11: what it replaces is built from the restore's target and mode, with no raw kinds
	if c := p.Provision.Changes[0]; c.Configuration == "" || d.Message != "restoring "+c.Configuration+" from backup nightly replaces the data in team-billing; the current data is snapshotted before anything changes, so you can go back to it" {
		t.Fatalf("destructive message = %q", d.Message)
	}
	if v := verdictOf(t, p, GateRestore); v.Result != Pass {
		t.Fatalf("restore = %+v", v)
	}
	if !p.Floor.Human || p.Predicted != PredictHeld || !strings.Contains(p.Question, "from backup nightly into team-billing, replacing the data invoices reads there.") {
		t.Fatalf("plan = %+v", p)
	}
	c := p.Provision.Changes[0]
	if c.Action != ProvisionRestore || c.Restore.TargetNamespace != "team-billing" || c.Restore.Snapshot != "nightly" || len(c.Replaces) != 2 {
		t.Fatalf("change = %+v", c)
	}
}

// TestRestoreUnreadableTargetIsUnknown: a target Pacto cannot read is
// unknown, never a pass.
func TestRestoreUnreadableTargetIsUnknown(t *testing.T) {
	p := planOf(restoreIn(pgRestoreSchema, RestoreParams{}, NamespaceView{Exists: true, Why: "forbidden"}))
	if v := verdictOf(t, p, GateRestore); v.Result != Unknown || !strings.Contains(v.Message, "forbidden") {
		t.Fatalf("restore = %+v", v)
	}
	if !p.Floor.Human || p.Floor.Decision != AcceptUnknown {
		t.Fatalf("floor = %+v", p.Floor)
	}
}

// TestRestoreTargetBounds (KB-S8-5): another existing namespace is
// refused; a new one is allowed only when a person names it, and only on
// an offering that restores into another namespace.
func TestRestoreTargetBounds(t *testing.T) {
	nsSchema := strings.Replace(pgRestoreSchema, `"x-pacto-restore":["pointInTime","snapshot"]`, `"x-pacto-restore":["namespace","snapshot"]`, 1)
	for _, tc := range []struct {
		name   string
		schema string
		class  ActorClass
		view   NamespaceView
		want   Result
	}{
		{"existing other namespace", nsSchema, ClassHuman, NamespaceView{Exists: true}, Fail},
		{"new namespace by a person", nsSchema, ClassHuman, NamespaceView{}, Pass},
		{"new namespace by an agent", nsSchema, ClassAgent, NamespaceView{}, Fail},
		{"offering restores in place only", pgRestoreSchema, ClassHuman, NamespaceView{}, Fail},
	} {
		in := restoreIn(tc.schema, RestoreParams{TargetNamespace: "billing-restore"}, tc.view)
		in.Class = tc.class
		v := verdictOf(t, planOf(in), GateRestore)
		if v.Result != tc.want || tc.want == Fail && v.Citation["code"] != string(refusal.RestoreNotAllowed) {
			t.Errorf("%s: restore = %+v", tc.name, v)
		}
	}
	in := restoreIn(pgRestoreSchema, RestoreParams{Configuration: "cache"}, NamespaceView{Exists: true})
	if v := verdictOf(t, planOf(in), GateRestore); v.Message != "configuration cache is not in invoices 0.3.0, the version running in staging" ||
		v.Citation["next"] != "deliver the version that adds cache to staging first, then restore it" {
		t.Errorf("not delivered: restore = %+v", v)
	}
	// a configuration the running version declares with no offering
	in = restoreIn(pgRestoreSchema, RestoreParams{Configuration: "app"}, NamespaceView{Exists: true})
	in.To.Bundle.Contract.Configurations = append(in.To.Bundle.Contract.Configurations, contract.Configuration{Name: "app"})
	if v := verdictOf(t, planOf(in), GateRestore); v.Citation["code"] != string(refusal.RestoreNotAllowed) || !strings.HasPrefix(v.Message, "configuration app names no offering in ") {
		t.Errorf("no offering: restore = %+v", v)
	}
}

// TestRestoreSourceTheOfferingDoesNotOffer: a point in time on an offering
// that keeps only snapshots, or any restore of one that keeps no backup, is
// refused with RestoreNotAllowed.
func TestRestoreSourceTheOfferingDoesNotOffer(t *testing.T) {
	snapOnly := strings.Replace(pgRestoreSchema, `["pointInTime","snapshot"]`, `["snapshot"]`, 1)
	for name, in := range map[string]PlanInput{
		"point in time": restoreIn(snapOnly, RestoreParams{PointInTime: "2026-11-30T10:00:00Z"}, NamespaceView{Exists: true}),
		"no backup":     restoreIn(pgSchema, RestoreParams{}, NamespaceView{Exists: true}),
		"snapshot":      restoreIn(strings.Replace(pgRestoreSchema, `["pointInTime","snapshot"]`, `["pointInTime"]`, 1), RestoreParams{Snapshot: "nightly"}, NamespaceView{Exists: true}),
	} {
		p := planOf(in)
		if v := verdictOf(t, p, GateRestore); v.Result != Fail || v.Citation["code"] != string(refusal.RestoreNotAllowed) || p.Predicted != PredictRejected {
			t.Errorf("%s: restore = %+v, predicted %s", name, v, p.Predicted)
		}
	}
}

// TestRestoreRefusedBeforeGates: a restore that names no configuration,
// both a snapshot and a point in time or a time that is no RFC 3339 is
// rejected before any gate.
func TestRestoreRefusedBeforeGates(t *testing.T) {
	for _, r := range []RestoreParams{
		{Configuration: "database", Snapshot: "a", PointInTime: "2026-11-30T10:00:00Z"},
		{Configuration: "database", PointInTime: "yesterday"},
		{Configuration: "database", TargetNamespace: "Not_A_Label"},
	} {
		in := restoreIn(pgRestoreSchema, r, NamespaceView{})
		if p := planOf(in); p.Predicted != PredictRejected || !strings.HasPrefix(p.Conflicts[0], "NoRestore") {
			t.Errorf("%+v: plan = %+v", r, p)
		}
	}
	in := restoreIn(pgRestoreSchema, RestoreParams{}, NamespaceView{})
	in.Spec.Params.Restore = nil
	if p := planOf(in); p.Predicted != PredictRejected || !strings.HasPrefix(p.Conflicts[0], "NoRestore") {
		t.Errorf("no restore: plan = %+v", p)
	}
}

// TestRestoreNamesNoConfiguration: a restore that names no configuration
// restores the one whose offering keeps a backup; with none, it is refused.
func TestRestoreNamesNoConfiguration(t *testing.T) {
	in := restoreIn(pgRestoreSchema, RestoreParams{}, NamespaceView{Exists: true})
	in.Spec.Params.Restore.Configuration = ""
	p := planOf(in)
	if v := verdictOf(t, p, GateRestore); v.Result != Pass || p.Provision == nil || p.Provision.Changes[0].Configuration != "database" {
		t.Fatalf("restore = %+v, plan %+v", v, p.Provision)
	}
	in = restoreIn(pgSchema, RestoreParams{}, NamespaceView{Exists: true})
	in.Spec.Params.Restore.Configuration = ""
	if v := verdictOf(t, planOf(in), GateRestore); v.Result != Fail || v.Citation["code"] != string(refusal.RestoreNotAllowed) {
		t.Fatalf("no backup kept: restore = %+v", v)
	}
	// two configurations keep a backup: the person names one
	in = restoreIn(pgRestoreSchema, RestoreParams{}, NamespaceView{Exists: true})
	cache := offeringRef(c3, pgRestoreSchema, true)
	cache.Name = "cache"
	in.To = consumer(c2, "", offeringRef(c3, pgRestoreSchema, true), cache)
	in.Running, in.Spec.Params.To, in.Spec.Params.Restore.Configuration = in.To.ContractRef, in.To.ContractRef, ""
	if v := verdictOf(t, planOf(in), GateRestore); v.Result != Fail || v.Citation["code"] != string(refusal.ParameterRequired) {
		t.Fatalf("several kept: restore = %+v", v)
	}
	// a To Pacto cannot read cannot say which configuration keeps one
	in = restoreIn(pgRestoreSchema, RestoreParams{}, NamespaceView{Exists: true})
	in.To, in.Spec.Params.Restore.Configuration = Revision{ContractRef: in.To.ContractRef, Err: "registry down"}, ""
	if v := verdictOf(t, planOf(in), GateRestore); v.Result != Unknown {
		t.Fatalf("unread: restore = %+v", v)
	}
}

// TestRestoreChangeUnknownOrRefused: a running revision Pacto cannot tell
// or a To it cannot read is unknown; a To that is not running, or a
// configuration that names no offering, is refused.
func TestRestoreChangeUnknownOrRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*PlanInput)
		want Result
		code refusal.Code
	}{
		{"running unknown", func(in *PlanInput) { in.RunningWhy = "no Pacto" }, Unknown, ""},
		{"not running", func(in *PlanInput) { in.Running = "reg.example/other@" + c1 }, Fail, refusal.ProvisionNotRunning},
		{"to unread", func(in *PlanInput) { in.To = Revision{ContractRef: in.To.ContractRef, Err: "registry down"} }, Unknown, ""},
		{"no offering", func(in *PlanInput) { in.Spec.Params.Restore.Configuration = "cache" }, Fail, refusal.RestoreNotAllowed},
	} {
		in := restoreIn(pgRestoreSchema, RestoreParams{}, NamespaceView{Exists: true})
		tc.edit(&in)
		v := verdictOf(t, planOf(in), GateRestore)
		if v.Result != tc.want || tc.code != "" && v.Citation["code"] != string(tc.code) {
			t.Errorf("%s: restore = %+v", tc.name, v)
		}
	}
}

// TestAssemblePlanInputRestore: a restore reads the revision running in
// the Stage's environment, its To only when it is that one, and the
// target namespace; with the running revision unknown it says why.
func TestAssemblePlanInputRestore(t *testing.T) {
	to := consumer(c2, "", offeringRef(c3, pgRestoreSchema, true))
	stage := StageObject{Metadata: ObjectMeta{Namespace: "team-billing", Name: "invoices-staging"},
		Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}, Status: StageStatus{Pointer: dA}}
	src := &fakeSources{to: Revision{Digest: dA, ContractRef: to.ContractRef}, contracts: map[string]Revision{to.ContractRef: to},
		namespace: NamespaceView{Exists: true, Objects: []string{"Deployment/invoices"}}}
	spec := OperationSpec{Type: TypeRestore, Facet: FacetRestore, Params: Params{To: to.ContractRef, Restore: &RestoreParams{Configuration: "database"}}}
	in, err := AssemblePlanInput(context.Background(), src, spec, stage, ClassHuman, now, false)
	if err != nil || in.Running != to.ContractRef || in.To.Bundle != to.Bundle || in.RestoreTarget == nil || len(in.RestoreTarget.Objects) != 1 {
		t.Fatalf("running: got %+v %v", in, err)
	}
	stage.Status = StageStatus{}
	src.read, src.pactosErr = nil, errors.New("forbidden")
	in, _ = AssemblePlanInput(context.Background(), src, spec, stage, ClassHuman, now, false)
	if !strings.Contains(in.RunningWhy, "could not be listed: "+refusal.CauseInVerdict) || in.RunningCause != "forbidden" || in.To.Bundle != nil || len(src.read) != 0 {
		t.Fatalf("unknown: got why %q, cause %q, to %+v, read %v", in.RunningWhy, in.RunningCause, in.To, src.read)
	}
	if v := PlanFor(context.Background(), in).Verdicts; len(v) == 0 || !slices.ContainsFunc(v, func(v Verdict) bool { return v.Gate == GateRestore && v.Cause == "forbidden" }) {
		t.Fatalf("the restore verdict carries no cause: %+v", v)
	}
	// A restricted remote caller reads the listing failure in fixed words
	// (sec-c p12 fixI).
	src.pactosErr = errors.New("dial tcp 10.0.0.1:443: connection refused")
	in, _ = AssemblePlanInput(refusal.Remote(context.Background()), src, spec, stage, ClassHuman, now, false)
	if strings.Contains(in.RunningWhy, "10.0.0.1") || in.RunningCause != refusal.CauseHidden {
		t.Fatalf("remote: got why %q", in.RunningWhy)
	}
}

// TestRestorePlanDigestIgnoresWhatEachReaderSees: what a restore replaces
// is shown, never bound, so a client and the promoter that read the target
// differently agree on the digest the approval covers.
func TestRestorePlanDigestIgnoresWhatEachReaderSees(t *testing.T) {
	a := planOf(restoreIn(pgRestoreSchema, RestoreParams{}, NamespaceView{Exists: true, Objects: []string{"Deployment/x"}}))
	b := planOf(restoreIn(pgRestoreSchema, RestoreParams{}, NamespaceView{Exists: true}))
	if ProvisionPlanDigest(a.Provision.Changes) != ProvisionPlanDigest(b.Provision.Changes) {
		t.Fatal("the plan digest binds what the reader saw")
	}
	in := restoreIn(pgRestoreSchema, RestoreParams{Snapshot: "other"}, NamespaceView{Exists: true})
	in.Spec.Params.PlanDigest = ProvisionPlanDigest(a.Provision.Changes)
	if v := verdictOf(t, planOf(in), GateRestore); v.Result != Fail || v.Citation["code"] != string(refusal.PlanStale) {
		t.Fatalf("a different restore under the old digest = %+v", v)
	}
}

// TestRestoreUndoIsAnotherRestore: undoing a restore is restoring an
// earlier backup, never a pointer move.
func TestRestoreUndoIsAnotherRestore(t *testing.T) {
	op := &OperationObject{Metadata: ObjectMeta{Name: "r1", Namespace: "team-billing"}, Spec: OperationSpec{Type: TypeRestore}}
	if u, req := UndoOf(op, false, nil); req != nil || !strings.Contains(u.Note, "--type restore") {
		t.Fatalf("undo = %+v %+v", u, req)
	}
}

// TestRestoreReadsTheBackupInventory (cold test 10 B2): the restore gate
// reads the inventory the restore dialog lists (fleet.BoxRuns): with no
// completed backup of the box a restore from a backup fails with "no
// backup to restore from", a snapshot outside the box's backups fails, a
// point in time is judged against the box's recovery record (cold test 11
// B3: before the database existed, outside its log or with no log is
// refused), an inventory not read is not judged and one that could not be
// read is unknown.
func TestRestoreReadsTheBackupInventory(t *testing.T) {
	mine := Backup{Name: "invoices-database-staging-0600", Kind: "Backup.postgresql.cnpg.io", Taken: "2026-12-18T06:00:00Z"}
	failed := Backup{Name: "invoices-database-staging-0500", Kind: "Backup.postgresql.cnpg.io", Failed: "no WAL"}
	other := Backup{Name: "orders-database-staging-0600", Kind: "Backup.postgresql.cnpg.io"}
	logs := []fleet.ContinuousLog{{Name: "invoices-database-staging", Days: 7, Since: "2026-12-18T04:00:00Z"}, {Name: "orders-database-staging", Days: 30}}
	for _, tc := range []struct {
		name string
		r    RestoreParams
		inv  *BackupInventory
		want Result
		msg  string
	}{
		{"none", RestoreParams{}, &BackupInventory{Runs: []Backup{failed, other}}, Fail, "no backup to restore from"},
		{"newest", RestoreParams{}, &BackupInventory{Runs: []Backup{mine}}, Pass, ""},
		{"snapshot listed", RestoreParams{Snapshot: mine.Name}, &BackupInventory{Runs: []Backup{mine}}, Pass, ""},
		{"snapshot not listed", RestoreParams{Snapshot: "nightly"}, &BackupInventory{Runs: []Backup{mine}}, Fail, "no backup nightly to restore from"},
		{"point in time", RestoreParams{PointInTime: "2026-12-18T05:00:00Z"}, &BackupInventory{Logs: logs}, Pass, ""},
		{"before created", RestoreParams{PointInTime: "2026-12-17T05:00:00Z"}, &BackupInventory{Logs: logs}, Fail, "pointInTime: The configuration database cannot return to 2026-12-17T05:00:00Z: the earliest moment it can return to is 2026-12-18T04:00:00Z"},
		{"after now", RestoreParams{PointInTime: "2026-12-18T09:00:00Z"}, &BackupInventory{Logs: logs}, Fail, "the latest moment it can return to is 2026-12-18T08:00:00Z"},
		{"no log of its own", RestoreParams{PointInTime: "2026-12-18T05:00:00Z"}, &BackupInventory{Runs: []Backup{mine}, Logs: logs[1:]}, Fail, "point-in-time restore needs a backup bucket"},
		{"not read", RestoreParams{}, nil, Pass, ""},
		{"unreadable", RestoreParams{}, &BackupInventory{Why: "forbidden"}, Unknown, "could not read the backups of database"},
	} {
		in := restoreIn(pgRestoreSchema, tc.r, NamespaceView{Exists: true})
		in.Backups, in.Now = tc.inv, time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
		v := verdictOf(t, planOf(in), GateRestore)
		if v.Result != tc.want || !strings.Contains(v.Message, tc.msg) || strings.Contains(v.Message, "forbidden") {
			t.Errorf("%s: restore = %+v", tc.name, v)
		}
	}
	// a gate with no clock cannot judge a point in time, and says so
	in := restoreIn(pgRestoreSchema, RestoreParams{PointInTime: "2026-12-18T05:00:00Z"}, NamespaceView{Exists: true})
	in.Backups = &BackupInventory{Logs: logs}
	if v := verdictOf(t, planOf(in), GateRestore); v.Result != Unknown || !strings.Contains(v.Message, "cannot tell the time") {
		t.Fatalf("no clock: %+v", v)
	}
}

// TestRestoreReadsThePolicyBackups: a backup the box's backup policy took
// (a configuration its values name) is a backup of the box, as the
// restore dialog lists it.
func TestRestoreReadsThePolicyBackups(t *testing.T) {
	in := restoreIn(strings.Replace(pgRestoreSchema, `"additionalProperties":false,`, "", 1), RestoreParams{}, NamespaceView{Exists: true})
	c := in.To.Bundle.Contract
	c.Configurations[0].Values["backup"] = "nightly"
	c.Configurations = append(c.Configurations, contract.Configuration{Name: "nightly"})
	in.Backups = &BackupInventory{Runs: []Backup{{Name: "invoices-nightly-staging-0200", Kind: "Backup.velero.io"}}}
	if v := verdictOf(t, planOf(in), GateRestore); v.Result != Pass {
		t.Fatalf("restore = %+v", v)
	}
}

// TestReadBackups: the inventory through sources that list backups, why
// when they fail, and nil from sources that list none.
func TestReadBackups(t *testing.T) {
	if inv := ReadBackups(context.Background(), &fakeSources{}, "ns"); inv != nil {
		t.Fatalf("sources that list no backups: %+v", inv)
	}
	ok := backupLister{runs: []Backup{{Name: "a"}}, logs: []fleet.ContinuousLog{{Name: "a", Days: 7}}}
	if inv := ReadBackups(context.Background(), ok, "ns"); inv == nil || len(inv.Runs) != 1 || len(inv.Logs) != 1 || inv.Why != "" {
		t.Fatalf("listed: %+v", inv)
	}
	if inv := ReadBackups(context.Background(), backupLister{err: errors.New("forbidden")}, "ns"); inv == nil || inv.Why != "forbidden" {
		t.Fatalf("failed: %+v", inv)
	}
	if inv := ReadBackups(context.Background(), backupLister{logErr: errors.New("no clusters")}, "ns"); inv == nil || inv.Why != "no clusters" {
		t.Fatalf("logs failed: %+v", inv)
	}
}

// backupLister is a BackupSource answering runs or err.
type backupLister struct {
	runs   []Backup
	logs   []fleet.ContinuousLog
	err    error
	logErr error
}

func (b backupLister) Backups(context.Context, string) ([]Backup, error) { return b.runs, b.err }

func (b backupLister) ContinuousLogs(context.Context, string) ([]fleet.ContinuousLog, error) {
	return b.logs, b.logErr
}

// TestRestoreUnreadOfferingIsPlainWords (cold test 10 B4): an offering
// Pacto could not read is said in plain words, with the resolver's error
// kept as the verdict's cause.
func TestRestoreUnreadOfferingIsPlainWords(t *testing.T) {
	for _, conf := range []string{"database", ""} {
		in := restoreIn(pgRestoreSchema, RestoreParams{}, NamespaceView{Exists: true})
		in.Spec.Params.Restore.Configuration = conf
		in.To.ConfigRefs = nil
		in.To.Err = "no embedded bundle"
		in.To.Bundle = nil
		v := verdictOf(t, planOf(in), GateRestore)
		if v.Result != Unknown || !strings.HasPrefix(v.Message, "Pacto could not read") || strings.Contains(v.Message, "embedded") || !strings.Contains(v.Cause, "no embedded bundle") {
			t.Errorf("%q: restore = %+v", conf, v)
		}
	}
}

// TestRestoreThroughABoundAdapterHandsOff: a restore of a configuration whose
// offering implements an interface carries the adapter and Composition the
// offering binds in the environment, so the intent of the approved restore
// renders as planned and the adapter is handed it (no "another adapter"
// refusal for an approval that named none).
func TestRestoreThroughABoundAdapterHandsOff(t *testing.T) {
	ref := cnpgByDefault(t, c3, cnpgFixture(t))
	fsys := ref.OfferingFS.(fstest.MapFS)
	schema := strings.Replace(string(fsys["configuration/schema.json"].Data), `"additionalProperties": false,`,
		`"additionalProperties": false, "x-pacto-restore": ["snapshot"],`, 1)
	fsys["configuration/schema.json"] = &fstest.MapFile{Data: []byte(schema)}
	to := consumer(c2, "", ref)
	in := restoreIn(pgRestoreSchema, RestoreParams{Snapshot: "nightly"}, NamespaceView{Exists: true})
	in.To, in.Spec.Params.To, in.Running = to, to.ContractRef, to.ContractRef
	p := planOf(in)
	if p.Provision == nil || len(p.Provision.Changes) != 1 {
		t.Fatalf("plan = %+v", p)
	}
	c := p.Provision.Changes[0]
	if c.Adapter != cnpgRepo || c.AdapterDigest != cnpgDigest || c.Class != "postgresql-cloudnativepg-small" {
		t.Fatalf("restore change = %+v", c)
	}
	op := OperationObject{Metadata: ObjectMeta{Name: "r1", Namespace: "team-billing"},
		Spec:   OperationSpec{Type: TypeRestore, Stage: "invoices-staging", Params: Params{To: to.ContractRef, PlanDigest: ProvisionPlanDigest(p.Provision.Changes)}},
		Status: OperationStatus{Plan: &p}}
	if _, err := ProvisionIntentOf("c1", ServiceRef{Name: "invoices"}, op, to, ""); err != nil {
		t.Fatalf("the approved restore owes no intent: %v", err)
	}
}
