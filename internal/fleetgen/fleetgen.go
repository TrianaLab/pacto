// Package fleetgen builds large, deterministic fleets in memory, for the
// budget tests, the browser scale suite and the demo's large mode. Nothing it
// builds is published: every contract lives in an in-memory bundle.
package fleetgen

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// domainWords name the business domains, in order; a fleet uses the first
// clamp(n/170, 3, 60) of them.
var domainWords = [...]string{
	"platform", "payments", "checkout", "catalog", "search", "identity", "orders", "shipping", "billing", "pricing",
	"inventory", "fraud", "loyalty", "reviews", "media", "messaging", "analytics", "reporting", "support", "partners",
	"accounts", "ledger", "tax", "returns", "promotions", "recommend", "content", "mobile", "web", "gateway",
	"compliance", "risk", "treasury", "lending", "cards", "wallet", "rewards", "travel", "booking", "maps",
	"logistics", "fleet", "warehouse", "procure", "suppliers", "hr", "payroll", "legal", "security", "audit",
	"observe", "storage", "streaming", "events", "notify", "email", "sms", "voice", "video", "ml",
}

// offeringWords are the offerings the platform hubs provide, in turn: each
// offering has several providers, and every service uses one through its hub.
var offeringWords = [...]string{"postgresql", "messaging", "shared-config", "object-storage", "cache"}

// clusterNames are the display names of the clusters, in order; the last
// cluster of a profile is the unreachable one.
var clusterNames = [...]string{"production", "eu-prod", "us-west", "us-east", "ap-south", "sa-east"}

const registry = "oci://registry.example/fleet/"

// previewOffering is the environment offering every pr-* preview names; no
// provider of it is generated, so it resolves to none.
const previewOffering = "oci://registry.example/platform/preview-environment"

var openapiDoc = []byte("openapi: 3.0.3\ninfo:\n  title: api\n  version: 1.0.0\npaths:\n  /status:\n    get:\n      responses:\n        \"200\":\n          description: ok\n")

// Profile is the shape of one generated fleet. Every percentage holds at
// every size; [ProfileFor] gives the documented sizes.
type Profile struct {
	// Services is the fleet size: declared services plus inferred workloads.
	Services int
	// Domains is the business domains the product teams split into.
	Domains int
	// Teams is the product owner teams; the platform hubs add platform-core.
	Teams int
	// Clusters is the clusters targets run in (at least 2): the persistent
	// environments spread over all but the last, which is unreachable.
	Clusters int
	// Externals is the external systems; every 40th service calls one.
	Externals int
	// InferredPct is the percent of Services that are workloads no contract
	// describes.
	InferredPct int
	// ObservedOnlyPct is the calls no contract declares, as a percent of the
	// declared dependencies between services.
	ObservedOnlyPct int
	// OptionalDepPct is the percent of dependencies between services declared
	// required: false.
	OptionalDepPct int
	// OutOfRangePct is the percent of declared services whose platform
	// dependency accepts a major its provider does not run.
	OutOfRangePct int
	// NonCompliantPct is the percent of targets reported non-compliant.
	NonCompliantPct int
	// StalePct is the percent of targets in the unreachable cluster, whose
	// evidence is 3 days old.
	StalePct int
	// ReadinessPct is the percent of declared services that declare readiness.
	ReadinessPct int
	// ReadinessBelowPct is the percent of those whose score is below minScore.
	ReadinessBelowPct int
	// ReadinessExpiredPct is the percent of those whose assessment expired 3
	// days ago.
	ReadinessExpiredPct int
	// OutsideContractPct is the percent of externals (at least one) with a
	// managed resource no offering produced.
	OutsideContractPct int
	// Environments are the persistent environments in promotion order; each
	// service runs in a suffix of them.
	Environments []string
	// Ephemeral is the preview environments, each declared by one service
	// with a lifetime, an expiry (one in four passed) and an owner.
	Ephemeral int
	// HistoryDeep is the revision counts of the services with a deep history:
	// the first non-platform service and every 13th after it. Each walks
	// majors of 150 revisions (minors of 10 patches), breaks at every major,
	// leaves about 3 percent of them unknown and ends with a next major no
	// target runs.
	HistoryDeep []int
	// LongNames stretches the name, team and owner email of one service per
	// domain to the longest the schema and Kubernetes accept (63, 63 and
	// 254).
	LongNames bool
	// Members, when above 0, gives every service a DRI of its own, one of
	// that many people per team (team.member-0001@example.com and on), so a
	// team page lists up to that many members.
	Members int
	// ClusterPrefix starts every cluster's display name, so a fleet added
	// beside another never reuses its cluster names.
	ClusterPrefix string
}

