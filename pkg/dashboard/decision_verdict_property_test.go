package dashboard

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// decisionNow is the moment the generated decisions are judged at.
var decisionNow = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

// TestDecisionVerdictIsTheCVEPagesAndTheLadderSteps (W9, D8): the vulnerability gate a decision draws is one served
// verdict, the one the CVE page serves for the same revision and the one the ladder step folds for the same change.
// Over generated promotes of one service on dev → staging (the Stage's own gates.vulnerabilities or none, with random
// limits; vulnerability gate blocks on the step, read or not, with random limits; evidence clean, failing, stale, below
// the threshold or none; installation defaults set or not), for each one:
//   - the decision's vulnerability Verdict (the step evaluation of the held change) equals KindOf of what
//     AffectedGates.Judge serves for that revision in staging, and equals the fold of the ladder step's judged gates
//     for that change; on an open change the ladder step holds on a Fail and is unknown on an Unknown,
//   - every gate whose Accept is set is Unknown, and the gates that set Accept are exactly the step gates the plan's
//     floor names among its unknowns.
func TestDecisionVerdictIsTheCVEPagesAndTheLadderSteps(t *testing.T) {
	judged := map[delivery.Kind]int{}
	for seed := range uint64(300) {
		c := randomDecisionCase(rand.New(rand.NewPCG(seed, 11)))
		at := fmt.Sprintf("seed %d (%s)", seed, c)
		it := c.affectedItem(t)
		plan := c.plan(t, it)
		op := heldChange(plan)
		stages := c.stages()
		ladders, _ := deliveryLadders(stages, []delivery.OperationObject{op}, nil, nil)
		withMapGates(ladders, c.platformMap(), c.mapBlocks())
		ev := evaluateStep(stepIn{st: &stages[1], op: &op, ladders: ladders, upstream: "dev"})

		decision, listed := gateKind(ev.Gates, GateTypeVuln)
		a := fleet.AffectedAnswer{AsOf: decisionNow, Items: []fleet.AffectedItem{it}}
		delivery.AffectedGates{Stages: stages, Defaults: c.defaults, Map: c.platformMap(), Blocks: c.mapBlocks()}.Judge(&a)
		served := slices.IndexFunc(a.Items[0].Gates, func(g fleet.AffectedGate) bool { return g.Environment == "staging" })
		switch {
		case !listed && served < 0:
			continue
		case !listed || served < 0:
			t.Fatalf("%s: the decision lists the vulnerability gate %v, the CVE page serves it %v: %+v %+v", at, listed, served >= 0, ev.Gates, a.Items[0].Gates)
		}
		cve := delivery.KindOf(delivery.Result(a.Items[0].Gates[served].Result))
		key := delivery.StageKey(stages[1].Metadata, stages[1].Metadata.Name)
		_, results := judgedGates(stageGates(&stages[1], nil, nil), stageJudgement(&stages[1], key, &op))
		ladder, _ := gateKind(foldRollout(results), GateTypeVuln)
		if decision != cve || decision != ladder {
			t.Fatalf("%s: the decision says %s, the CVE page %s, the ladder step %s\nplan %+v", at, decision, cve, ladder, plan.Verdicts)
		}
		judged[decision]++
		checkLadderState(t, at, ladders, op, decision)
		checkAccept(t, at, ev.Gates, plan.Floor.Unknowns)
	}
	for _, k := range []delivery.Kind{delivery.KindPass, delivery.KindFail, delivery.KindUnknown} {
		if judged[k] == 0 {
			t.Errorf("no generated decision read %s: %v", k, judged)
		}
	}
}

// TestDeclaredVulnerabilityBlockIsTheVulnerabilityGate: a ladder step's vulnerability gate block that fails is the
// decision's Vulnerability check, failing, never a Verification check after release; a Stage with no vulnerability gate
// of its own lists it all the same.
func TestDeclaredVulnerabilityBlockIsTheVulnerabilityGate(t *testing.T) {
	c := decisionCase{evidence: 1, blocks: []decisionBlock{{name: "prod-vulns", read: true, minSeverity: "high"}}}
	it := c.affectedItem(t)
	op := heldChange(c.plan(t, it))
	stages := c.stages()
	ladders, _ := deliveryLadders(stages, []delivery.OperationObject{op}, nil, nil)
	withMapGates(ladders, c.platformMap(), c.mapBlocks())
	ev := evaluateStep(stepIn{st: &stages[1], op: &op, ladders: ladders, upstream: "dev"})
	if k, ok := gateKind(ev.Gates, GateTypeVuln); !ok || k != delivery.KindFail {
		t.Fatalf("the vulnerability block fails the Vulnerability check: %+v", ev.Gates)
	}
	if slices.ContainsFunc(ev.Gates, func(g StepGateResult) bool { return g.Type == GateTypeVerify }) {
		t.Fatalf("the block is no Verification check: %+v", ev.Gates)
	}
}

