package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// The demo's cardinality multiplier (#600 M13b2), picked from the page's
// ?scale= (boot.js hands it to the engine as __pactoScale): the one place the
// story's collections grow, so the stress harness opens every route of the
// story at x1, x10, x100 and x1000 with the story's own names still there.
//
//	?scale=100                       every collection below at 100 times its base, to its cap
//	?scale=services:5000,ladders:40  each named collection at that count, to its cap
//
// What each count adds beside the story: services (a generated fleet of that
// many, whose targets and findings follow from it), clusters (that fleet's
// clusters), versions (the deepest history of one generated service), names
// (cluster display names stretched to that length; the schema keeps service,
// team and owner names to 63 and fleetgen stretches one service per domain
// to it), ladders and envs (Delivery chains of that many, over that many
// environments, each Stage running every gate type), audit (Audit log events
// over the generated services), drafts (drafts on legacy-billing), sources
// (data sources), members (clusters asking to join the hub), people (a DRI
// of its own per generated service, up to that many per team, so a team
// page lists its members at scale), and, read by a
// source of their own (scaleCatalog): offerings (a platform service each),
// goldenPaths, targets (of those services), findings (on those targets),
// vex (statements on those services' images) and fanin (services that all
// call one hub, scale-fan-in-hub, so the browser stress run draws a real
// fan-in that grows with the level). room is how many of the organization's
// deployed services the qa environment runs beside team bookings'
// stack (source_canvas_stacks.go): ?scale=room:56 runs all of them.
type demoScale map[string]int

// scaleCaps bounds each collection: where the server pages, the cap is past
// what one page draws; it is also the count at x1000.
var scaleCaps = map[string]int{
	"services": 10000, "clusters": 200, "versions": 400, "names": 120, "ladders": 40, "envs": 30,
	"audit": 100000, "drafts": 500, "sources": 60, "members": 100, "people": 5000,
	"offerings": 300, "goldenPaths": 200, "vex": 500, "targets": 2000, "findings": 5000, "fanin": 400, "room": 56,
}

// scaleBase is each collection's count at x1; a level n asks n times it.
var scaleBase = map[string]int{
	"services": 80, "clusters": 3, "versions": 10, "ladders": 4, "envs": 6,
	"audit": 100, "drafts": 3, "sources": 6, "members": 3, "people": 5,
	"offerings": 3, "goldenPaths": 2, "vex": 5, "targets": 20, "findings": 50, "fanin": 4,
}

// room grows only when it is named (?scale=room:56): a level keeps the default fleet's environments, so the large fleet
// never adds a room no ladder runs through (R6-07, RC23: the scale fixture keeps the default fleet's structure)

// scale is the profile this tab was opened with; empty is the story as it is.
// ponytail: one boot parameter, set once in main before the first build.
var scale demoScale

// parseScale reads ?scale=: a level (a whole number above 1) or a list of
// collection:count pairs. Anything it does not know is ignored, and x1 is the
// story as it is.
func parseScale(param string) demoScale {
	out := demoScale{}
	if n, err := strconv.Atoi(param); err == nil {
		if n <= 1 {
			return out
		}
		for k, b := range scaleBase {
			out[k] = min(b*n, scaleCaps[k])
		}
		if n >= 100 { // the longest names from x100
			out["names"] = scaleCaps["names"]
		}
		return out
	}
	for _, kv := range strings.Split(param, ",") {
		k, v, ok := strings.Cut(kv, ":")
		n, err := strconv.Atoi(v)
		if c, known := scaleCaps[k]; ok && known && err == nil && n > 0 {
			out[k] = min(n, c)
		}
	}
	return out
}

// scaleRegistry is where the generated services are published, and
// scaleFleetSource the source that reads them.
const (
	scaleRegistry    = "oci://registry.example/fleet/"
	scaleFleetSource = "scale-fleet"
)

// scaleSources is the last profile's sources and what they were made for:
// every refold of the tab (a story publish, a claim, a delivery) builds the
// fleet again, and generating 10,000 services each time cost seconds of the
// x1000 boot. A source's collection is never mutated by a build, so the same
// sources serve every refold.
var scaleSources struct {
	key string
	out []fleet.Source
}

// sources are the fleet sources the profile adds: the generated fleet and
// the extra data sources, made once per profile and clock.
func (s demoScale) sources() []fleet.Source {
	key := fmt.Sprint(map[string]int(s), demoNow().UnixNano())
	if scaleSources.out == nil || scaleSources.key != key {
		scaleSources.key, scaleSources.out = key, s.makeSources()
	}
	return scaleSources.out
}

