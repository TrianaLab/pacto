package fleet

import (
	"errors"
	"io/fs"
	"testing"
)

// TestCanonicalReadsWhatItHas: an inferred service is never an interface
// or adapter row, a ref with no digest names no revision and a revision
// with no bundle binds nothing.
func TestCanonicalReadsWhatItHas(t *testing.T) {
	q := NewQuery(&FleetSnapshot{Services: map[ServiceKey]*ServiceRecord{"x": {Key: "x", Declaration: DeclarationInferred}}, Revisions: map[RevisionKey]*ContractRevision{}})
	if refs := q.canonicalListRefs(KindAdapter); len(refs) != 0 {
		t.Errorf("an inferred service listed: %+v", refs)
	}
	if q.revisionAt("oci://registry.acme.io/x:1.0.0") != nil {
		t.Error("a tag names a revision")
	}
	if _, err := bindingOf(&ContractRevision{}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a revision with no bundle: %v", err)
	}
}