// ProfileFor is the profile of a fleet of n services: 400 has 3 domains, 16
// teams and 2 clusters; 3000 has 17, 120 and 3; 10000 has 59, 400 and 6.
// Long names are on from 3000.
//
// The maintainer runs the scale checks at 3000 services on every pull request
// and at 10000 nightly and on the release.
func ProfileFor(n int) Profile {
	clusters := 2
	switch {
	case n >= 10000:
		clusters = 6
	case n >= 3000:
		clusters = 3
	}
	return Profile{
		Services: n, Domains: min(max(n*59/10000, 3), len(domainWords)), Teams: max(n/25, 1), Clusters: clusters, Externals: 16,
		InferredPct: 12, ObservedOnlyPct: 6, OptionalDepPct: 15, OutOfRangePct: 3, NonCompliantPct: 4, StalePct: 2,
		ReadinessPct: 50, ReadinessBelowPct: 10, ReadinessExpiredPct: 5, OutsideContractPct: 1,
		Environments: []string{"dev", "staging", "prod-eu", "prod-us"}, Ephemeral: n / 100,
		HistoryDeep: []int{1000, 100, 130, 160, 190, 220, 250, 280}, LongNames: n >= 3000,
	}
}

// env is one environment a service declares.
type env struct {
	name, owner string
	// expires is the end of a temporary environment, zero for a persistent one.
	expires time.Time
	// cluster is the index of the cluster a persistent environment runs in.
	cluster int
	// offering marks a preview built from the environment offering.
	offering bool
}

// gen holds one fleet while it is generated.
type gen struct {
	p        Profile
	r        *rand.Rand
	now      time.Time
	declared int
	hubs     int
	clusters []*fleet.Cluster
	// placed[i] lists the environments service i runs in, in order.
	placed [][]env
	col    *fleet.Collection
}

// Collection returns the fleet of [ProfileFor](n) (n at least 40) built from
// seed, with every time an offset from now. Read it as one
// [fleet.SourceKindKubernetes] source: it carries the revisions, the targets,
// the inferred workloads, the managed resources and the observed calls a node
// kernel would report. The same n and seed give the same collection.
func Collection(n int, seed uint64, now time.Time) *fleet.Collection {
	return CollectionWith(ProfileFor(n), seed, now)
}

// CollectionWith returns the fleet p describes, built from seed: [Collection]
// with another profile.
//
// ponytail: proportions are uniform across domains; add skew when a page needs it.
func CollectionWith(p Profile, seed uint64, now time.Time) *fleet.Collection {
	inferred := p.Services * p.InferredPct / 100
	g := &gen{p: p, r: rand.New(rand.NewPCG(seed, uint64(p.Services))), now: now, declared: p.Services - inferred}
	for c := range p.Clusters {
		name := p.ClusterPrefix + clusterNames[c%len(clusterNames)]
		if c >= len(clusterNames) { // past the named clusters each name takes its round
			name += fmt.Sprintf("-%d", c/len(clusterNames))
		}
		g.clusters = append(g.clusters, &fleet.Cluster{ID: fmt.Sprintf("0a5e1c00-0000-4000-8000-%012x", 0xe001+c),
			Name: name, NameSource: fleet.ClusterNameFromContext})
	}
	g.col = &fleet.Collection{Cluster: g.clusters[0]}
	g.hubs = max(g.declared/50, 2)
	g.place()
	deps := make([][]int, g.declared)
	for i := range g.declared {
		deps[i] = g.dependencies(i)
	}
	for i := range g.declared {
		g.revisions(i, deps[i])
		g.targets(i)
	}
	g.observe(deps)
	g.inferred(inferred)
	g.outsideContract()
	return g.col
}

