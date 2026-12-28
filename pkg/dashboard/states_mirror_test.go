package dashboard

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// statesFile is the dashboard's copy of the server's state words
// (facts.States): the client reads what a state word means from here, never
// from a comparison of its own (facts.arch.test.ts, rule derive).
const statesFile = "frontend/src/lib/generated/states.json"

// TestStatesMirror fails when a state word's meaning changes and the
// dashboard's copy does not; UPDATE_STATES=1 writes the copy again.
func TestStatesMirror(t *testing.T) { mirror(t, statesFile, facts.States) }

// TestGateKindsMirror fails when the gate vocabulary (facts.GateKinds: block types, groups and names) changes and the
// dashboard's copy does not, so the client names and groups a gate only as the server does (RC10).
func TestGateKindsMirror(t *testing.T) {
	mirror(t, "frontend/src/lib/generated/gates.json", facts.GateKinds)
}

func mirror(t *testing.T, file string, v any) {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	if os.Getenv("UPDATE_STATES") == "1" {
		if err := os.WriteFile(file, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, b) {
		t.Fatalf("%s is not its facts table: run UPDATE_STATES=1 go test ./pkg/dashboard -run Mirror", file)
	}
}
