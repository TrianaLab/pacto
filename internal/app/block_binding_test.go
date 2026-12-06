package app

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestSetYAML: a binding path is set where it is, added with the mappings
// on its way, dropped by null, and the file keeps its comments; a path
// through a scalar is refused.
func TestSetYAML(t *testing.T) {
	raw := []byte("# the default adapter\nadapter: oci://r/a@sha256:1\nadapters:\n  staging: {ref: oci://r/b@sha256:2}\n")
	got, err := bindingEdit(raw, map[string]any{"adapters.production.ref": "oci://r/c@sha256:3", "adapters.production.values.securityGroups": []any{"sg-1"},
		"adapters.staging": nil, "adapterValues.region": "eu-west-1", "implements": "ignored"})
	if err != nil {
		t.Fatal(err)
	}
	want := "# the default adapter\nadapter: oci://r/a@sha256:1\nadapters:\n  production:\n    ref: oci://r/c@sha256:3\n    values:\n      securityGroups:\n        - sg-1\nadapterValues:\n  region: eu-west-1\n"
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if got, err := setYAML(nil, []string{"service", "version"}, "1.0.1"); err != nil || string(got) != "service:\n  version: 1.0.1\n" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := setYAML(raw, []string{"adapter", "ref"}, "x"); err == nil || !strings.Contains(err.Error(), "adapter is no mapping") {
		t.Errorf("a path through a scalar: %v", err)
	}
}

// bindingFleet is a fleet whose postgresql offering (ghcr.io/acme/postgresql
// 16.1.0) orders, billing and reports consume as db; the provider reports
// orders' composites in staging and production and billing's in production.
func bindingFleet(t *testing.T) *fleet.FleetSnapshot {
	t.Helper()
	const acme = "ghcr.io/acme"
	digest := func(name string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(name))) }
	rev := func(c *contract.Contract) fleet.RawRevision {
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: acme,
			RequestedRef: "oci://" + acme + "/" + c.Service.Name + ":" + c.Service.Version, Digest: digest(c.Service.Name)}
	}
	revs := []fleet.RawRevision{rev(&contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "postgresql", Version: "16.1.0", Offering: "postgresql"},
		Configurations: []contract.Configuration{{Name: "db", Schema: "s.json"}}})}
	for _, name := range []string{"orders", "billing", "reports"} {
		revs = append(revs, rev(&contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: name, Version: "1.0.0"},
			Configurations: []contract.Configuration{{Name: "db", Ref: "oci://" + acme + "/postgresql@" + digest("postgresql")}}}))
	}
	at := time.Now().Add(-time.Minute)
	report := func(consumer, env string) fleet.RawProvisioning {
		return fleet.RawProvisioning{Service: consumer, Domain: acme, Digest: digest(consumer), Kind: "configuration", Name: "db", Environment: env,
			Provider: "crossplane", ExternalRef: "PostgreSQL " + consumer + "/db-" + env, Phase: "Ready", Outcome: "Observed",
			Producer: "adapter", ProducerKeyID: "k1", ObservedAt: at, AcceptedAt: &at, Verified: true}
	}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: revs}),
		fleet.NewMemorySource("evidence", "evidence-http", &fleet.Collection{Provisioning: []fleet.RawProvisioning{
			report("orders", "staging"), report("orders", "production"), report("billing", "production")}}))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// TestBindingImpactNamesConsumersAndLiveComposites: a rebinding names every
// consumer of the offering and the live composites it moves on their next
// provision: only those of the environment it rebinds, every one when the
// default adapter changes. An unread fleet is a gate verdict and a new
// offering reaches nobody.
func TestBindingImpactNamesConsumersAndLiveComposites(t *testing.T) {
	snap := bindingFleet(t)
	pl := bindingPlanner{&Service{}}
	d := bindingDraft{repo: "ghcr.io/acme/postgresql", from: "16.1.0"}
	impact := func(snap *fleet.FleetSnapshot, d bindingDraft, set map[string]any) block.Plan {
		var p block.Plan
		ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}})
		pl.impact(ctx, block.Change{Name: "postgresql", Edit: &block.Edit{Set: set}}, d, &p)
		return p
	}
	why := func(p block.Plan) map[string]string {
		out := map[string]string{}
		for _, a := range p.Impact {
			out[a.Service] = a.Why
		}
		return out
	}
	staging := why(impact(snap, d, map[string]any{"adapters.staging.ref": "oci://r/acme-postgres@sha256:1"}))
	if len(staging) != 3 || !strings.Contains(staging["orders"], "live composites PostgreSQL orders/db-staging in staging: each keeps the adapter") ||
		strings.Contains(staging["orders"], "production") || !strings.Contains(staging["billing"], "no provider reports a live composite") ||
		!strings.Contains(staging["reports"], "no provider reports a live composite") {
		t.Fatalf("staging rebinding: %q", staging)
	}
	all := why(impact(snap, d, map[string]any{"adapter": "oci://r/acme-postgres@sha256:1"}))
	if !strings.Contains(all["orders"], "PostgreSQL orders/db-production in production, PostgreSQL orders/db-staging in staging") ||
		!strings.Contains(all["billing"], "PostgreSQL billing/db-production in production") {
		t.Fatalf("default adapter: %q", all)
	}
	partial := *snap
	partial.Completeness, partial.Limitations = fleet.CompletenessPartial, []fleet.Limitation{{Code: "SOURCE_UNAVAILABLE", Message: "oci down"}}
	if p := impact(&partial, d, map[string]any{"adapter": "x"}); len(p.Impact) != 0 || len(p.Gates) != 1 || !strings.Contains(p.Gates[0].Verdict, "consumers unread") {
		t.Fatalf("an unread fleet: %+v", p)
	}
	if p := impact(snap, bindingDraft{repo: d.repo}, map[string]any{"adapter": "x"}); len(p.Impact) != 0 || len(p.Gates) != 0 {
		t.Fatalf("a new offering: %+v", p)
	}
}
