package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/lock"
)

const (
	dA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	dB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	dC = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	c1 = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	c2 = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
	c3 = "sha256:3333333333333333333333333333333333333333333333333333333333333333"
)

var now = time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC)

func bundle(name, version string, deps ...contract.Dependency) *contract.Bundle {
	return &contract.Bundle{Contract: &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: name, Version: version, Owner: contract.Owner{Team: "team-" + name}},
		Dependencies: deps,
		Readiness:    passingReadiness(),
	}}
}

func rev(digest, contractDigest string, b *contract.Bundle) Revision {
	return Revision{Digest: digest, ContractRef: "oci://reg.example/pactos/" + b.Contract.Service.Name + "@" + contractDigest, Bundle: b}
}

func checkoutPacto(rng string) PactoView {
	var p PactoView
	p.Metadata.Namespace, p.Metadata.Name = "prod", "checkout"
	p.Status.ContractStatus = "Compliant"
	p.Status.LastReconciledAt, p.Status.StatusFormat = now.Format(time.RFC3339), StatusFormatGuarantees
	p.Status.Contract = &ContractInfoView{ServiceName: "checkout", Version: "1.0.0",
		Owner: &contract.Owner{Team: "team-checkout"}, ResolvedRef: "oci://reg.example/pactos/checkout@" + c3}
	p.Status.Dependencies = []DependencyView{{Name: "payments", Ref: "oci://reg.example/pactos/payments", Required: true, Compatibility: rng}}
	return p
}

func stageSpec() StageSpec {
	return StageSpec{Service: ServiceRef{Name: "payments"}, Environment: "prod", ApplyRef: ApplyRef{Name: "payments"},
		Candidates: Candidates{OCIRepositoryRef: &LocalRef{Name: "payments-candidates"}}}
}

func promote(from, to string) OperationSpec {
	return OperationSpec{Type: TypePromote, Stage: "payments-prod", Facet: FacetPointer, Params: Params{From: from, To: to},
		Actor: Actor{User: "system:serviceaccount:agents:bot"}}
}

func planWith(t *testing.T, spec OperationSpec, status StageStatus, from, to Revision, pactos ...PactoView) Plan {
	t.Helper()
	snap, err := Snapshot(context.Background(), pactos, nil, []Revision{from, to}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	// Every version these tests promote was published: Flux verified it.
	status.Published = append(status.Published, to.Digest)
	return autonomousPlan(PlanInput{Spec: spec, Stage: stageSpec(), Status: status, From: from, To: to,
		Snapshot: snap, Class: ClassAgent})
}

func verdict(t *testing.T, p Plan, gate string) Verdict {
	t.Helper()
	for _, v := range p.Verdicts {
		if v.Gate == gate {
			return v
		}
	}
	t.Fatalf("no %s verdict in %+v", gate, p.Verdicts)
	return Verdict{}
}

func TestPlanCompatibleChangeShipsWithNoPerson(t *testing.T) {
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "1.1.0"))
	p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, to, checkoutPacto("^1.0.0"))
	if p.Predicted != PredictProceeds || p.Floor.Human {
		t.Fatalf("want Proceeds with no person, got %+v", p)
	}
	if v := verdict(t, p, GateImpact); v.Result != Pass || v.Citation["impact"] != p.ImpactDigest || p.ImpactDigest == "" {
		t.Fatalf("impact verdict %+v (digest %q)", v, p.ImpactDigest)
	}
	if p.IntentDigest != IntentDigest(promote(dA, dB), stageSpec()) {
		t.Fatal("plan must bind to the intent digest")
	}
	if p.ToVersion != "1.1.0" {
		t.Fatalf("the plan names the contract version it moves to: %q", p.ToVersion)
	}
}

// TestPlanMisplacedConsumerAsksToAcceptTheUnknown: a Pacto labelled for an
// environment no Stage declares holds the change only while it may be a
// consumer of the service; a misplaced Pacto with nothing to do with it holds
// nothing.
func TestPlanMisplacedConsumerAsksToAcceptTheUnknown(t *testing.T) {
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "1.1.0"))
	inline := checkoutPacto("^1.0.0")
	inline.Status.Contract.ResolvedRef = ""
	elsewhere := checkoutPacto("^1.0.0") // published in another domain, so its key is domain-qualified
	elsewhere.Status.Contract.ResolvedRef = "oci://other.example/pactos/checkout@" + c3
	const note = `Pacto prod/h is labelled for environment "production", which no Stage declares`
	for _, c := range []struct {
		name, service string
		pacto         PactoView
		holds         bool
	}{
		{"a resolved consumer", "checkout", checkoutPacto("^1.0.0"), true},
		{"a consumer the graph cannot resolve", "checkout", inline, true},
		{"an unresolved consumer published in another domain", "checkout", elsewhere, true},
		{"a Pacto with no contract", "", checkoutPacto("^1.0.0"), true},
		{"a Pacto that does not depend on the service", "sandbox-app", checkoutPacto("^1.0.0"), false},
	} {
		snap, err := Snapshot(context.Background(), []PactoView{c.pacto}, nil, []Revision{from, to}, now, Members{})
		if err != nil {
			t.Fatal(err)
		}
		p := autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: stageSpec(),
			Status: StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}}, From: from, To: to,
			Snapshot: snap, Class: ClassAgent, Misplaced: []Misplaced{{Service: c.service, Note: note}}})
		v := verdict(t, p, GateImpact)
		if held := strings.Contains(p.Question, `"production"`); held != c.holds || c.holds && (v.Result != Unknown || p.Floor.Decision != AcceptUnknown) ||
			!c.holds && v.Result != Pass {
			t.Fatalf("%s: holds=%v, got %+v", c.name, c.holds, p)
		}
	}
}

func TestPlanNoConsumersHoldsABreakingChangeUnlessTheGraphIsDeclaredComplete(t *testing.T) {
	old, breaking := bundle("payments", "1.0.0"), bundle("payments", "2.0.0")
	old.Contract.Workload, breaking.Contract.Workload = "service", "job" // a modified workload is BREAKING
	from, to := rev(dA, c1, old), rev(dB, c2, breaking)
	snap, err := Snapshot(context.Background(), nil, nil, []Revision{from, to}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	in := PlanInput{Spec: promote(dA, dB), Stage: stageSpec(), Status: StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}},
		From: from, To: to, Snapshot: snap, Class: ClassAgent}
	p := autonomousPlan(in)
	if v := verdict(t, p, GateImpact); v.Result != Unknown || p.Floor.Decision != AcceptUnknown || !strings.Contains(v.Message, "no contract can still call it") {
		t.Fatalf("a breaking change no Pacto depends on can still break a service with no contract: %+v", p)
	}
	in.Stage.Gates.Impact.DeclaredConsumersOnly = true
	if p := autonomousPlan(in); p.Predicted != PredictProceeds {
		t.Fatalf("a Stage that declares its graph complete ships it: %+v", p)
	}
	in.Stage.Gates.Impact.DeclaredConsumersOnly = false
	in.To = rev(dB, c2, bundle("payments", "1.0.1"))
	if p := autonomousPlan(in); p.Predicted != PredictProceeds {
		t.Fatalf("a non-breaking change ships with no consumers: %+v", p)
	}
}

// TestPlanBreakingChangeUnderAMinorBump: consumer ranges are judged against
// the version the publisher chose, so a breaking change published as 1.9.0
// passes every ^1 range. The promoter checks the bump itself: such a change is
// Unknown for a person, never cleared breaking autonomy evidence.
func TestPlanBreakingChangeUnderAMinorBump(t *testing.T) {
	old, sneaky := bundle("payments", "1.8.0"), bundle("payments", "1.9.0")
	old.Contract.Workload, sneaky.Contract.Workload = "service", "job" // BREAKING
	from, to := rev(dA, c1, old), rev(dB, c2, sneaky)
	in := PlanInput{Spec: promote(dA, dB), Stage: stageSpec(), Status: StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}},
		From: from, To: to, Class: ClassAgent}
	snap, err := Snapshot(context.Background(), []PactoView{checkoutPacto("^1.0.0")}, nil, []Revision{from, to}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	in.Snapshot, in.Stage.Gates.Impact.DeclaredConsumersOnly = snap, true
	p := autonomousPlan(in)
	if v := verdict(t, p, GateImpact); v.Result != Unknown || p.Floor.Decision != AcceptUnknown || ClearedBreaking(&p) ||
		!strings.Contains(v.Message, "1.9.0 is BREAKING but not a major bump over 1.8.0") {
		t.Fatalf("a breaking change under a minor bump must not ship as cleared: %+v", p)
	}
}

// TestPlanRollbackAConsumerDoesNotAccept: going back to 2.x after checkout
// moved to a 3.x-only range breaks checkout, so a rollback a person or agent
// raised waits for checkout's team; the promoter's own rollback never waits.
func TestPlanRollbackAConsumerDoesNotAccept(t *testing.T) {
	from, to := rev(dB, c2, bundle("payments", "3.0.0")), rev(dA, c1, bundle("payments", "2.0.0"))
	rb := promote(dB, dA)
	rb.Type = TypeRollback
	for class, held := range map[ActorClass]bool{ClassAgent: true, ClassHuman: true, ClassController: false} {
		snap, err := Snapshot(context.Background(), []PactoView{checkoutPacto("^3.0.0")}, nil, []Revision{from, to}, now, Members{})
		if err != nil {
			t.Fatal(err)
		}
		p := PlanFor(context.Background(), PlanInput{Spec: rb, Stage: stageSpec(), Status: StageStatus{Pointer: dB}, From: from, To: to,
			Snapshot: snap, Class: class})
		if (p.Predicted == PredictHeld) != held || held && (strings.Join(p.Floor.Owners, ",") != "team-checkout" ||
			!strings.Contains(p.Question, "Rolling payments back to 2.0.0 is not accepted by checkout (accepts ^3.0.0)")) {
			t.Fatalf("%s: %+v", class, p)
		}
	}
	// A consumer that accepts the older version, or a side that cannot be
	// read, holds nothing: a rollback never waits on what Pacto cannot see.
	snap, _ := Snapshot(context.Background(), []PactoView{checkoutPacto(">=2.0.0")}, nil, []Revision{from, to}, now, Members{})
	if p := PlanFor(context.Background(), PlanInput{Spec: rb, Stage: stageSpec(), Status: StageStatus{Pointer: dB}, From: from, To: to,
		Snapshot: snap, Class: ClassAgent}); p.Predicted != PredictProceeds {
		t.Fatalf("an accepted rollback: %+v", p)
	}
	// A rollback that stays Unknown after it shipped is held for the team of
	// the service running now, so the promoter's own rollback names it too.
	if p := PlanFor(context.Background(), PlanInput{Spec: rb, Stage: stageSpec(), Status: StageStatus{Pointer: dB}, From: from, To: to,
		Snapshot: snap, Class: ClassController}); p.Floor.Human || strings.Join(p.Floor.Owners, ",") != "team-payments" {
		t.Fatalf("a rollback routes to the service's team: %+v", p.Floor)
	}
	if p := PlanFor(context.Background(), PlanInput{Spec: rb, Stage: stageSpec(), Status: StageStatus{Pointer: dB}, From: Revision{Digest: dB},
		To: to, Snapshot: snap, Class: ClassAgent}); p.Predicted != PredictProceeds {
		t.Fatalf("an unreadable side: %+v", p)
	}
	ownerless := checkoutPacto("^3.0.0")
	ownerless.Status.Contract.Owner = nil
	snap, _ = Snapshot(context.Background(), []PactoView{ownerless}, nil, []Revision{from, to}, now, Members{})
	if p := PlanFor(context.Background(), PlanInput{Spec: rb, Stage: stageSpec(), Status: StageStatus{Pointer: dB}, From: from, To: to,
		Snapshot: snap, Class: ClassAgent}); strings.Join(p.Floor.Owners, ",") != "team-payments" {
		t.Fatalf("a consumer with no team asks the service's team: %+v", p.Floor)
	}
}

