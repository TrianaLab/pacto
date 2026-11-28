package cli_test

import (
	"encoding/json"
	"path/filepath"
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

// walkItems follows nextCursor from the first page of a list command at one
// item a page and returns each item of field as JSON, beside the items of
// one whole answer.
func walkItems(t *testing.T, field string, args ...string) (walked, whole []string) {
	t.Helper()
	items := func(out string) ([]string, string) {
		var p map[string]json.RawMessage
		if err := json.Unmarshal([]byte(out), &p); err != nil {
			t.Fatalf("decode %v:\n%s", err, out)
		}
		var raw []json.RawMessage
		_ = json.Unmarshal(p[field], &raw)
		var next string
		_ = json.Unmarshal(p["nextCursor"], &next)
		var keys []string
		for _, r := range raw {
			keys = append(keys, string(r))
		}
		return keys, next
	}
	out, _, err := execFleet(t, append(append([]string{}, args...), "--output-format", "json", "--page-size", "500")...)
	if err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out)
	}
	whole, _ = items(out)
	cursor := ""
	for range 200 {
		run := append(append([]string{}, args...), "--output-format", "json", "--page-size", "1")
		if cursor != "" {
			run = append(run, "--cursor", cursor)
		}
		out, _, err := execFleet(t, run...)
		if err != nil {
			t.Fatalf("%v: %v\n%s", run, err, out)
		}
		keys, next := items(out)
		walked = append(walked, keys...)
		if cursor = next; cursor == "" {
			return walked, whole
		}
	}
	t.Fatal("the walk never ended")
	return nil, nil
}

func TestFleetAttentionCursorJSON(t *testing.T) {
	root, ev := writeFleetFixture(t)
	walked, whole := walkItems(t, "items", "fleet", "attention", "--local", root, "--target-state", ev)
	if len(whole) < 2 || strings.Join(walked, "\n") != strings.Join(whole, "\n") {
		t.Errorf("attention walk = %d items, want the %d of one page in order", len(walked), len(whole))
	}
	if _, _, err := execFleet(t, "fleet", "attention", "--local", root, "--target-state", ev, "--page-size", "501"); err == nil {
		t.Error("a page size past the maximum is refused")
	}
	if _, _, err := execFleet(t, "fleet", "attention", "--local", root, "--target-state", ev, "--kind", "nonsense", "--page-size", "1"); err == nil {
		t.Error("a malformed filter is refused")
	}
	out, _, err := execFleet(t, "fleet", "attention", "--local", root, "--target-state", ev, "--page-size", "1")
	if err != nil || strings.Contains(out, "nextCursor") {
		t.Errorf("text output carries no cursor: %v\n%s", err, out)
	}
}

func TestFleetStatusCursorJSON(t *testing.T) {
	root, ev := writeFleetFixture(t)
	walked, whole := walkItems(t, "items", "fleet", "status", "--local", root, "--target-state", ev)
	if len(whole) < 2 || strings.Join(walked, "\n") != strings.Join(whole, "\n") {
		t.Errorf("status walk = %d items, want the %d of one page in order", len(walked), len(whole))
	}
	if _, _, err := execFleet(t, "fleet", "status", "--local", root, "--target-state", ev, "--page-size", "501"); err == nil {
		t.Error("a page size past the maximum is refused")
	}
}

func TestFleetOfferingsCursorJSON(t *testing.T) {
	root, ev := writeFleetFixture(t)
	for _, o := range []string{"postgresql", "redis", "kafka"} {
		mustWrite(t, filepath.Join(root, o, "pacto.yaml"), "pactoVersion: \"2.4\"\nservice:\n  name: "+o+"\n  version: 1.0.0\n  offering: "+o+
			"\nworkload: service\nstate:\n  type: stateless\n  persistence:\n    scope: local\n    durability: ephemeral\n  dataCriticality: low\n")
	}
	walked, whole := walkItems(t, "offerings", "fleet", "offerings", "--local", root, "--target-state", ev)
	if len(whole) < 2 || strings.Join(walked, "\n") != strings.Join(whole, "\n") {
		t.Errorf("offerings walk = %d, want the %d of one page in order", len(walked), len(whole))
	}
	if _, _, err := execFleet(t, "fleet", "offerings", "--local", root, "--target-state", ev, "--page-size", "501"); err == nil {
		t.Error("a page size past the maximum is refused")
	}
	if out, _, err := execFleet(t, "fleet", "offerings", "--local", root, "--target-state", ev, "--page-size", "1"); err != nil || strings.Contains(out, "nextCursor") || !strings.Contains(out, "OFFERING") {
		t.Errorf("text output pages and carries no cursor: %v\n%s", err, out)
	}
	if _, _, err := execFleet(t, "fleet", "offerings", "--local", root, "--target-state", ev, "--offset", "-1"); err == nil {
		t.Error("a negative offset is refused")
	}
}
