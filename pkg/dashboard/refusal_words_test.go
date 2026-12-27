package dashboard

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// refusalWordsFile is the answer GET /api/refusal-words serves, as the
// frontend's unit run reads it (src/test-setup.ts seeds the served words
// from it, the way a page reads them once).
const refusalWordsFile = "frontend/src/app/data/refusal-words.fixtures.json"

// TestRefusalWordsRoute (R15-fields): GET /api/refusal-words serves the
// person's words of the refusal catalog, the same refusal.Persons MCP
// serves in pacto://refusals, and the unit run's copy is that answer.
// PACTO_UPDATE_REFUSAL_WORDS=1 rewrites it.
func TestRefusalWordsRoute(t *testing.T) {
	base := blockHost(t, true)
	var out RefusalWords
	getJSON(t, base+"/api/refusal-words", http.StatusOK, &out)
	if !slices.Equal(out.Codes, refusal.Persons()) || len(out.Codes) == 0 {
		t.Fatalf("words %+v", out)
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	b = append(b, '\n')
	if os.Getenv("PACTO_UPDATE_REFUSAL_WORDS") == "1" {
		if err := os.WriteFile(refusalWordsFile, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if want, err := os.ReadFile(refusalWordsFile); err != nil || string(want) != string(b) {
		t.Fatalf("%s is stale; run PACTO_UPDATE_REFUSAL_WORDS=1 go test ./pkg/dashboard -run TestRefusalWordsRoute (%v)", refusalWordsFile, err)
	}
}