// TestPlanContractMovedDomain: the impact is keyed on the candidate's own
// domain, so a version published elsewhere would drop every consumer
// declared against the old one. A moved contract is Unknown for a person,
// even on a Stage that declares its graph complete.
func TestPlanContractMovedDomain(t *testing.T) {
	old, moved := bundle("payments", "1.0.0"), bundle("payments", "2.0.0")
	old.Contract.Workload, moved.Contract.Workload = "service", "job" // BREAKING
	from := rev(dA, c1, old)
	to := Revision{Digest: dB, ContractRef: "oci://elsewhere.example/pactos/payments@" + c2, Bundle: moved}
	snap, err := Snapshot(context.Background(), []PactoView{checkoutPacto("^1.0.0")}, nil, []Revision{from, to}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	in := PlanInput{Spec: promote(dA, dB), Stage: stageSpec(), Status: StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}},
		From: from, To: to, Snapshot: snap, Class: ClassAgent}
	in.Stage.Gates.Impact.DeclaredConsumersOnly = true
	p := autonomousPlan(in)
	if v := verdict(t, p, GateImpact); v.Result != Unknown || p.Floor.Decision != AcceptUnknown || ClearedBreaking(&p) ||
		!strings.Contains(v.Message, `the contract moved from "reg.example/pactos" to "elsewhere.example/pactos"`) {
		t.Fatalf("a contract that moved domain must not clear: %+v", p)
	}
}

func TestPlanBreakingChangeAsksOnlyTheBrokenConsumersOwners(t *testing.T) {
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "2.0.0"))
	other := checkoutPacto("^1.0.0")
	other.Metadata.Name = "ledger"
	other.Status.Contract = &ContractInfoView{ServiceName: "ledger", Version: "3.0.0", Owner: &contract.Owner{Team: "team-ledger"}}
	other.Status.Dependencies = []DependencyView{{Name: "payments", Ref: "oci://reg.example/pactos/payments", Required: true, Compatibility: ">=1.0.0"}}
	p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, to, checkoutPacto("^1.0.0"), other)
	if p.Predicted != PredictHeld || p.Floor.Decision != Approve {
		t.Fatalf("want Held for approval, got %+v", p)
	}
	if strings.Join(p.Floor.Owners, ",") != "team-checkout" || strings.Join(p.Floor.Consumers, ",") != "checkout" {
		t.Fatalf("floor must name only checkout and its owners: %+v", p.Floor)
	}
	if !strings.Contains(p.Question, "team-checkout") || !strings.Contains(p.Question, "checkout (accepts ^1.0.0)") || strings.Contains(p.Question, "ledger") {
		t.Fatalf("question %q", p.Question)
	}
}

// TestPlanOwnerChangeAsksTheTeamThatOwnsItNow: who owns the service decides
// every later question, so a version that changes service.owner is approved
// by the running team on every level, whoever raised it; and with the running
// contract unreadable, the incoming version never names who answers.
func TestPlanOwnerChangeAsksTheTeamThatOwnsItNow(t *testing.T) {
	from := rev(dA, c1, bundle("payments", "1.0.0"))
	moved := bundle("payments", "1.0.1")
	moved.Contract.Service.Owner = contract.Owner{Team: "team-mallory"}
	for _, class := range []ActorClass{ClassAgent, ClassHuman} {
		snap, _ := Snapshot(context.Background(), nil, nil, []Revision{from, rev(dB, c2, moved)}, now, Members{})
		p := autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: stageSpec(), Snapshot: snap, Class: class,
			Status: StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}}, From: from, To: rev(dB, c2, moved)})
		if !p.Floor.Human || p.Floor.Decision != Approve || strings.Join(p.Floor.Owners, ",") != "team-payments" ||
			!strings.Contains(p.Question, "changes who owns payments (service.owner.team)") {
			t.Fatalf("%s: an owner change must be approved by the running team: %+v", class, p)
		}
	}
	// A plan that already asks a person (here, to accept that the version to
	// roll back to never verified) now asks for an approval from that team.
	snap, _ := Snapshot(context.Background(), nil, nil, []Revision{from, rev(dB, c2, moved)}, now, Members{})
	p := autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: stageSpec(), Snapshot: snap, Class: ClassAgent,
		Status: StageStatus{Pointer: dA, Published: []string{dB}}, From: from, To: rev(dB, c2, moved)})
	if p.Floor.Decision != Approve || !strings.HasPrefix(p.Question, "sha256:bbbbbbbbbbbb… changes who owns payments") ||
		!strings.Contains(p.Question, "never verified here") {
		t.Fatalf("an owner change on a held plan: %+v", p)
	}
	// Only the owner Pacto asks counts: new contacts, or a new DRI under the
	// same team, change nobody who answers, so nothing waits for a person.
	for name, o := range map[string]contract.Owner{
		"contacts": {Team: "team-payments", Contacts: []contract.OwnerContact{{Type: "email", Value: "pay@example.com"}}},
		"dri":      {Team: "team-payments", DRI: "alice"},
	} {
		edited := bundle("payments", "1.0.1")
		edited.Contract.Service.Owner = o
		snap, _ := Snapshot(context.Background(), nil, nil, []Revision{from, rev(dB, c2, edited)}, now, Members{})
		p := autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: stageSpec(), Snapshot: snap, Class: ClassAgent,
			Status: StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}}, From: from, To: rev(dB, c2, edited)})
		if p.Floor.Human || verdict(t, p, GateDiff).Citation["owner"] != "" {
			t.Fatalf("%s-only owner edit must not wait: %+v", name, p)
		}
	}
	unread := Revision{Digest: dA, ContractRef: "oci://reg.example/pactos/payments@" + c1, Err: "pull failed"}
	in := PlanInput{Spec: promote(dA, dB), Stage: stageSpec(), From: unread, To: rev(dB, c2, moved)}
	if team := serviceTeam(in); team != nil {
		t.Fatalf("an unreadable running contract asks nobody the new version names: %v", team)
	}
	in.From = Revision{}
	if team := serviceTeam(in); strings.Join(team, ",") != "team-mallory" {
		t.Fatalf("a first version is routed to its own team: %v", team)
	}
}

func TestPlanRoutesEveryOtherQuestionToTheServiceTeam(t *testing.T) {
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "1.1.0"))
	p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, to, checkoutPacto("^1.0.0"))
	if p.Floor.Human || strings.Join(p.Floor.Owners, ",") != "team-payments" || p.Question != "" {
		t.Fatalf("with no question asked, a later verify hold still goes to the service's team: %+v", p)
	}
	unread := Revision{Digest: dB, ContractRef: "oci://reg.example/pactos/payments@" + c2, Err: "pull failed"}
	p = planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, unread)
	if strings.Join(p.Floor.Owners, ",") != "team-payments" || !strings.HasSuffix(p.Question, "Asked of: team-payments") {
		t.Fatalf("an unknown asks the running version's team: %+v", p)
	}
	// The incoming version's author does not pick who approves it.
	hijack := bundle("payments", "1.1.0")
	hijack.Contract.Service.Owner = contract.Owner{Team: "system:authenticated"}
	p = planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, rev(dB, c2, hijack))
	if strings.Join(p.Floor.Owners, ",") != "team-payments" {
		t.Fatalf("the running version's team is asked, not the one the new version names: %+v", p.Floor)
	}
	anon := bundle("payments", "1.1.0")
	anon.Contract.Service.Owner = contract.Owner{}
	p = planWith(t, promote("", dB), StageStatus{}, Revision{}, Revision{Digest: dB, ContractRef: "oci://reg.example/pactos/payments@" + c2, Bundle: anon})
	if len(p.Floor.Owners) != 0 {
		t.Fatalf("no team declared anywhere: %+v", p)
	}
}

// TestPlanSaysWhoAnswersWithNoTeam: a breaking change whose consumer declares
// no team asks the service's team, never "any person" while owners name one;
// with no team anywhere the question warns who may answer.
func TestPlanSaysWhoAnswersWithNoTeam(t *testing.T) {
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "2.0.0"))
	ownerless := checkoutPacto("^1.0.0")
	ownerless.Status.Contract.Owner = nil
	p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, to, ownerless)
	if strings.Join(p.Floor.Owners, ",") != "team-payments" || !strings.Contains(p.Question, "Asked of: team-payments") {
		t.Fatalf("an ownerless consumer's break asks the service's team: %+v", p)
	}
	anon := bundle("payments", "1.1.0")
	anon.Contract.Service.Owner = contract.Owner{}
	stage := stageSpec()
	stage.Approval.Always = true
	first := Revision{Digest: dB, ContractRef: "oci://reg.example/pactos/payments@" + c2, Bundle: anon}
	snap, err := Snapshot(context.Background(), nil, nil, []Revision{first}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	for require, want := range map[bool]string{false: "Asked of: any person", true: "Asked of: nobody"} {
		p := autonomousPlan(PlanInput{Spec: promote("", dB), Stage: stage, Status: StageStatus{Published: []string{dB}},
			To: first, Snapshot: snap, Class: ClassAgent, RequireOwnerTeam: require})
		if !p.Floor.Human || len(p.Floor.Owners) != 0 || !strings.Contains(p.Question, want) || !strings.Contains(p.Question, "service.owner") {
			t.Fatalf("require=%v: %+v", require, p)
		}
	}
}

func TestPlanUnreadableContractWaitsForAPerson(t *testing.T) {
	from := rev(dA, c1, bundle("payments", "1.0.0"))
	to := Revision{Digest: dB, ContractRef: "oci://reg.example/pactos/payments@" + c2, Err: "pull failed"}
	p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, to)
	if p.Predicted != PredictHeld || p.Floor.Decision != AcceptUnknown || verdict(t, p, GateDiff).Result != Unknown ||
		verdict(t, p, GateImpact).Result != Unknown || !strings.Contains(p.Question, "pull failed") {
		t.Fatalf("an unreadable contract must hold for accept-unknown: %+v", p)
	}
	from.Bundle, from.Err = nil, "gone"
	to = rev(dB, c2, bundle("payments", "1.1.0"))
	if p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA}, from, to); verdict(t, p, GateDiff).Result != Unknown {
		t.Fatalf("an unreadable running contract is Unknown: %+v", p)
	}
}

