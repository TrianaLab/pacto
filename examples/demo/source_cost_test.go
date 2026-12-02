package main

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestDemoCostTwoCurrencies: the demo's cost answer keeps EUR and USD apart,
// attributes spend to the labelled services and names the unattributed and
// idle spend.
func TestDemoCostTwoCurrencies(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	res, err := q.Cost(fleet.CostQuery{By: fleet.CostByEnvironment})
	if err != nil {
		t.Fatal(err)
	}
	if res.Completeness != fleet.CompletenessComplete || len(res.Sources) != 2 || len(res.Idle) != 2 || len(res.Unattributed) != 0 {
		t.Fatalf("cost answer %+v", res)
	}
	for _, r := range res.Items {
		if r.Key == "staging" && (len(r.Amounts) != 1 || r.Amounts[0].Currency != "USD") {
			t.Errorf("staging %+v", r)
		}
	}
	bySvc, _ := q.Cost(fleet.CostQuery{})
	if len(bySvc.Unattributed) != 1 || bySvc.Unattributed[0].Currency != "EUR" || bySvc.Total < 5 {
		t.Errorf("by service %+v", bySvc)
	}
}