// gateKind is the verdict of the gate of type t in gs, and whether gs lists one.
func gateKind(gs []StepGateResult, t string) (delivery.Kind, bool) {
	i := slices.IndexFunc(gs, func(g StepGateResult) bool { return g.Type == t })
	if i < 0 {
		return "", false
	}
	return gs[i].Verdict, true
}

// checkLadderState holds the ladder step's vulnerability gate state to the decision's verdict on an open change: a Fail
// holds the step, an Unknown is unknown there.
func checkLadderState(t *testing.T, at string, ladders []DeliveryLadder, op delivery.OperationObject, k delivery.Kind) {
	t.Helper()
	if op.Status.Phase == delivery.PhaseConcluded {
		return
	}
	_, _, gates := stepOnLadder(ladders, "staging", "dev")
	i := slices.IndexFunc(gates, func(g SegmentGate) bool { return g.Type == GateTypeVuln })
	if i < 0 {
		t.Fatalf("%s: the ladder step lists no vulnerability gate: %+v", at, gates)
	}
	want := map[delivery.Kind]string{delivery.KindFail: GateHolding, delivery.KindUnknown: GateUnknown, delivery.KindPass: GateClear}[k]
	if gates[i].State != want {
		t.Fatalf("%s: the decision says %s, the ladder step's vulnerability gate is %s", at, k, gates[i].State)
	}
}

// checkAccept holds Accept to the plan's floor: only an Unknown asks, the gates that ask are the floor's unknowns', and
// the unknowns they serve (Accepts) are exactly the floor's unknowns of the gates drawn. The floor's other unknowns (a
// check no step gate draws, a raise's person gate) are served whole on the operation (accepts, delivery.AcceptsFor:
// TestOperationServesWarningsAndSignAs), and the confirm step lists each one the gates do not, so a decision always
// sends every unknown the floor asks (ActionConfirm.test.ts).
func checkAccept(t *testing.T, at string, gs []StepGateResult, unknowns []delivery.UnknownCheck) {
	t.Helper()
	asked, floor := map[string]bool{}, map[string]bool{}
	var sent, drawn []string
	for _, g := range gs {
		if g.Accept != (len(g.Accepts) > 0) {
			t.Fatalf("%s: %s accept %v serves %+v", at, g.Type, g.Accept, g.Accepts)
		}
		for _, u := range g.Accepts {
			sent = append(sent, u.String())
		}
		if g.Accept {
			if g.Verdict != delivery.KindUnknown {
				t.Fatalf("%s: %s asks for acceptance with verdict %s", at, g.Type, g.Verdict)
			}
			asked[g.Type] = true
		}
	}
	for _, u := range unknowns {
		floor[u.Gate] = true
	}
	for g := range floor {
		if !asked[g] && slices.ContainsFunc(gs, func(r StepGateResult) bool { return r.Type == g }) {
			t.Fatalf("%s: the floor accepts %s, the decision does not ask it: %+v %+v", at, g, unknowns, gs)
		}
	}
	for g := range asked {
		if !floor[g] {
			t.Fatalf("%s: the decision asks to accept %s, the floor names %+v", at, g, unknowns)
		}
	}
	for _, u := range unknowns {
		if asked[u.Gate] {
			drawn = append(drawn, u.String())
		}
	}
	slices.Sort(sent)
	slices.Sort(drawn)
	if !slices.Equal(sent, drawn) {
		t.Fatalf("%s: the decision sends %v, the floor's unknowns of the gates drawn are %v", at, sent, drawn)
	}
}

// decisionBlock is one vulnerability gate block on the step into staging.
type decisionBlock struct {
	name        string
	read        bool
	minSeverity string
	maxScanAge  string
}

// decisionCase is one generated promote of payments into staging.
type decisionCase struct {
	stageGate *delivery.VulnerabilityGate
	blocks    []decisionBlock
	evidence  int
	defaults  delivery.VulnerabilityDefaults
}

