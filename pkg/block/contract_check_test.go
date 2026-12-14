package block

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// newServiceFrom is a new service a golden path started, with or without
// the digest its origin needs.
func newServiceFrom(origin string) string {
	return "pactoVersion: \"2.6\"\nservice: {name: notify, version: 0.1.0, owner: {team: payments}, origin: {" + origin + "}}\n"
}

// TestPlanRefusesAnInvalidContract: the review runs the validation the fleet
// runs on a published revision, so a draft the fleet would mark invalid is
// refused ContractInvalid at its path, with the next step; a valid one, a
// kind no contract describes and declarations that are no contract plan.
func TestPlanRefusesAnInvalidContract(t *testing.T) {
	ref := `ref: "oci://reg.io/acme/http-service:1.0.0"`
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: newServiceFrom(ref)}}})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "notify"})
	r, _ := refusal.As(err)
	if r == nil || r.Code != refusal.ContractInvalid || r.Path != "service.origin" || len(p.Refusals) != 1 ||
		!strings.Contains(r.Message, "digest") || !strings.HasSuffix(r.Message, "fix service.origin and plan again") {
		t.Fatalf("%+v %v", p.Refusals, err)
	}
	pinned := ref + `, digest: "sha256:` + strings.Repeat("0", 64) + `"`
	k = NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: newServiceFrom(pinned)}}})
	if p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "notify"}); err != nil || len(p.Refusals) != 0 {
		t.Fatalf("a valid contract: %+v %v", p.Refusals, err)
	}
	if out := contractRefusals(specOf(KindLadder), Plan{Declarations: []byte(newServiceFrom(ref))}); out != nil {
		t.Fatalf("a ladder is no contract: %v", out)
	}
	if out := contractRefusals(specOf(KindService), Plan{Kind: KindService, Declarations: []byte(`{"accepted": [1]}`)}); out != nil {
		t.Fatalf("an acceptance record is another engine's to check: %v", out)
	}
}
