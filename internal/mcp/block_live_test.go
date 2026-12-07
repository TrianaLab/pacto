package mcp

import (
	"context"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestBlockTestLive: over stdio (a BlockMode with Live) pacto_block_test
// runs an adapter's live leg with the binding, values and namespace it is
// given; a server with no cluster of the caller's own (the shared HTTP
// /mcp) answers LiveTestNeedsLocalCredentials, and binding without live
// is refused.
func TestBlockTestLive(t *testing.T) {
	ad := pgBlock(t)
	ad.Kind = block.KindAdapter
	var got block.LiveTest
	k := block.NewKernel(block.Options{Registry: &fakeBlocks{blocks: []block.Block{ad}},
		Live: func(_ context.Context, _ block.Block, lt block.LiveTest) (*adapterkit.LiveReport, error) {
			got = lt
			return &adapterkit.LiveReport{Result: adapterkit.ResultPassed}, nil
		}})
	live := func(ctx context.Context) (context.Context, error) { return ctx, nil }
	stdio := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Live: live}}))
	rep := blockAnswer(t, blockCall(t, stdio, "pacto_block_test", map[string]any{"ref": pgRef, "live": true, "binding": "postgresql@staging", "namespace": "team-shop"}))
	if lv, _ := rep["Live"].(map[string]any); lv["result"] != adapterkit.ResultPassed || got.Binding != "postgresql@staging" || got.Namespace != "team-shop" {
		t.Fatalf("stdio live: %v %+v", rep, got)
	}
	http := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k}}))
	for _, c := range []struct {
		s    *mcpsdk.ClientSession
		args map[string]any
		code refusal.Code
	}{
		{http, map[string]any{"ref": pgRef, "live": true, "binding": "postgresql@staging"}, refusal.LiveTestNeedsLocalCredentials},
		{stdio, map[string]any{"ref": pgRef, "binding": "postgresql@staging"}, refusal.ArgumentInvalid},
		{stdio, map[string]any{"ref": pgRef, "live": true, "binding": "p@s", "values": map[string]any{"team": "x"}}, refusal.ArgumentInvalid},
	} {
		res := blockCall(t, c.s, "pacto_block_test", c.args)
		if r := structuredRefusal(t, res); r == nil || r.Code != c.code {
			t.Errorf("%v: %s", c.args, contentText(res))
		}
	}
}
