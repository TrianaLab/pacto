package mcp

import (
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestSettingsRowsOverMCP: pacto_block_plan reaches the settings and gate
// planners with one code per mistake at its field, and an agent's change to
// a sensitive-person key plans with SettingNeedsPerson, so its publish
// prepares the decision and writes nothing.
func TestSettingsRowsOverMCP(t *testing.T) {
	k := app.NewService(nil, nil).BlockKernel()
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Writes: true}}))
	for _, tc := range []struct {
		kind   string
		values map[string]any
		code   refusal.Code
		path   string
	}{
		{"settings", map[string]any{"replicaCuont": 1}, refusal.ParameterNotDeclared, "values.replicaCuont"},
		{"settings", map[string]any{"replicaCount": 0}, refusal.ParameterOutOfRange, "values.replicaCount"},
		{"policy", map[string]any{"type": "readiness", "minScore": 80, "url": "https://x"}, refusal.ParameterNotDeclared, "values.url"},
		{"policy", map[string]any{"type": "always"}, refusal.ParameterOutOfRange, "values.type"},
	} {
		res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": tc.kind, "name": "acme", "values": tc.values})
		got := answeredRefusals(t, res)
		if !res.IsError || len(got) != 1 || got[0].Code != tc.code || got[0].Path != tc.path {
			t.Errorf("%s %v: %+v %s", tc.kind, tc.values, got, contentText(res))
		}
	}
	res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "settings", "name": "acme",
		"values": map[string]any{"declare": map[string]any{"defaultApprovers": map[string]any{"bootstrap": []any{map[string]any{"issuer": "https://idp", "subject": "^ana$"}}}}}})
	plan := blockAnswer(t, res)
	if res.IsError || !slices.Equal(plan["needsPerson"].([]any), []any{string(refusal.SettingNeedsPerson)}) {
		t.Fatalf("%s", contentText(res))
	}
	res = blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digest": plan["intentDigest"], "on_behalf_of": "ana"})
	if out := blockAnswer(t, res); res.IsError || out["written"] != false || out["prepareDecision"] == "" {
		t.Fatalf("%s", contentText(res))
	}
}