func TestPlanUnreconciledConsumerMakesTheGraphPartial(t *testing.T) {
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "1.1.0"))
	var raw PactoView
	raw.Metadata.Namespace, raw.Metadata.Name = "prod", "fresh"
	p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, to, raw)
	if v := verdict(t, p, GateImpact); v.Result != Unknown || !strings.Contains(v.Citation["limitations"], "PACTO_NOT_RECONCILED") || !strings.Contains(v.Message, limitationWords["PACTO_NOT_RECONCILED"]) {
		t.Fatalf("an unreconciled Pacto must make impact Unknown: %+v", v)
	}
}

func TestPlanUnknownRangeAndUnverifiedInverseAreUnknown(t *testing.T) {
	old := bundle("payments", "1.0.0")
	old.Contract.Workload = "service"
	nu := bundle("payments", "1.1.0")
	nu.Contract.Workload = "job"
	from, to := rev(dA, c1, old), rev(dB, c2, nu)
	p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA}, from, to, checkoutPacto(""))
	v := verdict(t, p, GateImpact)
	if v.Result != Unknown || !strings.Contains(v.Message, "never verified") || !strings.Contains(v.Message, "checkout has no usable compatibility range") {
		t.Fatalf("want Unknown for the unverified inverse and the rangeless consumer: %+v", v)
	}
}

func TestPlanFirstVersion(t *testing.T) {
	to := rev(dB, c2, bundle("payments", "1.0.0"))
	p := planWith(t, promote("", dB), StageStatus{}, Revision{}, to, checkoutPacto("^1.0.0"))
	if p.Predicted != PredictProceeds || verdict(t, p, GateDiff).Citation["classification"] != "INITIAL" {
		t.Fatalf("first version: %+v", p)
	}
}

func TestPlanRefusals(t *testing.T) {
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "1.1.0"))
	cases := map[string]struct {
		spec   OperationSpec
		status StageStatus
		want   string
	}{
		"pointer moved": {promote(dC, dB), StageStatus{Pointer: dA}, "PointerMoved"},
		"failed digest": {promote(dA, dB), StageStatus{Pointer: dA, FailedDigests: []string{dB}}, "FailedDigest"},
		"agent override": {OperationSpec{Type: TypeOverride, Facet: FacetPointer, Params: Params{From: dA, To: dB}},
			StageStatus{Pointer: dA}, "NotPermitted"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p := planWith(t, tc.spec, tc.status, from, to)
			if p.Predicted != PredictRejected || len(p.Conflicts) != 1 || !strings.HasPrefix(p.Conflicts[0], tc.want) {
				t.Fatalf("want %s, got %+v", tc.want, p)
			}
		})
	}
	wrong := rev(dB, c2, bundle("orders", "1.0.0"))
	if p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA}, from, wrong); p.Predicted != PredictRejected || verdict(t, p, GateDiff).Result != Fail {
		t.Fatalf("a contract for another service is a Fail: %+v", p)
	}
}

func TestPlanFrozenWaitsAndPolicyRaisesTheFloor(t *testing.T) {
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "1.1.0"))
	p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}, Frozen: true, FrozenReason: "Errored"}, from, to)
	if p.Predicted != PredictWaits || !strings.Contains(strings.Join(p.Conflicts, ""), "StageFrozen: Errored") {
		t.Fatalf("frozen: %+v", p)
	}
	snap, _ := Snapshot(context.Background(), nil, nil, []Revision{from, to}, now, Members{})
	st := stageSpec()
	st.Approval.Always = true
	p = autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: st, Status: StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}},
		From: from, To: to, Snapshot: snap, Class: ClassAgent})
	if p.Predicted != PredictHeld || p.Floor.Decision != Approve || !strings.Contains(p.Question, "every promote") {
		t.Fatalf("approval.always: %+v", p)
	}
	rb := OperationSpec{Type: TypeRollback, Facet: FacetPointer, Params: Params{From: dA, To: dB}}
	if p := planWith(t, rb, StageStatus{Pointer: dA, Frozen: true}, from, to); p.Predicted != PredictProceeds {
		t.Fatalf("a rollback is exempt from the freeze: %+v", p)
	}
}

func TestShortAndHelpers(t *testing.T) {
	if short("") != "(none)" || short("abc") != "abc" || short(dA) != "sha256:aaaaaaaaaaaa…" {
		t.Fatal("short")
	}
	if !strings.HasPrefix(ownersOrAnyone(nil, false), "any person") || !strings.HasPrefix(ownersOrAnyone(nil, true), "nobody") ||
		limitationCodes(nil) != "a source is not available" {
		t.Fatal("helpers")
	}
}

func TestSnapshotListErrorIsPartial(t *testing.T) {
	snap, err := Snapshot(context.Background(), nil, errors.New("no Pacto CRD"), nil, now, Members{})
	if err != nil || snap.Completeness != "partial" {
		t.Fatalf("an unreadable Pacto list must make the graph partial: %v %s", err, snap.Completeness)
	}
}

func TestPlanConsumerOutsideTheDomainIsUnknown(t *testing.T) {
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "1.1.0"))
	inline := checkoutPacto("^1.0.0")
	inline.Status.Contract.ResolvedRef = ""
	twin := inline
	twin.Metadata.Namespace = "test"
	p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, to, inline, twin)
	v := verdict(t, p, GateImpact)
	if v.Result != Unknown || strings.Count(v.Message, "checkout depends on payments") != 1 {
		t.Fatalf("a consumer the graph cannot place must hold the change, once: %+v", v)
	}
}

func checkPublishedCase(t *testing.T, name string, p Plan, result Result, msg string) {
	t.Helper()
	v := verdict(t, p, GatePublished)
	if v.Result != result || !strings.Contains(v.Message, msg) {
		t.Errorf("%s: %s %q", name, v.Result, v.Message)
	}
	// A refused change asks nobody anything, even on a Stage that asks a
	// person to approve every promote.
	if result == Fail && (p.Predicted != PredictRejected || len(p.Verdicts) != 1 || p.Question != "" || p.Floor.Human) {
		t.Errorf("%s: a version pacto publish did not publish goes no further: %+v", name, p)
	}
	if result == Unknown && (p.Predicted != PredictHeld || p.Floor.Decision != AcceptUnknown || !strings.Contains(p.Question, "cannot tell")) {
		t.Errorf("%s: Unknown holds for a person: %+v", name, p)
	}
}

// TestPublishedGate: a promote is admitted only for a version pacto publish
// published. Anything else is refused before any other gate runs.
func TestPublishedGate(t *testing.T) {
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "1.1.0"))
	plan := func(stage StageSpec, status StageStatus, to Revision, upstream *StageStatus) Plan {
		snap, _ := Snapshot(context.Background(), nil, nil, []Revision{from, to}, now, Members{})
		return autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: stage, Status: status, From: from, To: to,
			Snapshot: snap, Class: ClassAgent, Upstream: upstream, UpstreamErr: "untrusted key"})
	}
	oci, up, none, remote := stageSpec(), stageSpec(), stageSpec(), stageSpec()
	remote.Candidates = Candidates{UpstreamRecords: &RemoteStage{Repository: "reg/streams", Stream: "c2/test/payments"}}
	up.Candidates = Candidates{UpstreamStage: &StageRef{Name: "payments", Namespace: "test"}}
	up.Approval.Always = true
	none.Candidates = Candidates{}
	published := StageStatus{Pointer: dA, Published: []string{dB}, Verified: []string{dA}}
	cases := []struct {
		name   string
		p      Plan
		result Result
		msg    string
	}{
		{"oci published", plan(oci, published, to, nil), Pass, "is signed and names its contract"},
		{"oci never verified", plan(oci, StageStatus{Pointer: dA}, to, nil), Fail, "Flux has not verified a signature"},
		{"oci no contract", plan(oci, published, Revision{Digest: dB, NoContract: true, Err: "no annotation"}, nil), Fail, "names no digest-pinned"},
		{"oci unreadable", plan(oci, published, Revision{Digest: dB, Err: "registry down"}, nil), Unknown, "registry down"},
		{"upstream offered", plan(up, StageStatus{Pointer: dA}, to, &StageStatus{Verified: []string{dB}, Offered: []string{dB}}), Pass, "passed pacto.published and verified on the upstream Stage"},
		{"upstream failed", plan(up, StageStatus{Pointer: dA}, to, &StageStatus{FailedDigests: []string{dB}}), Fail, "failed after release on the upstream Stage test/payments"},
		{"upstream not verified", plan(up, StageStatus{Pointer: dA}, to, &StageStatus{Offered: []string{dB}}), Fail,
			"is not offered by the upstream Stage test/payments: it never passed pacto.published there or never verified, so it is not a " +
				"candidate here. Promote it on test/payments first, and plan again here once it verifies there"},
		// Verified there, but on an accepted unknown or before the published
		// rule existed, or only signed there: never offered.
		{"upstream only verified", plan(up, StageStatus{Pointer: dA}, to, &StageStatus{Verified: []string{dB}}), Fail, "is not offered"},
		{"upstream only signed", plan(up, StageStatus{Pointer: dA}, to, &StageStatus{Verified: []string{dB}, Published: []string{dB}}), Fail, "is not offered"},
		// Never an unknown a person could accept.
		{"upstream unreadable", plan(up, StageStatus{Pointer: dA}, to, nil), Fail, "untrusted key, so it offers no candidate"},
		{"remote offered", plan(remote, StageStatus{Pointer: dA}, to, &StageStatus{Verified: []string{dB}, Offered: []string{dB}}), Pass, "verified on the upstream Stage"},
		{"remote unverifiable", plan(remote, StageStatus{Pointer: dA}, to, nil), Fail, "c2/test/payments (records in reg/streams) cannot be read or verified (untrusted key)"},
		{"no source", plan(none, published, to, nil), Fail, "names no candidate source"},
	}
	snap, _ := Snapshot(context.Background(), nil, nil, []Revision{from, to}, now, Members{})
	silent := autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: up, Status: StageStatus{Pointer: dA}, From: from, To: to, Snapshot: snap, Class: ClassAgent})
	cases = append(cases, struct {
		name   string
		p      Plan
		result Result
		msg    string
	}{"upstream unreadable, no reason", silent, Fail, "does not exist or cannot be read"})
	for _, c := range cases {
		checkPublishedCase(t, c.name, c.p, c.result, c.msg)
	}
	// A verdict on a remote upstream cites the newest record it read.
	view := &StageStatus{Verified: []string{dB}, Offered: []string{dB}, Stream: Stream{ID: "c2/test/payments", Seq: 7, Head: "sha256:r7"}}
	v := verdict(t, plan(remote, StageStatus{Pointer: dA}, to, view), GatePublished)
	if v.Citation["upstreamHead"] != "sha256:r7" || v.Citation["upstreamSeq"] != "7" {
		t.Errorf("remote citation: %+v", v.Citation)
	}
	if v := verdict(t, plan(up, StageStatus{Pointer: dA}, to, view), GatePublished); v.Citation["upstreamHead"] != "" {
		t.Errorf("a local upstream has no records to cite: %+v", v.Citation)
	}
}

