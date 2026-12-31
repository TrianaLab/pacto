package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// ladderStage is service's Stage in env, fed from its Stage in up ("" for none).
func ladderStage(service, env, up string) delivery.StageObject {
	st := stage(env, service, service, delivery.StageStatus{Level: delivery.LevelAutonomous})
	if up != "" {
		st.Spec.Candidates.UpstreamStage = &delivery.StageRef{Namespace: up, Name: service}
	}
	return st
}

func TestStageChainsForkCycleAndDepth(t *testing.T) {
	stages := []delivery.StageObject{
		ladderStage("checkout", "test", ""), ladderStage("checkout", "prod-eu", "test"), ladderStage("checkout", "prod-us", "test"),
		ladderStage("solo", "prod", ""), // one station: no chain
	}
	// a and b feed each other: no root, so no chain; c names itself.
	a, b := ladderStage("loop", "a", "b"), ladderStage("loop", "b", "a")
	self := ladderStage("self", "c", "c")
	// notify reads another cluster's records: its chain starts at that cluster's Stage.
	notify, odd := ladderStage("notify", "prod", ""), ladderStage("odd", "prod", "")
	notify.Spec.Candidates.UpstreamRecords = &delivery.RemoteStage{Stream: "edge/staging/notify"}
	odd.Spec.Candidates.UpstreamRecords = &delivery.RemoteStage{Stream: "elsewhere"}
	stages = append(stages, a, b, self, notify, odd)
	got := map[string]bool{}
	for _, c := range stageChains(stages) {
		got[fmt.Sprint(c.envs)] = true
	}
	expect(t, len(got) == 4 && got["[test prod-eu]"] && got["[test prod-us]"] && got["[edge/staging prod]"] && got["[elsewhere prod]"], "chains: %v", got)
	ls, on := deliveryLadders([]delivery.StageObject{notify}, nil, nil, nil)
	expect(t, len(ls) == 1 && ls[0].Services == 1 && ls[0].Segments[0].Stages == 1 && len(on) == 1, "remote ladder: %+v %v", ls, on)

	var deep []delivery.StageObject
	for i := range maxLadderDepth + 3 {
		up := ""
		if i > 0 {
			up = fmt.Sprintf("e%d", i-1)
		}
		deep = append(deep, ladderStage("deep", fmt.Sprintf("e%d", i), up))
	}
	cs := stageChains(deep)
	expect(t, len(cs) == 1 && len(cs[0].envs) == maxLadderDepth, "deep chain is cut: %v", cs)
}

func TestInstallationChains(t *testing.T) {
	expect(t, installationChains(nil) == nil, "no view, no chain")
	v := &delivery.EnvironmentsView{Declared: []delivery.LadderRung{{Name: "test", Source: "chart"}, {Name: "prod", Upstream: "test", Source: "chart"},
		{Name: "loner", Source: "chart"}, {Name: "x", Upstream: "y"}, {Name: "y", Upstream: "x"}},
		Confirmed: []delivery.LadderRung{{Name: "preview", Upstream: "test", Provenance: delivery.RungConfirmed}}}
	var got []string
	for _, c := range installationChains(v) {
		var names []string
		for _, r := range c {
			names = append(names, r.Name)
		}
		got = append(got, fmt.Sprint(names))
	}
	expect(t, slices.Equal(got, []string{"[test prod]", "[test preview]"}), "installation chains: %v", got)
}

