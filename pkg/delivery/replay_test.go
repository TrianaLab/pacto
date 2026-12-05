package delivery

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestSignedRecordBindsSubjectAndEnvironment: a genuine signed decision or
// verdict presented for another subject digest, another environment (Stage)
// or another operation kind is refused. A decision binds the operation uid
// and the intent digest, which folds in the Stage, the facet, the type and
// the digest moved to; a verdict binds the operation and the version the
// runner ran on. The ladder record (TestOpenLadderRecordStrict: another
// cluster's stream) and the operation record (deliveryrecord
// TestListStreamBindsRecordsToTheAnchor: another stream) are pinned where
// they are opened.
func TestSignedRecordBindsSubjectAndEnvironment(t *testing.T) {
	spec := OperationSpec{Type: "delivery.pacto.trianalab.io/promote", Stage: "prod", Facet: FacetPointer, Params: Params{From: dA, To: dB}}
	stage := StageSpec{}
	spec.IntentDigest = IntentDigest(spec, stage)
	held := OperationStatus{Phase: PhaseHeld}
	approval := ApprovalSpec{OperationUID: "u1", IntentDigest: spec.IntentDigest, Decision: Approve}
	if code, why := approvalAnswers(spec, held, "u1", approval); code != "" {
		t.Fatalf("the genuine decision does not answer: %s %s", code, why)
	}
	for name, edit := range map[string]func(*OperationSpec){
		"another subject digest": func(s *OperationSpec) { s.Params.To = dA },
		"another environment":    func(s *OperationSpec) { s.Stage = "staging" },
		"another kind":           func(s *OperationSpec) { s.Type = "delivery.pacto.trianalab.io/rollback" },
		"another facet":          func(s *OperationSpec) { s.Facet = "level" },
	} {
		other := spec
		edit(&other)
		other.IntentDigest = IntentDigest(other, stage)
		if code, _ := approvalAnswers(other, held, "u1", approval); code != refusal.OtherIntent {
			t.Errorf("%s: a replayed decision read %q, not %s", name, code, refusal.OtherIntent)
		}
	}
	if code, _ := approvalAnswers(spec, held, "u2", approval); code != refusal.OtherIntent {
		t.Errorf("another operation: a replayed decision read %q", code)
	}

	g, answer, _ := evalRunner(t)
	*answer = evalRan(2, 2)
	v := g.Check(context.Background(), gateIn(), nil)
	if _, err := CheckRunner(v, recordOf(v), trustRunner); err != nil {
		t.Fatalf("the genuine verdict does not verify: %v", err)
	}
	for name, edit := range map[string]func(*RecordPredicate){
		"another subject digest": func(p *RecordPredicate) { p.Intent.Params.To = dB },
		"another operation":      func(p *RecordPredicate) { p.Intent.UID = "u2" },
	} {
		p := recordOf(v)
		edit(&p)
		if _, err := CheckRunner(v, p, trustRunner); err == nil {
			t.Errorf("%s: a replayed verdict verified", name)
		}
	}
}
