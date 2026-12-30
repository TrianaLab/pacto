package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The observability stacks (#452 composable blocks), built in memory as
// the bookings stack is (source_canvas_stacks.go) and never published: no
// bundle under ./bundles changes. The observability-stack golden path ships
// two revisions, 1.0.0 and 1.1.0 (one tenant per service, in its summary).
// obs-platform, domain platform, was created from 1.1.0: one lgtm stack,
// its head configuration claiming the lgtm offering and its ten parts (a
// database with its backup bucket, a telemetry bucket, two routes, two
// certificates, two DNS records and a login) claiming the platform's
// offerings; every part reports Ready. obs-payments was created from
// 1.0.0, so it reads behind its golden path. obs-trial, from 1.1.0, leaves
// its head's bucket unset: an empty need the service page's sheet fills. Two collectors of domain
// payments send to obs-platform through the observability offering's
// backend: cart, which its allow list admits, and refunds, which it does
// not yet; refunds' owner asked for access (seedAccess). The collectors are
// named cart and refunds because the story registry already holds a
// checkout, and a second one would make its name ambiguous.
const (
	obsPath      = "observability-stack"
	obsPlatform  = "obs-platform"
	obsPayments  = "obs-payments"
	obsTrial     = "obs-trial"
	obsAdmitted  = "cart"
	obsAsking    = "refunds"
	obsCollector = "observability"
	obsHead      = "lgtm"
	obsGateway   = stackGateway // the shared gateway the stack's routes attach to
	obsStorage   = "telemetry"  // the bucket a stack's head stores its signals in
)

// obsParts are the configurations of a stack beside its head, each with
// the offering and version it claims ("" the version the starter catalog
// lists, starterVersion) and its values, as the observability-stack golden
// path writes them (it names the catalog's interfaces; the demo's copy
// names the offerings the platform imported).
var obsParts = []struct{ name, offering, version, values string }{
	{"grafana-db", "postgresql", "17.2.0", `{class: small, version: "17", backupRetentionDays: 14, backupBucket: backups}`},
	{"backups", "bucket", "", ""},
	{"telemetry", "bucket", "", ""},
	{"ui-route", "http-route", "", `{host: grafana.{sub}.example.io, visibility: public, gateway: ` + obsGateway + `, tls: {certificate: ui-cert}, auth: {policy: ui-login}, dns: {record: ui-dns}}`},
	{"ingest-route", "grpc-route", "", `{host: otlp.{sub}.example.io, visibility: public, gateway: ` + obsGateway + `, tls: {certificate: ingest-cert}, dns: {record: ingest-dns}}`},
	{"ui-cert", "certificate", "", `{host: grafana.{sub}.example.io, issuer: platform-ca}`},
	{"ingest-cert", "certificate", "", `{host: otlp.{sub}.example.io, issuer: platform-ca}`},
	{"ui-dns", "dns-record", "", `{name: grafana.{sub}.example.io, type: A, gateway: ` + obsGateway + `}`},
	{"ingest-dns", "dns-record", "", `{name: otlp.{sub}.example.io, type: A, gateway: ` + obsGateway + `}`},
	{"ui-login", "oidc-auth", "", `{identityProvider: corp, route: ui-route, claims: [{name: groups, values: [observability]}]}`},
}

// obsPin is the ref of the offering name at version ("" the version the
// starter catalog lists) that byRef holds, pinned by its digest; "" when
// byRef holds none.
func obsPin(byRef map[string]*contract.Bundle, name, version string) string {
	if version == "" {
		version = starterVersion(name)
	}
	for ref, b := range byRef {
		if c := b.Contract; c != nil && c.Service.Name == name && c.Service.Offering != "" && c.Service.Version == version {
			return strings.Replace(ref, "@", ":"+version+"@", 1)
		}
	}
	return ""
}

// obsConfigurations is a stack's configurations: the head with allow as its
// ingest allow list and storage as its bucket ("" leaves that need empty),
// then its parts, their hosts under sub.
func obsConfigurations(byRef map[string]*contract.Bundle, sub, storage string, allow []string) string {
	var b strings.Builder
	b.WriteString("configurations:\n")
	fmt.Fprintf(&b, "  - name: %s\n    ref: %s\n    configuration: provisioning\n    required: true\n    values:\n", obsHead, obsPin(byRef, "lgtm", ""))
	b.WriteString("      database: grafana-db\n")
	if storage != "" {
		fmt.Fprintf(&b, "      storage: %s\n", storage)
	}
	b.WriteString("      ui: {expose: true, route: ui-route, tls: ui-cert, hostname: ui-dns, login: ui-login}\n")
	fmt.Fprintf(&b, "      ingest: {route: ingest-route, tls: ingest-cert, hostname: ingest-dns, allow: [%s]}\n", strings.Join(allow, ", "))
	for _, p := range obsParts {
		fmt.Fprintf(&b, "  - name: %s\n    ref: %s\n    configuration: provisioning\n    required: true\n", p.name, obsPin(byRef, p.offering, p.version))
		if p.values != "" {
			fmt.Fprintf(&b, "    values: %s\n", strings.ReplaceAll(p.values, "{sub}", sub))
		}
	}
	return b.String()
}

// obsRevision is the bundle text as a revision of name at version.
func obsRevision(name, version, text string) fleet.RawRevision {
	b, doc, h := offeringBundle(fstest.MapFS{"pacto.yaml": {Data: []byte(text)}})
	at := demoNow().Add(-72 * time.Hour)
	return fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, name, version),
		ResolvedRef: demoRegistry + name + "@" + h, Digest: h, FetchedAt: &at}
}

