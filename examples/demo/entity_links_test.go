package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestEveryEntityLinkResolves (#681: #/teams/storage and
// #/services/payments%2FDeployment%2Fpayments-reconciler opened "not found"):
// every entity of every page kind every fixture serves resolves, in each form
// a dashboard link writes for it, through the one lookup every entity page
// resolves its address by (GET /api/fleet/entities?name=, pkg/fleet
// matchEntityName, ranked by data/api/entity.ts matchName), to itself, and
// its detail answers. The forms are the served href's segment (its key), the
// key as an address carries it (its escaping undone), its label, a service's
// name and a team's one form (data/api/identity.ts teamHref). The link
// builders write only these forms (data/factRows.ts entityHref, held by
// entityLinks.resolve.test.ts).
func TestEveryEntityLinkResolves(t *testing.T) {
	for _, f := range demoFixtures() {
		// ponytail: the large fleet is the long fleet's generator (source_scale.go) run to a thousand services, the same
		// shapes, and every lookup scans it (8 minutes on the host); long walks those shapes whole
		if f.name == "large" {
			continue
		}
		t.Run(f.name, func(t *testing.T) {
			h := bootFixture(t, f).Handler
			for _, kind := range []fleet.EntityKind{fleet.KindService, fleet.KindOwner, fleet.KindDomain, fleet.KindExternal, fleet.KindTarget} {
				for _, e := range servedEntities(t, h, kind) {
					entityLinkIssues(t, h, kind, e)
				}
			}
		})
	}
}

type servedEntity struct {
	Kind  fleet.EntityKind `json:"kind"`
	Key   string           `json:"key"`
	Label string           `json:"label"`
	Href  string           `json:"href"`
}

// servedEntities is every entity of kind the fleet lists, declared and inferred, page by page.
func servedEntities(t *testing.T, h http.Handler, kind fleet.EntityKind) []servedEntity {
	t.Helper()
	var all []servedEntity
	decls := []string{""}
	if kind == fleet.KindService { // only a service is declared or inferred
		decls = append(decls, "inferred")
	}
	for _, decl := range decls {
		for off := 0; ; {
			var page struct {
				Entities   []servedEntity `json:"entities"`
				NextOffset *int           `json:"nextOffset"`
			}
			q := url.Values{"kinds": {string(kind)}, "limit": {"500"}, "offset": {strconv.Itoa(off)}}
			if decl != "" {
				q.Set("declaration", decl)
			}
			getJSON(t, h, "/api/fleet/entities?"+q.Encode(), &page)
			for _, e := range page.Entities {
				if !slices.ContainsFunc(all, func(x servedEntity) bool { return x.Key == e.Key }) {
					all = append(all, e)
				}
			}
			if page.NextOffset == nil || *page.NextOffset <= off {
				break
			}
			off = *page.NextOffset
		}
	}
	return all
}

func entityLinkIssues(t *testing.T, h http.Handler, kind fleet.EntityKind, e servedEntity) {
	t.Helper()
	seg := e.Href[strings.LastIndex(e.Href, "/")+1:]
	if k, err := url.PathUnescape(seg); err != nil || k != e.Key {
		t.Errorf("%s %s: the served href %s names %q, not its key", kind, e.Key, e.Href, k)
	}
	forms := []string{e.Key, fleet.KeyText(e.Key)}
	if e.Label != "" {
		forms = append(forms, e.Label)
	}
	if team, ok := contract.TeamOfKey(e.Key); ok && kind == fleet.KindOwner {
		forms = append(forms, team)
	}
	if kind == fleet.KindService { // a service is linked by its name (entityHref: keyName)
		_, name := fleet.ParseServiceKey(fleet.ServiceKey(e.Key))
		forms = append(forms, name)
	}
	for _, name := range forms {
		var got struct {
			Entities []servedEntity `json:"entities"`
		}
		getJSON(t, h, "/api/fleet/entities?"+url.Values{"name": {name}, "kinds": {string(kind)}, "limit": {"500"}}.Encode(), &got)
		if !slices.ContainsFunc(got.Entities, func(x servedEntity) bool { return x.Key == e.Key }) {
			t.Errorf("%s %s: the link form %q resolves to %v, never to it", kind, e.Key, name, keysOf(got.Entities))
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fleet/entities/"+string(kind)+"?key="+url.QueryEscape(e.Key), nil))
	if rec.Code != http.StatusOK {
		t.Errorf("%s %s: its detail answers %d", kind, e.Key, rec.Code)
	}
}

func keysOf(es []servedEntity) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Key
	}
	return out
}
