package architecture

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// kindBaseline is one entry of testdata/kind_baseline.yaml.
type kindBaseline struct {
	Conformance map[string]string `yaml:"conformance"`
	Parity      string            `yaml:"parity"`
	E2E         string            `yaml:"e2e"`
	Pending     string            `yaml:"pending"`
}

// baselineLayers are the layers every kind answers for, in order.
var baselineLayers = []string{"check", "plan", "publish", "admission", "after_apply"}

// baselineGaps are the baseline fields s leaves unset with no recorded
// reason in s.NA, sorted. InUseCode answers to the InUse reason: a kind
// with no in-use rule has no in-use code.
func baselineGaps(s block.KindSpec) []string {
	var gaps []string
	for _, f := range []struct {
		name, na string
		set      bool
	}{
		{"SchemaSource", "SchemaSource", s.SchemaSource != ""}, {"Schema", "Schema", s.Schema != nil},
		{"Bindings", "Bindings", s.Bindings != nil}, {"Suite", "Suite", len(s.Suite) > 0},
		{"InUse", "InUse", s.InUse != nil}, {"InUseCode", "InUse", s.InUseCode != ""},
		{"Writes", "Writes", len(s.Writes) > 0}, {"RBAC", "RBAC", s.RBAC != nil},
		{"Person", "Person", s.Person != nil}, {"AuditPredicate", "AuditPredicate", s.AuditPredicate != ""},
	} {
		if !f.set && s.NA[f.na] == "" {
			gaps = append(gaps, f.name)
		}
	}
	return gaps
}

