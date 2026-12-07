package delivery

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// inspectedInput promotes payments 1.0.0 to a BREAKING 2.0.0 that checkout
// (^1.0.0) does not accept, with the inspector answering insp and counting
// its reads.
func inspectedInput(t *testing.T, insp ManifestInspection, reads *int) PlanInput {
	t.Helper()
	old, next := bundle("payments", "1.0.0"), bundle("payments", "2.0.0")
	old.Contract.Workload, next.Contract.Workload = "service", "job"
	from, to := rev(dA, c1, old), rev(dB, c2, next)
	snap, err := Snapshot(context.Background(), []PactoView{checkoutPacto("^1.0.0")}, nil, []Revision{from, to}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	return PlanInput{Spec: promote(dA, dB), Stage: stageSpec(), From: from, To: to, Snapshot: snap, Class: ClassAgent, Now: now,
		Status:           StageStatus{Level: LevelAutonomous, Pointer: dA, Verified: []string{dA}, Published: []string{dB}},
		InspectManifests: true,
		Manifests: func(context.Context) ManifestInspection {
			*reads++
			return insp
		}}
}

// acceptedByCheckout makes the promote one checkout accepts, so no consumer
// owner is asked.
func acceptedByCheckout(t *testing.T, in *PlanInput) {
	t.Helper()
	in.From.Bundle.Contract.Workload = "job"
	snap, err := Snapshot(context.Background(), []PactoView{checkoutPacto(">=1.0.0")}, nil, []Revision{in.From, in.To}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	in.Snapshot = snap
}

var (
	refusedInspection = ManifestInspection{Artifact: "manifests", Namespace: "prod", Total: 1,
		Objects: []ManifestObject{{Kind: "ClusterRoleBinding", Name: "orders-admin"}}, Refused: []string{"ClusterRoleBinding orders-admin is cluster-scoped"}}
	unreadInspection = ManifestInspection{Artifact: "chart", Namespace: "prod", Unread: []string{"the chart carries a subchart: charts/x.tgz"}}
	passInspection   = ManifestInspection{Artifact: "manifests", Namespace: "prod", Total: 1, Objects: []ManifestObject{{Kind: "Deployment", Name: "payments"}}}
)

func TestManifestsGateRejectsBeforeDiff(t *testing.T) {
	var reads int
	p := PlanFor(context.Background(), inspectedInput(t, refusedInspection, &reads))
	v := verdict(t, p, GateManifests)
	if p.Predicted != PredictRejected || v.Result != Fail || reads != 1 || p.Question != "" ||
		slices.ContainsFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateDiff || v.Gate == GateImpact }) {
		t.Fatalf("a refused artifact rejects before the diff: %+v", p)
	}
	if v.Citation["refused"] != "ClusterRoleBinding orders-admin is cluster-scoped" || v.Citation["objects"] != "ClusterRoleBinding orders-admin" {
		t.Fatalf("citation %+v", v.Citation)
	}
}

func TestManifestsGateUnknownAsksAPerson(t *testing.T) {
	var reads int
	in := inspectedInput(t, unreadInspection, &reads)
	acceptedByCheckout(t, &in)
	p := PlanFor(context.Background(), in)
	if p.Predicted != PredictHeld || p.Floor.Decision != AcceptUnknown ||
		!strings.HasPrefix(p.Question, "Pacto cannot tell what sha256:bbbbbbbbbbbb… applies: the chart carries a subchart: charts/x.tgz. Accept the unknown?") {
		t.Fatalf("an unread artifact asks a person: %+v", p)
	}
}

