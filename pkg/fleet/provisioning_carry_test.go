package fleet

import (
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/evidence"
)

// carryObject is the object the adapter reports it provisioned for orders'
// db in production, in namespace shop.
const carryObject = "XPostgreSQL shop/orders-db-production"

// ordersRev is orders at version asking for a pinned postgresql db with
// storageGi 10 and, in production, the values file values/production.yaml
// (production holds, unless mods change it).
func ordersRev(version string, production string, mods ...func(*contract.Contract)) RawRevision {
	c := svc24("orders", version, "")
	c.Configurations = []contract.Configuration{{Name: "db", Ref: pgRef("postgresql"), Values: map[string]any{"storageGi": 10}}}
	c.Environments = []contract.Environment{{Name: "production", File: "values/production.yaml"}}
	for _, m := range mods {
		m(c)
	}
	return ociRev(acme, c, fstest.MapFS{"values/production.yaml": {Data: []byte(production)}})
}

// prodValues is the production values file both revisions ship unless a
// case changes it.
const prodValues = "db:\n  tier: gold\n"

// earlierReport is a fresh, signed Ready report about orders 1.2.0's db in
// production.
func earlierReport(mods ...func(*RawProvisioning)) RawProvisioning {
	return report(append([]func(*RawProvisioning){func(r *RawProvisioning) {
		r.Digest, r.ExternalRef = testDigest(acme, "orders", "1.2.0"), carryObject
	}}, mods...)...)
}

// carryRead reads orders 1.3.0's db in production in shop, with 1.2.0 read
// through Earlier.
func carryRead(cur, earlier RawRevision, raws ...RawProvisioning) evidence.Observation {
	return ConfigurationsProvisioned(ConfigurationsRead{Domain: acme, Digest: cur.Digest, Environment: "production", Namespace: "shop",
		Bundle: cur.Bundle, Names: []string{"db"}, Raws: raws, Now: fixedNow(),
		Earlier: func(d string) *contract.Bundle {
			if d == earlier.Digest {
				return earlier.Bundle
			}
			return nil
		}})[0]
}

const notCarried = "last report is for 1.2.0; 1.3.0 has no report yet"

// unreadEarlier is the reason when 1.2.0 was not read: no report of it may
// carry, or it could not be read, so only its digest is known.
var unreadEarlier = "last report is for " + testDigest(acme, "orders", "1.2.0") + "; 1.3.0 has no report yet"

