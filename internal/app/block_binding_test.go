package app

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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
func bindingFleet(t *testing.T) *fleet.FleetSnapshot { return bindingFleetEnvs(t, nil) }

// bindingFleetEnvs is bindingFleet with the environments each consumer
// declares, by name, and each report edited by edits (a report appended).
func bindingFleetEnvs(t *testing.T, declared map[string][]string, edits ...func(report func(consumer, env string) fleet.RawProvisioning) fleet.RawProvisioning) *fleet.FleetSnapshot {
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
		c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: name, Version: "1.0.0"},
			Configurations: []contract.Configuration{{Name: "db", Ref: "oci://" + acme + "/postgresql@" + digest("postgresql")}}}
		for _, env := range declared[name] {
			c.Environments = append(c.Environments, contract.Environment{Name: env})
		}
		revs = append(revs, rev(c))
	}
	at := time.Now().Add(-time.Minute)
	report := func(consumer, env string) fleet.RawProvisioning {
		return fleet.RawProvisioning{Service: consumer, Domain: acme, Digest: digest(consumer), Kind: "configuration", Name: "db", Environment: env,
			Provider: "crossplane", ExternalRef: "PostgreSQL " + consumer + "/db-" + env, Phase: "Ready", Outcome: "Observed",
			Producer: "adapter", ProducerKeyID: "k1", ObservedAt: at, AcceptedAt: &at, Verified: true}
	}
	reports := []fleet.RawProvisioning{report("orders", "staging"), report("orders", "production"), report("billing", "production")}
	for _, e := range edits {
		reports = append(reports, e(report))
	}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: revs}),
		fleet.NewMemorySource("evidence", "evidence-http", &fleet.Collection{Provisioning: reports}))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// TestBindingImpactHidesTheCauseFromARemoteCaller: a remote caller reads an
// unread fleet's gate verdict in fixed words, never what the source answered
// (sec-c p12 fixD).
func TestBindingImpactHidesTheCauseFromARemoteCaller(t *testing.T) {
	partial := *bindingFleet(t)
	partial.Completeness, partial.Limitations = fleet.CompletenessPartial, []fleet.Limitation{{Code: "SOURCE_UNAVAILABLE", Message: "oci down"}}
	var p block.Plan
	ctx := refusal.Remote(WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: &partial}}))
	bindingPlanner{&Service{}}.impact(ctx, block.Change{Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"adapter": "x"}}},
		bindingDraft{repo: "ghcr.io/acme/postgresql", from: "16.1.0"}, &p)
	if len(p.Gates) != 1 || strings.Contains(p.Gates[0].Verdict, "oci down") || !strings.Contains(p.Gates[0].Verdict, refusal.CauseHidden) {
		t.Fatalf("a remote caller's unread fleet: %+v", p)
	}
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

// TestOfferingUsesPerEnvironment: an offering's uses name each environment
// a consumer's provisioning reads in, and "" (anywhere) for a consumer that
// declares none; a rebinding of one environment reaches only the consumers
// there and those that may be anywhere.
func TestOfferingUsesPerEnvironment(t *testing.T) {
	ref := block.Ref{Repo: "ghcr.io/acme/postgresql", Version: "16.1.0"}
	uses, err := snapUses(bindingFleet(t), block.KindOffering, ref)
	want := []block.Use{{Service: "billing"}, {Service: "billing", Environment: "production"}, {Service: "orders"},
		{Service: "orders", Environment: "production"}, {Service: "orders", Environment: "staging"}, {Service: "reports"}}
	if err != nil || !slices.Equal(uses, want) {
		t.Fatalf("undeclared environments: %+v %v", uses, err)
	}
	snap := bindingFleetEnvs(t, map[string][]string{"orders": {"staging", "production"}, "billing": {"production"}, "reports": {"dev"}})
	uses, err = snapUses(snap, block.KindOffering, ref)
	want = []block.Use{{Service: "billing", Environment: "production"}, {Service: "orders", Environment: "production"},
		{Service: "orders", Environment: "staging"}, {Service: "reports", Environment: "dev"}}
	if err != nil || !slices.Equal(uses, want) {
		t.Fatalf("declared environments: %+v %v", uses, err)
	}
	var p block.Plan
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}})
	bindingPlanner{&Service{}}.impact(ctx, block.Change{Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"adapters.staging.ref": "oci://r/a@sha256:1"}}},
		bindingDraft{repo: ref.Repo, from: ref.Version}, &p)
	if len(p.Impact) != 1 || p.Impact[0].Service != "orders" {
		t.Fatalf("a staging rebinding reaches the staging consumers only: %+v", p.Impact)
	}
}

