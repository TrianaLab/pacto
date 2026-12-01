package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/internal/fleetsrc"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ignore"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/lock"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"gopkg.in/yaml.v3"
)

// TestDemoLockPinsTheLocalProvider holds each locked consumer's committed lock
// to the provider bundle beside it: the fleet resolves the configuration
// reference through the lock's contentHash, so an edit to the provider that
// skips the lock would silently unresolve the consumer's request. The lock
// holds the full closure, as `pacto lock` writes it: catalog-service also
// depends on postgresql, so that dependency pins the reference's revision;
// the security-scanning consumers keep their own dependency pinned beside it.
func TestDemoLockPinsTheLocalProvider(t *testing.T) {
	for _, tc := range []struct {
		dir, refName, providerDir string
		wantDependency            bool
		existingDep               string
	}{
		{filepath.Join("catalog-service", "v1.3.0"), "database", filepath.Join("postgresql", "v16.1.0"), true, ""},
		{filepath.Join("returns-service", "v1.2.0"), "security", filepath.Join("platform-security", "v1.0.0"), false, "shipping-rates"},
		{filepath.Join("warehouse-scanner", "v1.1.0"), "security", filepath.Join("platform-security", "v1.0.0"), false, "inventory-service"},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			l, err := lock.ReadFS(os.DirFS(filepath.Join("bundles", tc.dir)))
			if err != nil || l == nil {
				t.Fatalf("read %s pacto.lock: %v", tc.dir, err)
			}
			if l.LockVersion < lock.RootOccurrenceLockVersion {
				t.Errorf("lockVersion %d cannot attribute a root reference", l.LockVersion)
			}
			i := slices.IndexFunc(l.References, func(r lock.Reference) bool {
				return r.From == "" && r.Kind == "config" && r.Name == tc.refName
			})
			if i < 0 {
				t.Fatalf("the lock has no root entry for the %s configuration reference", tc.refName)
			}
			r := l.References[i]
			if want := hashBundle(t, filepath.Join("bundles", tc.providerDir)); r.ContentHash != want {
				t.Errorf("contentHash %s, want %s (lock.HashFS of %s): update the lock", r.ContentHash, want, tc.providerDir)
			}
			if tc.wantDependency {
				dep, ok := l.Dependency(filepath.Dir(tc.providerDir))
				if !ok || dep.Digest != r.Digest || dep.Version != r.Version {
					t.Errorf("dependency entry %+v (found %v) must pin the reference's revision %s %s", dep, ok, r.Version, r.Digest)
				}
				return
			}
			if dep, ok := l.Dependency(tc.existingDep); !ok || dep.Digest == "" {
				t.Errorf("dependency entry %s = %+v (found %v), want it pinned to a digest", tc.existingDep, dep, ok)
			}
		})
	}
}

// TestDemoSecurityScanningOffering: platform-security provides the
// security-scanning offering, returns-service 1.2.0 and warehouse-scanner 1.1.0
// request a scan through a resolved configuration reference, the scanner
// adapter's unsigned target-state report is the one adapter row.
func TestDemoSecurityScanningOffering(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{},
		fleetsrc.NewLocalSource("local", "bundles"), fleetsrc.NewTargetStateFileSource("target-state", "fleet-targets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := fleet.NewQuery(snap).EntityDetail(fleet.KindOffering, "security-scanning")
	if err != nil {
		t.Fatal(err)
	}
	o := d.Offering
	if len(o.Providers.Items) != 1 || o.Providers.Items[0].Service.Key != "platform-security" {
		t.Errorf("providers = %+v", o.Providers.Items)
	}
	consumers := map[string]bool{}
	for _, u := range o.Consumers.Items {
		consumers[u.Consumer.Key] = true
		if u.Via != fleet.RelationshipConfigRef || u.Provider.Key != "platform-security" {
			t.Errorf("%s use = %+v", u.Consumer.Key, u)
		}
	}
	if !reflect.DeepEqual(consumers, map[string]bool{"returns-service": true, "warehouse-scanner": true}) {
		t.Errorf("consumers = %v", consumers)
	}
	if o.Adapters.Total != 1 || o.Adapters.Items[0].Provider != "scanner" || o.Adapters.Items[0].Producer != "security-adapter" || o.Adapters.Items[0].Verified {
		t.Errorf("adapters = %+v", o.Adapters)
	}
}

// TestDemoSecurityScanningImpact: impact of platform-security lists
// returns-service and warehouse-scanner, its configuration-reference
// consumers, as its only direct consumers.
func TestDemoSecurityScanningImpact(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleetsrc.NewLocalSource("local", "bundles"))
	if err != nil {
		t.Fatal(err)
	}
	newC, newFS := readBundle(t, filepath.Join("bundles", "platform-security", "v1.0.0"))
	res := impact.Analyze(context.Background(), newC, newC, newFS, newFS, snap, impact.Options{})
	refs := map[string]bool{}
	for _, c := range res.Consumers {
		if c.Direct {
			refs[c.Service] = true
		}
	}
	if !refs["returns-service"] || !refs["warehouse-scanner"] || len(refs) != 2 {
		t.Errorf("impact consumers = %v", refs)
	}
}

