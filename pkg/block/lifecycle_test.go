package block

import (
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const lifecycleContract = `pactoVersion: "2.2"
service:
  name: pay
  version: 1.4.2 # current
dependencies:
  - name: ledger
    ref: oci://r/ledger
    compatibility: ^1.0.0
  - name: postgresql
    ref: oci://r/postgresql
`

func TestLifecycleDraft(t *testing.T) {
	day := time.Date(2026, 12, 3, 22, 0, 0, 0, time.UTC)
	retire, err := LifecycleDraft([]byte(lifecycleContract), Change{Name: "pay", Action: ActionRetire, Version: "1.4.2"}, day)
	if err != nil {
		t.Fatal(err)
	}
	got := string(retire.Declarations)
	for _, want := range []string{"version: 1.5.0 # current", "lifecycle:\n    deprecated: \"2026-12-03\"\n    sunset: \"2026-12-03\"", "name: postgresql", `pactoVersion: "2.4"`} {
		if !strings.Contains(got, want) {
			t.Errorf("retire draft lacks %q:\n%s", want, got)
		}
	}
	if retire.IntentDigest == "" || retire.Files[contractFile] == nil {
		t.Errorf("a draft names its intent and file: %+v", retire)
	}
	edit, err := LifecycleDraft([]byte(lifecycleContract), Change{Name: "pay", Edit: &Edit{Set: map[string]any{"service.lifecycle.deprecated": "2026-12-01", "dependencies.postgresql": nil}}}, day)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(edit.Declarations); strings.Contains(got, "postgresql") || !strings.Contains(got, "deprecated: \"2026-12-01\"") || strings.Contains(got, "sunset") {
		t.Errorf("deprecate and drop draft:\n%s", got)
	}
	for _, set := range []map[string]any{{"dependencies.ghost": nil}, {"dependencies.ledger": "x"}, {"service.lifecycle.sunset": 3}} {
		if _, err := LifecycleDraft([]byte(lifecycleContract), Change{Name: "pay", Edit: &Edit{Set: set}}, day); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%v: want ArgumentInvalid, got %v", set, err)
		}
	}
	if !LifecycleChange(Change{Action: ActionRetire}) || LifecycleChange(Change{Edit: &Edit{Values: map[string]any{"a": 1}}}) {
		t.Error("LifecycleChange: a retire or a set path, never values")
	}
}
