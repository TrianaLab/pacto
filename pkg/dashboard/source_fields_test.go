package dashboard

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// sourceFieldsFile is the dashboard's copy of what each source type's schema
// says of its fields (block.SourceFields): the Connect form names a field by
// the label the source check names it by, from here, never from a list of
// its own (R15-forms).
const sourceFieldsFile = "frontend/src/lib/generated/source-fields.json"

// TestSourceFieldsMirror fails when a source schema's labels change and the
// dashboard's copy does not; UPDATE_SOURCE_FIELDS=1 writes the copy again.
func TestSourceFieldsMirror(t *testing.T) {
	b, err := json.MarshalIndent(block.SourceFields(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	if os.Getenv("UPDATE_SOURCE_FIELDS") == "1" {
		if err := os.WriteFile(sourceFieldsFile, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(sourceFieldsFile)
	if err != nil || !bytes.Equal(got, b) {
		t.Fatalf("%s is not block.SourceFields: run UPDATE_SOURCE_FIELDS=1 go test ./pkg/dashboard -run TestSourceFieldsMirror (%v)", sourceFieldsFile, err)
	}
}
