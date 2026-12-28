package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// draftStore is a drafts repository on an in-process registry; fail, when
// set, fails every request it holds for.
func draftStore(t *testing.T, fail func(*http.Request) bool) *draftstore.Store {
	t.Helper()
	h := testutil.NewReferrersRegistry(testutil.ReferrersOptions{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail != nil && fail(r) {
			http.Error(w, "down", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	s, err := draftstore.Open(strings.TrimPrefix(srv.URL, "http://")+"/acme", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// draftServer is an HTTP draft server whose callers see orders and pg, its
// drafts stored in st; viewErr, when set, fails every view.
func draftServer(t *testing.T, st *draftstore.Store, viewErr *error) *BlockMode {
	t.Helper()
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"orders@1": {ResolvedRef: "oci://reg.io/acme/orders:1.0.0@sha256:o"}, "pg@1": {ResolvedRef: pgRef}}})
	f := &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: FleetOptions{
		View: func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) { return q, *viewErr }}}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}}, Registry: &fakeBlocks{blocks: []block.Block{pgBlock(t)}}})
	b := ViewedBlocks(k, f)
	b.Plans, b.Drafts, b.Pending = true, true, st
	return b
}

// pendingFixture is an HTTP draft server whose caller ("local") planned
// the draft mine; bob stored theirs (in the caller's view) and hidden
// (outside it).
type pendingFixture struct {
	s                    *mcpsdk.ClientSession
	st                   *draftstore.Store
	viewErr              error
	mine, theirs, hidden string
	plan                 map[string]any
}

func newPendingFixture(t *testing.T) *pendingFixture {
	t.Helper()
	f := &pendingFixture{st: draftStore(t, nil)}
	f.s = catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: draftServer(t, f.st, &f.viewErr)}))
	f.plan = blockAnswer(t, blockCall(t, f.s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "registry": "reg.io/acme"}))
	d, _ := f.plan["draft"].(map[string]any)
	f.mine, _ = d["id"].(string)
	put := func(name string) string {
		x, err := f.st.Put(t.Context(), blockdraft.Draft{Kind: block.KindService, Name: name, Change: block.Change{Kind: block.KindService, Name: name, Registry: "reg.io/acme"}, Author: "bob"})
		if err != nil {
			t.Fatal(err)
		}
		return x.ID
	}
	f.theirs, f.hidden = put("orders"), put("hidden")
	return f
}

// TestPendingDraftStored: over HTTP a plan is stored as the caller's
// pending draft, named in the plan with its expiry and the command a
// person publishes it with; id reads it whole.
func TestPendingDraftStored(t *testing.T) {
	f := newPendingFixture(t)
	d, _ := f.plan["draft"].(map[string]any)
	accept, _ := d["accept"].(string)
	if f.mine == "" || d["expiresAt"] == nil || !strings.Contains(accept, "pacto block publish --pending "+f.mine) {
		t.Fatalf("plan = %v", f.plan)
	}
	whole := blockAnswer(t, blockCall(t, f.s, "pacto_block_drafts", map[string]any{"id": f.mine}))
	if whole["author"] != "local" || whole["actorClass"] != ActorAgent || whole["change"] == nil || !strings.Contains(accept, whole["acceptCommand"].(string)) {
		t.Fatalf("whole = %v", whole)
	}
	// The listing names the same accept command as the plan and pacto block
	// drafts, one record (cold test r18 R18-6).
	list := blockAnswer(t, blockCall(t, f.s, "pacto_block_drafts", nil))
	for _, raw := range list["drafts"].([]any) {
		if d := raw.(map[string]any); d["id"] == f.mine && d["acceptCommand"] != whole["acceptCommand"] {
			t.Fatalf("listed %v, read whole %v", d["acceptCommand"], whole["acceptCommand"])
		}
	}
}

// TestPendingDraftScratch: over HTTP a new contract from scratch is stored
// as a pending draft a person publishes, as every other start is; over
// stdio the scratch plan stays, its files written beside the caller.
func TestPendingDraftScratch(t *testing.T) {
	st := draftStore(t, nil)
	var viewErr error
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: draftServer(t, st, &viewErr)}))
	scratch := map[string]any{"kind": "service", "name": "ledger", "start": map[string]any{"scratch": map[string]any{}}}
	got := blockAnswer(t, blockCall(t, s, "pacto_block_plan", scratch))
	if got["draft"] == nil || got["intentDigest"] == "" || got["folderOnly"] != nil {
		t.Fatalf("a scratch plan over HTTP: %v", got)
	}
	if ds, err := st.List(t.Context()); err != nil || len(ds) != 1 || ds[0].Name != "ledger" {
		t.Fatalf("a scratch plan stored %+v %v", ds, err)
	}
	local := blockServer(t, true, &echoPlanner{})
	if got := blockAnswer(t, blockCall(t, local, "pacto_block_plan", scratch)); got["intentDigest"] != "sha256:ledger" {
		t.Fatalf("a scratch plan over stdio: %v", got)
	}
}

