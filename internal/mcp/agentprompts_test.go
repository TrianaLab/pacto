package mcp

import (
	"context"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func wantAll(t *testing.T, what, text string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("%s lacks %q:\n%s", what, w, text)
		}
	}
}

// TestFixProblemPrompt: the problem with its evidence, Pacto's next step,
// plan and impact before a write, the must-nots and the check of the fix.
func TestFixProblemPrompt(t *testing.T) {
	server := mustNew("test", Authoring{}, liveDeliveryModes(t))
	text := promptOn(t, server, "pacto_fix_problem", map[string]string{"code": "ArgumentInvalid", "subject": "service/payments", "field": "values.storageGi",
		"message": "not a number", "as_of": "2026-11-30T08:00:00Z", "completeness": "partial"})
	entry, _ := refusal.Lookup(refusal.ArgumentInvalid)
	wantAll(t, "pacto_fix_problem", text, "ArgumentInvalid on service/payments at values.storageGi: not a number.", "observed it at 2026-11-30T08:00:00Z",
		"unknown, never absent", "pacto_fleet_explain on service/payments", "Pacto's next step: "+entry.Next, "pacto_impact before you publish or propose", mustNots,
		"report whether the code is gone", writePattern)
	if strings.Contains(text, "does not serve") {
		t.Errorf("a live delivery server's fix prompt says a step is not served:\n%s", text)
	}
	given := promptOn(t, server, "pacto_fix_problem", map[string]string{"code": "INFERRED_PROVIDER", "next": "pacto block plan service/orders --proposed"})
	wantAll(t, "pacto_fix_problem with next", given, "Pacto's next step: pacto block plan service/orders --proposed.", "on <subject>")
}

// TestFixProblemPersonCodeBecomesDecision: a code only a person clears is
// prepared, never fixed.
func TestFixProblemPersonCodeBecomesDecision(t *testing.T) {
	text := promptOn(t, mustNew("test", Authoring{}, liveDeliveryModes(t)), "pacto_fix_problem", map[string]string{"code": string(refusal.DestructiveNeedsPerson), "subject": "op-7"})
	wantAll(t, "a person code", text, "1. The decision: DestructiveNeedsPerson on op-7.", "Only a person takes it", "you never approve, break glass, delete, sign or override",
		"pacto_delivery_explain", "pacto delivery approve", "Stop there")
	if strings.Contains(text, "Plan the change") {
		t.Errorf("a person code's prompt plans a fix:\n%s", text)
	}
}

// TestFixAllInScopePrompt: the scope's own filter, cursors to the end, the
// person's decisions prepared, one fix at a time.
func TestFixAllInScopePrompt(t *testing.T) {
	server := mustNew("test", Authoring{}, liveDeliveryModes(t))
	text := promptOn(t, server, "pacto_fix_all_in_scope", map[string]string{"scope": "domain", "key": "payments"})
	wantAll(t, "pacto_fix_all_in_scope", text, "pacto_fleet_attention with business_domain payments and page_size 20", "follow nextCursor", "CursorExpired",
		"pacto_delivery_inbox", "pacto_fix_problem prompt", "pacto_prepare_decision prompt", "unknown, never fixed")
	wantAll(t, "pacto_fix_all_in_scope with no scope", promptOn(t, server, "pacto_fix_all_in_scope", nil), "<owner_key, business_domain or service> <key>")
	_, err := catalogSession(t, server).GetPrompt(context.Background(), &mcpsdk.GetPromptParams{Name: "pacto_fix_all_in_scope", Arguments: map[string]string{"scope": "team"}})
	if err == nil || !strings.Contains(err.Error(), "scope is owner, domain or service") {
		t.Errorf("scope team: %v", err)
	}
}

// TestSharedPromptsCarryOnlyTheTask: a copied prompt holds the task alone;
// how an agent connects (a URL, a token, a client config) is the Connect an
// agent recipe's.
func TestSharedPromptsCarryOnlyTheTask(t *testing.T) {
	for _, name := range []string{"pacto_fix_problem", "pacto_fix_all_in_scope", "pacto_prepare_decision"} {
		text, err := PromptText(name, map[string]string{"code": "PlanStale", "scope": "owner", "key": "team-payments", "subject": "service/payments"})
		if err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{"http", "token", "mcpServers", "Authorization"} {
			if strings.Contains(text, banned) {
				t.Errorf("%s carries %q:\n%s", name, banned, text)
			}
		}
	}
}

func TestPromptText(t *testing.T) {
	text, err := PromptText("pacto_prepare_decision", map[string]string{"code": string(refusal.OwnerSignerNotPerson), "subject": "service/payments"})
	if err != nil || !strings.HasPrefix(text, "Prepare a decision for a person\n\n1. The decision: "+string(refusal.OwnerSignerNotPerson)+" on service/payments.") ||
		!strings.Contains(text, "a person of the owning team publishes the plan: pacto block publish --plan plan.json") {
		t.Errorf("pacto_prepare_decision: %v\n%s", err, text)
	}
	for name, args := range map[string]map[string]string{"nope": nil, "pacto_fix_all_in_scope": {"scope": "cluster"}} {
		if _, err := PromptText(name, args); err == nil {
			t.Errorf("%s %v answered", name, args)
		} else if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
}
