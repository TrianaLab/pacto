package fleet_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestEveryListOrderIsTotal: every paged list answers in one order, so
// walking it a page at a time reads each item once and in the order of one
// big page, on a generated fleet where many items share their sort keys
// (same severity, category, code and count).
func TestEveryListOrderIsTotal(t *testing.T) {
	q := scaleQuery(t, 150)
	const size = 37
	walk := func(name string, page func(offset, limit int) ([]string, int)) {
		t.Helper()
		collect := func(step int) []string {
			var out []string
			for {
				items, total := page(len(out), step)
				out = append(out, items...)
				if len(items) == 0 || len(out) >= total {
					return out
				}
			}
		}
		all := collect(5000)
		if again := collect(5000); !slices.Equal(all, again) {
			t.Fatalf("%s: two calls answered in other orders", name)
		}
		if len(all) < 2*size {
			t.Fatalf("%s: the fixture must hold more than two pages, got %d", name, len(all))
		}
		walked := collect(size)
		if !slices.Equal(walked, all) {
			t.Fatalf("%s: a page walk differs from one page", name)
		}
		seen := map[string]bool{}
		for _, k := range walked {
			if seen[k] {
				t.Fatalf("%s: %s twice", name, k)
			}
			seen[k] = true
		}
	}
	walk("status", func(offset, limit int) ([]string, int) {
		res := q.Status(fleet.StatusQuery{Offset: offset, Limit: limit})
		var out []string
		for _, it := range res.Items {
			out = append(out, it.Kind+"|"+it.Name+"|"+it.Code+"|"+it.Reason)
		}
		return out, res.Total
	})
	walk("attention", func(offset, limit int) ([]string, int) {
		res, err := q.Attention(fleet.AttentionFilter{Offset: offset, Limit: min(limit, fleet.MaxAttentionLimit)})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range res.Items {
			out = append(out, fmt.Sprint(it.Entity.Kind, "|", it.Entity.Key, "|", it.Code, "|", it.Reason))
		}
		return out, res.Total
	})
	for _, sort := range []string{"", fleet.SortName, fleet.SortHealth, fleet.SortServices, fleet.SortNonCompliant} {
		walk("entities sort="+sort, func(offset, limit int) ([]string, int) {
			res, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService, fleet.KindOwner, fleet.KindDomain}, Sort: sort, Offset: offset, Limit: min(limit, fleet.MaxEntityLimit)})
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, e := range res.Entities {
				out = append(out, string(e.Kind)+"|"+e.Key)
			}
			return out, res.Total
		})
	}
}

// TestStatusPagesAndTiesByKind: a status page starts at its offset and says
// whether more follow; two items equal but for their kind order by kind.
func TestStatusPagesAndTiesByKind(t *testing.T) {
	q := scaleQuery(t, 400)
	all := q.Status(fleet.StatusQuery{Limit: 5000})
	page := q.Status(fleet.StatusQuery{Offset: 3, Limit: 2})
	if !slices.Equal(page.Items, all.Items[3:5]) || !page.Truncated || page.Total != all.Total {
		t.Fatalf("page at 3: %+v", page)
	}
	last := q.Status(fleet.StatusQuery{Offset: all.Total - 1, Limit: 5})
	if len(last.Items) != 1 || last.Truncated {
		t.Fatalf("last page: %+v", last)
	}
	if past := q.Status(fleet.StatusQuery{Offset: all.Total + 9, Limit: 5}); len(past.Items) != 0 || past.Truncated {
		t.Fatalf("past the end: %+v", past)
	}
	for i := 1; i < len(all.Items); i++ {
		a, b := all.Items[i-1], all.Items[i]
		if a.Code == b.Code && a.Name == b.Name && a.Kind > b.Kind {
			t.Fatalf("ties not ordered by kind: %+v before %+v", a, b)
		}
	}
}
