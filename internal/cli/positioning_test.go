package cli

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/positioning"
)

// TestTaglineOpensEveryEntryPoint: pacto --help opens on the promise block
// and pacto dashboard --help on its Tagline (the MCP instructions are
// pinned in internal/mcp, the dashboard's Home by its JSON mirror in
// pkg/dashboard).
func TestTaglineOpensEveryEntryPoint(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	if root.Short != positioning.Tagline {
		t.Errorf("pacto --help says %q", root.Short)
	}
	if !strings.HasPrefix(root.Long, positioning.Text()) {
		t.Errorf("pacto --help opens %q", root.Long[:80])
	}
	dash, _, err := root.Find([]string{"dashboard"})
	if err != nil || !strings.HasPrefix(dash.Long, positioning.Tagline) {
		t.Errorf("pacto dashboard --help opens %q (%v)", dash.Long, err)
	}
}