// makeSources makes the sources of [demoScale.sources].
func (s demoScale) makeSources() []fleet.Source {
	var out []fleet.Source
	if n := s["services"]; n > 0 {
		p := fleetgen.ProfileFor(max(n, 40))
		p.ClusterPrefix = "scale-"
		if c := s["clusters"]; c > 0 {
			p.Clusters = max(c, 2)
		}
		if v := s["versions"]; v > 0 {
			p.HistoryDeep = []int{v}
		}
		p.Members = s["people"]
		if l := s["names"]; l > 0 {
			p.LongNames = true
			p.ClusterPrefix = longPrefix(l - len("production-00"))
		}
		out = append(out, fleet.NewMemorySource(scaleFleetSource, fleet.SourceKindKubernetes, fleetgen.CollectionWith(p, 1, demoNow())))
	}
	if c := s.catalog(); c != nil {
		out = append(out, fleet.NewMemorySource(scaleCatalogSource, fleet.SourceKindKubernetes, c))
	}
	for i := range s["sources"] {
		out = append(out, fleet.NewMemorySource(fmt.Sprintf("scale-source-%02d", i+1), "oci", &fleet.Collection{}))
	}
	return out
}

// scaleCatalogSource reads what catalog adds, and scaleFanInHub is the
// service every fanin caller depends on.
const (
	scaleCatalogSource = "scale-catalog"
	scaleFanInHub      = "scale-fan-in-hub"
)

// scaleName is the name of the i-th item of a kind: head-0001, or, with
// long names on, stretched to the 63 characters the schema allows.
func (s demoScale) scaleName(head string, i int) string {
	tail := fmt.Sprintf("-%04d", i+1)
	if s["names"] == 0 {
		return head + tail
	}
	return (head + strings.Repeat("-with-a-long-name", 4))[:63-len(tail)] + tail
}

// catalog is the collection of offerings (one platform service each),
// golden paths, targets of those services to the count asked (one service
// carries them when neither is asked), findings spread over the targets and
// VEX statements spread over the services' images; nil when none is asked.
func (s demoScale) catalog() *fleet.Collection {
	if s["offerings"]+s["goldenPaths"]+s["targets"]+s["findings"]+s["vex"]+s["fanin"] == 0 {
		return nil
	}
	col := &fleet.Collection{Cluster: &fleet.Cluster{ID: "5ca1eca7-0000-4000-8000-000000000001", Name: "scale-catalog", NameSource: fleet.ClusterNameFromContext}}
	add := func(name, extra string, tail ...string) {
		yml := fmt.Sprintf("pactoVersion: \"2.4\"\nservice:\n  name: %s\n  version: 1.0.0\n  domain: platform\n%s  summary: Generated by the demo's ?scale=\n  owner:\n    team: platform-core\n"+
			"interfaces:\n  - name: api\n    type: openapi\n    ref: interfaces/openapi.yaml\nworkload: service\ncapabilities:\n  - type: health\n", name, extra) + strings.Join(tail, "")
		files := fstest.MapFS{"pacto.yaml": {Data: []byte(yml)}, "interfaces/openapi.yaml": {Data: []byte(scaleOpenAPI)}}
		c, doc, err := contract.ParseDocument([]byte(yml))
		if err != nil { // ponytail: the YAML is ours and TestScaleCatalogContractsValidate validates it
			panic(err)
		}
		digest := digestOf("scale-catalog\n" + name)
		col.Revisions = append(col.Revisions, fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, RawYAML: []byte(yml), FS: files}, Document: doc,
			RequestedRef: scaleRegistry + name + ":1.0.0", ResolvedRef: scaleRegistry + name + "@" + digest, Digest: digest, FetchedAt: new(demoNow().Add(-time.Hour))})
	}
	for i := range s["offerings"] {
		add(s.scaleName("scale-offering", i), "  offering: "+s.scaleName("offering", i)+"\n")
	}
	for i := range s["goldenPaths"] {
		add(s.scaleName("scale-golden-path", i), "  template: {}\n")
	}
	s.fanIn(add)
	if len(col.Revisions) == 0 {
		add(s.scaleName("scale-target-host", 0), "")
	}
	for k := range s["vex"] {
		r := &col.Revisions[k%len(col.Revisions)]
		if r.Evidence == nil {
			c := r.Bundle.Contract.Service
			r.Evidence = demoImageEvidence(c.Name, c.Version, demoNow().Add(-3*time.Hour), []vuln.Package{vulnJSONKit}, nil, nil)
		}
		img := &r.Evidence.Images[0]
		if img.VEX == nil {
			img.VEX = []vuln.Item[vuln.VEX]{{Digest: orgDigest("vex", r.Bundle.Contract.Service.Name, "1.0.0"), Time: demoNow().Add(-3 * time.Hour), Verdict: vuln.Verified, Value: vuln.VEX{Format: vuln.FormatOpenVEX}}}
		}
		v := &img.VEX[0].Value
		v.Statements = append(v.Statements, vuln.Statement{Vulnerability: fmt.Sprintf("CVE-2026-9%04d", k), Status: vuln.VEXNotAffected, Justification: "vulnerable_code_not_in_execute_path",
			Products: []string{img.Repository + "@" + img.Digest}, Timestamp: demoNow().Add(-3 * time.Hour)})
	}
	n := s["targets"]
	if n == 0 && s["findings"] > 0 {
		n = 1
	}
	per := 0
	if n > 0 {
		per = (s["findings"] + n - 1) / n
	}
	for k, left := 0, s["findings"]; k < n; k++ {
		r := col.Revisions[k%len(col.Revisions)]
		name := fmt.Sprintf("%s-%04d", r.Bundle.Contract.Service.Name, k+1)
		t := fleet.RawTarget{Scope: "platform", Kind: fleet.SourceKindKubernetes, Name: name, Labels: map[string]string{fleet.TargetEnvironmentLabel: fmt.Sprintf("scale-env-%02d", k%30+1)},
			Service: r.Bundle.Contract.Service.Name, ResolvedRef: r.ResolvedRef, Digest: r.Digest, Compliance: fleet.StatusCompliant, Coverage: &fleet.Coverage{Evaluated: 1, Required: 1},
			EvidenceAt: new(demoNow().Add(-time.Minute)), Workload: &fleet.WorkloadRef{Kind: "Deployment", Name: name}}
		for j := 0; j < per && left > 0; j, left = j+1, left-1 {
			peer := fmt.Sprintf("scale-peer-%04d", j+1)
			t.Findings = append(t.Findings, finding.Finding{Code: finding.CodeDependencyUndeclared, Severity: finding.SeverityWarning, Category: finding.CategoryRuntimeDrift,
				Subject: finding.SubjectRef{Kind: "dependency", Name: peer}, Message: "calls " + peer + ", which the contract does not declare"})
		}
		col.Targets = append(col.Targets, t)
	}
	return col
}

