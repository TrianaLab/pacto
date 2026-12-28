package starter

import "testing"

// TestEntries: every catalog line is one entry, read with its kind and version.
func TestEntries(t *testing.T) {
	es := Entries()
	if len(es) == 0 {
		t.Fatal("no entry read from catalog.yaml")
	}
	for _, e := range es {
		if e.Name == "" || e.Kind == "" || e.Version == "" {
			t.Errorf("entry %+v", e)
		}
	}
}
