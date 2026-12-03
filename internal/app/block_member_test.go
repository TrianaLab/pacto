package app

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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
	uses, err := memberUses(members, true, block.Ref{Repo: "ghcr.io/acme/eu-prod"})
	if err != nil || len(uses) != 3 || uses[0].Place != "environment prod" || uses[1].Place != "environment qa" || uses[2].Place != "environment staging" {
		t.Fatalf("%+v %v", uses, err)
	}
	if uses, err := memberUses(members, true, block.Ref{Repo: "u2"}); err != nil || len(uses) != 0 {
		t.Fatalf("an idle member by uid: %+v %v", uses, err)
	}
	if _, err := memberUses(members, false, block.Ref{Repo: "gone"}); err != errMembersUnread {
		t.Fatalf("unread: %v", err)
	}
	if _, err := memberUses(members, true, block.Ref{Repo: "gone"}); err == nil || !strings.Contains(err.Error(), "holds no member gone") {
		t.Fatalf("missing: %v", err)
	}
}

// TestMemberPlan (KB-S14-5): deleting a member whose hub was not read is
// EnvironmentInUse (unknown, never free); a create is refused, since a
// member joins only by a person's approval; a delete plan publishes
// nothing and names the signed removal.
func TestMemberPlan(t *testing.T) {
	e := newCatEnv(t, false)
	k := e.svc.BlockKernel()
	del := block.Change{Kind: block.KindClusterMember, Name: "eu-prod", Action: block.ActionDelete}
	_, err := k.PlanChange(t.Context(), del)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.EnvironmentInUse || !strings.Contains(r.Message, errMembersUnread.Error()) {
		t.Fatalf("unread hub: %v", err)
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