func TestDeliveryLaddersProvenanceOrderAndColour(t *testing.T) {
	stages := []delivery.StageObject{
		ladderStage("payments", "test", ""), ladderStage("payments", "prod", "test"),
		ladderStage("orders", "test", ""), ladderStage("orders", "prod", "test"),
		ladderStage("checkout", "test", ""), ladderStage("checkout", "prod-eu", "test"),
		ladderStage("receipts", "dev", ""), ladderStage("receipts", "audit", "dev"), ladderStage("receipts", "prod", "audit"),
		ladderStage("tickets", "dev", ""), ladderStage("tickets", "audit", "dev"), ladderStage("tickets", "prod", "audit"),
	}
	v := &delivery.EnvironmentsView{Declared: []delivery.LadderRung{{Name: "test", Source: "the chart value"}, {Name: "prod", Upstream: "test", Source: "the chart value"},
		{Name: "edge", Upstream: "prod"}},
		Confirmed: []delivery.LadderRung{{Name: "preview", Upstream: "test", Source: "namespaces *-preview", Provenance: delivery.RungConfirmed}}}
	ls, on := deliveryLadders(stages, nil, v, nil)
	var ids []string
	for i, l := range ls {
		ids = append(ids, l.ID)
		expect(t, l.Colour == i%6, "colour of %s: %d", l.ID, l.Colour)
	}
	// The installation chains first (by name), then the Stage chains most services follow, then by name.
	expect(t, slices.Equal(ids, []string{"test>preview", "test>prod>edge", "dev>audit>prod", "test>prod", "test>prod-eu"}), "order: %v", ids)
	byID := map[string]DeliveryLadder{}
	for _, l := range ls {
		byID[l.ID] = l
	}
	edge, preview, audit := byID["test>prod>edge"], byID["test>preview"], byID["dev>audit>prod"]
	expect(t, edge.Provenance == "declared" && edge.Source == "the chart value" && edge.Services == 0 && edge.Name == "test → prod → edge", "edge: %+v", edge)
	expect(t, preview.Provenance == "confirmed" && preview.Services == 0 && preview.Segments[0].Stages == 0 && len(preview.Segments[0].Gates) == 0, "preview: %+v", preview)
	expect(t, audit.Provenance == "declared" && audit.Source == "the upstream links the Stages declare" && audit.Services == 2 && len(audit.Segments) == 2, "audit: %+v", audit)
	// test>prod is a prefix of the installation chain test>prod>edge, not one of its own: payments' Stages are on a chain of two.
	expect(t, on[delivery.StageKey(stages[1].Metadata, "payments")] == "test>prod" && on[delivery.StageKey(stages[0].Metadata, "payments")] == "test>prod", "on ladder: %v", on)
	// prod is the end of the installation ladder: the readiness gate guards the step into it.
	gates := audit.Segments[1].Gates
	expect(t, len(gates) == 3 && gates[2].Type == GateTypeReadiness && gates[2].Stages == 2, "audit>prod gates: %+v", gates)
}

func TestDeliveryLaddersCapped(t *testing.T) {
	var many []delivery.StageObject
	for i := range maxLadders + 2 {
		many = append(many, ladderStage("s", fmt.Sprintf("a%d", i), ""), ladderStage("s", fmt.Sprintf("b%d", i), fmt.Sprintf("a%d", i)))
	}
	ls, _ := deliveryLadders(many, nil, nil, nil)
	expect(t, len(ls) == maxLadders, "capped: %d", len(ls))
}

