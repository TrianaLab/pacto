package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// hidesWords: a field that says it counts what the viewer may not see, in its name, its record's name, its doc tag or its
// own line's comment (a doc comment above a field often speaks of its neighbours too): hiddenDependents,
// InferredHiddenCounts, "consumers this viewer may not see", "Stages the caller cannot read". The role, however the count
// is named (an unread*, an other*) or typed (int64, uint).
var hidesWords = regexp.MustCompile(`(?i)hidden|may not (see|read|list)|cannot (see|read|list)|permissions? hides?\b`)

var intKinds = map[string]bool{"int": true, "int8": true, "int16": true, "int32": true, "int64": true, "uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true}

// TestHiddenCountsAlwaysServed (RC10 debt 2): every count of what the viewer's permissions hide, in every record any
// package serves (every Go file of the repository, both modules), is on the wire on every surface that carries it, 0
// included: left out at 0, a page that reads it cannot tell "none hidden" from a surface that never counted
// (r.hiddenDependencies ?? 0). A count only some surfaces compute is a pointer (*int): set, 0 included, where it is
// counted and absent where it is not, so absence says "not counted" and never reads as none. An integer count with
// omitempty fails here.
func TestHiddenCountsAlwaysServed(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	var bad []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// node_modules and testdata hold no Go the go tool builds; .git none at all
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "testdata" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, p, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				return true
			}
			for _, fld := range st.Fields.List {
				id, ok := fld.Type.(*ast.Ident)
				if !ok || !intKinds[id.Name] || fld.Tag == nil {
					continue // a pointer is the count absent where nothing counted it
				}
				tag, _ := strconv.Unquote(fld.Tag.Value)
				name, opts, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
				if !strings.Contains(opts, "omitempty") {
					continue
				}
				said := name + " " + ts.Name.Name + " " + reflect.StructTag(tag).Get("doc") + " " + fld.Comment.Text()
				if hidesWords.MatchString(said) {
					rel, _ := filepath.Rel(root, p)
					bad = append(bad, rel+":"+strconv.Itoa(fset.Position(fld.Pos()).Line)+" "+ts.Name.Name+"."+name)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(bad) > 0 {
		t.Errorf("counts of hidden things left out at 0 (drop omitempty, or make the count a pointer where only some surfaces count it):\n%s", strings.Join(bad, "\n"))
	}
}
