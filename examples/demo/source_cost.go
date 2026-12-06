package main

import (
	"math"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// This file holds what the demo's two OpenCost cost sources read over the
// last 7, 30 and 90 days (the longer windows a little cheaper per day): the EU production cluster reports in EUR, the US staging
// cluster in USD, so every cost surface shows two currencies apart and never
// adds them. One workload carries no Pacto label (unattributed) and each
// cluster reports its idle capacity. It has no build tag, so the
// TestDemoCost tests read it on the host; buildDemoFleet feeds it to the
// browser demo. Nothing here is a published bundle.

// demoCostSources are the two OpenCost sources, each read 15 minutes ago.
func demoCostSources() []fleet.Source {
	at := demoNow().Add(-15 * time.Minute)
	spend := func(svc, env, block string, amount float64, currency string) fleet.RawSpend {
		return fleet.RawSpend{Service: svc, Environment: env, Block: block, Cluster: "eu-prod", Amount: amount, Currency: currency, Window: "7d", ObservedAt: at}
	}
	eur := []fleet.RawSpend{
		spend("payments-service", "production", "", 412.80, "EUR"),
		spend("orders-service", "production", "", 236.15, "EUR"),
		spend("postgresql", "production", "postgresql", 318.40, "EUR"),
		spend("storefront-web", "production", "", 129.95, "EUR"),
		spend("auth-service", "production", "", 88.20, "EUR"),
		// the story's payments team (the signed-in alice's): its Cost lens opens on its own spend
		spend("payments", "production", "", 274.60, "EUR"),
		spend("pay-agent", "production", "", 61.25, "EUR"),
		spend("", "", "", 57.30, "EUR"),
		{Cluster: "eu-prod", Idle: true, Amount: 141.75, Currency: "EUR", Window: "7d", ObservedAt: at},
	}
	usd := []fleet.RawSpend{
		spend("ticketing-service", "staging", "postgresql", 64.10, "USD"),
		spend("orders-service", "staging", "", 31.85, "USD"),
		{Cluster: "us-staging", Idle: true, Amount: 22.40, Currency: "USD", Window: "7d", ObservedAt: at},
	}
	for i := range usd {
		usd[i].Cluster = "us-staging"
	}
	eur, usd = demoCostWindows(eur), demoCostWindows(usd)
	return []fleet.Source{
		fleet.NewMemorySource("opencost:eu-prod", fleet.SourceKindCost, &fleet.Collection{Advisory: true, Spend: eur}),
		fleet.NewMemorySource("opencost:us-staging", fleet.SourceKindCost, &fleet.Collection{Advisory: true, Spend: usd}),
	}
}

// demoCostWindows adds to the 7-day figures rs those of the 30- and 90-day
// windows, scaled by days and rounded to the cent.
func demoCostWindows(rs []fleet.RawSpend) []fleet.RawSpend {
	out := rs
	for _, w := range []struct {
		window string
		scale  float64
	}{{"30d", 30.0 / 7 * 0.97}, {"90d", 90.0 / 7 * 0.94}} {
		for _, r := range rs {
			r.Window, r.Amount = w.window, math.Round(r.Amount*w.scale*100)/100
			out = append(out, r)
		}
	}
	return out
}
