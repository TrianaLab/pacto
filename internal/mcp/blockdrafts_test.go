package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/blockdraft"
	draftstore "github.com/trianalab/pacto/v4/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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

// TestPendingDraftLifecycle: over HTTP a plan is stored as the caller's
// pending draft; pacto_block_drafts lists it and hides another's draft
// outside the caller's view; id reads it whole; the author withdraws their
// own and nobody else's; a withdrawn draft is gone.
func TestPendingDraftLifecycle(t *testing.T) {
	st := draftStore(t, nil)
	var viewErr error
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: draftServer(t, st, &viewErr)}))
	plan := blockAnswer(t, blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "registry": "reg.io/acme"}))
	d, _ := plan["draft"].(map[string]any)
	id, _ := d["id"].(string)
	if id == "" || d["expiresAt"] == nil || !strings.Contains(d["accept"].(string), "pacto block publish --pending "+id) {
		t.Fatalf("plan = %v", plan)
	}
	ctx := t.Context()
	theirs, err := st.Put(ctx, blockdraft.Draft{Kind: block.KindService, Name: "orders", Change: block.Change{Kind: block.KindService, Name: "orders", Registry: "reg.io/acme"}, Author: "bob"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Put(ctx, blockdraft.Draft{Kind: block.KindService, Name: "hidden", Change: block.Change{Kind: block.KindService, Name: "hidden", Registry: "reg.io/acme"}, Author: "bob"}); err != nil {
		t.Fatal(err)
	}
	list := blockAnswer(t, blockCall(t, s, "pacto_block_drafts", map[string]any{"page_size": 1}))
	drafts, _ := list["drafts"].([]any)
	if len(drafts) != 1 || list["hidden"] != float64(1) || list["nextCursor"] == nil || list["complete"] != true || list["asOf"] == nil {
		t.Fatalf("first page = %v", list)
	}
	next := blockAnswer(t, blockCall(t, s, "pacto_block_drafts", map[string]any{"page_size": 1, "cursor": list["nextCursor"]}))
	if more, _ := next["drafts"].([]any); len(more) != 1 || next["nextCursor"] != nil {
		t.Fatalf("second page = %v", next)
	}
	whole := blockAnswer(t, blockCall(t, s, "pacto_block_drafts", map[string]any{"id": id}))
	if whole["author"] != "local" || whole["actorClass"] != ActorAgent || whole["change"] == nil {
		t.Fatalf("whole = %v", whole)
	}
	all, _ := st.List(ctx)
	hiddenID := ""
	for _, x := range all {
		if x.Name == "hidden" {
			hiddenID = x.ID
		}
	}
	for args, want := range map[string]refusal.Code{
		"pacto_block_drafts " + hiddenID:     refusal.NotFound,
		"pacto_block_withdraw " + hiddenID:   refusal.NotFound,
		"pacto_block_withdraw " + theirs.ID:  refusal.NotAllowed,
		"pacto_block_withdraw missing":       refusal.NotFound,
		"pacto_block_drafts cursor:bad-page": refusal.CursorInvalid,
	} {
		tool, arg, _ := strings.Cut(args, " ")
		in := map[string]any{"id": arg}
		if c, ok := strings.CutPrefix(arg, "cursor:"); ok {
			in = map[string]any{"cursor": c}
		}
		if r := structuredRefusal(t, blockCall(t, s, tool, in)); r == nil || r.Code != want {
			t.Errorf("%s: %+v, want %s", args, r, want)
		}
	}
	if got := blockAnswer(t, blockCall(t, s, "pacto_block_withdraw", map[string]any{"id": id})); got["withdrawn"] != true {
		t.Fatalf("withdraw = %v", got)
	}
	if r := structuredRefusal(t, blockCall(t, s, "pacto_block_drafts", map[string]any{"id": id})); r == nil || r.Code != refusal.NotFound {
		t.Fatalf("a withdrawn draft = %+v", r)
	}
	viewErr = context.Canceled
	for _, tool := range []string{"pacto_block_drafts", "pacto_block_withdraw"} {
		if res := blockCall(t, s, tool, map[string]any{"id": theirs.ID}); !res.IsError {
			t.Errorf("%s with a view that cannot be read: %s", tool, contentText(res))
		}
	}
}

// TestPendingDraftStoreFailures: a store that cannot be read fails the
// plan, the listing and the withdraw; with no view every draft is seen.
func TestPendingDraftStoreFailures(t *testing.T) {
	fail, failClose := false, false
	st := draftStore(t, func(r *http.Request) bool {
		return (fail && strings.Contains(r.URL.Path, "/tags/list")) || (failClose && r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/manifests/closed-"))
	})
	b := &BlockMode{Kernel: block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}}}), Plans: true, Drafts: true, Pending: st}
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: b}))
	d, err := st.Put(t.Context(), blockdraft.Draft{Kind: block.KindService, Name: "x", Author: "local"})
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
	if res := blockCall(t, s, "pacto_block_withdraw", map[string]any{"id": d.ID}); !res.IsError {
		t.Errorf("a withdraw the registry refuses: %s", contentText(res))
	}
	failClose = false
	bad := "x"
	if res := blockCall(t, s, "pacto_block_drafts", map[string]any{"page_size": 9999, "cursor": bad}); !res.IsError {
		t.Errorf("a page past the bound: %s", contentText(res))
	}
}
