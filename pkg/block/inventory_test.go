package block

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

type fakeInventory struct{ got *ListQuery }

func (f fakeInventory) Touched(_ context.Context, q ListQuery) (TouchedPage, error) {
	*f.got = q
	return TouchedPage{Objects: []TouchedObject{{Name: "db", Relation: RelationManaged, Legacy: true}}, Next: "1"}, nil
}

func TestTouchedWithoutInventoryIsPartial(t *testing.T) {
	page, err := NewKernel(Options{}).Touched(context.Background(), ListQuery{Touched: true})
	if err != nil || len(page.Objects) != 0 || page.Partial != "no inventory source is configured" {
		t.Fatalf("%+v %v", page, err)
	}
}

func TestTouchedRelationIsChecked(t *testing.T) {
	_, err := NewKernel(Options{}).Touched(context.Background(), ListQuery{Relation: "owned"})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "relation" {
		t.Fatal(err)
	}
}

func TestTouchedPagesThroughInventory(t *testing.T) {
	var got ListQuery
	k := NewKernel(Options{Inventory: fakeInventory{&got}})
	for _, c := range []struct{ limit, want int }{{0, MaxListPage}, {MaxListPage + 1, MaxListPage}, {3, 3}} {
		page, err := k.Touched(context.Background(), ListQuery{Relation: RelationManaged, Cursor: "c", Limit: c.limit})
		if err != nil || page.Next != "1" || !page.Objects[0].Legacy || got.Limit != c.want || got.Cursor != "c" || got.Relation != RelationManaged {
			t.Fatalf("limit %d: %+v %+v %v", c.limit, got, page, err)
		}
	}
}
