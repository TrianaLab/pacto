package schemax

import (
	"slices"
	"testing"
)

func TestOwner(t *testing.T) {
	for node, want := range map[string]struct {
		owner string
		ok    bool
	}{`{}`: {OwnerConsumer, true}, `{"x-pacto-owner":"platform"}`: {OwnerPlatform, true},
		`{"x-pacto-owner":"consumer"}`: {OwnerConsumer, true}, `{"x-pacto-owner":"team"}`: {"team", false}} {
		owner, ok := Owner(decode(t, node).(map[string]any))
		if owner != want.owner || ok != want.ok {
			t.Errorf("%s: %q %v", node, owner, ok)
		}
	}
}

// TestReservedExtensionsIsClosedAtTheRoot: the reserved extensions property
// of a core is closed at the root only, and only in its reserved shape.
func TestReservedExtensionsIsClosedAtTheRoot(t *testing.T) {
	core := `{"type":"object","additionalProperties":false,"properties":{"extensions":{"type":"object","description":"per adapter"},
"nested":{"type":"object","additionalProperties":false,"properties":{"extensions":{"type":"object"}}}}}`
	if got := OpenPaths(decode(t, core)); !slices.Equal(got, []string{"schema.properties.nested.properties.extensions"}) {
		t.Fatalf("got %v", got)
	}
	described := `{"type":"object","additionalProperties":false,"properties":{"extensions":{"type":"object","properties":{"awsRds":{"type":"object"}}}}}`
	if got := OpenPaths(decode(t, described)); len(got) == 0 {
		t.Fatal("an extensions property that describes its content is no reserved property")
	}
}

// TestUsesKeywordAndSensitivePaths: a keyword counts on any node, a list
// item too, and the sensitive paths are the password and writeOnly ones.
func TestUsesKeywordAndSensitivePaths(t *testing.T) {
	doc := decode(t, `{"properties":{"region":{"type":"string","x-pacto-owner":"platform"},
"auth":{"type":"object","properties":{"password":{"type":"string","format":"password"},"user":{"type":"string"}}},
"token":{"type":"string","writeOnly":true},"allOf":[{"if":{},"then":{}}]}}`).(map[string]any)
	if !UsesKeyword(doc, OwnerKeyword) || UsesKeyword(doc, BelowKeyword) || !UsesKeyword(doc, "then") {
		t.Fatal("UsesKeyword")
	}
	if got := SensitivePaths(doc); !slices.Equal(got, []string{"auth.password", "token"}) {
		t.Fatalf("got %v", got)
	}
}
