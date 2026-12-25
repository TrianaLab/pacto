package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestFleetFactsHandlerReadsRecordsForMetrics: a metric key reads the run
// records (a failing read fails the call, a read answers the metric), a key
// with no metric reads none, and an unknown key is a refused argument.
func TestFleetFactsHandlerReadsRecordsForMetrics(t *testing.T) {
	q := fleet.NewQuery(&fleet.FleetSnapshot{})
	ctx := context.Background()
	boom := errors.New("records unreadable")
	reads := 0
	failing := fleetFactsHandler(q, func(context.Context, *fleet.Query) (*facts.Records, error) { reads++; return nil, boom }, nil)
	if _, _, err := failing(ctx, nil, fleetFactsArgs{Keys: []string{"metric.promotions"}}); !errors.Is(err, boom) {
		t.Fatalf("a failing records read: %v", err)
	}
	if _, _, err := failing(ctx, nil, fleetFactsArgs{Keys: []string{"services"}}); err != nil || reads != 1 {
		t.Fatalf("a key with no metric read the records (%d reads): %v", reads, err)
	}
	ok := fleetFactsHandler(q, func(context.Context, *fleet.Query) (*facts.Records, error) {
		return &facts.Records{Now: time.Now()}, nil
	}, nil)
	if r, _, err := ok(ctx, nil, fleetFactsArgs{Keys: []string{"metric.promotions"}}); err != nil || r == nil {
		t.Fatalf("a metric over read records: %v", err)
	}
	if _, _, err := ok(ctx, nil, fleetFactsArgs{Keys: []string{"no.such.fact"}}); err == nil {
		t.Fatal("an unknown key answered")
	}
}

// TestFleetFactsHandlerReadsLiveForLiveKeys: a live key reads the caller's
// live readers (the dashboard's, dashboard.Server.FactsLive) and answers
// what they hold; a key that reads nothing live never asks; with no reader a
// live key answers unknown.
func TestFleetFactsHandlerReadsLiveForLiveKeys(t *testing.T) {
	q := fleet.NewQuery(&fleet.FleetSnapshot{})
	ctx := context.Background()
	asks := 0
	live := func(context.Context, *fleet.Query) *facts.Live {
		asks++
		return &facts.Live{Drafts: func() ([]facts.Draft, error) { return []facts.Draft{{ID: "d1", Kind: "offering", Name: "pg"}}, nil }}
	}
	h := fleetFactsHandler(q, nil, live)
	r, _, err := h(ctx, nil, fleetFactsArgs{Keys: []string{"drafts.pending"}})
	if err != nil || asks != 1 || !strings.Contains(r.Content[0].(*mcpsdk.TextContent).Text, `"total":1`) {
		t.Fatalf("a live key over the live readers: %d asks, %v", asks, err)
	}
	if _, _, err := h(ctx, nil, fleetFactsArgs{Keys: []string{"services"}}); err != nil || asks != 1 {
		t.Fatalf("a key with nothing live asked the live readers (%d asks): %v", asks, err)
	}
	r, _, err = fleetFactsHandler(q, nil, nil)(ctx, nil, fleetFactsArgs{Keys: []string{"drafts.pending"}})
	if err != nil || !strings.Contains(r.Content[0].(*mcpsdk.TextContent).Text, `"known":false`) {
		t.Fatalf("a live key with no reader: %v", err)
	}
}
