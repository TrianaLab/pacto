// Package orgfleet generates the organization around the demo's narrative:
// the teams whose services fill the default demo to a real organization's size
// (#600, maintainer amendment 2026-12-01). The WebAssembly demo holds
// these contracts in memory; the Compose and Kubernetes demos publish the
// same bytes, so all three show one fleet. Team payments, the signed-in
// person's (alice's), owns 24 of them and has real work: two fail their
// runtime checks, one is below its readiness minimum and one accepts a major
// its provider does not run.
package orgfleet

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// GoldenDigest is the digest of the narrative's http-service 1.0.0 golden
// path, which every second generated service names as its origin. The
// narrative's published bundles never move, so neither does this; the demo's
// tests check it against the bundle.
const GoldenDigest = "sha256:077937b6249c6a7e1e47d7affdc54e6d4c57c14f3e339e0092d43a12b2659649"

// ObjectStore is the narrative's object store offering, which Showcase claims.
const ObjectStore = "oci://demo.pacto.local/objectstore"

// Domains are the business domains, their team and their services.
var Domains = []struct {
	Domain, Team string
	Names        []string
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
	// receipts, whose service-wide raise team payments decides (the demo's
	// raiseRamp); last, so no other service's place moves
	{"payments", "payments", []string{"receipts"}},
	// payments-sandbox declares no owner, so a domain has services nobody
	// declared (the domain page's "No owner declared" team):
	// published, never deployed, so no target, Stage or run record moves; last,
	// so no other service's place moves
	{"payments", "", []string{"payments-sandbox"}},
}

// Showcase is the generated service with the fullest contract: it fails its runtime checks, claims postgresql, redis and the object
// store, labels its data confidential and runs in more than a page of
// places (the route map's service, contract, compare and revision pages).
const Showcase = "payments-reconciler"

// Second is the generated service behind the route map's second contract page: it fails its runtime checks (the
// Code's diff against what runs), declares no readiness, claims postgresql
// alone, and carries the metadata, configurations and provider SPIFFE ID
// Showcase carries and a held major of its own.
const Second = "sms-gateway"

// shaped reports whether s carries the fullest contract data: Showcase or Second.
func (s Service) shaped() bool { return s.Name == Showcase || s.Name == Second }

// ShowcaseRegions are the regions Showcase's production also runs in.
var ShowcaseRegions = []string{"us-east-1", "us-east-2", "us-west-1", "us-west-2", "ca-central-1", "sa-east-1",
	"eu-central-1", "eu-north-1", "eu-south-1", "ap-south-1", "ap-northeast-1", "ap-southeast-2"}

// HeldMajor is Showcase's next major, published and held: it removes
// GET /status, which the revision its targets run serves, and no target runs
// it, so its history step is held (the route map's revision page).
const HeldMajor = "2.0.0"

// Service is one generated service: its place in the table and what it depends on.
type Service struct {
	I                    int // position over the whole table
	Name, Domain, Team   string
	First                bool   // the first service of its domain
	Prev                 string // the service before it in its domain, which it calls
	Minor                int    // the minor its production runs
	OutOfRange, BelowMin bool
	Failing              bool // its production target fails its runtime checks
}

// Deployed says whether s runs anywhere: every service but the unowned one.
func (s Service) Deployed() bool { return s.Team != "" }

// Services is the table, flattened in order.
func Services() []Service {
	var out []Service
	for _, d := range Domains {
		for k, n := range d.Names {
			s := Service{I: len(out), Name: n, Domain: d.Domain, Team: d.Team, First: k == 0, Minor: 2 + (len(out)*3)%7}
			if k > 0 {
				s.Prev = d.Names[k-1]
			}
			switch n {
			case "payments-reconciler", "payments-worker", "media-transcoder", "sms-gateway":
				s.Failing = true
			case "payments-batch":
				s.BelowMin = true
			case "chargebacks-service":
				// the seed spec's change waiting at prod on readiness: 1.3.0, the next version, scores 50 of 80
				s.BelowMin, s.Minor = true, 2
			case "payments-webhooks":
				s.OutOfRange = true
			}
			out = append(out, s)
		}
	}
	return out
}

// ByName finds a generated service.
func ByName(name string) (Service, bool) {
	for _, s := range Services() {
		if s.Name == name {
			return s, true
		}
	}
	return Service{}, false
}

// Version is s's version m minors past its production one (m may be negative);
// Second's move by patches, so its history is two groups (its minor and its
// held major) that start open.
func (s Service) Version(m int) string {
	if s.Name == Second {
		return fmt.Sprintf("1.%d.%d", s.Minor, m+3) // the Stages start at m -2
	}
	return fmt.Sprintf("1.%d.0", s.Minor+m)
}