// TestRecordsRequired: a Stage that requires records holds every promote or
// rollback automation raises for a person while records are not written, and
// lets people, freezes and a recorder that keeps up through.
func TestRecordsRequired(t *testing.T) {
	ready := func(status string) []Condition {
		return []Condition{{Type: ConditionRecordStoreReady, Status: status, Reason: "RegistryUnavailable", Message: "down"}}
	}
	rb := OperationSpec{Type: TypeRollback, Facet: FacetPointer, Params: Params{From: dA, To: dB}}
	freeze := OperationSpec{Type: TypeFreeze, Facet: FacetFreeze, Params: Params{From: dA}}
	st := stageSpec()
	st.Records.Required = true
	for _, c := range []struct {
		name   string
		spec   OperationSpec
		stage  StageSpec
		status StageStatus
		class  ActorClass
		held   string
	}{
		{"no recorder report", rb, st, StageStatus{Pointer: dA}, ClassController, "has not reported"},
		{"recorder down", rb, st, StageStatus{Pointer: dA, Conditions: ready("False")}, ClassAgent, "RegistryUnavailable: down"},
		{"backlog", rb, st, StageStatus{Pointer: dA, Conditions: ready("True"), Stream: Stream{Seq: 9, RecordedSeq: 3}}, ClassAgent, "6 operations wait"},
		{"keeping up", rb, st, StageStatus{Pointer: dA, Conditions: ready("True"), Stream: Stream{Seq: 8, RecordedSeq: 3}}, ClassAgent, ""},
		{"a person", rb, st, StageStatus{Pointer: dA}, ClassHuman, ""},
		{"a freeze", freeze, st, StageStatus{Pointer: dA}, ClassController, ""},
		{"not required", rb, stageSpec(), StageStatus{Pointer: dA}, ClassAgent, ""},
	} {
		p := autonomousPlan(PlanInput{Spec: c.spec, Stage: c.stage, Status: c.status, Class: c.class})
		switch {
		case c.held == "" && p.Predicted != PredictProceeds:
			t.Errorf("%s: %+v", c.name, p)
		case c.held != "" && (p.Predicted != PredictHeld || p.Floor.Decision != Approve || !strings.Contains(p.Question, c.held)):
			t.Errorf("%s: %+v", c.name, p)
		}
	}
	// A promote that already asks a person keeps its own question.
	st.Approval.Always = true
	p := autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: st, Status: StageStatus{Pointer: dA, Published: []string{dB}}, Class: ClassAgent})
	if p.Predicted == PredictHeld && strings.Contains(p.Question, "requires records") {
		t.Errorf("records replaced the promote's own question: %+v", p)
	}
}

func TestStillPasses(t *testing.T) {
	pass := Verdict{Gate: "g", Result: Pass}
	unknown := Verdict{Gate: "u", Result: Unknown}
	prev := Plan{Verdicts: []Verdict{pass, unknown}, Floor: Floor{Human: true, Decision: AcceptUnknown}}
	if !StillPasses(prev, Plan{Verdicts: []Verdict{pass}}) {
		t.Fatal("same passes, no new floor")
	}
	if StillPasses(prev, Plan{Verdicts: []Verdict{{Gate: "g", Result: Unknown}}}) {
		t.Fatal("a pass that came back Unknown")
	}
	if StillPasses(prev, Plan{Verdicts: []Verdict{pass}, Floor: Floor{Human: true, Decision: Approve}}) {
		t.Fatal("an approval-needing floor accept-unknown never answered")
	}
	// An approval routed to one team does not answer a question for another.
	approved := Plan{Verdicts: []Verdict{pass}, Floor: Floor{Human: true, Decision: Approve, Owners: []string{"team-payments"}}}
	if !StillPasses(approved, approved) {
		t.Fatal("the same question is answered")
	}
	if StillPasses(approved, Plan{Verdicts: []Verdict{pass}, Floor: Floor{Human: true, Decision: Approve, Owners: []string{"team-checkout"}, Consumers: []string{"checkout"}}}) {
		t.Fatal("a question now routed to the consumer's team needs that team")
	}
	if StillPasses(approved, Plan{Verdicts: []Verdict{pass}, Floor: Floor{Human: true, Decision: Approve, Owners: []string{"team-payments"}, Consumers: []string{"checkout"}}}) {
		t.Fatal("a consumer nobody was asked about needs a new answer")
	}
	// Accepting one unknown does not accept a different one.
	seen := Verdict{Gate: GateImpact, Result: Unknown, Message: "the graph is partial"}
	au := Plan{Verdicts: []Verdict{seen}, Floor: Floor{Human: true, Decision: AcceptUnknown}}
	if !StillPasses(au, au) {
		t.Fatal("the same unknown is accepted")
	}
	other := seen
	other.Message = "orders cannot be seen"
	if StillPasses(au, Plan{Verdicts: []Verdict{other}, Floor: au.Floor}) {
		t.Fatal("a different unknown needs a new answer")
	}
}

// autonomousPlan plans on an autonomous Stage unless the input names a level:
// the gate and floor tests predate the ladder and judge what a fully
// automatic Stage does.
func autonomousPlan(in PlanInput) Plan {
	if in.Status.Level == "" {
		in.Status.Level = LevelAutonomous
	}
	if in.Now.IsZero() {
		in.Now = now
	}
	return PlanFor(context.Background(), in)
}

// TestPlanHoldsAnEvalCheckWithNoSuite: an eval check that names no suite runs
// the only check the version ships, so a version that ships none, or more
// than one, is held for a person; a non-eval check without a suite holds
// nothing.
func TestPlanHoldsAnEvalCheckWithNoSuite(t *testing.T) {
	from := rev(dA, c1, bundle("payments", "1.0.0"))
	one := []contract.Check{{Name: "evals", File: "evals.yaml"}}
	two := append(slices.Clone(one), contract.Check{Name: "refunds", File: "refunds.yaml"})
	for _, tc := range []struct {
		provider string
		checks   []contract.Check
		held     string
	}{
		{"runner", nil, "names no suite and the contract"},
		{"runner", two, "ships more than one check"},
		{"runner", one, ""},
		{"webhook", nil, ""},
	} {
		to := rev(dB, c2, bundle("payments", "1.1.0"))
		// Both ship the same suites: a suite change is held on its own.
		to.Bundle.Contract.Checks, from.Bundle.Contract.Checks = tc.checks, tc.checks
		snap, err := Snapshot(context.Background(), []PactoView{checkoutPacto("^1.0.0")}, nil, []Revision{from, to}, now, Members{})
		if err != nil {
			t.Fatal(err)
		}
		stage := stageSpec()
		stage.Gates.Verify.Checks = []GateCheck{{Name: "quality", Provider: tc.provider}}
		p := autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: stage, From: from, To: to, Snapshot: snap, Class: ClassAgent,
			// A client plans with the types the chart publishes, as the promoter does with its providers.
			Gates:  ClassPolicy{GateProviders: map[string]string{"runner": ProviderEval, "webhook": ProviderHTTP}}.PlanGates(),
			Status: StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}}})
		if tc.held == "" {
			if p.Predicted != PredictProceeds || slices.ContainsFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateSuites }) {
				t.Errorf("%s %d checks: %+v", tc.provider, len(tc.checks), p)
			}
			continue
		}
		v := verdict(t, p, GateSuites)
		if p.Predicted != PredictHeld || v.Result != Unknown || p.Floor.Decision != AcceptUnknown || !strings.Contains(p.Question, tc.held) {
			t.Errorf("%s %d checks: %+v %+v", tc.provider, len(tc.checks), p, v)
		}
	}
}

// TestPlanHoldsAVersionThatDoesNotShipTheSuite: a Stage check that runs a
// suite the version's contract does not ship holds the promote for a person,
// neither failing nor passing it; one it ships changes nothing.
func TestPlanHoldsAVersionThatDoesNotShipTheSuite(t *testing.T) {
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "1.1.0"))
	to.Bundle.Contract.Checks = []contract.Check{{Name: "evals", File: "evals.yaml"}}
	from.Bundle.Contract.Checks = to.Bundle.Contract.Checks
	snap, err := Snapshot(context.Background(), []PactoView{checkoutPacto("^1.0.0")}, nil, []Revision{from, to}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	for suite, held := range map[string]bool{"evals": false, "refunds": true} {
		stage := stageSpec()
		stage.Gates.Verify.Checks = []GateCheck{{Name: "quality", Provider: "runner", Suite: suite}}
		p := autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: stage, From: from, To: to, Snapshot: snap, Class: ClassAgent,
			Status: StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}}})
		if !held {
			if p.Predicted != PredictProceeds || slices.ContainsFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateSuites }) {
				t.Errorf("shipped suite: %+v", p)
			}
			continue
		}
		v := verdict(t, p, GateSuites)
		if p.Predicted != PredictHeld || v.Result != Unknown || p.Floor.Decision != AcceptUnknown ||
			!strings.Contains(p.Question, "the check quality runs the suite refunds, but the contract of") {
			t.Errorf("missing suite: %+v %+v", p, v)
		}
	}
}

// TestPlanHoldsAVersionThatChangedAPinnedSuite: a Stage check that pins its
// suite's digest holds a version whose suite has other bytes, or whose suite
// cannot be read, for a person before it ships; the pinned bytes ship.
func TestPlanHoldsAVersionThatChangedAPinnedSuite(t *testing.T) {
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "1.1.0"))
	to.Bundle.Contract.Checks = []contract.Check{{Name: "evals", File: "evals/suite.yaml"}}
	from.Bundle.Contract.Checks = to.Bundle.Contract.Checks
	snap, err := Snapshot(context.Background(), []PactoView{checkoutPacto("^1.0.0")}, nil, []Revision{from, to}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	other := "sha256:" + strings.Repeat("0", 64)
	for _, tc := range []struct {
		pin  string
		fs   fs.FS
		held string
	}{
		{suiteDigest, fstest.MapFS{"evals/suite.yaml": {Data: []byte("cases: []\n")}}, ""},
		{other, fstest.MapFS{"evals/suite.yaml": {Data: []byte("cases: []\n")}}, "the version changed the suite that judges it"},
		{other, nil, "pins its suite, but the bundle"},
	} {
		to.Bundle.FS = tc.fs
		stage := stageSpec()
		stage.Gates.Verify.Checks = []GateCheck{{Name: "quality", Provider: "runner", Suite: "evals", SuiteDigest: tc.pin}}
		p := autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: stage, From: from, To: to, Snapshot: snap, Class: ClassAgent,
			Status: StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}}})
		if tc.held == "" {
			if p.Predicted != PredictProceeds {
				t.Errorf("the pinned suite: %+v", p)
			}
			continue
		}
		v := verdict(t, p, GateSuites)
		if p.Predicted != PredictHeld || v.Result != Unknown || p.Floor.Decision != AcceptUnknown || !strings.Contains(p.Question, tc.held) {
			t.Errorf("%s: %+v", tc.held, p)
		}
	}
}

