package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// bundleWrites are the functions of this package that write a bundle
// version (pack one with oci.BundleImage, push one through publish.Apply,
// publish.ApplyDraft or the bundle store, or sign files over another
// version through pushSignedBundle), each with how it keeps the one base
// rule: no declaration or cluster fact of another version reaches the
// pushed bundle, and a version an edit starts from is editBase's.
var bundleWrites = map[string]string{
	"pushSignedBundle":   "the gate: ownDeclaration drops every declaration its caller's plan did not write for the person declared",
	"pushVersionOrDraft": "through pushSignedBundle, its files planned over editBase (or a checkout the person holds)",
	"pushDraftBundle":    "through pushSignedBundle with no declared person",
	"rewriteRefs":        "through pushSignedBundle with no declared person: a catalog's (so a starter import's) vendor declaration never becomes the importer's",
	"publishDeclared":    "the declare flow writes the declaration this publish planned, for the person who logs in (redeclare(declaredBy))",
	"writeDraft":         "the declare flow's draft: the asker is whoever signs, and a draft is never accepted",
	"applyBundle":        "pacto publish of the caller's own folder: no other version is read",
	"Push":               "pacto push of the caller's own folder: no other version is read",
	"pushContribution":   "a contribution: loadContribution refuses any record that carries a declaration",
}

// baseReaders are the functions that read a repository's newest published
// version (newestPublished, newestFinal), each with why that version is no
// base an edit pushes over: only editBase hands a base to an edit.
var baseReaders = map[string]string{
	"editBase":          "the one base: the newest accepted version, the newest published only when none is",
	"newestAccepted":    "pages through the final versions, keeping the newest the installation accepts",
	"newestPublished":   "the reader itself",
	"revisionDraftWith": "the newest version only raises the new one above it; the base is editBase's",
	"checkoutDraft":     "the newest version only raises the checkout's above it",
	"pinImplements":     "reads the interface an adapter implements; pushes nothing",
	"subjects":          "impact: reads the newest version a consumer accepts; pushes nothing",
	"AcceptPlan":        "an acceptance attaches to the newest version; it pushes no bundle",
}

// TestEveryBundlePushGoesThroughTheOneBase (catalog-rewrite-keeps-planted-declaration):
// every write of a bundle version in this package is one bundleWrites
// lists, pushSignedBundle drops foreign declarations before it packs a
// byte, and only the baseReaders read a newest published version. A new
// write path, or a new edit that takes the newest published tag as its
// base, fails here until it goes through pushSignedBundle and editBase.
func TestEveryBundlePushGoesThroughTheOneBase(t *testing.T) {
	writes, reads := map[string]bool{}, map[string]bool{}
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Push" && callee(&ast.CallExpr{Fun: sel}) == "BundleStore.Push" {
					writes[fn.Name.Name] = true // also a method value: push := s.BundleStore.Push
				}
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch callee(call) {
				case "oci.BundleImage", "publish.Apply", "publish.ApplyDraft", "pushSignedBundle":
					writes[fn.Name.Name] = true
				case "newestPublished", "newestFinal":
					reads[fn.Name.Name] = true
				}
				return true
			})
			if fn.Name.Name == "pushSignedBundle" && !firstStatementCalls(fn, "ownDeclaration") {
				t.Errorf("pushSignedBundle must apply ownDeclaration before it packs the bundle")
			}
		}
	}
	for name := range writes {
		if bundleWrites[name] == "" && name != "pushSignedBundle" {
			t.Errorf("%s writes a bundle version outside the one base rule: push through pushSignedBundle over editBase's files, or list it in bundleWrites with why it carries no other version's declaration", name)
		}
	}
	for name := range bundleWrites {
		if !writes[name] {
			t.Errorf("bundleWrites lists %s, which writes no bundle version any more", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(reads)) {
		if baseReaders[name] == "" {
			t.Errorf("%s reads the newest published version: an edit starts from editBase, never from an unaccepted tag", name)
		}
	}
	for name := range baseReaders {
		if !reads[name] && name != "newestPublished" {
			t.Errorf("baseReaders lists %s, which reads no newest version any more", name)
		}
	}
}

// callee is how a call names its function: pkg.Func, X.Field.Method's
// last two names, or a bare identifier.
func callee(call *ast.CallExpr) string {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		switch x := f.X.(type) {
		case *ast.Ident:
			return x.Name + "." + f.Sel.Name
		case *ast.SelectorExpr:
			return x.Sel.Name + "." + f.Sel.Name
		}
	}
	return ""
}

// firstStatementCalls reports whether fn's first statement calls name.
func firstStatementCalls(fn *ast.FuncDecl, name string) bool {
	if len(fn.Body.List) == 0 {
		return false
	}
	found := false
	ast.Inspect(fn.Body.List[0], func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && callee(c) == name {
			found = true
		}
		return !found
	})
	return found
}
