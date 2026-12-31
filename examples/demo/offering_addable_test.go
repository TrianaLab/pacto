package main

import (
	"net/url"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/catalog/starter"
)

// TestDemoOfferingRowsSayWhatAServiceMayAddAndItsPrice: in every demo
// fleet, no environment offering is among what a service may add (the
// served offerings.requestable and the consumable rows' forServices), and
// every starter offering row states its price in words, a provider-billed
// class never as 0 USD or a free tier (cold test W8: vcluster under
// Offerings you can add; claude-sonnet-4-5 at 0 USD a month; no price on
// the cards).
func TestDemoOfferingRowsSayWhatAServiceMayAddAndItsPrice(t *testing.T) {
	type row struct {
		Key                 string `json:"key"`
		EnvironmentOffering bool   `json:"environmentOffering"`
		Consumable          *struct {
			ForServices bool `json:"forServices"`
		} `json:"consumable"`
		Cost *struct {
			Said    string `json:"said"`
			Classes []struct {
				Class string `json:"class"`
				Price string `json:"price"`
				Usage []any  `json:"usage"`
			} `json:"classes"`
		} `json:"cost"`
	}
	starters := map[string]bool{}
	for _, n := range starter.OfferingNames() {
		starters[n] = true
	}
	for _, f := range demoFixtures() {
		if f.name != "default" && f.name != "fleet-small" {
			continue
		}
		b := bootFixture(t, f)
		var list struct {
			Entities []row `json:"entities"`
		}
		getJSON(t, b.Handler, "/api/fleet/entities?kinds=offering&consumable=true&limit=500", &list)
		env := map[string]bool{}
		for _, r := range list.Entities {
			env[r.Key] = r.EnvironmentOffering
			if r.Consumable == nil || r.Consumable.ForServices == r.EnvironmentOffering {
				t.Errorf("%s: %s is an environment offering %v, a service may add it %v", f.name, r.Key, r.EnvironmentOffering, r.Consumable)
			}
		}
		var req struct {
			Facts []struct {
				Rows []string `json:"rows"`
			} `json:"facts"`
		}
		getJSON(t, b.Handler, "/api/facts?keys=offerings.requestable", &req)
		for _, fact := range req.Facts {
			for _, k := range fact.Rows {
				if env[k] {
					t.Errorf("%s: offerings.requestable counts the environment offering %s", f.name, k)
				}
			}
		}
		getJSON(t, b.Handler, "/api/fleet/entities?kinds=offering&limit=500&q="+url.QueryEscape(""), &list)
		for _, r := range list.Entities {
			if !starters[r.Key] {
				continue
			}
			if r.Cost == nil || r.Cost.Said == "" {
				t.Errorf("%s: starter offering %s states no price", f.name, r.Key)
				continue
			}
			for _, c := range r.Cost.Classes {
				if len(c.Usage) > 0 && (strings.HasPrefix(c.Price, "0 USD") || strings.Contains(r.Cost.Said, "free tier") && !strings.Contains(r.Cost.Said, "no free tier")) {
					t.Errorf("%s: %s class %s is billed per use and reads %q, %q", f.name, r.Key, c.Class, c.Price, r.Cost.Said)
				}
			}
		}
	}
}
