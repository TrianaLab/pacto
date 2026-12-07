package fleet

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestCheckFederation (26g, KB-S14-4): an installation already on the path
// is FederationCycle, by identity; a path at the depth bound is
// FederationDepthExceeded; an unknown identity checks the depth only.
func TestCheckFederation(t *testing.T) {
	for _, c := range []struct {
		path []string
		self string
		want refusal.Code
	}{
		{nil, "root", ""}, {[]string{"root"}, "child", ""}, {[]string{"root", "child"}, "root", refusal.FederationCycle},
		{[]string{"a", "b", "c", "d"}, "e", refusal.FederationDepthExceeded}, {[]string{"a", "b", "c", "d"}, "", refusal.FederationDepthExceeded},
		{[]string{"a"}, "", ""},
	} {
		r := CheckFederation(c.path, c.self)
		if got := refusal.Code(""); r != nil {
			got = r.Code
			if got != c.want {
				t.Errorf("%v %s: %s", c.path, c.self, got)
			}
		} else if c.want != "" {
			t.Errorf("%v %s: no refusal, want %s", c.path, c.self, c.want)
		}
	}
	if r := CheckFederation([]string{"root", "child"}, "root"); !strings.Contains(r.Message, "root > child") {
		t.Fatalf("the cycle names the path: %s", r.Message)
	}
}

// TestFederationPath reads the header's identities, trimmed and bounded.
func TestFederationPath(t *testing.T) {
	if got := FederationPath(" a, ,b ,c"); strings.Join(got, "|") != "a|b|c" {
		t.Fatalf("%v", got)
	}
	if got := FederationPath(strings.Repeat("x,", 50)); len(got) != MaxFederationDepth+1 {
		t.Fatalf("a long path is cut one past the bound: %d", len(got))
	}
}

func childSnapshot() *FleetSnapshot {
	return &FleetSnapshot{Completeness: CompletenessComplete, Services: map[ServiceKey]*ServiceRecord{
		"pay/api": {Key: "pay/api", Domain: "pay", Name: "api", Status: "Compliant"},
		"orders":  {Key: "orders", Name: "orders", Status: "Unknown"},
		"pay/db":  {Key: "pay/db", Domain: "pay", Name: "db"},
	}}
}

// TestFederationAnswer: a child answers every service by domain and name.
func TestFederationAnswer(t *testing.T) {
	a := NewQuery(childSnapshot()).Federation("key-1", "5.0.0", nil)
	if a.Installation != "key-1" || a.Version != "5.0.0" || a.Total != 3 || a.Truncated || a.Completeness != CompletenessComplete ||
		a.Services[0].Name != "orders" || a.Services[1] != (FederatedService{Domain: "pay", Name: "api", Status: "Compliant"}) {
		t.Fatalf("%+v", a)
	}
}

// federated is a parent snapshot over child sources: eu answers, us is
// unreachable.
func federated(t *testing.T, answer *FederationAnswer) *Query {
	t.Helper()
	us := NewMemorySource("pacto-installation:us", SourceKindInstallation, &Collection{State: &SourceState{Status: SourceUnavailable,
		Error: &SourceError{Code: InstallationUnread, Message: "us did not answer"}}})
	return NewQuery(buildProviders(t, NewMemorySource("pacto-installation:eu", SourceKindInstallation, &Collection{Installation: answer}), us))
}

// TestInstallationsGroupsChildren (26g, A5): the parent lists each child
// with its asOf and completeness, the one asked for by domain and paged; an
// unreachable child is partial and named, never left out.
func TestInstallationsGroupsChildren(t *testing.T) {
	q := federated(t, NewQuery(childSnapshot()).Federation("key-eu", "5.0.0", nil))
	all, err := q.Installations(InstallationQuery{})
	if err != nil || len(all.Items) != 2 || all.Completeness != CompletenessPartial || q.meta().Completeness != CompletenessPartial {
		t.Fatalf("%+v %v", all, err)
	}
	eu, us := all.Items[0], all.Items[1]
	if eu.Name != "eu" || eu.Identity != "key-eu" || eu.Completeness != CompletenessComplete || eu.Total != 3 || eu.AsOf == nil || eu.Domains != nil {
		t.Fatalf("eu %+v", eu)
	}
	if us.Name != "us" || us.Completeness != CompletenessPartial || us.Error.Code != InstallationUnread || us.Total != 0 {
		t.Fatalf("an unreachable child is partial and named: %+v", us)
	}
}

