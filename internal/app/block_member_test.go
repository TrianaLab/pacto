package app

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// TestClusterMemberKindRow (A5): the cluster-member row is filled: the
// operator applies it, its approval is always required, a delete is
// refused with EnvironmentInUse and its record is the cluster-join one.
func TestClusterMemberKindRow(t *testing.T) {
	for _, s := range block.Kinds() {
		if s.Kind != block.KindClusterMember {
			continue
		}
		if s.Pending != "" || s.Adapter != "operator" || s.InUseCode != refusal.EnvironmentInUse || s.AuditPredicate != delivery.PredicateClusterJoin ||
			!strings.Contains(string(s.Document), `"approval":{"const":"required"}`) {
			t.Fatalf("%+v", s)
		}
		return
	}
	t.Fatal("no cluster-member row")
}

// TestMemberUses (KB-S14-5, DM D1): the environments placed on a member
// are those it takes requests for, the one it was produced for and the
// ones it advertises, each once; an unread or missing member is unknown.
func TestMemberUses(t *testing.T) {
	members := []delivery.ClusterJoinState{
		{UID: "u1", Name: "eu-prod", Requests: &delivery.JoinRequests{Environments: []string{"prod", "staging"}},
			Provision: &delivery.JoinProvision{Environment: "prod"}, Environments: []delivery.AdvertisedEnvironment{{Name: "qa", Source: "pacto"}}},
		{UID: "u2", Name: "idle"},
	}
	uses, err := memberUses(members, true, block.Ref{Repo: "ghcr.io/acme/eu-prod"}, nil)
	if err != nil || len(uses) != 3 || uses[0].Place != "environment prod" || uses[1].Place != "environment qa" || uses[2].Place != "environment staging" {
		t.Fatalf("%+v %v", uses, err)
	}
	if uses, err := memberUses(members, true, block.Ref{Repo: "u2"}, nil); err != nil || len(uses) != 0 {
		t.Fatalf("an idle member by uid: %+v %v", uses, err)
	}
	if _, err := memberUses(members, false, block.Ref{Repo: "gone"}, nil); err != errMembersUnread {
		t.Fatalf("unread: %v", err)
	}
	if _, err := memberUses(members, true, block.Ref{Repo: "gone"}, nil); err == nil || !strings.Contains(err.Error(), "holds no member gone") {
		t.Fatalf("missing: %v", err)
	}
}

