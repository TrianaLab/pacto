package fleetsrc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

var costNow = func() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) }

// openCostServer answers an allocation and, when currency is set, the configs.
func openCostServer(t *testing.T, currency, alloc string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/model/getConfigs" && currency != "":
			_, _ = w.Write([]byte(`{"data":{"currencyCode":"` + currency + `"}}`))
		case r.URL.Path == "/allocation" && r.URL.Query().Get("aggregate") == openCostAggregate && r.Header.Get("Authorization") == "Bearer tok":
			_, _ = w.Write([]byte(alloc))
		default:
			http.Error(w, "no", http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestOpenCostAttributesByLabel(t *testing.T) {
	srv := openCostServer(t, "", `{"data":[{"orders/prod/postgresql":{"totalCost":12.5},"__unallocated__/__unallocated__/__unallocated__":{"totalCost":3},"__idle__":{"totalCost":4}}]}`)
	src := NewOpenCostSource(OpenCostSpec{Name: "eu", URL: srv.URL + "/", Currency: "EUR", Token: "tok"}, nil, costNow)
	if src.ID() != "opencost:eu" || src.Kind() != fleet.SourceKindCost {
		t.Fatalf("id %s kind %s", src.ID(), src.Kind())
	}
	col, err := src.Collect(context.Background())
	// one read per window, each figure keeping the window it was read over
	if err != nil || col.State != nil || !col.Advisory || len(col.Spend) != 3*len(fleet.CostWindows) {
		t.Fatalf("collection %+v, %v", col, err)
	}
	got := map[string]fleet.RawSpend{}
	for _, s := range col.Spend {
		if s.Window == "7d" {
			got[s.Service+"|"+s.Environment+"|"+s.Block] = s
		}
	}
	if o := got["orders|prod|postgresql"]; o.Amount != 12.5 || o.Currency != "EUR" || o.Window != "7d" {
		t.Errorf("orders %+v", o)
	}
	if u, ok := got["||"]; !ok || u.Amount != 3 && u.Amount != 4 {
		t.Errorf("unlabelled and idle %+v", got)
	}
}

func TestOpenCostReadsTheReportedCurrency(t *testing.T) {
	srv := openCostServer(t, "USD", `{"data":[{"cart/prod":{"totalCost":1}}]}`)
	col, _ := NewOpenCostSource(OpenCostSpec{Name: "us", URL: srv.URL, Token: "tok"}, srv.Client(), costNow).Collect(context.Background())
	if len(col.Spend) != len(fleet.CostWindows) || col.Spend[2].Window != "90d" || col.Spend[0].Currency != "USD" || col.Spend[0].Service != "cart" || col.Spend[0].Block != "" {
		t.Errorf("spend %+v", col.Spend)
	}
}

func TestOpenCostUnreadIsUnavailable(t *testing.T) {
	bad := openCostServer(t, "", `not json`)
	// An answer cut short of its Content-Length cannot be read.
	cut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte(`{"da`))
	}))
	t.Cleanup(cut.Close)
	for name, spec := range map[string]OpenCostSpec{
		"no currency": {Name: "a", URL: bad.URL},
		"refused":     {Name: "b", URL: bad.URL, Currency: "EUR"},
		"not json":    {Name: "c", URL: bad.URL, Currency: "EUR", Token: "tok"},
		"unreachable": {Name: "d", URL: "http://127.0.0.1:1", Currency: "EUR"},
		"bad url":     {Name: "e", URL: "http://[::1", Currency: "EUR"},
		"cut short":   {Name: "f", URL: cut.URL, Currency: "EUR"},
	} {
		col, err := NewOpenCostSource(spec, nil, costNow).Collect(context.Background())
		if err != nil || col.State == nil || col.State.Status != fleet.SourceUnavailable || col.Spend != nil {
			t.Errorf("%s: %+v, %v", name, col, err)
		}
	}
}
