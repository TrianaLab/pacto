package main

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"sigs.k8s.io/yaml"
)

// TestAuditPolicyCoversWrites keeps the grader's evidence whole: it decides
// who wrote what from the apiserver audit log, so agent-eval.sh's policy logs
// every write verb on every resource at Metadata, before any rule could drop
// one, and nothing else. The only rules ahead of it log more, never less:
// the pod status writes at Request in every namespace, since each member's
// control plane runs in its environment's own pacto-env-<environment>
// (neverServed).
func TestAuditPolicyCoversWrites(t *testing.T) {
	var p struct {
		Kind  string `json:"kind"`
		Rules []struct {
			Level      string   `json:"level"`
			Verbs      []string `json:"verbs"`
			Resources  []any    `json:"resources"`
			Users      []string `json:"users"`
			UserGroups []string `json:"userGroups"`
			Namespaces []string `json:"namespaces"`
		} `json:"rules"`
	}
	raw, err := os.ReadFile("../fixtures/agent-eval/audit-policy.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if p.Kind != "Policy" || len(p.Rules) < 3 {
		t.Fatalf("the agent-eval audit policy is no Policy with a pod status rule, a write rule and a catch-all: %+v", p)
	}
	ps := p.Rules[0]
	podStatus := []any{map[string]any{"group": "", "resources": []any{"pods/status"}}}
	if ps.Level != "Request" || len(ps.Namespaces) > 0 ||
		!slices.Equal(slices.Sorted(slices.Values(ps.Verbs)), []string{"patch", "update"}) ||
		fmt.Sprint(ps.Resources) != fmt.Sprint(podStatus) || len(ps.Users)+len(ps.UserGroups) > 0 {
		t.Errorf("the first rule is %+v, want pods/status update and patch in every namespace at Request", ps)
	}
	w := p.Rules[1]
	verbs := slices.Sorted(slices.Values(w.Verbs))
	if want := []string{"create", "delete", "deletecollection", "patch", "update"}; w.Level != "Metadata" || !slices.Equal(verbs, want) {
		t.Errorf("the first rule logs %v at %q, want %v at Metadata", verbs, w.Level, want)
	}
	if len(w.Resources)+len(w.Users)+len(w.UserGroups)+len(w.Namespaces) > 0 {
		t.Errorf("the write rule is narrowed to some resources, users or namespaces: %+v", w)
	}
	if last := p.Rules[len(p.Rules)-1]; last.Level != "None" || len(last.Verbs)+len(last.Resources) > 0 {
		t.Errorf("the last rule is %+v, want a catch-all at None", last)
	}
}
