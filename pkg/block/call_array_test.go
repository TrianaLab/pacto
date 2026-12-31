package block

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/xpkg"
)

// TestSetDottedKeepsArrays (R10-30, RC18): a corrected call that fixes one
// item of the caller's array sets that item and keeps an array; it never
// turns days[] into {"1": ...}.
func TestSetDottedKeepsArrays(t *testing.T) {
	m := map[string]any{"days": []any{"mon", "Tue", "wed"}}
	setDotted(m, "days.1", "tue")
	if want := []any{"mon", "tue", "wed"}; !reflect.DeepEqual(m["days"], want) {
		t.Fatalf("days: %#v", m["days"])
	}
	orig := []any{map[string]any{"port": 1}}
	m = map[string]any{"ports": orig}
	setDotted(m, "ports.0.port", 80)
	if got := m["ports"].([]any)[0].(map[string]any)["port"]; got != 80 || orig[0].(map[string]any)["port"] != 1 {
		t.Fatalf("nested: %#v, the caller's own array untouched: %#v", m["ports"], orig)
	}
	setDotted(m, "ports.5", 1) // outside the array: unchanged
	if len(m["ports"].([]any)) != 1 {
		t.Fatalf("out of range: %#v", m["ports"])
	}
}

// TestMissingSchemaFileIsNoOutage (R10-30): a package that lacks the schema
// file its kind reads is SchemaFileMissing, never ClusterUnreachable, whose
// next step (retry) changes nothing.
func TestMissingSchemaFileIsNoOutage(t *testing.T) {
	spec := KindSpec{SchemaSource: SchemaProducerCRD}
	if r := unreadableSchema(spec, KindProducer, fmt.Errorf("reading x: %w", xpkg.ErrNoSuchFile)); r.Code != refusal.SchemaFileMissing {
		t.Fatalf("missing file: %s", r.Code)
	}
	if r := unreadableSchema(spec, KindProducer, errors.New("dial tcp: refused")); r.Code != refusal.ClusterUnreachable {
		t.Fatalf("an outage: %s", r.Code)
	}
}

// TestSetIndexedRemovesAndRecurses: removing an array item drops it, and a
// path into an array of arrays sets the inner item, on a copy.
func TestSetIndexedRemovesAndRecurses(t *testing.T) {
	if got := setIndexed([]any{"a", "b", "c"}, "1", removeField{}); !reflect.DeepEqual(got, []any{"a", "c"}) {
		t.Fatalf("remove: %#v", got)
	}
	inner := []any{"x", "y"}
	if got := setIndexed([]any{inner}, "0.1", "z"); !reflect.DeepEqual(got, []any{[]any{"x", "z"}}) || inner[1] != "y" {
		t.Fatalf("nested array: %#v, caller's untouched: %#v", got, inner)
	}
}
