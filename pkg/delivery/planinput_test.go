package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// fakeSources is PlanSources from fixed answers.
type fakeSources struct {
	from, to  Revision
	upstream  *StageStatus
	why       string
	upErr     error
	stages    []StageObject
	peers     []StageObject // what PeerStages answers
	described []string
	// inspection is what Manifests answers; inspected counts its calls.
	inspection ManifestInspection
	inspected  int
	// members is what Members answers; membersEnv the environment asked.
	members      Members
	membersEnv   string
	membersKnown map[string]bool
	// contracts are what Contract answers by reference; pactos what
	// Pactos lists; offerings what Offerings answers and offeringRefs the
	// references it was asked; provisioned and provisionedWhy what
	// Provisioned answers.
	contracts    map[string]Revision
	pactos       []PactoView
	pactosErr    error
	stagesErr    error
	offerings    []OfferingRevision
	offeringRefs []string
	// adapterProofs is what AdapterProofs answers and adapterRefs the
	// adapter refs it was asked.
	adapterProofs []AdapterProofs
	// interfaces is what Interfaces answers.
	interfaces     InterfaceReader
	adapterRefs    []string
	provisioned    []fleet.RawProvisioning
	provisionedWhy string
	adapterSilence time.Duration
	// provisionedErr, when set, is a failed read Provisioned says why of
	// through refusal.Cause, as the Evidence Server reader does.
	provisionedErr error
	// lastProvisioned and lastErr are what LastProvisioned answers; read
	// lists every reference Contract was asked.
	lastProvisioned string
	lastErr         error
	read            []string
	// place is what Place answers.
	place RenderPlace
	// namespace is what Namespace answers.
	namespace NamespaceView
	// evidence is what Vulnerabilities answers; vulnTo the revision it was
	// asked about.
	evidence vuln.Evidence
	vulnTo   []Revision
}

func (f *fakeSources) Vulnerabilities(_ context.Context, _ StageObject, to Revision) (vuln.Evidence, []vuln.Exception) {
	f.vulnTo = append(f.vulnTo, to)
	return f.evidence, nil
}

func (f *fakeSources) ErrorBudget(context.Context, StageObject, string) ErrorBudget {
	return ErrorBudget{Completeness: BudgetUnknown, Why: "the fake reads none"}
}

func (f *fakeSources) Place(context.Context) RenderPlace { return f.place }

func (f *fakeSources) LastProvisioned(context.Context, StageObject) (string, error) {
	return f.lastProvisioned, f.lastErr
}

func (f *fakeSources) Contract(_ context.Context, _ StageObject, ref string) Revision {
	f.read = append(f.read, ref)
	if r, ok := f.contracts[ref]; ok {
		return r
	}
	return Revision{ContractRef: ref, Err: "not found"}
}

func (f *fakeSources) Offerings(_ context.Context, _ StageObject, refs []string) []OfferingRevision {
	f.offeringRefs = refs
	return f.offerings
}

func (f *fakeSources) AdapterProofs(_ context.Context, _ StageObject, refs []string) []AdapterProofs {
	f.adapterRefs = refs
	return f.adapterProofs
}

func (f *fakeSources) Interfaces(context.Context, StageObject) InterfaceReader { return f.interfaces }

func (f *fakeSources) AdapterSilence() time.Duration { return f.adapterSilence }

func (f *fakeSources) Provisioned(ctx context.Context) ([]fleet.RawProvisioning, string) {
	if f.provisionedErr != nil {
		return f.provisioned, "the Evidence Server could not be read (" + refusal.Cause(ctx, f.provisionedErr) + ")"
	}
	return f.provisioned, f.provisionedWhy
}

func (f *fakeSources) Members(_ context.Context, env string, known map[string]bool) Members {
	f.membersEnv, f.membersKnown = env, known
	return f.members
}

func (f *fakeSources) PeerStages(context.Context, StageObject) ([]StageObject, error) {
	return f.peers, nil
}
func (f *fakeSources) Namespace(context.Context, string) NamespaceView {
	return f.namespace
}

