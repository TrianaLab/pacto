package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func TestOfferingHiddenByRepositoryKey(t *testing.T) {
	// The contributed xbucket shares the name; only the target repository's
	// own service decides what the caller may read there.
	key := fleet.NewServiceKeyDomain("ghcr.io/acme/team-b", "xbucket")
	hiding := fleet.NewQuery(&fleet.FleetSnapshot{Services: map[fleet.ServiceKey]*fleet.ServiceRecord{
		"c/xbucket": {Key: "c/xbucket", Offering: "xbucket", Contribution: &fleet.ServiceContribution{Producer: "idp-c1"}}}})
	showing := fleet.NewQuery(&fleet.FleetSnapshot{Services: map[fleet.ServiceKey]*fleet.ServiceRecord{key: {Key: key, Name: "xbucket"}}})
	held := &app.DeclarePlan{Baseline: &app.DeclareBaseline{}}
	mismatch := &app.DeclareError{Code: refusal.OfferingMismatch, Message: "ghcr.io/acme/team-b/xbucket already holds xbucket 3.4.1"}
	for name, c := range map[string]struct {
		q    *fleet.Query
		p    *app.DeclarePlan
		err  error
		want bool
	}{
		"hidden baseline":   {hiding, held, nil, true},
		"hidden mismatch":   {hiding, nil, mismatch, true},
		"no view":           {nil, held, nil, true},
		"shown baseline":    {showing, held, nil, false},
		"empty repository":  {hiding, &app.DeclarePlan{}, nil, false},
		"unrelated refusal": {hiding, nil, &app.DeclareError{Code: "VersionRequired"}, false},
	} {
		if got := offeringHidden(c.q, "ghcr.io/acme/team-b/", "xbucket", c.p, c.err); got != c.want {
			t.Errorf("%s: hidden = %v", name, got)
		}
	}
	// The dashboard refuses a hidden offering repository with one refusal
	// that names nothing it holds.
	req := app.DeclareRequest{Service: fleet.OfferingSubjectPrefix + "xbucket", Registry: "ghcr.io/acme/team-b"}
	if r := claimRedacted(dashboard.DeclareWorkload{View: hiding}, req, held, nil); r == nil || r.Code != refusal.NotAllowed || r.Message != offeringHiddenMessage {
		t.Errorf("hidden: %+v", r)
	}
	if r := claimRedacted(dashboard.DeclareWorkload{View: showing}, req, held, nil); r != nil {
		t.Errorf("shown: %+v", r)
	}
}

// TestTemplateNameTakenHiddenRefusal: a golden path's taken repository is a
// baseline refusal, so a caller who may not see the holder gets no tag.
func TestTemplateNameTakenHiddenRefusal(t *testing.T) {
	err := hiddenRefusal("springboot-service", &app.DeclareError{Code: refusal.NameTaken, Message: "r already holds springboot-service 1.0.0"})
	var de *app.DeclareError
	expect(t, errors.As(err, &de) && de.Code == refusal.NameTaken && !strings.Contains(de.Message, "1.0.0"), "%v", err)
	expect(t, hiddenRefusal("x", nil) == nil, "no refusal became one")
}

// TestClaimHiddenByDrafts: a draft of another external system the view does
// not list hides the repository; a draft of anything else is what the
// repository holds, hidden unless the view shows the claiming service.
func TestClaimHiddenByDrafts(t *testing.T) {
	empty := fleet.NewQuery(&fleet.FleetSnapshot{})
	other := &app.DeclarePlan{Drafts: []app.DraftView{{From: app.Declared{InferredFrom: contract.ExternalInferredFrom("twilio")}}}}
	expect(t, claimHidden(empty, "stripe", "stripe", other, nil), "another external system's draft is hidden")
	expect(t, !claimHidden(empty, "twilio", "twilio", other, nil), "the caller's own external system's draft is readable")
	workload := &app.DeclarePlan{Drafts: []app.DraftView{{From: app.Declared{InferredFrom: "k8s:shop/Deployment/web"}}}}
	expect(t, claimHidden(nil, "stripe", "stripe", workload, nil), "a workload draft under a hidden name is hidden")
	expect(t, !claimHidden(empty, "stripe", "stripe", nil, nil), "an empty repository hides nothing")
	expect(t, !lists(nil, "stripe") && !lists(empty, "stripe"), "a view lists no external system it does not hold")
}

