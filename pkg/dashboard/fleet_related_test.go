package dashboard

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// consumedService is a generated service with at least two consumers.
func consumedService(t *testing.T, q *fleet.Query) string {
	t.Helper()
	l, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Limit: 400})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range l.Entities {
		if r, err := q.Related(fleet.RelatedQuery{Kind: fleet.KindService, Key: e.Key}); err == nil && r.Lists[fleet.RelatedConsumers].Total >= 2 {
			return e.Key
		}
	}
	t.Fatal("no generated service has two consumers")
	return ""
}

func TestFleetRelatedRoute(t *testing.T) {
	q := genQuery(t, 400)
	base := mapServer(t, Options{Fleet: fleetOf(q)})
	svc := consumedService(t, q)
	path := base + "/api/fleet/related?kind=service&key=" + url.QueryEscape(svc)
	var r ProductRelated
	getJSON(t, path, http.StatusOK, &r)
	want, _ := q.Related(fleet.RelatedQuery{Kind: fleet.KindService, Key: svc})
	if r.Entity.Key != svc || len(r.Lists) != len(want.Lists) || r.Meta.Completeness == "" || r.NextCursor != "" ||
		r.Lists[fleet.RelatedConsumers].Total != want.Lists[fleet.RelatedConsumers].Total {
		t.Fatalf("related = %+v", r)
	}
	// One list, page by page, with the cursor each page names.
	var first, second ProductRelated
	getJSON(t, path+"&list=consumers&pageSize=1", http.StatusOK, &first)
	if len(first.Lists) != 1 || len(first.Lists[fleet.RelatedConsumers].Items) != 1 || first.NextCursor == "" {
		t.Fatalf("first page = %+v", first)
	}
	getJSON(t, path+"&list=consumers&pageSize=1&cursor="+first.NextCursor, http.StatusOK, &second)
	a, b := first.Lists[fleet.RelatedConsumers].Items[0].Entity.Key, second.Lists[fleet.RelatedConsumers].Items[0].Entity.Key
	if a >= b {
		t.Errorf("pages = %s then %s, want the next consumer", a, b)
	}
	var full ProductRelated
	getJSON(t, path+"&detail=full&pageSize=2", http.StatusOK, &full)
	if n := len(full.Lists[fleet.RelatedConsumers].Items); n != 2 {
		t.Errorf("detail full consumers = %d, want a page of 2", n)
	}
	expectStatus(t, path+"&list=sources&cursor="+first.NextCursor, http.StatusUnprocessableEntity)
	expectStatus(t, path+"&pageSize=501", http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/fleet/related?kind=service&key=ghost", http.StatusNotFound)
	errBase := mapServer(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return nil, context.Canceled }})
	expectStatus(t, errBase+"/api/fleet/related?kind=service&key=x", http.StatusServiceUnavailable)
}

func TestFleetRelatedUsesViewerSnapshot(t *testing.T) {
	base := mapServer(t, Options{Fleet: fleetOf(viewQuery(t)), View: shopView})
	var r ProductRelated
	getJSON(t, base+"/api/fleet/related?kind=service&key=shop-svc", http.StatusOK, &r)
	if r.Entity.Key != "shop-svc" {
		t.Errorf("shop-svc = %+v", r.Entity)
	}
	expectStatus(t, base+"/api/fleet/related?kind=service&key=secret-svc", http.StatusNotFound)
	denied := mapServer(t, Options{Fleet: fleetOf(viewQuery(t)), View: func(context.Context, *fleet.Query) (*fleet.Query, error) { return nil, context.Canceled }})
	expectStatus(t, denied+"/api/fleet/related?kind=service&key=shop-svc", http.StatusServiceUnavailable)
}

func TestFleetRelatedUnknownKind422(t *testing.T) {
	base := mapServer(t, Options{Fleet: fleetOf(viewQuery(t))})
	expectStatus(t, base+"/api/fleet/related?kind=revision&key=x", http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/fleet/related?kind=service&key=shop-svc&list=users", http.StatusUnprocessableEntity)
}
