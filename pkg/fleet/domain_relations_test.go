package fleet

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

// TestDomainRelations: orders and payments (shop) call ledger (money);
// orders calling payments stays inside shop. gw, with no domain, calls
// orders; orders calls web (front) with no contract declaring it, a
// problem. shop's services are owned by teams a and b; the inferred cart
// carries no team.
func TestDomainRelations(t *testing.T) {
	svcs := append(slices.Clone(mapServices), mapSvc{name: "gw", deps: []string{"orders"}}, mapSvc{name: "web", domain: "front"})
	q := mapFleet(t, svcs,
		[]RawTarget{mapTarget("shop", "orders", "prod"), mapTarget("front", "web", "prod")},
		seen(wid("", "shop", "orders", "prod"), wid("", "front", "web", "prod"), time.Minute))

	shop := q.DomainRelations("shop")
	want := DomainRelations{
		Callers: []DomainLink{{Label: "No domain", Dependencies: 1}},
		Callees: []DomainLink{{Domain: "money", Label: "money", Dependencies: 2}, {Domain: "front", Label: "front", Dependencies: 1, Problems: 1}},
		Teams:   []DomainTeam{{Owner: "team:a", Label: "a", Services: 1}, {Owner: "team:b", Label: "b", Services: 1}},
	}
	if !reflect.DeepEqual(shop, want) {
		t.Errorf("shop: %+v", shop)
	}
	// The domain page carries them.
	d, err := q.EntityDetail(KindDomain, "shop")
	if err != nil || !reflect.DeepEqual(d.Domain.Relations, want) {
		t.Errorf("detail: %v %+v", err, d)
	}
	money := q.DomainRelations("money")
	if len(money.Callers) != 1 || money.Callers[0] != (DomainLink{Domain: "shop", Label: "shop", Dependencies: 2}) || len(money.Callees) != 0 {
		t.Errorf("money: %+v", money)
	}
	// A domain Pacto cannot tell names itself on the other side.
	q.snap.Services[NewServiceKey("gw")].BusinessDomainUnknown = true
	if c := q.DomainRelations("shop").Callers; len(c) != 1 || c[0].Label != "Domain unknown" || c[0].Domain != "" {
		t.Errorf("unknown: %+v", c)
	}
	// Services no team owns are named so.
	if tm := q.DomainRelations("front").Teams; len(tm) != 1 || tm[0] != (DomainTeam{Label: "No identified owner", Services: 1}) {
		t.Errorf("front teams: %+v", tm)
	}
	if none := q.DomainRelations("nowhere"); len(none.Callers)+len(none.Callees)+len(none.Teams) != 0 {
		t.Errorf("unknown domain: %+v", none)
	}
}
