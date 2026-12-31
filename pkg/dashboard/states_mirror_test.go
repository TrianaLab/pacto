package dashboard

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/tasks"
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

// TestPositioningMirror fails when the promise (pkg/positioning) changes and
// the dashboard's copy does not: Home's purpose line is the Tagline with the
// two doors, linked to the published docs.
func TestPositioningMirror(t *testing.T) {
	type door struct {
		Label string `json:"label"`
		URL   string `json:"url"`
	}
	doors := make([]door, len(positioning.Doors))
	for i, d := range positioning.Doors {
		doors[i] = door{d.Label, d.URL(positioning.DocsBase)}
	}
	mirror(t, "frontend/src/lib/generated/positioning.json", struct {
		Tagline string `json:"tagline"`
		Doors   []door `json:"doors"`
	}{positioning.Tagline, doors})
}

// TestTasksMirror fails when the task registry's Build doors or the tasks
// that start behind one (pkg/tasks) change and the dashboard's copy does
// not: Build's door titles (doors.json, which every page reads), their
// lines (door-lines.json, which only Build and its Create menu load) and
// the tasks app/kit/tasks.test.ts holds every Build goal to and Home's
// first-run steps and the steps another page offers with their command
// (tasks.json, read by tests, Home's first-run state and Delivery).
func TestTasksMirror(t *testing.T) {
	type task struct {
		Name string `json:"name"`
		Door string `json:"door,omitempty"`
		Goal string `json:"goal,omitempty"`
		Home string `json:"home,omitempty"`
		Page string `json:"page,omitempty"`
		CLI  string `json:"cli,omitempty"`
	}
	var out []task
	for _, tk := range tasks.Tasks() {
		if tk.Door != "" || tk.Goal != "" || tk.Home != "" || tk.Page != "" {
			cli := ""
			if tk.Home != "" || tk.Page != "" {
				cli = tk.CLI // a step the dashboard offers shows its command beside its page
			}
			out = append(out, task{tk.Name, tk.Door, tk.Goal, tk.Home, tk.Page, cli})
		}
	}
	titles, lines := map[string]string{}, map[string]string{}
	for _, d := range tasks.Doors {
		titles[d.ID], lines[d.ID] = d.Title, d.Says
	}
	mirror(t, "frontend/src/lib/generated/doors.json", titles)
	mirror(t, "frontend/src/lib/generated/door-lines.json", lines)
	mirror(t, "frontend/src/lib/generated/tasks.json", out)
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