// band places i, salted, at one of 1000 positions: 379 is prime to 1000, so
// any 1000 consecutive i fill every position once and a share of p percent
// is exactly band < 10p.
func band(i, salt int) int { return (i*379 + salt) % 1000 }

// The fixture services, as offsets past the platform hubs: the first holds
// HistoryDeep's first history, spread runs 150 targets in 120 environments
// and wide is the revision every detail page is proven against.
const (
	fxSpread = 1
	fxWide   = 2
	// fixtures is how many services past the hubs no preview lands on.
	fixtures = 3
	// spreadEnvs and spreadTargets are the spread service's environments and
	// targets: the first spreadTargets-spreadEnvs environments run twice.
	spreadEnvs, spreadTargets = 120, 150
)

// filler stretches a name to its longest.
const filler = "-with-a-name-long-enough-to-fill-every-label-it-is-shown-in-and-wrap"

// separators is an owner DRI with every separator the schema allows in one.
const separators = "ops.lead_01/acme-x@example.com"

// stretch is head, then filler, then tail, n characters long.
func stretch(head, tail string, n int) string {
	s := (head + filler)[:n-len(tail)]
	if strings.HasSuffix(s, "-") {
		s = s[:len(s)-1] + "x"
	}
	return s + tail
}

// longEmail is a 254-character address for declared service i: a
// 64-character local part and a 189-character host.
func longEmail(i int) string {
	host := strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 57) + ".com"
	return stretch("owner", fmt.Sprintf("-%05d", i), 64) + "@" + host
}

// long reports whether declared service i carries the longest names: the
// first service of each domain past the hubs and fixtures.
func (g *gen) long(i int) bool {
	return g.p.LongNames && i >= g.hubs+fixtures && i < g.hubs+fixtures+g.p.Domains
}

// name is the service name of declared service i.
func (g *gen) name(i int) string {
	tail := fmt.Sprintf("-%05d", i)
	if g.long(i) {
		return stretch(g.domain(i), tail, 63)
	}
	return g.domain(i) + tail
}

// domain is the business domain of declared service i: its team's.
func (g *gen) domain(i int) string {
	if i < g.hubs {
		return domainWords[0]
	}
	return domainWords[(i%g.p.Teams)%g.p.Domains]
}

// team is the owner team of declared service i.
func (g *gen) team(i int) string {
	if i < g.hubs {
		return "platform-core"
	}
	t := i % g.p.Teams
	tail := fmt.Sprintf("-team-%03d", t)
	// The teams of the long services, every service of them.
	if first := g.hubs + fixtures; g.p.LongNames && ((t-first)%g.p.Teams+g.p.Teams)%g.p.Teams < g.p.Domains {
		return stretch(g.domain(i), tail, 63)
	}
	return g.domain(i) + tail
}

// place picks the persistent environments each service runs in (a suffix of
// the profile's, all of them for the hubs and the spread service), then
// gives Ephemeral services a preview and the spread service the rest of its
// 120 environments.
func (g *gen) place() {
	envs := g.p.Environments
	g.placed = make([][]env, g.declared)
	for i := range g.declared {
		k := 1 + g.r.IntN(len(envs))
		if i < g.hubs || i == g.hubs+fxSpread {
			k = len(envs)
		}
		for j := len(envs) - k; j < len(envs); j++ {
			g.placed[i] = append(g.placed[i], env{name: envs[j], cluster: j})
		}
	}
	free := g.declared - g.hubs - fixtures
	for p := range g.p.Ephemeral {
		// 37 is prime and previews < free/37, so no two collide.
		i := g.hubs + fixtures + (p*37)%free
		preview := g.temporary(fmt.Sprintf("pr-%d", p+1), p)
		preview.offering = true
		g.placed[i] = append(g.placed[i], preview)
	}
	spread := g.hubs + fxSpread
	for e := range spreadEnvs - len(envs) {
		g.placed[spread] = append(g.placed[spread], g.temporary(fmt.Sprintf("eph-%03d", e+1), e))
	}
}

