package mcp

import (
	"context"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// costQuery is a fleet with one EUR and one USD cost source.
func costQuery(t *testing.T) *fleet.Query {
	t.Helper()
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	spend := func(svc string, amount float64, currency string) fleet.RawSpend {
		return fleet.RawSpend{Service: svc, Amount: amount, Currency: currency, Window: "7d", ObservedAt: at}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return at }},
		fleet.NewMemorySource("eu", fleet.SourceKindCost, &fleet.Collection{Advisory: true, Spend: []fleet.RawSpend{spend("a", 1, "EUR"), spend("b", 2, "EUR")}}),
		fleet.NewMemorySource("us", fleet.SourceKindCost, &fleet.Collection{Advisory: true, Spend: []fleet.RawSpend{spend("a", 3, "USD")}}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func TestMCPFleetCostKeepsCurrenciesApart(t *testing.T) {
	var res fleet.CostResult
	decode(t, callHandler(t, fleetCostTool(), fleetCostHandler(costQuery(t)), map[string]any{"by": "environment"}), &res)
	if res.By != fleet.CostByEnvironment || len(res.Items) != 1 || len(res.Items[0].Amounts) != 2 || len(res.Sources) != 2 {
		t.Fatalf("answer %+v", res)
	}
}

func TestMCPFleetCostRefusesABadArgument(t *testing.T) {
	if r := callHandler(t, fleetCostTool(), fleetCostHandler(costQuery(t)), map[string]any{"page_size": -1}); !r.IsError {
		t.Error("a negative page size was answered")
	}
	if _, _, err := fleetCostHandler(costQuery(t))(context.Background(), nil, fleetCostArgs{By: "team"}); err == nil {
		t.Error("an unknown dimension was answered")
	}
}