func (f *fakeSources) Revisions(context.Context, StageObject, string, string) (Revision, Revision) {
	return f.from, f.to
}
func (f *fakeSources) Upstream(context.Context, StageObject) (*StageStatus, string, error) {
	return f.upstream, f.why, f.upErr
}
func (f *fakeSources) Pactos(context.Context) ([]PactoView, error)   { return f.pactos, f.pactosErr }
func (f *fakeSources) Stages(context.Context) ([]StageObject, error) { return f.stages, f.stagesErr }
func (f *fakeSources) Kustomizations(context.Context) ([]KustomizationView, error) {
	return nil, errors.New("no kustomizations")
}
func (f *fakeSources) Manifests(context.Context, StageObject, string) ManifestInspection {
	f.inspected++
	return f.inspection
}
func (f *fakeSources) Describe(_ context.Context, _ StageObject, d string) Revision {
	f.described = append(f.described, d)
	return Revision{Digest: d}
}

// TestAssemblePlanInput: a promote reads both sides, the upstream, the Pactos,
// Stages and Kustomizations into one input; an upstream read that fails stops
// planning; any other pointer move reads only its To side, so its plan
// carries the version a version-matching verify gate checks.
func TestAssemblePlanInput(t *testing.T) {
	stage := StageObject{Metadata: ObjectMeta{Namespace: "prod", Name: "payments"}, Spec: stageSpec(), Status: StageStatus{Pointer: dA}}
	src := &fakeSources{from: rev(dA, c1, bundle("payments", "1.0.0")), to: rev(dB, c2, bundle("payments", "1.1.0")),
		upstream: &StageStatus{Offered: []string{dB}}, why: "", stages: []StageObject{stage}, peers: []StageObject{{Metadata: ObjectMeta{Cluster: "c2"}}}}
	in, err := AssemblePlanInput(context.Background(), src, promote(dA, dB), stage, ClassAgent, now, false)
	if err != nil || in.To.Bundle == nil || in.Upstream == nil || len(in.Stages) != 1 || len(in.PeerStages) != 1 || in.Snapshot == nil || in.Class != ClassAgent || in.Status.Pointer != dA {
		t.Fatalf("promote input: %v %+v", err, in)
	}
	if src.membersEnv != stage.Spec.Environment || !src.membersKnown[stage.Spec.Environment] || len(src.membersKnown) != 1 {
		t.Fatalf("members are read for the Stage's environment, knowing the Stages' environments: %q %v", src.membersEnv, src.membersKnown)
	}
	if in.Candidates(context.Background(), stage, dC); len(src.described) != 1 {
		t.Fatal("candidates are read through the sources")
	}
	src.upErr = errors.New("apiserver down")
	if _, err := AssemblePlanInput(context.Background(), src, promote(dA, dB), stage, ClassAgent, now, false); err == nil {
		t.Fatal("a failed upstream read must stop planning")
	}
}

// TestAssemblePlanInputOtherTypes: the promoter's rollback reads both
// versions and no graph (the running one names the team asked after release),
// a person's or agent's reads the graph too, and an operation that moves no
// pointer reads nothing.
func TestAssemblePlanInputOtherTypes(t *testing.T) {
	stage := StageObject{Metadata: ObjectMeta{Namespace: "prod", Name: "payments"}, Spec: stageSpec(), Status: StageStatus{Pointer: dA}}
	src := &fakeSources{from: rev(dA, c1, bundle("payments", "1.0.0")), to: rev(dA, c1, bundle("payments", "1.0.0")),
		upstream: &StageStatus{Offered: []string{dB}}, stages: []StageObject{stage}}
	rollback := promote(dB, dA)
	rollback.Type = TypeRollback
	in, err := AssemblePlanInput(context.Background(), src, rollback, stage, ClassController, now, false)
	if err != nil || in.To.Bundle == nil || in.From.Bundle == nil || in.Snapshot != nil || in.Upstream != nil {
		t.Fatalf("the promoter's rollback reads both versions and no graph: %v %+v", err, in)
	}
	back := promote(dA, dB) // from the running pointer
	back.Type = TypeRollback
	if in, _ = AssemblePlanInput(context.Background(), src, back, stage, ClassController, now, false); strings.Join(PlanFor(context.Background(), in).Floor.Owners, ",") != "team-payments" {
		t.Fatalf("the promoter's rollback is held for the running service's team: %+v", PlanFor(context.Background(), in))
	}
	agent, err := AssemblePlanInput(context.Background(), src, rollback, stage, ClassAgent, now, false)
	if err != nil || agent.From.Bundle == nil || agent.Snapshot == nil || agent.Upstream != nil {
		t.Fatalf("an agent's rollback reads the graph, never the upstream: %v %+v", err, agent)
	}
	if p := PlanFor(context.Background(), in); p.ToVersion != "1.0.0" {
		t.Fatalf("a rollback's plan carries the version it rolls back to, got %q", p.ToVersion)
	}
	freeze := OperationSpec{Type: TypeFreeze, Facet: FacetFreeze}
	if in, err := AssemblePlanInput(context.Background(), src, freeze, stage, ClassAgent, now, false); err != nil || in.To.Bundle != nil {
		t.Fatalf("a freeze reads nothing: %v %+v", err, in)
	}
}

