package block

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// conformanceRow is one row of testdata/conformance.yaml.
type conformanceRow struct {
	Name       string `yaml:"name"`
	Kinds      []Kind `yaml:"kinds"`
	Fixture    string `yaml:"fixture"`
	Input      string `yaml:"input"`
	Form       string `yaml:"form"`
	MCP        string `yaml:"mcp"`
	Check      string `yaml:"check"`
	Plan       string `yaml:"plan"`
	Publish    string `yaml:"publish"`
	Admission  string `yaml:"admission"`
	AfterApply string `yaml:"after_apply"`
	Kind       string `yaml:"kind"`
}

// columns are the row's layer cells; publish is a column only the rows
// of a publish-time rule carry.
func (r conformanceRow) columns() []string {
	cols := []string{r.Form, r.MCP, r.Check, r.Plan, r.Admission, r.AfterApply, r.Kind}
	if r.Publish != "" {
		cols = append(cols, r.Publish)
	}
	return cols
}

func conformanceRows(t *testing.T) []conformanceRow {
	t.Helper()
	raw, err := os.ReadFile("testdata/conformance.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []conformanceRow `yaml:"rows"`
	}
	if err := contract.DecodeYAML(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Rows
}

// TestConformanceRowsAreComplete: every row names its input, the
// registered kinds it is about and every layer, each with a catalog code,
// n/a or the story its emitter waits for (pending: <story>), and a row the
// check layer sees has a fixture.
func TestConformanceRowsAreComplete(t *testing.T) {
	for _, r := range conformanceRows(t) {
		if r.Name == "" || r.Input == "" || len(r.Kinds) == 0 || r.Check != "n/a" && r.Fixture == "" {
			t.Errorf("row %+v", r)
		}
		for _, k := range r.Kinds {
			if !slices.ContainsFunc(Kinds(), func(s KindSpec) bool { return s.Kind == k }) {
				t.Errorf("%s: %q is no registered kind", r.Name, k)
			}
		}
		for _, c := range r.columns() {
			if _, ok := refusal.Parse(c); !ok && c != "n/a" && !strings.HasPrefix(c, "pending: ") {
				t.Errorf("%s: %q is neither a catalog code, n/a nor pending: <story>", r.Name, c)
			}
		}
	}
}

// TestEveryParameterCodeHasAConformanceRow: every catalog code of family
// parameters is answered by some layer of some row.
func TestEveryParameterCodeHasAConformanceRow(t *testing.T) {
	rows := conformanceRows(t)
	for _, e := range refusal.Catalog() {
		if e.Family != refusal.FamilyParameters {
			continue
		}
		if !slices.ContainsFunc(rows, func(r conformanceRow) bool { return slices.Contains(r.columns(), string(e.Code)) }) {
			t.Errorf("%s has no conformance row", e.Code)
		}
	}
}