func TestSegmentGatesOnePerTypeWithState(t *testing.T) {
	strict := ladderStage("payments", "prod", "test")
	strict.Spec.Approval.Always = true
	strict.Spec.Gates.Impact.DeclaredConsumersOnly = true
	strict.Spec.Gates.Verify = delivery.VerifyGates{Window: "2h", Checks: []delivery.GateCheck{{Name: "errors", Provider: "mira"}, {Name: "runtime", Provider: delivery.GateRuntime}}}
	strict.Spec.Gates.Vulnerabilities = &delivery.VulnerabilityGate{MinSeverity: "critical"}
	loose := ladderStage("orders", "prod", "test")
	loose.Status.Level = delivery.LevelAdvise
	newer := ladderStage("fraud", "prod", "test")
	newer.Status.Level = ""
	ops := []delivery.OperationObject{
		// the newest open change is the one payments' step evaluation judges; the older one still verifying is not judged
		// a second time (its readiness failure holds nothing)
		{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: "p1", CreationTimestamp: "2026-01-02T00:00:00Z"}, Spec: delivery.OperationSpec{Type: delivery.TypePromote, Stage: "payments"},
			Status: delivery.OperationStatus{Phase: delivery.PhaseHeld, Verdicts: []delivery.Verdict{{Gate: delivery.GateImpact, Result: delivery.Fail},
				{Gate: delivery.GateContract, Result: delivery.Pass}, {Gate: delivery.GatePublished, Result: delivery.Fail}, {Gate: "errors", Result: delivery.Unknown}}}},
		{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: "p2", CreationTimestamp: "2026-01-01T00:00:00Z"}, Spec: delivery.OperationSpec{Type: delivery.TypePromote, Stage: "payments"},
			Status: delivery.OperationStatus{Phase: delivery.PhaseVerifying, Verdicts: []delivery.Verdict{{Gate: delivery.GateReadiness, Result: delivery.Fail}}}},
		{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: "o1"}, Spec: delivery.OperationSpec{Type: delivery.TypePromote, Stage: "orders"}, Status: delivery.OperationStatus{Phase: delivery.PhaseHeld}},
		{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: "old"}, Spec: delivery.OperationSpec{Type: delivery.TypePromote, Stage: "orders"},
			Status: delivery.OperationStatus{Phase: delivery.PhaseConcluded, Verdicts: []delivery.Verdict{{Gate: delivery.GateContract, Result: delivery.Fail}}}},
	}
	seg := segmentOf("test", "prod", []*delivery.StageObject{&strict, &loose, &newer}, []string{"prod"}, releaseOps(ops), nil)
	var types []string
	got := map[string]SegmentGate{}
	for _, g := range seg.Gates {
		types, got[g.Type] = append(types, g.Type), g
	}
	drawn := slices.DeleteFunc(slices.Clone(gateTypeOrder), func(t string) bool { return t == GateTypeBudget || t == GateTypeWaves })
	expect(t, slices.Equal(types, drawn), "one gate per type, in order: %v", types)
	expect(t, got[GateTypeImpact].State == GateHolding && got[GateTypeImpact].Rule == "No declared consumer breaks (other Stages differ)", "impact: %+v", got[GateTypeImpact])
	expect(t, got[GateTypeReadiness].State == GateClear && seg.Held == 2, "the older change is not judged again: %+v held %d", got[GateTypeReadiness], seg.Held)
	expect(t, got[GateTypeCheck].State == GateClear && got[GateTypeCheck].Stages == 3, "check: %+v", got[GateTypeCheck])
	expect(t, got[GateTypeVerify].State == GateUnknown && got[GateTypeVerify].Rule == "Verified after release by errors, runtime (on 1 of 3 Stages)", "verify: %+v", got[GateTypeVerify])
	expect(t, got[GateTypePerson].State == GateHolding && got[GateTypePerson].Stages == 3 && got[GateTypePerson].Rule == "A person approves every promotion (other Stages differ)", "person: %+v", got[GateTypePerson])
	// a scan age the Stage leaves out is the installation's: said so, and absent from the threshold, never a figure made up
	expect(t, got[GateTypeVuln].Rule == "No open vulnerability at or above critical in a signed scan no older than the installation's scan age (on 1 of 3 Stages)" &&
		got[GateTypeVuln].Threshold.Severity == "critical" && got[GateTypeVuln].Threshold.MaxScanAge == "", "vuln: %+v", got[GateTypeVuln])
	expect(t, got[GateTypeSoak].Threshold.Window == "2h", "soak threshold: %+v", got[GateTypeSoak].Threshold)
	expect(t, got[GateTypeSoak].Rule == "Judged over 2h after release (on 1 of 3 Stages)" && got[GateTypeReadiness].Stages == 3, "soak and readiness: %+v", got)

	checkReadinessMinimums(t, &strict, &loose, &newer)

	expect(t, stageGates(&loose, nil, nil)[3].Rule == "A person approves: the Stage is at level advise", "advise: %+v", stageGates(&loose, nil, nil))
	expect(t, stageGates(&newer, nil, nil)[3].Rule == "A person approves: the Stage is at level observe", "no level yet: %+v", stageGates(&newer, nil, nil))
	auto := ladderStage("x", "test", "")
	expect(t, len(stageGates(&auto, nil, nil)) == 2 && stageGates(&auto, nil, nil)[1].Rule == "No consumer breaks; a break with no consumer in sight waits for a person", "autonomous: %+v", stageGates(&auto, nil, nil))
}

