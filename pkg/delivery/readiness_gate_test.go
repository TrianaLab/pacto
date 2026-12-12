package delivery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// passingReadiness is a readiness that passes for a year after the tests'
// clock, for fixtures that promote into a production Stage and are not about
// readiness.
func passingReadiness() *contract.Readiness {
	return &contract.Readiness{Expires: now.AddDate(1, 0, 0).Format("2006-01-02"),
		Claims: []contract.ReadinessClaim{{ID: "runbook", Type: "url", Status: contract.StatusDone, Evidence: "https://runbooks.example/payments", Weight: 1}}}
}

// failingReadiness scores 70 against minScore 90: runbook is done, load-test
// is not and backup is partial.
func failingReadiness() *contract.Readiness {
	minScore, none := 90, 0.0
	return &contract.Readiness{MinScore: &minScore, PartialCredit: &none, Expires: now.AddDate(1, 0, 0).Format("2006-01-02"),
		Claims: []contract.ReadinessClaim{
			{ID: "runbook", Type: "url", Status: contract.StatusDone, Evidence: "https://runbooks.example/payments", Weight: 70},
			{ID: "load-test", Type: "url", Status: contract.StatusNotDone, Evidence: "https://tickets.example/1", Weight: 20},
			{ID: "backup", Type: "url", Status: contract.StatusPartial, Evidence: "https://tickets.example/2", Weight: 10},
			{ID: "chaos", Type: "url", Status: contract.StatusDeferred, Evidence: "https://tickets.example/3", Weight: 50},
		}}
}

func withReadiness(r *contract.Readiness) *contract.Contract {
	return &contract.Contract{Service: contract.Service{Name: "payments"}, Readiness: r}
}

func TestReadinessVerdictPass(t *testing.T) {
	v := ReadinessVerdict(withReadiness(passingReadiness()), now)
	if v.Gate != GateReadiness || v.Phase != "pre" || v.Result != Pass || v.Citation["provenance"] != "declared" || v.Citation["code"] != "" ||
		v.Citation["score"] != "100" || v.Citation["minScore"] != "100" ||
		v.Message != "declared readiness 100 meets minScore 100 (claims are declared, Pacto does not check their evidence)" {
		t.Fatalf("pass: %+v", v)
	}
}

func TestReadinessVerdictBelowMinimumNamesMissing(t *testing.T) {
	v := ReadinessVerdict(withReadiness(failingReadiness()), now)
	if v.Result != Fail || v.Citation["code"] != CodeReadinessBelowMinimum || v.Citation["provenance"] != "declared" ||
		v.Citation["missing"] != "backup,load-test" || v.Message != "readiness 70 is below minScore 90 (missing: backup, load-test)" {
		t.Fatalf("below minimum: %+v", v)
	}
	// The missing claims are capped at 16 ids.
	r := failingReadiness()
	for i := range 20 {
		r.Claims = append(r.Claims, contract.ReadinessClaim{ID: fmt.Sprintf("z%02d", i), Type: "url", Status: contract.StatusNotDone, Weight: 1})
	}
	v = ReadinessVerdict(withReadiness(r), now)
	if ids := strings.Split(v.Citation["missing"], ","); len(ids) != maxReadinessIDs || ids[0] != "backup" {
		t.Fatalf("capped: %v", ids)
	}
}

func TestReadinessVerdictExpiredNamesEveryClaim(t *testing.T) {
	r := passingReadiness()
	r.Claims = append(r.Claims, contract.ReadinessClaim{ID: "alerts", Type: "url", Status: contract.StatusDone, Weight: 1},
		contract.ReadinessClaim{ID: "chaos", Type: "url", Status: contract.StatusDeferred, Weight: 1})
	r.Expires = now.AddDate(0, 0, -1).Format("2006-01-02")
	v := ReadinessVerdict(withReadiness(r), now)
	if v.Result != Fail || v.Citation["code"] != CodeReadinessBelowMinimum || v.Citation["expired"] != "alerts,runbook" ||
		v.Message != "readiness expired on "+r.Expires+" (expired: alerts, runbook)" {
		t.Fatalf("expired: %+v", v)
	}
	r.Expires = "soon"
	if v := ReadinessVerdict(withReadiness(r), now); v.Result != Fail || !strings.HasPrefix(v.Message, "readiness expired on soon") {
		t.Fatalf("an unreadable expiry fails closed: %+v", v)
	}
}

