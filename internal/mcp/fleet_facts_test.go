package mcp

import (
	"context"
	"errors"
	"testing"
	"time"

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
	failing := fleetFactsHandler(q, func(context.Context, *fleet.Query) (*facts.Records, error) { reads++; return nil, boom })
	if _, _, err := failing(ctx, nil, fleetFactsArgs{Keys: []string{"metric.promotions"}}); !errors.Is(err, boom) {
		t.Fatalf("a failing records read: %v", err)
	}
	if _, _, err := failing(ctx, nil, fleetFactsArgs{Keys: []string{"services"}}); err != nil || reads != 1 {
		t.Fatalf("a key with no metric read the records (%d reads): %v", reads, err)
	}
	ok := fleetFactsHandler(q, func(context.Context, *fleet.Query) (*facts.Records, error) {
		return &facts.Records{Now: time.Now()}, nil
	})
	if r, _, err := ok(ctx, nil, fleetFactsArgs{Keys: []string{"metric.promotions"}}); err != nil || r == nil {
		t.Fatalf("a metric over read records: %v", err)
	}
	if _, _, err := ok(ctx, nil, fleetFactsArgs{Keys: []string{"no.such.fact"}}); err == nil {
		t.Fatal("an unknown key answered")
	}
}
