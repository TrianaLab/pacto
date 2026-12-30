package main

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/prereq"
)

// obsDetail decodes the service detail of the demo service name into out.
func obsDetail(t *testing.T, h http.Handler, name string, out any) {
	t.Helper()
	var key struct {
		Entities []struct{ Key, Label string } `json:"entities"`
	}
	if code := call(t, h, "GET", "/api/fleet/entities?kinds=service&name="+name, "", &key); code != 200 || len(key.Entities) != 1 {
		t.Fatalf("%s: %d %+v", name, code, key.Entities)
	}
	if code := call(t, h, "GET", "/api/fleet/entities/service?key="+url.QueryEscape(key.Entities[0].Key), "", out); code != 200 {
		t.Fatalf("%s detail: %d", name, code)
	}
}

type obsCfg struct {
	Name    string
	Content struct{ Title string } `json:"content"`
}

// TestDemoObsStacks (#452 composable blocks): obs-platform folds its ten
// parts under its lgtm head with no need left empty, the head titled from
// its offering's schema.
func TestDemoObsStacks(t *testing.T) {
	var plat struct {
		Service struct {
			Parts struct {
				Heads []struct {
					Configuration string
					Parts         []struct{ Configuration string } `json:"parts"`
				} `json:"heads"`
				Empty  []any  `json:"empty"`
				Unread string `json:"unread"`
			} `json:"parts"`
			Configurations struct {
				Items []obsCfg `json:"items"`
			} `json:"configurations"`
		} `json:"service"`
	}
	obsDetail(t, createDemo(t), obsPlatform, &plat)
	s := plat.Service
	if h := s.Parts.Heads; len(h) != 1 || h[0].Configuration != obsHead || len(h[0].Parts) != len(obsParts) || len(s.Parts.Empty) != 0 || s.Parts.Unread != "" {
		t.Fatalf("parts %+v", s.Parts)
	}
	i := slices.IndexFunc(s.Configurations.Items, func(c obsCfg) bool { return c.Name == obsHead })
	if i < 0 || s.Configurations.Items[i].Content.Title != "LGTM stack" {
		t.Errorf("head title %+v", s.Configurations.Items)
	}
}

// TestDemoObsSendsHere: cart and refunds send to obs-platform through
// their collectors, cart admitted with its tenant and refunds not yet;
// obs-payments reads behind the golden path it came from.
func TestDemoObsSendsHere(t *testing.T) {
	h := createDemo(t)
	type consumer struct {
		Service, Via, Tenant, Label, Serves string
		Admitted                            *bool
	}
	var plat struct {
		Service struct {
			SendsHere []consumer `json:"sendsHere"`
		} `json:"service"`
	}
	obsDetail(t, h, obsPlatform, &plat)
	sh := plat.Service.SendsHere
	admitted := func(c consumer) bool { return c.Admitted != nil && *c.Admitted }
	if len(sh) != 2 || sh[0].Service != obsAdmitted || !admitted(sh[0]) || sh[0].Tenant != "payments."+obsAdmitted ||
		sh[1].Service != obsAsking || sh[1].Admitted == nil || admitted(sh[1]) || sh[0].Label != "payments/"+obsAdmitted || sh[1].Label != "payments/"+obsAsking {
		t.Errorf("sends here %+v", sh)
	}
	checkObsPaymentsBehind(t, h)
	q := fleet.NewQuery(demoFleet(t))
	if u := q.UseConsumers(obsPlatform); len(u) != 2 {
		t.Errorf("use consumers %+v", u)
	}
	// the services a field naming what obs-platform serves offers: the server's one rule (fleet serves)
	res, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Serves: sh[0].Serves})
	if err != nil || !slices.ContainsFunc(res.Entities, func(e fleet.EntityRef) bool { return e.Label == obsPlatform }) {
		t.Errorf("services serving %q: %+v %v", sh[0].Serves, res, err)
	}
}

