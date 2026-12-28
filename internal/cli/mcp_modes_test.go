package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestEveryNamedMCPModeIsAFlag (unified audit W25, RC19): every pacto mcp
// flag the task index, the tool families and the restart command name is a
// flag pacto mcp parses, so no surface sends an agent to a server mode that
// does not exist (pacto mcp --trust-file was named before it was served).
func TestEveryNamedMCPModeIsAFlag(t *testing.T) {
	texts := []string{pactomcp.ToolFamilyModes(), pactomcp.RestartCommand("reg.example/acme")}
	for _, task := range block.Tasks() {
		if task.Mode != "" {
			texts = append(texts, "pacto mcp "+task.Mode)
		}
	}
	flag := regexp.MustCompile(`pacto mcp((?: --?[a-z][a-z-]*(?: <[^>]+>| [a-z0-9./:-]+)?)+)`)
	seen := 0
	for _, text := range texts {
		for _, m := range flag.FindAllStringSubmatch(text, -1) {
			for _, w := range strings.Fields(m[1]) {
				name, ok := strings.CutPrefix(w, "--")
				if !ok {
					continue
				}
				seen++
				if newMCPCommand(app.NewService(nil, nil), "v", defaultDeps()).Flags().Lookup(name) == nil {
					t.Errorf("%q names pacto mcp --%s, which pacto mcp does not parse", m[0], name)
				}
			}
		}
	}
	if seen < 4 {
		t.Fatalf("the surfaces name only %d pacto mcp flags: %v", seen, texts)
	}
}

// TestMCPServerBuildsWhatPactoMCPServes: MCPServer builds the server pacto
// mcp <args> serves, and refuses what pacto mcp refuses: a flag it does not
// know and a combination of modes.
func TestMCPServerBuildsWhatPactoMCPServes(t *testing.T) {
	svc := app.NewService(nil, nil)
	if srv, err := MCPServer(t.Context(), svc); err != nil || srv == nil {
		t.Fatalf("the authoring server = %v %v", srv, err)
	}
	if _, err := MCPServer(t.Context(), svc, "--nope"); err == nil {
		t.Fatal("an unknown flag built a server")
	}
	if _, err := MCPServer(t.Context(), svc, "--publish", "--root", "."); err == nil || !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("--publish with --root = %v", err)
	}
}