// TestRemoteBlockCallerReadsNoServerState: over HTTP a start that reads a
// folder answers ExecuteNeedsStdio.
func TestRemoteBlockCallerReadsNoServerState(t *testing.T) {
	plan := remoteBlockCaller(app.NewService(nil, nil), "", "reg.io/acme", "", nil)
	_, err := plan(t.Context(), block.Change{Kind: block.KindService, Start: &block.Start{Scratch: &block.Scratch{Dir: "/srv"}}}, block.Approval{})
	r, ok := refusal.As(err)
	expect(t, ok && r.Code == refusal.ExecuteNeedsStdio && r.Path == "start.scratch.dir", "folder: %v", err)
	pg := block.ParseRef("reg.io/other/pg:1.0.0@sha256:i")
	_, err = plan(t.Context(), block.Change{Kind: block.KindGoldenPath, Name: "invoices", Start: &block.Start{UpgradeOrigin: &block.Ref{}}}, block.Approval{})
	r, ok = refusal.As(err)
	expect(t, ok && r.Code == refusal.ExecuteNeedsStdio && r.Path == "start.upgrade_origin", "upgrade-origin: %v", err)
	for _, st := range []*block.Start{{Import: &pg}, {Catalog: &pg}} {
		_, err := plan(t.Context(), block.Change{Kind: block.KindOffering, Name: "pg", Start: st}, block.Approval{})
		r, ok := refusal.As(err)
		expect(t, ok && r.Code == refusal.ExecuteNeedsStdio && r.Path == "start", "%s: %v", st.Name(), err)
	}
}

// remoteReviewedCtx is a context whose reviewed caller holds its own
// delivery client and a delivery client with a policy namespace, both on dyn.
func remoteReviewedCtx(t *testing.T) (context.Context, *dynamicfake.FakeDynamicClient, *app.Delivery) {
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	own, dl := &app.Delivery{Dynamic: dyn}, &app.Delivery{Dynamic: dyn, PolicyNamespace: "hub"}
	return context.WithValue(t.Context(), reviewedKey{}, reviewed{own: own, delivery: dl}), dyn, dl
}

// TestRemoteBlockCallerReadsOnlyTheCallersCluster: over HTTP every kind
// plans, and the planners read the cluster only through the caller's own
// credential and delivery client, never what only this server holds (a
// placement's target cluster, the objects Pacto manages).
func TestRemoteBlockCallerReadsOnlyTheCallersCluster(t *testing.T) {
	plan := remoteBlockCaller(app.NewService(nil, nil), "", "", "", nil)
	ctx, dyn, dl := remoteReviewedCtx(t)
	placement := block.Change{Kind: block.KindPlacement, Name: "p", Edit: &block.Edit{Values: map[string]any{"target": map[string]any{"cluster": "prod"}}}}
	for _, c := range []block.Change{placement, {Kind: block.KindSettings}, {Kind: block.KindEnvironmentOffering, Name: "pr-1"}, {Kind: block.KindClusterMember, Name: "m"}} {
		got, err := plan(ctx, c, block.Approval{})
		bc := app.BlockCallerOf(got)
		expect(t, err == nil && bc.Declare.Dynamic == dyn && bc.OpenAPI == nil && bc.Objects == nil && bc.Managed == nil && bc.Accept.Agent, "%s: %+v %v", c.Kind, bc, err)
		expect(t, (bc.Delivery == dl) == (c.Kind == block.KindEnvironmentOffering), "%s delivery: %+v", c.Kind, bc.Delivery)
	}
	got, err := plan(t.Context(), block.Change{Kind: block.KindService, Name: "payments", Start: &block.Start{Scratch: &block.Scratch{}}}, block.Approval{})
	expect(t, err == nil && app.BlockCallerOf(got).Declare.Dynamic == nil, "a token that reads the fleet only reads no cluster: %v", err)
}

