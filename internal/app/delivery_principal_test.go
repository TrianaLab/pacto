package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const agentUser = "system:serviceaccount:agents:bot"

// asAgent makes every later caller lookup on c answer agentUser.
func asAgent(c *dynamicfake.FakeDynamicClient) {
	c.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"userInfo": map[string]any{
			"username": agentUser}}}}, nil
	})
}

// TestProposeAgentNeedsOnBehalfOf: the client refuses an agent's propose
// that names nobody, itself or a service account before it reaches the
// cluster, with the code a client shows and the flag that fixes it.
func TestProposeAgentNeedsOnBehalfOf(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for behalf, code := range map[string]refusal.Code{"": refusal.NoPrincipal, agentUser: refusal.SelfPrincipal, "system:serviceaccount:a:b": refusal.NotAPerson} {
		d, c, _ := deliveryFixture(t, agentUser, nil, nil)
		_, plan, err := d.Propose(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB, OnBehalfOf: behalf})
		var who *PrincipalError
		if !errors.As(err, &who) || who.Code != code || !strings.Contains(err.Error(), "--on-behalf-of") || plan.IntentDigest == "" {
			t.Fatalf("on behalf of %q: %v %+v", behalf, err, who)
		}
		for _, a := range c.Actions() {
			if a.GetVerb() == "create" && a.GetResource().Resource == "operations" {
				t.Fatalf("on behalf of %q: an Operation was created", behalf)
			}
		}
	}
	d, _, _ := deliveryFixture(t, agentUser, nil, nil)
	if _, _, err := d.Propose(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB, OnBehalfOf: "dana"}); err != nil {
		t.Fatalf("an agent naming a person proposes: %v", err)
	}
}

// TestPlanAgentWithoutPrincipalStillPlans: a plan is a preview and names
// nobody, so it is never refused for that.
func TestPlanAgentWithoutPrincipalStillPlans(t *testing.T) {
	t.Parallel()
	d, _, _ := deliveryFixture(t, agentUser, nil, nil)
	if plan, _, err := d.Plan(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB}); err != nil || plan.IntentDigest == "" {
		t.Fatalf("plan: %+v %v", plan, err)
	}
}

// TestUndoPlanAsAgentNeedsNoPrincipal: an agent reads what undoing a change
// would take without naming anyone.
func TestUndoPlanAsAgentNeedsNoPrincipal(t *testing.T) {
	t.Parallel()
	applied := map[string]any{"phase": "Concluded", "outcome": "Succeeded", "pointer": map[string]any{"before": dlC, "after": dlA}}
	e := newRecordEnv(t, opFixture("ship", shipSpec(dlA), applied))
	e.twoRecords()
	asAgent(e.c)
	if u, err := e.d.Undo(context.Background(), "prod", "ship", ""); err != nil || u.Kind != "rollback" || u.Plan == nil {
		t.Fatalf("undo plan as an agent = %+v %v", u, err)
	}
}

// TestProgressAsAgentNeedsNoPrincipal: progress plans the candidate as the
// caller, and an agent caller names nobody.
func TestProgressAsAgentNeedsNoPrincipal(t *testing.T) {
	t.Parallel()
	d, c := statusFixture(t)
	asAgent(c)
	ri := c.Resource(gvrStages).Namespace("prod")
	u, _ := ri.Get(context.Background(), "payments-prod", metav1.GetOptions{})
	_ = unstructured.SetNestedField(u.Object, dlB, "status", "candidate")
	_ = unstructured.SetNestedSlice(u.Object, []any{map[string]any{"type": "Ready", "status": "True", "reason": "Ready"}}, "status", "conditions")
	if _, err := ri.Update(context.Background(), u, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	s, err := d.Status(context.Background(), delivery.StatusQuery{Service: "payments", Why: true})
	if err != nil || len(s.Stages) == 0 || s.Stages[0].Progress == nil || s.Stages[0].Progress.Plan == nil {
		t.Fatalf("progress as an agent = %+v %v", s, err)
	}
}

// TestPrincipalErrorIsRefusal: the client's principal refusal is a catalog
// refusal at --on-behalf-of that refusal.As finds, with the text a person
// read before.
func TestPrincipalErrorIsRefusal(t *testing.T) {
	t.Parallel()
	d, _, _ := deliveryFixture(t, agentUser, nil, nil)
	_, _, err := d.Propose(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB})
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.NoPrincipal || r.Path != "--on-behalf-of" || r.CLI == "" {
		t.Fatalf("%v %+v", err, r)
	}
	want := "refused: an agent (" + agentUser + ") proposed this change; " + r.Message +
		"\n  fix: pass the person who asked for it with --on-behalf-of (MCP on_behalf_of)"
	if err.Error() != want {
		t.Fatalf("text changed: %q", err.Error())
	}
}

// TestProposeAgentTypeItMayNotRaise: an agent's propose of a type only a
// person raises is refused NotPermitted, as its plan predicts, before an
// Operation is created.
func TestProposeAgentTypeItMayNotRaise(t *testing.T) {
	t.Parallel()
	d, c, _ := deliveryFixture(t, agentUser, nil, nil)
	_, plan, err := d.Propose(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeFreeze, OnBehalfOf: "dana"})
	var r *refusal.Refusal
	if !errors.As(err, &r) || r.Code != refusal.NotPermitted || !strings.Contains(r.Message, "an agent may not raise") || plan.IntentDigest == "" {
		t.Fatalf("an agent's freeze: %v %+v", err, plan)
	}
	for _, a := range c.Actions() {
		if a.GetVerb() == "create" && a.GetResource().Resource == "operations" {
			t.Fatal("an Operation was created")
		}
	}
}

// TestProposeOutsideTheAgentGrantEnvironments (SEC-C2-AGENT-02): an agent
// whose agent-access grant reaches only dev cannot propose on a Stage of
// another environment, and nothing is created; a grant that reaches the
// Stage's environment proposes.
func TestProposeOutsideTheAgentGrantEnvironments(t *testing.T) {
	t.Parallel()
	d, c, _ := deliveryFixture(t, agentUser, nil, nil)
	st, err := d.Stage(context.Background(), "prod", "payments-prod")
	if err != nil {
		t.Fatal(err)
	}
	ctx := block.WithAgentEnvironments(context.Background(), []string{"dev"})
	if _, _, err := d.Propose(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB, OnBehalfOf: "dana"}); func() bool { r, ok := refusal.As(err); return !ok || r.Code != refusal.NotPermitted }() {
		t.Fatalf("a proposal outside the grant's environments: %v", err)
	}
	for _, a := range c.Actions() {
		if a.GetVerb() == "create" && a.GetResource().Resource == "operations" {
			t.Fatal("an Operation was created outside the grant's environments")
		}
	}
	ctx = block.WithAgentEnvironments(context.Background(), []string{st.Spec.Environment})
	if _, _, err := d.Propose(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB, OnBehalfOf: "dana"}); err != nil {
		t.Fatalf("a proposal in the grant's environment: %v", err)
	}
}
