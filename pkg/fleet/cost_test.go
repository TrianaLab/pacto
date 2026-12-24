package fleet

import (
	"context"
	"math"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"testing"
)

// costSnap is ordersFleet with two cost sources, one per currency, and an
// unread third.
func costSnap(t *testing.T) *FleetSnapshot {
	t.Helper()
	at := fixedNow()
	eur := []RawSpend{
		{Service: "orders", Environment: "prod", Block: "postgresql", Amount: 30, Currency: "EUR", Window: "7d", ObservedAt: at},
		{Service: "orders", Environment: "staging", Amount: 5, Currency: "EUR", Window: "7d", ObservedAt: at},
		{Service: "postgresql", Environment: "prod", Amount: 12, Currency: "EUR", Window: "7d", ObservedAt: at},
		{Service: "ghost", Amount: 7, Currency: "EUR", Window: "7d", ObservedAt: at},
		{Idle: true, Amount: 9, Currency: "EUR", Window: "7d", ObservedAt: at},
		{Service: "orders", Amount: 1, Currency: "eur", ObservedAt: at},
		{Service: "orders", Amount: math.NaN(), Currency: "EUR", ObservedAt: at},
	}
	usd := []RawSpend{{Service: "orders", Environment: "prod", Amount: 40, Currency: "USD", Window: "7d", ObservedAt: at},
		{Service: "orders", Environment: "prod", Amount: 170, Currency: "USD", Window: "30d", ObservedAt: at}}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow},
		NewMemorySource("oci", "oci", ordersFleet()),
		NewMemorySource("opencost:eu", SourceKindCost, &Collection{Advisory: true, Spend: eur}),
		NewMemorySource("opencost:us", SourceKindCost, &Collection{Advisory: true, Spend: usd}),
		NewMemorySource("opencost:down", SourceKindCost, &Collection{Advisory: true, State: &SourceState{Status: SourceUnavailable}}))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestCostNeverSumsAcrossCurrencies(t *testing.T) {
	snap := costSnap(t)
	if snap.Completeness != CompletenessComplete {
		t.Errorf("an unread cost source made the contracts partial: %s", snap.Completeness)
	}
	res, err := NewQuery(snap).Cost(CostQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if res.By != CostByService || res.Total != 2 || res.Completeness != CompletenessPartial || res.Managed != ManagedCostUnknown {
		t.Fatalf("answer %+v", res)
	}
	orders := res.Items[0]
	if len(orders.Amounts) != 2 || orders.Amounts[0] != (CostAmount{"EUR", 35}) || orders.Amounts[1] != (CostAmount{"USD", 40}) {
		t.Errorf("orders = %+v, want EUR 35 and USD 40 apart", orders)
	}
	if len(res.Unattributed) != 1 || res.Unattributed[0] != (CostAmount{"EUR", 7}) || len(res.Idle) != 1 || res.Idle[0].Amount != 9 {
		t.Errorf("unattributed %+v idle %+v", res.Unattributed, res.Idle)
	}
	// Allocated sums every row, a page of one included, per currency: the lens's figure is never a page's sum
	paged, _ := NewQuery(snap).Cost(CostQuery{Limit: 1})
	if len(paged.Items) != 1 || len(paged.Allocated) != 2 || paged.Allocated[0] != (CostAmount{"EUR", 47}) || paged.Allocated[1] != (CostAmount{"USD", 40}) {
		t.Errorf("allocated %+v over a page of %d", paged.Allocated, len(paged.Items))
	}
}

func TestCostNeverSumsAcrossWindows(t *testing.T) {
	q := NewQuery(costSnap(t))
	res, err := q.Cost(CostQuery{Window: "30d"})
	if err != nil || res.Window != "30d" || res.Total != 1 || res.Items[0].Amounts[0] != (CostAmount{"USD", 170}) {
		t.Fatalf("30d answer %+v, %v", res, err)
	}
	if res, _ := q.Cost(CostQuery{}); res.Window != "7d" {
		t.Errorf("default window %q, want 7d", res.Window)
	}
	if _, err := q.Cost(CostQuery{Window: "1y"}); err == nil {
		t.Error("an unknown window was answered")
	}
}

func TestCostNamesEverySourceAndDropsInvalid(t *testing.T) {
	snap := costSnap(t)
	res, _ := NewQuery(snap).Cost(CostQuery{})
	if len(res.Sources) != 3 || res.Sources[0].ID != "opencost:down" || res.Sources[0].Status != SourceUnavailable ||
		len(res.Sources[1].Currencies) != 1 || res.Sources[1].Currencies[0] != "EUR" || res.Sources[1].Window != "7d" {
		t.Errorf("sources %+v", res.Sources)
	}
	if !hasLimitation(snap.Limitations, LimitationSpendInvalid) {
		t.Errorf("the lower-case currency and NaN figures were kept: %+v", snap.Limitations)
	}
}

func TestCostGroupsByEveryDimension(t *testing.T) {
	q := NewQuery(costSnap(t))
	for by, want := range map[string]string{CostByOwner: "", CostByOffering: "postgresql", CostByEnvironment: "prod"} {
		res, err := q.Cost(CostQuery{By: by, Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		if want != "" && res.Items[0].Key != want || !res.Truncated && by != CostByOwner {
			t.Errorf("%s: %+v", by, res)
		}
	}
	if res, _ := q.Cost(CostQuery{By: CostByOffering}); !hasCostRow(res.Items, "no offering", true) {
		t.Errorf("no unknown offering bucket: %+v", res.Items)
	}
	if res, _ := q.Cost(CostQuery{By: CostByEnvironment}); !hasCostRow(res.Items, "no environment", true) {
		t.Errorf("no unknown environment bucket: %+v", res.Items)
	}
	if res, _ := q.Cost(CostQuery{By: CostByOwner}); !hasCostRow(res.Items, "unowned", true) {
		t.Errorf("owner rows %+v", res.Items)
	}
	if _, err := q.Cost(CostQuery{By: "team"}); err == nil {
		t.Error("an unknown dimension was answered")
	}
}

func TestCostByOwnerAndComplete(t *testing.T) {
	at := fixedNow()
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("oci", "oci", ordersFleet()),
		NewMemorySource("opencost:eu", SourceKindCost, &Collection{Advisory: true,
			Spend: []RawSpend{{Service: "orders", Amount: 3, Currency: "EUR", Window: "7d", ObservedAt: at}}}))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range snap.Services {
		s.Owner = contract.Owner{Team: "checkout"}
	}
	res, _ := NewQuery(snap).Cost(CostQuery{By: CostByOwner})
	if res.Completeness != CompletenessComplete || len(res.Items) != 1 || res.Items[0].Unknown || res.Items[0].Key == "unowned" {
		t.Errorf("owner answer %+v", res)
	}
}

func TestCostEmptyWithoutSource(t *testing.T) {
	res, _ := NewQuery(buildSnap(t, ordersFleet())).Cost(CostQuery{})
	if res.Completeness != CompletenessEmpty || len(res.Items) != 0 || len(res.Sources) != 0 {
		t.Errorf("no cost source: %+v", res)
	}
}

func TestCostRestrictedDropsHiddenSpend(t *testing.T) {
	q := NewQuery(costSnap(t)).Restrict(func(string, string) bool { return false }, nil)
	res, _ := q.Cost(CostQuery{})
	if len(res.Unattributed) != 0 || len(res.Idle) != 0 {
		t.Errorf("a restricted reader saw unattributed or idle spend: %+v", res)
	}
}

func hasCostRow(rows []CostRow, key string, unknown bool) bool {
	for _, r := range rows {
		if r.Key == key && r.Unknown == unknown {
			return true
		}
	}
	return false
}

// TestCostOwnersKeepsTheirServicesOnly: a team filter keeps its services'
// spend and leaves out what names no service (unattributed and idle).
func TestCostOwnersKeepsTheirServicesOnly(t *testing.T) {
	snap := costSnap(t)
	for _, s := range snap.Services {
		if s.Name == "orders" {
			s.Owner = contract.Owner{Team: "checkout"}
		}
	}
	q := NewQuery(snap)
	res, _ := q.Cost(CostQuery{Owners: []string{"checkout"}})
	if len(res.Items) != 1 || res.Unattributed != nil || res.Idle != nil {
		t.Errorf("checkout's spend = %+v", res)
	}
	if res, _ := q.Cost(CostQuery{Owners: []string{"nobody"}}); len(res.Items) != 0 {
		t.Errorf("a team with no service has spend %+v", res.Items)
	}
}
