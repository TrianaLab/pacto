/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const (
	offDigest = "sha256:4444444444444444444444444444444444444444444444444444444444444444"
	offRef    = "oci://reg.example/offerings/postgresql@" + offDigest
	pgOffer   = `{"type":"object","additionalProperties":false,"x-pacto-restore":["snapshot"],"properties":{
  "class":{"type":"string","enum":["small","large"],"x-pacto-tier":"contract"},
  "storageGi":{"type":"integer","x-pacto-tier":"tunable"}}}`
)

// offeringBundle is the postgresql offering, stateful when stateful.
func offeringBundle(stateful bool) *contract.Bundle {
	c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "postgresql", Version: "1.0.0", Offering: "postgresql"},
		Configurations: []contract.Configuration{{Name: "default", Schema: "configuration/schema.json"}}}
	if stateful {
		c.State = &contract.State{Type: contract.StateStateful}
	}
	return &contract.Bundle{Contract: c, FS: fstest.MapFS{"configuration/schema.json": {Data: []byte(pgOffer)}}}
}

// withDatabase is payments at version asking postgresql for storage.
func withDatabase(version string, storage int) *contract.Bundle {
	b := bundle(version)
	b.Contract.PactoVersion = "2.4"
	b.Contract.Configurations = []contract.Configuration{{Name: "database", Ref: offRef, Values: map[string]any{"class": "small", "storageGi": storage}}}
	b.FS = fstest.MapFS{}
	return b
}

// acmeRepoID is acmeRepo's immutable repository id.
const acmeRepoID = "301"

// ciTeamOwnsAll is an installation signer policy whose owner policy gives
// every registry repository to team payments, whose CI publishes from
// acmeRepo.
func ciTeamOwnsAll() *fleet.DeclarationSignerPolicy {
	return &fleet.DeclarationSignerPolicy{Teams: map[string][]fleet.TeamMember{},
		TeamRepositories:       map[string][]string{"payments": {"*/*", "*/*/*", "*/*/*/*"}},
		TeamSourceRepositories: map[string][]fleet.SourceRepository{"payments": {{Repository: acmeRepo, ID: acmeRepoID, Ref: "refs/heads/main"}}}, SourceOwnerID: "1001"}
}

// accepting checks every offering's signature as accepted.
func accepting(_ context.Context, refs []string) []delivery.OfferingRevision {
	out := make([]delivery.OfferingRevision, len(refs))
	for i, r := range refs {
		out[i] = delivery.OfferingRevision{Ref: r, Declarers: ciTeamOwnsAll(), Signature: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci@acme", SignerRepository: acmeRepo, SignerWorkflow: acmeRepo + "/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: acmeRepoID, SignerRepositoryOwnerID: "1001", SignerRef: "refs/heads/main"}}}
	}
	return out
}

// noReports is a report source that answers in full with no report.
func noReports(context.Context) ([]fleet.RawProvisioning, string) { return nil, "" }

// provisionEnv is a staging Stage at level running dA, payments 1.0.0
// (c1) asking postgresql for 10Gi and 1.1.0 (c2, at dB) for 20Gi, every
// offering accepted and every report read.
func provisionEnv(t *testing.T, level delivery.Level, objs ...client.Object) *env {
	t.Helper()
	s := stageObj(dA)
	s.Spec.Environment, s.Status.Level = "staging", level
	e := newEnv(t, append([]client.Object{s, ociRepo("payments", dA, "latest@"+dA, false)}, objs...)...)
	e.reg.bundles[offRef] = offeringBundle(true)
	e.reg.bundles[contractRef(c1)] = withDatabase("1.0.0", 10)
	e.reg.bundles[contractRef(c2)] = withDatabase("1.1.0", 20)
	e.reg.bundles[contractRef(c3)] = bundle("2.0.0") // the database dropped
	e.setSources(accepting, noReports)
	return e
}

func (e *env) setSources(offerings func(context.Context, []string) []delivery.OfferingRevision, reports func(context.Context) ([]fleet.RawProvisioning, string)) {
	for _, c := range []*Cluster{&e.op.Cluster, &e.st.Cluster} {
		c.Offerings, c.Provisioned = offerings, reports
	}
}