func TestManifestsUnknownSurvivesBreakingImpact(t *testing.T) {
	var reads int
	base := inspectedInput(t, unreadInspection, &reads)
	base.InspectManifests = false
	control := PlanFor(context.Background(), base)
	if control.Floor.Decision != Approve {
		t.Fatalf("control: the breaking change asks the consumer's owners to approve: %+v", control)
	}
	// The unknown inspection is asked beside the breaking change: the
	// consumer's owners still approve, so accepting the unknown alone never
	// ships it.
	p := PlanFor(context.Background(), inspectedInput(t, unreadInspection, &reads))
	if p.Floor.Decision != Approve || !reflect.DeepEqual(p.Floor.Owners, control.Floor.Owners) ||
		!strings.HasPrefix(p.Question, "Pacto cannot tell what sha256:bbbbbbbbbbbb… applies: the chart carries a subchart: charts/x.tgz. ") ||
		!strings.Contains(p.Question, control.Question) ||
		!slices.ContainsFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateImpact }) {
		t.Fatalf("the unknown inspection and the breaking impact are both asked: %+v", p)
	}
}

func TestManifestsAndPublishUnknownBothAsked(t *testing.T) {
	var reads int
	in := inspectedInput(t, unreadInspection, &reads)
	in.To = Revision{Digest: dB, Err: "registry down"}
	p := PlanFor(context.Background(), in)
	if !strings.HasPrefix(p.Question, "Pacto cannot tell whether pacto publish published sha256:bbbbbbbbbbbb…: ") ||
		!strings.Contains(p.Question, "registry down; and what sha256:bbbbbbbbbbbb… applies: the chart carries a subchart: charts/x.tgz. Accept the unknown?") {
		t.Fatalf("one question names both: %q", p.Question)
	}
	// A refused artifact rejects even while the publication is unknown.
	in = inspectedInput(t, refusedInspection, &reads)
	in.To = Revision{Digest: dB, Err: "registry down"}
	if p := PlanFor(context.Background(), in); p.Predicted != PredictRejected {
		t.Fatalf("refused while unpublished-unknown: %+v", p)
	}
	// A clean artifact leaves the publication's own question, joined by the
	// production readiness of a contract that cannot be read.
	in = inspectedInput(t, passInspection, &reads)
	in.To = Revision{Digest: dB, Err: "registry down"}
	if p := PlanFor(context.Background(), in); !strings.HasPrefix(p.Question, "the contract cannot be read, so its readiness is unknown. Pacto cannot tell whether pacto publish published") || strings.Contains(p.Question, "applies") {
		t.Fatalf("pass while unpublished-unknown: %q", p.Question)
	}
}

func TestManifestsNeverReadForUnpublished(t *testing.T) {
	ctx := context.Background()
	stage := StageObject{Metadata: ObjectMeta{Namespace: "prod", Name: "payments-prod"}, Spec: stageSpec(),
		Status: StageStatus{Level: LevelAutonomous, Pointer: dA, Verified: []string{dA}}}
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "1.1.0"))
	plan := func(stage StageObject) (Plan, int) {
		src := &fakeSources{from: from, to: to, inspection: refusedInspection}
		in, err := AssemblePlanInput(ctx, src, promote(dA, dB), stage, ClassAgent, now, true)
		if err != nil {
			t.Fatal(err)
		}
		if src.inspected != 0 {
			t.Fatal("assembling the input reads no artifact")
		}
		return PlanFor(ctx, in), src.inspected
	}
	if p, n := plan(stage); n != 0 || p.Predicted != PredictRejected {
		t.Fatalf("unpublished: read %d, %+v", n, p)
	}
	stage.Status.Published = []string{dB}
	stage.Status.Applier = &ApplierStatus{State: ApplierUnknown, Message: NoApplierMessage}
	if p, n := plan(stage); n != 0 || p.Predicted != PredictRejected {
		t.Fatalf("applier unknown: read %d, %+v", n, p)
	}
	stage.Status.Applier = &ApplierStatus{State: ApplierAdopted}
	if p, n := plan(stage); n != 1 || verdict(t, p, GateManifests).Result != Fail {
		t.Fatalf("published and adopted: read %d, %+v", n, p)
	}
}

