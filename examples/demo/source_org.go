package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/finding"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/runrecord"
)

// The organization around the narrative: the teams whose services fill the
// default demo to the size of the approved mockup (#600, maintainer
// amendment 2026-12-01). The narrative bundles stay as they are; these
// contracts are generated in memory, the way internal/fleetgen builds its
// fleets, and are never published. Team payments, the signed-in person's
// (alice's), owns 24 of them and has real work: two fail their runtime
// checks, one is below its readiness minimum and one accepts a major its
// provider does not run.

// orgRegistry is where the organization's contracts live.
const orgRegistry = "oci://teams.demo.pacto.local/"

// orgDomains are the business domains, their team and their services.
var orgDomains = []struct {
	domain, team string
	names        []string
}{
	{"payments", "payments", []string{"payments-reconciler", "payments-ledger", "payments-batch", "payments-worker", "payments-webhooks",
		"payments-router", "refunds-service", "payouts-service", "chargebacks-service", "settlement-reports"}},
	{"identity", "identity-team", []string{"identity-webhooks", "session-service", "mfa-service"}},
	{"search", "search-team", []string{"search-query", "search-suggest"}},
	{"loyalty", "growth-team", []string{"loyalty-points", "rewards-ledger"}},
	{"reviews", "reviews-team", []string{"reviews-service", "ratings-aggregator"}},
	{"media", "media-team", []string{"media-transcoder", "image-resizer"}},
	{"messaging", "messaging-team", []string{"notification-router", "sms-gateway", "push-service"}},
	{"analytics", "data-platform", []string{"clickstream-collector", "metrics-rollup"}},
	{"support", "support-team", []string{"ticket-router", "chat-service"}},
	{"pricing", "pricing-team", []string{"price-engine", "tax-calculator"}},
	{"inventory", "logistics-team", []string{"stock-reservations", "warehouse-sync"}},
	{"marketplace", "partner-integrations", []string{"seller-onboarding", "partner-graph"}},
	{"mobile", "mobile-team", []string{"mobile-bff", "app-config-service"}},
	{"risk", "risk", []string{"risk-scoring", "sanctions-screening"}},
	{"tax", "finance-team", []string{"vat-filing", "invoice-pdf"}},
	{"content", "content-team", []string{"cms-service", "translations-service"}},
	// More of team payments, after the rest so every service above keeps its
	// place: alice's team owns more than a page of services (24).
	{"payments", "payments", []string{"card-tokens", "fx-rates", "payment-limits", "payment-methods", "wallet-service", "disputes-service",
		"billing-cycles", "subscription-billing", "ledger-exports", "merchant-accounts", "payment-links", "installments-service",
		"fee-calculator", "payout-scheduler"}},
}

// orgShowcase is the generated service as full as the mockup's invoices:
// it fails its runtime checks, claims postgresql, redis and the object
// store, labels its data confidential and runs in more than a page of
// places (the parity gate's service, contract, compare and revision pages).
const orgShowcase = "payments-reconciler"

// orgShowcaseRegions are the regions orgShowcase's production also runs in.
var orgShowcaseRegions = []string{"us-east-1", "us-east-2", "us-west-1", "us-west-2", "ca-central-1", "sa-east-1",
	"eu-central-1", "eu-north-1", "eu-south-1", "ap-south-1", "ap-northeast-1", "ap-southeast-2"}

// orgSvc is one generated service: its place in the table and what it depends on.
type orgSvc struct {
	i                    int // position over the whole table
	name, domain, team   string
	first                bool   // the first service of its domain
	prev                 string // the service before it in its domain, which it calls
	minor                int    // the minor its production runs
	outOfRange, belowMin bool
	failing              bool // its production target fails its runtime checks
}

// orgServices is the table, flattened in order.
func orgServices() []orgSvc {
	var out []orgSvc
	for _, d := range orgDomains {
		for k, n := range d.names {
			s := orgSvc{i: len(out), name: n, domain: d.domain, team: d.team, first: k == 0, minor: 2 + (len(out)*3)%7}
			if k > 0 {
				s.prev = d.names[k-1]
			}
			switch n {
			case "payments-reconciler", "payments-worker", "media-transcoder", "sms-gateway":
				s.failing = true
			case "payments-batch", "chargebacks-service":
				s.belowMin = true
			case "payments-webhooks":
				s.outOfRange = true
			}
			out = append(out, s)
		}
	}
	return out
}

// orgByName finds a generated service.
func orgByName(name string) (orgSvc, bool) {
	for _, s := range orgServices() {
		if s.name == name {
			return s, true
		}
	}
	return orgSvc{}, false
}

