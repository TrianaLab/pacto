package delivery

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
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
	if d.Result != Unknown || d.Citation["code"] != string(refusal.DestructiveNeedsPerson) ||
		!strings.Contains(d.Message, "StatefulSet/invoices, PersistentVolumeClaim/data-invoices-0") {
		t.Fatalf("destructive = %+v", d)
	}
	if v := verdictOf(t, p, GateRestore); v.Result != Pass {
		t.Fatalf("restore = %+v", v)
	}
	if !p.Floor.Human || p.Predicted != PredictHeld || !strings.Contains(p.Question, "replacing StatefulSet/invoices") {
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
}

// TestRestoreSourceTheOfferingDoesNotOffer: a point in time on an offering
// that keeps only snapshots, or any restore of one that keeps no backup, is
// refused with RestoreNotAllowed.
func TestRestoreSourceTheOfferingDoesNotOffer(t *testing.T) {
	snapOnly := strings.Replace(pgRestoreSchema, `["pointInTime","snapshot"]`, `["snapshot"]`, 1)
	for name, in := range map[string]PlanInput{
		"point in time": restoreIn(snapOnly, RestoreParams{PointInTime: "2026-11-30T10:00:00Z"}, NamespaceView{Exists: true}),
		"no backup":     restoreIn(pgSchema, RestoreParams{}, NamespaceView{Exists: true}),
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