// checkReadinessMinimums holds the readiness gate naming the minimum the Stages' contracts declare (D-82.1), the
// range when they differ and unknown where a contract declares none.
func checkReadinessMinimums(t *testing.T, strict, loose, newer *delivery.StageObject) {
	t.Helper()
	// The readiness gate names the minimum the Stages' contracts declare (D-82.1); one that differs says so
	key := func(st *delivery.StageObject) string { return delivery.StageKey(st.Metadata, st.Metadata.Name) }
	mins := map[string]int{key(strict): 70, key(loose): 70, key(newer): 70}
	readiness := func() SegmentGate {
		for _, g := range segmentOf("test", "prod", []*delivery.StageObject{strict, loose, newer}, []string{"prod"}, nil, mins).Gates {
			if g.Type == GateTypeReadiness {
				return g
			}
		}
		return SegmentGate{}
	}
	expect(t, readiness().Rule == "The declared readiness meets its minimum score of 70", "readiness names its minimum: %+v", readiness())
	mins[key(newer)] = 80
	expect(t, readiness().Rule == "The declared readiness meets its minimum score of 70 to 80, by Stage", "differing minimums name their range: %+v", readiness())
	expect(t, *readiness().Threshold.MinScore == 70 && *readiness().Threshold.MaxScore == 80, "the range as fields: %+v", readiness().Threshold)
	// a contract with no readiness is unknown there and leaves the minimum the others declare
	mins[key(newer)] = 70
	delete(mins, key(loose))
	expect(t, readiness().Rule == "The declared readiness meets its minimum score of 70; unknown on the 1 whose contract declares no readiness", "an undeclared readiness: %+v", readiness())
}

func TestGateTypeOfVerdict(t *testing.T) {
	for gate, want := range map[string]string{delivery.GateContract: GateTypeCheck, delivery.GateImpact: GateTypeImpact, delivery.GateDiff: GateTypeImpact,
		delivery.GateReadiness: GateTypeReadiness, delivery.GateAutonomy: GateTypePerson, delivery.GateRuntime: GateTypeVerify,
		delivery.GateSuites: GateTypeVerify, delivery.GateEnvironment: "", "http-errors": GateTypeVerify, delivery.GateVulnerabilities: GateTypeVuln} {
		expect(t, gateTypeOfVerdict(gate) == want, "%s: %q", gate, gateTypeOfVerdict(gate))
	}
}