// TestAssemblePlanInputProvisionReadsBothSides: a provision reads both
// consumer revisions through their own repositories, the revision running
// in the Stage's environment, the signature checks of every offering both
// sides name and the provisioning reports, partial with why.
func TestAssemblePlanInputProvisionReadsBothSides(t *testing.T) {
	from := consumer(c1, "", offeringRef(c3, pgSchema, true))
	to := consumer(c2, "", offeringRef(dC, pgSchema, true))
	stage := StageObject{Metadata: ObjectMeta{Namespace: "team-billing", Name: "invoices-staging"},
		Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}}
	src := &fakeSources{contracts: map[string]Revision{from.ContractRef: from, to.ContractRef: to},
		pactos:         []PactoView{labelledPacto("invoices", "team-billing", "staging", "invoices", to.ContractRef, c2)},
		offerings:      []OfferingRevision{{Ref: "x"}},
		provisionedWhy: "the Evidence Server did not answer", lastProvisioned: from.ContractRef}
	spec := OperationSpec{Type: TypeProvision, Facet: FacetProvision, Params: Params{From: from.ContractRef, To: to.ContractRef}}
	in, err := AssemblePlanInput(context.Background(), src, spec, stage, ClassController, now, false)
	if err != nil || in.From.Bundle != from.Bundle || in.To.Bundle != to.Bundle || in.Running != to.ContractRef || in.RunningWhy != "" {
		t.Fatalf("got %+v %v", in, err)
	}
	if len(src.offeringRefs) != 2 || !strings.HasSuffix(src.offeringRefs[0], c3) || len(in.Offerings) != 1 {
		t.Errorf("offerings asked %v, got %+v", src.offeringRefs, in.Offerings)
	}
	if in.ProvisionedWhy == "" || in.Snapshot == nil || in.Snapshot.Completeness != fleet.CompletenessPartial {
		t.Errorf("provisioned %q, snapshot %+v", in.ProvisionedWhy, in.Snapshot)
	}
	// A first provision reads no From; a pointer Pacto moved names the
	// running revision, and an unlisted Pacto says why it is unknown.
	stage.Status = StageStatus{Pointer: dA}
	src.from, src.to = Revision{}, Revision{Digest: dA, ContractRef: to.ContractRef}
	spec.Params.From = ""
	if in, _ = AssemblePlanInput(context.Background(), src, spec, stage, ClassController, now, false); in.From.Digest != "" || in.Running != to.ContractRef {
		t.Errorf("pointer: got from %+v running %q", in.From, in.Running)
	}
	stage.Status = StageStatus{}
	src.pactos, src.pactosErr = nil, errors.New("forbidden")
	listingInFixedWords(t, src, spec, stage, now)
}

