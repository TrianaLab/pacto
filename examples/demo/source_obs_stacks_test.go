package main

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoObsStacks (#452 composable blocks): obs-platform folds its ten
// parts under its lgtm head with no need left empty and every part Ready;
// cart and refunds send to it through their collectors, cart admitted
// with its tenant and refunds not yet; obs-payments reads behind the
// golden path it came from.
func TestDemoObsStacks(t *testing.T) {
	h := createDemo(t)
	type consumer struct {
		Service, Via, Tenant string
		Admitted             *bool
	}
	var key struct {
		Entities []struct{ Key, Label string } `json:"entities"`
	}
	detail := func(name string, out any) {
		t.Helper()
		if code := call(t, h, "GET", "/api/fleet/entities?kinds=service&name="+name, "", &key); code != 200 || len(key.Entities) != 1 {
			t.Fatalf("%s: %d %+v", name, code, key.Entities)
		}
		if code := call(t, h, "GET", "/api/fleet/entities/service?key="+url.QueryEscape(key.Entities[0].Key), "", out); code != 200 {
			t.Fatalf("%s detail: %d", name, code)
		}
	}
	var plat struct {
		Service struct {
			Parts struct {
				Head  map[string]string `json:"head"`
				Empty []any             `json:"empty"`
			} `json:"parts"`
			SendsHere      []consumer `json:"sendsHere"`
			Configurations struct {
				Items []struct {
					Name    string
					Content struct{ Title string } `json:"content"`
				} `json:"items"`
			} `json:"configurations"`
		} `json:"service"`
	}
	detail(obsPlatform, &plat)
	s := plat.Service
	parts := []string{}
	for p, head := range s.Parts.Head {
		if head == obsHead {
			parts = append(parts, p)
		}
	}
	if len(parts) != len(obsParts) || len(s.Parts.Head) != len(obsParts) || len(s.Parts.Empty) != 0 {
		t.Fatalf("parts %v, empty %v", s.Parts.Head, s.Parts.Empty)
	}
	i := slices.IndexFunc(s.Configurations.Items, func(c struct {
		Name    string
		Content struct{ Title string } `json:"content"`
	}) bool {
		return c.Name == obsHead
	})
	if i < 0 || s.Configurations.Items[i].Content.Title != "LGTM stack" {
		t.Errorf("head title %+v", s.Configurations.Items)
	}
	if len(s.SendsHere) != 2 || s.SendsHere[0].Service != obsAdmitted || s.SendsHere[0].Admitted == nil || !*s.SendsHere[0].Admitted ||
		s.SendsHere[0].Tenant != "payments."+obsAdmitted || s.SendsHere[1].Service != obsAsking || s.SendsHere[1].Admitted == nil || *s.SendsHere[1].Admitted {
		t.Errorf("sends here %+v", s.SendsHere)
	}
	var pay struct {
		Service struct {
			Origin struct {
				Behind *struct{ Newest string } `json:"behind"`
			} `json:"origin"`
		} `json:"service"`
	}
	detail(obsPayments, &pay)
	if pay.Service.Origin.Behind == nil || pay.Service.Origin.Behind.Newest != "1.1.0" {
		t.Errorf("obs-payments origin %+v", pay.Service.Origin)
	}
	q := fleet.NewQuery(demoFleet(t))
	if u := q.UseConsumers(obsPlatform); len(u) != 2 {
		t.Errorf("use consumers %+v", u)
	}
}

// TestDemoObsAccessDraft: the tab opens with refunds' ask for access to
// obs-platform as a person's pending draft, which the tab's writer plans
// again to the same intent: obs-platform's head with payments/refunds
// added to its allow list.
func TestDemoObsAccessDraft(t *testing.T) {
	w := testStoryWorld(t)
	f := w.fold
	tab := newTab(f, w, w.delivery, func(err error) { t.Error(err) })
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	writer := demoBlockWriter{k: k, who: func(*http.Request) string { return obsAsker }, tab: tab}
	s := newDemoDrafts(writer)
	s.seedAccess(writer, f.byRef)
	ds, _ := s.List(context.Background())
	i := slices.IndexFunc(ds, func(d blockdraft.Draft) bool { return d.Name == obsPlatform })
	if i < 0 || ds[i].ActorClass != "person" || ds[i].Author != obsAsker {
		t.Fatalf("drafts %+v", ds)
	}
	p, _, err := writer.PlanPending(nil, ds[i].Change)
	if err != nil || p.IntentDigest != ds[i].IntentDigest || !strings.Contains(string(p.Declarations), "payments/"+obsAsking) {
		t.Fatalf("planned again: %v %q\n%s", err, p.IntentDigest, p.Declarations)
	}
}