func TestMovingChanges(t *testing.T) {
	test, prod := ladderStage("payments", "test", ""), ladderStage("payments", "prod", "test")
	prod.Spec.Gates.Verify.Checks = []delivery.GateCheck{{Name: "errors"}, {Name: "latency"}}
	byKey := map[string]*delivery.StageObject{delivery.StageKey(test.Metadata, "payments"): &test, delivery.StageKey(prod.Metadata, "payments"): &prod}
	op := func(ns, name string, ph delivery.Phase, to string, vs ...delivery.Verdict) delivery.OperationObject {
		return delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: ns, Name: name},
			Spec:   delivery.OperationSpec{Type: delivery.TypePromote, Stage: "payments", Params: delivery.Params{To: to}},
			Status: delivery.OperationStatus{Phase: ph, Verdicts: vs, Message: "applying"}}
	}
	waiting := op("prod", "w", delivery.PhaseHeld, "sha256:b")
	waiting.Status.Question, waiting.Status.Plan = "Approve?", &delivery.Plan{Floor: delivery.Floor{Decision: delivery.Approve}}
	ops := []delivery.OperationObject{
		op("test", "m", delivery.PhaseRunning, "sha256:a"),
		op("prod", "v", delivery.PhaseVerifying, "sha256:a", delivery.Verdict{Gate: "errors", Phase: "verify", Result: delivery.Pass},
			delivery.Verdict{Gate: "latency", Phase: "verify", Result: delivery.Unknown}, delivery.Verdict{Gate: delivery.GateImpact, Phase: "pre", Result: delivery.Pass}),
		waiting,
		op("prod", "done", delivery.PhaseConcluded, "sha256:a"),
		{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: "level"}, Spec: delivery.OperationSpec{Type: delivery.TypeAutonomy, Stage: "payments", Params: delivery.Params{To: "advise"}},
			Status: delivery.OperationStatus{Phase: delivery.PhaseRunning}},
		{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: "trust"}, Spec: delivery.OperationSpec{Type: delivery.TypeTrust, Stage: "payments", Params: delivery.Params{To: "sha256:c"}},
			Status: delivery.OperationStatus{Phase: delivery.PhaseHeld}},
		op("elsewhere", "gone", delivery.PhaseRunning, "sha256:a"),
	}
	got := movingChanges(ops, byKey, map[string]string{delivery.StageKey(prod.Metadata, "payments"): "test>prod"}, map[string]delivery.Described{"sha256:a": {Version: "2.0.0"}})
	expect(t, len(got) == 3, "three open changes: %+v", got)
	w, v, m := got[0], got[1], got[2]
	expect(t, w.Name == "w" && w.State == "waiting" && w.Reason == "Approve?" && w.Decision == delivery.Approve && w.From == "test" && w.Ladder == "test>prod" && w.Progress == nil, "waiting: %+v", w)
	expect(t, v.State == "verifying" && v.Version == "2.0.0" && v.Progress.Done == 1 && v.Progress.Total == 3, "verifying: %+v", v.Progress)
	expect(t, m.State == "moving" && m.Environment == "test" && m.From == "" && m.Reason == "applying" && m.Ladder == "", "moving: %+v", m)
}

func TestEnvironmentsServeLaddersAndMoving(t *testing.T) {
	f := ladderCluster()
	prod := stage("production", "payments", "payments", delivery.StageStatus{Level: delivery.LevelAutonomous})
	prod.Spec.Environment = "production"
	prod.Spec.Candidates.UpstreamStage = &delivery.StageRef{Namespace: "payments-staging", Name: "payments-staging"}
	f.stages = append(f.stages, prod)
	f.ops = []delivery.OperationObject{operation("production", "p-1", "payments", held())}
	body := environmentsOf(t, f, "")
	ls, _ := body["ladders"].([]any)
	expect(t, len(ls) == 1, "one ladder: %v", body["ladders"])
	l := ls[0].(map[string]any)
	expect(t, l["id"] == "staging>production" && l["provenance"] == "declared" && l["source"] == "chart" && l["services"] == float64(1), "ladder: %v", l)
	mv, _ := body["moving"].([]any)
	_, counted := body["movingTotal"]
	expect(t, len(mv) == 1 && !counted, "moving, and no count of its own beside the facts (delivery.moving): %v", body)
	m := mv[0].(map[string]any)
	expect(t, m["state"] == "waiting" && m["environment"] == "production" && m["from"] == "staging" && m["ladder"] == "staging>production", "moving change: %v", m)
}

