package dashboard

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestBlockChangeValuesYAML (R15-fields): the server reads the text an
// edited Code view holds, so no client judges it: YAML (or JSON) that is a
// map plans as its values, numbers as JSON decodes them, and anything else
// is ArgumentInvalid at valuesYaml in the server's words.
func TestBlockChangeValuesYAML(t *testing.T) {
	c, err := BlockChangeInput{Kind: "ladder", Name: "platform-map", ValuesYAML: "environments:\n  - name: dev\nmaxLifetime: 3\n"}.change()
	if err != nil || !reflect.DeepEqual(c.Edit.Values, map[string]any{"environments": []any{map[string]any{"name": "dev"}}, "maxLifetime": float64(3)}) {
		t.Fatalf("%v %#v", err, c.Edit)
	}
	for text, want := range map[string]string{
		"a: [":       "is not YAML Pacto can read",
		"- a\n- b":   "is not a map of keys",
		"? [a]\n: x": "is not YAML Pacto can read",
		"null":       "is not a map of keys",
	} {
		_, err := BlockChangeInput{Kind: "ladder", ValuesYAML: text}.change()
		var r *refusal.Refusal
		if !errors.As(err, &r) || r.Code != refusal.ArgumentInvalid || r.Path != "valuesYaml" || !strings.Contains(r.Message, want) {
			t.Errorf("%q: %v", text, err)
		}
	}
	if _, err := (BlockChangeInput{Kind: "ladder", Values: map[string]any{}, ValuesYAML: "a: 1"}).change(); err == nil {
		t.Error("values and valuesYaml both planned")
	}
}
