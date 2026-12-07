package delivery

import (
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// TestDay2ParametersRefuseEachMistake: each malformed day-2 parameter is
// refused with its one code, a plan refuses it before anything else, and a
// scale-override's question names its replicas and expiry.
func TestDay2ParametersRefuseEachMistake(t *testing.T) {
	for name, c := range map[string]struct {
		spec OperationSpec
		code string
	}{
		"expiresAt not a time":     {OperationSpec{Type: TypeScaleOverride, Reason: "load", Params: Params{Replicas: int32p(3), ExpiresAt: "tomorrow"}}, "ParameterOutOfRange"},
		"negative replicas":        {OperationSpec{Type: TypeScaleOverride, Reason: "load", Params: Params{Replicas: int32p(-1), ExpiresAt: "2026-12-02T12:00:00Z"}}, "ParameterOutOfRange"},
		"break-glass minutes":      {OperationSpec{Type: TypeBreakGlass, Reason: "incident", Params: Params{Namespace: "shop", Role: "edit"}}, "ParameterRequired"},
		"rotate takes no replicas": {OperationSpec{Type: TypeRotateSecret, Params: Params{Claim: "db", Key: "password", Replicas: int32p(1)}}, "ParameterNotDeclared"},
	} {
		got := AdmitDay2(c.spec, "shop", day2Now, 60)
		if !strings.HasPrefix(got, c.code+":") {
			t.Errorf("%s: %q, want %s", name, got, c.code)
		}
	}
	if got := AdmitDay2(OperationSpec{Type: TypeRotateSecret, Params: Params{Claim: "db", Key: "password", Replicas: int32p(1)}}, "shop", day2Now, 60); !strings.Contains(got, "claim, key") {
		t.Errorf("the parameters a type takes are named: %q", got)
	}
	bad := day2Plan_(ClassHuman, OperationSpec{Type: TypeScaleOverride, Reason: "load", Params: Params{Replicas: int32p(3), ExpiresAt: "tomorrow"}}, StageStatus{})
	if bad.Predicted == PredictProceeds {
		t.Errorf("a malformed scale-override proceeds: %+v", bad)
	}
	scale := day2Plan_(ClassAgent, OperationSpec{Type: TypeScaleOverride, Reason: "load", Params: Params{Replicas: int32p(3), ExpiresAt: "2026-12-02T12:00:00Z"}}, StageStatus{})
	if !strings.Contains(scale.Question, "to 3 replicas until 2026-12-02T12:00:00Z") {
		t.Errorf("question = %q", scale.Question)
	}
	if BreakGlassServiceAccount("edit") != "pacto-break-glass-edit" {
		t.Error("the break-glass ServiceAccount of a role")
	}
	Mira{}.advisory()
	Webhook{}.advisory()
}

// TestDeclaredGateEdges: an impact gate with no impact verdict, a
// readiness gate over a contract that declares a score, a window with no
// clock and the decoded shapes of numbers and instants.
func TestDeclaredGateEdges(t *testing.T) {
	if v := declaredVerdict(t.Context(), PlanInput{}, &Plan{}, DeclaredGate{Values: map[string]any{"type": "impact"}}); v.Result != Unknown || !strings.Contains(v.Message, "did not run") {
		t.Errorf("impact: %+v", v)
	}
	c := &contract.Contract{Readiness: &contract.Readiness{Claims: []contract.ReadinessClaim{{ID: "docs", Status: contract.StatusDone}}}}
	in := PlanInput{Now: day2Now, To: Revision{Bundle: &contract.Bundle{Contract: c}}}
	if v := readinessAtLeast(in, DeclaredGate{Values: map[string]any{"minScore": 101}}); v.Result != Fail {
		t.Errorf("readiness below the gate: %+v", v)
	}
	in.To.Bundle.Contract = &contract.Contract{}
	if v := readinessAtLeast(in, DeclaredGate{Values: map[string]any{"minScore": 1}}); v.Result != Unknown {
		t.Errorf("a contract that declares no readiness: %+v", v)
	}
	if v := readinessAtLeast(PlanInput{}, DeclaredGate{}); v.Result != Unknown {
		t.Errorf("no bundle read: %+v", v)
	}
	if v := windowVerdict(map[string]any{"timezone": "UTC"}, time.Time{}); v.Result != Unknown || !strings.Contains(v.Message, "no clock") {
		t.Errorf("window: %+v", v)
	}
	if number("3") != 0 || !instant(day2Now).Equal(day2Now) {
		t.Error("number and instant")
	}
}