// A dependency's requires survive the trip from the Pacto status into the
// rebuilt contract, so impact can name a guarantee the candidate refuses.
func TestRevisionFromStatus_KeepsRequires(t *testing.T) {
	p := checkoutPacto("^1.0.0")
	if err := json.Unmarshal([]byte(`[{"name":"payments","ref":"oci://reg.example/pactos/payments","required":true,"compatibility":"^1.0.0",
		"requires":[{"interface":"events","delivery":"at-least-once"}]}]`), &p.Status.Dependencies); err != nil {
		t.Fatal(err)
	}
	rev, _ := revisionFromStatus(p)
	got := rev.Bundle.Contract.Dependencies[0].Requires
	if len(got) != 1 || got[0].Interface != "events" || got[0].Delivery != "at-least-once" {
		t.Fatalf("requires = %+v", got)
	}
}

// older is p as an operator that predates status.statusFormat wrote it: with
// no guarantees and no requirements recorded.
func older(p PactoView) PactoView {
	p.Status.StatusFormat = 0
	return p
}

// A fleet rebuilt from Pacto status checks what a consumer requires against
// the interfaces the provider's status records, as a fleet built from bundles
// does: unmet when the provider does not promise it, met when it does and
// unknown when no Pacto of the provider is in the cluster or an older operator
// wrote the provider's status, which then records no guarantees at all.
func TestSnapshotFromStatusEvaluatesGuarantees(t *testing.T) {
	checkout := checkoutPacto("^1.0.0")
	checkout.Status.Dependencies[0].Requires = []contract.Requirement{{Interface: "api", Guarantees: contract.Guarantees{Idempotent: true}}}
	payments := func(g *contract.Guarantees) PactoView {
		p := paymentsPacto(nil)
		p.Status.Interfaces = []contract.Interface{{Name: "api", Type: "openapi", Guarantees: g,
			Lifecycle: &contract.InterfaceLifecycle{Deprecated: "2026-09-01"}, CompatibilityEpoch: 2}}
		return p
	}
	for _, tc := range []struct {
		name   string
		pactos []PactoView
		want   string
	}{
		{"unmet", []PactoView{checkout, payments(nil)}, fleet.GuaranteeUnmet},
		{"met", []PactoView{checkout, payments(&contract.Guarantees{Idempotent: true})}, fleet.GuaranteeMet},
		{"provider absent", []PactoView{checkout}, fleet.GuaranteeUnknown},
		{"provider status predates guarantees", []PactoView{checkout, older(payments(nil))}, fleet.GuaranteeUnknown},
	} {
		snap, err := Snapshot(context.Background(), tc.pactos, nil, nil, now, Members{})
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(snap.Relationships, func(r fleet.Relationship) bool { return r.To == "payments" })
		if i < 0 {
			t.Fatalf("%s: no checkout -> payments relationship", tc.name)
		}
		r := snap.Relationships[i]
		if r.GuaranteeStatus != tc.want {
			t.Errorf("%s: guarantee status = %q (%s), want %q", tc.name, r.GuaranteeStatus, r.GuaranteeReason, tc.want)
		}
		if tc.want == fleet.GuaranteeUnmet && (len(r.Unmet) != 1 || r.Unmet[0].Guarantee != "idempotent" ||
			len(r.DeprecatedInterfaces) != 1 || r.DeprecatedInterfaces[0].Deprecated != "2026-09-01") {
			t.Errorf("%s: the provider interface from status was lost: %+v", tc.name, r)
		}
	}
}

// Impact over a fleet rebuilt from Pacto status names the guarantee a
// candidate refuses to a consumer whose status records the requirement.
func TestImpactFromStatusSeesUnmetGuarantee(t *testing.T) {
	checkout := checkoutPacto("^1.0.0")
	checkout.Status.Dependencies[0].Requires = []contract.Requirement{{Interface: "api", Guarantees: contract.Guarantees{Idempotent: true}}}
	old, nu := bundle("payments", "1.0.0"), bundle("payments", "1.1.0")
	old.Contract.Interfaces = []contract.Interface{{Name: "api", Type: "openapi", Guarantees: &contract.Guarantees{Idempotent: true}}}
	nu.Contract.Interfaces = []contract.Interface{{Name: "api", Type: "openapi"}}
	snap, err := Snapshot(context.Background(), []PactoView{checkout}, nil, []Revision{rev(dA, c1, old), rev(dB, c2, nu)}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	res := impact.Analyze(context.Background(), old.Contract, nu.Contract, nil, nil, snap, impact.Options{Domain: "reg.example/pactos"})
	if len(res.Consumers) != 1 || len(res.Consumers[0].Unmet) != 1 || res.Consumers[0].Unmet[0].Guarantee != "idempotent" {
		t.Fatalf("impact lost the requirement the status records: %+v", res.Consumers)
	}
}

// TestPlanConsumerStatusPredatesRequires: a consumer whose status an older
// operator wrote records no requirements, so Pacto cannot tell whether a
// change that is not plainly non-breaking leaves one unmet: it asks a person
// to accept the unknown. A non-breaking change weakens no guarantee, so it
// cannot break a requirement and passes.
func TestPlanConsumerStatusPredatesRequires(t *testing.T) {
	old, major := bundle("payments", "1.0.0"), bundle("payments", "2.0.0")
	old.Contract.Workload, major.Contract.Workload = "service", "job" // BREAKING
	from := rev(dA, c1, old)
	for _, tc := range []struct {
		name     string
		to       *contract.Bundle
		consumer PactoView
		unknown  bool
	}{
		{"breaking, older status", major, older(checkoutPacto(">=1.0.0")), true},
		{"breaking, current status", major, checkoutPacto(">=1.0.0"), false},
		{"non-breaking, older status", bundle("payments", "1.0.1"), older(checkoutPacto("^1.0.0")), false},
	} {
		if tc.to.Contract.Service.Version == "1.0.1" {
			tc.to.Contract.Workload = "service"
		}
		p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, rev(dB, c2, tc.to), tc.consumer)
		v := verdict(t, p, GateImpact)
		if got := v.Result == Unknown && strings.Contains(v.Message, "checkout's status was written by an operator that does not record what it requires"); got != tc.unknown {
			t.Errorf("%s: want unknown %v, got %+v", tc.name, tc.unknown, v)
		}
	}
}

// envBundle is payments 1.1.0 declaring environments with the values files
// in files, against one configuration whose schema needs an integer replicas.
func envBundle(envs map[string]string, files map[string]string, schema bool) *contract.Bundle {
	b := bundle("payments", "1.1.0")
	cfg := contract.Configuration{Name: "app", Schema: "app.json"}
	if !schema {
		cfg = contract.Configuration{Name: "app", Ref: "oci://reg.example/pactos/platform@" + c3}
	}
	b.Contract.PactoVersion, b.Contract.Configurations = "2.3", []contract.Configuration{cfg}
	fsys := fstest.MapFS{"app.json": {Data: []byte(`{"type":"object","properties":{"replicas":{"type":"integer"}}}`)}}
	for _, name := range slices.Sorted(maps.Keys(envs)) {
		b.Contract.Environments = append(b.Contract.Environments, contract.Environment{Name: name, File: envs[name]})
	}
	for k, v := range files {
		fsys[k] = &fstest.MapFile{Data: []byte(v)}
	}
	b.FS = fsys
	return b
}

// TestPlanEnvironmentGate: a promote checks the version's values for the
// Stage's environment with pacto validate's environments stage. A contract
// with no environments is not judged; a missing environment or failing
// values hold the change for the service's team to approve; values Pacto
// cannot check hold it for a person to accept the unknown.
func TestPlanEnvironmentGate(t *testing.T) {
	prod := map[string]string{"prod.yaml": "app:\n  replicas: 3\n"}
	for _, c := range []struct {
		name     string
		to       *contract.Bundle
		result   Result
		decision Decision
		message  string
	}{
		{"no environments", bundle("payments", "1.1.0"), Pass, "", "not applicable: the contract of sha256:bbbbbbbbbbbb… declares no environments"},
		{"no matching environment", envBundle(map[string]string{"dev": "dev.yaml", "staging": "staging.yaml"}, nil, true), Pass, Approve,
			"version 1.1.0 declares no environment prod for Stage payments-prod (it declares dev, staging)"},
		{"invalid values", envBundle(map[string]string{"prod": "prod.yaml"}, map[string]string{"prod.yaml": "app:\n  replicas: many\n"}, true), Pass, Approve,
			"prod.yaml:2: ENVIRONMENT_VALUES_INVALID: environment prod: configuration app at /app/replicas: got string, want integer"},
		{"unknown configuration", envBundle(map[string]string{"prod": "prod.yaml"}, map[string]string{"prod.yaml": "ap: {}\n"}, true), Pass, Approve,
			"prod.yaml:1: ENVIRONMENT_UNKNOWN_CONFIGURATION"},
		{"unverified values", envBundle(map[string]string{"prod": "prod.yaml"}, prod, false), Unknown, AcceptUnknown,
			"ENVIRONMENT_VALUES_UNVERIFIED: environment prod: cannot check the values for configuration app"},
		{"values pass", envBundle(map[string]string{"prod": "prod.yaml"}, prod, true), Pass, "",
			"the values of environment prod satisfy the configuration schemas"},
	} {
		from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, c.to)
		p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, to)
		v := verdict(t, p, GateEnvironment)
		if v.Result != c.result || !strings.HasPrefix(v.Message, c.message) || p.Floor.Decision != c.decision || p.Floor.Human != (c.decision != "") {
			t.Errorf("%s: verdict %+v, floor %+v", c.name, v, p.Floor)
		}
		if c.decision != "" && (p.Predicted != PredictHeld || !strings.Contains(p.Question, c.message) ||
			!strings.Contains(p.Question, "Asked of: team-payments")) {
			t.Errorf("%s: want a hold for the service's team naming why, got %s %q", c.name, p.Predicted, p.Question)
		}
		if c.decision == "" && p.Predicted != PredictProceeds {
			t.Errorf("%s: want Proceeds, got %+v", c.name, p)
		}
	}
}

