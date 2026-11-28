package mcp

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/internal/testutil"
)

var updateGoldens = flag.Bool("update", false, "rewrite the tool text goldens")

// TestToolTextContentUnchanged: the text content of five representative
// tools' success answers stays byte for byte what it was before structured
// refusals, so no released client sees a change in what it already reads.
// Answers are compact JSON since the budget table (whitespace only:
// TestCompactJSONSameValue).
func TestToolTextContentUnchanged(t *testing.T) {
	dir := testutil.WriteTestBundle(t)
	fleetServer := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t)), Opts: FleetOptions{}}})
	cases := []struct {
		name   string
		server *mcpsdk.Server
		tool   string
		args   map[string]any
	}{
		{"check", mustNew("test", Authoring{}, Modes{}), "pacto_check", map[string]any{"path": dir}},
		{"schema", mustNew("test", Authoring{}, Modes{}), "pacto_schema", map[string]any{}},
		{"fleet_search", fleetServer, "pacto_fleet_search", map[string]any{}},
		{"declare_dry_run", mustNew("test", Authoring{Declare: stubDeclarer{}}, Modes{}), "pacto_declare",
			map[string]any{"service": "invoices", "registry": "ghcr.io/acme"}},
		{"delivery_get", mustNew("test", Authoring{}, Modes{Delivery: &DeliveryMode{API: &stubDelivery{}}}), "pacto_delivery_get",
			map[string]any{"namespace": "prod", "name": "op-1"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := callToolOn(t, c.server, c.tool, c.args)
			if res.IsError {
				t.Fatalf("%s refused: %s", c.tool, resultText(t, res))
			}
			var b strings.Builder
			for _, ct := range res.Content {
				b.WriteString(ct.(*mcpsdk.TextContent).Text)
				b.WriteString("\n--\n")
			}
			got := strings.ReplaceAll(b.String(), dir, "<dir>")
			path := filepath.Join("testdata", "text-golden", c.name+".txt")
			if *updateGoldens {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("%s text changed:\n got: %s\nwant: %s", c.tool, got, want)
			}
		})
	}
}
