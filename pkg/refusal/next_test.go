package refusal

import (
	"strings"
	"testing"
)

// TestNextFillsEveryCode (unified audit R8-32, RC18): for every catalog code
// whose next step names the person's publish, the caller's state fills it:
// a plan saved as plan1.json names plan1.json and never plan.json, and a
// plan a pending draft holds names that draft's command. A code added to the
// catalog is held to it with no change here.
func TestNextFillsEveryCode(t *testing.T) {
	const pending = "pacto block publish --pending 1765447200-ab --registry ghcr.io/acme"
	n := 0
	for _, e := range Catalog() {
		for _, text := range []string{e.Next, e.Agent} {
			if !strings.Contains(text, PersonPublishCommand) && !strings.Contains(text, "plan.json") {
				continue
			}
			n++
			if got := (Next{PlanFile: "plan1.json"}).Fill(text); strings.Contains(got, "plan.json") || !strings.Contains(got, "plan1.json") {
				t.Errorf("%s: --out plan1.json still reads %q", e.Code, got)
			}
			if strings.Contains(text, PersonPublishCommand) {
				if got := (Next{Pending: pending}).Fill(text); !strings.Contains(got, pending) || strings.Contains(got, PersonPublishCommand) {
					t.Errorf("%s: a pending draft's next reads %q", e.Code, got)
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no catalog code names the person's publish: the property holds nothing")
	}
	// the default state changes nothing, and Filled keeps a refusal's own fields
	if got := (Next{}).Fill(PersonPublishCommand); got != PersonPublishCommand {
		t.Errorf("the default state: %q", got)
	}
	r := New(SignerUnavailable, "intent_digest", "m").Filled(Next{PlanFile: "out/p.json"})
	if !strings.Contains(r.CLI, "--plan out/p.json") || r.Code != SignerUnavailable || (*Refusal)(nil).Filled(Next{}) != nil {
		t.Errorf("Filled: %+v", r)
	}
	if !(Next{Pending: pending}).Written() || (Next{}).Written() {
		t.Error("Written")
	}
}