func (c decisionCase) String() string {
	return fmt.Sprintf("stage %+v blocks %+v evidence %d defaults %+v", c.stageGate, c.blocks, c.evidence, c.defaults)
}

func randomDecisionCase(r *rand.Rand) decisionCase {
	sev := func() string { return []string{"", "low", "medium", "high", "critical"}[r.IntN(5)] }
	age := func() string { return []string{"", "24h", "48h", "720h"}[r.IntN(4)] }
	c := decisionCase{evidence: r.IntN(len(decisionEvidence)), defaults: delivery.VulnerabilityDefaults{SeverityThreshold: sev(), ScanMaxAge: age()}}
	if r.IntN(2) == 0 {
		c.stageGate = &delivery.VulnerabilityGate{MinSeverity: sev(), MaxScanAge: age()}
	}
	for i := range r.IntN(3) {
		b := decisionBlock{name: "vb" + strconv.Itoa(i), read: r.IntN(3) > 0, minSeverity: sev(), maxScanAge: age()}
		if !b.read {
			b.name = "vulnerability-into-staging" // an unread block is typed by the name a form made it with
		}
		if !slices.ContainsFunc(c.blocks, func(x decisionBlock) bool { return x.name == b.name }) {
			c.blocks = append(c.blocks, b)
		}
	}
	return c
}

var decisionOpenSSL = vuln.Package{Name: "openssl", Version: "3.0.7", PURL: "pkg:deb/debian/openssl@3.0.7"}

// decisionEvidence is each kind of evidence a case reads: clean, a high finding, a stale scan, a low finding, none.
var decisionEvidence = []func() *vuln.Evidence{
	func() *vuln.Evidence {
		return &vuln.Evidence{Images: []vuln.Image{decisionImage(decisionNow.Add(-time.Hour))}}
	},
	func() *vuln.Evidence {
		return &vuln.Evidence{Images: []vuln.Image{decisionImage(decisionNow.Add(-time.Hour), vuln.Finding{ID: "CVE-2026-0001", Package: decisionOpenSSL, Severity: vuln.SeverityHigh})}}
	},
	func() *vuln.Evidence {
		return &vuln.Evidence{Images: []vuln.Image{decisionImage(decisionNow.Add(-30 * 24 * time.Hour))}}
	},
	func() *vuln.Evidence {
		return &vuln.Evidence{Images: []vuln.Image{decisionImage(decisionNow.Add(-time.Hour), vuln.Finding{ID: "CVE-2026-0004", Package: decisionOpenSSL, Severity: vuln.SeverityLow})}}
	},
	func() *vuln.Evidence { return nil },
}

func decisionImage(at time.Time, fs ...vuln.Finding) vuln.Image {
	return vuln.Image{Digest: "sha256:img",
		Inventories: []vuln.Item[vuln.Inventory]{{Verdict: vuln.Verified, Value: vuln.Inventory{Packages: []vuln.Package{decisionOpenSSL}}}},
		Reports:     []vuln.Item[vuln.Report]{{Verdict: vuln.Verified, Value: vuln.Report{Scanner: "grype", ScannedAt: at, Findings: fs}}}}
}

// stages are payments' Stages in dev and in staging (fed from dev), staging with the case's own gate.
func (c decisionCase) stages() []delivery.StageObject {
	dev, staging := ladderStage("payments", "dev", ""), ladderStage("payments", "staging", "dev")
	staging.Spec.ApplyRef = delivery.ApplyRef{Name: "payments"}
	staging.Spec.Gates.Vulnerabilities = c.stageGate
	return []delivery.StageObject{dev, staging}
}

func (c decisionCase) platformMap() *block.PlatformMap {
	var names []string
	for _, b := range c.blocks {
		names = append(names, b.name)
	}
	return &block.PlatformMap{Ladders: []block.MapLadder{{Name: "main", Path: []string{"dev", "staging"}, Gates: map[string][]string{"dev>staging": names}}}}
}

// mapBlocks are the values of the read gate blocks by name, as the dashboard reads them (mapGates).
func (c decisionCase) mapBlocks() map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, b := range c.blocks {
		if b.read {
			out[b.name] = blockValues(b)
		}
	}
	return out
}

func blockValues(b decisionBlock) map[string]any {
	v := map[string]any{"type": "vulnerability"}
	if b.minSeverity != "" {
		v["minSeverity"] = b.minSeverity
	}
	if b.maxScanAge != "" {
		v["maxScanAge"] = b.maxScanAge
	}
	return v
}