// TestPlanInputCausesReachTheVerdicts (sec-c p12 fixL): the running
// revision's, the provisioning reports' and the provision base's failed
// calls stay out of their why, in fixed words, and reach the cause of the
// verdict that says it: raw for the person running Pacto and the promoter's
// plan, CauseHidden for a restricted remote caller, which HideCauses keeps
// in fixed words on what the promoter persisted.
func TestPlanInputCausesReachTheVerdicts(t *testing.T) {
	from := consumer(c1, "", offeringRef(c3, pgSchema, true))
	to := consumer(c2, "", offeringRef(dC, pgSchema, true))
	stage := StageObject{Metadata: ObjectMeta{Namespace: "team-billing", Name: "invoices-staging"},
		Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}}
	spec := OperationSpec{Type: TypeProvision, Facet: FacetProvision, Params: Params{From: from.ContractRef, To: to.ContractRef}}
	cause := func(p Plan, gate string) string {
		for _, v := range p.Verdicts {
			if v.Gate == gate {
				return v.Cause
			}
		}
		return "no " + gate + " verdict"
	}
	for _, remote := range []bool{false, true} {
		ctx, want := context.Background(), func(raw string) string { return raw }
		if remote {
			ctx, want = refusal.Remote(ctx), func(string) string { return refusal.CauseHidden }
		}
		running := &fakeSources{contracts: map[string]Revision{from.ContractRef: from, to.ContractRef: to},
			pactosErr: errors.New("dial tcp 10.0.0.9:443: forbidden"), lastProvisioned: from.ContractRef}
		in, _ := AssemblePlanInput(ctx, running, spec, stage, ClassController, now, false)
		if strings.Contains(in.RunningWhy, "10.0.0.9") || in.RunningCause != want("dial tcp 10.0.0.9:443: forbidden") {
			t.Errorf("remote %v: running why %q, cause %q", remote, in.RunningWhy, in.RunningCause)
		}
		if got := cause(PlanFor(ctx, in), GateProvisionTarget); got != in.RunningCause {
			t.Errorf("remote %v: provision target cause %q, want %q", remote, got, in.RunningCause)
		}

		reports := &fakeSources{contracts: running.contracts, lastProvisioned: from.ContractRef,
			pactos:         []PactoView{labelledPacto("invoices", "team-billing", "staging", "invoices", to.ContractRef, c2)},
			provisionedErr: errors.New("dial tcp 10.0.0.8:443: connection refused")}
		in, _ = AssemblePlanInput(ctx, reports, spec, stage, ClassController, now, false)
		if strings.Contains(in.ProvisionedWhy, "10.0.0.8") || in.ProvisionedCause != want("dial tcp 10.0.0.8:443: connection refused") {
			t.Errorf("remote %v: provisioned why %q, cause %q", remote, in.ProvisionedWhy, in.ProvisionedCause)
		}
		p := PlanFor(ctx, in)
		if got := cause(p, GateImpact); got != in.ProvisionedCause {
			t.Errorf("remote %v: impact cause %q, want %q", remote, got, in.ProvisionedCause)
		}
		if b, _ := json.Marshal(refusal.HideCauses(p)); strings.Contains(string(b), "10.0.0.8") {
			t.Errorf("remote %v: a remote caller reads the persisted cause: %s", remote, b)
		}

		base, why, baseCause := provisionBase(ctx, &fakeSources{lastErr: errors.New("dial tcp 10.0.0.7:443: i/o timeout")}, stage, Revision{})
		if base != nil || strings.Contains(why, "10.0.0.7") || baseCause != want("dial tcp 10.0.0.7:443: i/o timeout") {
			t.Errorf("remote %v: provision base %v, why %q, cause %q", remote, base, why, baseCause)
		}
	}
}