func TestPlanWithoutInspectorUnchanged(t *testing.T) {
	var reads int
	for _, insp := range []ManifestInspection{refusedInspection, unreadInspection} {
		in := inspectedInput(t, insp, &reads)
		in.InspectManifests = false
		base := in
		base.Manifests = nil
		got, want := PlanFor(context.Background(), in), PlanFor(context.Background(), base)
		// The artifact is read once, for the objects diff alone.
		if got.Objects == nil || reads != 1 {
			t.Fatalf("the flag off reads the artifact once, for the objects diff: %+v (reads %d)", got.Objects, reads)
		}
		got.Objects, reads = nil, 0
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("the flag off plans as before: %+v vs %+v", got, want)
		}
	}
	// On, with nothing to inspect (no closure), the plan is the same too.
	in := inspectedInput(t, passInspection, &reads)
	in.Manifests = nil
	base := in
	base.InspectManifests = false
	if !reflect.DeepEqual(PlanFor(context.Background(), in), PlanFor(context.Background(), base)) {
		t.Fatal("no closure plans as before")
	}
	// A clean artifact adds its Pass verdict and changes nothing else.
	in = inspectedInput(t, passInspection, &reads)
	base = in
	base.InspectManifests = false
	got, want := PlanFor(context.Background(), in), PlanFor(context.Background(), base)
	got.Verdicts = slices.DeleteFunc(got.Verdicts, func(v Verdict) bool { return v.Gate == GateManifests })
	if !reflect.DeepEqual(got, want) || reads != 2 { // once per plan: the gate and the diff share the read
		t.Fatalf("pass: %+v vs %+v", got, want)
	}
}

func TestRollbackRunsNoManifestsGate(t *testing.T) {
	src := &fakeSources{from: rev(dB, c2, bundle("payments", "1.1.0")), to: rev(dA, c1, bundle("payments", "1.0.0")), inspection: refusedInspection}
	stage := StageObject{Metadata: ObjectMeta{Namespace: "prod"}, Spec: stageSpec(), Status: StageStatus{Pointer: dB}}
	rb := OperationSpec{Type: TypeRollback, Stage: "payments-prod", Facet: FacetPointer, Params: Params{From: dB, To: dA}}
	in, err := AssemblePlanInput(context.Background(), src, rb, stage, ClassAgent, now, true)
	if err != nil || src.inspected != 0 {
		t.Fatalf("assembling a rollback reads no artifact: %v", err)
	}
	// A rollback reads both artifacts for its objects diff and never judges
	// them: no pacto.manifests verdict, whatever the artifact holds.
	p := PlanFor(context.Background(), in)
	if src.inspected != 2 || p.Objects == nil || slices.ContainsFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateManifests }) {
		t.Fatalf("a rollback: read %d, %+v", src.inspected, p)
	}
	if in, _ := AssemblePlanInput(context.Background(), src, promote(dA, ""), stage, ClassAgent, now, true); in.Manifests != nil {
		t.Fatal("a promote with no target reads no artifact")
	}
}

func TestAdoptApplierNoAPIIsUnknown(t *testing.T) {
	st := AdoptApplier(ApplierInput{Namespace: "prod", NoAPI: true, Unread: []string{"x"}, Now: applierNow})
	if st.State != ApplierUnknown || st.Manager != "none" || st.Message != NoApplierMessage || st.Completeness != "partial" {
		t.Fatalf("no applier API: %+v", st)
	}
	var reads int
	in := inspectedInput(t, passInspection, &reads)
	in.Status.Applier = &st
	if p := PlanFor(context.Background(), in); p.Predicted != PredictRejected || reads != 0 ||
		!slices.Contains(p.Conflicts, "ApplierUnknown: "+NoApplierMessage) {
		t.Fatalf("no applier rejects: %+v", p)
	}
}

func TestTier0ListsManifestsGate(t *testing.T) {
	typ, _ := TypeByID(TypePromote)
	if i := slices.Index(typ.PreGates, GateManifests); i != slices.Index(typ.PreGates, GateApplier)+1 ||
		!strings.Contains(typ.ApprovalFloor, "(pacto.manifests) is rejected and nobody can accept it") {
		t.Fatalf("tier0 promote: %+v", typ)
	}
}