// temporary is the k-th temporary environment of its kind: owned by the QA
// team, one in four already expired.
func (g *gen) temporary(name string, k int) env {
	at := g.now.Add(7 * 24 * time.Hour)
	if k%4 == 3 {
		at = g.now.Add(-48 * time.Hour)
	}
	return env{name: name, owner: "qa-team", expires: at}
}

// steady is the persistent environments of declared service i.
func (g *gen) steady(i int) []env {
	return slices.DeleteFunc(slices.Clone(g.placed[i]), func(e env) bool { return !e.expires.IsZero() })
}

// clusterOf is the index of the cluster declared service i runs in e in:
// temporary environments run in the first; StalePct of the persistent ones
// in the last, unreachable one; the rest spread over the others.
func (g *gen) clusterOf(i int, e env) int {
	switch {
	case !e.expires.IsZero():
		return 0
	case band(i*len(g.p.Environments)+e.cluster, 503) < g.p.StalePct*10:
		return len(g.clusters) - 1
	}
	return e.cluster % (len(g.clusters) - 1)
}

// dependencies picks about 2.5 providers for service i: one platform hub,
// then up to three others; the wide service takes 60.
func (g *gen) dependencies(i int) []int {
	out := []int{(i + 1) % g.hubs}
	if i == g.hubs+fxWide {
		for j := 0; len(out) < 60 && j < g.declared; j++ {
			if j != i && !slices.Contains(out, j) {
				out = append(out, j)
			}
		}
		return out
	}
	for range g.r.IntN(4) {
		if j := g.r.IntN(g.declared); j != i && !slices.Contains(out, j) {
			out = append(out, j)
		}
	}
	if i == g.declared-1 && !slices.Contains(out, 0) {
		out = append(out, 0) // the consumer the one breaks block names
	}
	return out
}

// digest is the content digest of the revision declared service i runs.
func (g *gen) digest(i int) string { return fmt.Sprintf("sha256:%064x", i+1) }

// history is the revision count of declared service i.
func (g *gen) history(i int) int {
	if k := i - g.hubs; k >= 0 && k%13 == 0 && k/13 < len(g.p.HistoryDeep) {
		return g.p.HistoryDeep[k/13]
	}
	// Every 50th service past the fixtures has a next major no target runs, so
	// compare and Change analysis open on two revisions in every domain.
	if i >= g.hubs+fixtures && i%50 == 25 {
		return 2
	}
	return 1
}

// version is revision k of the h of declared service i and its major:
// majors of 150 revisions in minors of 10 patches, then a next major no
// target runs.
func (g *gen) version(i, k, h int) (string, int) {
	switch {
	case h == 1:
		return fmt.Sprintf("1.%d.0", i%7), 1
	case k == h-1:
		m := 2 + (h-2)/150
		return fmt.Sprintf("%d.0.0", m), m
	}
	m := 1 + k/150
	return fmt.Sprintf("%d.%d.%d", m, k%150/10, k%10), m
}

// major is the major declared service i runs.
func (g *gen) major(i int) int {
	h := g.history(i)
	_, m := g.version(i, max(h-2, 0), h)
	return m
}

// revisions adds every revision of declared service i, oldest first: one
// every 6 hours, the last two (the one its targets run and the next major)
// an hour old.
func (g *gen) revisions(i int, deps []int) {
	h := g.history(i)
	for k := range h {
		version, major := g.version(i, k, h)
		yml, files := g.contractYAML(i, version, major, deps)
		files["pacto.yaml"] = &fstest.MapFile{Data: yml}
		prov := g.provenance(i, files)
		// ponytail: the YAML is ours and TestFleetgenValidContracts parses and
		// validates every contract, so a parse error cannot reach here.
		c, doc, _ := contract.ParseDocument(yml)
		raw := fleet.RawRevision{
			Bundle: &contract.Bundle{Contract: c, RawYAML: yml, FS: files}, Document: doc,
			RequestedRef: registry + g.name(i) + ":" + version, Digest: g.digest(i), Provenance: prov,
			FetchedAt: new(g.now.Add(-time.Hour - time.Duration(max(h-2-k, 0))*6*time.Hour)),
		}
		if k != max(h-2, 0) {
			raw.Digest = fmt.Sprintf("sha256:%032x%032x", i+1, k+1)
		}
		if k < h-2 && k%33 == 16 {
			raw.GuaranteesUnseen = "rebuilt from a status an older operator wrote"
		}
		raw.ResolvedRef = registry + g.name(i) + "@" + raw.Digest
		g.col.Revisions = append(g.col.Revisions, raw)
	}
}

