package delivery

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// TestOnlyAskUnknownWritesAcceptUnknown (W9, B5): a floor that asks a person to accept an unknown names each one
// (Floor.Unknowns), so the signed decision can name what it accepted. Floor.askUnknown is the one writer: no other code
// in pkg/delivery assigns AcceptUnknown, builds a literal with it as a value or passes it to holdFor.
func TestOnlyAskUnknownWritesAcceptUnknown(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if ok && fn.Name.Name == "askUnknown" {
				continue
			}
			ast.Inspect(d, func(n ast.Node) bool {
				var vals []ast.Expr
				switch n := n.(type) {
				case *ast.AssignStmt:
					vals = n.Rhs
				case *ast.KeyValueExpr:
					vals = []ast.Expr{n.Value}
				case *ast.CallExpr:
					if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "holdFor" {
						vals = n.Args
					}
				case *ast.ValueSpec:
					vals = n.Values
				}
				for _, v := range vals {
					if id, ok := v.(*ast.Ident); ok && id.Name == "AcceptUnknown" {
						t.Errorf("%s: AcceptUnknown is written outside Floor.askUnknown: hold through holdUnknown or askUnknown so the floor names the unknown", fset.Position(v.Pos()))
					}
				}
				return true
			})
		}
	}
}

// TestAcceptUnknownFloorNamesItsUnknowns: over generated promotes (a Stage's vulnerability gate, vulnerability gate
// blocks read or not, an error budget gate with or without a source, evidence clean, failing, stale, unsigned or
// unread), a plan that asks to accept an unknown names at least one, and every unknown it names is an Unknown verdict
// of the plan, by step gate (GateTypeOf) and check.
func TestAcceptUnknownFloorNamesItsUnknowns(t *testing.T) {
	asked, waveFailed := 0, 0
	for seed := range uint64(400) {
		p := randomPromotePlan(t, rand.New(rand.NewPCG(seed, 9)))
		if p.Floor.Decision == AcceptUnknown {
			asked++
			if len(p.Floor.Unknowns) == 0 {
				t.Fatalf("seed %d: accept-unknown names no unknown: %+v", seed, p)
			}
		}
		// the converse: every Unknown a person's decision passes is named on the floor, unless it is the person's own
		// gate (the decision answers it), a destructive change (always approved, no unknown) or a gate the change
		// waits on (a conflict: no decision passes it); a confirmed failure a person approves past is a Fail
		for _, v := range p.Verdicts {
			if v.Citation["code"] == string(refusal.WaveFailed) {
				waveFailed++
				if v.Result != Fail {
					t.Fatalf("seed %d: a version that failed on an earlier wave reads %s, not Fail", seed, v.Result)
				}
			}
			if !p.Floor.Human || v.Result != Unknown || GateTypeOf(v) == StepGatePerson || v.Gate == GateDestructive ||
				slices.ContainsFunc(p.Conflicts, func(c string) bool { return strings.Contains(c, v.Gate+": ") }) {
				continue
			}
			if !slices.Contains(p.Floor.Unknowns, UnknownCheck{Gate: GateTypeOf(v), Check: v.Gate}) {
				t.Fatalf("seed %d: a decision passes the Unknown %s, which the floor does not name: %+v", seed, v.Gate, p.Floor.Unknowns)
			}
		}
		for _, u := range p.Floor.Unknowns {
			if !slices.ContainsFunc(p.Verdicts, func(v Verdict) bool {
				return v.Result == Unknown && v.Gate == u.Check && GateTypeOf(v) == u.Gate
			}) {
				t.Fatalf("seed %d: the floor names %+v, which is no Unknown verdict: %+v", seed, u, p.Verdicts)
			}
		}
	}
	if asked == 0 || waveFailed == 0 {
		t.Fatalf("the generator missed a case: %d plans asked to accept an unknown, %d failed on an earlier wave", asked, waveFailed)
	}
}

// randomPromotePlan plans a promote into staging with a random set of gates over random evidence.
func randomPromotePlan(t *testing.T, r *rand.Rand) Plan {
	t.Helper()
	evs := []*vuln.Evidence{
		{Images: []vuln.Image{scannedImage(now.Add(-time.Hour))}},
		{Images: []vuln.Image{scannedImage(now.Add(-time.Hour), highCVE)}},
		{Images: []vuln.Image{scannedImage(now.Add(-30 * 24 * time.Hour))}},
		{Images: []vuln.Image{scannedImage(now.Add(-time.Hour), lowCVE)}},
		nil,
	}
	ev := evs[r.IntN(len(evs))]
	spec := envSpec("staging")
	if r.IntN(2) == 0 {
		spec.Gates.Vulnerabilities = &VulnerabilityGate{MinSeverity: []string{"low", "high", "critical"}[r.IntN(3)]}
	}
	if r.IntN(3) == 0 {
		spec.Gates.ErrorBudget = &ErrorBudgetGate{Min: 25}
	}
	var declared []DeclaredGate
	for i := range r.IntN(3) {
		name := "vb" + string(rune('a'+i))
		if r.IntN(3) == 0 {
			declared = append(declared, DeclaredGate{Name: name, Unread: "the gate block " + name + " is not read"})
			continue
		}
		declared = append(declared, DeclaredGate{Name: name, Ref: gatesRef, Values: map[string]any{"type": "vulnerability", "minSeverity": "high"}})
	}
	// a waves gate over two peers of the Stage, each pending, verified (with or without a time) or failed
	var waves *WavesGate
	var peers []StageStatus
	if r.IntN(3) == 0 {
		waves = &WavesGate{Waves: 2, Wait: []string{"", "30m"}[r.IntN(2)]}
		for range 2 {
			peers = append(peers, []StageStatus{{}, verifiedAt(now.Add(-time.Hour)), {Verified: []string{dB}}, {FailedDigests: []string{dB}}}[r.IntN(4)])
		}
	}
	return readinessPlan(t, spec, nil, func(in *PlanInput) {
		in.DeclaredGates = declared
		if waves != nil {
			in.Stage.Gates.Waves, in.Namespace, in.Name, in.Now = waves, "staging", "payments-c", now
			for i, st := range peers {
				in.Stages = append(in.Stages, StageObject{Metadata: ObjectMeta{Namespace: "staging", Name: "payments-" + string(rune('a'+i))}, Spec: in.Stage, Status: st})
			}
		}
		if ev != nil {
			e := *ev
			in.Vulnerabilities = func(context.Context) (vuln.Evidence, []vuln.Exception) { return e, nil }
		}
	})
}