// checkObsPaymentsBehind checks obs-payments reads behind the golden path
// it came from, whose newest version is 1.1.0.
func checkObsPaymentsBehind(t *testing.T, h http.Handler) {
	t.Helper()
	var pay struct {
		Service struct {
			Origin struct {
				Behind *struct{ Newest string } `json:"behind"`
			} `json:"origin"`
		} `json:"service"`
	}
	obsDetail(t, h, obsPayments, &pay)
	if pay.Service.Origin.Behind == nil || pay.Service.Origin.Behind.Newest != "1.1.0" {
		t.Errorf("obs-payments origin %+v", pay.Service.Origin)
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
	// the plan says whom the draft admits, which the Asks for access list reads (never a parse of its values)
	if !slices.Contains(p.Admits, block.Admit{Entry: "payments/" + obsAsking, Admits: "payments/" + obsAsking}) {
		t.Fatalf("admits %+v", p.Admits)
	}
}

// TestDemoObsEmptyNeed: obs-trial leaves its head's bucket unset, so the
// need is empty and names the bucket offering; its telemetry bucket stands
// beside it to fill it.
func TestDemoObsEmptyNeed(t *testing.T) {
	var pay struct {
		Service struct {
			Parts struct {
				Empty []struct{ Configuration, Path, Offering string } `json:"empty"`
			} `json:"parts"`
		} `json:"service"`
	}
	obsDetail(t, createDemo(t), obsTrial, &pay)
	e := pay.Service.Parts.Empty
	if len(e) != 1 || e[0].Configuration != obsHead || e[0].Path != "storage" || e[0].Offering != "bucket" {
		t.Fatalf("empty %+v", e)
	}
}

// TestDemoCombineIsOneChange (root review 18, item 3): blocks a person
// combines are planned as one change (a blank start with the blocks set on
// it), and that plan says what the new service holds and what uses what,
// the sentences its Review states.
func TestDemoCombineIsOneChange(t *testing.T) {
	w := testStoryWorld(t)
	f := w.fold
	tab := newTab(f, w, w.delivery, func(err error) { t.Error(err) })
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	db, bucket := obsPin(f.byRef, "postgresql", "17.2.0"), obsPin(f.byRef, "bucket", "")
	if db == "" || bucket == "" {
		t.Fatal("the demo pins no postgresql or bucket")
	}
	c := block.Change{Kind: block.KindService, Name: "shop-blocks", Owner: "payments", Registry: demoDeclareRegistry, Start: &block.Start{Scratch: &block.Scratch{}}, Origin: block.OriginCanvas,
		Edit: &block.Edit{Set: map[string]any{"template": map[string]any{}, "add_configuration_refs": []any{
			map[string]any{"name": "shop-db", "ref": db, "configuration": "provisioning", "required": true, "values": map[string]any{"class": "small", "version": "17", "backupBucket": "shop-store"}},
			map[string]any{"name": "shop-store", "ref": bucket, "configuration": "provisioning", "required": true},
		}}}}
	p, err := k.PlanChange(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	// a block through the shared gateway answers at the new service's address in each environment the change declares
	route, envs := obsPin(f.byRef, "http-route", ""), []string{"dev", "prod"}
	fit := f.cur.Load().GatewayFit("shop-web", obsGateway, envs, nil)
	web := c
	web.Name = "shop-web"
	web.Edit = &block.Edit{Set: map[string]any{"add_environments": []any{map[string]any{"name": "dev", "file": "environments/dev.yaml"}, map[string]any{"name": "prod", "file": "environments/prod.yaml"}},
		"add_configuration_refs": []any{map[string]any{"name": "web", "ref": route, "configuration": "provisioning", "required": true, "values": map[string]any{"visibility": "internal", "gateway": obsGateway}}}}}
	wp, err := k.PlanChange(context.Background(), web)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(fit.Addresses, func(a prereq.Address) bool { return a.Host != "" }) {
		t.Fatalf("the gateway answers shop-web at no address: %+v", fit)
	}
	for _, a := range fit.Addresses {
		if a.Host == "" || !strings.Contains(string(wp.Files["environments/"+a.Env+".yaml"])+string(wp.Declarations), a.Host) {
			t.Errorf("%s: the combined route answers at no address there (%q): %s %v", a.Env, a.Host, wp.Declarations, wp.Files)
		}
	}
	for _, want := range []string{"Create shop-blocks, owned by payments, a service that runs no workload", "Add shop-db, a postgresql, with the values it sets", "Add shop-store, a bucket", "shop-db uses shop-store", "Offer shop-blocks to teams: a new service starts from it as a golden path"} {
		if !slices.Contains(p.Says, want) {
			t.Errorf("says %q, want %q", p.Says, want)
		}
	}
}

// TestDemoObsStacksGoThroughSharedGateway: every part of an observability
// stack that takes a gateway names one made from the starter shared-gateway
// golden path (its origin), which the stack passes as the golden path's
// gateway variable; each route has its certificate and DNS record parts in
// the same stack.
func TestDemoObsStacksGoThroughSharedGateway(t *testing.T) {
	newest := map[string]*fleet.ContractRevision{}
	for _, r := range demoFleet(t).Revisions {
		if r.Contract != nil && (newest[r.Service] == nil || r.FetchedAt != nil && newest[r.Service].FetchedAt != nil && r.FetchedAt.After(*newest[r.Service].FetchedAt)) {
			newest[r.Service] = r
		}
	}
	for _, stack := range []string{obsPlatform, obsPayments, obsTrial} {
		r := newest[stack]
		if r == nil {
			t.Fatalf("no %s", stack)
		}
		names := map[string]bool{}
		for _, c := range r.Contract.Configurations {
			names[c.Name] = true
		}
		routes := 0
		for _, c := range r.Contract.Configurations {
			if gw, ok := c.Values["gateway"].(string); ok {
				o := newest[gw]
				if o == nil || o.Contract.Service.Origin == nil || !strings.Contains(o.Contract.Service.Origin.Ref, catalogRegistry+"golden-paths/shared-gateway:") {
					t.Errorf("%s %s: gateway %s is not made from the starter shared-gateway golden path", stack, c.Name, gw)
				}
			}
			if !strings.HasSuffix(c.Name, "-route") {
				continue
			}
			routes++
			tls, _ := c.Values["tls"].(map[string]any)
			dns, _ := c.Values["dns"].(map[string]any)
			if cert, _ := tls["certificate"].(string); !names[cert] {
				t.Errorf("%s %s: certificate %q is no part of the stack", stack, c.Name, cert)
			}
			if rec, _ := dns["record"].(string); !names[rec] {
				t.Errorf("%s %s: DNS record %q is no part of the stack", stack, c.Name, rec)
			}
		}
		if routes != 2 {
			t.Errorf("%s: %d routes, want 2", stack, routes)
		}
	}
}
