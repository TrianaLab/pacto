package delivery

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestWorkloadResource(t *testing.T) {
	for kind, want := range map[string][2]string{
		"Deployment": {"apps", "deployments"}, "StatefulSet": {"apps", "statefulsets"}, "DaemonSet": {"apps", "daemonsets"},
		"ReplicaSet": {"apps", "replicasets"}, "Job": {"batch", "jobs"}, "CronJob": {"batch", "cronjobs"},
	} {
		if g, r, ok := WorkloadResource(kind); !ok || g != want[0] || r != want[1] {
			t.Errorf("%s: %s %s %v", kind, g, r, ok)
		}
	}
	if _, _, ok := WorkloadResource("Rollout"); ok {
		t.Error("Rollout has no resource Pacto asks about")
	}
}

func TestAccessForDefaultsToDeployment(t *testing.T) {
	a, group := AccessFor(StageSpec{Service: ServiceRef{Name: "checkout"}}, "payments")
	if group != "apps" || a.Resource != "deployments" || a.Name != "checkout" || a.Namespace != "payments" || a.Unverified != "" || a.Allowed {
		t.Fatalf("%q %+v", group, a)
	}
}

func TestPhrase(t *testing.T) {
	if got := (WorkloadAccess{Resource: "deployments", Name: "checkout", Namespace: "payments"}).Phrase(); got != "update deployments/checkout in payments" {
		t.Fatal(got)
	}
}

// TestAccessMemo: one review per workload; a missing Stage or an unknown
// kind is unverified and never asked.
func TestAccessMemo(t *testing.T) {
	stage := func(name string, w *WorkloadRef) StageObject {
		var st StageObject
		st.Metadata.Namespace, st.Metadata.Name = "prod", name
		st.Spec.Service.Name, st.Spec.Workload = "payments", w
		return st
	}
	asked := 0
	access := AccessMemo([]StageObject{stage("a", nil), stage("b", nil), stage("c", &WorkloadRef{Kind: "Rollout", Name: "x"})},
		func(_ context.Context, ns string, w WorkloadRef) WorkloadAccess {
			asked++
			return WorkloadAccess{Resource: "deployments", Name: w.Name, Namespace: ns, Allowed: true}
		})
	ctx := context.Background()
	if !access(ctx, "prod", "a").Allowed || !access(ctx, "prod", "b").Allowed || asked != 1 {
		t.Fatalf("one review for one workload: %d", asked)
	}
	if a := access(ctx, "prod", "c"); a.Unverified == "" || asked != 1 {
		t.Fatalf("unknown kind: %+v", a)
	}
	if a := access(ctx, "prod", "gone"); a.Unverified == "" || a.Allowed || asked != 1 {
		t.Fatalf("missing Stage: %+v", a)
	}
}

// TestOperationAccessRamp: a service-wide raise needs access on its anchor
// and every Stage it lists; the first answer that does not allow is the
// answer, and a listed Stage that cannot be read is unverified. Any other
// type asks the anchor alone.
func TestOperationAccessRamp(t *testing.T) {
	ctx := context.Background()
	st := func(ns, name string) StageObject {
		return StageObject{Metadata: ObjectMeta{Namespace: ns, Name: name}, Spec: StageSpec{Service: ServiceRef{Name: name}}}
	}
	all := []StageObject{st("dev", "pay"), st("staging", "pay")}
	get := func(_ context.Context, ns, name string) (*StageObject, error) {
		for _, s := range all {
			if s.Metadata.Namespace == ns && s.Metadata.Name == name {
				return &s, nil
			}
		}
		return nil, errors.New("not found")
	}
	op := OperationSpec{Type: TypeAutonomyRamp, Stage: "pay", Params: Params{Stages: []string{"dev/pay", "staging/pay", "gone/pay"}}}
	listed := RampStages(ctx, op, get)
	if len(listed) != 2 || len(RampStages(ctx, OperationSpec{Type: TypePromote, Params: op.Params}, get)) != 0 {
		t.Fatalf("listed %+v", listed)
	}
	denied := map[string]bool{}
	// The ask is unmemoized here, so each case reads denied as it is now.
	byStage := StagesByName(append([]StageObject{all[0]}, listed...))
	access := func(_ context.Context, ns, stage string) WorkloadAccess {
		if byStage[ns+"/"+stage] == nil {
			return WorkloadAccess{Namespace: ns, Unverified: "the Stage " + stage + " could not be read"}
		}
		return WorkloadAccess{Namespace: ns, Name: stage, Allowed: !denied[ns]}
	}
	if a := OperationAccess(ctx, access, "dev", op); a.Allowed || !strings.Contains(a.Unverified, "could not be read") {
		t.Fatalf("an unread listed Stage: %+v", a)
	}
	op.Params.Stages = op.Params.Stages[:2]
	if a := OperationAccess(ctx, access, "dev", op); !a.Allowed || a.Namespace != "dev" {
		t.Fatalf("allowed everywhere is the anchor's answer: %+v", a)
	}
	denied["staging"] = true
	if a := OperationAccess(ctx, access, "dev", op); a.Allowed || a.Namespace != "staging" {
		t.Fatalf("the Stage the caller lacks: %+v", a)
	}
	denied["dev"] = true
	if a := OperationAccess(ctx, access, "dev", OperationSpec{Type: TypePromote, Stage: "pay"}); a.Allowed || a.Namespace != "dev" {
		t.Fatalf("a promote asks its Stage alone: %+v", a)
	}
}
