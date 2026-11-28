package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestDeclareRefusalCarriesMCPNext: a declare refusal names the
// pacto_declare dry run that replays the call; a person code and a
// plan-binding code keep the catalog's read or plan tool.
func TestDeclareRefusalCarriesMCPNext(t *testing.T) {
	no := false
	a := DeclareArgs{Service: "invoices", Registry: "ghcr.io/acme", DryRun: &no, IntentDigest: "sha256:x"}
	r := declareRefused(a, refusal.New(refusal.RegistryUnreadable, "registry", "m"))
	if !strings.HasPrefix(r.MCP, "pacto_declare ") || !strings.Contains(r.MCP, `"dry_run":true`) ||
		!strings.Contains(r.MCP, `"service":"invoices"`) || strings.Contains(r.MCP, "sha256:x") {
		t.Fatalf("%s", r.MCP)
	}
	for _, c := range []refusal.Code{refusal.PlanStale, refusal.IntentRequired, refusal.OwnerSignerNotPerson} {
		e, _ := refusal.Lookup(c)
		if r := declareRefused(a, refusal.New(c, "p", "m")); r.MCP != e.MCP {
			t.Errorf("%s: %s", c, r.MCP)
		}
	}
	if declareRefused(a, nil) != nil {
		t.Fatal("no refusal became one")
	}
}

// TestDeclareRefusalMCPReplays: the call a refusal recommends passes the
// input schema and answers the dry-run plan, so no unset argument goes out
// as a value its pattern refuses.
func TestDeclareRefusalMCPReplays(t *testing.T) {
	no := false
	a := DeclareArgs{Service: "invoices", Registry: "ghcr.io/acme", DryRun: &no, IntentDigest: "sha256:x", OnBehalfOf: "ana"}
	r := declareRefused(a, refusal.New(refusal.RegistryUnreadable, "registry", "m"))
	var args map[string]any
	if err := json.Unmarshal([]byte(strings.TrimPrefix(r.MCP, "pacto_declare ")), &args); err != nil {
		t.Fatalf("%s: %v", r.MCP, err)
	}
	if out, res := callDeclare(t, stubDeclarer{}, args); res.IsError || out.Executed {
		t.Fatalf("%s: %s", r.MCP, resultText(t, res))
	}
}