// TestInstallationsPagesOneChild: one child's services page by domain, and
// an unknown child is refused.
func TestInstallationsPagesOneChild(t *testing.T) {
	q := federated(t, NewQuery(childSnapshot()).Federation("key-eu", "5.0.0", nil))
	one, _ := q.Installations(InstallationQuery{Installation: "eu", Limit: 2})
	if len(one.Items) != 1 || len(one.Items[0].Domains) != 2 || one.Items[0].Domains[1].Domain != "pay" || !one.More {
		t.Fatalf("eu by domain %+v", one.Items[0].Domains)
	}
	last, _ := q.Installations(InstallationQuery{Installation: "eu", Offset: 2, Limit: 2})
	if last.More || last.Items[0].Domains[0].Services[0].Name != "db" {
		t.Fatalf("last page %+v", last)
	}
	if _, err := q.Installations(InstallationQuery{Installation: "nope"}); !errors.As(err, new(*InvalidQueryError)) {
		t.Fatalf("an unknown child is refused: %v", err)
	}
}

// TestInstallationsRestrictedIsHidden: a restricted view reads no child's
// services, so each child reads hidden and partial, never empty.
func TestInstallationsRestrictedIsHidden(t *testing.T) {
	q := federated(t, NewQuery(childSnapshot()).Federation("", "5.0.0", nil))
	v := q.Restrict(func(string, string) bool { return false }, nil)
	res, _ := v.Installations(InstallationQuery{})
	if res.Items[0].Error == nil || res.Items[0].Error.Code != InstallationHidden || res.Items[0].Completeness != CompletenessPartial {
		t.Fatalf("%+v", res.Items[0])
	}
}

// TestInstallationsNone: with no child the answer is empty, and a child
// cut past MaxFederatedServices is truncated.
func TestInstallationsNone(t *testing.T) {
	res, _ := NewQuery(buildProviders(t)).Installations(InstallationQuery{})
	if res.Completeness != CompletenessEmpty || len(res.Items) != 0 {
		t.Fatalf("%+v", res)
	}
	big := &FederationAnswer{Completeness: CompletenessComplete, Total: MaxFederatedServices + 1}
	for i := range MaxFederatedServices + 1 {
		big.Services = append(big.Services, FederatedService{Name: "s" + strconv.Itoa(i)})
	}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("pacto-installation:big", SourceKindInstallation, &Collection{Installation: big}))
	if err != nil || len(snap.Installations[0].Services) != MaxFederatedServices || !snap.Installations[0].Truncated {
		t.Fatalf("%v", err)
	}
	if worse(CompletenessPartial, CompletenessComplete) != CompletenessPartial {
		t.Fatal("partial is worse")
	}
}

// TestStatusListsInstallations (A5): the status answer lists every child.
func TestStatusListsInstallations(t *testing.T) {
	res := federated(t, NewQuery(childSnapshot()).Federation("", "5.0.0", nil)).Status(StatusQuery{})
	if len(res.Installations) != 2 || res.Installations[1].Error.Code != InstallationUnread || res.Meta.Completeness != CompletenessPartial {
		t.Fatalf("%+v", res.Installations)
	}
}

// TestFederationPrunesDescendants (26g, KB-S14-4): a child's answer carries
// its own children's; a descendant already on the path is a FederationCycle
// stub, one past the depth bound a FederationDepthExceeded stub, by identity,
// and either makes the answer partial. The parent shows them without services.
func TestFederationPrunesDescendants(t *testing.T) {
	leaf := FederationAnswer{Installation: "key-leaf", Completeness: CompletenessComplete, Services: []FederatedService{{Name: "x"}}}
	mid := FederationAnswer{Installation: "key-mid", Completeness: CompletenessComplete, Services: []FederatedService{{Name: "y"}},
		Children: []FederationAnswer{leaf, {Installation: "key-root"}}}
	q := NewQuery(buildProviders(t, NewMemorySource("pacto-installation:mid", SourceKindInstallation, &Collection{Installation: &mid})))
	a := q.Federation("key-child", "5.0.0", []string{"key-root"})
	if a.Completeness != CompletenessPartial || len(a.Children) != 1 || a.Children[0].Installation != "key-mid" {
		t.Fatalf("%+v", a)
	}
	got := a.Children[0].Children
	if len(got) != 2 || got[0].Installation != "key-leaf" || got[0].Refused != "" || got[1].Refused != refusal.FederationCycle || got[1].Services != nil {
		t.Fatalf("a descendant on the path is a cycle stub: %+v", got)
	}
	deep := q.Federation("key-child", "5.0.0", []string{"a", "b"})
	if leafs := deep.Children[0].Children; leafs[0].Refused != refusal.FederationDepthExceeded || leafs[0].Services != nil {
		t.Fatalf("past the depth bound: %+v", leafs)
	}
}

