package cli

import (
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
