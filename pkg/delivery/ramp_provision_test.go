package delivery

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
)

func concludedProvision(uid string, o Outcome, v Verification) Concluded {
	return Concluded{UID: uid, Type: TypeProvision, Outcome: o, Verification: v}
}

// TestRampCountsProvisioning: a verified provision is earned evidence like a
// verified promote, a failed one is an incident, and a hand-off the adapter
// has not verified yet neither counts nor blocks.
func TestRampCountsProvisioning(t *testing.T) {
	stages := rampStages()
	st := &stages[1].Status
	st.Stream.Concluded = st.Stream.Concluded[:6]
	for i := range 4 {
		st.Stream.Concluded = append(st.Stream.Concluded, concludedProvision(fmt.Sprint("prov", i), Succeeded, Verified))
	}
	st.Stream.Concluded = append(st.Stream.Concluded, concludedProvision("handed-off", Succeeded, Unverified))
	running := bundle("payments", "2.4.2").Contract
	got := ProposeRamp(ServiceRef{Name: "payments"}, stages, allOwned, nil, running, now)
	if len(got.Blockers) != 0 || got.Promotions != 10 || got.Provisions != 4 {
		t.Fatalf("6 promotes and 4 provisions earn the raise: %+v", got)
	}
	if q := RampQuestion("payments", got); !strings.Contains(q, "(10 verified staging promotions and provisions, 0 rollbacks)") {
		t.Fatalf("question %q", q)
	}
	if p := ProposeLevel(stages[1].Spec, StageStatus{Level: LevelAdvise, Conditions: st.Conditions, Stream: st.Stream}, nil); p.Level != LevelAutoNonBreaking ||
		!slices.Contains(p.Evidence, "prov3") {
		t.Fatalf("the per-Stage proposal counts provisions too: %+v", p)
	}
	st.Stream.Concluded = append(st.Stream.Concluded, concludedProvision("broke", Failed, Unverified))
	got = ProposeRamp(ServiceRef{Name: "payments"}, stages, allOwned, nil, running, now)
	if !slices.ContainsFunc(got.Blockers, func(b Blocker) bool { return b.Kind == BlockerIncident && b.Subject == "broke" }) {
		t.Fatalf("a failed provision is an incident: %+v", got)
	}
}

// liftedIn is createIn on a Stage the ramp lifted: autonomous, no longer
// asking a person for every change.
func liftedIn() PlanInput {
	in := createIn()
	in.Status.Level = LevelAutonomous
	return in
}

func TestProvisionAutoApprovedOutsideProductionAfterRamp(t *testing.T) {
	if p := planOf(liftedIn()); p.Floor.Human || p.Predicted != PredictProceeds {
		t.Fatalf("a ramp-lifted staging Stage provisions without a person: %+v", p)
	}
}

func TestProvisionOnHandWrittenObserveStageAsks(t *testing.T) {
	in := createIn()
	in.Stage.Approval.Always, in.Status.Level = false, LevelObserve
	if p := planOf(in); !p.Floor.Human || p.Floor.Decision != Approve {
		t.Fatalf("observe asks: %+v", p)
	}
}

func TestProvisionGuardedStageAsksBeforeRamp(t *testing.T) {
	in := liftedIn()
	in.Stage.Approval.Always = true
	if p := planOf(in); !p.Floor.Human || p.Floor.Decision != Approve || p.Predicted != PredictHeld {
		t.Fatalf("a guarded Stage asks until the ramp lifts it: %+v", p)
	}
}

func TestProvisionInProductionAlwaysAsks(t *testing.T) {
	in := liftedIn()
	declareEnvironment(&in, "production")
	if p := planOf(in); in.Stage.Approval.Always || !p.Floor.Human || p.Predicted != PredictHeld {
		t.Fatalf("production asks whatever the level: %+v", p)
	}
}

func TestDestructiveProvisionAlwaysAsks(t *testing.T) {
	in := destructiveIn()
	in.Status.Level = LevelAutonomous
	if p := planOf(in); in.Stage.Approval.Always || !p.Floor.Human || p.Predicted != PredictHeld {
		t.Fatalf("a destructive provision asks on a lifted Stage: %+v", p)
	}
}

// TestProvisionFloorReadsNoPolicy: provisionFloor and the production test it
// runs first read only the Stage, the revision and the installation ladder,
// so no ClassPolicy field or chart value lifts the production or destructive
// floor.
func TestProvisionFloorReadsNoPolicy(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "provision_gate.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	allowed := []string{"Stage", "Status", "To", "Production", "Ladder"}
	seen := 0
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "provisionFloor" && fn.Name.Name != "provisionInProduction" {
			continue
		}
		seen++
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := n.X.(*ast.Ident); ok && id.Name == "in" && !slices.Contains(allowed, n.Sel.Name) {
					t.Errorf("%s reads in.%s", fn.Name.Name, n.Sel.Name)
				}
			case *ast.Ident:
				if strings.Contains(n.Name, "Policy") {
					t.Errorf("%s names %s", fn.Name.Name, n.Name)
				}
			}
			return true
		})
	}
	if seen != 2 {
		t.Fatalf("found %d of provisionFloor and provisionInProduction", seen)
	}
}
