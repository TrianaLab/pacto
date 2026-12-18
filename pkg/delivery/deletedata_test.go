package delivery

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// kept is what the postgresql of invoices' database composed in staging.
var kept = []string{"Secret/invoices-database-staging-app", "Cluster.postgresql.cnpg.io/invoices-database-staging"}

// TestRetireSaysWhatItKeeps: retiring a stateful offering keeps its data on
// purpose, and the plan says exactly what: the objects the provider's
// newest report says the resource composes, on the change, in the
// destructive verdict and in a DataKept note naming the delete-data that
// removes them. What it keeps is shown, never bound.
func TestRetireSaysWhatItKeeps(t *testing.T) {
	in := provisionIn(consumer(c1, "", offeringRef(c3, pgSchema, true)), consumer(c2, ""))
	r := reportOf("invoices", "team-billing/invoices-database-staging")
	r.Kind, r.Name, r.Environment, r.Composed = "configuration", "database", "staging", kept
	older := r
	older.ObservedAt, older.Composed = now.Add(-time.Minute), []string{"Secret/gone"}
	other := r
	other.Name = "cache"
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{other, older, r}
	p := planOf(in)
	c := p.Provision.Changes[0]
	if c.Action != ProvisionDelete || c.DeletionPolicy != DeletionOrphan || !slices.Equal(c.Kept, kept) {
		t.Fatalf("change = %+v", c)
	}
	want := strings.Join(kept, ", ") + " in team-billing"
	if d := verdictOf(t, p, GateDestructive); !strings.Contains(d.Message, "keeps "+want) {
		t.Fatalf("destructive = %+v", d)
	}
	n := p.Provision.Notes[0]
	if n.Code != string(refusal.DataKept) || n.Configuration != "database" || !strings.Contains(n.Message, want) ||
		n.Next != "pacto delivery plan -n team-billing --stage invoices-staging --type delete-data --configuration database, then a person approves it" {
		t.Fatalf("note = %+v", n)
	}
	shown := c
	shown.Kept = nil
	if ProvisionPlanDigest([]ProvisionChange{c}) != ProvisionPlanDigest([]ProvisionChange{shown}) {
		t.Fatal("the plan digest binds what the delete keeps")
	}
	// With no report the plan still says it keeps every composed object.
	pp := PlanProvision(ProvisionInput{Environment: "staging", Namespace: "team-billing", Service: ServiceRef{Name: "invoices"},
		From: consumer(c1, "", offeringRef(c3, pgSchema, true)), To: consumer(c2, "")})
	if n := pp.Notes[0]; len(pp.Changes[0].Kept) != 0 || !strings.Contains(n.Message, "every object invoices-database-staging composed") || n.Next == "" ||
		strings.Contains(n.Next, "-n team-billing") {
		t.Fatalf("no report: %+v", pp)
	}
}

// TestRetireKeepsWhatAnOlderRevisionsReportSays: a resource unchanged since
// an older revision keeps that revision's report, which the snapshot no
// longer holds; the plan reads it from the signed reports beside it, newest
// first, and skips an unsigned or stale one.
func TestRetireKeepsWhatAnOlderRevisionsReportSays(t *testing.T) {
	in := provisionIn(consumer(c1, "", offeringRef(c3, pgSchema, true)), consumer(c2, ""))
	in.Snapshot.Provisioning = nil
	older := keptReport(evidence.PhaseReady, now.Add(-2*time.Minute), "Secret/gone")
	unsigned := keptReport(evidence.PhaseReady, now, "Secret/unsigned")
	unsigned.Verified = false
	stale := keptReport(evidence.PhaseReady, now.Add(-48*time.Hour), "Secret/stale")
	in.Provisioned = []fleet.RawProvisioning{older, keptReport(evidence.PhaseReady, now.Add(-time.Minute), kept...), unsigned, stale}
	if c := planOf(in).Provision.Changes[0]; !slices.Equal(c.Kept, kept) {
		t.Fatalf("kept = %v, want %v", c.Kept, kept)
	}
}