func TestReadinessVerdictUnknownCases(t *testing.T) {
	deferred := passingReadiness()
	deferred.Claims[0].Status = contract.StatusDeferred
	for name, c := range map[string]struct {
		c   *contract.Contract
		now time.Time
		msg string
	}{
		"nil contract":  {nil, now, "the contract cannot be read"},
		"no readiness":  {withReadiness(nil), now, "the contract declares no readiness"},
		"no claims":     {withReadiness(&contract.Readiness{Expires: "2099-12-31"}), now, "the contract declares no readiness"},
		"zero now":      {withReadiness(passingReadiness()), time.Time{}, "no clock"},
		"only deferred": {withReadiness(deferred), now, "only deferred"},
	} {
		v := ReadinessVerdict(c.c, c.now)
		if v.Result != Unknown || v.Citation["code"] != CodeReadinessUnknown || v.Citation["status"] != CodeGateUnverified ||
			v.Citation["provenance"] != "declared" || !strings.Contains(v.Message, c.msg) {
			t.Fatalf("%s: %+v", name, v)
		}
	}
}

// readinessPlan plans a promote to a version declaring r on the Stage spec.
func readinessPlan(t *testing.T, spec StageSpec, r *contract.Readiness, edit func(*PlanInput)) Plan {
	t.Helper()
	from, to := rev(dA, c1, bundle("payments", "1.0.0")), rev(dB, c2, bundle("payments", "1.1.0"))
	to.Bundle.Contract.Readiness = r
	snap, err := Snapshot(context.Background(), []PactoView{checkoutPacto("^1.0.0")}, nil, []Revision{from, to}, now, Members{})
	if err != nil {
		t.Fatal(err)
	}
	in := PlanInput{Spec: promote(dA, dB), Stage: spec, From: from, To: to, Snapshot: snap, Class: ClassAgent,
		Status:   StageStatus{Pointer: dA, Verified: []string{dA}, Published: []string{dB}},
		Upstream: &StageStatus{Verified: []string{dB}, Offered: []string{dB}}}
	in.Spec.Stage = "payments-" + spec.Environment
	if edit != nil {
		edit(&in)
	}
	return autonomousPlan(in)
}

func readinessOf(p Plan) (Verdict, bool) {
	i := slices.IndexFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateReadiness })
	if i < 0 {
		return Verdict{}, false
	}
	return p.Verdicts[i], true
}

func envSpec(env string) StageSpec {
	s := stageSpec()
	s.Environment = env
	return s
}

func TestPlanProductionPromoteReadinessFailRejects(t *testing.T) {
	p := readinessPlan(t, stageSpec(), failingReadiness(), nil)
	v := verdict(t, p, GateReadiness)
	if p.Predicted != PredictRejected || v.Result != Fail || v.Citation["code"] != CodeReadinessBelowMinimum || p.Floor.Human || p.Question != "" {
		t.Fatalf("a failing readiness rejects and asks nobody: %+v", p)
	}
	if slices.ContainsFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateDiff }) {
		t.Fatalf("nothing runs after a failed readiness: %+v", p.Verdicts)
	}
}

func TestPlanProductionPromoteReadinessUnknownHolds(t *testing.T) {
	p := readinessPlan(t, stageSpec(), nil, nil)
	v := verdict(t, p, GateReadiness)
	if p.Predicted != PredictHeld || p.Floor.Decision != AcceptUnknown || v.Result != Unknown || v.Citation["status"] != CodeGateUnverified ||
		!strings.HasPrefix(p.Question, "the contract declares no readiness. Accept the unknown?") {
		t.Fatalf("an unknown readiness holds for a person: %+v", p)
	}
	// The later gates still run, and their questions join.
	if verdict(t, p, GateImpact).Result != Pass {
		t.Fatalf("impact still runs: %+v", p.Verdicts)
	}
}

func TestPlanNonProductionSkipsReadiness(t *testing.T) {
	p := readinessPlan(t, envSpec("staging"), nil, nil)
	if _, ok := readinessOf(p); ok || p.Predicted != PredictProceeds {
		t.Fatalf("staging runs no readiness gate: %+v", p)
	}
}