// ghIssuer is the issuer of GitHub Actions certificates.
const ghIssuer = "https://token.actions.githubusercontent.com"

// repository is the source repository URL of declared service i and its
// index: one per three services, so most publish several.
func (g *gen) repository(i int) (string, int) {
	r := i / 3
	host := "github.com"
	if r%10 == 8 {
		host = "gitlab.com"
	}
	return fmt.Sprintf("https://%s/acme/services-%04d", host, r), r
}

// provenance is the signature of every revision of declared service i, by
// its repository: of every ten, six signed by the pacto-actions workflow,
// two by a workflow of the repository itself, one from GitLab (a CI identity
// Pacto does not classify) and one unsigned, whose pacto.inferred.yaml
// (added to files) names the repository from the image label: an adoption
// gap.
func (g *gen) provenance(i int, files fstest.MapFS) *fleet.BundleProvenance {
	repo, r := g.repository(i)
	signer, issuer := "https://github.com/"+fleet.PactoActionsWorkflow+"@refs/tags/v2.0.0", ghIssuer
	switch r % 10 {
	case 6, 7:
		signer = repo + "/.github/workflows/release.yml@refs/heads/main"
	case 8:
		signer, issuer = repo+"//.gitlab-ci.yml@refs/heads/main", "https://gitlab.com"
	case 9:
		files[contract.InferredRecordFile] = &fstest.MapFile{Data: namingRecord(files, repo)}
		return &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnsigned}, Source: "oci", CheckedAt: g.now}
	}
	return &fleet.BundleProvenance{
		Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: signer, Issuer: issuer,
			SignerRepository: repo, SignerWorkflow: repo + "/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRef: "refs/heads/main", Bundles: 1},
		Signers: []fleet.VerifiedSigner{{Subject: signer, Issuer: issuer, Class: contract.SignerClassCI}},
		Source:  "oci", CheckedAt: g.now,
	}
}

// namingRecord is a pacto.inferred.yaml whose declaration names repo from
// the image label, citing the bundle's interface document so the fleet
// reads it.
func namingRecord(files fstest.MapFS, repo string) []byte {
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat,
		Inputs: contract.InferredInputs{Pacto: "4.6.0", Discovery: "1", Sources: []contract.InferredSourceFile{
			{Path: "interfaces/openapi.yaml", Digest: digest.Of(files["interfaces/openapi.yaml"].Data)}}},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared,
			Asker:      contract.InferredSigner{Subject: "ana@acme.example", Issuer: "https://accounts.google.com", Class: contract.SignerClassHuman},
			Repository: &contract.InferredSourceRepository{URL: repo, Rung: contract.RepositoryRungImageLabel, Folder: ".", FolderRung: contract.FolderRungDefault}},
	}
	return rec.Marshal()
}

// api is the interface document of declared service i at major: its path
// moves with every major, so each major breaks the one before.
func (g *gen) api(i, major int) []byte {
	if i == g.hubs+fxWide {
		return wideAPI
	}
	if major == 1 {
		return openapiDoc
	}
	return bytes.Replace(openapiDoc, []byte("/status"), fmt.Appendf(nil, "/v%d/status", major), 1)
}

