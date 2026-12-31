package producer

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func decode(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := yaml.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

const patchDoc = `# head comment
pactoVersion: "2.4"
service:
  name: api # line comment
  version: 1.0.0
# deps comment
dependencies:
  # first dep
  - name: a
    ref: oci://r/a
  # second dep
  - name: b
    ref: oci://r/b
# foot comment
`

// TestPatchKeepsWhatItDoesNotChange: an after equal to before is the same
// bytes; a set, an added list entry, a removed list entry and a dropped key
// keep every untouched comment byte for byte; a new top-level key lands at
// its place in order.
func TestPatchKeepsWhatItDoesNotChange(t *testing.T) {
	before := decode(t, patchDoc)
	if got, err := Patch([]byte(patchDoc), before, decode(t, patchDoc), nil); err != nil || string(got) != patchDoc {
		t.Fatalf("a no-op patch changed the file:\n%s %v", got, err)
	}

	after := decode(t, patchDoc)
	after["service"].(map[string]any)["version"] = "1.1.0"
	after["dependencies"] = append(after["dependencies"].([]any), map[string]any{"name": "c", "ref": "oci://r/c"})
	after["interfaces"] = []any{map[string]any{"name": "http", "type": "http"}}
	got, err := Patch([]byte(patchDoc), before, after, []string{"pactoVersion", "service", "interfaces", "dependencies"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"# head comment", "name: api # line comment", "# deps comment", "  # first dep", "  # second dep", "# foot comment", "version: 1.1.0", "name: c"} {
		if !strings.Contains(string(got), c) {
			t.Errorf("lost %q:\n%s", c, got)
		}
	}
	if strings.Index(string(got), "interfaces:") > strings.Index(string(got), "dependencies:") {
		t.Errorf("a new key lands at its place in order:\n%s", got)
	}

	after = decode(t, patchDoc)
	after["dependencies"] = after["dependencies"].([]any)[1:]
	delete(after, "pactoVersion")
	got, err = Patch([]byte(patchDoc), before, after, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "pactoVersion") || strings.Contains(string(got), "name: a\n") || !strings.Contains(string(got), "  # second dep\n  - name: b") {
		t.Errorf("a removed entry and a dropped key:\n%s", got)
	}
}