func (e *env) raiseProvision() {
	e.t.Helper()
	if err := e.st.raiseProvision(context.Background(), e.getStage()); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) provisions() []dv1.Operation {
	e.t.Helper()
	var out []dv1.Operation
	for _, o := range e.ops() {
		if o.Spec.Type == delivery.TypeProvision {
			out = append(out, o)
		}
	}
	return out
}

// onlyProvision is the one provision operation raised; it fails otherwise.
func (e *env) onlyProvision() dv1.Operation {
	e.t.Helper()
	ops := e.provisions()
	if len(ops) != 1 {
		e.t.Fatalf("want one provision, got %d: %+v", len(ops), ops)
	}
	return ops[0]
}

// movePointer moves the Stage's pointer as a promote would have.
func (e *env) movePointer(d string) {
	e.t.Helper()
	e.setStage(func(s *delivery.StageStatus) { s.Pointer = d })
}

func TestRaiseProvisionOnNewRunningDigest(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAutonomous)
	must(t, e.reconcileStage("payments-prod"))
	op := e.onlyProvision()
	if p := op.Spec.Params; p.From != "" || p.To != contractRef(c1) || p.PlanDigest == "" || op.Spec.Facet != delivery.FacetProvision ||
		op.Spec.Actor.User != promoterSA || op.Spec.IntentDigest != delivery.IntentDigest(op.Spec, e.getStage().Spec) {
		t.Fatalf("got %+v", op.Spec)
	}
	wantOutcome(t, e.drive(op.Name), delivery.Succeeded, "HandedOff")
	e.movePointer(dB)
	e.raiseProvision()
	ops := e.provisions()
	if len(ops) != 2 {
		t.Fatalf("want a second provision, got %+v", ops)
	}
	for _, o := range ops {
		if o.Name != op.Name && (o.Spec.Params.From != contractRef(c1) || o.Spec.Params.To != contractRef(c2)) {
			t.Errorf("got %+v", o.Spec.Params)
		}
	}
}

func TestRaiseProvisionNotWhenNoChange(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAutonomous)
	e.reg.bundles[contractRef(c1)] = bundle("1.0.0")
	e.raiseProvision()
	if ops := e.provisions(); len(ops) != 0 {
		t.Fatalf("a revision asking for no resource raises nothing: %+v", ops)
	}
	// A promote of it waits for its resources: the promote is named the
	// revision raised none for, once; the Stage is never written.
	w := opObj("p-wait", delivery.TypePromote, dA, dB, bot)
	e.create(w)
	w = e.getOp("p-wait")
	w.Status.Times.ProvisionDeadline = ts(e.now)
	w.Status.Plan = &delivery.Plan{Provision: &delivery.ProvisionPlan{Revision: contractRef(c1)}}
	must(t, e.c.Status().Update(context.Background(), w))
	e.raiseProvision()
	if got := e.getOp("p-wait").Annotations[ProvisionNoneAnnotation]; got != contractRef(c1) {
		t.Fatalf("want %s=%s on the waiting promote, got %q", ProvisionNoneAnnotation, contractRef(c1), got)
	}
	if got := e.getStage().Annotations[ProvisionNoneAnnotation]; got != "" {
		t.Fatalf("the Stage is not the promoter's to write: %q", got)
	}
	e.raiseProvision()
	// Once the running revision was handed off, nothing is left to raise.
	e = provisionEnv(t, delivery.LevelAutonomous)
	e.raiseProvision()
	e.drive(e.onlyProvision().Name)
	e.raiseProvision()
	e.onlyProvision()
}

func TestRaiseProvisionOnePerStage(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAdvise)
	e.raiseProvision()
	if o := e.drive(e.onlyProvision().Name); o.Status.Phase != delivery.PhaseHeld {
		t.Fatalf("an advising Stage asks a person: %+v", o.Status)
	}
	e.raiseProvision()
	e.onlyProvision()
}

func TestRaiseProvisionFromLabelledPactoWhenStageNeverDelivered(t *testing.T) {
	p := pactoObj("payments", "payments", c1, "Compliant", 2)
	p.SetLabels(map[string]string{delivery.EnvironmentLabel: "staging"})
	e := provisionEnv(t, delivery.LevelAutonomous, p)
	// Argo CD runs the workload: the pointer names nothing that runs.
	e.setStage(func(s *delivery.StageStatus) {
		s.Pointer, s.Applier = dB, &delivery.ApplierStatus{State: delivery.ApplierConflict, Manager: "argocd"}
	})
	e.raiseProvision()
	if op := e.onlyProvision(); op.Spec.Params.To != contractRef(c1) {
		t.Fatalf("got %+v", op.Spec.Params)
	}
}