// TestPlanEnvironmentFindingWithoutFileNamesPath: an environment with no
// values file is checked on the configuration defaults, and a finding about
// it names the environment, since there is no file to name.
func TestPlanEnvironmentFindingWithoutFileNamesPath(t *testing.T) {
	for _, c := range []struct {
		name     string
		defaults map[string]any
		decision Decision
		message  string
	}{
		{"defaults missing a key", nil, Approve, "environments[0]: ENVIRONMENT_VALUES_MISSING: environment prod declares no values file: app needs replicas"},
		{"defaults pass", map[string]any{"replicas": 2}, "", "the values of environment prod satisfy the configuration schemas"},
	} {
		b := envBundle(map[string]string{"prod": ""}, map[string]string{"app.json": `{"type":"object","required":["replicas"]}`}, true)
		b.Contract.PactoVersion = "2.6"
		b.Contract.Configurations[0].Required, b.Contract.Configurations[0].Values = true, c.defaults
		p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, b))
		if v := verdict(t, p, GateEnvironment); v.Message != c.message || p.Floor.Decision != c.decision {
			t.Errorf("%s: verdict %+v, floor %+v", c.name, v, p.Floor)
		}
	}
}

// TestEnvironmentGateConfigRef: values for a configuration that names its
// schema by ref are checked against the schema the ref resolved to; a ref
// that did not resolve leaves them for a person to accept as unknown.
func TestEnvironmentGateConfigRef(t *testing.T) {
	platform := "reg.example/pactos/platform@" + c3
	for _, c := range []struct {
		name, values string
		reg          mapRegistry
		result       Result
		decision     Decision
		message      string
	}{
		{"resolved, valid", "app:\n  replicas: 3\n", mapRegistry{platform: platformBundle()}, Pass, "", "the values of environment prod satisfy the configuration schemas"},
		{"resolved, invalid", "app:\n  replicas: many\n", mapRegistry{platform: platformBundle()}, Pass, Approve,
			"prod.yaml:2: ENVIRONMENT_VALUES_INVALID: environment prod: configuration app at /app/replicas: got string, want integer"},
		{"unresolved", "app:\n  replicas: 3\n", mapRegistry{}, Unknown, AcceptUnknown,
			"ENVIRONMENT_VALUES_UNVERIFIED: environment prod: cannot check the values for configuration app: its schema comes from the contract oci://" + platform + ", which could not be resolved"},
	} {
		b := envBundle(map[string]string{"prod": "prod.yaml"}, map[string]string{"prod.yaml": c.values}, false)
		c.reg["r/consumer@"+c1] = b
		to := ResolveRevision(t.Context(), c.reg, "r/a", dB)
		to.ContractRef = rev(dB, c2, b).ContractRef // the gates before this one read it
		p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, rev(dA, c1, bundle("payments", "1.0.0")), to)
		v := verdict(t, p, GateEnvironment)
		if v.Result != c.result || !strings.HasPrefix(v.Message, c.message) || p.Floor.Decision != c.decision {
			t.Errorf("%s: verdict %+v, floor %+v", c.name, v, p.Floor)
		}
	}
}

// TestPlanEnvironmentGateRaisesAnUnknownToApprove: a confirmed environment gap
// on a change already held for an unknown asks for an approval, which covers
// both; it never lowers an approval to accepting an unknown.
func TestPlanEnvironmentGateRaisesAnUnknownToApprove(t *testing.T) {
	p := &Plan{Floor: Floor{Human: true, Decision: AcceptUnknown}, Question: "q"}
	holdFor(p, Approve, "why", "")
	if p.Floor.Decision != Approve || p.Question != "why. q" {
		t.Fatalf("got %+v", p)
	}
	holdFor(p, AcceptUnknown, "unseen", "")
	if p.Floor.Decision != Approve || p.Question != "unseen. why. q" {
		t.Fatalf("got %+v", p)
	}
}

// TestPlanUnmetRequiredGuaranteeHolds: a version that leaves a consumer
// without a guarantee its required dependency declares is held for that
// consumer's team, naming consumer, provider and guarantee, the consumers
// pacto impact lists. An optional dependency's unmet
// guarantee holds nothing. A rollback to such a version waits the same way.
func TestPlanUnmetRequiredGuaranteeHolds(t *testing.T) {
	old, nu := bundle("payments", "1.0.0"), bundle("payments", "1.1.0")
	old.Contract.Interfaces = []contract.Interface{{Name: "api", Type: "openapi"}}
	nu.Contract.Interfaces = old.Contract.Interfaces
	consumer := func(required bool) PactoView {
		p := checkoutPacto("^1.0.0")
		p.Status.Dependencies[0].Required = required
		p.Status.Dependencies[0].Requires = []contract.Requirement{{Interface: "api", Guarantees: contract.Guarantees{Idempotent: true}}}
		return p
	}
	const why = "checkout requires api idempotent true from payments, which offers nothing"
	from, to := rev(dA, c1, old), rev(dB, c2, nu)
	p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, to, consumer(true))
	if v := verdict(t, p, GateImpact); p.Predicted != PredictHeld || p.Floor.Decision != Approve || v.Message != "breaks checkout" ||
		!slices.Equal(p.Floor.Owners, []string{"team-checkout"}) || !slices.Equal(p.Floor.Consumers, []string{"checkout"}) ||
		p.Question != "payments 1.1.0 does not meet what its consumers require: "+why+". Approve shipping it anyway? Asked of: team-checkout" {
		t.Fatalf("an unmet required guarantee holds for the consumer's team: %+v", p)
	}
	if p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, from, to, consumer(false)); p.Predicted != PredictProceeds {
		t.Fatalf("an optional dependency's unmet guarantee holds nothing: %+v", p)
	}
	rb := promote(dB, dA)
	rb.Type = TypeRollback
	snap, err := Snapshot(context.Background(), []PactoView{consumer(true)}, nil, []Revision{to, from}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	p = PlanFor(context.Background(), PlanInput{Spec: rb, Stage: stageSpec(), Status: StageStatus{Pointer: dB}, From: to, To: from, Snapshot: snap, Class: ClassHuman})
	if p.Predicted != PredictHeld || !strings.Contains(p.Question, "Rolling payments back to 1.0.0 does not meet what its consumers require: checkout requires api idempotent") {
		t.Fatalf("a rollback that leaves a consumer's required guarantee unmet waits: %+v", p)
	}
}

// TestPlanEnvironmentHoldAddsTheServiceTeam: a version held for a consumer's
// team that also declares no environment for the Stage is not the consumer's
// call alone: the service's team approves its environment too, and the
// question names both teams.
func TestPlanEnvironmentHoldAddsTheServiceTeam(t *testing.T) {
	old := bundle("payments", "1.0.0")
	old.Contract.Interfaces = []contract.Interface{{Name: "api", Type: "openapi"}}
	nu := envBundle(map[string]string{"dev": "dev.yaml"}, map[string]string{"dev.yaml": "app:\n  replicas: 1\n"}, true)
	nu.Contract.Interfaces = old.Contract.Interfaces
	consumer := checkoutPacto("^1.0.0")
	consumer.Status.Dependencies[0].Requires = []contract.Requirement{{Interface: "api", Guarantees: contract.Guarantees{Idempotent: true}}}
	p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, rev(dA, c1, old), rev(dB, c2, nu), consumer)
	if p.Floor.Decision != Approve || !slices.Equal(p.Floor.Owners, []string{"team-checkout", "team-payments"}) ||
		!strings.Contains(p.Question, "Asked of: team-checkout, team-payments") || !strings.Contains(p.Question, "declares no environment prod") {
		t.Fatalf("the environment hold must add the service's team: %+v", p)
	}
}

// TestPlanUnmetGuaranteeNowhereSeenHolds: a consumer whose required
// guarantee the version does not meet is a confirmed contradiction even when
// Pacto cannot place it on any target, as a range that refuses the version
// is: the change waits for that consumer's team to approve it, and so does a
// rollback to it.
func TestPlanUnmetGuaranteeNowhereSeenHolds(t *testing.T) {
	old, nu := bundle("payments", "1.0.0"), bundle("payments", "1.1.0")
	nu.Contract.Interfaces = []contract.Interface{{Name: "api", Type: "openapi"}}
	checkout := bundle("checkout", "1.0.0", contract.Dependency{Name: "payments", Ref: "oci://reg.example/pactos/payments", Required: true,
		Compatibility: "^1.0.0", Requires: []contract.Requirement{{Interface: "api", Guarantees: contract.Guarantees{Idempotent: true}}}})
	from, to := rev(dA, c1, old), rev(dB, c2, nu)
	consumer := rev(dC, c3, checkout)
	snap, err := Snapshot(context.Background(), nil, nil, []Revision{from, to, consumer}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	p := autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: stageSpec(), Status: StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}},
		From: from, To: to, Snapshot: snap, Class: ClassAgent})
	if v := verdict(t, p, GateImpact); v.Message != "breaks checkout" || p.Floor.Decision != Approve ||
		!slices.Equal(p.Floor.Owners, []string{"team-checkout"}) || !strings.Contains(p.Question, "checkout requires api idempotent true from payments, which offers nothing") {
		t.Fatalf("an unmet guarantee Pacto cannot place still holds for the consumer's team: %+v", p)
	}
	rb := promote(dB, dA)
	rb.Type = TypeRollback
	p = PlanFor(context.Background(), PlanInput{Spec: rb, Stage: stageSpec(), Status: StageStatus{Pointer: dB}, From: to, To: from, Snapshot: snap, Class: ClassHuman})
	if p.Predicted != PredictHeld || !slices.Equal(p.Floor.Owners, []string{"team-checkout"}) {
		t.Fatalf("a rollback that leaves an unplaced consumer's guarantee unmet waits: %+v", p)
	}
}

// configRefPlan promotes payments 1.0.0 to 2.0.0 (a BREAKING workload change)
// on a Stage that declares its graph complete, over a snapshot where checkout
// takes its settings configuration from payments 1.0.0. locked pins that
// reference; without it the reference names payments by tag only.
func configRefPlan(t *testing.T, locked bool) Plan {
	t.Helper()
	old, breaking := bundle("payments", "1.0.0"), bundle("payments", "2.0.0")
	old.Contract.Workload, breaking.Contract.Workload = "service", "job"
	old.Contract.Configurations = []contract.Configuration{{Name: "settings", Schema: "settings.json"}}
	old.FS = fstest.MapFS{"settings.json": {Data: []byte(`{"type":"object"}`)}}
	from, to := rev(dA, c1, old), rev(dB, c2, breaking)
	ref := "oci://reg.example/pactos/payments"
	consumer := bundle("checkout", "1.0.0")
	consumer.Contract.PactoVersion = "2.4"
	consumer.Contract.Configurations = []contract.Configuration{{Name: "settings", Ref: ref + ":1"}}
	consumerRev := fleet.RawRevision{Bundle: consumer, Domain: contract.OCIDomain(to.ContractRef), Digest: c3}
	if locked {
		consumer.Contract.Configurations[0].Ref = ref
		consumerRev.Lock = &lock.Lock{LockVersion: lock.CurrentLockVersion, References: []lock.Reference{{
			Kind: contract.ReferenceKindConfig, Name: "settings", Source: "oci", Ref: ref, Digest: c1,
		}}}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }}, fleet.NewMemorySource("test", "memory", &fleet.Collection{
		Revisions: []fleet.RawRevision{
			{Bundle: old, Domain: contract.OCIDomain(to.ContractRef), Digest: c1, RequestedRef: ref + ":1.0.0"},
			consumerRev,
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	in := PlanInput{Spec: promote(dA, dB), Stage: stageSpec(), Status: StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}},
		From: from, To: to, Snapshot: snap, Class: ClassAgent}
	in.Stage.Gates.Impact.DeclaredConsumersOnly = true
	return autonomousPlan(in)
}

