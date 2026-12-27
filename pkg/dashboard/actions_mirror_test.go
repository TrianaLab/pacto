package dashboard

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
)

// actionsFile is the dashboard's copy of the Audit log's one vocabulary of
// actions (auditlog.Actions): what a row reads an action as, what an
// operation of it is called and the kinds of record it makes. The client
// reads them from here (data/actions.ts), never from a table of its own
// (actions.arch.test.ts).
const actionsFile = "frontend/src/lib/generated/actions.json"

// served is one action as the dashboard reads it.
type served struct {
	Words string   `json:"words"`
	Noun  string   `json:"noun,omitempty"`
	Ask   string   `json:"ask,omitempty"`
	Is    []string `json:"is,omitempty"`
}

// TestActionsMirror fails when the Audit log's actions change and the
// dashboard's copy does not; UPDATE_ACTIONS=1 writes the copy again.
func TestActionsMirror(t *testing.T) {
	m := map[string]served{}
	for a, am := range auditlog.Actions {
		m[a] = served{Words: auditlog.Words(a), Noun: am.Noun, Ask: am.Ask, Is: am.Is}
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	if os.Getenv("UPDATE_ACTIONS") == "1" {
		if err := os.WriteFile(actionsFile, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(actionsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, b) {
		t.Fatalf("%s is not auditlog.Actions: run UPDATE_ACTIONS=1 go test ./pkg/dashboard -run TestActionsMirror", actionsFile)
	}
}
