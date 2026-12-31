package fleet

import (
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/glossary"
)

// ownedAnswers are the fleet answers an owed field path (pkg/glossary
// names.yaml owed, service.domain) starts with: pacto_fleet_get's service.
var ownedAnswers = map[string]reflect.Type{"service": reflect.TypeFor[ServiceDetailData]()}

// TestOwedFieldsAreServed: an owed answer field is still served, so the
// rename that drops it fails here until its owed entry is deleted (product
// review #706, section 3).
func TestOwedFieldsAreServed(t *testing.T) {
	for _, r := range glossary.Rows() {
		for _, o := range r.Owed {
			answer, field, ok := strings.Cut(o.Name, ".")
			if !ok || strings.Contains(o.Name, " ") {
				continue // a command, tool or kind: its surface's inventory test holds it
			}
			typ, known := ownedAnswers[answer]
			if !known {
				t.Errorf("%s owes %s: no fleet answer %q (ownedAnswers)", r.ID, o.Name, answer)
				continue
			}
			if !servesField(typ, field) {
				t.Errorf("%s owes %s: %s serves no %q any more; delete the owed entry", r.ID, o.Name, typ.Name(), field)
			}
		}
	}
}

func servesField(typ reflect.Type, name string) bool {
	for f := range typ.Fields() {
		if tag, _, _ := strings.Cut(f.Tag.Get("json"), ","); tag == name {
			return true
		}
	}
	return false
}