func TestRaiseProvisionNoneWhenRunningUnknown(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAutonomous)
	e.movePointer("")
	e.raiseProvision()
	e.movePointer(dA)
	e.fails["list/Pacto"] = true
	e.setStage(func(s *delivery.StageStatus) { s.Applier = &delivery.ApplierStatus{State: delivery.ApplierConflict} })
	e.raiseProvision()
	if ops := e.provisions(); len(ops) != 0 {
		t.Fatalf("nothing is raised while the running revision is unknown: %+v", ops)
	}
}

func TestRaiseProvisionNamedByRaise(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAutonomous)
	stage := e.getStage()
	e.raiseProvision()
	op := e.onlyProvision()
	if op.Name != raisedName(stage, "provision", op.Spec.Params) || !regexp.MustCompile(`^payments-prod-provision-[0-9a-f]{10}$`).MatchString(op.Name) {
		t.Fatalf("got %q", op.Name)
	}
}

func TestRaiseProvisionNotAfterPersonRejected(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAdvise)
	e.raiseProvision()
	op := e.drive(e.onlyProvision().Name)
	e.approve(op, "no", "carol@example.com", delivery.Reject)
	wantOutcome(t, e.drive(op.Name), delivery.Rejected, "RejectedByHuman")
	e.raiseProvision()
	e.onlyProvision()
}

// TestRaiseProvisionAgainOnceProducerLands: a provision refused because its
// render cluster lacked the producer is raised again once the plan no longer
// says so; a refusal for any other reason stands.
func TestRaiseProvisionAgainOnceProducerLands(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAutonomous)
	e.raiseProvision()
	op := e.onlyProvision()
	refuse := func(name string, code string) {
		o := e.getOp(name)
		o.Status.Phase, o.Status.Outcome = delivery.PhaseConcluded, delivery.Rejected
		o.Status.Plan = &delivery.Plan{Verdicts: []delivery.Verdict{{Gate: "pacto.offering", Phase: "pre", Result: delivery.Fail, Citation: map[string]string{"code": code}}}}
		must(t, e.c.Status().Update(context.Background(), o))
		e.setStage(func(s *delivery.StageStatus) { s.Stream.Seq++ })
	}
	refuse(op.Name, "OfferingWithoutProducer")
	e.raiseProvision()
	op = e.onlyProvision()
	refuse(op.Name, string(refusal.ProducerNotInstalled))
	e.raiseProvision()
	if got := e.provisions(); len(got) != 2 {
		t.Fatalf("want the refused provision raised again once the producer landed, got %d", len(got))
	}
}

func TestRaiseProvisionSupersedesOpenOnNewDigest(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAdvise)
	e.raiseProvision()
	old := e.drive(e.onlyProvision().Name)
	e.movePointer(dB)
	e.raiseProvision()
	if got := e.getOp(old.Name).Annotations[SupersededByAnnotation]; got != contractRef(c2) {
		t.Fatalf("superseded-by %q", got)
	}
	o := e.drive(old.Name)
	wantOutcome(t, o, delivery.Superseded, "Superseded")
	if o.Status.Message != "superseded by "+contractRef(c2) {
		t.Errorf("message %q", o.Status.Message)
	}
	e.raiseProvision()
	if ops := e.provisions(); len(ops) != 2 {
		t.Fatalf("want the old and the new provision, got %d", len(ops))
	}
	// A failed mark is an error: the next pass tries again.
	e.movePointer(dC)
	e.fails["patch/Operation"] = true
	if err := e.reconcileStage("payments-prod"); err == nil {
		t.Fatal("want the failed patch")
	}
}

func TestHeldProvisionDoesNotBlockAutoPromote(t *testing.T) {
	held := opObj("payments-prod-provision-0123456789", delivery.TypeProvision, "", contractRef(c1), promoterSA)
	held.Spec.Facet = delivery.FacetProvision
	s := stageObj(dA)
	s.Status.Level, s.Status.Candidate = delivery.LevelAutoNonBreaking, dB
	e := newEnv(t, s, held)
	h := e.getOp(held.Name)
	h.Status.Phase = delivery.PhaseHeld
	must(t, e.c.Status().Update(context.Background(), h))
	if err := e.st.autoPromote(context.Background(), s); err != nil || len(e.ops()) != 2 {
		t.Fatalf("a held provision holds no promote back: %v %+v", err, e.ops())
	}
}