// TestRawInfraRefusedOnlyUnderIDP: the published RefuseRawInfra turns raw
// infrastructure into a Fail with its code, carried by the apply refusal;
// without it a person is asked.
func TestRawInfraRefusedOnlyUnderIDP(t *testing.T) {
	claim := ManifestInspection{Artifact: "manifests", Namespace: "prod", Total: 1, Objects: []ManifestObject{{Kind: "PostgresClaim", Name: "db"}},
		Infra: []string{"PostgresClaim db is raw infrastructure: declare a dependency on an offering"}}
	var reads int
	in := inspectedInput(t, claim, &reads)
	acceptedByCheckout(t, &in)
	if p := PlanFor(context.Background(), in); p.Predicted != PredictHeld || p.Floor.Decision != AcceptUnknown ||
		!strings.Contains(p.Question, "PostgresClaim db is raw infrastructure") {
		t.Fatalf("outside platform a person decides: %+v", p)
	}
	in.RefuseRawInfra = true
	p := PlanFor(context.Background(), in)
	v := verdict(t, p, GateManifests)
	if p.Predicted != PredictRejected || v.Result != Fail || v.Citation["code"] != string(refusal.RawInfraInArtifact) {
		t.Fatalf("platform refuses raw infrastructure: %+v", p)
	}
	op := OperationObject{Spec: promote(dA, dB), Status: OperationStatus{Outcome: Rejected, Verdicts: p.Verdicts}}
	if r, ok := ApplyRefusalOf(ServiceRef{Name: "payments"}, op); !ok || r.Code != refusal.RawInfraInArtifact ||
		r.Refused[0] != "PostgresClaim db is raw infrastructure: declare a dependency on an offering" {
		t.Fatalf("the record carries the code: %+v %v", r, ok)
	}
}

// wiredManaged is the promote of inspectedInput on a managed Stage whose
// incoming version claims a database from an offering, so Pacto writes the
// connection patch on its Kustomization, with deploy.yaml its artifact.
func wiredManaged(t *testing.T, deploy string) PlanInput {
	t.Helper()
	var reads int
	in := inspectedInput(t, inspectFlux(t, map[string]string{"deploy.yaml": deploy}), &reads)
	acceptedByCheckout(t, &in)
	in.Managed = true
	db := withProducers(offeringRef(c3, pgSchema, false), pgOutputs)
	in.To.Bundle.Contract.PactoVersion = "2.6"
	in.To.Bundle.Contract.Configurations = []contract.Configuration{{Name: db.Name, Ref: db.Ref,
		Values: map[string]any{"class": "small", "storageGi": 10, "version": "16"}}}
	in.To.ConfigRefs = validation.ConfigRefs{db.Name: db}
	if secrets, _ := Connections(in.Stage.Service, in.To, in.Stage.Environment); len(secrets) == 0 {
		t.Fatal("the version gives no connection Secret")
	}
	return in
}

