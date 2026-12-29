package block

import (
	"reflect"
	"testing"
)

// TestSettingsOnlyDropsPassthroughKeys: a release's values keep what the
// settings document declares; the keys under a passthrough node it does
// not declare (zot's upstream chart values) stay with Helm, and a key the
// document does not know anywhere else is kept, so the plan still refuses it.
func TestSettingsOnlyDropsPassthroughKeys(t *testing.T) {
	in := map[string]any{
		"zot":     map[string]any{"enabled": true, "configFiles": map[string]any{"config.json": "{}"}, "persistence": true},
		"budget":  map[string]any{"monthly": 0, "currency": "USD", "mode": "warn"},
		"unknown": 1,
	}
	want := map[string]any{
		"zot":     map[string]any{"enabled": true},
		"budget":  map[string]any{"monthly": 0, "currency": "USD", "mode": "warn"},
		"unknown": 1,
	}
	if got := SettingsOnly(in); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	if _, ok := in["zot"].(map[string]any)["configFiles"]; !ok {
		t.Fatal("SettingsOnly changed its input")
	}
}
