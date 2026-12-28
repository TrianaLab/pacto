package main

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoTargetsJudgedByTheEngine: the demo's cluster targets carry the
// compliance engine's verdict on what their collector reported, and the
// reports still show every verdict and the findings the demo tells (a
// protocol mismatch, an absent interface, an undeclared call, a failing
// health check and an unreachable dependency), each a code the engine emits.
func TestDemoTargetsJudgedByTheEngine(t *testing.T) {
	verdicts, codes := map[string]int{}, map[finding.Code]bool{}
	for _, tg := range demoTargets(bundlesFS(t)) {
		verdicts[tg.Compliance]++
		for _, f := range tg.Findings {
			codes[f.Code] = true
			if finding.CategoryOf(f.Code) == "" {
				t.Errorf("%s/%s: finding code %q is not in the finding registry", tg.Scope, tg.Name, f.Code)
			}
		}
		if tg.Compliance != "" && tg.Coverage == nil {
			t.Errorf("%s/%s: a verdict with no coverage", tg.Scope, tg.Name)
		}
	}
	for _, v := range []string{fleet.StatusCompliant, fleet.StatusNonCompliant, fleet.StatusWarning, fleet.StatusUnknown} {
		if verdicts[v] == 0 {
			t.Errorf("no demo target reads %s: %v", v, verdicts)
		}
	}
	for _, c := range []finding.Code{finding.CodeInterfaceProtocolMismatch, finding.CodeInterfaceAbsent, finding.CodeDependencyUndeclared,
		finding.CodeHealthFailing, finding.CodeDependencyUnreachable, finding.CodeEvidenceInsufficient} {
		if !codes[c] {
			t.Errorf("no demo target reports %s: %v", c, codes)
		}
	}
}
