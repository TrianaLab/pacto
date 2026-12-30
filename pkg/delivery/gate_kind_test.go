package delivery

import "testing"

// TestGateTypeOfVerdict: a built-in check types by its gate, a declared gate block by the type it declares (else the
// kind its name says when it was not read), and a provider the Stage names as verify; a pre-gate no step draws is "".
func TestGateTypeOfVerdict(t *testing.T) {
	block := func(name, typ string) Verdict {
		return Verdict{Gate: name, Citation: map[string]string{"block": "reg/pacto-gates/" + name + "@sha256:1", "type": typ}}
	}
	cases := []struct {
		v    Verdict
		want string
	}{
		{Verdict{Gate: GateContract}, StepGateCheck}, {Verdict{Gate: GateImpact}, StepGateImpact}, {Verdict{Gate: GateDiff}, StepGateImpact},
		{Verdict{Gate: GateReadiness}, StepGateReadiness}, {Verdict{Gate: GateAutonomy}, StepGatePerson}, {Verdict{Gate: GateRuntime}, StepGateVerify},
		{Verdict{Gate: GateSuites}, StepGateVerify}, {Verdict{Gate: GateEnvironment}, ""}, {Verdict{Gate: "http-errors"}, StepGateVerify},
		{Verdict{Gate: GateVulnerabilities}, StepGateVuln}, {Verdict{Gate: GateErrorBudget}, StepGateBudget}, {Verdict{Gate: GateWaves}, StepGateWaves},
		// declared gate blocks: by their type, whatever their name
		{block("prod-vulns", "vulnerability"), StepGateVuln}, {block("cab", "approval"), StepGatePerson}, {block("canary", "progressive"), StepGateWaves},
		{block("freeze", "window"), StepGateWindow}, {block("prod-ready", "readiness"), StepGateReadiness}, {block("opa", "policy"), StepGatePolicy},
		{block("odd", "teleport"), StepGateVerify},
		// a block that was not read declares no type: the kind its name says
		{block("vulnerability-into-prod", ""), StepGateVuln}, {block("window", ""), StepGateWindow}, {block("mystery", ""), StepGateVerify},
	}
	for _, c := range cases {
		if got := GateTypeOf(c.v); got != c.want {
			t.Errorf("%s %v: %q, want %q", c.v.Gate, c.v.Citation, got, c.want)
		}
	}
}

func TestWorseKind(t *testing.T) {
	for _, c := range []struct{ a, b, want Kind }{
		{"", KindNotApplicable, KindNotApplicable}, {KindNotApplicable, KindPass, KindPass}, {KindPass, KindUnknown, KindUnknown},
		{KindUnknown, KindFail, KindFail}, {KindFail, KindPass, KindFail}, {KindPass, KindNotApplicable, KindPass},
	} {
		if got := WorseKind(c.a, c.b); got != c.want {
			t.Errorf("WorseKind(%s, %s) = %s, want %s", c.a, c.b, got, c.want)
		}
	}
}
