package main

import (
	"context"
	"strings"
)

// noPactoRBACStep: no ClusterRole or ClusterRoleBinding named pacto* is
// left but a dashboard's TokenReview grant (lib.sh pacto_clusterroles,
// which least-privilege checks exactly). With Release it is lib.sh
// assert_release_gone: nothing of the release's RBAC (Role, RoleBinding,
// ClusterRole, ClusterRoleBinding) is left in any namespace, and nothing of
// those kinds is named pacto-dashboard.
//
//	noPactoRBAC: {}
//	noPactoRBAC: {release: pacto-lp1}
type noPactoRBACStep struct {
	Release string `yaml:"release,omitempty"`
}

func init() { register("noPactoRBAC", func() Typed { return &noPactoRBACStep{} }) }

func (st *noPactoRBACStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	release, err := s.Expand(st.Release)
	if err != nil {
		return err
	}
	if release != "" {
		if err := r.noneLeft(ctx, s, "release "+release+"'s RBAC is gone", "get", "role,rolebinding,clusterrole,clusterrolebinding", "-A", "-l", "app.kubernetes.io/instance="+release, "-o", "name"); err != nil {
			return err
		}
		for _, kind := range []string{"role", "rolebinding", "clusterrole", "clusterrolebinding"} {
			if err := r.noneLeft(ctx, s, "no "+kind+" named pacto-dashboard is left", "get", kind, "-A", "--field-selector", "metadata.name=pacto-dashboard", "-o", "name"); err != nil {
				return err
			}
		}
	}
	res := r.kubectl(ctx, s, "", "", "get", "clusterrole,clusterrolebinding", "-o", "name")
	if !res.ok() {
		return fail("kubectl lists the ClusterRoles and bindings", res.combined())
	}
	var left []string
	for _, l := range lines(res.Stdout) {
		if strings.Contains(l, "/pacto") && !strings.HasSuffix(l, "-dashboard-tokenreview") {
			left = append(left, l)
		}
	}
	if len(left) > 0 {
		return fail("no ClusterRole or binding named pacto* is left but a dashboard's TokenReview grant", strings.Join(left, " "))
	}
	if release != "" {
		r.printf("  PASS: release %s left no Role, RoleBinding, ClusterRole or ClusterRoleBinding\n", release)
	}
	return nil
}

// noneLeft runs kubectl args and holds when it lists nothing.
func (r *Runner) noneLeft(ctx context.Context, s *scope, what string, args ...string) error {
	res := r.kubectl(ctx, s, "", "", args...)
	if !res.ok() || strings.TrimSpace(res.Stdout) != "" {
		return fail("%s", res.combined(), what)
	}
	return nil
}
