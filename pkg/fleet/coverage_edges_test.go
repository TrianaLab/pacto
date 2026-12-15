package fleet

import (
	"context"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// TestSmallEdges: a bare query builds its offering list, an unknown severity
// ranks last, a focus node with no service keeps its facts, an exception of a
// revision whose service is gone adds nothing and a provision step whose Stage
// is not found keeps its action.
func TestSmallEdges(t *testing.T) {
	bare := NewQuery(&FleetSnapshot{})
	bare.offeringList = nil // a bare query memoizes nothing
	if refs, _ := bare.offeringListRefs(); len(refs) != 0 {
		t.Fatalf("an empty fleet offers nothing: %v", refs)
	}
	if worstRank("debug") != 0 {
		t.Fatal("an unknown severity ranks 0")
	}
	q := NewQuery(&FleetSnapshot{Services: map[ServiceKey]*ServiceRecord{"pay": {BusinessDomain: "payments"}},
		Targets: map[TargetKey]*TargetRecord{"t1": {ServiceKey: "pay"}}})
	if n := q.placed(MapNode{Key: "t1"}); n.BusinessDomain != "payments" {
		t.Fatalf("a target's node reads its service: %+v", n)
	}
	if n := q.placed(MapNode{Key: "nobody"}); n.BusinessDomain != "" {
		t.Fatalf("no service, no facts: %+v", n)
	}
	m := map[string]OverviewException{}
	q.addExceptions(m, &ContractRevision{ServiceKey: "gone"}, time.Now())
	if len(m) != 0 {
		t.Fatalf("a gone service adds nothing: %v", m)
	}
	a := &NextAction{Verb: "provision", stage: &provisionStage{"pay", "prod"}}
	items := []AttentionItem{{}, {NextAction: a}}
	ResolveStages(t.Context(), items, func(context.Context, string, string) (string, string, bool) { return "", "", false })
	if items[1].NextAction != a || items[1].NextAction.Args != nil {
		t.Fatalf("a Stage not found keeps the action: %+v", items[1].NextAction)
	}
}

// TestWorseAdvisoryAndUnknownSeverity: a critical advisory is worse than a
// low one, a tie keeps the first, and an advisory of a severity Pacto does not
// rank reads as a warning.
func TestWorseAdvisoryAndUnknownSeverity(t *testing.T) {
	a, b := &ContractRevision{Version: "1"}, &ContractRevision{Version: "2"}
	low, crit := vuln.Finding{ID: "L", Severity: vuln.SeverityLow}, vuln.Finding{ID: "C", Severity: vuln.SeverityCritical}
	if r, f := worseOf(a, low, b, crit); r != b || f.ID != "C" {
		t.Fatalf("critical is worse: %v %v", r, f)
	}
	if r, f := worseOf(a, crit, b, crit); r != a || f.ID != "C" {
		t.Fatalf("a tie keeps the first: %v %v", r, f)
	}
	it := vulnerabilityItem(&ServiceRecord{Key: "pay", Name: "pay"}, &ContractRevision{Version: "1", Security: &SecuritySummary{}}, vuln.Finding{ID: "X", Severity: "odd"}, 1)
	if it.Severity != severityWarning {
		t.Fatalf("an unranked severity reads as a warning: %q", it.Severity)
	}
}

// TestIssuerAlsoAndSubLabels: an issuer item names each other cluster's source
// once, and a sub-cluster whose label is its key draws no label.
func TestIssuerAlsoAndSubLabels(t *testing.T) {
	cl := func(id, src string) ClusterRecord {
		return ClusterRecord{Cluster: Cluster{ID: id}, Sources: []string{src}}
	}
	it := (&Query{snap: &FleetSnapshot{}}).issuerDiffersItem("https://issuer", []ClusterRecord{cl("a", "s1"), cl("b", "s2"), cl("c", "s2")}, make([]IssuerModel, 3))
	if len(it.Also) != 1 || it.Also[0].Key != "s2" {
		t.Fatalf("also = %+v", it.Also)
	}
	subs := subsOf(&mapGroupAcc{subLabel: map[string]string{"a": "a", "b": "Team B"}}, groupLayout{subs: []*circle{{key: "a"}, {key: "b"}}})
	if subs[0].Label != "" || subs[1].Label != "Team B" {
		t.Fatalf("subs = %+v", subs)
	}
}