// fanIn adds the fan-in hub and its callers, each depending on it.
func (s demoScale) fanIn(add func(name, extra string, tail ...string)) {
	n := s["fanin"]
	if n == 0 {
		return
	}
	add(scaleFanInHub, "")
	dep := "dependencies:\n  - name: " + scaleFanInHub + "\n    ref: " + scaleRegistry + scaleFanInHub + "\n    required: true\n    compatibility: ^1.0.0\n"
	for i := range n {
		add(s.scaleName("scale-fan-in-caller", i), "", dep)
	}
}

// scaleOpenAPI is the interface every service catalog adds serves.
const scaleOpenAPI = "openapi: 3.0.3\ninfo:\n  title: api\n  version: 1.0.0\npaths:\n  /status:\n    get:\n      responses:\n        \"200\":\n          description: ok\n"

// longPrefix is a readable prefix of n characters.
func longPrefix(n int) string {
	return strings.Repeat("scale-long-cluster-name-", n/24+1)[:max(n, 0)]
}

// auditObjects are the Audit log objects of the generated services: about
// twenty events each (five revisions, each with its referrers), to the
// count asked.
func (s demoScale) auditObjects(services []string) []auditDemoObject {
	var out []auditDemoObject
	for _, name := range services {
		if len(out) >= s["audit"]/20 {
			break
		}
		out = append(out, auditDemoObject{path: strings.TrimPrefix(scaleRegistry, "oci://") + name, name: name, kind: auditContract, revisions: 5})
	}
	return out
}

