package dashboard

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// fieldRulesFile is the dashboard's copy of the bounds the field rules state
// (pkg/validation, pkg/k8sname, pkg/delivery): a form states them as native
// hints (a pattern a schema field carries, a maxlength, a date picker's last
// day) from here, never from numbers of its own; the verdict on a value is
// always the server's (POST /api/field-check, the plan checks) (R15-forms).
const fieldRulesFile = "frontend/src/lib/generated/field-rules.json"

// TestFieldRulesMirror fails when a field rule's bound changes and the
// dashboard's copy does not; UPDATE_FIELD_RULES=1 writes the copy again.
func TestFieldRulesMirror(t *testing.T) {
	want := map[string]any{
		"namePattern":   k8sname.LabelPattern,
		"nameMax":       k8sname.MaxLabel,
		"reasonMax":     validation.MaxReason,
		"exceptionDays": delivery.MaxExceptionDays,
		"rules":         validation.FieldRules,
	}
	b, err := json.MarshalIndent(want, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	if os.Getenv("UPDATE_FIELD_RULES") == "1" {
		if err := os.WriteFile(fieldRulesFile, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(fieldRulesFile)
	if err != nil || !bytes.Equal(got, b) {
		t.Fatalf("%s is not the field rules' bounds: run UPDATE_FIELD_RULES=1 go test ./pkg/dashboard -run TestFieldRulesMirror (%v)", fieldRulesFile, err)
	}
}