func TestPlanZeroPolicyStillGatesProduction(t *testing.T) {
	for _, env := range []string{"prod", "production", "prod-eu", "eu-prod"} {
		if v, ok := readinessOf(readinessPlan(t, envSpec(env), nil, nil)); !ok || v.Result != Unknown {
			t.Fatalf("%s is production with no policy: %+v", env, v)
		}
	}
}

// chainStage is a test Stage fed by up (nil for none).
func chainStage(name, env string, up *StageRef) StageObject {
	s := StageObject{Spec: envSpec(env)}
	s.Metadata.Namespace, s.Metadata.Name = "payments", name
	s.Spec.Candidates = Candidates{UpstreamStage: up}
	return s
}

func TestPlanChainEndIsProduction(t *testing.T) {
	dev := chainStage("payments-dev", "dev", nil)
	dev.Spec.Candidates = Candidates{OCIRepositoryRef: &LocalRef{Name: "payments-candidates"}}
	test := chainStage("payments-test", "test", &StageRef{Name: "payments-dev"})
	prd := chainStage("payments-prd", "prd", &StageRef{Name: "payments-test", Namespace: "payments"})
	stages := []StageObject{dev, test, prd}
	plan := func(s StageObject, listed []StageObject) Plan {
		return readinessPlan(t, s.Spec, nil, func(in *PlanInput) { in.Spec.Stage, in.Stages = s.Metadata.Name, listed })
	}
	if _, ok := readinessOf(plan(prd, stages)); !ok {
		t.Fatal("prd ends the chain, so it is production")
	}
	if _, ok := readinessOf(plan(test, stages)); ok {
		t.Fatal("test feeds prd, so it is not production")
	}
	if _, ok := readinessOf(plan(dev, stages)); ok {
		t.Fatal("a Stage with no upstream is not production by the chain rule")
	}
	// A list that does not hold the Stage itself tells nothing.
	if _, ok := readinessOf(plan(prd, []StageObject{dev})); ok {
		t.Fatal("the chain rule needs the Stage in the list")
	}
	// A temporary environment never ends a ladder.
	p := readinessPlan(t, prd.Spec, nil, func(in *PlanInput) {
		in.Spec.Stage, in.Stages = prd.Metadata.Name, stages
		in.To.Bundle.Contract.Environments = []contract.Environment{{Name: "prd", Lifetime: contract.EnvironmentTemporary}}
	})
	if _, ok := readinessOf(p); ok {
		t.Fatal("a temporary prd that ends the chain is production")
	}
}

// TestPlanStagingChainEndIsNotProduction: a staging Stage whose production
// sits in another cluster (it takes candidates from dev and no local Stage
// follows it) is not production, so a failing readiness never rejects it. A
// policy that lists staging still makes it production.
func TestPlanStagingChainEndIsNotProduction(t *testing.T) {
	dev := chainStage("payments-dev", "dev", nil)
	for _, env := range []string{"staging", "stage", "eu-staging", "dev-eu"} {
		s := chainStage("payments-"+env, env, &StageRef{Name: "payments-dev"})
		p := readinessPlan(t, s.Spec, failingReadiness(), func(in *PlanInput) { in.Spec.Stage, in.Stages = s.Metadata.Name, []StageObject{dev, s} })
		if _, ok := readinessOf(p); ok {
			t.Fatalf("%s ends only the local chain, so it is not production: %+v", env, p)
		}
	}
	s := chainStage("payments-staging", "staging", &StageRef{Name: "payments-dev"})
	p := readinessPlan(t, s.Spec, failingReadiness(), func(in *PlanInput) {
		in.Spec.Stage, in.Stages, in.ProductionEnvironments = s.Metadata.Name, []StageObject{dev, s}, []string{"staging"}
	})
	if v := verdict(t, p, GateReadiness); v.Result != Fail {
		t.Fatalf("a policy that lists staging gates it: %+v", p)
	}
}