// TestDemoConfigRefEdgeResolves builds the fleet `pacto fleet --local
// examples/demo/bundles` builds and checks catalog-service 1.3.0's configuration
// reference resolves to postgresql, and that impact of postgresql 16.0.1 to
// 16.1.0 is complete and lists catalog-service.
func TestDemoConfigRefEdgeResolves(t *testing.T) {
	ctx := context.Background()
	snap, err := fleet.Build(ctx, fleet.BuildOptions{}, fleetsrc.NewLocalSource("local", "bundles"))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, rel := range snap.Relationships {
		if rel.Type == fleet.RelationshipConfigRef && rel.To == "database" && rel.FromService == "catalog-service" {
			found = true
			if !rel.Resolved || rel.ToService != "postgresql" {
				t.Errorf("catalog-service database reference: resolved=%v to=%q", rel.Resolved, rel.ToService)
			}
		}
	}
	if !found {
		t.Fatal("no configuration reference from catalog-service in the demo fleet")
	}

	oldC, oldFS := readBundle(t, filepath.Join("bundles", "postgresql", "v16.0.1"))
	newC, newFS := readBundle(t, filepath.Join("bundles", "postgresql", "v16.1.0"))
	res := impact.Analyze(ctx, oldC, newC, oldFS, newFS, snap, impact.Options{})
	if res.Completeness != fleet.CompletenessComplete {
		t.Errorf("impact completeness %q, want complete: %+v", res.Completeness, res.Limitations)
	}
	for _, c := range res.Consumers {
		if c.Service == "catalog-service" {
			if c.CompatibilityVerdict != "compatible" {
				t.Errorf("catalog-service verdict %q, want compatible", c.CompatibilityVerdict)
			}
			return
		}
	}
	t.Error("impact does not list catalog-service")
}

// demoEvent answers an event about service over the fleet `pacto fleet --local
// examples/demo/bundles` builds.
func demoEvent(t *testing.T, kind, service string) *impact.Result {
	t.Helper()
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleetsrc.NewLocalSource("local", "bundles"))
	if err != nil {
		t.Fatal(err)
	}
	return impact.Analyze(context.Background(), nil, nil, nil, nil, snap, impact.Options{Event: &impact.Event{Kind: kind, Service: service}})
}

// TestDemoEventUnavailableRedis: redis has required dependents (auth-service
// among them) and one optional one, pricing-service, so both lanes show.
func TestDemoEventUnavailableRedis(t *testing.T) {
	res := demoEvent(t, impact.EventUnavailable, "redis")
	effects := map[string]string{}
	for _, c := range res.Consumers {
		effects[c.Service] = c.Effect
	}
	if effects["auth-service"] != impact.EffectBreaks || effects["pricing-service"] != impact.EffectMayDegrade || res.Gate != impact.GateUnverified {
		t.Errorf("effects %v, gate %s (%s)", effects, res.Gate, res.GateReason)
	}
}

// TestDemoEventUnavailablePaymentsBreaksOnly: every path to payments-service
// is a required dependency.
func TestDemoEventUnavailablePaymentsBreaksOnly(t *testing.T) {
	res := demoEvent(t, impact.EventUnavailable, "payments-service")
	if len(res.Consumers) == 0 {
		t.Fatal("payments-service has no consumers")
	}
	for _, c := range res.Consumers {
		if c.Effect != impact.EffectBreaks {
			t.Errorf("%s effect %s via %v", c.Service, c.Effect, c.Path)
		}
	}
}