func kindBaselines(t *testing.T) map[string]kindBaseline {
	t.Helper()
	var doc struct {
		Kinds map[string]kindBaseline `yaml:"kinds"`
	}
	if err := yaml.Unmarshal([]byte(readRepoFile(t, "tests", "architecture", "testdata", "kind_baseline.yaml")), &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Kinds
}

// conformanceTable is pkg/block/testdata/conformance.yaml by row name: the
// layer columns it answers (its kinds list is no column).
func conformanceTable(t *testing.T) map[string]map[string]string {
	t.Helper()
	var doc struct {
		Rows []map[string]any `yaml:"rows"`
	}
	if err := yaml.Unmarshal([]byte(readRepoFile(t, "pkg", "block", "testdata", "conformance.yaml")), &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]string{}
	for _, r := range doc.Rows {
		cells := map[string]string{}
		for k, v := range r {
			if s, ok := v.(string); ok { // kinds is a list, never a layer cell
				cells[k] = s
			}
		}
		out[cells["name"]] = cells
	}
	return out
}

// TestBaselineGapsNamesTheMissingField: a row with a nil field and no
// recorded reason is a gap; the reason closes it.
func TestBaselineGapsNamesTheMissingField(t *testing.T) {
	full := block.KindSpec{Kind: "fixture", SchemaSource: block.SchemaContract, Suite: []block.SuiteCheck{{}}, InUseCode: refusal.BlockInUse,
		Writes: []block.GVK{{Kind: "ConfigMap"}}, AuditPredicate: "p",
		NA: map[string]string{"Bindings": "no parameters", "InUse": "fixture", "RBAC": "grants nothing", "Person": "fixture"}}
	if got := baselineGaps(full); !slices.Equal(got, []string{"Schema"}) {
		t.Fatalf("gaps %v, want [Schema]", got)
	}
	full.NA["Schema"] = "fixture"
	if got := baselineGaps(full); got != nil {
		t.Fatalf("gaps %v", got)
	}
}

// TestEveryKindMeetsTheBaseline (KB-S7-1, 27i): every row of block.Kinds()
// has every baseline field or a reason it does not apply, a conformance
// cell per layer, a parity row and a kind-e2e cell; a pending row is
// logged with the story that fills it.
func TestEveryKindMeetsTheBaseline(t *testing.T) {
	baselines, table := kindBaselines(t), conformanceTable(t)
	parity := readRepoFile(t, "internal", "cli", "surface_parity_test.go")
	kinds := block.Kinds()
	for _, s := range kinds {
		b, ok := baselines[string(s.Kind)]
		switch {
		case !ok:
			t.Errorf("%s: no entry in testdata/kind_baseline.yaml", s.Kind)
			continue
		case s.Pending != "" || b.Pending != "":
			if s.Pending != b.Pending {
				t.Errorf("%s: pending %q in Kinds(), %q in kind_baseline.yaml", s.Kind, s.Pending, b.Pending)
			}
			t.Logf("%s: pending %s", s.Kind, s.Pending)
			continue
		}
		if gaps := baselineGaps(s); len(gaps) > 0 {
			t.Errorf("%s: %v unset with no reason in NA", s.Kind, gaps)
		}
		for _, layer := range baselineLayers {
			if err := conformanceCell(table, layer, b.Conformance[layer]); err != "" {
				t.Errorf("%s %s: %s", s.Kind, layer, err)
			}
		}
		if b.Parity == "" || !strings.Contains(parity, `{"`+b.Parity+`"`) {
			t.Errorf("%s: parity %q is no row of internal/cli/surface_parity_test.go", s.Kind, b.Parity)
		}
		if _, err := os.Stat(filepath.Join(repoRoot(t), "tests", "acceptance", "kind", b.E2E)); !strings.HasPrefix(b.E2E, "pending: ") && (b.E2E == "" || err != nil) {
			t.Errorf("%s: e2e %q is no kind script and no pending story", s.Kind, b.E2E)
		}
	}
	if len(baselines) != len(kinds) {
		t.Errorf("kind_baseline.yaml has %d entries for %d kinds", len(baselines), len(kinds))
	}
}

// conformanceCell is why cell does not answer layer: "" when it is an n/a
// with its reason or a conformance row whose column for the layer (when
// the table has one) names a code.
func conformanceCell(table map[string]map[string]string, layer, cell string) string {
	if reason, na := strings.CutPrefix(cell, "n/a: "); na {
		if reason == "" {
			return "n/a names no reason"
		}
		return ""
	}
	row, ok := table[cell]
	switch {
	case !ok:
		return "no conformance row " + `"` + cell + `"`
	case row[layer] == "n/a":
		return "conformance row " + `"` + cell + `" answers n/a at this layer`
	}
	return ""
}

// TestConformanceCellReasons: an n/a needs its reason and a named row must
// answer the layer.
func TestConformanceCellReasons(t *testing.T) {
	table := map[string]map[string]string{"r": {"check": "n/a", "plan": "ParameterOutOfRange"}}
	for cell, want := range map[string]bool{"n/a: why": true, "n/a: ": false, "r": false, "missing": false} {
		if got := conformanceCell(table, "check", cell) == ""; got != want {
			t.Errorf("%q: ok %v, want %v", cell, got, want)
		}
	}
	if conformanceCell(table, "plan", "r") != "" || conformanceCell(table, "publish", "r") != "" {
		t.Error("a row that answers the layer, or has no column for it, is a cell")
	}
}

// TestNoKindIsPending fails the wave's final gate (PACTO_WAVE_FINAL=1) on
// any row a story has not filled yet.
func TestNoKindIsPending(t *testing.T) {
	var pending []string
	for _, s := range block.Kinds() {
		if s.Pending != "" {
			pending = append(pending, string(s.Kind)+" ("+s.Pending+")")
		}
	}
	if os.Getenv("PACTO_WAVE_FINAL") != "1" {
		t.Skip("pending until the wave's final gate: " + strings.Join(pending, ", "))
	}
	if len(pending) > 0 {
		t.Errorf("kinds still pending: %s", strings.Join(pending, ", "))
	}
}

// TestEveryKindHasOneInUseCode (KB-S7-8): every row names one catalogued
// in-use code, or records why nothing uses a block of its kind.
func TestEveryKindHasOneInUseCode(t *testing.T) {
	for _, s := range block.Kinds() {
		_, catalogued := refusal.Parse(string(s.InUseCode))
		if !catalogued && (s.InUseCode != "" || s.NA["InUse"] == "") {
			t.Errorf("%s: in-use code %q, NA %q", s.Kind, s.InUseCode, s.NA["InUse"])
		}
	}
}

// TestMigrationNamesTheManagedByWindow (KB-S7-7, sec-c S-17): the upgrade
// guide names every legacy managed-by value the readers still match, the
// core major that drops it and the Event the relabel records, so an operator
// reads the window before upgrading.
func TestMigrationNamesTheManagedByWindow(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "MIGRATION.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(data), "### The managed-by label")
	section, _, _ = strings.Cut(section, "\n#")
	for _, want := range append(slices.Clone(block.LegacyManagedBy), block.ManagedBy, "core 6", "PactoRelabeled") {
		if !strings.Contains(section, want) {
			t.Errorf("MIGRATION.md's managed-by section does not name %q", want)
		}
	}
}