// obsHeader is a service's head of contract.
func obsHeader(name, version, domain, team, summary string) string {
	return fmt.Sprintf("pactoVersion: \"%s\"\nservice:\n  name: %s\n  version: %s\n  domain: %s\n  summary: %s\n  owner:\n    team: %s\n", contract.Current(), name, version, domain, summary, team)
}

// obsRevisions are the golden path's two revisions, the three stacks and the
// two collectors, each reference pinned by the digest byRef holds.
func obsRevisions(byRef map[string]*contract.Bundle) []fleet.RawRevision {
	const state = "state:\n  type: stateful\n  persistence:\n    scope: local\n    durability: persistent\n  dataCriticality: medium\n"
	pathText := func(version, summary string) string {
		return obsHeader(obsPath, version, "platform", "platform", summary) + "  template:\n    ladder: default\n" + obsConfigurations(byRef, "obs", obsStorage, nil) + state
	}
	old := obsRevision(obsPath, "1.0.0", pathText("1.0.0", "Grafana, Loki, Tempo and Mimir for the services that send to it"))
	cur := obsRevision(obsPath, "1.1.0", pathText("1.1.0", "Grafana, Loki, Tempo and Mimir for the services that send to it, one tenant each"))
	stack := func(name, whose, storage string, from fleet.RawRevision, allow []string) fleet.RawRevision {
		return obsRevision(name, "1.0.0", obsHeader(name, "1.0.0", "platform", "platform", "The Grafana LGTM stack "+whose+" services send to")+
			fmt.Sprintf("  origin:\n    ref: %s%s:%s\n    digest: %s\n", demoRegistry, obsPath, from.Bundle.Contract.Service.Version, from.Digest)+
			obsConfigurations(byRef, name, storage, allow)+state)
	}
	collector := func(name, summary string) fleet.RawRevision {
		return obsRevision(name, "1.0.0", obsHeader(name, "1.0.0", "payments", "payments", summary)+"workload: service\n"+
			fmt.Sprintf("configurations:\n  - name: %s\n    ref: %s\n    configuration: provisioning\n    required: true\n    values: {backend: %s}\n",
				obsCollector, obsPin(byRef, "observability", ""), obsPlatform)+
			"state:\n  type: stateless\n  persistence:\n    scope: local\n    durability: ephemeral\n  dataCriticality: low\n")
	}
	return []fleet.RawRevision{old, cur,
		stack(obsPlatform, "the platform's", obsStorage, cur, []string{"payments/" + obsAdmitted}),
		stack(obsPayments, "the payments team's", obsStorage, old, nil),
		// obs-trial left its stack's bucket unset: the need is empty (the contract reads Invalid until it is filled), and its
		// telemetry bucket is there to fill it from the sheet
		stack(obsTrial, "a trial's", "", cur, nil),
		collector(obsAdmitted, "Holds a shopper's cart until checkout"),
		collector(obsAsking, "Pays back a settled order"),
	}
}

