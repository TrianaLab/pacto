package mcp

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestHeldAnswerOnADraftsServer (unified audit R8-32, RC18): a drafts
// server stored the plan when it answered it, so a publish that needs a
// person says written true and names that draft's command, the one
// pacto_block_drafts lists; with no draft of the caller's it writes nothing
// and names the plan file.
func TestHeldAnswerOnADraftsServer(t *testing.T) {
	st := draftStore(t, nil)
	held := block.Plan{Kind: block.KindService, Name: "orders", IntentDigest: "sha256:held", NeedsPerson: []refusal.Code{refusal.DestructiveNeedsPerson},
		Change: block.Change{Kind: block.KindService, Name: "orders"}}
	b := &BlockMode{Drafts: true, Pending: st}
	answer := func() map[string]any {
		r, err := b.heldAnswer(t.Context(), nil, held, false, "")
		if err != nil {
			t.Fatal(err)
		}
		return blockAnswer(t, r)
	}
	if m := answer(); m["written"] != false || m["pending"] != nil || !strings.Contains(m["prepareDecision"].(string), refusal.PersonPublishCommand) {
		t.Fatalf("no draft stored: %v", m)
	}
	d, err := st.Put(t.Context(), blockdraft.Draft{Kind: block.KindService, Name: "orders", IntentDigest: "sha256:held", Change: held.Change, Author: "local"})
	if err != nil {
		t.Fatal(err)
	}
	m := answer()
	p, _ := m["pending"].(map[string]any)
	if m["written"] != true || p == nil || p["id"] != d.ID || !strings.Contains(m["prepareDecision"].(string), p["publish"].(string)) || m["writes"] == nil {
		t.Fatalf("stored draft: %v", m)
	}
}

// TestBlockListNamesPendingDrafts (R8-32): a listing that searches names the
// pending drafts whose name holds the text, only those the caller sees, so
// pacto_block_list q never says no match beside a draft pacto_block_drafts
// lists.
func TestBlockListNamesPendingDrafts(t *testing.T) {
	f := newPendingFixture(t)
	m := blockAnswer(t, blockCall(t, f.s, "pacto_block_list", map[string]any{"q": "ORDERS"}))
	ids := map[string]bool{}
	for _, raw := range m["pending"].([]any) {
		ids[raw.(map[string]any)["id"].(string)] = true
	}
	if !ids[f.mine] || !ids[f.theirs] || ids[f.hidden] {
		t.Fatalf("pending = %v (mine %s theirs %s hidden %s)", m["pending"], f.mine, f.theirs, f.hidden)
	}
	if m = blockAnswer(t, blockCall(t, f.s, "pacto_block_list", nil)); m["pending"] != nil {
		t.Fatalf("a listing that does not search names no draft: %v", m)
	}
}
