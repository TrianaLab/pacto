package mcp

import (
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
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
		{"placement", map[string]any{"environment": "staging", "target": map[string]any{"cluster": "team-a", "namespace": "kube-system"}},
			refusal.NamespaceNotOwned, "target.namespace"},
		{"stage", map[string]any{"namespace": "payments", "spec": map[string]any{"service": map[string]any{"name": "payments"}, "environment": "production",
			"applyRef": map[string]any{"name": "payments"}, "gates": map[string]any{"vulnerabilities": map[string]any{"minSeverity": "severe"}}}},
			refusal.ParameterOutOfRange, "values.spec.gates.vulnerabilities.minSeverity"},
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

// TestFocusResolvesToBlockRef: the focus grammar is the block path, so
// pacto_block_get {ref#environments.<env>.offerings.<o>, detail: graph}
// answers what the zoomed card shows: the environment, its upstreams,
// offerings, ladders and gates, and whether it makes the offering
// available. A focus with another detail, or on a block that is not a
// platform map, is ArgumentInvalid.
func TestFocusResolvesToBlockRef(t *testing.T) {
	m := []byte("environments:\n- name: dev\n- name: staging\n  upstreams: [dev]\n  offerings: [redis]\n" +
		"ladders:\n- name: web\n  path: [dev, staging]\n  gates:\n    dev>staging: [impact]\n")
	ladder := block.Block{Ref: block.Ref{Repo: "reg.io/acme/ladder", Version: "1", Digest: "sha256:l"}, Kind: block.KindLadder, Name: "acme",
		Files: map[string][]byte{"ladder.yaml": m}}
	s := blockServer(t, false, &echoPlanner{}, ladder, pgBlock(t))
	ref := "oci://reg.io/acme/ladder:1@sha256:l"
	res := blockCall(t, s, "pacto_block_get", map[string]any{"ref": ref + "#environments.staging.offerings.postgresql", "detail": "graph"})
	out := blockAnswer(t, res)
	card, _ := out["card"].(map[string]any)
	if res.IsError || out["focus"] != "environments.staging.offerings.postgresql" || card["environment"] != "staging" || card["available"] != false ||
		len(card["gates"].(map[string]any)) != 1 {
		t.Fatalf("%s", contentText(res))
	}
	for _, args := range []map[string]any{{"ref": ref + "#environments.staging"}, {"ref": pgRef + "#environments.staging", "detail": "graph"}} {
		if res := blockCall(t, s, "pacto_block_get", args); !res.IsError || structuredRefusal(t, res).Code != refusal.ArgumentInvalid {
			t.Errorf("%v: %s", args, contentText(res))
		}
	}
}
