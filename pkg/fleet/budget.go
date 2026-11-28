package fleet

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"sync"
)

// budgetsJSON is the one committed size and time budget table: tests, docs,
// the CLI and MCP read it, and dashboard rows join it.
//
//go:embed budgets.json
var budgetsJSON []byte

// BudgetDefaults are the answer and page sizes every read starts from.
type BudgetDefaults struct {
	AnswerBytes         int    `json:"answerBytes"`
	FullAnswerBytes     int    `json:"fullAnswerBytes"`
	AnswerBytesMeasures string `json:"answerBytesMeasures"`
	PageSize            int    `json:"pageSize"`
	MaxPageSize         int    `json:"maxPageSize"`
}

// Budget is one read's budget on one surface (mcp, cli or http): the answer
// bytes and the time at 3000 and at 10000 services, and why the row reads as
// it does when it departs from the defaults.
type Budget struct {
	Surface string `json:"surface"`
	Read    string `json:"read"`
	Bytes   int    `json:"bytes"`
	MS3000  int    `json:"ms3000"`
	MS10000 int    `json:"ms10000"`
	Note    string `json:"note,omitempty"`
}

// BudgetTable is the parsed budgets.json.
type BudgetTable struct {
	Defaults BudgetDefaults `json:"defaults"`
	Reads    []Budget       `json:"reads"`
}

// parseBudgets reads a budget table, refusing unknown fields.
func parseBudgets(b []byte) (BudgetTable, error) {
	var t BudgetTable
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	err := dec.Decode(&t)
	return t, err
}

// loadBudgets is the embedded table; it panics on a parse error, which only
// an edit to budgets.json can cause and every test run catches.
func loadBudgets() BudgetTable {
	t, err := parseBudgets(budgetsJSON)
	if err != nil {
		panic("fleet: budgets.json: " + err.Error())
	}
	return t
}

var budgets = sync.OnceValue(loadBudgets)

// Budgets is the embedded budget table, parsed once.
func Budgets() BudgetTable { return budgets() }