// declared are the gate blocks as the promoter reads them (the operator's declaredGates).
func (c decisionCase) declared() []delivery.DeclaredGate {
	var out []delivery.DeclaredGate
	for _, b := range c.blocks {
		if !b.read {
			out = append(out, delivery.DeclaredGate{Name: b.name, Unread: "the ladder step lists the gate block " + b.name + ", and none is published"})
			continue
		}
		out = append(out, delivery.DeclaredGate{Name: b.name, Ref: "reg.example/pacto-gates/" + b.name + "@sha256:9", Values: blockValues(b)})
	}
	return out
}

func decisionBundle(version string) *contract.Bundle {
	return &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0",
		Service: contract.Service{Name: "payments", Version: version, Owner: contract.Owner{Team: "team-payments"}}}, FS: fstest.MapFS{}}
}

// affectedItem is the revision payments 1.1.0 (dNext) on the CVE page, with the case's evidence.
func (c decisionCase) affectedItem(t *testing.T) fleet.AffectedItem {
	t.Helper()
	rev := fleet.RawRevision{Bundle: decisionBundle("1.1.0"), Domain: "reg.example", RequestedRef: "oci://reg.example/pactos/payments:1.1.0",
		Digest: dNext, Evidence: decisionEvidence[c.evidence]()}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return decisionNow }},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{rev}}))
	if err != nil {
		t.Fatal(err)
	}
	a, err := fleet.NewQuery(snap).Affected(fleet.AffectedQuery{Query: "openssl@*"})
	if err != nil || len(a.Items) != 1 {
		t.Fatalf("affected: %v %+v", err, a.Items)
	}
	return a.Items[0]
}

// plan is the promoter's plan of payments 1.0.0 → 1.1.0 into staging, reading the evidence the CVE page reads for it.
func (c decisionCase) plan(t *testing.T, it fleet.AffectedItem) delivery.Plan {
	t.Helper()
	from := delivery.Revision{Digest: dRun, ContractRef: "oci://reg.example/pactos/payments@" + dRun, Bundle: decisionBundle("1.0.0")}
	to := delivery.Revision{Digest: dNext, ContractRef: "oci://reg.example/pactos/payments@" + dNext, Bundle: decisionBundle("1.1.0")}
	snap, err := delivery.Snapshot(context.Background(), nil, nil, []delivery.Revision{from, to}, decisionNow, delivery.Members{})
	if err != nil {
		t.Fatal(err)
	}
	ev, ex := it.Evidence()
	st := c.stages()[1]
	p := delivery.PlanFor(context.Background(), delivery.PlanInput{
		Spec:  delivery.OperationSpec{Type: delivery.TypePromote, Stage: "payments", Facet: delivery.FacetPointer, Params: delivery.Params{From: dRun, To: dNext}, Actor: delivery.Actor{User: "system:serviceaccount:agents:bot"}},
		Stage: st.Spec, Status: delivery.StageStatus{Level: delivery.LevelAutonomous, Pointer: dRun, Verified: []string{dRun}, Published: []string{dNext}},
		Upstream: &delivery.StageStatus{Verified: []string{dNext}, Offered: []string{dNext}}, From: from, To: to, Snapshot: snap, Class: delivery.ClassAgent, Now: decisionNow,
		DeclaredGates: c.declared(), VulnerabilityDefaults: c.defaults,
		Vulnerabilities: func(context.Context) (vuln.Evidence, []vuln.Exception) { return ev, ex },
	})
	for _, v := range p.Verdicts {
		if v.Refuses() && delivery.GateTypeOf(v) != GateTypeVuln {
			t.Fatalf("only the vulnerability gates may refuse the generated promote: %+v", p.Verdicts)
		}
	}
	return p
}

// heldChange is the change the plan p makes: held for a person, refused, or on its way.
func heldChange(p delivery.Plan) delivery.OperationObject {
	st := delivery.OperationStatus{Plan: &p, Verdicts: p.Verdicts, Phase: delivery.PhaseRunning}
	switch p.Predicted {
	case delivery.PredictHeld:
		st.Phase = delivery.PhaseHeld
	case delivery.PredictRejected:
		st.Phase, st.Outcome = delivery.PhaseConcluded, delivery.Rejected
	}
	return operation("staging", "payments-promote", "payments", st)
}
