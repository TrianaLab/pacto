package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/internal/fleetgen"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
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
// (data sources) and members (clusters asking to join the hub).
type demoScale map[string]int

// scaleCaps bounds each collection: where the server pages, the cap is past
// what one page draws; it is also the count at x1000.
var scaleCaps = map[string]int{
	"services": 5000, "clusters": 200, "versions": 400, "names": 120, "ladders": 40, "envs": 30,
	"audit": 100000, "drafts": 500, "sources": 60, "members": 100,
}

// scaleBase is each collection's count at x1; a level n asks n times it.
var scaleBase = map[string]int{
	"services": 80, "clusters": 3, "versions": 10, "ladders": 4, "envs": 6,
	"audit": 100, "drafts": 3, "sources": 6, "members": 3,
}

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

// sources are the fleet sources the profile adds: the generated fleet and
// the extra data sources.
func (s demoScale) sources() []fleet.Source {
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
		if l := s["names"]; l > 0 {
			p.LongNames = true
			p.ClusterPrefix = longPrefix(l - len("production-00"))
		}
		out = append(out, fleet.NewMemorySource(scaleFleetSource, fleet.SourceKindKubernetes, fleetgen.CollectionWith(p, 1, demoNow())))
	}
	for i := range s["sources"] {
		out = append(out, fleet.NewMemorySource(fmt.Sprintf("scale-source-%02d", i+1), "oci", &fleet.Collection{}))
	}
	return out
}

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

// ladders are the Stages of the profile's Delivery chains: ladder k runs
// scale-svc-k through two of the profile's environments into production,
// every pair of environments once before any repeats, and each Stage runs
// every gate type.
func (s demoScale) ladders() []*delivery.StageObject {
	n, m := s["ladders"], max(s["envs"], 3)
	var out []*delivery.StageObject
	for k := range n {
		a := k % m
		b := (a + 1 + (k/m)%(m-1)) % m
		svc := fmt.Sprintf("scale-svc-%03d", k+1)
		envs := []string{fmt.Sprintf("scale-env-%02d", a+1), fmt.Sprintf("scale-env-%02d", b+1), story.Prod}
		for i, env := range envs {
			st := newStage(svc, env)
			st.Status.Conditions = []delivery.Condition{ready}
			if i == 0 {
				st.Spec.Candidates = delivery.Candidates{Registry: &delivery.RegistryCandidates{}}
			} else {
				st.Spec.Candidates = delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: svc, Namespace: envs[i-1]}}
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