// TestStatefulRebindingNeedsAPerson: a rebinding over the live composites
// of a stateful offering holds for a person, the composites named; a
// stateless offering, or an environment with no live composite, does not.
func TestStatefulRebindingNeedsAPerson(t *testing.T) {
	snap := bindingFleet(t)
	plan := func(state, env string) block.Plan {
		var p block.Plan
		d := bindingDraft{repo: "ghcr.io/acme/postgresql", from: "16.1.0", files: map[string][]byte{
			DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: postgresql, version: 16.1.1}\nstate: {type: " + state + ", persistence: {scope: shared, durability: persistent}, dataCriticality: high}\n")}}
		ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}})
		bindingPlanner{&Service{}}.impact(ctx, block.Change{Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"adapters." + env + ".ref": "oci://r/a@sha256:1"}}}, d, &p)
		return p
	}
	p := plan("stateful", "staging")
	if !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.BindingNeedsPerson}) || len(p.Notes) != 1 ||
		!strings.Contains(p.Notes[0].Message, "PostgreSQL orders/db-staging in staging") || strings.Contains(p.Notes[0].Message, "production") {
		t.Fatalf("stateful: %+v %+v", p.NeedsPerson, p.Notes)
	}
	if p := plan("stateless", "staging"); len(p.NeedsPerson) != 0 {
		t.Errorf("stateless: %+v", p.NeedsPerson)
	}
	if p := plan("stateful", "dev"); len(p.NeedsPerson) != 0 {
		t.Errorf("no live composite in dev: %+v", p.Notes)
	}
}

// TestOfferingUsesReadInPart: providers whose reports disagree make the
// uses partial: the in-use read answers the uses it read with the reason
// (so a removal still refuses), and the binding impact lists the consumers
// read beside a partial verdict, a stateful offering held for a person.
func TestOfferingUsesReadInPart(t *testing.T) {
	snap := bindingFleetEnvs(t, nil, func(report func(consumer, env string) fleet.RawProvisioning) fleet.RawProvisioning {
		r := report("billing", "production")
		r.Phase, r.Producer = "Failed", "other"
		return r
	})
	ref := block.Ref{Repo: "ghcr.io/acme/postgresql", Version: "16.1.0"}
	_, err := snapUses(snap, block.KindOffering, ref)
	var pu *block.PartialUses
	if !errors.As(err, &pu) || len(pu.Uses) == 0 || !strings.Contains(err.Error(), "completeness partial: provisioning reports for billing") {
		t.Fatalf("in use: %v", err)
	}
	if live, partial := liveComposites(snap, "postgresql", func(string) bool { return true }); len(live) == 0 || !strings.Contains(partial, "disagree in environment production") {
		t.Fatalf("live composites: %v %q", live, partial)
	}
	var p block.Plan
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}})
	d := bindingDraft{repo: ref.Repo, from: ref.Version, files: map[string][]byte{
		DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: postgresql, version: 16.1.1}\nstate: {type: stateful, persistence: {scope: shared, durability: persistent}, dataCriticality: high}\n")}}
	bindingPlanner{&Service{}}.impact(ctx, block.Change{Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"adapter": "x"}}}, d, &p)
	if len(p.Impact) == 0 || len(p.Gates) != 1 || !strings.Contains(p.Gates[0].Verdict, "consumers read in part (completeness partial: provisioning reports for billing") ||
		!slices.Equal(p.NeedsPerson, []refusal.Code{refusal.BindingNeedsPerson}) {
		t.Fatalf("impact: %+v", p)
	}
}
