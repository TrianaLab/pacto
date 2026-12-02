package mcp

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// budgetsDoc is the page that carries the budget table.
const budgetsDoc = "../../docs/mcp-reference.md"

// budgetBlock is the marked block of the budget table in a page.
var budgetBlock = regexp.MustCompile(`(?s)<!-- budgets:start -->\n.*<!-- budgets:end -->`)

// renderBudgets is the budget table as the Markdown block of the docs.
func renderBudgets(b fleet.BudgetTable) string {
	var out strings.Builder
	out.WriteString("<!-- budgets:start -->\n")
	out.WriteString("| Surface | Read | Bytes | ms at 3000 | ms at 10000 | Note |\n|---|---|---|---|---|---|\n")
	for _, r := range b.Reads {
		fmt.Fprintf(&out, "| %s | `%s` | %d | %d | %d | %s |\n", r.Surface, r.Read, r.Bytes, r.MS3000, r.MS10000, r.Note)
	}
	out.WriteString("<!-- budgets:end -->")
	return out.String()
}

// TestBudgetTableInDocs: docs/mcp-reference.md carries budgets.json as it
// is; go test ./internal/mcp -run TestBudgetTableInDocs -update rewrites it.
func TestBudgetTableInDocs(t *testing.T) {
	page, err := os.ReadFile(budgetsDoc)
	if err != nil {
		t.Fatal(err)
	}
	block := budgetBlock.Find(page)
	if block == nil {
		t.Fatalf("%s has no budgets block", budgetsDoc)
	}
	want := renderBudgets(fleet.Budgets())
	if *updateGoldens {
		if err := os.WriteFile(budgetsDoc, budgetBlock.ReplaceAll(page, []byte(want)), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if string(block) != want {
		t.Errorf("%s budget table differs from pkg/fleet/budgets.json; run go test ./internal/mcp -run TestBudgetTableInDocs -update", budgetsDoc)
	}
}

// TestEveryReadHasABudgetRow: every fleet read the widest server registers
// has an mcp row, every mcp row names a registered tool, and every row stays
// within the ceilings (300 ms at 3000 services, 1000 ms at 10000) and the
// answer cap unless its note says why.
func TestEveryReadHasABudgetRow(t *testing.T) {
	tools := listTools(t, mustNew("test", Authoring{}, composedModes(t, true)))
	rows := map[string]fleet.Budget{}
	d := fleet.Budgets().Defaults
	for _, r := range fleet.Budgets().Reads {
		rows[r.Surface+" "+r.Read] = r
		if r.Surface == "mcp" && tools[strings.Fields(r.Read)[0]] == nil { // a row may name one view of a tool: "pacto_block_list touched"
			t.Errorf("row for %s, which no server registers", r.Read)
		}
		if r.MS3000 > 300 || r.MS10000 > 1000 || r.MS3000 < 100 || (r.Bytes > d.AnswerBytes && r.Note == "") {
			t.Errorf("row %+v is past a ceiling", r)
		}
	}
	for name, tl := range tools {
		if _, budgeted := schemaProps(tl)["detail"]; budgeted && strings.HasPrefix(name, "pacto_fleet_") {
			if _, ok := rows["mcp "+name]; !ok {
				t.Errorf("%s has no mcp row in pkg/fleet/budgets.json", name)
			}
		}
	}
}