// TestFederationParentViewOfGrandchildren: with no path nothing is a cycle,
// and the parent shows grandchildren without services.
func TestFederationParentViewOfGrandchildren(t *testing.T) {
	leaf := FederationAnswer{Installation: "key-leaf", Completeness: CompletenessComplete, Services: []FederatedService{{Name: "x"}}}
	mid := FederationAnswer{Installation: "key-mid", Completeness: CompletenessComplete, Services: []FederatedService{{Name: "y"}},
		Children: []FederationAnswer{leaf, {Installation: "key-root"}}}
	q := NewQuery(buildProviders(t, NewMemorySource("pacto-installation:mid", SourceKindInstallation, &Collection{Installation: &mid})))
	if clean := q.Federation("key-child", "5.0.0", nil); clean.Completeness == CompletenessPartial || clean.Children[0].Children[1].Refused != "" {
		t.Fatalf("no path, no cycle: %+v", clean)
	}
	res, _ := q.Installations(InstallationQuery{})
	if kids := res.Items[0].Children; len(kids) != 2 || kids[0].Services != nil || kids[0].Installation != "key-leaf" {
		t.Fatalf("the parent shows grandchildren without services: %+v", kids)
	}
}

// TestInstallationsFindsChildServices (A5, E77): one child's services by
// text or by name, the way search, get, graph and explain read a child; a
// name the child does not hold is not found, a lookup with no child named
// is refused, and a graph or an explain of a child service is partial.
func TestInstallationsFindsChildServices(t *testing.T) {
	q := federated(t, NewQuery(childSnapshot()).Federation("key-eu", "5.0.0", nil))
	byText, err := q.Installations(InstallationQuery{Installation: "eu", Text: "PAY"})
	if err != nil || len(byText.Items[0].Domains) != 1 || len(byText.Items[0].Domains[0].Services) != 2 {
		t.Fatalf("text over domain %+v %v", byText, err)
	}
	one, err := q.Installations(InstallationQuery{Installation: "eu", Service: "pay/db"})
	if err != nil || one.Items[0].Domains[0].Services[0].Name != "db" || len(one.Items[0].Domains[0].Services) != 1 {
		t.Fatalf("by domain/name %+v %v", one, err)
	}
	if _, err := q.Installations(InstallationQuery{Installation: "eu", Service: "nope"}); !errors.As(err, new(*NotFoundError)) {
		t.Fatalf("an absent child service is not found: %v", err)
	}
	if _, err := q.Installations(InstallationQuery{Text: "pay"}); !errors.As(err, new(*InvalidQueryError)) {
		t.Fatalf("a lookup names its child: %v", err)
	}
	if unread, err := q.Installations(InstallationQuery{Installation: "us", Service: "api"}); err != nil || unread.Items[0].Error.Code != InstallationUnread {
		t.Fatalf("an unread child's service is unknown, never not found: %+v %v", unread, err)
	}
	d, err := q.InstallationDetail(InstallationQuery{Installation: "eu", Service: "orders"})
	if err != nil || d.Completeness != CompletenessPartial || d.Meta.Limitations[len(d.Meta.Limitations)-1].Code != LimitationInstallationSummary {
		t.Fatalf("detail %+v %v", d, err)
	}
	if _, err := q.InstallationDetail(InstallationQuery{Installation: "eu", Service: "nope"}); err == nil {
		t.Fatal("detail of an absent service")
	}
}

// fedServices is n services named s0 to s<n-1>.
func fedServices(n int) []FederatedService {
	out := make([]FederatedService, n)
	for i := range out {
		out[i] = FederatedService{Name: fmt.Sprintf("s%d", i), Status: "Compliant"}
	}
	return out
}

// fedTally is what an answer tree holds: its services, answers and depth,
// failing t on an answer with too many children or a too long string.
type fedTally struct{ services, nodes, depth int }

func tallyFederation(t *testing.T, a FederationAnswer, d int, out *fedTally) {
	t.Helper()
	out.nodes++
	out.services += len(a.Services)
	out.depth = max(out.depth, d)
	if len(a.Children) > maxFederationChildren {
		t.Errorf("%s has %d children", a.Installation, len(a.Children))
	}
	for _, s := range a.Services {
		if max(len(s.Name), len(s.Domain), len(s.Status)) > maxFederationString {
			t.Errorf("a long string survived: %q", s.Name)
		}
	}
	for _, c := range a.Children {
		tallyFederation(t, c, d+1, out)
	}
}

