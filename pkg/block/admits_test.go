package block

import (
	"reflect"
	"testing"
)

// TestPlanAdmitsTheEntriesItAdds: a service plan names each allow-list
// entry it adds to what its published head admits, with the service the
// entry admits; an entry the head holds and one that does not parse are
// none, and a new service adds every entry it sets.
func TestPlanAdmitsTheEntriesItAdds(t *testing.T) {
	plan := func(name, allow string) Plan {
		k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: obsService(name, allow, "stack")}}, Registry: otlpRegistry()})
		p, _ := k.PlanChange(t.Context(), Change{Kind: KindService, Name: name, Registry: "reg.io/acme"})
		return p
	}
	if got := plan("obs-platform", "payments/checkout, payments/cart@dev, not an entry"); !reflect.DeepEqual(got.Admits, []Admit{{Entry: "payments/cart@dev", Admits: "payments/cart"}}) {
		t.Fatalf("%+v", got.Admits)
	}
	if got := plan("obs-new", "payments/cart"); !reflect.DeepEqual(got.Admits, []Admit{{Entry: "payments/cart", Admits: "payments/cart"}}) {
		t.Fatalf("new: %+v", got.Admits)
	}
	off := Plan{Kind: KindOffering}
	NewKernel(Options{}).planAdmits(t.Context(), &off)
	if off.Admits != nil {
		t.Fatalf("offering: %+v", off.Admits)
	}
}
