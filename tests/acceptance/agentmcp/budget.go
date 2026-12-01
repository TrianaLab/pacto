package agentmcp

import (
	"encoding/json"
	"fmt"
	"os"
)

// Budgets are the answer-size caps of the MCP reads, read from the committed
// budget table (pkg/fleet/budgets.json), never restated here.
type Budgets struct {
	reads         map[string]int // tool -> bytes, 0 for a row with no bytes of its own
	answer, whole int            // the table's defaults: answerBytes, fullAnswerBytes
}

// LoadBudgets reads the budget table at path, keeping its MCP rows.
func LoadBudgets(path string) (Budgets, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Budgets{}, err
	}
	var t struct {
		Defaults struct {
			AnswerBytes     int `json:"answerBytes"`
			FullAnswerBytes int `json:"fullAnswerBytes"`
		} `json:"defaults"`
		Reads []struct {
			Surface string `json:"surface"`
			Read    string `json:"read"`
			Bytes   int    `json:"bytes"`
		} `json:"reads"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return Budgets{}, fmt.Errorf("%s: %w", path, err)
	}
	b := Budgets{reads: map[string]int{}, answer: t.Defaults.AnswerBytes, whole: t.Defaults.FullAnswerBytes}
	for _, r := range t.Reads {
		if r.Surface == "mcp" {
			b.reads[r.Read] = r.Bytes
		}
	}
	return b, nil
}

// capFor is tool's cap: with detail full the table's full-answer default, else
// its row's bytes (the answer default for a row with none). A tool the table
// lists as no read has no cap (0): write tools are measured, never capped.
func (b Budgets) capFor(tool string, full bool) int {
	bytes, ok := b.reads[tool]
	switch {
	case !ok:
		return 0
	case full:
		return b.whole
	case bytes == 0:
		return b.answer
	}
	return bytes
}

// Call is one tool call as the harness recorded it: the answer's size, its
// cap (0 when uncapped) and whether it went over. Unbudgeted marks a tool
// the server annotates read-only that the budget table has no row for.
type Call struct {
	Tool       string `json:"tool"`
	Bytes      int    `json:"bytes"`
	Budget     int    `json:"budget"`
	Over       bool   `json:"over"`
	Unbudgeted bool   `json:"unbudgeted,omitempty"`
}