// A new revision whose request for the database is unchanged is covered by
// the earlier revision's signed Ready report: it raises no provision, so no
// report about it ever comes. Anything that changes the request, the
// resource or the report's standing leaves it Unknown with why.
func TestConfigurationsProvisionedCarriesAnUnchangedRequest(t *testing.T) {
	stale := fixedNow().Add(-25 * time.Hour)
	ifaceRef := "oci://" + acme + "/interfaces/postgresql@" + testDigest(acme, "postgresql", "16.1.0")
	cases := []struct {
		name    string
		cur     RawRevision
		earlier RawRevision
		report  RawProvisioning
		detail  string // "" for covered
	}{
		{"unchanged", ordersRev("1.3.0", prodValues), ordersRev("1.2.0", prodValues), earlierReport(), ""},
		{"storageGi changed", ordersRev("1.3.0", prodValues, func(c *contract.Contract) { c.Configurations[0].Values["storageGi"] = 20 }),
			ordersRev("1.2.0", prodValues), earlierReport(), notCarried},
		{"production values changed", ordersRev("1.3.0", "db:\n  tier: silver\n"), ordersRev("1.2.0", prodValues), earlierReport(), notCarried},
		{"offering digest changed", ordersRev("1.3.0", prodValues, func(c *contract.Contract) {
			c.Configurations[0].Ref = "oci://" + acme + "/postgresql@" + testDigest(acme, "postgresql", "16.2.0")
		}), ordersRev("1.2.0", prodValues), earlierReport(), notCarried},
		{"another resource namespace", ordersRev("1.3.0", prodValues), ordersRev("1.2.0", prodValues),
			earlierReport(func(r *RawProvisioning) { r.ExternalRef = "XPostgreSQL other/orders-db-production" }), notCarried},
		{"a cluster-scoped resource", ordersRev("1.3.0", prodValues), ordersRev("1.2.0", prodValues),
			earlierReport(func(r *RawProvisioning) { r.ExternalRef = "XPostgreSQL orders-db-production" }), notCarried},
		{"unsigned", ordersRev("1.3.0", prodValues), ordersRev("1.2.0", prodValues),
			earlierReport(func(r *RawProvisioning) { r.Verified, r.AcceptedAt = false, nil }), unreadEarlier},
		{"not Ready", ordersRev("1.3.0", prodValues), ordersRev("1.2.0", prodValues),
			earlierReport(func(r *RawProvisioning) { r.Phase = "Provisioning" }), unreadEarlier},
		{"stale", ordersRev("1.3.0", prodValues), ordersRev("1.2.0", prodValues),
			earlierReport(func(r *RawProvisioning) { r.ObservedAt, r.AcceptedAt = stale, &stale }), "the last report is older than the provisioning window"},
		{"the earlier revision asked for no db", ordersRev("1.3.0", prodValues),
			ordersRev("1.2.0", prodValues, func(c *contract.Contract) { c.Configurations = nil }), earlierReport(), notCarried},
		{"an interface ref", ordersRev("1.3.0", prodValues, func(c *contract.Contract) { c.Configurations[0].Ref = ifaceRef }),
			ordersRev("1.2.0", prodValues, func(c *contract.Contract) { c.Configurations[0].Ref = ifaceRef }), earlierReport(), notCarried},
		{"an unpinned ref", ordersRev("1.3.0", prodValues, func(c *contract.Contract) { c.Configurations[0].Ref = "oci://" + acme + "/postgresql:16" }),
			ordersRev("1.2.0", prodValues, func(c *contract.Contract) { c.Configurations[0].Ref = "oci://" + acme + "/postgresql:16" }), earlierReport(), notCarried},
		{"an unreadable values file", ordersRev("1.3.0", "db: [1]\n"), ordersRev("1.2.0", "db: [1]\n"), earlierReport(), notCarried},
		{"another service's bundle at the digest", ordersRev("1.3.0", prodValues),
			ordersRev("1.2.0", prodValues, func(c *contract.Contract) { c.Service.Name = "billing" }), earlierReport(), unreadEarlier},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := carryRead(tc.cur, tc.earlier, tc.report)
			if tc.detail != "" {
				if got.Outcome != evidence.Insufficient || got.Detail != tc.detail {
					t.Fatalf("observation = %+v, want Insufficient %q", got, tc.detail)
				}
				return
			}
			p, err := got.GetProvisionedObservation()
			if got.Outcome != evidence.Observed || err != nil || p.Phase != evidence.PhaseReady || p.Environment != "production" ||
				p.ExternalRef != carryObject {
				t.Fatalf("observation = %+v (%+v, %v), want Observed Ready", got, p, err)
			}
		})
	}
}

// Without a reader of earlier revisions, or one that cannot read them, a
// report about an earlier revision reads as that revision's.
func TestConfigurationsProvisionedUnreadEarlierRevision(t *testing.T) {
	cur := ordersRev("1.3.0", prodValues)
	for name, earlier := range map[string]func(string) *contract.Bundle{"none": nil, "unreadable": func(string) *contract.Bundle { return nil }} {
		got := ConfigurationsProvisioned(ConfigurationsRead{Domain: acme, Digest: cur.Digest, Environment: "production", Namespace: "shop",
			Bundle: cur.Bundle, Names: []string{"db"}, Raws: []RawProvisioning{earlierReport()}, Earlier: earlier, Now: fixedNow()})
		if got[0].Outcome != evidence.Insufficient || got[0].Detail != unreadEarlier {
			t.Errorf("%s: observation = %+v", name, got[0])
		}
	}
}