// TestImpactGateConfigRefConsumerDeclaredOnly: checkout reaches payments only
// through a configuration reference, and 2.0.0 no longer declares the
// configuration it selects. Before configuration-reference consumers counted,
// the change had no consumers and a declared-complete graph shipped it.
func TestImpactGateConfigRefConsumerDeclaredOnly(t *testing.T) {
	p := configRefPlan(t, true)
	if v := verdict(t, p, GateImpact); v.Result != Unknown || p.Floor.Decision != AcceptUnknown || !strings.Contains(v.Message, "checkout") {
		t.Fatalf("a configuration-reference consumer Pacto cannot judge must hold the change: %+v", p)
	}
}

// TestImpactGateUnresolvedConfigRef: a tag-only reference to payments may
// consume it at a revision Pacto cannot tell, so the impact answer is partial.
func TestImpactGateUnresolvedConfigRef(t *testing.T) {
	p := configRefPlan(t, false)
	if v := verdict(t, p, GateImpact); v.Result != Unknown || p.Floor.Decision != AcceptUnknown || !strings.Contains(v.Citation["limitations"], "CONFIG_REF_CONSUMERS_UNRESOLVED") {
		t.Fatalf("an unresolved configuration reference must make the gate unverified: %+v", p)
	}
}

func TestDescribeRangesNamesPolicyReferrers(t *testing.T) {
	got := describeRanges([]impact.AffectedConsumer{
		{Service: "checkout", Compatibility: "^3.0.0"},
		{Service: "audit", Via: []string{fleet.RelationshipPolicyRef}},
		{Service: "ledger", Compatibility: "^2.0.0", Via: []string{fleet.RelationshipDependency, fleet.RelationshipPolicyRef}},
		{Service: "reports"},
	})
	want := "checkout (accepts ^3.0.0), audit (fails its new policy), ledger (accepts ^2.0.0 and references its policy), reports"
	if got != want {
		t.Fatalf("describeRanges = %q, want %q", got, want)
	}
}

func TestIntentDigestIgnoresCorrelationID(t *testing.T) {
	a := OperationSpec{Type: TypePromote, Stage: "prod", Params: Params{To: "sha256:1"}, Reason: "r"}
	b := a
	b.CorrelationID = "CHG-2041"
	if IntentDigest(a, StageSpec{}) != IntentDigest(b, StageSpec{}) {
		t.Fatal("the correlation id changed the intent digest")
	}
}

func TestCheckCorrelationID(t *testing.T) {
	for _, c := range []struct {
		id string
		ok bool
	}{
		{"", true},
		{"CHG-2041", true},
		{strings.Repeat("a", 128), true},
		{strings.Repeat("a", 129), false},
		{"a\nb", false},
		{"a\u202eb", false},
		{"a\x1b[31mb", false},
		{"café", false},
		{"a\x7fb", false},
	} {
		if err := CheckCorrelationID(c.id); (err == nil) != c.ok {
			t.Errorf("CheckCorrelationID(%q) = %v, want ok=%v", c.id, err, c.ok)
		}
	}
}

func TestIntentDigestBindsCause(t *testing.T) {
	a := OperationSpec{Type: TypeRollback, Stage: "prod", Params: Params{To: "sha256:1"}, Cause: &Cause{Verdict: &Verdict{Gate: "smoke", Phase: "verify", Result: "Fail"}}}
	b := a
	b.Cause = &Cause{Verdict: &Verdict{Gate: "latency", Phase: "verify", Result: "Fail"}}
	none := a
	none.Cause = nil
	if IntentDigest(a, StageSpec{}) == IntentDigest(b, StageSpec{}) {
		t.Fatal("a different cited gate kept the intent digest")
	}
	if IntentDigest(a, StageSpec{}) == IntentDigest(none, StageSpec{}) {
		t.Fatal("citing a cause kept the cause-less intent digest")
	}
}

// TestIntentDigestNoCauseUnchanged pins a cause-less digest computed before
// the cause joined the digest: proposals without a cause are unaffected.
func TestIntentDigestNoCauseUnchanged(t *testing.T) {
	s := OperationSpec{Type: TypePromote, Stage: "prod", Facet: "pointer", Params: Params{To: "sha256:1"}, Reason: "ship",
		OnBehalfOf: &Principal{User: "dana@example.com"}, CorrelationID: "CHG-2041"}
	const want = "sha256:67431a6b147532ff87ea1a3fef97ad72667353492b95085a6e8864311f399532"
	if got := IntentDigest(s, StageSpec{Service: ServiceRef{Name: "payments"}}); got != want {
		t.Fatalf("cause-less digest %s, want %s", got, want)
	}
}

func TestGateReasonUndeclaredRange(t *testing.T) {
	got := describeRanges([]impact.AffectedConsumer{
		{Service: "payments", Compatibility: contract.CompatibilityUnknown},
		{Service: "invoices", Compatibility: contract.CompatibilityUnknown, Via: []string{fleet.RelationshipPolicyRef}},
	})
	if want := "payments (range not declared), invoices (range not declared and references its policy)"; got != want {
		t.Fatalf("describeRanges = %q, want %q", got, want)
	}
	if strings.Contains(got, "accepts unknown") {
		t.Fatalf("an undeclared range reads as accepted: %q", got)
	}
}

func TestUnseenConsumerUndeclaredRange(t *testing.T) {
	in := PlanInput{Stage: StageSpec{Service: ServiceRef{Name: "ledger"}}, Snapshot: &fleet.FleetSnapshot{}}
	res := &impact.Result{Classification: diff.NonBreaking.String()}
	got := unseenConsumersOf(in, res, []impact.AffectedConsumer{
		{Service: "invoices", Compatibility: contract.CompatibilityUnknown},
		{Service: "billing"},
	})
	want := []string{
		"invoices (range not declared) has no usable compatibility range for this change",
		"billing has no usable compatibility range for this change",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("unseenConsumersOf = %q, want %q", got, want)
	}
}

// TestSnapshotExtraSources: an extra source is read beside the Pactos, so
// its managed resources reach the graph.
func TestSnapshotExtraSources(t *testing.T) {
	const id = "aws/rds/123456789012/eu-west-1/orders-db"
	extra := fleet.NewMemorySource("detection", fleet.SourceKindDetection, &fleet.Collection{
		ManagedResources: []fleet.RawManagedResource{{Source: "crossplane", Identity: id, Type: "rds.aws.upbound.io/Instance", Name: "orders-db"}}})
	snap, err := Snapshot(context.Background(), nil, nil, nil, now, Members{}, extra)
	if err != nil || len(snap.Sources) != 2 || snap.Sources[1].ID != "detection" {
		t.Fatalf("snapshot: %v %+v", err, snap.Sources)
	}
	if rec := snap.Externals[fleet.ExternalKey(id)]; rec == nil || len(rec.Resources) != 1 {
		t.Fatalf("externals = %+v", snap.Externals)
	}
}

// chartEnvBundle is envBundle with its configuration the chart's values,
// named chart with the schema chart/values.schema.json.
func chartEnvBundle(envs map[string]string, files map[string]string) *contract.Bundle {
	b := envBundle(envs, files, true)
	b.Contract.Configurations = []contract.Configuration{{Name: "chart", Schema: "chart/values.schema.json"}}
	b.FS.(fstest.MapFS)["chart/values.schema.json"] = &fstest.MapFile{Data: []byte(`{"type":"object","properties":{"replicas":{"type":"integer"}}}`)}
	return b
}

// valuesPlan promotes payments 1.0.0 to b with the inspector answering ins.
func valuesPlan(t *testing.T, b *contract.Bundle, ins ManifestInspection) Plan {
	t.Helper()
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, b)
	snap, err := Snapshot(context.Background(), nil, nil, []Revision{from, to}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	return autonomousPlan(PlanInput{Spec: promote(dA, dB), Stage: stageSpec(), From: from, To: to, Snapshot: snap, Class: ClassAgent,
		Status:           StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}},
		InspectManifests: true, Manifests: func(context.Context) ManifestInspection { return ins }})
}

// chartValues is a chart inspection whose applier applies values-prod.yaml
// holding replicas.
func chartValues(replicas float64) ManifestInspection {
	return ManifestInspection{Artifact: "chart", Namespace: "prod", Total: 1, Objects: []ManifestObject{{Kind: "Deployment", Name: "payments"}},
		ValuesFile: "values-prod.yaml", ValuesDigest: "sha256:5e0c", Values: map[string]any{"replicas": replicas}}
}

var twoEnvs = map[string]string{"dev": "dev.yaml", "prod": "prod.yaml"}

func twoEnvFiles(prod string) map[string]string {
	return map[string]string{"dev.yaml": "chart:\n  replicas: 1\n", "prod.yaml": prod}
}

// TestEnvironmentGateSameValues: the applier applies the values the
// environment file declares for the chart, so the gate passes and says so.
func TestEnvironmentGateSameValues(t *testing.T) {
	p := valuesPlan(t, chartEnvBundle(twoEnvs, twoEnvFiles("chart:\n  replicas: 3\n")), chartValues(3))
	v := verdict(t, p, GateEnvironment)
	if v.Result != Pass || p.Predicted != PredictProceeds ||
		v.Message != "the values of environment prod satisfy the configuration schemas; Argo CD applies the same values as environments[1].file" ||
		v.Citation["appliedValues"] != "values-prod.yaml" || v.Citation["appliedValuesDigest"] != "sha256:5e0c" ||
		v.Citation["checkedValues"] != "environments[1].file" {
		t.Fatalf("the same values pass: %+v %+v", v, p)
	}
}

// wantUnchecked asserts the environment gate reads Unknown, naming why, and
// that the promote waits for a person to decide.
func wantUnchecked(t *testing.T, name string, p Plan, decision Decision, why string) {
	t.Helper()
	v := verdict(t, p, GateEnvironment)
	if v.Result != Unknown || !strings.Contains(v.Message, why) || p.Floor.Decision != decision || !p.Floor.Human ||
		p.Predicted != PredictHeld || !strings.Contains(p.Question, why) || !strings.Contains(p.Question, "Asked of: team-payments") {
		t.Errorf("%s: want Unknown naming %q, got %+v %+v", name, why, v, p)
	}
}