// TestRemoteBlockCallerResolvesServerMembers: a producer or member change
// resolves its members from the server's member list.
func TestRemoteBlockCallerResolvesServerMembers(t *testing.T) {
	ctx, _, _ := remoteReviewedCtx(t)
	// With the server's member list, a producer or member change resolves
	// its members from it, as pacto_fleet_clusters shows them to the caller,
	// even for a token that reads no join records; other kinds never read it.
	listed := delivery.ClusterJoinList{Clusters: []delivery.ClusterJoinState{{UID: "u1", Name: "hub", State: delivery.JoinApproved}}}
	members := pactomcp.ClustersProvider(func(context.Context) (delivery.ClusterJoinList, error) { return listed, nil })
	withMembers := remoteBlockCaller(app.NewService(nil, nil), "", "", "", members)
	for kind, want := range map[block.Kind]bool{block.KindProducer: true, block.KindClusterMember: true, block.KindSource: false} {
		got, _ := withMembers(ctx, block.Change{Kind: kind, Name: "x"}, block.Approval{})
		bc := app.BlockCallerOf(got)
		expect(t, (bc.Members != nil) == want && (!want || bc.Joins == nil), "%s: members %v joins %v", kind, bc.Members != nil, bc.Joins)
	}
}

// TestRemoteBlockCallerPinsTheRegistry: a registry the caller names is the
// installation's or under it, never another host the server would open with
// its own credentials, and a server with no installation registry reads none
// (p12-independent F4, F21).
func TestRemoteBlockCallerPinsTheRegistry(t *testing.T) {
	plan := remoteBlockCaller(app.NewService(nil, nil), "", "reg.io/acme", "", nil)
	ctx := t.Context()
	for reg, code := range map[string]refusal.Code{"attacker.example/x": refusal.NotAllowed, "reg.io/acme-evil": refusal.NotAllowed, "10.0.0.1:5000/acme": refusal.NotAllowed,
		"oci://reg.io/acme/sub": "", "reg.io/acme": ""} {
		_, err := plan(ctx, block.Change{Kind: block.KindSettings, Registry: reg}, block.Approval{})
		r, _ := refusal.As(err)
		expect(t, (code == "" && err == nil) || (r != nil && r.Code == code && r.Path == "registry"), "%s: %v", reg, err)
	}
	_, err := remoteBlockCaller(app.NewService(nil, nil), "", "", "", nil)(ctx, block.Change{Kind: block.KindSettings, Registry: "reg.io/acme"}, block.Approval{})
	r, ok := refusal.As(err)
	expect(t, ok && r.Code == refusal.ExecuteNeedsStdio && r.Path == "registry", "pacto mcp over HTTP names no registry: %v", err)
}

// TestMCPAuthoringReadsTheExternalCatalog: over stdio --external-catalog is
// the catalog a new contract's external systems are classified with.
func TestMCPAuthoringReadsTheExternalCatalog(t *testing.T) {
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	expect(t, cmd.Flags().Set("external-catalog", "oci://r/c@sha256:"+strings.Repeat("a", 64)) == nil, "flag")
	a := mcpAuthoring(cmd, svc)
	expect(t, !a.Remote && svc.ExternalCatalogRef == "oci://r/c@sha256:"+strings.Repeat("a", 64), "%+v %q", a, svc.ExternalCatalogRef)
}

// TestRemoteBlockCallerPlansAgainstTheInstallationRegistry: an HTTP caller's
// change that names no registry plans against the dashboard's own, and one
// that names a registry under it keeps it (another registry is refused,
// TestRemoteBlockCallerPinsTheRegistry).
func TestRemoteBlockCallerPlansAgainstTheInstallationRegistry(t *testing.T) {
	plan := remoteBlockCaller(app.NewService(nil, nil), "", "reg.io/acme", "", nil)
	for named, want := range map[string]string{"": "reg.io/acme", "reg.io/acme/team": "reg.io/acme/team"} {
		ctx, err := plan(t.Context(), block.Change{Kind: block.KindSource, Name: "argo-prod", Registry: named}, block.Approval{})
		expect(t, err == nil, "%q: %v", named, err)
		got := app.BlockCallerOf(ctx).Declare.Registry
		expect(t, got == want, "a change naming %q planned against %q, want %q", named, got, want)
	}
}
