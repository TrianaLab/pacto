package block

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The edges of the corrected-call helpers: a path the caller's value cannot
// hold, a removed field, a credential that breaks the JSON it sits in.
func TestCorrectedCallHelperEdges(t *testing.T) {
	set := map[string]any{"add_configuration_refs": []any{map[string]any{"name": "db", "items": []any{}}}}
	if setInside(set, "configurations[db].items[3]", 1) {
		t.Error("an index past the end of the named ref's list sets nothing")
	}
	if setInside(set, "configurations[other].items", 1) {
		t.Error("a configuration no ref names sets nothing")
	}
	var at any = map[string]any{"x": 1, "y": 2}
	if !setAt(&at, []string{"x"}, removeField{}) || len(at.(map[string]any)) != 1 {
		t.Errorf("a removed field leaves its map: %v", at)
	}
	m := map[string]any{"x": 1}
	if setDotted(m, "x", removeField{}); len(m) != 0 {
		t.Errorf("a removed dotted field leaves its map: %v", m)
	}
	if got := redactedMap(map[string]any{"api_token": "s3cret-value", "replicas": 2}); got["api_token"] != refusal.Redacted || got["replicas"] != float64(2) {
		t.Errorf("a secret-named value is masked and the rest kept: %v", got)
	}
	// a private key with no END line swallows the rest of the JSON text: the
	// value still never echoes, and the other keys keep theirs
	pk := "-----BEGIN PRIVATE KEY-----abc"
	got := redactedMap(map[string]any{"key": pk, "replicas": 2})
	if got["key"] != refusal.Redacted || fmt.Sprint(got["replicas"]) != "2" {
		t.Errorf("an unterminated private key is masked alone: %v", got)
	}
}

func TestPersonNotesNameTheDocumentPaths(t *testing.T) {
	notes := withPersonNotes([]refusal.Code{refusal.SettingNeedsPerson}, nil, map[string]any{"needsPerson": []string{"auth", "audit"}})
	if len(notes) != 1 || notes[0].Path != "auth" || notes[0].Message != "only a person changes the auth and the audit" {
		t.Errorf("notes = %+v", notes)
	}
}

func TestBindingDefaultsReadEmptyAsUnset(t *testing.T) {
	empty := producer.Binding{AdapterValues: map[string]any{}, AdapterByClass: map[string]string{}}
	if a, b := bindingDefaults(empty), bindingDefaults(producer.Binding{}); !reflect.DeepEqual(a, b) {
		t.Errorf("empty maps bind what no maps bind: %v %v", a, b)
	}
}

func TestWholeDocumentKindListNamesEveryKind(t *testing.T) {
	got := WholeDocumentKindList()
	if !strings.HasPrefix(got, "settings, policy, ") || !strings.HasSuffix(got, " or stage") || strings.Count(got, ",")+2 != len(WholeDocumentKinds) {
		t.Errorf("WholeDocumentKindList() = %q", got)
	}
}

func TestWithoutKeyRenamesToTheClosestPath(t *testing.T) {
	spec := KindSpec{Kind: KindService, EditPaths: []string{"replicas"}}
	c := Change{Kind: KindService, Name: "orders", Edit: &Edit{Set: map[string]any{"replica": 3}}}
	r := withoutKey(refusal.New(refusal.ArgumentInvalid, "edit.replica", "why"), spec, c, "replica")
	if !strings.Contains(r.CLI+r.MCP, "replicas") || strings.Contains(r.CLI+r.MCP, "replica=") || c.Edit.Set["replica"] != 3 {
		t.Errorf("CLI %q MCP %q, caller's set %v", r.CLI, r.MCP, c.Edit.Set)
	}
}

// TestPersonNotesNameThePlansPublishCommand (unified audit R5-35, RC18):
// every note of a code only a person clears, built by a planner or from
// the catalog, names the one command the plan's next step names
// (refusal.PersonPublishCommand), never a name and --intent with
// placeholders, which plans a different change.
func TestPersonNotesNameThePlansPublishCommand(t *testing.T) {
	for _, e := range refusal.Catalog() {
		if !e.Person || !strings.Contains(e.Next, "pacto block publish") {
			continue
		}
		for _, given := range [][]Note{nil, {{Code: e.Code, Path: "x", Message: "a planner's own why"}}} {
			notes := withPersonNotes([]refusal.Code{e.Code}, given, nil)
			if len(notes) != 1 || notes[0].Command != refusal.PersonPublishCommand || strings.Contains(notes[0].Next, "<") || strings.Contains(notes[0].Next, "--intent") {
				t.Errorf("%s: %+v", e.Code, notes)
			}
		}
	}
}
