package contract

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gopkg.in/yaml.v3"
)

// TestEnvironmentFileOmittedWhenEmpty: an environment with no file writes no
// file key, in YAML or JSON, so a rewrite never adds file: "".
func TestEnvironmentFileOmittedWhenEmpty(t *testing.T) {
	e := Environment{Name: "pr-412"}
	y, err := yaml.Marshal(e)
	if err != nil || strings.Contains(string(y), "file") {
		t.Fatalf("yaml: %s %v", y, err)
	}
	j, err := json.Marshal(e)
	if err != nil || strings.Contains(string(j), "file") {
		t.Fatalf("json: %s %v", j, err)
	}
	if j, _ := json.Marshal(Environment{Name: "staging", File: "s.yaml"}); !strings.Contains(string(j), `"file":"s.yaml"`) {
		t.Fatalf("a set file is written: %s", j)
	}
}

func TestEnvironmentExpiresAt(t *testing.T) {
	if at, ok := (Environment{Expires: "2026-11-20T00:00:00Z"}).ExpiresAt(); !ok || !at.Equal(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("valid: %v %v", at, ok)
	}
	for _, s := range []string{"", "2026-11-20", "soon"} {
		if _, ok := (Environment{Expires: s}).ExpiresAt(); ok {
			t.Errorf("%q parsed", s)
		}
	}
}

func TestEnvironmentExpiredAt(t *testing.T) {
	e := Environment{Expires: "2026-11-20T00:00:00Z"}
	at := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	if !e.ExpiredAt(at) || e.ExpiredAt(at.Add(-time.Second)) || e.ExpiredAt(time.Time{}) || (Environment{Expires: "soon"}).ExpiredAt(at) {
		t.Fatal("expired at or after Expires only, never with no time or an unparsed Expires")
	}
}

