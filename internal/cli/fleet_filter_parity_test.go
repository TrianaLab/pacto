package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestFleetFilterParity: every pacto fleet search and pacto fleet status
// filter answers the same on the CLI and over MCP, one filter at a time.
func TestFleetFilterParity(t *testing.T) {
	flags := parityFixture(t)
	plain, _, _ := paritySurfaces(t, flags)
	type filter struct {
		cli  []string
		args map[string]any
	}
	search := []filter{
		{[]string{"app"}, map[string]any{"text": "app"}},
		{[]string{"--owner", "shop"}, map[string]any{"owner": "shop"}},
		{[]string{"--business-domain", "none"}, map[string]any{"business_domain": "none"}},
		{[]string{"--offering", "postgresql"}, map[string]any{"offering": "postgresql"}},
		{[]string{"--status", "Compliant"}, map[string]any{"status": "Compliant"}},
		{[]string{"--compliance", "NonCompliant"}, map[string]any{"compliance": "NonCompliant"}},
		{[]string{"--source", "local"}, map[string]any{"source": "local"}},
		{[]string{"--scope", "prod"}, map[string]any{"scope": "prod"}},
		{[]string{"--workload", "service"}, map[string]any{"workload": "service"}},
		{[]string{"--has-capability"}, map[string]any{"has_capability": true}},
		{[]string{"--has-dependency"}, map[string]any{"has_dependency": true}},
		{[]string{"--ready"}, map[string]any{"ready": true}},
		{[]string{"--not-ready"}, map[string]any{"not_ready": true}},
		{[]string{"--template=exclude"}, map[string]any{"template": "exclude"}},
		{[]string{"--declaration", "inferred"}, map[string]any{"declaration": "inferred"}},
		{[]string{"--label", "app=x"}, map[string]any{"label": []string{"app=x"}}},
		{[]string{"--limit", "1", "--offset", "1"}, map[string]any{"limit": 1, "offset": 1}},
	}
	for _, f := range search {
		m, isErr := callText(t, plain, "pacto_fleet_search", full(f.args))
		expect(t, !isErr, "%v: %s", f.args, m)
		sameOnSurfaces(t, "fleet search "+strings.Join(f.cli, " "), map[string]string{"cli": noCursor(t, cliJSON(t, flags, append([]string{"fleet", "search"}, f.cli...)...)), "mcp": noCursor(t, m)})
	}
	for _, name := range []string{"needs-attention", "non-compliant", "unknown", "invalid", "stale", "missing-readiness", "unresolved-deps",
		"unsatisfied-ranges", "lifecycle", "unowned", "undeclared", "golden-path-deployed"} {
		m, isErr := callText(t, plain, "pacto_fleet_attention", withArg("by_category", true, full(map[string]any{strings.ReplaceAll(name, "-", "_"): true})))
		expect(t, !isErr, "%s: %s", name, m)
		sameOnSurfaces(t, "fleet status --"+name, map[string]string{"cli": cliJSON(t, flags, "fleet", "status", "--"+name), "mcp": m})
	}
}

// noCursor is the answer body without its nextCursor: a cursor is opaque and
// each surface seals its own.
func noCursor(t *testing.T, body string) string {
	t.Helper()
	var m map[string]any
	expect(t, json.Unmarshal([]byte(body), &m) == nil, "not JSON: %s", body)
	delete(m, "nextCursor")
	out, _ := json.Marshal(m)
	return string(out)
}
