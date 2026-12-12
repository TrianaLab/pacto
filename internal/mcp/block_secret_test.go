package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestBlockPlanRefusesSecret: an agent's pacto_block_plan whose draft
// carries a credential is refused SecretInBlock, and nothing the tool
// answers echoes the value (Lane K items 1 and 4).
func TestBlockPlanRefusesSecret(t *testing.T) {
	token := "ghp_" + strings.Repeat("aB3dE6gH9k", 3) + "Mn1pQ2" // assembled, so no file holds one
	pl := &echoPlanner{}
	s := blockServer(t, true, pl, pgBlock(t))
	res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "start": map[string]any{"golden_path": pgRef},
		"variables": map[string]any{"token": token}})
	r := structuredRefusal(t, res)
	sc, _ := json.Marshal(res.StructuredContent)
	if !res.IsError || r == nil || r.Code != refusal.SecretInBlock || !strings.Contains(r.Message, "github-token") {
		t.Fatalf("%s", contentText(res))
	}
	if strings.Contains(contentText(res)+string(sc), token) {
		t.Errorf("the answer echoes the token: %s", contentText(res))
	}
	if len(pl.published) != 0 {
		t.Errorf("published %v", pl.published)
	}
}
