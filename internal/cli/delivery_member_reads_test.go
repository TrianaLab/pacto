package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// hubMembers reads the members of e's hub as the dashboard does.
func (e *clusterEnv) hubMembers() *memberDelivery {
	return newMemberDelivery(app.NewService(nil, nil), &app.JoinOptions{Resolve: func(ctx context.Context) (app.JoinOptions, error) {
		return app.JoinsOn(ctx, e.hub(), e.repo, "", delivery.PolicyNamespace)
	}})
}

// failingMembers are members whose joins cannot be resolved (err) or name
// no registry (err nil).
func failingMembers(err error) *memberDelivery {
	return newMemberDelivery(app.NewService(nil, nil), &app.JoinOptions{Resolve: func(context.Context) (app.JoinOptions, error) {
		return app.JoinOptions{}, err
	}})
}

// code is the dashboard refusal code of err, "" for none.
func code(err error) string {
	var de *dashboard.DeliveryError
	if errors.As(err, &de) {
		return string(de.Code)
	}
	return ""
}

// TestDashDeliveryPlanMemberMode: the dashboard's plan route plans a member
// request over the hub's members, refuses one that names a Stage too or a
// version, and a host that reads no members says so; the environments
// answer reads the members with no target.
func TestDashDeliveryPlanMemberMode(t *testing.T) {
	eu, us := newJoinMember(euProd, "eu-prod"), newJoinMember(usProd, "us-prod")
	e := newRequestHub(t, eu, us)
	a := dashDelivery{id: &dashboardIdentity{members: e.hubMembers(), now: time.Now}}
	ctx := t.Context()
	req := delivery.Request{Service: "billing", Environment: "production", To: memberDigest}
	p, err := a.Plan(ctx, req)
	if err != nil || p.Members == nil || len(p.Members.Placement.Placed) != 2 || !strings.Contains(p.Members.Next, "--confirm") {
		t.Fatalf("%v %+v", err, p.Members)
	}
	plans := a.Members(ctx, "billing", []string{"production"})
	if len(plans) != 1 || plans[0].Environment != "production" || plans[0].Digest != "" || len(plans[0].Placement.Placed) != 2 {
		t.Fatalf("%+v", plans)
	}
	for c, r := range map[string]delivery.Request{
		string(refusal.DigestRequired): {Service: "billing", Environment: "production", To: "1.5.0"},
		string(refusal.StageOrMembers): {Stage: "billing-prod", Service: "billing", Environment: "production", To: memberDigest},
	} {
		if _, err := a.Plan(ctx, r); code(err) != c {
			t.Errorf("%s: %v", c, err)
		}
	}
	// The MCP plan tool plans the same over stdio, and refuses without members.
	if p, err := (mcpDelivery{members: e.hubMembers()}).Plan(ctx, req); err != nil || p.Members == nil {
		t.Fatalf("mcp: %v", err)
	}
	if _, err := (mcpDelivery{}).Plan(ctx, req); !errors.Is(err, error(errNoMembers)) {
		t.Fatalf("mcp, no members: %v", err)
	}
}

// TestDashDeliveryMembersWithoutMembers: a host that reads no members is its
// own only member: a member request plans on its one Stage of the service
// and environment (NoStage with none placed) and answers no member plans;
// members that cannot be read answer one partial plan saying why, and a
// host that reads members leaves a member request for a person to sign.
func TestDashDeliveryMembersWithoutMembers(t *testing.T) {
	ctx := t.Context()
	req := delivery.Request{Service: "billing", Environment: "production", To: memberDigest}
	act := &app.Delivery{Dynamic: fakeDelivery()}
	for _, none := range []dashDelivery{{act: act}, {act: act, id: &dashboardIdentity{}}} {
		if _, err := none.Plan(ctx, req); code(err) != "NoStage" {
			t.Errorf("no members, no Stage: %v", err)
		}
		if _, _, err := none.Propose(ctx, req); code(err) != "NoStage" {
			t.Errorf("no members, no Stage, propose: %v", err)
		}
		if none.Members(ctx, "billing", nil) != nil {
			t.Error("no members, no plans")
		}
	}
	if _, _, err := (dashDelivery{id: &dashboardIdentity{members: failingMembers(nil)}}).Propose(ctx, req); code(err) != "MemberRequestNeedsPerson" {
		t.Errorf("members, propose: %v", err)
	}
	if _, err := (dashDelivery{id: &dashboardIdentity{members: failingMembers(nil)}}).Plan(ctx, req); err == nil || !strings.Contains(err.Error(), refusal.Sentence(errNoMemberRegistry.Error()).String()) {
		t.Errorf("no registry: %v", err)
	}
	broken := dashDelivery{id: &dashboardIdentity{members: failingMembers(errors.New("hub down")), now: time.Now}}
	plans := broken.Members(ctx, "billing", nil)
	if len(plans) != 1 || plans[0].Completeness != fleet.CompletenessPartial || !strings.Contains(plans[0].Notes[0], "hub down") {
		t.Fatalf("%+v", plans)
	}
}