// version is the s's version m minors past its production one (m may be negative).
func (s orgSvc) version(m int) string { return fmt.Sprintf("1.%d.0", s.minor+m) }

// orgOpenAPI is every generated service's interface.
var orgOpenAPI = []byte("openapi: 3.0.3\ninfo:\n  title: api\n  version: 1.0.0\npaths:\n  /status:\n    get:\n      responses:\n        \"200\":\n          description: ok\n")

// orgHeldMajor is orgShowcase's next major, published and held: it removes
// GET /status, which the revision its targets run serves, and no target runs
// it, so its history step is held (the parity gate's revision page).
const orgHeldMajor = "2.0.0"

// orgOpenAPIHeld is orgHeldMajor's interface: /status moved under /v2.
var orgOpenAPIHeld = bytes.Replace(orgOpenAPI, []byte("  /status:"), []byte("  /v2/status:"), 1)

// bundle is the contract of s at version; golden is the http-service digest
// the services cut from the golden path name as their origin.
func (s orgSvc) bundle(version, golden string) (*contract.Bundle, *contract.Document, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "pactoVersion: \"2.5\"\nservice:\n  name: %s\n  version: %s\n  domain: %s\n  summary: The %s service of the %s domain\n  owner:\n    team: %s\n",
		s.name, version, s.domain, strings.ReplaceAll(s.name, "-", " "), s.domain, s.team)
	if s.i%2 == 0 && golden != "" {
		fmt.Fprintf(&b, "  origin:\n    ref: oci://ghcr.io/trianalab/pacto/http-service:1.0.0\n    digest: %s\n", golden)
	}
	b.WriteString("interfaces:\n  - name: api\n    type: openapi\n    ref: interfaces/openapi.yaml\n    visibility: internal\ndependencies:\n")
	dep := func(name, compat string, required bool) {
		fmt.Fprintf(&b, "  - name: %s\n    ref: oci://ghcr.io/trianalab/pacto/%s\n    required: %t\n    compatibility: \"%s\"\n", name, name, required, compat)
	}
	// The offerings they consume: four services in five a PostgreSQL
	// database (more than a page of 50 consumers), every third a Redis cache,
	// every fourth the event bus. postgresql 16 is deprecated for 17: most
	// already accept both, every sixth still asks for 16 only and is told to
	// widen its range.
	if s.i%6 == 0 {
		dep("postgresql", "^16.0.0", true)
	} else if s.i%5 != 4 {
		dep("postgresql", ">=16.0.0 <18.0.0", true)
	}
	if s.i%3 == 0 {
		dep("redis", "^7.0.0", false)
	}
	if s.i%4 == 1 {
		dep("event-bus", "^3.0.0", true)
	}
	s.showcaseClaim(&b, version)
	switch {
	case s.outOfRange:
		dep(s.prev, "^2.0.0", true) // its provider runs 1.x
	case s.prev != "":
		dep(s.prev, "^1.0.0", true)
	case s.domain == "payments":
		dep("payments-service", "^2.0.0", true)
	default:
		dep("api-gateway", "^1.0.0", false)
	}
	b.WriteString("workload: service\ncapabilities:\n  - type: health\n  - type: metrics\n")
	if s.declaresReadiness() {
		runbook := "done"
		if s.belowMin {
			runbook = "not-done"
		}
		fmt.Fprintf(&b, "readiness:\n  minScore: 80\n  expires: \"%s\"\n  claims:\n"+
			"    - id: dashboard\n      type: url\n      category: observability\n      status: done\n      evidence: https://grafana.example/d/%s\n      weight: 50\n"+
			"    - id: runbook\n      type: document\n      category: incident-response\n      status: %s\n      evidence: https://runbooks.example/%s\n      weight: 50\n",
			demoNow().AddDate(1, 0, 0).Format(time.DateOnly), s.name, runbook, s.name)
	}
	if s.name == orgShowcase {
		b.WriteString("metadata:\n  acme.io/data-classification: confidential\n  acme.io/cost-center: cc-4410\n")
	}
	return s.parse(version, []byte(b.String()))
}

// showcaseClaim writes orgShowcase's object store dependency: from its
// production version on it also claims the object store.
func (s orgSvc) showcaseClaim(b *strings.Builder, version string) {
	if s.name == orgShowcase && version >= s.version(0) {
		fmt.Fprintf(b, "  - name: objectstore\n    ref: %sobjectstore\n    required: true\n    compatibility: \"^1.0.0\"\n", demoRegistry)
	}
}

// declaresReadiness: two services in three declare readiness, every service
// below its minimum does, and orgShowcase, like the mockup's invoices, does not yet.
func (s orgSvc) declaresReadiness() bool {
	return (s.i%3 != 2 || s.belowMin) && s.name != orgShowcase
}