// TestEnvironmentGateDifferentValuesIsUnknown: values the applier applies that
// differ from the environment file's are values Pacto did not check: the
// gate reads Unknown and a person accepts the unknown, and never Pass, even
// when the gate already asks for an approval.
func TestEnvironmentGateDifferentValuesIsUnknown(t *testing.T) {
	const why = "the applier applies values-prod.yaml (sha256:5e0c), different values from environments[1].file, so Pacto has not checked the values that run"
	wantUnchecked(t, "different", valuesPlan(t, chartEnvBundle(twoEnvs, twoEnvFiles("chart:\n  replicas: 3\n")), chartValues(4)), AcceptUnknown, why)
	wantUnchecked(t, "different and invalid",
		valuesPlan(t, chartEnvBundle(twoEnvs, twoEnvFiles("chart:\n  replicas: many\n")), chartValues(4)), Approve, why)
	wantUnchecked(t, "undeclared environment", valuesPlan(t, chartEnvBundle(map[string]string{"dev": "dev.yaml"}, twoEnvFiles("")), chartValues(1)),
		Approve, "the applier applies values-prod.yaml (sha256:5e0c), and the contract declares no environment prod, so Pacto has not checked the values that run")
}

// TestEnvironmentGateNoChartConfigurationIsUnknown: without one configuration
// whose schema is the chart's values.schema.json, Pacto cannot tell which
// values to compare, so the gate reads Unknown.
func TestEnvironmentGateNoChartConfigurationIsUnknown(t *testing.T) {
	const why = "the applier applies values-prod.yaml (sha256:5e0c), and no one configuration of the contract has the chart's values.schema.json as its schema, so Pacto has not checked the values that run"
	wantUnchecked(t, "none", valuesPlan(t, envBundle(twoEnvs, map[string]string{"dev.yaml": "", "prod.yaml": "app:\n  replicas: 3\n"}, true), chartValues(3)), AcceptUnknown, why)
	two := chartEnvBundle(twoEnvs, twoEnvFiles("chart:\n  replicas: 3\n"))
	two.Contract.Configurations = append(two.Contract.Configurations, contract.Configuration{Name: "other", Schema: "other/values.schema.json"})
	two.FS.(fstest.MapFS)["other/values.schema.json"] = &fstest.MapFile{Data: []byte(`{"type":"object"}`)}
	wantUnchecked(t, "two", valuesPlan(t, two, chartValues(3)), AcceptUnknown, why)
}

// TestEnvironmentGateFilelessWithAppliedFileIsUnknown: an environment that
// declares no values file while the applier applies one runs values Pacto did
// not check.
func TestEnvironmentGateFilelessWithAppliedFileIsUnknown(t *testing.T) {
	b := chartEnvBundle(map[string]string{"prod": ""}, nil)
	b.Contract.PactoVersion = "2.6"
	wantUnchecked(t, "fileless", valuesPlan(t, b, chartValues(3)), AcceptUnknown,
		"the applier applies values-prod.yaml (sha256:5e0c), and environments[0] declares no file, so Pacto has not checked the values that run")
}

// TestEnvironmentsWithoutChart: a service that declares environments and
// ships manifests applies no values file, and the gate judges as before.
func TestEnvironmentsWithoutChart(t *testing.T) {
	p := valuesPlan(t, envBundle(map[string]string{"prod": "prod.yaml"}, map[string]string{"prod.yaml": "app:\n  replicas: 3\n"}, true), passInspection)
	v := verdict(t, p, GateEnvironment)
	if _, ok := v.Citation["appliedValues"]; ok || v.Result != Pass || v.Message != "the values of environment prod satisfy the configuration schemas" ||
		p.Predicted != PredictProceeds {
		t.Fatalf("no values file, no applied clause: %+v %+v", v, p)
	}
}

// TestHelmServiceWithoutEnvironments: a chart whose applier applies a values
// file, from a contract that declares no environments, is not judged: the
// gate says what runs, and pacto.manifests cites the file.
func TestHelmServiceWithoutEnvironments(t *testing.T) {
	p := valuesPlan(t, bundle("payments", "1.1.0"), chartValues(3))
	v := verdict(t, p, GateEnvironment)
	if v.Result != Pass || v.Citation["applicable"] != "false" || v.Citation["appliedValues"] != "values-prod.yaml" || p.Predicted != PredictProceeds ||
		v.Message != "not applicable: the contract of sha256:bbbbbbbbbbbb… declares no environments; the applier applies values-prod.yaml (sha256:5e0c)" {
		t.Fatalf("not applicable, with the applied clause: %+v %+v", v, p)
	}
	if m := verdict(t, p, GateManifests); m.Citation["valuesFile"] != "values-prod.yaml" || m.Citation["valuesDigest"] != "sha256:5e0c" {
		t.Fatalf("pacto.manifests cites the file: %+v", m)
	}
	ins := passInspection
	ins.ValuesFile = "overlays/prod"
	if v := verdict(t, valuesPlan(t, bundle("payments", "1.1.0"), ins), GateEnvironment); v.Result != Pass ||
		v.Message != "not applicable: the contract of sha256:bbbbbbbbbbbb… declares no environments; the applier applies overlays/prod" {
		t.Fatalf("an overlay is named with no digest: %+v", v)
	}
}

// TestEnvironmentGateOverlayCitesOnly: a Kustomize overlay is a directory
// with no Helm values, so the gate cites it and keeps its result.
func TestEnvironmentGateOverlayCitesOnly(t *testing.T) {
	ins := passInspection
	ins.ValuesFile = "overlays/prod"
	p := valuesPlan(t, envBundle(map[string]string{"prod": "prod.yaml"}, map[string]string{"prod.yaml": "app:\n  replicas: 3\n"}, true), ins)
	v := verdict(t, p, GateEnvironment)
	if _, ok := v.Citation["appliedValuesDigest"]; ok || v.Result != Pass || v.Citation["appliedValues"] != "overlays/prod" ||
		v.Message != "the values of environment prod satisfy the configuration schemas" || p.Predicted != PredictProceeds {
		t.Fatalf("an overlay is cited only: %+v %+v", v, p)
	}
}

// TestEnvironmentGateWithoutInspectionSaysNothing: with the inspector off
// nothing is read, so the gate cites no applied values.
func TestEnvironmentGateWithoutInspectionSaysNothing(t *testing.T) {
	p := planWith(t, promote(dA, dB), StageStatus{Pointer: dA, Verified: []string{dA}}, rev(dA, c1, bundle("payments", "1.0.0")),
		rev(dB, c2, chartEnvBundle(twoEnvs, twoEnvFiles("chart:\n  replicas: 3\n"))))
	v := verdict(t, p, GateEnvironment)
	if _, ok := v.Citation["appliedValues"]; ok || v.Result != Pass || v.Message != "the values of environment prod satisfy the configuration schemas" {
		t.Fatalf("no inspection, no applied clause: %+v", v)
	}
}

// TestIntentDigestUnchangedWithoutStages pins a promote digest computed before
// Params gained stages: an operation that does not set them hashes as before.
func TestIntentDigestUnchangedWithoutStages(t *testing.T) {
	spec := stageSpec()
	spec.Approval.Always = true
	const want = "sha256:285ec5d861ffe1f3f6fe73d9f58d129d88ed00e1c2cb0c1b8284e923cf701a84"
	if got := IntentDigest(promote(dA, dB), spec); got != want {
		t.Fatalf("digest %s, want %s", got, want)
	}
}

func TestIntentDigestBindsSourceSwitch(t *testing.T) {
	stage := StageSpec{Service: ServiceRef{Name: "payments"}}
	sw := SourceSwitch{From: SourceRef{Kind: "git", URL: "https://git.example/payments.git", Revision: "main", Path: "deploy"},
		To: SourceRef{Kind: "oci", URL: "oci://ghcr.io/acme/payments-deploy", Revision: "sha256:1"}}
	spec := OperationSpec{Type: TypeAdopt, Stage: "payments-staging", Facet: FacetSource, Source: &sw}
	base := IntentDigest(spec, stage)
	other := sw
	other.To.Revision = "sha256:2"
	changed := spec
	changed.Source = &other
	if IntentDigest(changed, stage) == base {
		t.Fatal("another source switch hashes the same intent")
	}
	none := spec
	none.Source = nil
	if IntentDigest(none, stage) == base {
		t.Fatal("dropping the source switch hashes the same intent")
	}
	if got := IntentDiffers(spec, stage, IntentDigest(none, stage)); got != "source switch" {
		t.Fatalf("IntentDiffers = %q, want source switch", got)
	}
}

// TestIntentDigestUnchangedWithoutSource pins a source-less digest computed
// before the source switch joined the digest: operations already open never
// turn PlanStale.
func TestIntentDigestUnchangedWithoutSource(t *testing.T) {
	s := OperationSpec{Type: TypePromote, Stage: "prod", Facet: FacetPointer, Params: Params{From: "sha256:0", To: "sha256:1"}, Reason: "ship",
		Cause: &Cause{Operation: "u1"}, CorrelationID: "CHG-7"}
	const want = "sha256:76b6021a81793178f9f92e1b2b67d05aa0c5eee38d5aa2cdcde87f06fcdfd153"
	if got := IntentDigest(s, StageSpec{Service: ServiceRef{Name: "payments"}, Environment: "production"}); got != want {
		t.Fatalf("source-less digest %s, want %s", got, want)
	}
}

// TestPartialGraphSaidReadsBack (W9 cold approver): the impact gate's doubt about a partial graph names what it could
// not check in plain words, never a limitation code, and the codes read back from the question it asks, so the
// operator's replan of an unreconciled hold reads the one wording (PartialGraphCodes).
func TestPartialGraphSaidReadsBack(t *testing.T) {
	codes := make([]string, 0, len(limitationWords)+1)
	for c := range limitationWords {
		codes = append(codes, c)
	}
	slices.Sort(codes)
	codes = append(codes, "SOME_NEW_CODE")
	var ls []fleet.Limitation
	for _, c := range codes {
		ls = append(ls, fleet.Limitation{Code: c})
	}
	said := PartialGraphSaid(ls)
	for c := range limitationWords {
		if strings.Contains(said, c) {
			t.Fatalf("the doubt names the code %s: %s", c, said)
		}
	}
	got, ok := PartialGraphCodes("Pacto cannot see enough to clear payments 1.1.0: " + said + ". Accept the unknown? Asked of: team-payments")
	if !ok || !slices.Equal(got, codes) {
		t.Fatalf("read back %v (%v), want %v", got, ok, codes)
	}
	if _, ok := PartialGraphCodes("Pacto cannot see enough to clear payments 1.1.0: " + said + "; ledger has no usable compatibility range. Accept the unknown?"); ok {
		t.Fatal("a question with another doubt beside the partial graph reads back as only the partial graph")
	}
}