// deleteDataIn is a person deleting what retiring invoices' database kept
// in staging, with reports as the Evidence Server answers them.
func deleteDataIn(reports ...fleet.RawProvisioning) PlanInput {
	return PlanInput{
		Spec: OperationSpec{Type: TypeDeleteData, Stage: "invoices-staging", Facet: FacetRestore,
			Params: Params{DeleteData: &DeleteDataParams{Configuration: "database"}}, Actor: Actor{User: "ana"}},
		Stage:     StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging", ApplyRef: ApplyRef{Name: "invoices"}},
		Status:    StageStatus{Level: LevelAutonomous},
		Namespace: "team-billing", Class: ClassHuman, Provisioned: reports,
	}
}

// keptReport is the adapter's signed report on invoices' database in
// staging, at phase, listing composed.
func keptReport(phase evidence.ProvisionPhase, at time.Time, composed ...string) fleet.RawProvisioning {
	return fleet.RawProvisioning{Service: "invoices", Kind: "configuration", Name: "database", Environment: "staging",
		Provider: "postgresql", ExternalRef: "PostgreSQL team-billing/invoices-database-staging", Phase: string(phase),
		Outcome: string(evidence.Observed), Verified: true, ObservedAt: at, Composed: composed,
		ContractRef: "oci://reg.example/pactos/invoices@" + c1}
}

// TestDeleteDataDeletesExactlyWhatTheRetireKept: the plan's one change
// lists what the newest signed report says the retire kept, about the
// revision that report is about; a person always decides, and an agent
// may only propose it.
func TestDeleteDataDeletesExactlyWhatTheRetireKept(t *testing.T) {
	p := planOf(retireKeptIn())
	c := p.Provision.Changes[0]
	if c.Action != ProvisionDeleteData || !slices.Equal(c.Kept, kept) || c.Name != "invoices-database-staging" || c.Namespace != "team-billing" ||
		c.Kind != "PostgreSQL" || c.Offering != "postgresql" || !c.Destructive || p.Provision.Revision != "oci://reg.example/pactos/invoices@"+c1 {
		t.Fatalf("plan = %+v", p.Provision)
	}
}

// retireKeptIn is a delete-data reading an older report, a newer unsigned
// one and the newest signed retire, which kept kept.
func retireKeptIn() PlanInput {
	unsigned := keptReport(evidence.PhaseDeleting, now.Add(time.Hour), "Secret/forged")
	unsigned.Verified = false
	return deleteDataIn(keptReport(evidence.PhaseReady, now.Add(-time.Hour), "Secret/old"), unsigned, keptReport(evidence.PhaseDeleting, now, kept...))
}

// TestDeleteDataNeedsAPerson: the plan for what the retire kept passes its
// gate yet always waits for a person; an agent may only propose it, and an
// approval for other objects is stale.
func TestDeleteDataNeedsAPerson(t *testing.T) {
	in := retireKeptIn()
	p := planOf(in)
	if v := verdictOf(t, p, GateDeleteData); v.Result != Pass {
		t.Fatalf("delete-data = %+v", v)
	}
	if d := verdictOf(t, p, GateDestructive); d.Result != Unknown || d.Citation["code"] != string(refusal.DestructiveNeedsPerson) || !strings.Contains(d.Message, strings.Join(kept, ", ")) {
		t.Fatalf("destructive = %+v", d)
	}
	if !p.Floor.Human || p.Floor.Decision != Approve || p.Predicted != PredictHeld || !strings.Contains(p.Question, "cannot be undone") {
		t.Fatalf("plan = %+v", p)
	}
	if !MayRaise(TypeDeleteData, ClassAgent, false) || MayRaise(TypeDeleteData, ClassController, false) {
		t.Fatal("an agent proposes a delete-data, the promoter never raises one")
	}
	if !HandsOffIntent(TypeDeleteData) {
		t.Fatal("a delete-data hands its intent to the adapter")
	}
	// Approved for what the retire kept, it refuses anything else.
	in.Spec.Params.PlanDigest = ProvisionPlanDigest([]ProvisionChange{{Action: ProvisionDeleteData, Kept: []string{"Secret/other"}}})
	if v := verdictOf(t, planOf(in), GateDeleteData); v.Result != Fail || v.Citation["code"] != string(refusal.PlanStale) {
		t.Fatalf("stale = %+v", v)
	}
}

