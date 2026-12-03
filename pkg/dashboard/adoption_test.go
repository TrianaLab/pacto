package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

func adoptionsGet(t *testing.T, opts Options, query string) (int, AdoptionPage) {
	t.Helper()
	rec := httptest.NewRecorder()
	NewServer(opts).APIHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/delivery/adoptions"+query, nil))
	var p AdoptionPage
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return rec.Code, p
}

func anyFleet(context.Context) (*fleet.Query, error) { return nil, errors.New("not read") }

// TestAdoptionsRegisteredWithoutDelivery: a Fleet host without delivery
// serves the route, an unknown empty list that says why; a host without
// Fleet does not.
func TestAdoptionsRegisteredWithoutDelivery(t *testing.T) {
	code, p := adoptionsGet(t, Options{Fleet: anyFleet}, "")
	if code != http.StatusOK || p.Completeness != "unknown" || p.Reason == "" || p.Adoptions == nil || len(p.Adoptions) != 0 {
		t.Fatalf("%d %+v", code, p)
	}
	if code, _ := adoptionsGet(t, Options{}, ""); code != http.StatusNotFound {
		t.Fatalf("no Fleet: %d", code)
	}
}

// TestAdoptionsPagesAndScopes: the list is paged, partial with the unlisted
// named, a scoped dashboard reads only its namespace and a refusal is the
// answer.
func TestAdoptionsPagesAndScopes(t *testing.T) {
	var asked string
	rows := make([]delivery.AdoptionRow, 3)
	for i := range rows {
		rows[i].Object = delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: "shop", Name: string(rune('a' + i))}
	}
	opts := Options{Fleet: anyFleet, DeliveryNamespace: "shop", Adoptions: func(_ *http.Request, ns string) (*delivery.AdoptionList, error) {
		asked = ns
		return &delivery.AdoptionList{Adoptions: rows, Completeness: "partial", Unlisted: []string{"Kustomizations in shop"}}, nil
	}}
	code, p := adoptionsGet(t, opts, "?namespace=other&limit=2")
	if code != http.StatusOK || asked != "shop" || p.Total != 3 || len(p.Adoptions) != 2 || p.NextOffset != 2 || p.Unlisted[0] != "Kustomizations in shop" {
		t.Fatalf("%d %q %+v", code, asked, p)
	}
	if _, p = adoptionsGet(t, opts, "?offset=2"); len(p.Adoptions) != 1 || p.NextOffset != 0 || p.Adoptions[0].Object.Name != "c" {
		t.Fatalf("%+v", p)
	}
	opts.DeliveryNamespace = ""
	if adoptionsGet(t, opts, "?namespace=other"); asked != "other" {
		t.Fatalf("asked %q", asked)
	}
	opts.Adoptions = func(*http.Request, string) (*delivery.AdoptionList, error) {
		return nil, Refuse(http.StatusForbidden, "LoginRequired", "sign in")
	}
	if code, _ := adoptionsGet(t, opts, ""); code != http.StatusForbidden {
		t.Fatalf("refusal: %d", code)
	}
}