func TestProvisionConcludesWithoutPointerMove(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAutonomous)
	e.raiseProvision()
	o := e.drive(e.onlyProvision().Name)
	wantOutcome(t, o, delivery.Succeeded, "HandedOff")
	if o.Status.Verification != delivery.Unverified || o.Status.Applied || o.Status.Pointer != (delivery.PointerChange{}) ||
		o.Status.Message != "handed to the provider adapter; see Resources for payments/staging" {
		t.Fatalf("got %+v", o.Status)
	}
	if s := e.getStage().Status; s.Pointer != dA || s.Locks[delivery.FacetProvision] != "" || s.LastOp != "" {
		t.Fatalf("the Stage moved: %+v", s)
	}
}

func TestProvisionHeldForDestructiveUntilApproved(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAutonomous)
	e.raiseProvision()
	e.drive(e.onlyProvision().Name)
	e.movePointer(dC) // 2.0.0 drops the database
	e.raiseProvision()
	var op dv1.Operation
	for _, o := range e.provisions() {
		if o.Spec.Params.To == contractRef(c3) {
			op = o
		}
	}
	o := e.drive(op.Name)
	if o.Status.Phase != delivery.PhaseHeld || !strings.Contains(o.Status.Question, "delete resource "+ns+"/payments-database-staging") {
		t.Fatalf("a delete of a stateful resource waits for a person: %+v", o.Status)
	}
	e.approve(o, "yes", "carol@example.com", o.Status.Plan.Floor.Decision)
	wantOutcome(t, e.drive(o.Name), delivery.Succeeded, "HandedOff")
}

func TestApprovedProvisionRechecksGates(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAdvise)
	e.raiseProvision()
	o := e.drive(e.onlyProvision().Name)
	// The installation stops accepting the offering before anyone answers.
	e.setSources(func(context.Context, []string) []delivery.OfferingRevision {
		return []delivery.OfferingRevision{{Ref: offRef, Signature: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified, Source: fleet.SignatureSourceOperator}}}}
	}, noReports)
	e.approve(o, "yes", "carol@example.com", delivery.Approve)
	o = e.drive(o.Name)
	wantOutcome(t, o, delivery.Rejected, "GateFailed")
	if !strings.Contains(o.Status.Message, delivery.GateOffering) {
		t.Errorf("message %q", o.Status.Message)
	}
}

func TestProvisionReplanAtConcludeRefusesChangedPlan(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAdvise)
	e.reg.bundles[offRef] = offeringBundle(false)
	e.raiseProvision()
	o := e.drive(e.onlyProvision().Name)
	// The resource changes differ once approved: here the registry serves
	// a stateful offering, whose changes a person did not see.
	e.reg.bundles[offRef] = offeringBundle(true)
	e.approve(o, "yes", "carol@example.com", delivery.Approve)
	o = e.drive(o.Name)
	wantOutcome(t, o, delivery.Rejected, "GateFailed")
	if !strings.Contains(o.Status.Message, "differ from the ones this operation was raised and approved for") {
		t.Errorf("message %q", o.Status.Message)
	}
}

func TestApprovalBindsProvisionPlanDigest(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAdvise)
	e.raiseProvision()
	op := e.onlyProvision()
	other := op.Spec
	other.Params.PlanDigest = "sha256:" + strings.Repeat("0", 64)
	if spec := e.getStage().Spec; op.Spec.IntentDigest != delivery.IntentDigest(op.Spec, spec) || delivery.IntentDigest(other, spec) == op.Spec.IntentDigest {
		t.Fatal("the approved intent does not cover the plan digest")
	}
}

func TestRetiringEnvironmentPlansDeletes(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAutonomous)
	e.raiseProvision()
	e.drive(e.onlyProvision().Name)
	s := e.getStage()
	s.Annotations = map[string]string{delivery.RetiringSinceAnnotation: "2026-10-20T00:00:00Z"}
	must(t, e.c.Update(context.Background(), s))
	e.raiseProvision()
	var op dv1.Operation
	for _, o := range e.provisions() {
		if o.Spec.Params.To == "" {
			op = o
		}
	}
	if op.Spec.Params.From != contractRef(c1) || !strings.Contains(op.Spec.Reason, "retires") {
		t.Fatalf("got %+v", op.Spec)
	}
	o := e.drive(op.Name)
	if o.Status.Plan == nil || o.Status.Plan.Provision == nil || len(o.Status.Plan.Provision.Changes) != 1 ||
		o.Status.Plan.Provision.Changes[0].Action != delivery.ProvisionDelete || o.Status.Phase != delivery.PhaseHeld {
		t.Fatalf("got %+v", o.Status)
	}
}