// contractYAML is the pacto.yaml of declared service i at version and its
// other files.
func (g *gen) contractYAML(i int, version string, major int, deps []int) ([]byte, fstest.MapFS) {
	files := fstest.MapFS{"interfaces/openapi.yaml": {Data: g.api(i, major)}}
	var b strings.Builder
	pv := "2.5"
	if slices.ContainsFunc(g.placed[i], func(e env) bool { return e.offering }) {
		pv = "2.6"
	}
	fmt.Fprintf(&b, "pactoVersion: \"%s\"\nservice:\n  name: %s\n  version: %s\n  domain: %s\n", pv, g.name(i), version, g.domain(i))
	if i < g.hubs {
		fmt.Fprintf(&b, "  offering: %s\n", offeringWords[i%len(offeringWords)])
	}
	fmt.Fprintf(&b, "  summary: Serves %s requests\n  owner:\n    team: %s\n", g.domain(i), g.team(i))
	g.ownerYAML(&b, i)
	b.WriteString("interfaces:\n  - name: api\n    type: openapi\n    ref: interfaces/openapi.yaml\n")
	b.WriteString("environments:\n")
	for _, e := range g.placed[i] {
		fmt.Fprintf(&b, "  - name: %s\n    file: environments/%s.yaml\n", e.name, e.name)
		if !e.expires.IsZero() {
			fmt.Fprintf(&b, "    lifetime: temporary\n    expires: \"%s\"\n    owner:\n      team: %s\n", e.expires.Format(time.RFC3339), e.owner)
		}
		if e.offering {
			b.WriteString("    offering:\n      ref: " + previewOffering + "\n      compatibility: ^1.0.0\n")
		}
		files["environments/"+e.name+".yaml"] = &fstest.MapFile{Data: []byte("{}\n")}
	}
	g.dependenciesYAML(&b, i, deps)
	if i == 0 && g.declared > 1 {
		fmt.Fprintf(&b, "breaks:\n  - consumers: [%s]\n    reason: removes PUT /cache; read through GET /cache/{key}\n", g.name(g.declared-1))
	}
	b.WriteString("workload: service\ncapabilities:\n  - type: health\n")
	g.readinessYAML(&b, i)
	if i == g.hubs+fxWide {
		widen(&b, files)
	}
	return []byte(b.String()), files
}

// ownerYAML writes the owner's DRI and contacts: the team lead's email for
// most, the longest email for a long service, every separator for the wide
// one. The DRI is the team's member the team and person pages name.
func (g *gen) ownerYAML(b *strings.Builder, i int) {
	dri := g.team(i) + ".lead@example.com"
	if g.p.Members > 0 {
		dri = fmt.Sprintf("%s.member-%04d@example.com", g.team(i), i%g.p.Members+1)
	}
	if g.long(i) {
		dri = longEmail(i)
	}
	if i == g.hubs+fxWide {
		dri = separators
	}
	fmt.Fprintf(b, "    dri: \"%s\"\n", dri)
	if g.long(i) {
		fmt.Fprintf(b, "    contacts:\n      - type: email\n        value: \"%s\"\n        purpose: ownership\n", longEmail(i))
	}
}

// readinessYAML writes the readiness of ReadinessPct of the services: of
// them, ReadinessBelowPct score 50 against a minScore of 80 and
// ReadinessExpiredPct expired 3 days ago.
func (g *gen) readinessYAML(b *strings.Builder, i int) {
	v, p := band(i, 0), g.p
	if v >= p.ReadinessPct*10 {
		return
	}
	below := v < p.ReadinessPct*p.ReadinessBelowPct/10
	expires, runbook := g.now.AddDate(1, 0, 0), "done"
	if below {
		runbook = "not-done"
	} else if v < p.ReadinessPct*(p.ReadinessBelowPct+p.ReadinessExpiredPct)/10 {
		expires = g.now.Add(-72 * time.Hour)
	}
	fmt.Fprintf(b, "readiness:\n  minScore: 80\n  expires: \"%s\"\n  claims:\n"+
		"    - id: dashboard\n      type: url\n      category: observability\n      status: done\n      evidence: https://grafana.example/d/%s\n      weight: 50\n"+
		"    - id: runbook\n      type: document\n      category: incident-response\n      status: %s\n      evidence: https://runbooks.example/%s\n      weight: 50\n",
		expires.Format(time.DateOnly), g.name(i), runbook, g.name(i))
}