// TestDeleteDataRefusedOrUnknown: no report, one that is not a retire or a
// retire that kept nothing is refused NotFound; reports Pacto cannot read
// leave it unknown, which a person accepts.
func TestDeleteDataRefusedOrUnknown(t *testing.T) {
	for name, in := range map[string]PlanInput{
		"no report":    deleteDataIn(),
		"still runs":   deleteDataIn(keptReport(evidence.PhaseReady, now, kept...)),
		"kept nothing": deleteDataIn(keptReport(evidence.PhaseDeleting, now)),
	} {
		p := planOf(in)
		if v := verdictOf(t, p, GateDeleteData); v.Result != Fail || v.Citation["code"] != string(refusal.NotFound) || p.Predicted != PredictRejected || p.Provision != nil {
			t.Errorf("%s: %+v", name, p)
		}
	}
	in := deleteDataIn()
	in.ProvisionedWhy = "no Evidence Server is configured"
	p := planOf(in)
	if v := verdictOf(t, p, GateDeleteData); v.Result != Unknown || p.Floor.Decision != AcceptUnknown || !strings.Contains(p.Question, "not known yet") {
		t.Fatalf("unread: %+v", p)
	}
	in.Spec.Params.DeleteData = nil
	if p := planOf(in); p.Predicted != PredictRejected || !strings.HasPrefix(p.Conflicts[0], string(refusal.ArgumentInvalid)) {
		t.Fatalf("no configuration: %+v", p)
	}
}

// TestAssemblePlanInputDeleteData: a delete-data reads the provisioning
// reports and no revision.
func TestAssemblePlanInputDeleteData(t *testing.T) {
	stage := StageObject{Metadata: ObjectMeta{Namespace: "team-billing", Name: "invoices-staging"},
		Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}}
	src := &fakeSources{provisioned: []fleet.RawProvisioning{keptReport(evidence.PhaseDeleting, now, kept...)}, provisionedErr: errors.New("partial")}
	spec := OperationSpec{Type: TypeDeleteData, Facet: FacetRestore, Params: Params{From: "x", DeleteData: &DeleteDataParams{Configuration: "database"}}}
	in, err := AssemblePlanInput(context.Background(), src, spec, stage, ClassHuman, now, false)
	if err != nil || len(in.Provisioned) != 1 || in.ProvisionedWhy == "" || in.ProvisionedCause != "partial" || in.From.Digest != "" {
		t.Fatalf("got %+v %v", in, err)
	}
}

// TestDeleteDataCannotBeUndone: undoing a delete-data moves nothing.
func TestDeleteDataCannotBeUndone(t *testing.T) {
	op := &OperationObject{Metadata: ObjectMeta{Name: "d1", Namespace: "team-billing"}, Spec: OperationSpec{Type: TypeDeleteData}}
	if u, req := UndoOf(op, false, nil); req != nil || !strings.Contains(u.Note, "cannot be undone") {
		t.Fatalf("undo = %+v %+v", u, req)
	}
}

// TestDeleteDataIntentRendersNoValues: the intent of a delete-data carries
// its change as approved and the revision its report is about, rendering
// no request from a revision that no longer declares the configuration.
func TestDeleteDataIntentRendersNoValues(t *testing.T) {
	p := planOf(deleteDataIn(keptReport(evidence.PhaseDeleting, now, kept...)))
	op := OperationObject{Metadata: ObjectMeta{Name: "d1", Namespace: "team-billing"},
		Spec:   OperationSpec{Type: TypeDeleteData, Stage: "invoices-staging", Params: Params{PlanDigest: ProvisionPlanDigest(p.Provision.Changes)}},
		Status: OperationStatus{Plan: &p}}
	intent, err := ProvisionIntentOf("c1", ServiceRef{Name: "invoices"}, op, Revision{}, "")
	if err != nil || intent.Revision != p.Provision.Revision || intent.Changes[0].Values != nil || !slices.Equal(intent.Changes[0].Kept, kept) {
		t.Fatalf("intent = %+v %v", intent, err)
	}
}
