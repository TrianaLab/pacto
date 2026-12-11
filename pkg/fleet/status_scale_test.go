package fleet_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/internal/fleetgen"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// partCodes names the part each attention code speaks for: an item with one
// of these codes is the attention side of that part's fact.
var partCodes = map[string]string{
	"INVALID_CONTRACT": fleet.PartContract, "NON_COMPLIANT": fleet.PartRuntime, "HEALTH_FAILING": fleet.PartHealth,
	"UNRESOLVED_DEPENDENCY": fleet.PartDependencies, fleet.LimitationRangeUnsatisfied: fleet.PartDependencies,
	"READINESS_BELOW_MINIMUM": fleet.PartReadiness, "READINESS_EVIDENCE_EXPIRED": fleet.PartReadiness,
}

func partNamed(st *fleet.EntityStatus, name string) fleet.StatusPart {
	for _, p := range st.Parts {
		if p.Name == name {
			return p
		}
	}
	return fleet.StatusPart{}
}

// TestStatusOneModel: for every service of a generated fleet of 400 the
// detail strip is StatusOf's, every warn or err part has the attention item
// of its code at the matching severity, every such item has its part not
// ok, the map node's severity is error whenever a part is and its status
// agrees with the runtime part.
func TestStatusOneModel(t *testing.T) {
	q := scaleQuery(t, 400)
	fm, err := q.Map(fleet.MapQuery{GroupBy: fleet.MapGroupByDomain})
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, g := range fm.Groups {
		page, err := q.MapNodes(fleet.MapNodesQuery{GroupBy: fleet.MapGroupByDomain, Group: g.Key, Limit: fleet.MaxMapNodes})
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range page.Nodes {
			if !n.External {
				checkOneModel(t, q, n)
				checked++
			}
		}
	}
	if checked < 400 {
		t.Errorf("checked %d services, want at least 400", checked)
	}
}

func checkOneModel(t *testing.T, q *fleet.Query, n fleet.MapNode) {
	t.Helper()
	st := q.StatusOf(fleet.KindService, n.Key)
	d, err := q.EntityDetail(fleet.KindService, n.Key)
	if err != nil || !reflect.DeepEqual(d.EntityStatus, st) {
		t.Fatalf("%s: detail strip %+v, StatusOf %+v (%v)", n.Key, d.EntityStatus, st, err)
	}
	checkPartsAgainstAttention(t, q, n, st)
	runtime := partNamed(st, fleet.PartRuntime).State
	if n.Status == fleet.StatusNonCompliant && runtime != fleet.PartErr || n.Status == fleet.StatusCompliant && runtime == fleet.PartErr {
		t.Errorf("%s: map node %s, runtime part %s", n.Key, n.Status, runtime)
	}
}

// checkPartsAgainstAttention: every item of a part's code has that part
// not ok, every warn or err part has its code's item at the matching
// severity, and an err part makes the map node's severity error.
func checkPartsAgainstAttention(t *testing.T, q *fleet.Query, n fleet.MapNode, st *fleet.EntityStatus) {
	t.Helper()
	items, err := q.Attention(fleet.AttentionFilter{Service: n.Key, Limit: fleet.MaxAttentionLimit})
	if err != nil {
		t.Fatal(err)
	}
	severity := map[string]string{}
	for _, it := range items.Items {
		severity[it.Code] = it.Severity
		if name, ok := partCodes[it.Code]; ok && partNamed(st, name).State == fleet.PartOK {
			t.Errorf("%s: item %s but %s is ok", n.Key, it.Code, name)
		}
	}
	anyErr := false
	for _, p := range st.Parts {
		want := map[string]string{fleet.PartErr: "error", fleet.PartWarn: "warning"}[p.State]
		if _, ok := partCodes[p.Code]; ok && want != "" && severity[p.Code] != want {
			t.Errorf("%s: %s part %s %s, attention severity %q", n.Key, p.Name, p.State, p.Code, severity[p.Code])
		}
		anyErr = anyErr || p.State == fleet.PartErr
	}
	if anyErr && n.Severity != "error" {
		t.Errorf("%s: a part is err, the map node severity is %q", n.Key, n.Severity)
	}
}

// TestReadinessAttentionOwnedByTeam: every readiness item of a generated
// fleet is in the backlog of an owner of its service.
func TestReadinessAttentionOwnedByTeam(t *testing.T) {
	q := scaleQuery(t, 400)
	all, err := q.Attention(fleet.AttentionFilter{Category: "readiness", Severity: "warning", Limit: fleet.MaxAttentionLimit})
	if err != nil || all.Total == 0 {
		t.Fatalf("readiness warnings = %+v, %v", all, err)
	}
	owned := map[string]bool{}
	owners, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOwner}, Limit: fleet.MaxEntityLimit})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range owners.Entities {
		l, _ := q.Attention(fleet.AttentionFilter{OwnerKey: o.Key, Category: "readiness", Severity: "warning", Limit: fleet.MaxAttentionLimit})
		for _, it := range l.Items {
			owned[it.Entity.Key] = true
		}
	}
	for _, it := range all.Items {
		if !owned[it.Entity.Key] {
			t.Errorf("%s %s is no owner's", it.Code, it.Entity.Key)
		}
		if it.Code == "READINESS_EVIDENCE_EXPIRED" && it.Reason != "readiness evidence expired 3 days ago" {
			t.Errorf("%s: %q", it.Entity.Key, it.Reason)
		}
	}
}

// TestStatusRestricted: with one cluster hidden, a visible service with a
// target there never reads runtime or health ok, and a domain strip counts
// and names only the services the viewer sees.
func TestStatusRestricted(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return scaleNow }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(400, 1, scaleNow)))
	if err != nil {
		t.Fatal(err)
	}
	hidden, partly := "", map[fleet.ServiceKey]bool{}
	for k, tg := range snap.Targets {
		if c, _, _, _, _ := fleet.ParseTargetKey(k); c != "" && (hidden == "" || c == hidden) {
			hidden, partly[tg.ServiceKey] = c, true
		}
	}
	r := fleet.NewQuery(snap).Restrict(func(c, _ string) bool { return c != hidden }, nil)
	rs := r.Snapshot()
	seen := 0
	domains := map[string]int{}
	for k, s := range rs.Services {
		if !s.Inferred() && !s.Template && s.BusinessDomain != "" {
			domains[s.BusinessDomain]++
		}
		if !partly[k] {
			continue
		}
		seen++
		st := r.StatusOf(fleet.KindService, string(k))
		for _, name := range []string{fleet.PartRuntime, fleet.PartHealth} {
			if partNamed(st, name).State == fleet.PartOK {
				t.Errorf("%s: %s ok with a hidden target", k, name)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no visible service runs in the hidden cluster")
	}
	checkDomainStrips(t, r, rs, domains)
}

// checkDomainStrips: each domain's strip counts its n visible services and
// names only visible ones.
func checkDomainStrips(t *testing.T, r *fleet.Query, rs *fleet.FleetSnapshot, domains map[string]int) {
	t.Helper()
	for dom, n := range domains {
		st := r.StatusOf(fleet.KindDomain, dom)
		tally := st.Services
		if tally.OK+tally.Warn+tally.Err+tally.Unknown != n {
			t.Errorf("%s: tally %+v, want %d services", dom, *tally, n)
		}
		for _, p := range st.Parts {
			name, _, _ := strings.Cut(p.Reason, ": ")
			if rs.Service(name) == nil {
				t.Errorf("%s: %s names %q, not a visible service", dom, p.Name, name)
			}
		}
	}
}