// TestDemoOfferingUnavailablePostgres: the offering answer lists every
// consumer each provider's own answer lists, and nothing else; a provider is
// never its own consumer. postgresql and shared-config each have two
// providers, so the union runs over the demo twice.
func TestDemoOfferingUnavailablePostgres(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleetsrc.NewLocalSource("local", "bundles"))
	if err != nil {
		t.Fatal(err)
	}
	names := func(res *impact.Result) map[string]bool {
		out := map[string]bool{}
		for _, c := range res.Consumers {
			out[c.Domain+"/"+c.Service] = true
		}
		return out
	}
	for offering, providers := range map[string]int{"postgresql": 2, "shared-config": 2} {
		res := impact.Analyze(context.Background(), nil, nil, nil, nil, snap, impact.Options{Event: &impact.Event{Kind: impact.EventUnavailable, Offering: offering}})
		if len(res.Providers) != providers {
			t.Fatalf("%s providers %v", offering, res.Providers)
		}
		got, want := names(res), map[string]bool{}
		for _, p := range res.Providers {
			for n := range names(impact.Analyze(context.Background(), nil, nil, nil, nil, snap, impact.Options{Event: &impact.Event{Kind: impact.EventUnavailable, Service: p}})) {
				want[n] = true
			}
		}
		for _, p := range res.Providers {
			d, n := fleet.ParseServiceKey(fleet.ServiceKey(p))
			delete(want, d+"/"+n)
		}
		if (offering == "postgresql" && len(got) == 0) || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: offering consumers %v, provider consumers %v", offering, got, want)
		}
	}
}

// TestDemoTargetStateProvisioningMatches holds fleet-targets.yaml's provisioning
// reports to the revisions they name: each digest is the local content identity
// of its consumer bundle, so an edit to a bundle (its pacto.lock included) that
// skips the file would drop the report as unmatched and the CLI demo would show
// no provisioning status at all.
func TestDemoTargetStateProvisioningMatches(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{},
		fleetsrc.NewLocalSource("local", "bundles"), fleetsrc.NewTargetStateFileSource("target-state", "fleet-targets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range snap.Limitations {
		if l.Code == fleet.LimitationProvisioningUnmatched || l.Code == fleet.LimitationUsageUnmatched || l.Code == fleet.LimitationSourceRecordInvalid {
			t.Errorf("%s: %s", l.Code, l.Message)
		}
	}
	raw, err := os.ReadFile("fleet-targets.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Provisioning []map[string]any `yaml:"provisioning"`
		Usage        []map[string]any `yaml:"usage"`
	}
	if err := yaml.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Provisioning) == 0 || len(snap.Provisioning) != len(file.Provisioning) {
		t.Errorf("provisioning records = %d, want every one of the file's %d reports kept", len(snap.Provisioning), len(file.Provisioning))
	}
	if len(file.Usage) == 0 || len(snap.Usage) != len(file.Usage) {
		t.Errorf("usage records = %d, want every one of the file's %d reports kept", len(snap.Usage), len(file.Usage))
	}
	for _, u := range snap.Usage {
		if u.Verified {
			t.Errorf("usage report %s/%s reads signed; the file is unsigned", u.Service, u.Name)
		}
	}
}