// obsProvisioning is what the provider reports for obs-platform rev: each
// configuration Ready in production.
func obsProvisioning(rev fleet.RawRevision) []fleet.RawProvisioning {
	at := demoNow().Add(-30 * time.Minute)
	var out []fleet.RawProvisioning
	for _, c := range rev.Bundle.Contract.Configurations {
		out = append(out, fleet.RawProvisioning{Service: obsPlatform, Digest: rev.Digest, Kind: "configuration", Name: c.Name, Environment: "production",
			Provider: "platform-adapter", ExternalRef: "observability/" + c.Name, Phase: string(evidence.PhaseReady), Outcome: string(evidence.Observed),
			Producer: "platform-adapter", ObservedAt: at})
	}
	return out
}

// obsAsker is the person on refunds' team who asked obs-platform's owner
// for access.
const obsAsker = "riya@acme.example"

// obsAccessChange is the change refunds' owner asks of obs-platform, whose
// published bundle byRef holds: its head configuration written again whole
// with payments/refunds added to its allow list, as the dashboard's Ask for
// access writes it. ok is false when byRef holds no obs-platform.
func obsAccessChange(byRef map[string]*contract.Bundle) (block.Change, bool) {
	for _, b := range byRef {
		if b.Contract == nil || b.Contract.Service.Name != obsPlatform {
			continue
		}
		i := slices.IndexFunc(b.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == obsHead })
		head := b.Contract.Configurations[i]
		values := maps.Clone(head.Values)
		ingest := maps.Clone(values["ingest"].(map[string]any))
		ingest["allow"] = append(slices.Clone(ingest["allow"].([]any)), "payments/"+obsAsking)
		values["ingest"] = ingest
		return block.Change{Kind: block.KindService, Name: obsPlatform, Edit: &block.Edit{Set: map[string]any{
			"remove_configuration_refs": []any{obsHead},
			"add_configuration_refs":    []any{map[string]any{"name": obsHead, "ref": head.Ref, "configuration": head.ProviderConfiguration, "required": head.Required, "values": values}},
		}}}, true
	}
	return block.Change{}, false
}

// seedAccess keeps refunds' ask for access to obs-platform as a pending
// person's draft, its intent digest the one w plans now; nothing when w
// cannot plan it.
func (s *demoDrafts) seedAccess(w demoBlockWriter, byRef map[string]*contract.Bundle) {
	c, ok := obsAccessChange(byRef)
	if !ok {
		return
	}
	p, _, err := w.PlanPending(nil, c)
	if err != nil || p.IntentDigest == "" {
		return
	}
	at := demoNow().Add(-55 * time.Minute) // older than the agent's draft, which Home keeps first
	exp := at.Add(7 * 24 * time.Hour)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drafts = append(s.drafts, blockdraft.Draft{ID: fmt.Sprintf("%d-%s", exp.Unix(), strings.TrimPrefix(p.IntentDigest, "sha256:")[:12]), Kind: c.Kind, Name: c.Name, Change: c,
		IntentDigest: p.IntentDigest, Author: obsAsker, AuthorSource: "reviewed", ActorClass: "person", CreatedAt: at, ExpiresAt: exp})
}