// refusedHub is a hub whose member us-prod refused alice's request at
// intake and whose member eu-prod raised it and its gates rejected it.
func refusedHub(t *testing.T) *clusterEnv {
	t.Helper()
	eu, us := newJoinMember(euProd, "eu-prod"), newJoinMember(usProd, "us-prod")
	e := newRequestHub(t, eu, us)
	e.answer(t, us, delivery.RequestOutcome{Request: e.ask(t, us.uid), State: delivery.RequestRefused, Code: "NoStage",
		Reason: "no Stage of billing for production", Next: "create the Stage"})
	op := &delivery.RequestedOperation{Namespace: "billing", Name: "billing-prod-req-0123456789", Stage: "billing-prod"}
	asked := e.ask(t, eu.uid)
	e.answer(t, eu, delivery.RequestOutcome{Request: asked, State: delivery.RequestRaised, Operation: op})
	e.answer(t, eu, delivery.RequestOutcome{Request: asked, State: delivery.RequestConcluded, Outcome: delivery.Rejected,
		Published: "pacto.published: no publisher signature for billing in billing", Operation: op})
	return e
}

// rowOf is the refusal row of member name.
func rowOf(t *testing.T, r *dashboard.PublishRefusals, name string) dashboard.PublishRefusal {
	t.Helper()
	for _, row := range r.Refusals {
		if row.Cluster == name {
			return row
		}
	}
	t.Fatalf("no row of %s in %+v", name, r.Refusals)
	return dashboard.PublishRefusal{}
}

// TestRefusalsListMemberRefusals: a hub lists the requests its members
// refused and those their gates rejected, as check member rows naming the
// member; a hub whose members cannot be read is partial.
func TestRefusalsListMemberRefusals(t *testing.T) {
	// The registry reads must not fall back to the machine's own cluster.
	t.Setenv("KUBECONFIG", filepath.Join(t.TempDir(), "none"))
	e := refusedHub(t)
	a := dashDelivery{d: &app.Delivery{}, id: &dashboardIdentity{members: e.hubMembers()}}
	r, err := a.PublishRefusals(t.Context(), "")
	if err != nil || r == nil || len(r.Refusals) != 2 || r.Completeness != "complete" || !strings.Contains(r.Note, "members") {
		t.Fatalf("%v %+v", err, r)
	}
	us, eu := rowOf(t, r, "us-prod"), rowOf(t, r, "eu-prod")
	// Each row carries its next step and MCP tool: the catalog's for NoStage;
	// a promote the member's gates rejected is Refused, read with explain on
	// the member, in words since it runs there, never planned again.
	expect(t, us.CLI == refusal.New(refusal.NoStage, "us-prod", "").CLI && us.MCP != "", "next steps: %+v", us)
	expect(t, strings.HasPrefix(eu.CLI, "on eu-prod, read why: pacto delivery explain billing-") && strings.HasSuffix(eu.CLI, " --namespace billing") &&
		eu.MCP == refusal.New(refusal.Refused, "", "").MCP, "rejected: %+v", eu)
	us.At, eu.At, us.CLI, us.MCP, eu.CLI, eu.MCP = "", "", "", "", "", ""
	if want := (dashboard.PublishRefusal{Service: "billing", Check: "member", Cluster: "us-prod", Digest: memberDigest, Code: "NoStage",
		Reason: "no Stage of billing for production", Actor: alice, Verified: true}); us != want {
		t.Errorf("%+v", us)
	}
	if want := (dashboard.PublishRefusal{Service: "billing", Check: "member", Cluster: "eu-prod", Digest: memberDigest, Code: "Refused", Namespace: "billing", Stage: "billing-prod",
		Reason: "pacto.published: no publisher signature for billing in billing", Actor: alice, Verified: true}); eu != want {
		t.Errorf("%+v", eu)
	}
	// pacto delivery refusals --registry reads them on the hub too.
	if out, _, err := runRoot(t, e.d, nil, "delivery", "refusals", "--registry", e.repo); err != nil || !strings.Contains(out, `"cluster": "us-prod"`) {
		t.Errorf("%v %s", err, out)
	}
	// --agent-prompt turns each coded refusal into its fix_problem prompt.
	expect(t, refusalPrompts(t, e.d, e.repo), "the member refusals made no prompt each")
	// So does pacto delivery environments --registry, per environment.
	if out, _, err := runRoot(t, e.d, nil, "delivery", "environments", "--service", "billing", "--registry", e.repo); err != nil || !strings.Contains(out, `"members": [`) {
		t.Errorf("%v %s", err, out)
	}
}