// TestPendingDraftsPageInTheView: pacto_block_drafts pages the drafts the
// caller's view holds and counts the one it hides.
func TestPendingDraftsPageInTheView(t *testing.T) {
	f := newPendingFixture(t)
	list := blockAnswer(t, blockCall(t, f.s, "pacto_block_drafts", map[string]any{"page_size": 1}))
	drafts, _ := list["drafts"].([]any)
	if len(drafts) != 1 || list["hidden"] != float64(1) || list["nextCursor"] == nil || list["complete"] != true {
		t.Fatalf("first page = %v", list)
	}
	next := blockAnswer(t, blockCall(t, f.s, "pacto_block_drafts", map[string]any{"page_size": 1, "cursor": list["nextCursor"]}))
	if more, _ := next["drafts"].([]any); len(more) != 1 || next["nextCursor"] != nil || next["asOf"] == nil {
		t.Fatalf("second page = %v", next)
	}
}

// TestPendingDraftRefusals: a hidden draft reads and withdraws as a missing
// one, another's draft is not withdrawn, a bad cursor is CursorInvalid, the
// author withdraws their own (then gone) and a view that cannot be read
// fails both tools.
func TestPendingDraftRefusals(t *testing.T) {
	f := newPendingFixture(t)
	for _, c := range []struct {
		tool string
		args map[string]any
		want refusal.Code
	}{
		{"pacto_block_drafts", map[string]any{"id": f.hidden}, refusal.NotFound},
		{"pacto_block_withdraw", map[string]any{"id": f.hidden}, refusal.NotFound},
		{"pacto_block_withdraw", map[string]any{"id": f.theirs}, refusal.NotAllowed},
		{"pacto_block_withdraw", map[string]any{"id": "missing"}, refusal.NotFound},
		{"pacto_block_drafts", map[string]any{"cursor": "bad-page"}, refusal.CursorInvalid},
	} {
		if r := structuredRefusal(t, blockCall(t, f.s, c.tool, c.args)); r == nil || r.Code != c.want {
			t.Errorf("%s %v: %+v, want %s", c.tool, c.args, r, c.want)
		}
	}
	if got := blockAnswer(t, blockCall(t, f.s, "pacto_block_withdraw", map[string]any{"id": f.mine})); got["withdrawn"] != true {
		t.Fatalf("withdraw = %v", got)
	}
	if r := structuredRefusal(t, blockCall(t, f.s, "pacto_block_drafts", map[string]any{"id": f.mine})); r == nil || r.Code != refusal.NotFound {
		t.Fatalf("a withdrawn draft = %+v", r)
	}
	f.viewErr = context.Canceled
	for _, tool := range []string{"pacto_block_drafts", "pacto_block_withdraw"} {
		if res := blockCall(t, f.s, tool, map[string]any{"id": f.theirs}); !res.IsError {
			t.Errorf("%s with a view that cannot be read: %s", tool, contentText(res))
		}
	}
}

// TestPendingDraftStoreFailures: a store that cannot be read fails the
// plan, the listing and the withdraw; with no view every draft is seen.
func TestPendingDraftStoreFailures(t *testing.T) {
	fail, failClose := false, false
	st := draftStore(t, func(r *http.Request) bool {
		return (fail && strings.Contains(r.URL.Path, "/tags/list")) || (failClose && r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, ".closed"))
	})
	b := &BlockMode{Kernel: block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}}}), Plans: true, Drafts: true, Pending: st}
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: b}))
	d, err := st.Put(t.Context(), blockdraft.Draft{Kind: block.KindService, Name: "x", Author: "local", AuthorSource: "local"})
	if err != nil {
		t.Fatal(err)
	}
	if got := blockAnswer(t, blockCall(t, s, "pacto_block_drafts", nil)); len(got["drafts"].([]any)) != 1 {
		t.Fatalf("with no view = %v", got)
	}
	caps := capabilitiesOf(t, Authoring{}, Modes{Blocks: b})
	if authoring, _ := caps["authoring"].([]any); !slices.Contains(authoring, any("pacto_block_withdraw")) {
		t.Errorf("capabilities of a server that stores drafts: %v", caps["authoring"])
	}
	tools := listTools(t, mustNew("test", Authoring{}, Modes{Blocks: b}))
	if a := tools["pacto_block_plan"].Annotations; a.ReadOnlyHint || !strings.Contains(tools["pacto_block_plan"].Description, "pacto_block_withdraw") {
		t.Errorf("pacto_block_plan on a server that stores drafts: %+v %s", a, tools["pacto_block_plan"].Description)
	}
	fail = true
	for tool, args := range map[string]map[string]any{
		"pacto_block_plan":     {"kind": "service", "name": "x"},
		"pacto_block_drafts":   nil,
		"pacto_block_withdraw": {"id": d.ID},
	} {
		if res := blockCall(t, s, tool, args); !res.IsError {
			t.Errorf("%s with a store that cannot be read: %s", tool, contentText(res))
		}
	}
	fail, failClose = false, true
	// the caller wrote the draft, so the withdraw reaches the store and fails there, never at MayWithdraw
	if res := blockCall(t, s, "pacto_block_withdraw", map[string]any{"id": d.ID}); !storeError(t, res) {
		t.Errorf("a withdraw the registry refuses fails as the store's error: %s", contentText(res))
	}
	failClose = false
	bad := "x"
	if res := blockCall(t, s, "pacto_block_drafts", map[string]any{"page_size": 9999, "cursor": bad}); !res.IsError {
		t.Errorf("a page past the bound: %s", contentText(res))
	}
}

