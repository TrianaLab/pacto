package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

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
	if whole["author"] != "local" || whole["actorClass"] != ActorAgent || whole["change"] == nil {
		t.Fatalf("whole = %v", whole)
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

// TestAgentBudgetBlockDrafts: pacto_block_drafts answers within its row
// at the bound of 500 pending drafts (ten authors of 50), the first and
// the last page of 20, and one draft whole: the listing seeks from today's
// anchor and fetches each draft once per server.
func TestAgentBudgetBlockDrafts(t *testing.T) {
	h := testutil.NewReferrersRegistry(testutil.ReferrersOptions{TagsLink: true})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	st, err := draftstore.Open(strings.TrimPrefix(srv.URL, "http://")+"/acme", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i := range draftstore.MaxPending {
		d, err := st.Put(t.Context(), blockdraft.Draft{Kind: block.KindService, Name: "orders", IntentDigest: "sha256:" + strings.Repeat("a", 60) + strconv.Itoa(1000+i),
			Change: block.Change{Kind: block.KindService, Name: "orders", Registry: "reg.io/acme"}, Author: "system:serviceaccount:agents:bot-" + strconv.Itoa(i%10), ActorClass: ActorAgent})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
	}
	slices.Sort(ids)
	slices.Reverse(ids)
	id := ids[0]
	var viewErr error
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: draftServer(t, st, &viewErr)}))
	last := fleet.EncodeCursor(ids[len(ids)-21], 0, fleet.QueryDigest(blockDraftsArgs{pageArgs: pageArgs{PageSize: 20}}))
	row := budgetRow(t, "mcp", "pacto_block_drafts")
	for _, a := range []map[string]any{{}, {"cursor": last}, {"id": id}} {
		var size int
		took := medianOf(func() {
			res, err := s.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_block_drafts", Arguments: a})
			if err != nil || res.IsError {
				t.Fatalf("%v: %v %s", a, err, contentText(res))
			}
			size = answerBytes(res)
		})
		t.Logf("pacto_block_drafts %v: %v, %d bytes", a, took.Round(time.Millisecond), size)
		if limit := row.ms(3000); took > limit || size > row.Bytes {
			t.Errorf("pacto_block_drafts %v: %v and %d bytes, budget %v and %d", a, took, size, limit, row.Bytes)
		}
	}
}
