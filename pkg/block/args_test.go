package block

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestChangeArgsChange: each start key becomes the kernel start of the same
// name, the edit fields an Edit, and a start with an unknown key or more
// than one is ArgumentInvalid at start.
func TestChangeArgsChange(t *testing.T) {
	for raw, want := range map[string]string{
		`{"scratch":{"dir":"."}}`: "scratch", `{"workload":"w"}`: "workload", `{"inferred":"oci://r/a:1@sha256:d"}`: "inferred",
		`{"wrap":{}}`: "wrap", `{"golden_path":"oci://r/g:1@sha256:d"}`: "golden-path", `{"catalog":"oci://r/c:1@sha256:d"}`: "catalog",
		`{"import":"oci://r/i:1@sha256:d"}`: "import", `{"external":{"identity":"x"}}`: "external",
		`{"upgrade_origin":{"to":"oci://r/g:2@sha256:e"}}`: "upgrade-origin", `{"revision":{"digest":"sha256:d"}}`: "revision", `null`: "",
	} {
		c, err := ChangeArgs{Kind: "service", Start: json.RawMessage(raw)}.Change()
		if err != nil || c.Start.Name() != want || c.Edit != nil {
			t.Errorf("%s: %v %q %v", raw, err, c.Start.Name(), c.Edit)
		}
	}
	for _, raw := range []string{`{"nope":1}`, `{"workload":"a","import":"b"}`} {
		if _, err := (ChangeArgs{Start: json.RawMessage(raw)}).Change(); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%s: %v", raw, err)
		}
	}
	c, err := ChangeArgs{Block: "oci://r/pg:1@sha256:d", Values: map[string]any{"a": 1}, Accept: []AcceptArg{{Field: "f", Range: "^1"}},
		Overlay: map[string]any{"x": true}}.Change()
	if err != nil || c.Edit.Block.Repo != "r/pg" || c.Edit.Accept[0].Range != "^1" || string(c.Edit.Overlay) != `{"x":true}` {
		t.Fatalf("%v %+v", err, c.Edit)
	}
	v := &AcceptVulnerability{ID: "CVE-2026-0001", Until: "2026-12-01", Reason: "r"}
	if c, err := (ChangeArgs{Kind: "service", Name: "r/x", AcceptVulnerability: v}).Change(); err != nil || c.Edit == nil || c.Edit.Vulnerability != v {
		t.Fatalf("an accepted vulnerability alone is an edit: %v %+v", err, c.Edit)
	}
}

// TestChangeArgsGoldenPathOptions: language picks a golden path's skeleton
// and variables set its template variables; neither goes with another start.
func TestChangeArgsGoldenPathOptions(t *testing.T) {
	c, err := ChangeArgs{Start: json.RawMessage(`{"golden_path":"oci://r/g:1@sha256:d"}`), Language: "go"}.Change()
	if err != nil || c.Start.Skeleton != "go" {
		t.Fatalf("%v %+v", err, c.Start)
	}
	if _, err := (ChangeArgs{Start: json.RawMessage(`{"workload":"w"}`), Language: "go"}).Change(); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
	c, err = ChangeArgs{Start: json.RawMessage(`{"golden_path":"oci://r/g:1@sha256:d"}`), Variables: map[string]any{"replicas": 3}}.Change()
	if err != nil || c.Start.Variables["replicas"] != 3 {
		t.Fatalf("%v %+v", err, c.Start)
	}
	if _, err := (ChangeArgs{Variables: map[string]any{"replicas": 3}}).Change(); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
	c, err = ChangeArgs{Start: json.RawMessage(`{"golden_path":"oci://r/g:1@sha256:d"}`), Without: []string{"postgresql"}}.Change()
	if err != nil || len(c.Start.Without) != 1 || c.Start.Without[0] != "postgresql" {
		t.Fatalf("%v %+v", err, c.Start)
	}
	if _, err := (ChangeArgs{Without: []string{"postgresql"}}).Change(); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

// TestStartDecodeErrorIsPlain: a start value of the wrong JSON type names
// the field and the type it takes, never Go's struct (unified audit U20).
func TestStartDecodeErrorIsPlain(t *testing.T) {
	_, err := startOf(json.RawMessage(`{"scratch":"bogus"}`))
	if err == nil || !strings.Contains(err.Error(), "start.scratch is a string, and it takes an object") || strings.Contains(err.Error(), "Go struct") {
		t.Fatal(err)
	}
	if _, err = startOf(json.RawMessage(`{"adopt_live":"yes"}`)); err == nil || !strings.Contains(err.Error(), "start.adopt_live is a string, and it takes true or false") {
		t.Fatal(err)
	}
	if _, err = startOf(json.RawMessage(`{"nope":1}`)); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatal(err)
	}
}

// TestChangeArgsDocument (R15-fields): a document is the values as the text
// a person wrote, read by the kernel; text that is no YAML mapping is its
// ArgumentInvalid at document, never a refusal a page words.
func TestChangeArgsDocument(t *testing.T) {
	c, err := ChangeArgs{Kind: "ladder", Name: "platform-map", Document: "environments:\n  - name: test\nmaxLifetime: 72h\n"}.Change()
	if err != nil || c.Edit == nil || !reflect.DeepEqual(c.Edit.Values, map[string]any{"environments": []any{map[string]any{"name": "test"}}, "maxLifetime": "72h"}) {
		t.Fatalf("%v %+v", err, c.Edit)
	}
	for doc, words := range map[string]string{"a: [": "not YAML Pacto can read", "- a\n- b\n": "not a mapping", "just words": "not a mapping", "1: x\n": ""} {
		_, err := ChangeArgs{Kind: "ladder", Document: doc}.Change()
		r, ok := refusal.As(err)
		if words == "" {
			if err != nil {
				t.Errorf("%q: %v", doc, err)
			}
			continue
		}
		if !ok || r.Code != refusal.ArgumentInvalid || r.Path != "document" || !strings.Contains(r.Message, words) {
			t.Errorf("%q: %v", doc, err)
		}
	}
	if _, err := (ChangeArgs{Document: "a: 1", Values: map[string]any{"a": 1}}).Change(); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}
