/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package dashboard

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"slices"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/runtime"
	rbacv1ac "k8s.io/client-go/applyconfigurations/rbac/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/yaml"

	yamlv3 "gopkg.in/yaml.v3"
)

// observeClusterRole renders the chart under profile observe through Helm and
// returns the rules of the static pacto-dashboard ClusterRole.
func observeClusterRole(t *testing.T) []rbacv1.PolicyRule {
	t.Helper()
	helm, err := exec.LookPath("helm")
	if err != nil {
		// CI's chart legs install Helm; a workstation without it still runs every other test here.
		t.Skip("helm not on PATH")
	}
	out, err := exec.Command(helm, "template", "pacto-operator", chartDir, "-n", "pacto",
		"--set", "profile=observe", "--show-only", "templates/dashboard-observe-rbac.yaml").Output()
	if err != nil {
		t.Fatalf("helm template: %v", err)
	}
	dec := yamlv3.NewDecoder(bytes.NewReader(out))
	for {
		var doc map[string]any
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if doc["kind"] != "ClusterRole" {
			continue
		}
		raw, _ := yaml.Marshal(doc)
		var role rbacv1.ClusterRole
		if err := yaml.Unmarshal(raw, &role); err != nil {
			t.Fatal(err)
		}
		return role.Rules
	}
	t.Fatal("profile observe renders no pacto-dashboard ClusterRole")
	return nil
}

// runtimeRules are the rules the operator applies to a cluster-wide dashboard.
func runtimeRules() []rbacv1.PolicyRule {
	role := clusterRoleAC(false).(*rbacv1ac.ClusterRoleApplyConfiguration)
	out := make([]rbacv1.PolicyRule, len(role.Rules))
	for i, r := range role.Rules {
		out[i] = rbacv1.PolicyRule{APIGroups: r.APIGroups, Resources: r.Resources, ResourceNames: r.ResourceNames,
			Verbs: r.Verbs}
	}
	return out
}

func sameRules(a, b []rbacv1.PolicyRule) bool {
	return slices.EqualFunc(a, b, func(x, y rbacv1.PolicyRule) bool {
		return slices.Equal(x.APIGroups, y.APIGroups) && slices.Equal(x.Resources, y.Resources) &&
			slices.Equal(x.ResourceNames, y.ResourceNames) && slices.Equal(x.Verbs, y.Verbs)
	})
}

// The ClusterRole Helm renders under observe grants exactly what the operator
// applies under the other profiles, so the dashboard reads the same either way.
func TestObserveDashboardRulesMatchRuntime(t *testing.T) {
	if got, want := observeClusterRole(t), runtimeRules(); !sameRules(got, want) {
		t.Fatalf("chart rules =\n%v\nruntime rules =\n%v", got, want)
	}
}

// clusterWrites records every cluster-scoped write the client sends.
func clusterWrites(writes *[]string) interceptor.Funcs {
	return interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if obj.GetNamespace() == "" {
				*writes = append(*writes, "create "+obj.GetName())
			}
			return c.Create(ctx, obj, opts...)
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			if obj.GetNamespace() == "" {
				*writes = append(*writes, "delete "+obj.GetName())
			}
			return c.Delete(ctx, obj, opts...)
		},
		Apply: func(ctx context.Context, c client.WithWatch, obj runtime.ApplyConfiguration,
			opts ...client.ApplyOption) error {
			switch obj.(type) {
			case *rbacv1ac.ClusterRoleApplyConfiguration, *rbacv1ac.ClusterRoleBindingApplyConfiguration:
				*writes = append(*writes, "apply cluster RBAC")
			}
			return c.Apply(ctx, obj, opts...)
		},
	}
}

// With the chart owning the ClusterRole, neither a sync nor a cleanup touches
// cluster RBAC: no apply, and no prune that would delete what Helm rendered.
func TestChartOwnsClusterRoleSkipsPrune(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  Config
	}{
		{"cluster-wide sync", Config{Enabled: true}},
		{"scoped sync", Config{Enabled: true, WatchNamespaces: []string{"payments"}}},
		{"cleanup", Config{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writes []string
			tc.cfg.Image, tc.cfg.Namespace, tc.cfg.ChartOwnsClusterRole = "img", "pacto", true
			r := newReconcilerWithInterceptors(tc.cfg, clusterWrites(&writes), managedRBAC("pacto")...)
			if err := r.Sync(context.Background()); err != nil {
				t.Fatal(err)
			}
			if len(writes) > 0 {
				t.Fatalf("the reconciler wrote cluster RBAC the chart owns: %v", writes)
			}
		})
	}
}

// Under observe the dashboard still asks the API server what each signed-in
// person may read: it keeps the cluster review, and the chart's ClusterRole
// grants it the subjectaccessreviews create.
func TestObserveDashboardStillChecksPerClusterSAR(t *testing.T) {
	cfg := Config{Image: "img", Namespace: "pacto", ChartOwnsClusterRole: true}
	if got := dashboardEnv(t, cfg)["PACTO_DASHBOARD_REVIEW"]; got != "" {
		t.Fatalf("PACTO_DASHBOARD_REVIEW = %q, want the cluster review", got)
	}
	sar := rbacv1.PolicyRule{APIGroups: []string{"authorization.k8s.io"}, Resources: []string{"subjectaccessreviews"},
		Verbs: []string{"create"}}
	granted := func(r rbacv1.PolicyRule) bool { return sameRules([]rbacv1.PolicyRule{r}, []rbacv1.PolicyRule{sar}) }
	if !slices.ContainsFunc(observeClusterRole(t), granted) {
		t.Fatal("the chart's observe ClusterRole grants no subjectaccessreviews create")
	}
}
