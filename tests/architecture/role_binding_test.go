package architecture

import (
	"go/ast"
	"go/token"
	"maps"
	"slices"
	"strings"
	"testing"
)

// bindingMakers are the files that build a RoleBinding or a
// ClusterRoleBinding, each with the one role it binds. None binds an
// elevated role: break-glass (511-S9) is the only elevation, and its
// operation handler joins this list with its fixed roles when it lands.
var bindingMakers = map[string]string{
	"integrations/kubernetes/internal/nodeagent/apply.go": "the node agent's own Role pacto-node-agent, in its namespace",
	"integrations/kubernetes/internal/dashboard/apply.go": "the pacto-dashboard ClusterRole the chart renders, read-only",
	"pkg/delivery/environments.go":                        "the chart's <fullname>-deployer ClusterRole, namespaced workload kinds only, in one namespace",
}

// TestOnlyTheBreakGlassHandlerBindsElevatedRoles: no code outside
// bindingMakers builds a role binding: a typed or apply-configuration
// RoleBinding or ClusterRoleBinding with a roleRef, or an unstructured
// object of either kind. A new one is an elevation path until it is
// listed with the role it binds (sec-c A9).
func TestOnlyTheBreakGlassHandlerBindsElevatedRoles(t *testing.T) {
	_, files := refusalFiles(t)
	seen := map[string]bool{}
	for _, f := range files {
		ast.Inspect(f.file, func(n ast.Node) bool {
			if makesBinding(n) {
				seen[f.rel] = true
				if bindingMakers[f.rel] == "" {
					t.Errorf("%s builds a role binding: only the listed files bind a role, and only break-glass binds an elevated one", f.rel)
				}
			}
			return true
		})
	}
	for _, rel := range slices.Sorted(maps.Keys(bindingMakers)) {
		if !seen[rel] {
			t.Errorf("%s builds no role binding any more: drop it from bindingMakers", rel)
		}
	}
}

// makesBinding says n builds a role binding.
func makesBinding(n ast.Node) bool {
	binding := func(name string) bool { return name == "RoleBinding" || name == "ClusterRoleBinding" }
	switch x := n.(type) {
	case *ast.CallExpr: // rbacv1ac.RoleBinding(name, ns)
		sel, ok := x.Fun.(*ast.SelectorExpr)
		pkg, isIdent := selX(sel)
		return ok && isIdent && strings.HasSuffix(pkg, "ac") && binding(sel.Sel.Name)
	case *ast.CompositeLit: // rbacv1.RoleBinding{RoleRef: ...}
		sel, ok := x.Type.(*ast.SelectorExpr)
		if !ok || !binding(sel.Sel.Name) {
			return false
		}
		return slices.ContainsFunc(x.Elts, func(e ast.Expr) bool {
			kv, ok := e.(*ast.KeyValueExpr)
			id, isIdent := kv.Key.(*ast.Ident)
			return ok && isIdent && id.Name == "RoleRef"
		})
	case *ast.KeyValueExpr: // "kind": "RoleBinding"
		k, kok := x.Key.(*ast.BasicLit)
		v, vok := x.Value.(*ast.BasicLit)
		return kok && vok && k.Kind == token.STRING && v.Kind == token.STRING && k.Value == `"kind"` && binding(strings.Trim(v.Value, `"`))
	}
	return false
}

// selX is the package name a selector is on, when it is an identifier.
func selX(sel *ast.SelectorExpr) (string, bool) {
	if sel == nil {
		return "", false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", false
	}
	return id.Name, true
}
