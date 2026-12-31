// Package refusaltest reads the refusal fixtures every TestEveryNextReplays
// replays (pkg/refusal/testdata/refusal-fixtures.yaml): one row per code
// and the fill of every placeholder a next step shows.
package refusaltest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// Row is one code's fixture.
type Row struct {
	Code refusal.Code `yaml:"code"`
}

// Fixtures are the rows by code and the placeholder fill.
type Fixtures struct {
	Rows     map[refusal.Code]Row
	Fills    map[string]string
	unfilled map[string]bool
}

// Load reads the fixtures and fails t on a catalog code with no row, a row
// no code has or a code with two rows.
func Load(t *testing.T) *Fixtures {
	t.Helper()
	f, err := read()
	if err != nil {
		t.Fatal(err)
	}
	out := &Fixtures{Rows: map[refusal.Code]Row{}, Fills: f.Fill, unfilled: map[string]bool{}}
	for _, r := range f.Codes {
		if _, dup := out.Rows[r.Code]; dup {
			t.Errorf("refusal-fixtures.yaml: %s has two rows", r.Code)
		}
		if _, ok := refusal.Lookup(r.Code); !ok {
			t.Errorf("refusal-fixtures.yaml: %s is no catalog code", r.Code)
		}
		out.Rows[r.Code] = r
	}
	for _, e := range refusal.Catalog() {
		if _, ok := out.Rows[e.Code]; !ok {
			t.Errorf("refusal-fixtures.yaml: %s has no row", e.Code)
		}
	}
	return out
}

type file struct {
	Fill  map[string]string `yaml:"fill"`
	Codes []Row             `yaml:"codes"`
}

// read is the fixture file, read once.
var read = sync.OnceValues(func() (file, error) {
	var f file
	_, self, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(self), "..", "testdata", "refusal-fixtures.yaml"))
	if err == nil {
		err = yaml.Unmarshal(raw, &f)
	}
	return f, err
})

// FillOf is the fill of the placeholder <name>, "" when the fixtures
// hold none or do not read: the fill of a next step a test replays.
func FillOf(name string) string {
	f, _ := read()
	return f.Fill[name]
}

// Fill is the fill of the placeholder <name>, "" (and recorded, see
// Unfilled) when the fixtures hold none.
func (f *Fixtures) Fill(name string) string {
	v, ok := f.Fills[name]
	if !ok {
		f.unfilled[name] = true
	}
	return v
}

// Unfilled fails t for every placeholder Fill was asked for and holds no
// fill of.
func (f *Fixtures) Unfilled(t *testing.T) {
	t.Helper()
	for name := range f.unfilled {
		t.Errorf("refusal-fixtures.yaml: no fill for the placeholder <%s>", name)
	}
}

// placeholder is one placeholder a call or a command shows: <name>.
var placeholder = regexp.MustCompile(`<[^<>]+>`)

// FillText is text with every placeholder <name> replaced by fill(name),
// kept as it is where fill answers "": the one fill of a next step's
// placeholders, a call's (FillCall) and a command's.
func FillText(text string, fill func(name string) string) string {
	return placeholder.ReplaceAllStringFunc(text, func(p string) string {
		if v := fill(p[1 : len(p)-1]); v != "" {
			return v
		}
		return p
	})
}

// FillCall is c with every placeholder in its arguments, at any depth,
// filled (FillText): a value that is one whole placeholder takes the
// fill as JSON when it reads as one (2, true), a string otherwise.
func FillCall(c tasks.Call, fill func(name string) string) tasks.Call {
	var walk func(v any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			out := make(map[string]any, len(x))
			for k, e := range x {
				out[k] = walk(e)
			}
			return out
		case []any:
			out := make([]any, len(x))
			for i, e := range x {
				out[i] = walk(e)
			}
			return out
		case string:
			filled := FillText(x, fill)
			var j any
			if placeholder.FindString(x) == x && filled != x && json.Unmarshal([]byte(filled), &j) == nil {
				return j
			}
			return filled
		}
		return v
	}
	if c.Args != nil {
		c.Args, _ = walk(c.Args).(map[string]any)
	}
	return c
}