// parse is the bundle of s's contract yml at version.
func (s orgSvc) parse(version string, yml []byte) (*contract.Bundle, *contract.Document, error) {
	c, doc, err := contract.ParseDocument(yml)
	if err != nil {
		return nil, nil, fmt.Errorf("%s %s: %w", s.name, version, err)
	}
	api := orgOpenAPI
	if s.name == orgShowcase && version == orgHeldMajor {
		api = orgOpenAPIHeld
	}
	files := fstest.MapFS{"pacto.yaml": {Data: yml}, "interfaces/openapi.yaml": {Data: api}}
	return &contract.Bundle{Contract: c, RawYAML: yml, FS: files}, doc, nil
}

// orgDigest is a stable digest of what s names.
func orgDigest(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, " ")))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// orgRevisions are three revisions of every generated service: the one
// before production, production's and the next one, which test runs, and
// orgShowcase's held major.
func orgRevisions(golden string) ([]fleet.RawRevision, map[string]*contract.Bundle, error) {
	var out []fleet.RawRevision
	refs := map[string]*contract.Bundle{}
	for _, s := range orgServices() {
		vs := []string{s.version(-1), s.version(0), s.version(1)}
		if s.name == orgShowcase {
			vs = append(vs, orgHeldMajor)
		}
		for m, v := range vs {
			m-- // -1 before production, 0 production, then newer
			b, doc, err := s.bundle(v, golden)
			if err != nil {
				return nil, nil, err
			}
			dg := orgDigest("contract", s.name, v)
			ref := orgRegistry + s.name + "@" + dg
			at := demoNow().Add(-time.Duration(2-m) * 26 * time.Hour)
			out = append(out, fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(orgRegistry, s.name, v), ResolvedRef: ref, Digest: dg, FetchedAt: &at})
			refs[ref] = b
		}
	}
	return out, refs, nil
}

// orgTargets are where the generated services run on the hub: production
// and staging. Four fail their runtime checks in production; every target is
// fresh.
func orgTargets() []fleet.RawTarget {
	fresh := demoNow().Add(-20 * time.Minute)
	var out []fleet.RawTarget
	for _, s := range orgServices() {
		prod := orgTarget(s, s.domain, "production", "eu-west-1", 0, fresh)
		if s.failing {
			prod.Compliance = fleet.StatusNonCompliant
			prod.Findings = []finding.Finding{
				{Code: finding.CodeInterfaceAbsent, Severity: finding.SeverityError, Category: finding.CategoryRuntimeDrift, Subject: finding.SubjectRef{Kind: "interface", Name: "api"}, Message: "nothing listens on the declared api interface"},
				{Code: finding.CodeInterfaceProtocolMismatch, Severity: finding.SeverityError, Category: finding.CategoryRuntimeDrift, Subject: finding.SubjectRef{Kind: "interface", Name: "api"}, Message: "the api interface answers with a protocol other than the declared OpenAPI one"},
			}
		}
		out = append(out, prod, orgTarget(s, s.domain+"-staging", "staging", "eu-west-1", 1, fresh))
		if s.name == orgShowcase {
			// more than a page of places: its production in a dozen regions
			for _, r := range orgShowcaseRegions {
				out = append(out, orgTarget(s, s.domain+"-"+r, "production", r, 0, fresh))
			}
		}
	}
	return out
}

// orgMemberTargets are the generated services a member cluster runs, read
// from its own target snapshot: every third service, alternating between
// eu-prod and us-west, in the member's own namespaces.
func orgMemberTargets(member string) []fleet.RawTarget {
	at := map[string]struct {
		k              int
		prefix, region string
	}{"eu-prod": {0, "eu-", "eu-central-1"}, "us-west": {1, "us-", "us-west-2"}}[member]
	if at.prefix == "" {
		return nil
	}
	fresh := demoNow().Add(-2 * time.Minute)
	var out []fleet.RawTarget
	for _, s := range orgServices() {
		if s.i%3 == 0 && (s.i/3)%2 == at.k {
			out = append(out, orgTarget(s, at.prefix+s.domain, "production", at.region, 0, fresh))
		}
	}
	return out
}

// orgTarget is s running its version m in namespace for env.
func orgTarget(s orgSvc, namespace, env, region string, m int, at time.Time) fleet.RawTarget {
	v := s.version(m)
	return fleet.RawTarget{Scope: namespace, Kind: "Deployment", Name: s.name, Service: s.name,
		ResolvedRef: orgRegistry + s.name + ":" + v, Compliance: fleet.StatusCompliant,
		Coverage: &fleet.Coverage{Evaluated: 5, Required: 5}, EvidenceAt: &at, ReconciledAt: &at,
		Labels:          map[string]string{"env": env, "region": region, "app.kubernetes.io/name": s.name, "team": s.team},
		ObservedRuntime: map[string]any{"replicas": 1 + (s.i+m)%4, "image": "registry.example/" + s.domain + "/" + s.name + ":" + v}}
}