// listingInFixedWords: an unlisted Pacto says why the running revision is
// unknown, its cause kept apart (sec-c p12 fixL), and a restricted remote
// caller reads the listing failures in fixed words (sec-c p12 fixH).
func listingInFixedWords(t *testing.T, src *fakeSources, spec OperationSpec, stage StageObject, now time.Time) {
	t.Helper()
	if in, _ := AssemblePlanInput(context.Background(), src, spec, stage, ClassController, now, false); !strings.Contains(in.RunningWhy, "could not be listed: "+refusal.CauseInVerdict) || in.RunningCause != "forbidden" {
		t.Errorf("unlisted: got %q, cause %q", in.RunningWhy, in.RunningCause)
	}
	src.stagesErr = errors.New("dial tcp 10.0.0.1:443: connection refused")
	in, _ := AssemblePlanInput(refusal.Remote(context.Background()), src, spec, stage, ClassController, now, false)
	if strings.Contains(in.RunningWhy, "forbidden") || !strings.Contains(in.RunningWhy, refusal.CauseInVerdict) || in.RunningCause != refusal.CauseHidden ||
		in.StagesErr == nil || in.StagesErr.Error() != refusal.CauseHidden {
		t.Errorf("remote: got %q, stages %v", in.RunningWhy, in.StagesErr)
	}
}

// TestAssemblePlanInputProvisionTakesTheAdapterSilence: a provision plan's
// snapshot holds adapters to the silence its sources configure, the default
// when they configure none.
func TestAssemblePlanInputProvisionTakesTheAdapterSilence(t *testing.T) {
	from := consumer(c1, "", offeringRef(c3, pgSchema, true))
	stage := StageObject{Metadata: ObjectMeta{Namespace: "team-billing", Name: "invoices-staging"},
		Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}}
	src := &fakeSources{contracts: map[string]Revision{from.ContractRef: from}, lastProvisioned: from.ContractRef}
	spec := OperationSpec{Type: TypeProvision, Facet: FacetProvision, Params: Params{From: from.ContractRef}}
	rep := &fleet.ProvisioningRecord{Verified: true, ProducerKeyID: "k", ObservedAt: now.Add(-4 * time.Hour)}
	for _, tc := range []struct {
		silence time.Duration
		silent  bool
	}{{0, true}, {5 * time.Hour, false}} {
		src.adapterSilence = tc.silence
		in, err := AssemblePlanInput(context.Background(), src, spec, stage, ClassController, now, false)
		if err != nil || in.Snapshot == nil || in.Snapshot.AdapterSilent(rep) != tc.silent {
			t.Errorf("silence %s: a report 4h old silent=%v, want %v (%v)", tc.silence, in.Snapshot != nil && in.Snapshot.AdapterSilent(rep), tc.silent, err)
		}
	}
}

// TestAssemblePlanInputProvisionRetiringReadsNoTo: a provision to nothing,
// raised as the environment retires, reads only what ran before, and every
// resource it made is planned for delete.
func TestAssemblePlanInputProvisionRetiringReadsNoTo(t *testing.T) {
	from := consumer(c1, "", offeringRef(c3, pgSchema, true))
	stage := StageObject{Metadata: ObjectMeta{Namespace: "team-billing", Name: "invoices-staging",
		Annotations: map[string]string{RetiringSinceAnnotation: "2026-11-20T00:00:00Z"}},
		Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}}
	src := &fakeSources{contracts: map[string]Revision{from.ContractRef: from}, lastProvisioned: from.ContractRef}
	spec := OperationSpec{Type: TypeProvision, Facet: FacetProvision, Params: Params{From: from.ContractRef}}
	in, err := AssemblePlanInput(context.Background(), src, spec, stage, ClassController, now, false)
	if err != nil || in.To.Err != "" || in.To.Bundle != nil || in.Running != "" || in.RunningWhy != "" {
		t.Fatalf("got to %+v running %q %q, %v", in.To, in.Running, in.RunningWhy, err)
	}
	p := PlanFor(context.Background(), in)
	if p.Provision == nil || len(p.Provision.Changes) != 1 || p.Provision.Changes[0].Action != ProvisionDelete {
		t.Fatalf("got %+v", p.Provision)
	}
	if v := verdictOf(t, p, GateProvisionTarget); v.Result != Pass {
		t.Errorf("target: %+v", v)
	}
}