// Versions are the versions of s that are published, oldest first: the one
// before production, production's, the next one, which test runs, and
// Showcase's and Second's held major.
func (s Service) Versions() []string {
	vs := []string{s.Version(-1), s.Version(0), s.Version(1)}
	if s.shaped() {
		vs = append(vs, HeldMajor)
	}
	return vs
}

// showcaseSBOM is the software inventory Showcase's image ships.
//
//go:embed showcase.spdx.json
var showcaseSBOM []byte

// ShowcaseDocs is the documentation Showcase's team names as a url contact,
// the owner page's Docs link.
const ShowcaseDocs = "https://wiki.acme.example/payments"

// openAPI is every generated service's interface.
var openAPI = []byte("openapi: 3.0.3\ninfo:\n  title: api\n  version: 1.0.0\npaths:\n  /status:\n    get:\n      responses:\n        \"200\":\n          description: ok\n")

// asyncAPI is Showcase's events interface: what it publishes when a payment
// reconciles and when one fails to.
var asyncAPI = []byte("asyncapi: 2.6.0\ninfo:\n  title: events\n  version: 1.0.0\nchannels:\n  payments.reconciled:\n    publish:\n      message:\n        name: reconciled\n  payments.failed:\n    publish:\n      message:\n        name: failed\n")

// openAPIHeld is HeldMajor's interface: /status moved under /v2.
var openAPIHeld = bytes.Replace(openAPI, []byte("  /status:"), []byte("  /v2/status:"), 1)

// Bundle is the contract of s at version as of now (its readiness expires a
// year later); golden is the http-service digest the services cut from the
// golden path name as their origin, and empty for none.
func (s Service) Bundle(version, golden string, now time.Time) (*contract.Bundle, *contract.Document, error) {
	var b strings.Builder
	// Showcase and Second name their provider's SPIFFE ID, which needs 2.6
	pv := "2.5"
	if s.shaped() {
		pv = "2.6"
	}
	fmt.Fprintf(&b, "pactoVersion: \"%s\"\nservice:\n  name: %s\n  version: %s\n  domain: %s\n  summary: The %s service of the %s domain\n",
		pv, s.Name, version, s.Domain, s.words(version), s.Domain)
	if s.Team != "" {
		fmt.Fprintf(&b, "  owner:\n    team: %s\n", s.Team)
	}
	if s.Name == Showcase {
		fmt.Fprintf(&b, "    contacts:\n      - type: url\n        value: %s\n", ShowcaseDocs)
	}
	if s.I%2 == 0 && golden != "" {
		fmt.Fprintf(&b, "  origin:\n    ref: oci://ghcr.io/trianalab/pacto/http-service:1.0.0\n    digest: %s\n", golden)
	}
	// every service listens on 8080, so a gateway can route its api (the service builder's Route through a gateway)
	b.WriteString("interfaces:\n  - name: api\n    type: openapi\n    port: 8080\n    ref: interfaces/openapi.yaml\n    visibility: internal\n")
	// Showcase also publishes its events
	if s.Name == Showcase {
		b.WriteString("  - name: events\n    type: asyncapi\n    ref: interfaces/asyncapi.yaml\n    visibility: internal\n")
	}
	b.WriteString("dependencies:\n")
	s.writeDependencies(&b, version)
	b.WriteString("workload: service\ncapabilities:\n  - type: health\n  - type: metrics\n")
	s.writeReadiness(&b, now)
	if s.shaped() {
		b.WriteString(strings.ReplaceAll(showcaseConfigurations, Showcase, s.Name))
		b.WriteString("metadata:\n  acme.io/data-classification: confidential\n  acme.io/cost-center: cc-4410\n  acme.io/tier: tier-1\n  acme.io/observability: https://grafana.acme.com/d/" + s.Name + "\n")
	}
	return s.parse(version, []byte(b.String()))
}

// words is s's name as its summary says it. A published version keeps the
// words it was published with (chargebacks-service reads "chargebacks
// service service" there: published bundles are immutable); a new version
// drops the "-service" suffix the summary already says.
func (s Service) words(version string) string {
	name := s.Name
	if !slices.Contains(s.Versions(), version) {
		name = strings.TrimSuffix(name, "-service")
	}
	return strings.ReplaceAll(name, "-", " ")
}