func TestEnvironmentSummary(t *testing.T) {
	for _, tc := range []struct {
		env  Environment
		want string
	}{
		{Environment{Name: "prod", File: "p.yaml"}, "prod: p.yaml, lifetime not declared"},
		{Environment{Name: "prod", File: "p.yaml", Lifetime: EnvironmentPersistent}, "prod: p.yaml, lifetime persistent"},
		{Environment{Name: "pr-1", File: "e.yaml", Lifetime: EnvironmentTemporary, Expires: "2026-11-20T00:00:00Z", Owner: &Owner{Team: "perf"}},
			"pr-1: e.yaml, lifetime temporary, expires 2026-11-20T00:00:00Z, owner perf"},
	} {
		if got := tc.env.Summary(); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

// TestSummaryFilelessEnvironment: an environment with no file says so.
func TestSummaryFilelessEnvironment(t *testing.T) {
	if got := (Environment{Name: "prod", Lifetime: EnvironmentPersistent}).Summary(); got != "prod: no values file, lifetime persistent" {
		t.Fatalf("got %q", got)
	}
}

// TestReadEnvironmentValues: a file-less environment reads as empty values
// without touching the FS; a file reads, parses or fails.
func TestReadEnvironmentValues(t *testing.T) {
	if raw, v, err := ReadEnvironmentValues(nil, Environment{Name: "pr"}); err != nil || raw != nil || v == nil || len(v) != 0 {
		t.Fatalf("file-less: %q %v %v", raw, v, err)
	}
	fsys := fstest.MapFS{"e.yaml": {Data: []byte("app: {a: 1}\n")}, "bad.yaml": {Data: []byte("- x\n")}}
	if raw, v, err := ReadEnvironmentValues(fsys, Environment{File: "e.yaml"}); err != nil || len(raw) == 0 || v["app"] == nil {
		t.Fatalf("file: %q %v %v", raw, v, err)
	}
	if _, _, err := ReadEnvironmentValues(fsys, Environment{File: "gone.yaml"}); err == nil {
		t.Fatal("a missing file is an error")
	}
	if _, _, err := ReadEnvironmentValues(fsys, Environment{File: "bad.yaml"}); err == nil {
		t.Fatal("a file that is not a map is an error")
	}
}

func TestDeepMerge(t *testing.T) {
	dst := map[string]any{
		"a": map[string]any{
			"x": 1,
			"y": 2,
		},
		"b": "keep",
	}
	src := map[string]any{
		"a": map[string]any{
			"y": 3,
			"z": 4,
		},
		"c": "new",
	}
	DeepMerge(dst, src)

	a := dst["a"].(map[string]any)
	if a["x"] != 1 {
		t.Errorf("expected a.x=1, got %v", a["x"])
	}
	if a["y"] != 3 {
		t.Errorf("expected a.y=3 (overridden), got %v", a["y"])
	}
	if a["z"] != 4 {
		t.Errorf("expected a.z=4 (new), got %v", a["z"])
	}
	if dst["b"] != "keep" {
		t.Errorf("expected b=keep, got %v", dst["b"])
	}
	if dst["c"] != "new" {
		t.Errorf("expected c=new, got %v", dst["c"])
	}
}

func TestParseEnvironmentValues(t *testing.T) {
	got, err := ParseEnvironmentValues([]byte("app:\n  replicas: 3\n"))
	if err != nil {
		t.Fatal(err)
	}
	if v := got["app"].(map[string]any)["replicas"]; v != float64(3) {
		t.Fatalf("replicas = %#v, want float64(3) as JSON decodes it", v)
	}
	if got, err := ParseEnvironmentValues(nil); err != nil || len(got) != 0 {
		t.Fatalf("empty file = %v, %v; want no values", got, err)
	}
	if got, err := ParseEnvironmentValues([]byte(`{"app": {"a": 1}}`)); err != nil || got["app"] == nil {
		t.Fatalf("JSON file = %v, %v", got, err)
	}
	for name, data := range map[string]string{
		"invalid YAML":       "app: [",
		"not a mapping":      "- app\n",
		"non-string key":     "1: a\n",
		"nested numeric key": "app:\n  1: a\n",
		"merge of a scalar":  "app:\n  <<: 1\n",
	} {
		if _, err := ParseEnvironmentValues([]byte(data)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestParseEnvironmentValues_KeepsDatesAsWritten(t *testing.T) {
	got, err := ParseEnvironmentValues([]byte("chart:\n  since: 2024-01-01\n"))
	if err != nil {
		t.Fatal(err)
	}
	if v := got["chart"].(map[string]any)["since"]; v != "2024-01-01" {
		t.Fatalf("since = %#v, want the text as written", v)
	}
}

func TestParseEnvironmentValues_NonStringKey(t *testing.T) {
	_, err := ParseEnvironmentValues([]byte("chart:\n  1: a\n"))
	if err == nil || err.Error() != `line 2: key 1 is not a string; quote it, as in "1"` {
		t.Fatalf("err = %v", err)
	}
}

// TestEnvironmentOfferingRoundTrip: an environment's offering reads and
// writes back with its ref, compatibility and values, and none writes no
// offering key.
func TestEnvironmentOfferingRoundTrip(t *testing.T) {
	src := "name: pr-482\nlifetime: temporary\noffering:\n    ref: oci://r/environment-vcluster:1.0.0\n    compatibility: ^1.0.0\n    values:\n        target: in-cluster\n"
	var e Environment
	if err := yaml.Unmarshal([]byte(src), &e); err != nil || e.Offering == nil || e.Offering.Ref != "oci://r/environment-vcluster:1.0.0" ||
		e.Offering.Compatibility != "^1.0.0" || e.Offering.Values["target"] != "in-cluster" {
		t.Fatalf("%+v %v", e.Offering, err)
	}
	out, err := yaml.Marshal(e)
	if err != nil || string(out) != src {
		t.Fatalf("%s %v", out, err)
	}
	if j, _ := json.Marshal(Environment{Name: "a", Offering: &EnvironmentOffering{Ref: "r", Compatibility: "^1.0.0"}}); string(j) != `{"name":"a","offering":{"ref":"r","compatibility":"^1.0.0"}}` {
		t.Fatalf("%s", j)
	}
	if y, _ := yaml.Marshal(Environment{Name: "a"}); strings.Contains(string(y), "offering") {
		t.Fatalf("%s", y)
	}
}

// TestEnvironmentSummaryNamesOffering: the one-line form names the offering.
func TestEnvironmentSummaryNamesOffering(t *testing.T) {
	e := Environment{Name: "pr-482", Lifetime: EnvironmentTemporary, Offering: &EnvironmentOffering{Ref: "oci://r/env:1.0.0", Compatibility: "^1.0.0"}}
	if got := e.Summary(); got != "pr-482: no values file, lifetime temporary, offering oci://r/env:1.0.0 ^1.0.0" {
		t.Fatal(got)
	}
}

// TestReferenceRefsListsEnvironmentOffering: an environment's offering is a
// reference of kind environment-offering named by the environment, after
// the configurations; an environment with none adds nothing.
func TestReferenceRefsListsEnvironmentOffering(t *testing.T) {
	c := &Contract{Configurations: []Configuration{{Name: "db", Ref: "oci://r/pg"}},
		Environments: []Environment{{Name: "prod"}, {Name: "db", Offering: &EnvironmentOffering{Ref: "oci://r/env", Compatibility: "^1.0.0"}}}}
	got := c.ReferenceRefs()
	if len(got) != 2 || got[1] != (ReferenceRef{Kind: ReferenceKindEnvironmentOffering, Name: "db", Ref: "oci://r/env"}) {
		t.Fatalf("%+v", got)
	}
}