// TestDemoNonOfferingResourceStaleFailed: notification-worker 1.0.1 depends on
// email-provider, which declares no offering, and the mail adapter reported
// that resource Failed on the file's fixed date. Under the default provisioning
// window the CLI demo reads it Unknown, a stale Failed report raising
// PROVISIONING_STALE; a window that covers the date reads it Failed and raises
// PROVISIONING_FAILED.
func TestDemoNonOfferingResourceStaleFailed(t *testing.T) {
	for _, tc := range []struct {
		name        string
		window      time.Duration
		phase, code string
		reported    string
		stale       bool
	}{
		{"default window", 0, "Unknown", "PROVISIONING_STALE", "Failed", true},
		{"window covers the date", 100000 * time.Hour, "Failed", "PROVISIONING_FAILED", "Failed", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, err := fleet.Build(context.Background(), fleet.BuildOptions{FreshnessWindow: tc.window},
				fleetsrc.NewLocalSource("local", "bundles"), fleetsrc.NewTargetStateFileSource("target-state", "fleet-targets.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			q := fleet.NewQuery(snap)
			d, err := q.EntityDetail(fleet.KindService, "notification-worker")
			if err != nil {
				t.Fatal(err)
			}
			var use *fleet.OfferingUse
			for i, u := range d.Service.ConsumedOfferings.Items {
				if u.Provider.Key == "email-provider" {
					use = &d.Service.ConsumedOfferings.Items[i]
				}
			}
			if use == nil || use.Offering != "" || len(use.Provisioning) != 1 {
				t.Fatalf("email-provider use = %+v", use)
			}
			st := use.Provisioning[0]
			if st.Phase != tc.phase || st.ReportedPhase != tc.reported || st.Stale != tc.stale {
				t.Errorf("status phase %q reportedPhase %q stale %v", st.Phase, st.ReportedPhase, st.Stale)
			}
			l, err := q.Attention(fleet.AttentionFilter{Category: "provisioning", Limit: fleet.MaxAttentionLimit})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(l.Items, func(it fleet.AttentionItem) bool {
				return it.Service == "notification-worker" && it.Code == tc.code
			}) {
				t.Errorf("attention %+v, want %s for notification-worker", l.Items, tc.code)
			}
		})
	}
}

// TestDemoUsageUnsignedIsUnknown: the CLI demo's usage report for
// catalog-service's database is unsigned, so under any window the usage reads
// unknown and its figures stay in reported, never in figures.
func TestDemoUsageUnsignedIsUnknown(t *testing.T) {
	for _, window := range []time.Duration{0, 100000 * time.Hour} {
		snap, err := fleet.Build(context.Background(), fleet.BuildOptions{FreshnessWindow: window},
			fleetsrc.NewLocalSource("local", "bundles"), fleetsrc.NewTargetStateFileSource("target-state", "fleet-targets.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		d, err := fleet.NewQuery(snap).EntityDetail(fleet.KindService, "catalog-service")
		if err != nil {
			t.Fatal(err)
		}
		var got []fleet.ResourceConsumption
		for _, u := range d.Service.ConsumedOfferings.Items {
			if u.Via == fleet.RelationshipConfigRef {
				got = append(got, u.Consumption...)
			}
		}
		if len(got) != 1 || got[0].State != "unknown" || got[0].Figures != nil || got[0].Reported == nil || got[0].Environment != "production" {
			t.Errorf("window %v: catalog-service consumption = %+v", window, got)
		}
	}
}

// TestDemoPlacement: the CLI demo's targets say where three services run.
// payments-service runs in production; audit-log's target names the
// environment of its own Stage (an exact match, so the page links the two);
// notification-worker runs in staging, which none of its Stages covers.
func TestDemoPlacement(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{},
		fleetsrc.NewLocalSource("local", "bundles"), fleetsrc.NewTargetStateFileSource("target-state", "fleet-targets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	placed := func(svc string) []string {
		d, err := q.EntityDetail(fleet.KindService, svc)
		if err != nil {
			t.Fatal(err)
		}
		var envs []string
		for _, p := range d.Service.Placement.Items {
			envs = append(envs, p.Environment)
		}
		return envs
	}
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	stages, _ := d.Stages(t.Context(), "")
	envsOf := func(svc string) []string {
		var envs []string
		for _, st := range stages {
			if st.Spec.Service.Name == svc {
				envs = append(envs, st.Spec.Environment)
			}
		}
		return envs
	}
	if got := placed("payments-service"); !slices.Contains(got, "production") {
		t.Errorf("payments-service placement %v, want production", got)
	}
	audit := envsOf("audit-log")
	if got := placed("audit-log"); len(audit) != 1 || !slices.Contains(got, audit[0]) {
		t.Errorf("audit-log placement %v, want its Stage's environment %v", got, audit)
	}
	if got, covered := placed("notification-worker"), envsOf("notification-worker"); !slices.Contains(got, "staging") || slices.Contains(covered, "staging") {
		t.Errorf("notification-worker placement %v with Stages in %v, want staging beside them", got, covered)
	}
}

// hashBundle is the content identity the local fleet source gives a bundle dir.
func hashBundle(t *testing.T, dir string) string {
	t.Helper()
	dirFS := os.DirFS(dir)
	m, err := ignore.Load(dirFS)
	if err != nil {
		t.Fatal(err)
	}
	h, err := lock.HashFS(ignore.FS(dirFS, m))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// readBundle parses the contract in dir and returns it with the dir's FS.
func readBundle(t *testing.T, dir string) (*contract.Contract, fs.FS) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := contract.Parse(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	return c, os.DirFS(dir)
}

// cliStorefront is storefront-web's detail as the CLI demo builds it.
func cliStorefront(t *testing.T) *fleet.ServiceDetailData {
	t.Helper()
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{},
		fleetsrc.NewLocalSource("local", "bundles"), fleetsrc.NewTargetStateFileSource("target-state", "fleet-targets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := fleet.NewQuery(snap).EntityDetail(fleet.KindService, "storefront-web")
	if err != nil {
		t.Fatal(err)
	}
	return d.Service
}

// TestDemoStorefrontEnvironments: storefront-web shows every environment
// state. preview is temporary and expired, staging declares its own owner,
// production falls back to the service owner and canary runs without being
// declared.
func TestDemoStorefrontEnvironments(t *testing.T) {
	p := cliStorefront(t).Placement
	lifetime := func(g fleet.EnvironmentPlacement) string {
		if g.Declaration == nil {
			return "-"
		}
		return g.Declaration.Lifetime
	}
	want := map[string]func(g fleet.EnvironmentPlacement) bool{
		"canary":  func(g fleet.EnvironmentPlacement) bool { return g.Declaration == nil && g.Targets == 1 },
		"preview": func(g fleet.EnvironmentPlacement) bool { return lifetime(g) == "temporary" && g.Declaration.Expired },
		"pr-482":  func(g fleet.EnvironmentPlacement) bool { return lifetime(g) == "temporary" && !g.Declaration.Expired },
		"staging": func(g fleet.EnvironmentPlacement) bool {
			return g.Owner.Provenance == "declared" && g.Owner.Owner == "storefront-qa"
		},
		"production": func(g fleet.EnvironmentPlacement) bool {
			return lifetime(g) == "persistent" && g.Targets == 1 && g.Owner.Provenance == "inferred"
		},
	}
	for _, g := range p.Items {
		if ok, listed := want[g.Environment]; listed && !ok(g) {
			t.Errorf("%s = %+v (declaration %+v)", g.Environment, g, g.Declaration)
		}
		delete(want, g.Environment)
	}
	for env := range want {
		t.Errorf("%s is not listed", env)
	}
	if len(p.Differences) == 0 || p.DifferencesError != "" {
		t.Errorf("differences = %v (%s), want some", p.Differences, p.DifferencesError)
	}
}

// TestDemoChanges: 1.1.0 adds staging, production and preview, 1.3.0 gives
// them lifetimes, an expiry and an owner and adds pr-482, and 1.3.1 retires
// pr-482 again.
func TestDemoChanges(t *testing.T) {
	var envs []fleet.ChangeEvent
	for _, e := range cliStorefront(t).Changes.Items {
		if e.Kind == "environment" && e.Change != "present" {
			envs = append(envs, e)
		}
	}
	find := func(env, change, version string) *fleet.ChangeEvent {
		for i, e := range envs {
			if e.Subject == env && e.Change == change && e.Revision.Version == version {
				return &envs[i]
			}
		}
		return nil
	}
	if find("staging", "added", "1.1.0") == nil || find("pr-482", "added", "1.3.0") == nil || find("pr-482", "removed", "1.3.1") == nil {
		t.Errorf("changes %+v, want staging added in 1.1.0, pr-482 added in 1.3.0 and removed in 1.3.1", envs)
	}
	if e := find("staging", "changed", "1.3.0"); e == nil || !slices.Contains(e.Fields, "owner") || !slices.Contains(e.Fields, "lifetime") {
		t.Errorf("staging change in 1.3.0 = %+v, want lifetime and owner", e)
	}
	if len(envs) != 8 {
		t.Errorf("changes %+v, want three added in 1.1.0, three changed and pr-482 added in 1.3.0 and pr-482 retired in 1.3.1", envs)
	}
}

// TestDemoStorefrontCurrentRevisionMatches: the CLI demo (fleet-targets.yaml)
// and the browser demo (source_fleet.go, built only for wasm, so read as
// text) run storefront-web at the same revision, so both read the same
// current environments.
func TestDemoStorefrontCurrentRevisionMatches(t *testing.T) {
	raw, err := os.ReadFile("source_fleet.go")
	if err != nil {
		t.Fatal(err)
	}
	refs := regexp.MustCompile(`"storefront-web:([0-9.]+)"`).FindAllStringSubmatch(string(raw), -1)
	if len(refs) < 2 {
		t.Fatalf("source_fleet.go storefront-web refs = %v, want the production and canary targets", refs)
	}
	cur := cliStorefront(t).Placement.CurrentRevision
	if cur == nil {
		t.Fatal("the CLI demo has no current storefront-web revision")
	}
	for _, r := range refs {
		if r[1] != cur.Version {
			t.Errorf("source_fleet.go runs storefront-web %s, the CLI demo %s", r[1], cur.Version)
		}
	}
}

// TestDemoOfferingRows: on the demo fleet, postgresql has two providers with
// two owners. Its newest revision, 17.0.0, declares no lifecycle, but its
// targets still run the deprecated 16.1.0, the provider's current revision, so
// the row reads deprecated and postgresql is the only deprecated offering.
// The services whose range stops at 16 still reach the deprecated
// 16.1.0, and each gets one lifecycle item saying the successor is out of its
// range. The clock is pinned before postgresql 16.1.0's sunset, so the answer
// never ages.
func TestDemoOfferingRows(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC) }
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: now},
		fleetsrc.NewLocalSource("local", "bundles"), fleetsrc.NewTargetStateFileSource("target-state", "fleet-targets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	l, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Text: "postgresql"})
	if err != nil {
		t.Fatal(err)
	}
	if l.Total != 1 || l.Entities[0].Owner != "2 owners claim it" || l.Entities[0].Consumers == 0 || l.Entities[0].Lifecycle != fleet.LifecycleDeprecated {
		t.Errorf("postgresql offering = %+v", l.Entities)
	}
	dep, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Lifecycle: fleet.LifecycleDeprecated})
	if err != nil || dep.Total != 1 || dep.Entities[0].Key != "postgresql" {
		t.Errorf("deprecated offerings = %+v (%v)", dep, err)
	}
	items, err := q.Attention(fleet.AttentionFilter{Category: "lifecycle", Limit: fleet.MaxAttentionLimit})
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]string{}
	for _, it := range items.Items {
		codes[it.Service] = it.Code
	}
	if codes["orders-service"] != "SUCCESSOR_OUT_OF_RANGE" || codes["ticketing-service"] != "" {
		t.Errorf("lifecycle items = %v, want orders-service out of range and ticketing-service, which reaches 17.0.0, silent", codes)
	}
}

