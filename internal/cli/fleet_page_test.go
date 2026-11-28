package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// pageOf decodes the keys and nextCursor of a -o json list answer.
func pageOf(t *testing.T, out string) (keys []string, next string) {
	t.Helper()
	var p struct {
		Entities []struct {
			Key string `json:"key"`
		} `json:"entities"`
		Services []struct {
			Key string `json:"key"`
		} `json:"services"`
		NextCursor string `json:"nextCursor"`
	}
	if err := json.Unmarshal([]byte(out), &p); err != nil {
		t.Fatalf("decode %v:\n%s", err, out)
	}
	for _, e := range p.Entities {
		keys = append(keys, e.Key)
	}
	for _, s := range p.Services {
		keys = append(keys, s.Key)
	}
	return keys, p.NextCursor
}

// walkCLI follows nextCursor from the first page of a list command and
// returns every key; each run builds its snapshot again, at a later clock.
func walkCLI(t *testing.T, args ...string) []string {
	t.Helper()
	var all []string
	cursor := ""
	for range 20 {
		run := append(append([]string{}, args...), "--output-format", "json", "--page-size", "1")
		if cursor != "" {
			run = append(run, "--cursor", cursor)
		}
		out, _, err := execFleet(t, run...)
		if err != nil {
			t.Fatalf("%v: %v\n%s", run, err, out)
		}
		keys, next := pageOf(t, out)
		all = append(all, keys...)
		if cursor = next; cursor == "" {
			return all
		}
	}
	t.Fatal("the walk never ended")
	return nil
}

func TestFleetEntitiesCursorJSON(t *testing.T) {
	root, ev := writeFleetFixture(t)
	keys := walkCLI(t, "fleet", "entities", "--kind", "service", "--local", root, "--target-state", ev)
	whole, _, err := execFleet(t, "fleet", "entities", "--kind", "service", "--local", root, "--target-state", ev, "--output-format", "json")
	if err != nil {
		t.Fatal(err)
	}
	want, next := pageOf(t, whole)
	if len(keys) < 2 || strings.Join(keys, ",") != strings.Join(want, ",") || next != "" {
		t.Errorf("walk = %v, want %v", keys, want)
	}
	if _, _, err := execFleet(t, "fleet", "entities", "--local", root, "--page-size", "501"); err == nil {
		t.Error("a page size above the maximum is refused")
	}
}

// TestCursorSurvivesUnchangedRebuild: each page is another CLI run, so
// another build at a later clock; the cursor of the first still answers.
func TestCursorSurvivesUnchangedRebuild(t *testing.T) {
	root, ev := writeFleetFixture(t)
	keys := walkCLI(t, "fleet", "search", "--local", root, "--target-state", ev)
	if len(keys) < 2 {
		t.Errorf("search walk = %v", keys)
	}
}

func TestFleetSearchCursorExpired(t *testing.T) {
	root, ev := writeFleetFixture(t)
	base := []string{"fleet", "search", "--local", root, "--target-state", ev, "--output-format", "json", "--page-size", "1"}
	out, _, err := execFleet(t, base...)
	if err != nil {
		t.Fatal(err)
	}
	_, cursor := pageOf(t, out)
	other, _ := writeFleetFixture(t)
	mustBundle(t, other+"/extra", "extra", "1.0.0", "commerce")
	_, _, err = execFleet(t, "fleet", "search", "--local", other, "--target-state", ev, "--cursor", cursor)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.CursorExpired || r.CLI == "" {
		t.Errorf("other content: %v", err)
	}
	_, _, err = execFleet(t, "fleet", "search", "orders", "--local", root, "--target-state", ev, "--cursor", cursor)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.CursorInvalid {
		t.Errorf("other filters: %v", err)
	}
	_, _, err = execFleet(t, "fleet", "search", "--local", root, "--target-state", ev, "--cursor", cursor, "--offset", "1")
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid {
		t.Errorf("cursor with offset: %v", err)
	}
}
