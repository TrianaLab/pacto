package block

import (
	"context"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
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

// objectsInventory answers its objects as one page.
type objectsInventory []TouchedObject

func (o objectsInventory) Touched(context.Context, ListQuery) (TouchedPage, error) {
	return TouchedPage{Objects: append([]TouchedObject{}, o...)}, nil
}

// TestTouchedNarrowedByTextEnvironmentAndInstallation: q keeps the objects
// whose name holds it, ignoring case, environment those labelled with it,
// and another installation lists nothing and says why (A38).
func TestTouchedNarrowedByTextEnvironmentAndInstallation(t *testing.T) {
	k := NewKernel(Options{Inventory: objectsInventory{{Name: "orders-db", Environment: "prod"}, {Name: "orders-cache", Environment: "dev"}, {Name: "billing", Environment: "prod"}}})
	for _, c := range []struct {
		q    ListQuery
		want []string
	}{{ListQuery{Q: "ORDERS"}, []string{"orders-db", "orders-cache"}}, {ListQuery{Environment: "prod"}, []string{"orders-db", "billing"}},
		{ListQuery{Q: "orders", Environment: "prod"}, []string{"orders-db"}}} {
		page, err := k.Touched(context.Background(), c.q)
		var got []string
		for _, o := range page.Objects {
			got = append(got, o.Name)
		}
		if err != nil || strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%+v: %v %v", c.q, got, err)
		}
	}
	if page, err := k.Touched(context.Background(), ListQuery{Installation: "eu-child"}); err != nil || len(page.Objects) != 0 || page.Partial != noFederation {
		t.Errorf("installation: %+v %v", page, err)
	}
}

// TestListQueryNamed: a lister filters an entry by its name before it reads
// the block, ignoring case (unified audit U51).
func TestListQueryNamed(t *testing.T) {
	if q := (ListQuery{Q: "Pay"}); !q.Named("payments-api") || q.Named("orders") {
		t.Fatal("Named must match the name's text, ignoring case")
	}
}