// scaledServices are the declared services of q the generated fleet adds,
// by name, sorted.
func scaledServices(q *fleet.Query) []string {
	var out []string
	for _, s := range q.SnapshotForSerialization().Services {
		if !s.Inferred() && slices.Contains(s.Sources, scaleFleetSource) {
			out = append(out, s.Name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// scaleRunCap bounds how many generated services keep run records.
const scaleRunCap = 400

// scaleChain is one service the profile delivers and the environments it is
// promoted through, in order: the one record set the profile's run records
// and Delivery chains are both made from.
type scaleChain struct {
	service string
	envs    []string
}

// chains are the profile's delivery chains: each generated service of q (to
// scaleRunCap) through the persistent environments its targets run in, in
// the generated fleet's promotion order, then each Delivery ladder
// (ladderChains). Metrics, the fleet and Delivery then name the same
// services and environments (R11-02, RC13: at scale the tiles read prod-us
// while the run records said prod).
func (s demoScale) chains(q *fleet.Query) []scaleChain {
	var out []scaleChain
	if names := scaledServices(q); s["services"] > 0 && len(names) > 0 {
		names = names[:min(len(names), scaleRunCap)]
		order := fleetgen.ProfileFor(max(s["services"], 40)).Environments
		in := map[string]map[string]bool{}
		for _, n := range names {
			in[n] = map[string]bool{}
		}
		for _, t := range q.SnapshotForSerialization().Targets {
			if m := in[t.Service]; m != nil && slices.Contains(order, t.Environment) {
				m[t.Environment] = true
			}
		}
		for _, n := range names {
			c := scaleChain{service: n}
			for _, e := range order {
				if in[n][e] {
					c.envs = append(c.envs, e)
				}
			}
			out = append(out, c)
		}
	}
	return append(out, s.ladderChains()...)
}

// runRecords are the run records of chains (statsOn), so the Metrics page, its drills and every per-view Metrics section
// read the grown fleet's promotions in the environments the fleet and Delivery name, never only the story's (R4-12,
// RC23). Each service calls the one before it.
func (s demoScale) runRecords(now time.Time, chains []scaleChain) ([]runrecord.Record, error) {
	if len(chains) == 0 {
		return nil, nil
	}
	svcs := make([]orgSvc, len(chains))
	envs := map[string][]string{}
	for i, c := range chains {
		svcs[i] = orgSvc{I: i, Name: c.service, Team: "scale", Domain: "scale"}
		if i > 0 {
			svcs[i].Prev = chains[i-1].service
		}
		envs[c.service] = c.envs
	}
	return statsOn(now, svcs, func(o orgSvc) []string { return envs[o.Name] })
}

// ladderChains are the profile's Delivery chains: ladder k runs
// scale-svc-k through two of the profile's environments into production,
// every pair of environments once before any repeats. A pair always runs the
// lower-numbered environment first, so no two ladders order two environments
// both ways: production keeps its depth and stays the chain end, as it is
// without scale (R11-02, RC13: the scale ladders made production unordered,
// so Metrics' tiles read prod-us alone beside a production chart).
func (s demoScale) ladderChains() []scaleChain {
	n, m := s["ladders"], max(s["envs"], 3)
	var pairs [][2]int
	for a := range m {
		for b := a + 1; b < m; b++ {
			pairs = append(pairs, [2]int{a, b})
		}
	}
	out := make([]scaleChain, 0, n)
	for k := range n {
		p := pairs[k%len(pairs)]
		out = append(out, scaleChain{service: fmt.Sprintf("scale-svc-%03d", k+1),
			envs: []string{fmt.Sprintf("scale-env-%02d", p[0]+1), fmt.Sprintf("scale-env-%02d", p[1]+1), story.Prod}})
	}
	return out
}

// ladders are the Stages of ladderChains, each Stage running every gate
// type.
func (s demoScale) ladders() []*delivery.StageObject {
	var out []*delivery.StageObject
	for _, c := range s.ladderChains() {
		for i, env := range c.envs {
			st := newStage(c.service, env)
			st.Status.Conditions = []delivery.Condition{ready}
			if i == 0 {
				st.Spec.Candidates = delivery.Candidates{Registry: &delivery.RegistryCandidates{}}
			} else {
				st.Spec.Candidates = delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: c.service, Namespace: c.envs[i-1]}}
			}
			st.Spec.Gates.Verify.Window = "2h"
			st.Spec.Approval.Always = true
			st.Spec.Gates.Vulnerabilities = &delivery.VulnerabilityGate{MinSeverity: "critical"}
			out = append(out, st)
		}
	}
	return out
}

// useScale adds the profile's Delivery chains; call it once, after useOrg.
func (d *demoDelivery) useScale(s demoScale) {
	st := s.ladders()
	if len(st) == 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stages = append(d.stages, st...)
	d.changed()
}

// scaleDrafts are the extra drafts on legacy-billing, after the story's
// three, each an agent's unsigned proposal.
func (s demoScale) drafts(key string) []demoDraft {
	var out []demoDraft
	for i := 3; i < s["drafts"]; i++ {
		tag := fmt.Sprintf("draft-%d", i+1)
		out = append(out, demoDraft{tag: tag, digest: digestOf(key + "\n" + tag), onBehalfOf: "pacto-agent"})
	}
	return out
}

// members are the clusters asking to join the hub, past the story's.
func (s demoScale) members() []delivery.ClusterJoinState {
	var out []delivery.ClusterJoinState
	for i := 3; i < s["members"]; i++ {
		out = append(out, delivery.ClusterJoinState{UID: fmt.Sprintf("5ca1e000-0000-4000-8000-%012x", i), Name: fmt.Sprintf("scale-member-%03d", i+1),
			NameSource: fleet.ClusterNameFromContext, State: delivery.JoinPending, Reason: "no approval yet",
			SnapshotAsOf: demoNow().Format("2006-01-02T15:04:05Z07:00"), Status: fleet.SourceAvailable})
	}
	return out
}