// Only the MaxEarlierRevisions revisions with the newest report that may
// carry are read; another service's report and an invalid digest are never
// read as revisions of the consumer.
func TestConfigurationsProvisionedBoundsEarlierReads(t *testing.T) {
	cur := ordersRev("1.3.0", prodValues)
	var raws []RawProvisioning
	for i, v := range []string{"1.0.0", "1.1.0", "1.2.0", "1.2.1", "1.2.2"} {
		at := fixedNow().Add(-time.Duration(10-i) * time.Minute)
		raws = append(raws, earlierReport(func(r *RawProvisioning) {
			r.Digest, r.Producer, r.ObservedAt, r.AcceptedAt = testDigest(acme, "orders", v), "adapter-"+v, at, &at
		}))
	}
	older := fixedNow().Add(-time.Hour)
	raws = append(raws,
		earlierReport(func(r *RawProvisioning) {
			r.Digest, r.ObservedAt, r.AcceptedAt = testDigest(acme, "orders", "1.2.2"), older, nil
		}),
		earlierReport(func(r *RawProvisioning) { r.Service = "billing" }),
		earlierReport(func(r *RawProvisioning) { r.Digest = "sha256:short" }))
	var read []string
	ConfigurationsProvisioned(ConfigurationsRead{Domain: acme, Digest: cur.Digest, Environment: "production", Namespace: "shop",
		Bundle: cur.Bundle, Names: []string{"db"}, Raws: raws, Now: fixedNow(),
		Earlier: func(d string) *contract.Bundle { read = append(read, d); return nil }})
	want := map[string]bool{testDigest(acme, "orders", "1.2.0"): true, testDigest(acme, "orders", "1.2.1"): true, testDigest(acme, "orders", "1.2.2"): true}
	if len(read) != MaxEarlierRevisions {
		t.Fatalf("read %v, want the %d newest", read, MaxEarlierRevisions)
	}
	for _, d := range read {
		if !want[d] {
			t.Errorf("read %s, not one of the newest", d)
		}
	}
}

// The fleet's offering use reads the same coverage: an unchanged 1.3.0
// running in shop is covered by 1.2.0's report, and only while the fleet
// sees 1.3.0 run in the namespace the report's resource lives in.
func TestOfferingUseCarriesAnUnchangedRequest(t *testing.T) {
	running := func(ns string) RawTarget {
		return RawTarget{Scope: ns, Kind: SourceKindKubernetes, Name: "orders", Service: "orders", Domain: acme,
			Digest: testDigest(acme, "orders", "1.3.0"), Compliance: StatusCompliant, Labels: map[string]string{TargetEnvironmentLabel: "production"}}
	}
	cases := []struct {
		name    string
		targets []RawTarget
		want    string
	}{
		{"running in shop", []RawTarget{running("shop")}, "production Ready reported=Ready stale=false conflict=[] verified=true source=evidence-0/evidence-http rev=1.2.0 reason="},
		{"running nowhere", nil, "production Unknown reported=Ready stale=false conflict=[] verified=true source=evidence-0/evidence-http rev=1.2.0 reason=" + notCarried},
		{"running in two namespaces", []RawTarget{running("shop"), running("other")},
			"production Unknown reported=Ready stale=false conflict=[] verified=true source=evidence-0/evidence-http rev=1.2.0 reason=" + notCarried},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := &Collection{Revisions: []RawRevision{provider("postgresql"), ordersRev("1.2.0", prodValues), ordersRev("1.3.0", prodValues)},
				Targets: tc.targets}
			u, _ := use(t, NewQuery(provisioningSnap(t, 0, base, []RawProvisioning{earlierReport()})), "orders", "postgresql", RelationshipConfigRef)
			if len(u.Provisioning) != 1 || statusLine(u.Provisioning[0]) != tc.want {
				t.Errorf("statuses = %+v\nwant %s", u.Provisioning, tc.want)
			}
		})
	}
}

// runningNamespace knows no namespace for a service the snapshot does not
// hold, and skips a target key with no record.
func TestRunningNamespaceEdges(t *testing.T) {
	rev := &ContractRevision{Key: "r", ServiceKey: "s"}
	if ns := (&Query{snap: &FleetSnapshot{}}).runningNamespace(rev, "production"); ns != "" {
		t.Errorf("no service: %q", ns)
	}
	q := &Query{snap: &FleetSnapshot{Services: map[ServiceKey]*ServiceRecord{"s": {Targets: []TargetKey{"gone"}}}}}
	if ns := q.runningNamespace(rev, "production"); ns != "" {
		t.Errorf("no target record: %q", ns)
	}
}
