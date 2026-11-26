package mcp

import (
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