// writeDependencies writes the dependencies s declares at version.
func (s Service) writeDependencies(b *strings.Builder, version string) {
	dep := func(name, compat string, required bool) {
		fmt.Fprintf(b, "  - name: %s\n    ref: oci://ghcr.io/trianalab/pacto/%s\n    required: %t\n    compatibility: \"%s\"\n", name, name, required, compat)
	}
	// The offerings they consume: four services in five a PostgreSQL
	// database (more than a page of 50 consumers), every third a Redis cache,
	// every fourth the event bus. postgresql 16 is deprecated for 17: most
	// already accept both, every sixth still asks for 16 only and is told to
	// widen its range.
	if s.I%6 == 0 {
		dep("postgresql", "^16.0.0", true)
	} else if s.I%5 != 4 {
		dep("postgresql", ">=16.0.0 <18.0.0", true)
	}
	if s.I%3 == 0 {
		dep("redis", "^7.0.0", false)
	}
	if s.I%4 == 1 {
		dep("event-bus", "^3.0.0", true)
	}
	// From its production version on, Showcase also claims the object store.
	if s.Name == Showcase && version >= s.Version(0) {
		fmt.Fprintf(b, "  - name: objectstore\n    ref: %s\n    required: true\n    compatibility: \"^1.0.0\"\n", ObjectStore)
	}
	switch {
	case s.OutOfRange:
		dep(s.Prev, "^2.0.0", true) // its provider runs 1.x
	case s.Prev != "":
		dep(s.Prev, "^1.0.0", true)
		if s.Name == Second {
			fmt.Fprintf(b, "    identity: spiffe://acme.io/ns/%s/sa/%s\n", s.Domain, s.Prev)
		}
	case s.Name == Showcase:
		// it names the SPIFFE ID its provider's workload presents
		dep("payments-service", "^2.0.0", true)
		b.WriteString("    identity: spiffe://acme.io/ns/payments/sa/payments-service\n")
	case s.Domain == "payments":
		dep("payments-service", "^2.0.0", true)
	default:
		dep("api-gateway", "^1.0.0", false)
	}
}

// showcaseConfigurations are Showcase's configurations (Second's name its own
// secret path): dotted keys its schema describes, database credentials named by
// their secret store path, and the platform's shared configuration referenced by tag.
const showcaseConfigurations = `configurations:
  - name: app
    schema: configuration/app.schema.json
    required: true
    values:
      app.database.url: postgresql://postgres:5432/reconciler
      app.database.credentials: vault://secret/acme/payments-reconciler/database
      app.queue.enabled: true
  - name: platform
    ref: oci://ghcr.io/trianalab/pacto/platform-app-config:1.0.1
    required: false
`

// showcaseConfigSchema describes Showcase's app configuration.
var showcaseConfigSchema = []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object","additionalProperties":false,` +
	`"required":["app.database.url","app.database.credentials"],"properties":{` +
	`"app.server.timeout":{"type":"string","default":"5s","description":"How long a request may take"},` +
	`"app.database.url":{"type":"string","description":"The reconciliation database"},` +
	`"app.database.credentials":{"type":"string","description":"The database credentials, as a secret store path"},` +
	`"app.queue.enabled":{"type":"boolean","default":true,"description":"Reconcile from the payments queue"}}}
`)

// writeReadiness writes s's readiness section, expiring a year after now,
// when s declares one.
func (s Service) writeReadiness(b *strings.Builder, now time.Time) {
	if !s.DeclaresReadiness() {
		return
	}
	runbook := "done"
	if s.BelowMin {
		runbook = "not-done"
	}
	fmt.Fprintf(b, "readiness:\n  minScore: 80\n  expires: \"%s\"\n  claims:\n"+
		"    - id: dashboard\n      type: url\n      category: observability\n      status: done\n      evidence: https://grafana.acme.com/d/%s\n      weight: 50\n"+
		"    - id: runbook\n      type: document\n      category: incident-response\n      status: %s\n      evidence: https://runbooks.example/%s\n      weight: 50\n",
		now.AddDate(1, 0, 0).Format(time.DateOnly), s.Name, runbook, s.Name)
}

// DeclaresReadiness: two services in three declare readiness, every service
// below its minimum does, and Showcase and Second do not yet.
func (s Service) DeclaresReadiness() bool {
	return (s.I%3 != 2 || s.BelowMin) && !s.shaped()
}

// parse is the bundle of s's contract yml at version.
func (s Service) parse(version string, yml []byte) (*contract.Bundle, *contract.Document, error) {
	c, doc, err := contract.ParseDocument(yml)
	if err != nil {
		return nil, nil, fmt.Errorf("%s %s: %w", s.Name, version, err)
	}
	api := openAPI
	if s.shaped() && version == HeldMajor {
		api = openAPIHeld
	}
	files := fstest.MapFS{"pacto.yaml": {Data: yml}, "interfaces/openapi.yaml": {Data: api}}
	if s.shaped() {
		files["configuration/app.schema.json"] = &fstest.MapFile{Data: showcaseConfigSchema}
	}
	if s.Name == Showcase {
		files["sbom/sbom.spdx.json"] = &fstest.MapFile{Data: showcaseSBOM}
		files["interfaces/asyncapi.yaml"] = &fstest.MapFile{Data: asyncAPI}

	}
	return &contract.Bundle{Contract: c, RawYAML: yml, FS: files}, doc, nil
}

// Digest is a stable digest of what parts name.
func Digest(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, " ")))
	return "sha256:" + hex.EncodeToString(sum[:])
}
