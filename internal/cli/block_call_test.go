package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"github.com/trianalab/pacto/v5/internal/testutil"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// cliChange is the change the pacto block plan command line names, as the
// command parses it.
func cliChange(t *testing.T, line string) block.Change {
	t.Helper()
	words := testutil.ShellWords(line)
	if len(words) < 4 || strings.Join(words[:3], " ") != "pacto block plan" {
		t.Fatalf("no pacto block plan: %q", line)
	}
	var a blockArgs
	fs := pflag.NewFlagSet("plan", pflag.ContinueOnError)
	a.register(fs)
	a.registerAttach(fs)
	if err := fs.Parse(words[4:]); err != nil {
		t.Fatalf("%q does not parse: %v", line, err)
	}
	c, err := a.change(words[3])
	if err != nil {
		t.Fatalf("%q: %v", line, err)
	}
	return c
}

// mcpChange is the change the pacto_block_plan call names, as the tool
// decodes it.
func mcpChange(t *testing.T, call string) block.Change {
	t.Helper()
	raw, ok := strings.CutPrefix(call, "pacto_block_plan ")
	if !ok {
		t.Fatalf("no pacto_block_plan: %q", call)
	}
	var args block.ChangeArgs
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		t.Fatalf("%q: %v", call, err)
	}
	c, err := args.Change()
	if err != nil {
		t.Fatalf("%q: %v", call, err)
	}
	return c
}

// TestCorrectedCallIsOneChangeOnBothSurfaces (unified audit V20, RC18): the
// corrected call a refusal names is the caller's own change with the field
// set, and its CLI line and its MCP call parse to the same change.
func TestCorrectedCallIsOneChangeOnBothSurfaces(t *testing.T) {
	pinned := "reg.io/acme/postgresql:1.2.0@sha256:" + strings.Repeat("a", 64)
	for name, tc := range map[string]struct {
		c   block.Change
		set map[string]any
	}{
		"an offering's adapter value": {block.Change{Kind: block.KindOffering, Name: "postgresql", Registry: "reg.io/acme",
			Edit: &block.Edit{Set: map[string]any{"adapter": "oci://" + pinned}}}, map[string]any{"adapterValues.region": "<value>"}},
		"an offering's producer bound through its adapter (ACCOUNTS_UNCHECKED)": {block.Change{Kind: block.KindOffering, Name: "pg", Registry: "reg.io/acme",
			Edit: &block.Edit{Set: map[string]any{"allowedAccounts": []any{"123456789012"}}}}, map[string]any{"adapter": "oci://" + pinned}},
		"the producer that pins an adapter's package (ACCOUNTS_UNCHECKED)": {block.Change{Kind: block.KindProducer, Name: "postgresql", Registry: "reg.io/acme"},
			map[string]any{"values.package": pinned}},
		"a ladder's document by path": {block.Change{Kind: block.KindLadder, Name: "main", Registry: "reg.io/acme",
			Edit: &block.Edit{Set: map[string]any{"environments.prod.offerings": []any{"postgresql"}}}}, map[string]any{"values.ladders": "<value>"}},
		"values a block fills": {block.Change{Kind: block.KindService, Name: "pay", Registry: "reg.io/acme",
			Edit: &block.Edit{Block: &block.Ref{Repo: "reg.io/acme/postgresql", Version: "1.2.0", Digest: "sha256:" + strings.Repeat("a", 64)},
				Values: map[string]any{"class": "small"}}}, map[string]any{"values.version": "17"}},
		"a scratch service with an attachment": {block.Change{Kind: block.KindService, Name: "web", Registry: "reg.io/acme", Owner: "payments",
			Start: &block.Start{Scratch: &block.Scratch{}}, Edit: &block.Edit{Set: map[string]any{block.AttachPath: []any{map[string]any{"attachable": "tls", "target": ""}}}}},
			map[string]any{"summary": "it's a web"}},
		"a golden path start": {block.Change{Kind: block.KindGoldenPath, Name: "inv", Registry: "reg.io/acme",
			Start: &block.Start{GoldenPath: &block.Ref{Repo: "reg.io/acme/http-postgres", Version: "1.3.1", Digest: "sha256:" + strings.Repeat("b", 64)}}}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			call := block.CallOf(tc.c, tc.set)
			fromCLI, fromMCP := cliChange(t, call.CLI), mcpChange(t, call.MCP)
			a, _ := json.Marshal(fromCLI)
			b, _ := json.Marshal(fromMCP)
			if string(a) != string(b) {
				t.Fatalf("the surfaces disagree:\nCLI %s\n -> %s\nMCP %s\n -> %s", call.CLI, a, call.MCP, b)
			}
			for path, v := range tc.set {
				if s, _ := v.(string); s != "" && !strings.Contains(call.MCP, s) { // the CLI parses to the same change, compared above
					t.Errorf("%s=%v is not in the corrected call %s", path, v, a)
				}
			}
		})
	}
}