func TestEnvironmentsServeTemporary(t *testing.T) {
	b := func(name string, envs ...contract.Environment) fleet.RawRevision {
		return fleet.RawRevision{Digest: "sha256:" + name, Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.4",
			Service: contract.Service{Name: name, Version: "1.0.0"}, Environments: envs}, FS: fstest.MapFS{"v.yaml": {Data: []byte("a: 1\n")}}}}
	}
	tmp := contract.Environment{Name: "pr-7", File: "v.yaml", Lifetime: contract.EnvironmentTemporary, Expires: "2020-01-01T00:00:00Z"}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", &fleet.Collection{
		Revisions: []fleet.RawRevision{b("payments", tmp), b("ledger", tmp)},
		Targets: []fleet.RawTarget{{Scope: "prod", Kind: "kubernetes-workload", Name: "payments", Service: "payments", Digest: "sha256:payments"},
			{Scope: "books", Kind: "kubernetes-workload", Name: "ledger", Service: "ledger", Digest: "sha256:ledger"}},
	}))
	expect(t, err == nil, "build: %v", err)
	auth := (&authed{state: AuthState{SignedIn: true}}).auth(false, true)
	base := startDeliveryWith(t, ladderCluster(), Options{Fleet: fleetOf(fleet.NewQuery(snap)), Auth: auth}, true, nil)
	_, body := call(t, http.MethodGet, base+"/api/delivery/environments?service=payments", nil)
	tm, _ := body["temporary"].([]any)
	expect(t, len(tm) == 1 && tm[0].(map[string]any)["service"] == "payments" && tm[0].(map[string]any)["expired"] == true, "temporary: %v", body["temporary"])

	down := startDeliveryWith(t, ladderCluster(), Options{Fleet: func(context.Context) (*fleet.Query, error) { return nil, errors.New("down") }, Auth: auth}, true, nil)
	_, body = call(t, http.MethodGet, down+"/api/delivery/environments", nil)
	tm, _ = body["temporary"].([]any)
	expect(t, len(tm) == 0 && body["completeness"] == "partial" && fmt.Sprint(body["unreadable"]) != "", "fleet down: %v", body)

	none := startDeliveryWith(t, ladderCluster(), Options{Auth: auth}, true, nil)
	_, body = call(t, http.MethodGet, none+"/api/delivery/environments", nil)
	tm, _ = body["temporary"].([]any)
	expect(t, body["temporary"] != nil && len(tm) == 0 && body["completeness"] != "partial", "no fleet: %v", body)
}

// Pacto's own Stages, in the namespace Pacto runs in, fold apart from the
// board and the ladders; a read for one service keeps them on the board.
func TestEnvironmentsFoldPactoItselfApart(t *testing.T) {
	f := ladderCluster()
	f.stages = append(f.stages, stage("pacto-system", "pacto-operator", "pacto-operator", delivery.StageStatus{Level: delivery.LevelAutonomous}),
		stage("pacto-system", "pacto-dashboard", "pacto-dashboard", delivery.StageStatus{}))
	auth := (&authed{state: AuthState{SignedIn: true}}).auth(false, true)
	base := startDeliveryWith(t, f, Options{Auth: auth, SelfNamespace: "pacto-system"}, true, nil)
	_, body := call(t, http.MethodGet, base+"/api/delivery/environments", nil)
	p, _ := body["pacto"].(map[string]any)
	rows, _ := p["stages"].([]any)
	expect(t, p["namespace"] == "pacto-system" && len(rows) == 2 && rows[0].(map[string]any)["service"] == "pacto-dashboard" &&
		rows[1].(map[string]any)["service"] == "pacto-operator", "pacto, by service: %v", body["pacto"])
	for _, r := range body["environments"].([]any) {
		expect(t, r.(map[string]any)["namespace"] != "pacto-system", "board keeps a Pacto Stage: %v", r)
	}
	_, body = call(t, http.MethodGet, base+"/api/delivery/environments?service=pacto-operator", nil)
	expect(t, body["pacto"] == nil && len(body["environments"].([]any)) == 1, "one service: %v", body)

	none := startDeliveryWith(t, f, Options{Auth: auth}, true, nil)
	_, body = call(t, http.MethodGet, none+"/api/delivery/environments", nil)
	expect(t, body["pacto"] == nil, "no namespace known: %v", body["pacto"])
}