// refusalPrompts reports whether pacto delivery refusals --agent-prompt
// over the hub repo prints one fix_problem prompt per member refusal.
func refusalPrompts(t *testing.T, d deps, repo string) bool {
	t.Helper()
	out, _, err := runRoot(t, d, nil, "delivery", "refusals", "--registry", repo, "--agent-prompt")
	return err == nil && strings.HasPrefix(out, "Fix a problem Pacto reported\n") && strings.Contains(out, "on member eu-prod") && strings.Count(out, "\n---\n") == 1
}

// TestRefusalsMembersUnread: no records and no members is no answer;
// members that cannot be resolved or read make the answer partial.
func TestRefusalsMembersUnread(t *testing.T) {
	if r, _ := (dashDelivery{d: &app.Delivery{}, id: &dashboardIdentity{}}).PublishRefusals(t.Context(), ""); r != nil {
		t.Errorf("no records, no members: %+v", r)
	}
	broken := dashDelivery{d: &app.Delivery{}, id: &dashboardIdentity{members: failingMembers(errors.New("hub down")), now: time.Now}}
	if r, _ := broken.PublishRefusals(t.Context(), ""); r.Completeness != "partial" || !strings.Contains(strings.Join(r.Unreadable, ";"), "hub down") {
		t.Errorf("%+v", r)
	}
	// A remote caller reads the members unread in fixed words, in the
	// refusals and in the member plans (sec-c p12 fixE).
	remote := refusal.Remote(t.Context())
	if r, _ := broken.PublishRefusals(remote, ""); strings.Contains(strings.Join(r.Unreadable, ";"), "hub down") ||
		!strings.Contains(strings.Join(r.Unreadable, ";"), refusal.CauseHidden) {
		t.Errorf("remote refusals: %+v", r)
	}
	if plans := broken.Members(remote, "billing", nil); len(plans) != 1 || strings.Contains(fmt.Sprint(plans), "hub down") {
		t.Errorf("remote members: %+v", plans)
	}
	// A registry that does not answer leaves the members unread.
	down := dashDelivery{d: &app.Delivery{}, id: &dashboardIdentity{members: newMemberDelivery(app.NewService(nil, nil), &app.JoinOptions{
		Repository: "127.0.0.1:1/acme/" + delivery.TargetSnapshotRepository, Hub: clusterHubUID, Delivery: &app.Delivery{}})}}
	if r, _ := down.PublishRefusals(t.Context(), ""); r.Completeness != "partial" || len(r.Unreadable) == 0 || !strings.HasPrefix(r.Unreadable[0], "members: ") {
		t.Errorf("%+v", r)
	}
}

