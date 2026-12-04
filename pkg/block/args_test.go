package block

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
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
}

// TestChangeRedacted: a wrap start's sensitive values are redacted and the
// change it came from keeps them; a change with no wrap start is itself.
func TestChangeRedacted(t *testing.T) {
	plain := Change{Kind: KindService, Name: "orders"}
	if got := plain.Redacted(); got.Name != "orders" || got.Start != nil {
		t.Fatalf("%+v", got)
	}
	w := &WrapSource{Kind: "helm", Name: "pg", Values: map[string]any{"auth": map[string]any{"password": "hunter2"}},
		Choices: []WrapChoice{{Path: "auth.password", Tier: "tunable", Sensitive: true}}}
	c := Change{Kind: KindOffering, Start: &Start{Wrap: w}}
	got := c.Redacted()
	data, _ := json.Marshal(got.Start.Wrap.Values)
	if strings.Contains(string(data), "hunter2") || w.Values["auth"].(map[string]any)["password"] != "hunter2" {
		t.Fatalf("redacted %s, source %v", data, w.Values)
	}
}
