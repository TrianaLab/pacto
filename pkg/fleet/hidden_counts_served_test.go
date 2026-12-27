package fleet

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// hiddenCountName: a count of what the viewer's permissions hide, as the read
// model names it (hiddenDependents, replacesHidden, hidden) or as its record
// is named (InferredHiddenCounts).
var hiddenCountName = regexp.MustCompile(`(?i)hidden`)

// optionalHiddenCounts lists every integer field of the read model's records
// in dir that counts what the viewer may not see and that encoding/json
// leaves out when it is 0. A count of hidden things is always known on a
// surface that carries it: left out at 0, a page that reads it cannot tell
// "none hidden" from a surface that never counted (r.hiddenDependencies ?? 0).
// A count only some surfaces compute is a pointer (*int): set, 0 included,
// where it is counted and absent where it is not, so absence says "not
// counted" and never reads as none.
func optionalHiddenCounts(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var bad []string
	fs := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fs, f, nil, 0)
		if err != nil {
			t.Fatal(err)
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
				if !ok || id.Name != "int" || fld.Tag == nil {
					continue
				}
				tag, _ := strconv.Unquote(fld.Tag.Value)
				name, opts, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
				if (hiddenCountName.MatchString(name) || strings.Contains(ts.Name.Name, "Hidden")) && strings.Contains(opts, "omitempty") {
					bad = append(bad, fs.Position(fld.Pos()).String()+" "+ts.Name.Name+"."+name)
				}
			}
			return true
		})
	}
	return bad
}

// TestHiddenCountsAlwaysServed (RC10 debt 2): every count of what the
// viewer's permissions hide is served on every surface of the read model, 0
// included, so the generated client types it as a number and no page reads an
// absent count as 0. FLEET_SRC points it at another checkout's pkg/fleet (the
// pre-fix tree), where it fails.
func TestHiddenCountsAlwaysServed(t *testing.T) {
	dir := cmp.Or(os.Getenv("FLEET_SRC"), ".")
	if bad := optionalHiddenCounts(t, dir); len(bad) > 0 {
		t.Errorf("counts of hidden things the read model leaves out at 0 (drop omitempty):\n%s", strings.Join(bad, "\n"))
	}
}
