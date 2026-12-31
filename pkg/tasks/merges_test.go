package tasks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestAliasesLiveOneRelease (product review #706, D10): a merged command
// or flag stays a hidden alias for exactly one release. Its row names the
// newest published release when it was made (Since); the alias ships in
// the next release, so the final gate (PACTO_WAVE_FINAL=1) of any release
// cut after a newer one was published fails while the row is left.
func TestAliasesLiveOneRelease(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "release", "release-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Units map[string]struct{ Version string } `json:"units"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	published := manifest.Units["cli"].Version
	if published == "" {
		t.Fatal("release-manifest.json names no cli version")
	}
	final := os.Getenv("PACTO_WAVE_FINAL") == "1"
	expired := func(what, since string) {
		t.Helper()
		if since == "" {
			t.Errorf("%s names no Since release", what)
		} else if final && since != published {
			t.Errorf("%s was made after %s and shipped in the release after it; %s is published, so remove it (D10)", what, since, published)
		}
	}
	for _, m := range Merges {
		expired("the alias pacto "+m.Old, m.Since)
	}
	if len(FlagMerges) > 0 {
		expired("the flag aliases FlagMerges", mergedInReleaseC)
	}
}
