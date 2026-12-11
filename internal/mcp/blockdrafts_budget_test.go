//go:build !race

package mcp

import (
	"context"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/blockdraft"
	draftstore "github.com/trianalab/pacto/v4/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// The budget rows are timed without the race detector (budget_scale_test.go).

// TestAgentBudgetBlockDrafts: pacto_block_drafts answers within its row
// at the bound of 500 pending drafts (ten authors of 50), the first and
// the last page of 20, and one draft whole: the listing seeks from today's
// anchor and fetches each draft once per server.
func TestAgentBudgetBlockDrafts(t *testing.T) {
	factor := testutil.BudgetFactor(t)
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
		took := fastestOf(func() {
			res, err := s.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_block_drafts", Arguments: a})
			if err != nil || res.IsError {
				t.Fatalf("%v: %v %s", a, err, contentText(res))
			}
			size = answerBytes(res)
		})
		t.Logf("pacto_block_drafts %v: %v, %d bytes", a, took.Round(time.Millisecond), size)
		if limit := testutil.ScaleBudget(row.ms(3000), factor); took > limit || size > row.Bytes {
			t.Errorf("pacto_block_drafts %v: %v and %d bytes, budget %v (×%.2f) and %d", a, took, size, limit, factor, row.Bytes)
		}
	}
}