// orgStats are the run records of the generated services over the last two
// weeks: each change diffed, gated, published and promoted through test then
// prod; every fifth change of a service with consumers is BREAKING and stopped
// at the gate. The newest day carries some of each, so Home's "What Pacto did
// for you" has wins to list.
func orgStats(now time.Time) ([]runrecord.Record, error) {
	var services []story.StatsService
	var events []story.StatsEvent
	for _, s := range orgServices() {
		services = append(services, story.StatsService{Name: s.name, Stages: []story.StatsStage{
			{Namespace: story.Test, Name: s.name, Environment: story.Test, Upstream: "artifact"},
			{Namespace: story.Prod, Name: s.name, Environment: story.Prod, Upstream: "stage:" + story.Test + "/" + s.name},
		}})
		running := map[string]int{}
		for c := 1; c <= 4; c++ {
			// change c of service s, the newest (c = 4) in the last day
			at := time.Duration(4-c)*84*time.Hour + time.Duration(5+s.i%12)*time.Hour
			ev := func(d time.Duration, e story.StatsEvent) {
				e.At, e.Service, e.History = at-d, s.name, true
				events = append(events, e)
			}
			if (c+s.i)%5 == 0 && s.prev != "" {
				ev(0, story.StatsEvent{Kind: runrecord.KindDiff, From: c - 1, To: c, Classification: "BREAKING"})
				ev(10*time.Minute, story.StatsEvent{Kind: runrecord.KindImpact, From: c - 1, To: c, Classification: "BREAKING",
					Verdict: runrecord.VerdictBlocked, Reason: "CONSUMERS_INCOMPATIBLE", Blocking: 1, Compatible: 1})
				continue
			}
			ev(0, story.StatsEvent{Kind: runrecord.KindDiff, From: c - 1, To: c, Classification: "NON_BREAKING"})
			ev(10*time.Minute, story.StatsEvent{Kind: runrecord.KindImpact, From: c - 1, To: c, Classification: "NON_BREAKING",
				Verdict: runrecord.VerdictClear, Reason: "NOT_BREAKING", Compatible: 1 + s.i%3})
			ev(20*time.Minute, story.StatsEvent{Kind: runrecord.KindPublish, From: c - 1, To: c, Classification: "NON_BREAKING"})
			for k, env := range []string{story.Test, story.Prod} {
				if c == 4 && k == 1 && s.i%2 == 1 {
					break // the newest change of every second service has not reached prod yet
				}
				ev(time.Duration(1+k*3)*time.Hour, story.StatsEvent{Kind: runrecord.KindOperation, Type: delivery.TypePromote, Stage: env,
					From: running[env], To: c, Outcome: string(delivery.Succeeded), Verification: string(delivery.Verified), Actor: story.Promoter})
				running[env] = c
			}
		}
	}
	return story.Records(now, services, events)
}

// orgAuditObjects are the Audit log's objects beyond the first services the
// narrative history keeps: every other declared service, each data source
// and each cluster, so every entity page has its own events.
func orgAuditObjects(services, sources, clusters []string) []auditDemoObject {
	var out []auditDemoObject
	for i, s := range services {
		out = append(out, auditDemoObject{path: "ghcr.io/acme/" + s, name: s, kind: auditContract, revisions: 1 + i%3})
	}
	for _, s := range sources {
		out = append(out, auditDemoObject{path: "registry.eu.acme.io/platform/sources/" + s, name: s, kind: auditEvidence, revisions: 2})
	}
	for _, c := range clusters {
		out = append(out, auditDemoObject{path: "registry.eu.acme.io/platform/clusters/" + c, name: c, kind: auditDecision, revisions: 2})
	}
	return out
}

// orgAudit is orgAuditObjects for the fleet q holds: the declared services
// past the narrative history's first twelve, its sources and its clusters.
func orgAudit(q *fleet.Query) []auditDemoObject {
	services := auditServices(q)
	snap := q.SnapshotForSerialization()
	var sources, clusters []string
	for _, s := range snap.Sources {
		sources = append(sources, s.ID)
	}
	for _, c := range snap.Clusters {
		if c.Name != "" {
			clusters = append(clusters, c.Name)
		}
	}
	return orgAuditObjects(services[min(len(services), 12):], sources, clusters)
}