// dependenciesYAML writes the dependencies block: each accepts the major
// its provider runs, except OutOfRangePct of the platform ones, which
// accept the next; OptionalDepPct are optional; every 40th service calls an
// external system.
func (g *gen) dependenciesYAML(b *strings.Builder, i int, deps []int) {
	b.WriteString("dependencies:\n")
	for k, j := range deps {
		major := g.major(j)
		if k == 0 && band(i, 101) < g.p.OutOfRangePct*10 {
			major++
		}
		required := band(i*61+k, 307) >= g.p.OptionalDepPct*10
		fmt.Fprintf(b, "  - name: %s\n    ref: %s%s\n    required: %t\n    compatibility: \"^%d.0.0\"\n", g.name(j), registry, g.name(j), required, major)
	}
	if i%40 == 7 {
		e := externalName((i / 40) % g.p.Externals)
		fmt.Fprintf(b, "  - name: %s\n    external: true\n    identity: host/%s.example.com\n    version: \"2025-01\"\n    required: false\n", e, e)
	}
}

// externalWords name the outside systems the services call, the way a
// person names a vendor's API: a page shows the name, so a generated code
// (ext-00) never reaches a reader.
var externalWords = [...]string{
	"card-network", "tax-rates", "shipping-carrier", "sms-gateway", "email-relay", "geo-lookup", "fraud-score", "fx-rates",
	"identity-provider", "address-check", "credit-bureau", "maps-tiles", "push-notify", "chat-support", "search-index", "bank-transfer",
}

// externalName is the name of external system e: its word, with a number
// only past the list.
func externalName(e int) string {
	if e < len(externalWords) {
		return externalWords[e]
	}
	return externalWords[e%len(externalWords)] + "-" + strconv.Itoa(e/len(externalWords)+1)
}

// targetName is the target (and workload) name of service i in env.
func (g *gen) targetName(i int, env string) string { return g.name(i) + "-" + env }

// workload is the observed name of service i's workload in e.
func (g *gen) workload(i int, e env) string {
	return fleet.K8sCaller(g.clusters[g.clusterOf(i, e)].ID, g.domain(i), "Deployment", g.targetName(i, e.name))
}

// targets adds the targets of declared service i, one per environment; the
// spread service runs its first 30 environments a second time, in the next
// cluster.
func (g *gen) targets(i int) {
	for _, e := range g.placed[i] {
		g.target(i, e, g.clusterOf(i, e), "")
	}
	if i == g.hubs+fxSpread {
		for _, e := range g.placed[i][:spreadTargets-spreadEnvs] {
			g.target(i, e, (g.clusterOf(i, e)+1)%(len(g.clusters)-1), "-b")
		}
	}
}

// target adds the target of declared service i in e on cluster cl: every
// 25th non-compliant, every 31st failing its health check and every one in
// the unreachable cluster with evidence 3 days old.
func (g *gen) target(i int, e env, cl int, suffix string) {
	k := len(g.col.Targets)
	name := g.targetName(i, e.name) + suffix
	t := fleet.RawTarget{
		Scope: g.domain(i), Kind: fleet.SourceKindKubernetes, Name: name,
		Labels:  map[string]string{fleet.TargetEnvironmentLabel: e.name},
		Service: g.name(i), ResolvedRef: registry + g.name(i) + "@" + g.digest(i), Digest: g.digest(i),
		Compliance: fleet.StatusCompliant, Coverage: &fleet.Coverage{Evaluated: 1, Required: 1},
		EvidenceAt: new(g.now.Add(-time.Minute)), Workload: &fleet.WorkloadRef{Kind: "Deployment", Name: name},
	}
	if cl > 0 {
		t.Cluster = g.clusters[cl]
	}
	if cl == len(g.clusters)-1 {
		t.EvidenceAt = new(g.now.Add(-72 * time.Hour))
	}
	if k%25 == 11 {
		t.Compliance = fleet.StatusNonCompliant
	}
	if k%31 == 13 {
		t.Findings = []finding.Finding{{Code: finding.CodeHealthFailing, Severity: finding.SeverityUnknown, Category: finding.CategoryInconclusive,
			Subject: finding.SubjectRef{Kind: "capability", Name: contract.CapabilityHealth}, Message: "readiness probe failing"}}
	}
	g.col.Targets = append(g.col.Targets, t)
}

