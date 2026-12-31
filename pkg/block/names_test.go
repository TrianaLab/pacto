package block

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/glossary"
)

// TestEveryKindIsNamed: every block kind is some glossary row's kind
// (pkg/glossary/names.yaml), so a new kind names its concept before it
// ships (product review #706, C1).
func TestEveryKindIsNamed(t *testing.T) {
	named := glossary.Names(func(r glossary.Row) []string { return r.Kinds })
	for _, k := range Kinds() {
		if !named[string(k.Kind)] {
			t.Errorf("block kind %q is no glossary row's kind (pkg/glossary/names.yaml)", k.Kind)
		}
	}
}