// TestReadinessMinimums: a production Stage's gate names the minimum its
// contract declares, 100 when readiness has no minScore; a Stage outside
// production, or whose contract declares no readiness, names none.
func TestReadinessMinimums(t *testing.T) {
	prod, test, bare := ladderStage("payments", "prod", ""), ladderStage("payments", "test", ""), ladderStage("orders", "prod", "")
	prod.Status.Pointer, test.Status.Pointer, bare.Status.Pointer = dRun, dRun, "sha256:other"
	key := func(st delivery.StageObject) string { return delivery.StageKey(st.Metadata, st.Metadata.Name) }
	seventy := 70
	f := &fakeDelivery{readiness: &contract.Readiness{MinScore: &seventy}}
	got := readinessMinimums(context.Background(), f, []delivery.StageObject{prod, test, bare}, []string{"prod"})
	expect(t, len(got) == 1 && got[key(prod)] == 70, "only the production Stage whose contract declares readiness: %v", got)
	f.readiness = &contract.Readiness{}
	got = readinessMinimums(context.Background(), f, []delivery.StageObject{prod}, []string{"prod"})
	expect(t, got[key(prod)] == 100, "no minScore is 100: %v", got)
}

// TestSegmentWavesAndBudget: a Stage's waves and error budget gates are on
// its step, each judged from the open operations' verdicts: a pending wave
// holds, an unread budget is unknown, never clear.
func TestSegmentWavesAndBudget(t *testing.T) {
	st := delivery.StageObject{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: "payments"}}
	st.Spec.Environment = "prod"
	st.Spec.Gates.Waves = &delivery.WavesGate{Waves: 3}
	st.Spec.Gates.ErrorBudget = &delivery.ErrorBudgetGate{Min: 25}
	ops := []delivery.OperationObject{{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: "p1"}, Spec: delivery.OperationSpec{Type: delivery.TypePromote, Stage: "payments"},
		Status: delivery.OperationStatus{Phase: delivery.PhaseHeld, Verdicts: []delivery.Verdict{{Gate: delivery.GateWaves, Result: delivery.Fail}, {Gate: delivery.GateErrorBudget, Result: delivery.Unknown}}}}}
	got := map[string]SegmentGate{}
	for _, g := range segmentOf("test", "prod", []*delivery.StageObject{&st}, nil, releaseOps(ops), nil).Gates {
		got[g.Type] = g
	}
	expect(t, got[GateTypeWaves].State == GateHolding && got[GateTypeWaves].Rule == "Moves in 3 waves, each verified before the next", "waves: %+v", got[GateTypeWaves])
	expect(t, got[GateTypeBudget].State == GateUnknown && got[GateTypeBudget].Rule == "At least 25% of the error budget remains", "budget: %+v", got[GateTypeBudget])
	_, person := got[GateTypePerson]
	expect(t, person, "a held change the gates explain still shows the person gate of an observing Stage: %+v", got)
}

// TestSegmentIgnoresOneOffRequests: a held restore waits for a person on its
// Stage, but it moves no version, so the step's release gates never read it
// as waiting (cold test 17 C9).
func TestSegmentIgnoresOneOffRequests(t *testing.T) {
	st := delivery.StageObject{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: "payments"}}
	st.Spec.Environment = "prod"
	st.Spec.Approval.Always = true
	held := func(typ string) []delivery.OperationObject {
		return []delivery.OperationObject{{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: "r1"}, Spec: delivery.OperationSpec{Type: typ, Stage: "payments"},
			Status: delivery.OperationStatus{Phase: delivery.PhaseHeld}}}
	}
	person := func(ops []delivery.OperationObject) string {
		for _, g := range segmentOf("test", "prod", []*delivery.StageObject{&st}, nil, releaseOps(ops), nil).Gates {
			if g.Type == GateTypePerson {
				return g.State
			}
		}
		return ""
	}
	expect(t, person(held(delivery.TypeRestore)) == GateClear, "a held restore: %s", person(held(delivery.TypeRestore)))
	expect(t, person(held(delivery.TypePromote)) == GateHolding, "a held promotion: %s", person(held(delivery.TypePromote)))
}

// releaseOps is the release changes of ops by Stage, as deliveryLadders hands segmentOf them.
func releaseOps(ops []delivery.OperationObject) map[string][]*delivery.OperationObject {
	r, _ := stepOps(ops)
	return r
}