// TestAssemblePlanInputProvisionReadsOnlyItsOwnRevisions: a provision reads
// a reference with the reader's own registry credentials, so a To that is
// not the running revision and a From that is not the one the last
// provision handed off are never read, and the plan refuses them.
func TestAssemblePlanInputProvisionReadsOnlyItsOwnRevisions(t *testing.T) {
	from := consumer(c1, "", offeringRef(c3, pgSchema, true))
	to := consumer(c2, "", offeringRef(dC, pgSchema, true))
	secret := "oci://reg.example/team-secret/ledger@sha256:" + strings.Repeat("9", 64)
	stage := StageObject{Metadata: ObjectMeta{Namespace: "team-billing", Name: "invoices-staging"},
		Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}}
	src := &fakeSources{contracts: map[string]Revision{from.ContractRef: from, to.ContractRef: to},
		pactos:          []PactoView{labelledPacto("invoices", "team-billing", "staging", "invoices", to.ContractRef, c2)},
		lastProvisioned: from.ContractRef}
	for name, params := range map[string]Params{
		"to elsewhere":   {From: from.ContractRef, To: secret},
		"from elsewhere": {From: secret, To: to.ContractRef},
		"forged from":    {From: to.ContractRef, To: to.ContractRef},
	} {
		src.read = nil
		spec := OperationSpec{Type: TypeProvision, Facet: FacetProvision, Params: params}
		in, err := AssemblePlanInput(context.Background(), src, spec, stage, ClassAgent, now, false)
		if err != nil || slices.Contains(src.read, secret) {
			t.Fatalf("%s: read %v, %v", name, src.read, err)
		}
		p := PlanFor(context.Background(), in)
		if p.Predicted != PredictRejected || p.Provision != nil && len(p.Provision.Changes) > 0 {
			t.Errorf("%s: got %+v", name, p)
		}
	}
	src.lastErr = errors.New("forbidden")
	spec := OperationSpec{Type: TypeProvision, Facet: FacetProvision, Params: Params{From: from.ContractRef, To: to.ContractRef}}
	if _, err := AssemblePlanInput(context.Background(), src, spec, stage, ClassAgent, now, false); err == nil {
		t.Error("an unlisted provision history planned anyway")
	}
}

// TestProvisionBase: the base is the revision a promote moves from when the
// last provision handed it off (not read again), another one read when it
// differs, and unknown when the provisions cannot be listed.
func TestProvisionBase(t *testing.T) {
	from := consumer(c1, "", offeringRef(c3, pgSchema, true))
	older := consumer(c2, "", offeringRef(c3, pgSchema, true))
	src := &fakeSources{contracts: map[string]Revision{older.ContractRef: older}, lastProvisioned: from.ContractRef}
	got, why, _ := provisionBase(context.Background(), src, StageObject{}, from)
	if why != "" || got == nil || got.ContractRef != from.ContractRef || len(src.read) != 0 {
		t.Fatalf("same: got %+v %q, read %v", got, why, src.read)
	}
	src.lastProvisioned = older.ContractRef
	if got, why, _ = provisionBase(context.Background(), src, StageObject{}, from); why != "" || got.ContractRef != older.ContractRef {
		t.Fatalf("older: got %+v %q", got, why)
	}
	src.lastErr = errors.New("forbidden")
	got, why, cause := provisionBase(context.Background(), src, StageObject{}, from)
	if got != nil || strings.Contains(why, "forbidden") || cause != "forbidden" {
		t.Fatalf("unlisted: got %+v %q %q", got, why, cause)
	}
	// A restricted remote caller reads the listing failure in fixed words
	// (sec-c p12 fixI).
	src.lastErr = errors.New("dial tcp 10.0.0.1:443: connection refused")
	if _, why, cause = provisionBase(refusal.Remote(context.Background()), src, StageObject{}, from); strings.Contains(why, "10.0.0.1") || cause != refusal.CauseHidden {
		t.Fatalf("remote: got %q %q", why, cause)
	}
}

