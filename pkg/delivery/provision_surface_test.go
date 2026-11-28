package delivery

import (
	"strings"
	"testing"
)

// TestProvisionSucceededReadsHandedOffNotApplied: a provision that concluded
// Succeeded reads "handed off, not yet reported" in the operation answer the
// CLI and MCP get return and in the summary the dashboard and explain show;
// a promote that succeeded and a refused provision never do.
func TestProvisionSucceededReadsHandedOffNotApplied(t *testing.T) {
	op := &OperationObject{Spec: OperationSpec{Type: TypeProvision, Stage: "invoices-staging"},
		Status: OperationStatus{Phase: PhaseConcluded, Outcome: Succeeded, Verification: Unverified, Reason: "HandedOff"}}
	if next := AnswerOperation(op).Next; !strings.HasPrefix(next, "handed off, not yet reported: ") || !strings.Contains(next, "not that the resource exists") {
		t.Errorf("answer next: %q", next)
	}
	if s := ExplainOperation(op, nil).Summary; !strings.Contains(s, "concluded Succeeded/Unverified (handed off, not yet reported): HandedOff") {
		t.Errorf("summary: %q", s)
	}
	for _, other := range []*OperationObject{
		{Spec: OperationSpec{Type: TypePromote}, Status: OperationStatus{Phase: PhaseConcluded, Outcome: Succeeded}},
		{Spec: OperationSpec{Type: TypeProvision}, Status: OperationStatus{Phase: PhaseConcluded, Outcome: Rejected}},
	} {
		if strings.Contains(AnswerOperation(other).Next+Summarize(other), "handed off") {
			t.Errorf("%s %s reads handed off", other.Spec.Type, other.Status.Outcome)
		}
	}
}
