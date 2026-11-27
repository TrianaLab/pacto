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
	"internal/cli/mcp_declare.go":    "removed by 510-S10: pacto_declare, replaced by pacto_block_plan and pacto_block_publish",
	"internal/cli/mcp_declare_pr.go": "removed by 510-S10: pacto_declare with a pull request",
	"internal/cli/mcp_accept.go":     "removed by 510-S10: pacto_accept, replaced by pacto_block_publish",
	"internal/cli/mcp_create_service.go": "removed by 510-S10: pacto_create_service, replaced by pacto_block_plan " +
		"with a golden-path start",
	"internal/cli/root.go":    "removed by 510-S10: pacto declare and pacto accept, replaced by pacto block (coherence 11.8)",
	"internal/cli/declare.go": "removed by 510-S10: pacto declare, replaced by pacto block (coherence 11.8)",
	"internal/cli/dashboard_declare.go": "removed by 510-S10 as a direct caller: the released declare routes " +
		"stay and call the kernel",
	"internal/cli/dashboard_accept.go": "removed by 510-S10 as a direct caller: the released accept routes " +
		"stay and call the kernel",
	"internal/cli/dashboard_create_service.go": "removed by 510-S10: the create-service routes, replaced by " +
		"/api/block/plan and /api/block/publish",
}

// blockFile says rel is the kernel or one of its planners.
func blockFile(rel string) bool {
	return strings.HasPrefix(rel, "pkg/block/") || strings.HasPrefix(rel, "internal/app/block")
}

// TestEveryWritePathGoesThroughBlock: no block write leaves Pacto but
// through the kernel. The write calls live only in pkg/block and the
// planners (internal/app/block*.go), and outside internal/app only the
// listed surfaces still call the engine entry points the planners wrap;
// an entry that no longer applies fails too.
func TestEveryWritePathGoesThroughBlock(t *testing.T) {
	fset, files := refusalFiles(t)
	seen := map[string]bool{}
	for _, f := range files {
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
