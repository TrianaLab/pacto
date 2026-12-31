package refusal

import (
	"strings"
	"testing"
)

// TestEveryNextFillsTheKnownRegistry (unified audit R13-34, RC18): for
// every catalog code, once the caller's context holds the registry
// (AtRegistry, which the CLI's Execute and MCP's sameCall both call), the
// CLI and MCP next steps hold no registry placeholder, and an MCP tool call
// beside a CLI step that names the registry names it too: one record, two
// renderings, never one surface filled and the other a placeholder.
func TestEveryNextFillsTheKnownRegistry(t *testing.T) {
	const reg = "reg.io/acme"
	for _, e := range Catalog() {
		if e.Family == FamilyInfo {
			continue
		}
		r := New(e.Code, "x", "refused").AtRegistry(reg)
		if strings.Contains(r.CLI, RegistryPlaceholder) || strings.Contains(r.MCP, RegistryPlaceholder) {
			t.Errorf("%s: a known registry leaves the placeholder: %s | %s", e.Code, r.CLI, r.MCP)
		}
		call := strings.HasPrefix(r.MCP, "pacto_") && strings.Contains(r.MCP, "{")
		if strings.Contains(r.CLI, "--registry "+reg) && call && !strings.Contains(r.MCP, reg) {
			t.Errorf("%s: the CLI names the registry and the MCP call does not: %s | %s", e.Code, r.CLI, r.MCP)
		}
	}
}
