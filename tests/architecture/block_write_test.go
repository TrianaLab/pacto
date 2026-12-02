package architecture

import (
	"go/ast"
	"slices"
	"strings"
	"testing"
)

// blockWrites are the calls that write a block: a bundle and its drafts
// (publish.Apply, publish.ApplyDraft) and an acceptance and its drafts
// (delivery.SignAcceptance, delivery.SignAcceptanceDraft).
var blockWrites = map[string][]string{"publish": {"Apply", "ApplyDraft"}, "delivery": {"SignAcceptance", "SignAcceptanceDraft"}}

// legacyWrites are the engine entry points of internal/app a surface
// called before the kernel, to plan and write a declaration or an
// acceptance.
var legacyWrites = []string{"Declare", "PlanDeclare", "Accept", "AcceptPlan"}

// legacyWriteCallers are the surfaces that still call those entry points
// directly, each with why it may until the story named removes it.
var legacyWriteCallers = map[string]string{
	"internal/cli/dashboard_declare.go": "the dashboard Declare panel's routes; they leave this list when the " +
		"panel plans and publishes through /api/block/plan and /api/block/publish (#600)",
	"internal/cli/dashboard_accept.go": "the dashboard Accept panel's routes; they leave this list when the " +
		"panel plans and publishes through /api/block/plan and /api/block/publish (#600)",
	"internal/cli/dashboard_create_service.go": "the dashboard Create service panel's routes; they leave this " +
		"list when the panel plans and publishes through /api/block/plan and /api/block/publish (#600)",
}

// blockFile says rel is the kernel or one of its planners.
func blockFile(rel string) bool {
	return strings.HasPrefix(rel, "pkg/block/") || strings.HasPrefix(rel, "internal/app/block")
}

// signerFree are the surfaces that hand every block write to the kernel
// and so sign nothing themselves: the MCP tools and the dashboard routes.
var signerFree = []string{"internal/mcp/", "pkg/dashboard/"}

// TestEveryWritePathGoesThroughBlock: no block write leaves Pacto but
// through the kernel. The write calls live only in pkg/block and the
// planners (internal/app/block*.go), the MCP tools and the dashboard
// routes import no signer, and outside internal/app only the listed
// surfaces still call the engine entry points the planners wrap; an entry
// that no longer applies fails too.
func TestEveryWritePathGoesThroughBlock(t *testing.T) {
	fset, files := refusalFiles(t)
	seen := map[string]bool{}
	for _, f := range files {
		for _, imp := range f.file.Imports {
			if strings.HasSuffix(strings.Trim(imp.Path.Value, `"`), "/pkg/signing") && slices.ContainsFunc(signerFree, func(p string) bool { return strings.HasPrefix(f.rel, p) }) {
				t.Errorf("%s: imports pkg/signing: a block tool or route signs nothing itself, the kernel's planners do", fset.Position(imp.Pos()))
			}
		}
		ast.Inspect(f.file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, isIdent := sel.X.(*ast.Ident); isIdent && slices.Contains(blockWrites[x.Name], sel.Sel.Name) && !blockFile(f.rel) {
				t.Errorf("%s: %s.%s writes a block outside the kernel: move the write into internal/app/block*.go behind a planner", fset.Position(n.Pos()), x.Name, sel.Sel.Name)
			}
			if slices.Contains(legacyWrites, sel.Sel.Name) && legacyCaller(sel) && !strings.HasPrefix(f.rel, "internal/app/") {
				seen[f.rel] = true
				if legacyWriteCallers[f.rel] == "" {
					t.Errorf("%s: %s plans or writes a block around the kernel: call app.Service.BlockKernel", fset.Position(n.Pos()), sel.Sel.Name)
				}
			}
			return true
		})
	}
	for rel := range legacyWriteCallers {
		if !seen[rel] {
			t.Errorf("%s no longer calls the engine entry points: drop it from legacyWriteCallers", rel)
		}
	}
}

// legacyCaller says sel reaches an app.Service method: a method expression
// on (*app.Service), or a call on a value named svc (svc, m.svc, d.svc).
func legacyCaller(sel *ast.SelectorExpr) bool {
	switch x := sel.X.(type) {
	case *ast.ParenExpr:
		star, ok := x.X.(*ast.StarExpr)
		return ok && typeName(star.X) == "Service"
	case *ast.Ident:
		return x.Name == "svc"
	case *ast.SelectorExpr:
		return x.Sel.Name == "svc"
	}
	return false
}