// call is one observed call last seen a minute ago.
func (g *gen) call(from, to string) fleet.ObservedEdge {
	return fleet.ObservedEdge{From: from, To: to, Count: 1 + g.r.IntN(500), FirstSeen: g.now.Add(-time.Hour), LastSeen: g.now.Add(-time.Minute)}
}

// observe adds the observed calls: about 70% of the declared edges, in an
// environment both ends run in; ObservedOnlyPct more calls no contract
// declares; and a few calls across environments, a third of them into a
// temporary one.
func (g *gen) observe(deps [][]int) {
	edges := 0
	for i, ds := range deps {
		edges += len(ds)
		for _, j := range ds {
			if g.r.IntN(10) < 7 {
				env := g.shared(i, j)
				g.col.Observed = append(g.col.Observed, g.call(g.workload(i, env), g.workload(j, env)))
			}
		}
	}
	want := edges * g.p.ObservedOnlyPct / 100
	for added, tries := 0, 0; added < want && tries < 4*want; tries++ {
		i, j := g.r.IntN(g.declared), g.r.IntN(g.declared)
		if i != j && !slices.Contains(deps[i], j) {
			env := g.shared(i, j)
			g.col.Observed = append(g.col.Observed, g.call(g.workload(i, env), g.workload(j, env)))
			added++
		}
	}
	previews := 0
	for i := range g.declared {
		last := g.placed[i][len(g.placed[i])-1]
		if last.expires.IsZero() || previews == max(g.declared/1500, 1) {
			continue
		}
		previews++
		g.col.Observed = append(g.col.Observed, g.call(g.workload(0, g.placed[0][1]), g.workload(i, last)))
	}
	for k := range max(g.declared/500, 2) {
		i := g.hubs + (k*53)%(g.declared-g.hubs)
		steady := g.steady(i)
		g.col.Observed = append(g.col.Observed, g.call(g.workload(i, steady[len(steady)-1]), g.workload(k%g.hubs, g.placed[k%g.hubs][0])))
	}
}

// shared is a persistent environment services i and j both run in:
// placements are suffixes of the profile's, so the shorter one is inside
// the longer.
func (g *gen) shared(i, j int) env {
	a, b := g.steady(i), g.steady(j)
	if len(b) < len(a) {
		a = b
	}
	e := a[g.r.IntN(len(a))]
	return e
}

// inferred adds m workloads no contract describes, in the first cluster, each
// calling one declared service.
func (g *gen) inferred(m int) {
	for k := range m {
		ns := domainWords[k%g.p.Domains]
		name := fmt.Sprintf("legacy-%05d", k)
		g.col.InferredServices = append(g.col.InferredServices, fleet.RawInferredService{
			Namespace: ns, Kind: "Deployment", Name: name,
			Image:      &fleet.InferredValue{Value: "registry.example/legacy/" + name + ":1.0.0", From: "spec.template.spec.containers[0].image"},
			ObservedAt: new(g.now.Add(-time.Minute)),
		})
		j := g.r.IntN(g.declared)
		g.col.Observed = append(g.col.Observed, g.call(fleet.K8sCaller(g.clusters[0].ID, ns, "Deployment", name), g.workload(j, g.placed[j][0])))
	}
}

// outsideContract adds a managed database no offering produced to
// OutsideContractPct of the external systems, at least one.
func (g *gen) outsideContract() {
	for e := range max(g.p.Externals*g.p.OutsideContractPct/100, 1) {
		g.col.ManagedResources = append(g.col.ManagedResources, fleet.RawManagedResource{
			Source: "crossplane", Identity: "host/" + externalName(e) + ".example.com", Type: "rds.aws.upbound.io/Instance",
			Cluster: g.clusters[0].ID, ClusterName: g.clusters[0].Name, Namespace: "platform", Name: externalName(e) + "-db",
			ObservedAt: new(g.now.Add(-time.Minute)),
		})
	}
}
