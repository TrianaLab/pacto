package fleet

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// riskFleet is a fleet of declared services built from revs and other sources.
func riskFleet(t *testing.T, revs []RawRevision, other ...Source) *Query {
	t.Helper()
	return NewQuery(buildClusterSnap(t, append([]Source{NewMemorySource("oci", "oci", &Collection{Revisions: revs})}, other...)...))
}

// riskRev is one revision of name at version, owned by owner (none when
// empty), depending on each dep at the range given.
func riskRev(name, version, owner string, deps ...contract.Dependency) RawRevision {
	c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: name, Version: version, Owner: contract.Owner{Team: owner}}, Dependencies: deps}
	return ociRev(acme, c, nil)
}

func riskKeys(l RiskLine) []string {
	var out []string
	for _, r := range l.Items {
		out = append(out, r.Label)
	}
	return out
}

func TestFirstRisksNameRealItems(t *testing.T) {
	q := riskFleet(t, []RawRevision{
		riskRev("a", "1.0.0", "team-a", contract.Dependency{Name: "b", Ref: "oci://" + acme + "/b", Required: true, Compatibility: "^2.0.0"}),
		riskRev("b", "1.0.0", ""),
		riskRev("c", "1.0.0", ""),
	}, kernel(call("c", "a")))
	fr := q.Overview().FirstRisks
	if fr.UndeclaredCalls.Count != 1 || !slices.Equal(riskKeys(fr.UndeclaredCalls), []string{"c"}) || fr.UndeclaredCalls.Unknown != "" {
		t.Errorf("undeclared calls %+v", fr.UndeclaredCalls)
	}
	if fr.OutOfRange.Count != 1 || !slices.Equal(riskKeys(fr.OutOfRange), []string{"a"}) || fr.OutOfRange.Unknown != "" {
		t.Errorf("out of range %+v", fr.OutOfRange)
	}
	if fr.Unowned.Count != 2 || !slices.Equal(riskKeys(fr.Unowned), []string{"b", "c"}) {
		t.Errorf("unowned %+v", fr.Unowned)
	}
	for _, r := range slices.Concat(fr.UndeclaredCalls.Items, fr.OutOfRange.Items, fr.Unowned.Items) {
		if r.Kind != KindService || r.Key == "" {
			t.Errorf("item is no service reference: %+v", r)
		}
	}
}

func TestFirstRisksUnknownWithoutSource(t *testing.T) {
	q := riskFleet(t, []RawRevision{riskRev("a", "1.0.0", "team-a")})
	ov := q.Overview()
	fr := ov.FirstRisks
	if !reflect.DeepEqual(fr.UndeclaredCalls, RiskLine{Unknown: RiskNoTraceSource}) {
		t.Errorf("undeclared calls %+v, want unknown (no trace source)", fr.UndeclaredCalls)
	}
	if !reflect.DeepEqual(fr.OutOfRange, RiskLine{Unknown: RiskNoDeclaredRange}) {
		t.Errorf("out of range %+v, want unknown (no declared range)", fr.OutOfRange)
	}
	if fr.Unowned.Unknown != "" || fr.Unowned.Count != 0 {
		t.Errorf("unowned %+v", fr.Unowned)
	}
	if ov.Meta.AsOf.IsZero() || ov.Meta.Completeness == "" {
		t.Errorf("meta %+v", ov.Meta)
	}
	// A call source that saw nothing makes zero a real count.
	traces := NewMemorySource("traces", SourceKindTraces, &Collection{})
	if fr := riskFleet(t, []RawRevision{riskRev("a", "1.0.0", "team-a")}, traces).Overview().FirstRisks; !reflect.DeepEqual(fr.UndeclaredCalls, RiskLine{}) {
		t.Errorf("with a trace source: %+v", fr.UndeclaredCalls)
	}
	// So does a detected provider that reads observed calls.
	mesh := NewMemorySource("mesh", "observation", &Collection{Providers: []Provider{{ID: ProviderIstio, Name: "Istio", UsedFor: []string{UseObservedEdges}, Status: SourceAvailable}}})
	if fr := riskFleet(t, []RawRevision{riskRev("a", "1.0.0", "team-a")}, mesh).Overview().FirstRisks; !reflect.DeepEqual(fr.UndeclaredCalls, RiskLine{}) {
		t.Errorf("with a mesh row: %+v", fr.UndeclaredCalls)
	}
}

func TestFirstRisksBoundedAtThreeItems(t *testing.T) {
	var revs []RawRevision
	for i := range 5 {
		revs = append(revs, riskRev(fmt.Sprintf("s%d", i), "1.0.0", ""))
	}
	fr := riskFleet(t, revs).Overview().FirstRisks
	if fr.Unowned.Count != 5 || len(fr.Unowned.Items) != firstRiskItems {
		t.Errorf("unowned %+v", fr.Unowned)
	}
}

func TestFirstRisksInferredSortAfterDeclared(t *testing.T) {
	// cart is inferred and calls postgresql; orders is declared and calls
	// gift-cards without declaring it. The same service twice is one item.
	q := goldenWith(t, true, kernel(call(cartName, "postgresql"), call("orders", "gift-cards"), call("orders", "http-service")))
	l := q.Overview().FirstRisks.UndeclaredCalls
	if l.Count < 2 || len(l.Items) != 2 {
		t.Fatalf("undeclared calls %+v", l)
	}
	if l.Items[0].Declaration != DeclarationDeclared || l.Items[0].Label != "orders" || l.Items[1].Declaration != DeclarationInferred {
		t.Errorf("items %+v, want orders (declared) before cart (inferred)", l.Items)
	}
}