func TestRaiseProvisionReadErrors(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAutonomous)
	e.fails["list/Operation"] = true
	if err := e.st.raiseProvision(context.Background(), e.getStage()); err == nil {
		t.Error("want the failed list")
	}
	e.fails["list/Operation"], e.fails["create/Operation"] = false, true
	if err := e.st.raiseProvision(context.Background(), e.getStage()); err == nil {
		t.Error("want the failed create")
	}
	// A plan that cannot be gathered raises nothing and says why.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e.fails["create/Operation"] = false
	if err := e.st.raiseProvision(ctx, e.getStage()); err == nil || len(e.provisions()) != 0 {
		t.Errorf("want the cancelled plan, got %v", err)
	}
}

// TestProvisionFloorReadsPublishedLadder: the promoter's provision floor
// reads the installation ladder it publishes, so qa, a rung that does not end
// it, proceeds at level autonomous; with no ladder to read, or one it cannot
// parse, qa may be production and asks a person.
func TestProvisionFloorReadsPublishedLadder(t *testing.T) {
	view := `{"declared":[{"name":"qa","source":"chart","provenance":"declared"},{"name":"live","upstream":"qa","source":"chart","provenance":"declared"}]}`
	for name, tc := range map[string]struct {
		view string // "" publishes none
		want delivery.Phase
	}{
		"ladder":     {view, delivery.PhaseConcluded},
		"no ladder":  {"", delivery.PhaseHeld},
		"unreadable": {"{", delivery.PhaseHeld},
	} {
		t.Run(name, func(t *testing.T) {
			var objs []client.Object
			if tc.view != "" {
				objs = append(objs, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: delivery.EnvironmentsConfigMap},
					Data: map[string]string{"view.json": tc.view}})
			}
			e := provisionEnv(t, delivery.LevelAutonomous, objs...)
			s := e.getStage()
			s.Spec.Environment = "qa"
			must(t, e.c.Update(context.Background(), s))
			e.op.Environments = &EnvironmentReconciler{APIReader: e.c, Namespace: ns}
			e.raiseProvision()
			o := e.drive(e.onlyProvision().Name)
			if o.Status.Phase != tc.want || tc.want == delivery.PhaseConcluded && o.Status.Outcome != delivery.Succeeded ||
				tc.want == delivery.PhaseHeld && !strings.Contains(o.Status.Question, "qa is production, or Pacto cannot tell") {
				t.Fatalf("phase %s, want %s: %+v", o.Status.Phase, tc.want, o.Status)
			}
		})
	}
}

// TestDeleteDataWaitsForAPersonThenHandsOff: a delete-data of what retiring
// payments' database kept is planned from the adapter's signed Deleting
// report, always waits for a person whatever the Stage's level, lists
// exactly what the retire kept and, once carol approves, concludes handed to
// the adapter without moving the pointer.
func TestDeleteDataWaitsForAPersonThenHandsOff(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAutonomous)
	name := delivery.ResourceName("", "payments", "database", "staging")
	kept := []string{"Secret/" + name + "-app", "Cluster.postgresql.cnpg.io/" + name}
	e.setSources(accepting, func(context.Context) ([]fleet.RawProvisioning, string) {
		return []fleet.RawProvisioning{{Service: "payments", Kind: "configuration", Name: "database", Environment: "staging",
			Provider: "postgresql", ExternalRef: "PostgreSQL " + ns + "/" + name, Phase: string(evidence.PhaseDeleting),
			Outcome: string(evidence.Observed), Verified: true, ObservedAt: e.now, Composed: kept, ContractRef: contractRef(c2)}}, ""
	})
	o := opObj("d1", delivery.TypeDeleteData, "", "", "alice")
	o.Spec.Facet = delivery.FacetRestore
	o.Spec.Params = delivery.Params{DeleteData: &delivery.DeleteDataParams{Configuration: "database"}}
	o.Spec.IntentDigest = delivery.IntentDigest(o.Spec, e.getStage().Spec)
	e.create(o)
	got := e.drive("d1")
	if got.Status.Phase != delivery.PhaseHeld || !slices.Equal(got.Status.Plan.Provision.Changes[0].Kept, kept) {
		t.Fatalf("a delete-data did not wait for a person: %+v", got.Status)
	}
	e.approve(got, "yes", "carol@example.com", got.Status.Plan.Floor.Decision)
	got = e.drive("d1")
	wantOutcome(t, got, delivery.Succeeded, "HandedOff")
	if got.Status.Pointer != (delivery.PointerChange{}) || e.getStage().Status.Pointer != dA {
		t.Fatalf("a delete-data moved the pointer: %+v", got.Status)
	}
}

