package dashboard

import (
	"net/http"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// TestFieldRulesRoute (R15-forms): GET /api/field-rules serves the field
// rules' bounds and every source type's field labels, the one copy a form
// states its hints from.
func TestFieldRulesRoute(t *testing.T) {
	base := blockHost(t, true)
	var out FieldRules
	getJSON(t, base+"/api/field-rules", http.StatusOK, &out)
	if out.NamePattern != k8sname.LabelPattern || out.NameMax != k8sname.MaxLabel || out.ReasonMax != validation.MaxReason || out.ExceptionDays != delivery.MaxExceptionDays || !slices.Equal(out.Rules, validation.FieldRules) {
		t.Fatalf("bounds %+v", out)
	}
	if got := out.SourceFields["cloud-inventory"]["account"]; got != block.SourceFields()["cloud-inventory"]["account"] || got.Title == "" {
		t.Fatalf("source fields %+v", out.SourceFields)
	}
}