func TestPlanProductionUnknownPlansUnknown(t *testing.T) {
	p := readinessPlan(t, envSpec("staging"), failingReadiness(), func(in *PlanInput) { in.ProductionUnknown = "the delivery policy is unreadable" })
	v := verdict(t, p, GateReadiness)
	if v.Result != Unknown || v.Citation["code"] != CodeReadinessUnknown || p.Predicted != PredictHeld ||
		v.Message != "Pacto cannot tell whether staging is production: the delivery policy is unreadable" {
		t.Fatalf("an unknown production plans Unknown, never Fail: %+v", p)
	}
	test := chainStage("payments-test", "test", &StageRef{Name: "payments-dev"})
	p = readinessPlan(t, test.Spec, nil, func(in *PlanInput) { in.StagesErr = errors.New("forbidden") })
	if v := verdict(t, p, GateReadiness); v.Result != Unknown || !strings.Contains(v.Message, "the Stages cannot be listed: forbidden") {
		t.Fatalf("unlisted Stages: %+v", v)
	}
	// A readiness that passes passes either way.
	p = readinessPlan(t, envSpec("staging"), passingReadiness(), func(in *PlanInput) { in.ProductionUnknown = "unreadable" })
	if v := verdict(t, p, GateReadiness); v.Result != Pass || p.Predicted != PredictProceeds {
		t.Fatalf("a passing readiness: %+v", p)
	}
}

func TestRollbackRunsNoReadiness(t *testing.T) {
	from, to := rev(dB, c2, bundle("payments", "1.1.0")), rev(dA, c1, bundle("payments", "1.0.0"))
	to.Bundle.Contract.Readiness = nil
	rb := promote(dB, dA)
	rb.Type = TypeRollback
	p := PlanFor(context.Background(), PlanInput{Spec: rb, Stage: stageSpec(), Status: StageStatus{Pointer: dB}, From: from, To: to, Class: ClassHuman, Now: now})
	if _, ok := readinessOf(p); ok || p.Predicted != PredictProceeds {
		t.Fatalf("an emergency never waits on readiness: %+v", p)
	}
}

func TestPromoteTypeListsReadinessBeforeDiff(t *testing.T) {
	typ, _ := TypeByID(TypePromote)
	if i := slices.Index(typ.PreGates, GateReadiness); i != slices.Index(typ.PreGates, GateManifests)+1 || typ.PreGates[i+1] != GateDiff ||
		!strings.Contains(typ.ApprovalFloor, "a readiness below minScore or expired (pacto.readiness) is rejected and nobody can accept it") {
		t.Fatalf("promote: %+v", typ)
	}
	aut, _ := TypeByID(TypeAutonomy)
	if !strings.Contains(aut.ApprovalFloor, "raising a production Stage to an automatic level needs a passing readiness") {
		t.Fatalf("autonomy: %+v", aut)
	}
}

// TestProductionPredicateSharedByReadinessAndProvision: the last rung of
// ladder [dev, staging, live] is production through the one predicate, so it
// readiness-gates a promote and person-gates a provision.
func TestProductionPredicateSharedByReadinessAndProvision(t *testing.T) {
	policy := []string{"production", "live"}
	if !ProductionEnvironment("live", policy) {
		t.Fatal("live is the last rung")
	}
	p := readinessPlan(t, envSpec("live"), nil, func(in *PlanInput) { in.ProductionEnvironments = policy })
	if _, ok := readinessOf(p); !ok {
		t.Fatalf("live is readiness-gated: %+v", p)
	}
	if _, ok := readinessOf(readinessPlan(t, envSpec("live"), nil, nil)); ok {
		t.Fatal("without the policy live is not production")
	}
	view := &EnvironmentsView{Declared: []LadderRung{{Name: "dev"}, {Name: "staging", Upstream: "dev"}, {Name: "live", Upstream: "staging"}}}
	in := createIn()
	in.Production, in.Ladder, in.Status.Level = view.Production(), view.Rungs(), LevelAutonomous
	if p := planOf(in); p.Floor.Human {
		t.Fatalf("staging, below the last rung, provisions without a person: %+v", p)
	}
	declareEnvironment(&in, "live")
	if !slices.Equal(in.Production, []string{"live"}) {
		t.Fatalf("production = %v", in.Production)
	}
	if p := planOf(in); !p.Floor.Human || !strings.Contains(p.Question, "live is production") {
		t.Fatalf("live is person-gated for provisioning: %+v", p)
	}
}