// TestDemoOfferingRowsNoTarget: with no target the newest readable postgresql
// revision, 17.0.0, speaks, so the row reads supported.
func TestDemoOfferingRowsNoTarget(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleetsrc.NewLocalSource("local", "bundles"))
	if err != nil {
		t.Fatal(err)
	}
	if l, err := fleet.NewQuery(snap).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Text: "postgresql"}); err != nil || l.Total != 1 || l.Entities[0].Lifecycle != fleet.LifecycleSupported {
		t.Errorf("postgresql offering with no target = %+v (%v)", l, err)
	}
}

// TestDemoOfferingSuccessorResolves: postgresql 16.1.0 names 17.0.0 as its
// successor, and the demo ships it, so a ^16 consumer's use resolves the
// successor (inferred, by name) and its range excludes it.
func TestDemoOfferingSuccessorResolves(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleetsrc.NewLocalSource("local", "bundles"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := fleet.NewQuery(snap).EntityDetail(fleet.KindOffering, "postgresql")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range d.Offering.Consumers.Items {
		if u.Consumer.Key == "orders-service" && u.Via == "dependency" {
			if u.ProviderLifecycle == nil || u.SuccessorRange != fleet.RangeUnsatisfied {
				t.Errorf("orders-service use = %+v", u)
			}
			for _, l := range d.Meta.Limitations {
				if l.Code == fleet.LimitationSuccessorUnresolved {
					t.Errorf("successor unresolved: %s", l.Message)
				}
			}
			return
		}
	}
	t.Error("orders-service does not consume postgresql")
}

// TestDemoOfferingTwoProviders: postgresql and postgresql-ha both provide the
// postgresql offering, owned by two teams, and ticketing-service 1.2.1
// consumes the second one.
func TestDemoOfferingTwoProviders(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleetsrc.NewLocalSource("local", "bundles"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := fleet.NewQuery(snap).EntityDetail(fleet.KindOffering, "postgresql")
	if err != nil {
		t.Fatal(err)
	}
	owners := map[string]string{}
	for _, p := range d.Offering.Providers.Items {
		owners[p.Service.Key] = p.Ownership.Owner
	}
	if !reflect.DeepEqual(owners, map[string]string{"postgresql": "infra-data", "postgresql-ha": "platform-data"}) {
		t.Errorf("providers = %v", owners)
	}
	for _, u := range d.Offering.Consumers.Items {
		if u.Consumer.Key == "ticketing-service" && u.Provider.Key == "postgresql-ha" {
			return
		}
	}
	t.Error("ticketing-service does not consume postgresql-ha")
}

// TestDemoOfferingFailedRequest: the CLI demo's adapter could not provision
// ticketing-service 1.2.1's postgresql-ha database, so the postgresql row
// counts one failed request. The wide window reads the file's fixed-date
// reports as current, as its header says.
func TestDemoOfferingFailedRequest(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{FreshnessWindow: 100000 * time.Hour},
		fleetsrc.NewLocalSource("local", "bundles"), fleetsrc.NewTargetStateFileSource("target-state", "fleet-targets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	l, err := fleet.NewQuery(snap).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Failed: true})
	if err != nil {
		t.Fatal(err)
	}
	if l.Total != 1 || l.Entities[0].Key != "postgresql" || l.Entities[0].FailedRequests != 1 {
		t.Errorf("offerings with a failed request = %+v", l.Entities)
	}
}

// TestDemoOfferingPhaseTallyMatchesDetail: over the CLI demo fleet, the
// fleet-wide phase tally of the Offerings list is the sum of the tallies each
// offering page shows, so the figure and the pages never disagree.
func TestDemoOfferingPhaseTallyMatchesDetail(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{FreshnessWindow: 100000 * time.Hour},
		fleetsrc.NewLocalSource("local", "bundles"), fleetsrc.NewTargetStateFileSource("target-state", "fleet-targets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	l, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Limit: fleet.MaxEntityLimit})
	if err != nil {
		t.Fatal(err)
	}
	var phases, consumers fleet.PhaseTally
	add := func(a *fleet.PhaseTally, b fleet.PhaseTally) {
		*a = fleet.PhaseTally{Requested: a.Requested + b.Requested, Provisioning: a.Provisioning + b.Provisioning, Ready: a.Ready + b.Ready,
			Failed: a.Failed + b.Failed, Deleting: a.Deleting + b.Deleting, Unknown: a.Unknown + b.Unknown, ReadyUnsigned: a.ReadyUnsigned + b.ReadyUnsigned}
	}
	for _, r := range l.Entities {
		d, err := q.EntityDetail(fleet.KindOffering, r.Key)
		if err != nil {
			t.Fatal(err)
		}
		add(&phases, d.Offering.Consumers.Phases)
		add(&consumers, d.Offering.Consumers.PhaseConsumers)
	}
	if l.Aggregate.OfferingPhases != phases || l.Aggregate.OfferingPhaseConsumers != consumers || phases == (fleet.PhaseTally{}) {
		t.Errorf("aggregate %+v / %+v, pages %+v / %+v", l.Aggregate.OfferingPhases, l.Aggregate.OfferingPhaseConsumers, phases, consumers)
	}
}

// TestDemoLinked: the operator linked recommender by image digest and
// campaigns by annotation, so the demo lists two linked targets, neither
// workload stays an inferred service, and only recommender, which ran
// uncontracted for 20 minutes first, records an observed replacement that
// attention reports.
func TestDemoLinked(t *testing.T) {
	snap := demoFleet(t)
	signals := map[string]string{}
	for _, tr := range snap.Targets {
		if tr.Link != nil {
			signals[string(tr.ServiceKey)] = tr.Link.Signal
		}
	}
	if want := map[string]string{"recommendations": fleet.LinkSignalImageDigest, "campaign-service": fleet.LinkSignalAnnotation}; !reflect.DeepEqual(signals, want) {
		t.Errorf("linked targets = %v, want %v", signals, want)
	}
	for _, name := range []string{"recommender", "campaigns"} {
		if _, ok := snap.Services[fleet.NewServiceKey(fleet.K8sCaller(prodClusterID, "growth", "Deployment", name))]; ok {
			t.Errorf("the linked %s workload is still an inferred service", name)
		}
	}
	var observed []fleet.Replacement
	for _, r := range snap.Replacements {
		if r.Link == "observed" {
			observed = append(observed, r)
		}
	}
	to := fleet.NewServiceKey("recommendations")
	if len(observed) != 1 || observed[0].From != fleet.NewServiceKey(fleet.K8sCaller(prodClusterID, "growth", "Deployment", "recommender")) ||
		observed[0].To != to || observed[0].Value != demoLinkedDigest || observed[0].At == nil {
		t.Fatalf("observed replacements = %+v", observed)
	}
	l, err := fleet.NewQuery(snap).Attention(fleet.AttentionFilter{Category: "knowledge", Service: string(to)})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(l.Items, func(it fleet.AttentionItem) bool { return it.Code == "INFERRED_REPLACED" }) {
		t.Errorf("no INFERRED_REPLACED item for %s: %+v", to, l.Items)
	}
}

// demoNarrativeFleet is the browser demo's narrative fleet and the index it
// is built from.
func demoNarrativeFleet(t *testing.T) (*EmbedSource, *fleet.FleetSnapshot) {
	t.Helper()
	src := bundlesFS(t)
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	return src, snap
}

// giftCardsDatabase is gift-cards' configuration-reference use of postgresql.
func giftCardsDatabase(t *testing.T, snap *fleet.FleetSnapshot) fleet.OfferingUse {
	t.Helper()
	d, err := fleet.NewQuery(snap).EntityDetail(fleet.KindService, "gift-cards")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(d.Service.ConsumedOfferings.Items, func(u fleet.OfferingUse) bool {
		return u.Via == fleet.RelationshipConfigRef && u.Provider.Key == "postgresql"
	})
	if i < 0 {
		t.Fatalf("gift-cards uses %+v", d.Service.ConsumedOfferings.Items)
	}
	return d.Service.ConsumedOfferings.Items[i]
}

// TestDemoProvisioningReport: the provider's adapter reports gift-cards
// 0.1.0's database Ready in production, signed, and says it reports no
// usage, so the consumption line names it instead of reading as a gap.
func TestDemoProvisioningReport(t *testing.T) {
	_, snap := demoNarrativeFleet(t)
	use := giftCardsDatabase(t, snap)
	if len(use.Provisioning) != 1 || len(use.Consumption) != 1 {
		t.Fatalf("gift-cards postgresql use = %+v", use)
	}
	st, c := use.Provisioning[0], use.Consumption[0]
	type pinned struct {
		phase, producer, env string
		verified             bool
	}
	got, want := pinned{st.Phase, st.Producer, st.Environment, st.Verified}, pinned{"Ready", demoAdapter, "production", true}
	if got != want || !strings.HasPrefix(st.ExternalRef, "PostgreSQLInstance prod/") {
		t.Errorf("status = %+v", st)
	}
	if c.State != "not-reported" || c.Reason != "not reported by "+demoAdapter {
		t.Errorf("consumption = %+v", c)
	}
}

// heldProvision is the one operation gift-cards' test Stage holds once
// the demo wires provisioning, and the delivery that holds it.
func heldProvision(t *testing.T) (*demoDelivery, delivery.OperationObject) {
	t.Helper()
	src, snap := demoNarrativeFleet(t)
	dd, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	dd.provisioning(src, snap)
	ops, _ := dd.Operations(t.Context(), demoProvisionEnv)
	ops = slices.DeleteFunc(ops, func(o delivery.OperationObject) bool { return o.Spec.Type != delivery.TypeProvision })
	if len(ops) != 1 {
		t.Fatalf("provision operations in %s = %d, want 1", demoProvisionEnv, len(ops))
	}
	return dd, ops[0]
}

// TestDemoProvisionPlanHeld: gift-cards' test Stage holds one provision
// Operation, planned by PlanFor over the real bundles: it creates the
// database with the kind the adapter reported, and waits for a person
// because nothing in the browser checks the offering's signature.
func TestDemoProvisionPlanHeld(t *testing.T) {
	_, o := heldProvision(t)
	p := o.Status.Plan
	if o.Spec.Type != delivery.TypeProvision || o.Status.Phase != delivery.PhaseHeld || p == nil || p.Predicted != delivery.PredictHeld || p.Provision == nil {
		t.Fatalf("operation %s = %+v", o.Metadata.Name, o.Status)
	}
	if !strings.HasPrefix(o.Metadata.Name, "gift-cards-provision-") || o.Spec.Params.PlanDigest != delivery.ProvisionPlanDigest(p.Provision.Changes) {
		t.Errorf("name %s, plan digest %s", o.Metadata.Name, o.Spec.Params.PlanDigest)
	}
	want := delivery.ProvisionChange{Action: delivery.ProvisionCreate, Kind: "PostgreSQLInstance", Namespace: demoProvisionEnv,
		Name: delivery.ResourceName("commerce", "gift-cards", "database", demoProvisionEnv), Offering: "postgresql", Stateful: true}
	if ch := p.Provision.Changes; len(ch) != 1 || !provisionChangeIs(ch[0], want) {
		t.Errorf("changes = %+v", ch)
	}
	if !p.Floor.Human || !strings.Contains(p.Question, "cannot tell whether offering postgresql") {
		t.Errorf("floor %+v question %q", p.Floor, p.Question)
	}
}

// provisionChangeIs compares the fields the demo pins.
func provisionChangeIs(c, want delivery.ProvisionChange) bool {
	return c.Action == want.Action && c.Kind == want.Kind && c.Namespace == want.Namespace && c.Name == want.Name &&
		c.Offering == want.Offering && c.Stateful == want.Stateful && c.Destructive == want.Destructive
}

// TestDemoProvisionRefused: the demo's one refused provision is a signed
// record read back with the tab's key, citing the offering's own parameter
// check: ParameterOutOfRange, the code block.Check gives tiered offering or
// not.
func TestDemoProvisionRefused(t *testing.T) {
	dd, _ := heldProvision(t)
	refusals, err := dd.PublishRefusals(t.Context(), "")
	if err != nil || len(refusals.Provision) != 1 {
		t.Fatalf("refusals = %+v, %v", refusals, err)
	}
	r := refusals.Provision[0]
	if !r.Verified || r.Record == "" || !slices.Equal(r.Codes, []refusal.Code{refusal.ParameterOutOfRange}) || r.Next == "" {
		t.Errorf("refused provision = %+v", r)
	}
	if len(r.Refused) != 1 || !strings.Contains(r.Refused[0], "<= 1000") {
		t.Errorf("refused = %v", r.Refused)
	}
}
