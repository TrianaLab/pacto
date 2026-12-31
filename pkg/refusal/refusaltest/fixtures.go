// Package refusaltest reads the refusal fixtures every TestEveryNextReplays
// replays (pkg/refusal/testdata/refusal-fixtures.yaml): one row per code
// and the fill of every placeholder a next step shows.
package refusaltest

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/refusal"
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