// hostileChild is a child answer past every bound: a chain deeper than the
// depth bound, more children than an answer keeps, services past the total
// and strings past the length bound.
func hostileChild() FederationAnswer {
	long := strings.Repeat("x", maxFederationString+1)
	deep := FederationAnswer{Installation: "d9", Services: fedServices(1)}
	for i := 8; i >= 1; i-- {
		deep = FederationAnswer{Installation: fmt.Sprintf("d%d", i), Services: fedServices(1), Children: []FederationAnswer{deep}}
	}
	wide := make([]FederationAnswer, maxFederationChildren+10)
	for i := range wide {
		wide[i] = FederationAnswer{Installation: fmt.Sprintf("w%d", i), Completeness: CompletenessComplete, Services: fedServices(MaxFederatedServices / 50)}
	}
	return FederationAnswer{Installation: long, Version: long, Completeness: "hostile", Refused: "Whatever",
		Services: append(fedServices(3), FederatedService{Name: long}, FederatedService{Domain: long, Name: "d"}, FederatedService{Name: "st", Status: long}),
		Children: append([]FederationAnswer{deep}, wide...)}
}

// wantBoundedRoot fails t unless the hostile child's root lost its long
// strings and unknown codes, kept its four short services and turned the
// chain past the depth bound into a FederationDepthExceeded stub.
func wantBoundedRoot(t *testing.T, got FederationAnswer) {
	t.Helper()
	if got.Installation+got.Version+string(got.Refused) != "" || got.Completeness != CompletenessPartial || !got.Truncated {
		t.Fatalf("%+v", got)
	}
	if len(got.Services) != 4 || got.Services[3].Status != "" {
		t.Fatalf("%+v", got.Services)
	}
	stub := got.Children[0]
	for range MaxFederationDepth - 1 {
		stub = stub.Children[0]
	}
	if stub.Refused != refusal.FederationDepthExceeded || stub.Services != nil || stub.Children != nil {
		t.Fatalf("past the depth bound: %+v", stub)
	}
}

// TestFederationAnswerBoundedAtIngest: a compromised child's answer is
// bounded across its whole subtree when it is read: services together at
// MaxFederatedServices, children per answer, answers per subtree, depth, and
// every string, and the re-served answer stays within the same bounds
// (sec-c p12 F3).
func TestFederationAnswerBoundedAtIngest(t *testing.T) {
	child := hostileChild()
	q := NewQuery(buildProviders(t, NewMemorySource("pacto-installation:c", SourceKindInstallation, &Collection{Installation: &child})))
	got := q.snap.Installations[0].FederationAnswer
	var n fedTally
	tallyFederation(t, got, 1, &n)
	if n.services > MaxFederatedServices || n.nodes > maxFederationNodes || n.depth > MaxFederationDepth+1 {
		t.Fatalf("%+v", n)
	}
	wantBoundedRoot(t, got)
	// The answer this installation re-serves to its own parent is bounded too.
	a := q.Federation("self", "5.0.0", nil)
	n = fedTally{}
	tallyFederation(t, FederationAnswer{Services: a.Services, Children: a.Children}, 0, &n)
	if n.services > MaxFederatedServices || n.nodes > maxFederationNodes+1 {
		t.Fatalf("re-served: %+v", n)
	}
}

// TestFederationReservedChildrenShareOneBudget: many children, each at the
// bound, still share one budget when re-served (sec-c p12 F3).
func TestFederationReservedChildrenShareOneBudget(t *testing.T) {
	many := make([]Source, 3)
	for i := range many {
		c := FederationAnswer{Installation: fmt.Sprintf("c%d", i), Completeness: CompletenessComplete, Services: fedServices(MaxFederatedServices)}
		many[i] = NewMemorySource(fmt.Sprintf("pacto-installation:c%d", i), SourceKindInstallation, &Collection{Installation: &c})
	}
	a := NewQuery(buildProviders(t, many...)).Federation("self", "5.0.0", nil)
	services := 0
	for _, c := range a.Children {
		services += len(c.Services)
	}
	if services > MaxFederatedServices {
		t.Fatalf("re-served children carry %d services", services)
	}
}

// TestUncataloguedChildCodeMarksPartial pins S-27: a descendant a newer
// child left out with a code this Pacto does not catalogue reads partial,
// never complete, and the unknown code is not re-served.
func TestUncataloguedChildCodeMarksPartial(t *testing.T) {
	child := FederationAnswer{Installation: "key-eu", Completeness: CompletenessComplete, Children: []FederationAnswer{
		{Installation: "key-eu-1", Completeness: CompletenessComplete, Refused: "SomethingNew2099"},
		{Installation: "key-eu-2", Completeness: CompletenessComplete, Refused: refusal.FederationCycle},
	}}
	q := NewQuery(buildProviders(t, NewMemorySource("pacto-installation:c", SourceKindInstallation, &Collection{Installation: &child})))
	got := q.snap.Installations[0].FederationAnswer.Children
	if len(got) != 2 || got[0].Completeness != CompletenessPartial || got[0].Refused != "" {
		t.Fatalf("an uncatalogued code reads complete: %+v", got)
	}
	if got[1].Refused != refusal.FederationCycle || got[1].Completeness != CompletenessComplete {
		t.Fatalf("a catalogued code is kept as answered: %+v", got[1])
	}
}