// storeError says res failed as the draft store's own error (CallFailed), never a refusal before it.
func storeError(t *testing.T, res *mcpsdk.CallToolResult) bool {
	r := structuredRefusal(t, res)
	return res.IsError && r != nil && r.Code == refusal.CallFailed
}

// TestHeldWriteOutlivesTheSession (cold test r14): over stdio a publish or
// preview that needs a person is kept as a pending draft when the server
// stores them, so a session that ends leaves it for the person, as a
// dashboard proposal does; a store that fails says the plan lasts the
// session only, and a held preview names pacto block preview.
func TestHeldWriteOutlivesTheSession(t *testing.T) {
	st := draftStore(t, nil)
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}}})
	held := block.Plan{Kind: block.KindService, Name: "orders", IntentDigest: "sha256:held", NeedsPerson: []refusal.Code{refusal.DestructiveNeedsPerson},
		Change: block.Change{Kind: block.KindService, Name: "orders"}}
	session := func(pending *draftstore.Store) *mcpsdk.ClientSession {
		plans := &blockPlans{plans: map[string]block.Plan{}}
		plans.put("local", held)
		server := newBareServer("test", mcpsdk.ServerOptions{})
		registerBlockTools(server, &BlockMode{Kernel: k, Writes: true, Pending: pending}, plans)
		return catalogSession(t, server)
	}
	m := blockAnswer(t, blockCall(t, session(st), "pacto_block_publish", map[string]any{"intent_digest": "sha256:held", "on_behalf_of": "ana"}))
	p, _ := m["pending"].(map[string]any)
	if m["written"] != true || m["published"] != false || p == nil || !strings.Contains(p["publish"].(string), "pacto block publish --pending "+p["id"].(string)) {
		t.Fatalf("%v", m)
	}
	// R8-32 (RC18): the decision prepared for the person names the command pending.publish names, never plan.json
	if d := m["prepareDecision"].(string); !strings.Contains(d, p["publish"].(string)) || strings.Contains(d, "plan.json") {
		t.Fatalf("prepareDecision %q names another next than pending.publish %q", d, p["publish"])
	}
	// The session is gone; the person still finds the draft.
	all, err := st.List(t.Context())
	if err != nil || len(all) != 1 || all[0].IntentDigest != "sha256:held" || all[0].ActorClass != ActorAgent {
		t.Fatalf("%+v %v", all, err)
	}
	m = blockAnswer(t, blockCall(t, session(unreachableDrafts(t)), "pacto_block_publish",
		map[string]any{"intent_digests": []any{"sha256:held"}, "on_behalf_of": "ana", "preview": map[string]any{}}))
	if m["pendingUnstored"] == nil || m["pending"] != nil || !strings.Contains(m["prepareDecision"].(string), "pacto block preview --plan plan.json") {
		t.Fatalf("%v", m)
	}
}

// TestTokenCallerDoesNotWithdrawALocalDraft (sec-c SEC-C3-AGENT-02): over
// the shared /mcp a token or reviewed caller is refused NotAllowed on a
// draft pacto block publish --draft wrote (author "local", source local),
// and the draft stays pending.
func TestTokenCallerDoesNotWithdrawALocalDraft(t *testing.T) {
	st := draftStore(t, nil)
	var viewErr error
	b := draftServer(t, st, &viewErr)
	d, err := st.Put(t.Context(), blockdraft.Draft{Kind: block.KindService, Name: "orders", Change: block.Change{Kind: block.KindService, Name: "orders", Registry: "reg.io/acme"},
		Author: "local", AuthorSource: "local", ActorClass: ActorAgent})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		ctx context.Context
		req *mcpsdk.CallToolRequest
	}{
		{t.Context(), &mcpsdk.CallToolRequest{Extra: &mcpsdk.RequestExtra{TokenInfo: &auth.TokenInfo{UserID: "mallory"}}}},
		{WithCaller(t.Context(), "mallory"), &mcpsdk.CallToolRequest{}},
	} {
		_, _, err := blockWithdraw(c.ctx, c.req, b, blockWithdrawArgs{ID: d.ID})
		if r, ok := refusal.As(err); !ok || r.Code != refusal.NotAllowed {
			t.Fatalf("a remote caller withdrew a local draft: %v", err)
		}
	}
	if got, err := st.Get(t.Context(), d.ID); err != nil || got.ID != d.ID {
		t.Fatalf("the local draft is gone: %+v %v", got, err)
	}
}
