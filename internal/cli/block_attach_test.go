package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestBlockPlanAttachFlag: --attach <attachable>=<target>, repeatable,
// is the service edit's attach, an empty target the service itself; one
// with no attachable is ArgumentInvalid. pacto block plan and
// pacto_block_plan's edit.attach reach the same kernel rule: invoices
// declares no configuration tls, so both name edit.attach[0].attachable.
func TestBlockPlanAttachFlag(t *testing.T) {
	a := &blockArgs{attach: []string{"tls=gateway", "tls="}}
	var c block.Change
	expect(t, a.paths(&c) == nil && len(c.Edit.Set[block.AttachPath].([]any)) == 2, "%+v", c.Edit)
	got := c.Edit.Set[block.AttachPath].([]any)[1].(map[string]any)
	expect(t, got["attachable"] == "tls" && got["target"] == "", "%v", got)
	err := (&blockArgs{attach: []string{"=gateway"}}).paths(&block.Change{})
	expect(t, err != nil && strings.Contains(err.Error(), "--attach"), "%v", err)

	w, run := newRevisionWorld(t)
	_, err = run("block", "plan", "service/invoices", "--registry", w.reg, "--attach", "tls=gateway", "-o", "json")
	expect(t, err != nil && strings.Contains(err.Error(), "edit.attach[0].attachable"), "%v", err)
	svc := w.svc()
	surfaces := newBlockSurfacesAt(t, svc, svc.BlockKernel(), w.reg)
	text, isErr := callText(t, surfaces.session, "pacto_block_plan", map[string]any{"kind": "service", "name": "invoices", "registry": w.reg,
		"edit": map[string]any{"attach": []any{map[string]any{"attachable": "tls", "target": "gateway"}}}})
	expect(t, isErr && strings.Contains(text, "edit.attach[0].attachable"), "%v %s", isErr, text)
}

// TestBlockPlanSetTakesEditFields (cold test r2 C14): the CLI example of
// the several-offerings change, block.ServiceEditCLIExample, is the same
// edit object as pacto_block_plan's example, block.ServiceEditNoTLSExample: --set <field>=<JSON> sets
// each pacto_edit field and --attach each attachment.
func TestBlockPlanSetTakesEditFields(t *testing.T) {
	var argv []string
	for i, part := range strings.Split(strings.ReplaceAll(block.ServiceEditCLIExample, "\\\n", " "), "'") {
		if i%2 == 1 {
			argv = append(argv, part)
			continue
		}
		argv = append(argv, strings.Fields(part)...)
	}
	a := &blockArgs{}
	for i := 0; i < len(argv)-1; i++ {
		switch argv[i] {
		case "--set":
			a.set = append(a.set, argv[i+1])
		case "--attach":
			a.attach = append(a.attach, argv[i+1])
		}
	}
	var cli block.Change
	expect(t, a.paths(&cli) == nil, "paths")
	// the one example pacto_block_plan shows (cold test 5, C20): no certificate on either surface
	var edit map[string]any
	expect(t, json.Unmarshal([]byte(block.ServiceEditNoTLSExample), &edit) == nil, "the MCP example is JSON")
	mcp, err := block.ChangeArgs{Kind: "service", Edit: edit}.Change()
	expect(t, err == nil && reflect.DeepEqual(cli.Edit.Set, mcp.Edit.Set), "cli %v\nmcp %v", cli.Edit.Set, mcp.Edit.Set)
}
