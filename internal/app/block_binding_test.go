package app

import (
	"strings"
	"testing"
)

// TestSetYAML: a binding path is set where it is, added with the mappings
// on its way, dropped by null, and the file keeps its comments; a path
// through a scalar is refused.
func TestSetYAML(t *testing.T) {
	raw := []byte("# the default adapter\nadapter: oci://r/a@sha256:1\nadapters:\n  staging: {ref: oci://r/b@sha256:2}\n")
	got, err := bindingEdit(raw, map[string]any{"adapters.production.ref": "oci://r/c@sha256:3", "adapters.production.values.securityGroups": []any{"sg-1"},
		"adapters.staging": nil, "adapterValues.region": "eu-west-1", "implements": "ignored"})
	if err != nil {
		t.Fatal(err)
	}
	want := "# the default adapter\nadapter: oci://r/a@sha256:1\nadapters:\n  production:\n    ref: oci://r/c@sha256:3\n    values:\n      securityGroups:\n        - sg-1\nadapterValues:\n  region: eu-west-1\n"
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if got, err := setYAML(nil, []string{"service", "version"}, "1.0.1"); err != nil || string(got) != "service:\n  version: 1.0.1\n" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := setYAML(raw, []string{"adapter", "ref"}, "x"); err == nil || !strings.Contains(err.Error(), "adapter is no mapping") {
		t.Errorf("a path through a scalar: %v", err)
	}
}
