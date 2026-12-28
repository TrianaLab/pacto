package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
)

// TestTaglineOpensEveryEntryPoint: pacto --help, pacto dashboard --help and
// the dashboard's Home open on the one Tagline (the MCP instructions are
// pinned in internal/mcp).
func TestTaglineOpensEveryEntryPoint(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	if !strings.HasPrefix(root.Long, app.Positioning) {
		t.Errorf("pacto --help opens %q", root.Long[:80])
	}
	dash, _, err := root.Find([]string{"dashboard"})
	if err != nil || !strings.HasPrefix(dash.Long, app.Tagline) {
		t.Errorf("pacto dashboard --help opens %q (%v)", dash.Long, err)
	}
	ts, err := os.ReadFile("../../pkg/dashboard/frontend/src/app/kit/kit.ts")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ts), "export const TAGLINE = '"+app.Tagline+"';") {
		t.Error("the dashboard's TAGLINE in kit.ts drifted from app.Tagline")
	}
}