// TestMemberPlan (KB-S14-5): deleting a member with no registry to read
// its placements from is EnvironmentInUse (unknown, never free); a create is refused, since a
// member joins only by a person's approval; a delete plan publishes
// nothing and names the signed removal.
func TestMemberPlan(t *testing.T) {
	e := newCatEnv(t, false)
	k := e.svc.BlockKernel()
	del := block.Change{Kind: block.KindClusterMember, Name: "eu-prod", Action: block.ActionDelete}
	_, err := k.PlanChange(t.Context(), del)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.EnvironmentInUse || !strings.Contains(r.Message, errPlacementsUnread.Error()) {
		t.Fatalf("no registry: %v", err)
	}
	_, err = k.PlanChange(t.Context(), block.Change{Kind: block.KindClusterMember, Name: "eu-prod", Edit: &block.Edit{Values: map[string]any{"name": "eu-prod", "approval": "required"}}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || !strings.Contains(r.Message, "pacto cluster approve") {
		t.Fatalf("create: %v", err)
	}
	p, err := memberPlanner{}.Plan(t.Context(), del)
	if err != nil || p.IntentDigest == "" {
		t.Fatalf("%+v %v", p, err)
	}
	p.Change = del
	if _, err := (memberPlanner{}).Publish(t.Context(), p, block.Approval{}); !strings.Contains(err.Error(), "pacto cluster remove") {
		t.Fatalf("publish: %v", err)
	}
}

// TestMemberUsesNamesPlacements (E89, KB-S14-5): every placement whose
// target is the member, by its name or its UID, is a use named by the
// placement and its environment, after the environments the member
// carries; a placement on another cluster is not. A placement names the
// member in use even when the hub's members were not read, or no longer
// hold it.
func TestMemberUsesNamesPlacements(t *testing.T) {
	members := []delivery.ClusterJoinState{{UID: "u1", Name: "eu-prod", Requests: &delivery.JoinRequests{Environments: []string{"prod"}}}}
	placements := map[string]block.Placement{
		"qa-u1":   {Environment: "qa", Target: block.PlacementTarget{Cluster: "u1"}},
		"prod-eu": {Environment: "prod", Target: block.PlacementTarget{Cluster: "eu-prod", Namespace: "shop"}},
		"dev-us":  {Environment: "dev", Target: block.PlacementTarget{Cluster: "us-dev"}},
		"preview": {Environment: "preview", Target: block.PlacementTarget{Offering: "ghcr.io/acme/vcluster@sha256:1"}},
	}
	uses, err := memberUses(members, true, block.Ref{Repo: "ghcr.io/acme/eu-prod"}, placements)
	var got []string
	for _, u := range uses {
		got = append(got, u.Place)
	}
	if want := "environment prod|placement prod-eu (environment prod)|placement qa-u1 (environment qa)"; err != nil || strings.Join(got, "|") != want {
		t.Fatalf("%q %v, want %q", got, err, want)
	}
	for _, read := range []bool{false, true} {
		uses, err := memberUses(nil, read, block.Ref{Repo: "ghcr.io/acme/eu-prod"}, placements)
		if err != nil || len(uses) != 1 || uses[0].Place != "placement prod-eu (environment prod)" {
			t.Fatalf("members read %v: %+v %v", read, uses, err)
		}
	}
	if _, err := memberUses(nil, false, block.Ref{Repo: "ghcr.io/acme/eu-prod"}, map[string]block.Placement{"dev-us": placements["dev-us"]}); err != errMembersUnread {
		t.Fatalf("a placement elsewhere does not settle an unread hub: %v", err)
	}
}

// TestMemberPlanNamesPlacements (E89): a person places prod on member
// eu-prod; planning the member's delete through the kernel, the path the
// CLI, pacto_block_plan and /api/block/plan share, is EnvironmentInUse
// naming that placement, with no hub read. Placements that cannot be read
// leave the delete refused as unknown.
func TestMemberPlanNamesPlacements(t *testing.T) {
	e := newSettingsEnv(t)
	k := e.svc.BlockKernel()
	bc := e.person
	bc.Map = &block.PlatformMap{Environments: []block.MapEnvironment{{Name: "prod"}}, Ladders: []block.MapLadder{{Name: "web", Path: []string{"prod"}}}}
	ctx := WithBlockCaller(t.Context(), bc)
	p, err := k.PlanChange(ctx, block.Change{Kind: block.KindPlacement, Name: "prod-eu", Registry: e.registry,
		Edit: &block.Edit{Values: map[string]any{"environment": "prod", "target": map[string]any{"cluster": "eu-prod", "namespace": "shop"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Publish(ctx, p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	del := block.Change{Kind: block.KindClusterMember, Name: "eu-prod", Registry: e.registry, Action: block.ActionDelete}
	_, err = k.PlanChange(t.Context(), del)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.EnvironmentInUse || !strings.Contains(r.Message, "in use by placement prod-eu (environment prod)") {
		t.Fatalf("placed: %v", err)
	}
	placementsReadBack(t, e)
	e.svc.sys.refusalRepo = func(string) (*remote.Repository, error) { return nil, errors.New("no credentials") }
	_, err = k.PlanChange(t.Context(), del)
	// a read that failed keeps its own code, never a block in use (cold test r11 M13)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.RegistryUnreadable || !strings.Contains(r.Message, "could not be read") {
		t.Fatalf("unreadable placements: %v", err)
	}
}

// placementsReadBack: the installation reads prod-eu back, skips a
// placement the empty declaration removed and refuses one that does not
// parse as RegistryUnreadable.
func placementsReadBack(t *testing.T, e *settingsEnv) {
	t.Helper()
	if got, err := e.svc.InstalledPlacements(t.Context(), e.registry); err != nil || len(got) != 1 || got["prod-eu"].Target.Cluster != "eu-prod" {
		t.Fatalf("%+v %v", got, err)
	}
	bc := e.person
	bc.Declare.Registry = e.registry
	placed := WithBlockCaller(t.Context(), bc)
	if got := e.svc.installation(placed).Placements; !reflect.DeepEqual(got, map[string][]string{"prod": {"eu-prod"}}) {
		t.Fatalf("the install facts place prod on eu-prod: %+v", got)
	}
	if got := e.svc.environmentMembers(t.Context()); got != nil {
		t.Fatalf("no registry named: %+v", got)
	}
	signer := signing.Keyed(newKeypair(t), "")
	write := func(name, values string) {
		t.Helper()
		if _, _, err := e.svc.writeDeclaration(t.Context(), signer, placementStore(e.registry, name), "", delivery.SettingsDeclaration{Values: values}); err != nil {
			t.Fatal(err)
		}
	}
	write("gone", "") // the empty declaration removed it
	if got, err := e.svc.InstalledPlacements(t.Context(), e.registry); err != nil || len(got) != 1 {
		t.Fatalf("a removed placement: %+v %v", got, err)
	}
	write("odd", "target: [1]\n")
	if _, err := e.svc.InstalledPlacements(t.Context(), e.registry); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("a placement that does not parse: %v", err)
	}
	if got := e.svc.environmentMembers(placed); got != nil {
		t.Fatalf("unreadable placements are unread: %+v", got)
	}
}

// TestPlacedMembers: each environment's members once, in placement name
// order; a vcluster target names none.
func TestPlacedMembers(t *testing.T) {
	ps := map[string]block.Placement{
		"b": {Environment: "prod", Target: block.PlacementTarget{Cluster: "eu-prod", Namespace: "shop"}},
		"a": {Environment: "prod", Target: block.PlacementTarget{Cluster: "us-prod"}},
		"c": {Environment: "prod", Target: block.PlacementTarget{Cluster: "eu-prod", Namespace: "pay"}},
		"d": {Environment: "dev", Target: block.PlacementTarget{Offering: "reg.io/acme/vcluster@sha256:v"}},
	}
	if got := placedMembers(ps); !reflect.DeepEqual(got, map[string][]string{"prod": {"us-prod", "eu-prod"}}) {
		t.Fatalf("%+v", got)
	}
}