// TestRefusalsMemberRowsRestricted: a signed-in reader does not see a
// member no live channel reviews for (counted in hidden), and sees a row of
// a member whose namespace they may not read without that namespace; a
// reader the hub cannot name sees none.
func TestRefusalsMemberRowsRestricted(t *testing.T) {
	e := refusedHub(t)
	id, _, _ := operationAccessWorld(t)
	id.viewer = authn.NewViewer(func(context.Context) map[string]authn.Review {
		return map[string]authn.Review{euProd: func(_ context.Context, _ authn.Person, ns string, _ authn.ResourceAttributes) (bool, error) {
			return ns != "billing", nil
		}}
	})
	id.members = e.hubMembers()
	a := dashDelivery{d: &app.Delivery{}, id: id}
	r, err := a.PublishRefusals(t.Context(), "")
	if err != nil || len(r.Refusals) != 1 || r.Hidden != 1 {
		t.Fatalf("%v %+v", err, r)
	}
	eu := rowOf(t, r, "eu-prod")
	if eu.Namespace != "" || eu.Stage != "" || strings.Contains(eu.CLI, "billing") || strings.Contains(eu.Reason, " billing in billing") || !strings.Contains(eu.Reason, "a namespace you may not read") {
		t.Errorf("namespace kept: %+v", eu)
	}
	id.cluster = nil
	if r, _ := a.PublishRefusals(t.Context(), ""); len(r.Refusals) != 0 || r.Hidden != 2 {
		t.Errorf("nobody named: %+v", r)
	}
}

// TestMemberReadsOverRemoteMCPUseTheReviewedCaller: on the dashboard's /mcp
// there is no session: a member read is reviewed as the caller the
// apiserver named for the request, a request naming nobody sees nothing,
// and the plan tool reads the dashboard's members narrowed to that caller.
func TestMemberReadsOverRemoteMCPUseTheReviewedCaller(t *testing.T) {
	e := refusedHub(t)
	id, _, _ := operationAccessWorld(t)
	id.viewer = authn.NewViewer(func(context.Context) map[string]authn.Review {
		return map[string]authn.Review{euProd: func(_ context.Context, p authn.Person, _ string, _ authn.ResourceAttributes) (bool, error) {
			return p.User == "bob", nil
		}}
	})
	id.members = e.hubMembers()
	a := dashDelivery{id: id}
	for user, want := range map[string]bool{"bob": true, "carol": false, "": false} {
		ctx := context.WithValue(t.Context(), reviewedKey{}, reviewed{person: authn.Person{User: user}})
		var o app.MemberPlanOptions
		a.restrictMembers(ctx, &o)
		if got := o.Restrict(euProd, "billing"); got != want {
			t.Errorf("%q: %v", user, got)
		}
	}
	api := remoteMCP{id: id}.deliveryAPI(&app.Delivery{})
	if api.members != id.members || api.scope == nil {
		t.Fatalf("%+v", api)
	}
	if api := (remoteMCP{}).deliveryAPI(&app.Delivery{}); api.members != nil || api.scope != nil {
		t.Fatalf("%+v", api)
	}
	ctx := context.WithValue(t.Context(), reviewedKey{}, reviewed{person: authn.Person{User: "bob"}})
	if p, err := api.Plan(ctx, delivery.Request{Service: "billing", Environment: "production", To: memberDigest}); err != nil || p.Members == nil {
		t.Fatalf("%v %+v", err, p)
	}
}

// TestDashDeliveryDay2FactsReadsAsTheCaller: the dashboard's day-2 facts are
// the caller's delivery read, its error included.
func TestDashDeliveryDay2FactsReadsAsTheCaller(t *testing.T) {
	a := dashDelivery{d: &app.Delivery{Dynamic: dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())}}
	if _, err := a.Day2Facts(t.Context(), "prod", "ghost"); err == nil {
		t.Fatal("a Stage that does not exist read facts")
	}
}

// TestDashDeliveryLogsReadsAsTheCaller (cold test 13 C16): the dashboard's
// log read is the caller's delivery read.
func TestDashDeliveryLogsReadsAsTheCaller(t *testing.T) {
	a := dashDelivery{d: &app.Delivery{Dynamic: dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{{Version: "v1", Resource: "pods"}: "PodList"})}}
	if got, err := a.Logs(t.Context(), "preview-1", "web", 10); err != nil || len(got) != 0 {
		t.Fatalf("Logs = %+v, %v", got, err)
	}
}