// TestRestoreHandsOffWithoutPointerMove (A7): a person's restore of the
// running revision's database is planned by pacto.restore and
// pacto.destructive, concludes Succeeded once its intent is handed to the
// adapter, and moves no pointer.
func TestRestoreHandsOffWithoutPointerMove(t *testing.T) {
	// the snapshot it names is a completed backup of the box, as the restore gate reads the cluster (cold test 11 B3)
	snap := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "snapshot.storage.k8s.io/v1", "kind": "VolumeSnapshot",
		"metadata": map[string]any{"name": "payments-database-staging-0600", "namespace": ns}, "status": map[string]any{"readyToUse": true, "creationTime": "2026-12-18T06:00:00Z"}}}
	e := provisionEnv(t, delivery.LevelAutonomous, snap)
	e.raiseProvision()
	running := e.onlyProvision().Spec.Params.To
	o := opObj("r1", delivery.TypeRestore, "", running, "alice")
	o.Spec.Facet = delivery.FacetRestore
	o.Spec.Params.Restore = &delivery.RestoreParams{Configuration: "database", Snapshot: "payments-database-staging-0600"}
	o.Spec.IntentDigest = delivery.IntentDigest(o.Spec, e.getStage().Spec)
	e.create(o)
	got := e.drive("r1")
	if got.Status.Phase == delivery.PhaseHeld {
		e.approve(got, "yes", "carol@example.com", got.Status.Plan.Floor.Decision)
		got = e.drive("r1")
	}
	wantOutcome(t, got, delivery.Succeeded, "HandedOff")
	c := got.Status.Plan.Provision.Changes[0]
	if c.Action != delivery.ProvisionRestore || c.Restore.TargetNamespace != ns || got.Status.Pointer != (delivery.PointerChange{}) {
		t.Fatalf("restore %+v", got.Status)
	}
	if s := e.getStage().Status; s.Pointer != dA || s.Locks[delivery.FacetRestore] != "" {
		t.Fatalf("the Stage moved: %+v", s)
	}
}

// TestRaiseProvisionAgainOnStalePlan: a held provision whose plan changed
// under it (a fill resolved after a promoter restart) is refused as stale,
// and the new plan is raised under a new name, even by a pass that reads the
// Stage from before that conclusion took its seq: the promoter's own earlier
// raise is no squat.
func TestRaiseProvisionAgainOnStalePlan(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAdvise)
	e.raiseProvision()
	held := e.drive(e.onlyProvision().Name)
	if held.Status.Phase != delivery.PhaseHeld {
		t.Fatalf("an advising Stage asks a person: %+v", held.Status)
	}
	stale := e.getStage() // a cached read from before the conclusion
	b := withDatabase("1.0.0", 10)
	b.Contract.Configurations[0].Values["class"] = "large"
	e.reg.bundles[contractRef(c1)] = b
	e.approve(held, "yes", "carol@example.com", held.Status.Plan.Floor.Decision)
	if o := e.drive(held.Name); o.Status.Outcome != delivery.Rejected || !slices.ContainsFunc(o.Status.Verdicts, func(v delivery.Verdict) bool {
		return v.Citation["code"] == string(refusal.PlanStale)
	}) {
		t.Fatalf("want the held provision refused as stale: %+v", o.Status)
	}
	must(t, e.st.raiseProvision(context.Background(), stale))
	if got := e.provisions(); len(got) != 2 {
		t.Fatalf("want the new plan raised under a new name, got %d", len(got))
	}
	if s := e.getStage(); s.Status.Frozen {
		t.Fatalf("the promoter's own raise is no squat: %s", s.Status.FrozenReason)
	}
}
