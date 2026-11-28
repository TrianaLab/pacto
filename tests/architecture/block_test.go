package architecture

import (
	"go/ast"
	"slices"
	"strings"
	"testing"
)

// retiredValidators are the value checks block.Check replaced: none may be
// exported again, so every surface reaches the one validator.
var retiredValidators = []string{"CheckOfferingValues", "OfferingFindings", "CheckOfferingRules"}

// TestOneValueValidator keeps one validator for every block value:
// block.Check. pkg/validation's value rules stay unexported behind one
// bridge, validation.BlockFindings, that only pkg/block calls, and none of
// the value checks it replaced is exported again.
func TestOneValueValidator(t *testing.T) {
	fset, files := refusalFiles(t)
	for _, f := range files {
		ast.Inspect(f.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n.Recv == nil && slices.Contains(retiredValidators, n.Name.Name) {
					t.Errorf("%s: %s is exported again; block.Check is the one value validator", fset.Position(n.Pos()), n.Name.Name)
				}
			case *ast.SelectorExpr:
				if x, ok := n.X.(*ast.Ident); ok && x.Name == "validation" && n.Sel.Name == "BlockFindings" && !strings.HasPrefix(f.rel, "pkg/block/") {
					t.Errorf("%s: validation.BlockFindings is the bridge only pkg/block calls; call block.Check", fset.Position(n.Pos()))
				}
			}
			return true
		})
	}
}
