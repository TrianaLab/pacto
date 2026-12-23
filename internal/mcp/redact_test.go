package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestBlockPlanRefusalEchoesNoCredential (unified audit R4-15, RC61): a
// pacto_block_plan service edit refused ParameterRequired for a
// secrets-store entry answers a next step that fills the missing field
// inside the caller's own configuration entry and repeats no credential
// value the caller passed, in the text or the structured answer.
func TestBlockPlanRefusalEchoesNoCredential(t *testing.T) {
	pl := &echoPlanner{err: refusal.New(refusal.ParameterRequired, "configurations[secrets].values.entries.0.remoteRef",
		"configuration secrets of offering secrets-store 2.1.0: entries.0.remoteRef is required by this offering and has no value").
		WithCLI("set the parameter the path names; pacto fleet get secrets-store lists the parameters")}
	res := blockCall(t, blockServer(t, true, pl), "pacto_block_plan", map[string]any{"kind": "service", "name": "payments-webhooks",
		"edit": map[string]any{"add_configuration_refs": []any{map[string]any{"name": "secrets", "ref": "secrets-store",
			"values": map[string]any{"serviceAccountName": "payments-webhooks", "entries": []any{map[string]any{"name": "STRIPE_KEY", "value": "sk_live_abcdef123456"}}}}}}})
	sc, _ := json.Marshal(res.StructuredContent)
	out := contentText(res) + string(sc)
	if strings.Contains(out, "sk_live_abcdef123456") {
		t.Fatalf("echoes the credential:\n%s", out)
	}
	r := structuredRefusal(t, res)
	if r == nil || strings.Contains(r.MCP, `"configurations[secrets]`) || !strings.Contains(r.MCP, `"remoteRef":"<value>"`) || !strings.HasPrefix(r.CLI, "pacto block plan service/payments-webhooks ") {
		t.Fatalf("the next step is not the caller's own call, corrected: %+v", r)
	}
}