// TestManifestsGateRefusesAmbiguousConnectionContainer: on a managed Stage,
// a version whose workload has several containers and none named like the
// service is refused with ConnectionContainerAmbiguous, which the apply
// refusal record carries. One container of any name, or several with one of
// that name, passes.
func TestManifestsGateRefusesAmbiguousConnectionContainer(t *testing.T) {
	in := wiredManaged(t, twoContainers)
	p := PlanFor(context.Background(), in)
	v := verdict(t, p, GateManifests)
	if p.Predicted != PredictRejected || v.Result != Fail || v.Citation["code"] != string(refusal.ConnectionContainerAmbiguous) ||
		!strings.Contains(v.Message, "Deployment payments has containers app, proxy and none is named payments") ||
		v.Citation["refused"] != v.Message || v.Citation["next"] == "" {
		t.Fatalf("an ambiguous container is refused: %+v", v)
	}
	op := OperationObject{Spec: promote(dA, dB), Status: OperationStatus{Outcome: Rejected, Verdicts: p.Verdicts}}
	if r, ok := ApplyRefusalOf(ServiceRef{Name: "payments"}, op); !ok || r.Code != refusal.ConnectionContainerAmbiguous {
		t.Fatalf("the record carries the code: %+v %v", r, ok)
	}
	for name, deploy := range map[string]string{
		"one container": strings.Replace(twoContainers, ", {name: proxy, image: p}", "", 1),
		"one matches":   strings.Replace(twoContainers, "name: proxy", "name: payments", 1),
	} {
		if v := verdict(t, PlanFor(context.Background(), wiredManaged(t, deploy)), GateManifests); v.Result != Pass {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

// TestManifestsGateHoldsUnreadConnectionContainers: a workload Pacto cannot
// read the containers of holds for a person, naming it and why: never a pass
// with the patch left out. An inspection already Unknown keeps that code; one
// that fails keeps its refusal.
func TestManifestsGateHoldsUnreadConnectionContainers(t *testing.T) {
	unread := wiredManaged(t, strings.Replace(twoContainers, "name: payments", "name: other", 1))
	p := PlanFor(context.Background(), unread)
	v := verdict(t, p, GateManifests)
	if p.Predicted != PredictHeld || p.Floor.Decision != AcceptUnknown || v.Result != Unknown ||
		v.Citation["code"] != string(refusal.ConnectionContainersUnread) || v.Citation["next"] == "" ||
		!strings.Contains(v.Citation["unread"], "Pacto cannot read the containers of Deployment payments") ||
		!strings.Contains(p.Question, "the version does not apply it in prod") {
		t.Fatalf("unread containers hold for a person: %+v %+v", v, p)
	}
	// An inspection already Unknown keeps its own code; one that fails
	// keeps its refusal.
	claim := ManifestInspection{Artifact: "manifests", Namespace: "prod", Infra: []string{"PostgresClaim db is raw infrastructure"}}
	unread.Manifests = func(context.Context) ManifestInspection { return claim }
	if v := verdict(t, PlanFor(context.Background(), unread), GateManifests); v.Result != Unknown ||
		v.Citation["code"] != string(refusal.ConnectionContainersUnread) {
		t.Fatalf("unread beside other unread: %+v", v)
	}
	unread.RefuseRawInfra = true
	if v := verdict(t, PlanFor(context.Background(), unread), GateManifests); v.Result != Fail ||
		v.Citation["code"] != string(refusal.RawInfraInArtifact) {
		t.Fatalf("a refusal keeps its code: %+v", v)
	}
}

// TestManifestsGateHoldsUnreadConnectionSecrets: an offering Pacto cannot read
// leaves the Secrets unknown: it holds the same way, never a pass with no
// patch. A Stage Pacto does not manage, or a chart, gets no patch and passes.
func TestManifestsGateHoldsUnreadConnectionSecrets(t *testing.T) {
	offering := wiredManaged(t, twoContainers)
	db := offering.To.ConfigRefs["database"]
	db.Err = errors.New("the registry did not answer")
	offering.To.ConfigRefs["database"] = db
	p := PlanFor(context.Background(), offering)
	v := verdict(t, p, GateManifests)
	if p.Predicted != PredictHeld || v.Result != Unknown ||
		v.Citation["code"] != string(refusal.ConnectionContainersUnread) ||
		!strings.Contains(v.Citation["unread"], "Pacto cannot tell the connection Secrets sha256:") ||
		!strings.Contains(v.Citation["unread"], "the registry did not answer") {
		t.Fatalf("unread Secrets hold for a person: %+v %+v", v, p)
	}
	unmanaged := wiredManaged(t, twoContainers)
	unmanaged.Managed = false
	chart := wiredManaged(t, twoContainers)
	ins := inspectFlux(t, map[string]string{"deploy.yaml": twoContainers})
	ins.Artifact = "chart"
	chart.Manifests = func(context.Context) ManifestInspection { return ins }
	for name, in := range map[string]PlanInput{"unmanaged": unmanaged, "chart": chart} {
		if v := verdict(t, PlanFor(context.Background(), in), GateManifests); v.Result != Pass {
			t.Errorf("%s: %+v", name, v)
		}
	}
}
