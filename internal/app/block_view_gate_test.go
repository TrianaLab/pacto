package app

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestRefusedPlanShowsOnlyItsRefusal (unified audit R13-33, RC80): for
// every refusal code of the catalog, a plan refused with it renders, on
// every surface that renders a plan (BlockPlanView: pacto block plan -o
// json, pacto_block_plan; ShownPlan: the CLI text), no note, code that
// needs a person, consumer it reaches, render, grade or next command:
// only its refusal and the refusal's next step.
func TestRefusedPlanShowsOnlyItsRefusal(t *testing.T) {
	for _, e := range refusal.Catalog() {
		if e.Family == refusal.FamilyInfo {
			continue // a note is never a refusal
		}
		p := block.Plan{Kind: block.KindOffering, Name: "postgresql", Declarations: []byte("service: {}"), IntentDigest: "sha256:x",
			NeedsPerson: []refusal.Code{refusal.BindingNeedsPerson}, Notes: []block.Note{{Code: refusal.BindingNeedsPerson, Message: "a person publishes it"}},
			Impact: []block.Affected{{Service: "orders", Why: "it runs on the new binding"}}, Render: []block.Object{{"kind": "ConfigMap"}},
			Refusals: []refusal.Refusal{*refusal.New(e.Code, "x", "refused")}}
		v := BlockPlanView(p, nil)
		if len(v.NeedsPerson)+len(v.Notes)+len(v.Impact)+len(v.Render)+len(v.Next)+len(v.GradeWhy) > 0 || v.IntentDigest != "" || v.Grade != "" || len(v.Refusals) != 1 {
			t.Errorf("%s: a refused plan renders more than its refusal: %+v", e.Code, v)
		}
		if s := ShownPlan(p); len(s.NeedsPerson)+len(s.Notes)+len(s.Impact)+len(s.Render) > 0 || s.IntentDigest != "" || s.Grade() != "" {
			t.Errorf("%s: ShownPlan keeps more than the refusal: %+v", e.Code, s)
		}
	}
	ok := block.Plan{Kind: block.KindOffering, Name: "postgresql", IntentDigest: "sha256:x", Notes: []block.Note{{Code: refusal.BindingNeedsPerson}}}
	if v := BlockPlanView(ok, nil); len(v.Notes) != 1 || v.IntentDigest == "" {
		t.Fatalf("an unrefused plan keeps its notes and intent: %+v", v)
	}
}
