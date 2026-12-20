package producer

import (
	"errors"
	"strings"
	"testing"
)

// TestSetYAML: a binding path is set where it is, added with the mappings
// on its way, dropped by null, and the file keeps its key comments but not
// its head comment; a path through a scalar is refused.
func TestSetYAML(t *testing.T) {
	raw := []byte("# binds a in every environment\nadapter: oci://r/a@sha256:1\n# per environment\nadapters:\n  staging: {ref: oci://r/b@sha256:2}\n")
	got, err := EditBinding(raw, map[string]any{"adapters.production.ref": "oci://r/c@sha256:3", "adapters.production.values.securityGroups": []any{"sg-1"},
		"adapters.staging": nil, "adapterValues.region": "eu-west-1", "implements": "ignored"})
	if err != nil {
		t.Fatal(err)
	}
	// the head comment summed up the file before the edit (cold test 12 C20): dropped; a key's comment stays
	want := "adapter: oci://r/a@sha256:1\n# per environment\nadapters:\n  production:\n    ref: oci://r/c@sha256:3\n    values:\n      securityGroups:\n        - sg-1\nadapterValues:\n  region: eu-west-1\n"
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if got, err := SetYAML(nil, []string{"service", "version"}, "1.0.1"); err != nil || string(got) != "service:\n  version: 1.0.1\n" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := SetYAML(raw, []string{"adapter", "ref"}, "x"); err == nil || !strings.Contains(err.Error(), "adapter is no mapping") {
		t.Errorf("a path through a scalar: %v", err)
	}
	if _, err := EditBinding(raw, map[string]any{"adapter.ref": "x"}); err == nil || !strings.HasPrefix(err.Error(), "adapter.ref: ") {
		t.Errorf("an edit through a scalar names its path: %v", err)
	}
}

// TestSetYAMLEdges: a set replaces a key's value where it is, a drop under
// a mapping that does not exist changes nothing, and a document that does
// not parse, a value that cannot marshal or a key that is not UTF-8 is an
// error.
func TestSetYAMLEdges(t *testing.T) {
	raw := []byte("adapter: a\nadapterValues: {region: eu}\n")
	if got, err := SetYAML(raw, []string{"adapter"}, "b"); err != nil || string(got) != "adapter: b\nadapterValues: {region: eu}\n" {
		t.Errorf("replace: %q %v", got, err)
	}
	if got, err := SetYAML(raw, []string{"adapters", "staging", "ref"}, nil); err != nil || string(got) != string(raw) {
		t.Errorf("a drop under a missing mapping: %q %v", got, err)
	}
	if _, err := SetYAML([]byte("adapter: ["), []string{"adapter"}, "b"); err == nil {
		t.Error("a document that does not parse was edited")
	}
	if _, err := SetYAML(raw, []string{"adapter"}, unmarshalable{}); err == nil || !strings.Contains(err.Error(), "no YAML") {
		t.Errorf("a value that cannot marshal: %v", err)
	}
	if _, err := SetYAML(raw, []string{"\xff"}, "b"); err == nil {
		t.Error("a key that is not UTF-8 was written")
	}
	// an edit with nothing to set keeps the file as it is
	if got, err := EditBinding([]byte("# head\nadapter: a\n"), map[string]any{"implements": "x"}); err != nil || string(got) != "# head\nadapter: a\n" {
		t.Errorf("no edit: %q %v", got, err)
	}
	if _, err := dropHeadComment([]byte("a: [")); err == nil {
		t.Error("a document that does not parse lost its head")
	}
	if got, err := EditBinding([]byte("# head\nadapter: a\n"), map[string]any{"adapter": nil}); err != nil || string(got) != "{}\n" {
		t.Errorf("every key dropped: %q %v", got, err)
	}
}

// unmarshalable is a value whose YAML marshal fails.
type unmarshalable struct{}

func (unmarshalable) MarshalYAML() (any, error) { return nil, errors.New("no YAML") }