// TestAssembleReadsVulnerabilitiesOnlyWhenGated: a promote reads the
// incoming revision's evidence lazily, only when a vulnerability gate (the
// Stage's own or a gate block on the map's step) asks; planning an ungated
// promote reads none, and any other type has no reader.
func TestAssembleReadsVulnerabilitiesOnlyWhenGated(t *testing.T) {
	stage := StageObject{Metadata: ObjectMeta{Namespace: "prod", Name: "payments"}, Spec: stageSpec()}
	src := &fakeSources{from: rev(dA, c1, bundle("payments", "1.0.0")), to: rev(dB, c2, bundle("payments", "1.1.0")), evidence: vuln.Evidence{NoImage: true}}
	in, err := AssemblePlanInput(context.Background(), src, promote(dA, dB), stage, ClassAgent, now, false)
	if err != nil || in.Vulnerabilities == nil {
		t.Fatalf("a declared gate block reads through the promote's reader: %v %v", err, in.Vulnerabilities != nil)
	}
	if PlanFor(context.Background(), in); len(src.vulnTo) != 0 {
		t.Fatalf("an ungated promote read the evidence: %v", src.vulnTo)
	}
	stage.Spec.Gates.Vulnerabilities = &VulnerabilityGate{MinSeverity: "high"}
	if in, err = AssemblePlanInput(context.Background(), src, promote(dA, dB), stage, ClassAgent, now, false); err != nil || len(src.vulnTo) != 0 {
		t.Fatalf("read before the gate asked: %v %v", err, src.vulnTo)
	}
	if e, _ := in.Vulnerabilities(context.Background()); !e.NoImage || len(src.vulnTo) != 1 || src.vulnTo[0].Digest != dB {
		t.Fatalf("%+v %v", e, src.vulnTo)
	}
	if b := in.ErrorBudget(context.Background(), ""); b.Why != "the fake reads none" {
		t.Fatalf("the budget is not read through the sources: %+v", b)
	}
	if in, _ = AssemblePlanInput(context.Background(), src, OperationSpec{Type: TypeRollback, Facet: FacetPointer, Params: Params{From: dB, To: dA}}, stage, ClassAgent, now, false); in.Vulnerabilities != nil {
		t.Fatal("a rollback reads vulnerabilities")
	}
}

// TestOfferingSides: the providers a revision's configuration references
// resolved to join the snapshot once each, by digest; a reference that did
// not resolve, or pins no digest, adds none.
func TestOfferingSides(t *testing.T) {
	r := offeringRef(c3, pgSchema, false)
	unpinned, failed := r, r
	unpinned.Name, unpinned.Ref = "tagged", "oci://reg.example/offerings/postgresql:1.0.0"
	failed.Name, failed.Err = "failed", errors.New("unreadable")
	rev := consumer(c2, "", r, unpinned, failed)
	got := offeringSides(rev, rev)
	if len(got) != 1 || got[0].ContractRef != "oci://reg.example/offerings/postgresql@"+c3 || got[0].Digest != c3 || got[0].Bundle.Contract != r.Provider {
		t.Fatalf("got %+v", got)
	}
}

// TestAssemblePlanInputProvisionResolvesInterfaces: a provision resolves a
// configuration that references a canonical interface through the
// source's reader before it checks offering signatures and adapter proofs,
// so both read the offering and adapters that serve it.
func TestAssemblePlanInputProvisionResolvesInterfaces(t *testing.T) {
	var asked []string
	to := ifaceConsumer(t)
	stage := StageObject{Metadata: ObjectMeta{Namespace: "team-billing", Name: "invoices-staging"},
		Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}}
	src := &fakeSources{contracts: map[string]Revision{to.ContractRef: to},
		pactos:     []PactoView{labelledPacto("invoices", "team-billing", "staging", "invoices", to.ContractRef, c2)},
		interfaces: interfaceReader(cnpgByDefault(t, c3, cnpgFixture(t)), &asked)}
	spec := OperationSpec{Type: TypeProvision, Facet: FacetProvision, Params: Params{To: to.ContractRef}}
	in, err := AssemblePlanInput(context.Background(), src, spec, stage, ClassController, now, false)
	if err != nil || in.To.ConfigRefs["database"].Offering == nil || len(src.offeringRefs) != 1 || len(src.adapterRefs) != 2 {
		t.Fatalf("got %+v, offerings %v, adapters %v, %v", in.To.ConfigRefs["database"], src.offeringRefs, src.adapterRefs, err)
	}
}
