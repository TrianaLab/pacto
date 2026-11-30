package dashboard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

func TestParseBadgeOptIn(t *testing.T) {
	in, err := ParseBadgeOptIn([]string{"team:billing", "dri:ana", "service:invoices"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		owner, service string
		want           bool
	}{
		{"team:billing", "web", true}, {"dri:ana", "web", true}, {"", "invoices", true},
		{"team:payments", "web", false}, {"", "web", false}, {"", "team:billing", false},
	} {
		if got := in(c.owner, c.service); got != c.want {
			t.Errorf("%q %q = %v", c.owner, c.service, got)
		}
	}
	for _, bad := range []string{"billing", "team:", "service:", "group:x", "service: x", "team: x", ""} {
		if _, err := ParseBadgeOptIn([]string{bad}); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// badgeFleet is invoices, owned by billing, signed from acme/invoices.
func badgeFleet(t *testing.T) *fleet.Query {
	t.Helper()
	c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: "invoices", Version: "1.0.0", Owner: contract.Owner{Team: "billing"}}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{},
		fleet.NewMemorySource("local", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{{
			Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: "ghcr.io/acme", Digest: validDigest("d")}}}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func badgeGet(o Options, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	NewServer(o).APIHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestBadgeRouteServesOptedIn(t *testing.T) {
	q := badgeFleet(t)
	o := Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Badges: []string{"team:billing"}}
	rec := badgeGet(o, "/badge/invoices/completeness.svg")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/svg+xml" || !strings.Contains(body, "<title>completeness: ") || !strings.HasPrefix(body, "<svg") {
		t.Fatalf("%d %v %s", rec.Code, rec.Header(), body)
	}
	missing := badgeGet(o, "/badge/no-such-service/ci-plan.svg")
	for _, path := range []string{"/badge/invoices/coverage.svg", "/badge/invoices/ci-plan", "/badge/invoices/ci-plan.png"} {
		got := badgeGet(o, path)
		if got.Code != http.StatusNotFound || got.Body.String() != missing.Body.String() || got.Header().Get("Content-Type") != missing.Header().Get("Content-Type") {
			t.Errorf("%s: %d %q", path, got.Code, got.Body.String())
		}
	}
	other := o
	other.Badges = []string{"team:payments"}
	if got := badgeGet(other, "/badge/invoices/ci-plan.svg"); got.Code != http.StatusNotFound || got.Body.String() != missing.Body.String() {
		t.Errorf("not opted in: %d", got.Code)
	}
}

func TestBadgeRouteAbsentWithoutOptIn(t *testing.T) {
	q := badgeFleet(t)
	for _, badges := range [][]string{nil, {"nonsense"}} {
		o := Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Badges: badges, UI: testUI()}
		if rec := badgeGet(o, "/badge/invoices/ci-plan.svg"); strings.HasPrefix(rec.Body.String(), "<svg") {
			t.Errorf("%v served a badge", badges)
		}
	}
}

func TestBadgeRouteUnavailableIs503(t *testing.T) {
	for name, o := range map[string]Options{
		"error": {Fleet: func(context.Context) (*fleet.Query, error) { return nil, errors.New("down") }},
		"nil":   {Fleet: func(context.Context) (*fleet.Query, error) { return nil, nil }},
		"view":  {Fleet: func(context.Context) (*fleet.Query, error) { return badgeFleet(t), nil }, View: func(context.Context, *fleet.Query) (*fleet.Query, error) { return nil, errors.New("no review") }},
	} {
		o.Badges = []string{"service:invoices"}
		if rec := badgeGet(o, "/badge/invoices/ci-plan.svg"); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
}

// TestRenderBadgeTones: each tone has its fill, unknown is never the green
// one and the reason is escaped into the title and the aria-label.
func TestRenderBadgeTones(t *testing.T) {
	green := badgeFill[fleet.BadgeToneOK]
	for _, tone := range []string{fleet.BadgeToneOK, fleet.BadgeToneErr, fleet.BadgeToneNeutral, fleet.BadgeToneUnknown} {
		svg := string(renderBadge(fleet.BadgeValue{Word: "w", Tone: tone, Text: "ci plan", Reason: `a <b> & "c"`}))
		if !strings.Contains(svg, `fill="`+badgeFill[tone]+`"`) || !strings.Contains(svg, "<title>ci plan: w, a &lt;b&gt; &amp; &#34;c&#34;</title>") ||
			!strings.Contains(svg, `aria-label="ci plan: w, a &lt;b&gt; &amp; &#34;c&#34;"`) {
			t.Errorf("%s: %s", tone, svg)
		}
		if tone != fleet.BadgeToneOK && strings.Contains(svg, green) {
			t.Errorf("%s uses the green fill", tone)
		}
	}
}
