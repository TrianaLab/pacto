package block

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestRefusedKeyNeverNextsANoOp is the class detector of unified audit
// R6-17 for ArgumentInvalid: on every kind, a change whose only key the
// kind does not take never answers the refused call again, nor the same
// call minus the key (a plan that does nothing), and an offering's
// parameter default points at the interface that declares it.
func TestRefusedKeyNeverNextsANoOp(t *testing.T) {
	for _, spec := range Kinds() {
		for _, key := range []string{"parameters.storageGi.default", "zz.nothing"} {
			c := Change{Kind: spec.Kind, Name: "x", Registry: "reg.io/acme", Edit: &Edit{Set: map[string]any{key: 20}}}
			r := shapeOf(spec, c)
			if r == nil {
				continue // the kind takes the key
			}
			refused := CallOf(c, nil)
			bare := CallOf(Change{Kind: spec.Kind, Name: "x", Registry: "reg.io/acme"}, nil)
			for _, next := range []string{r.CLI, r.MCP} {
				if next == refused.CLI || next == refused.MCP || next == bare.CLI || next == bare.MCP {
					t.Errorf("%s %s: next %q repeats the refused call or does nothing", spec.Kind, key, next)
				}
			}
			if refusal.OpensLogin(r.CLI) {
				t.Errorf("%s %s: next %q opens a person's login", spec.Kind, key, r.CLI)
			}
			if spec.Kind == KindOffering && strings.HasPrefix(key, "parameters.") &&
				(!strings.Contains(r.CLI, "interface/") || !strings.Contains(r.CLI, "core.properties.storageGi") || !strings.Contains(r.MCP, `"kind":"interface"`)) {
				t.Errorf("offering parameter default: next %q / %q never points at the interface's core.properties", r.CLI, r.MCP)
			}
		}
	}
}

// TestFailedStepNextNeverDiscardsNothing (unified audit R6-17): a preview
// or publish whose first step failed says nothing was published and never
// to discard what published; a failed login names the agent's draft form.
func TestFailedStepNextNeverDiscardsNothing(t *testing.T) {
	login := PublishStep{Kind: KindService, Name: "x", Status: StepFailed, Error: "the Sigstore login failed"}
	first := FailedStepNext([]PublishStep{login}, 0, "--discard", "preview again")
	if strings.Contains(first, "discard what") || !strings.Contains(first, "nothing was published") || !strings.Contains(first, refusal.AgentDraftFlags) {
		t.Errorf("first step failed: %q", first)
	}
	done := PublishStep{Kind: KindOffering, Name: "pg", Status: StepPublished}
	if later := FailedStepNext([]PublishStep{done, login}, 1, "--discard", "preview again"); !strings.Contains(later, "discard what was written with --discard") {
		t.Errorf("after a published step: %q", later)
	}
	if kept := FailedStepNext([]PublishStep{done, login}, 1, "", "publish again"); !strings.Contains(kept, "the steps before it stay written: publish again") {
		t.Errorf("a publish that resumes: %q", kept)
	}
}
