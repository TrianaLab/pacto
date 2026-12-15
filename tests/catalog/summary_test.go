package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/catalogpack"
)

// TestOfferingSummariesInPlainWords: an offering's summary is the first line a
// newcomer reads on its card in the builder's Add list and on Offerings, so it
// says what the service gets, never which tool provides it (cold test 3 M1);
// the adapter names the tool. The cache says when to pick it (M3).
func TestOfferingSummariesInPlainWords(t *testing.T) {
	jargon := regexp.MustCompile(`(?i)velero|\bcsi\b|external-dns|cert-manager|gateway api|valkey|nats|jetstream|kserve|gvisor|kata|openbao|external secrets|opentelemetry operator|\botlp\b|seaweedfs`)
	summary := regexp.MustCompile(`(?m)^  summary: (.+)$`)
	for _, e := range entries(source(t), catalogpack.KindOffering) {
		b, err := os.ReadFile(filepath.Join(tree, e.Path, "pacto.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		m := summary.FindSubmatch(b)
		if m == nil {
			t.Errorf("%s: no summary", e.Name)
			continue
		}
		if w := jargon.Find(m[1]); w != nil {
			t.Errorf("%s: its summary names %q: %s", e.Name, w, m[1])
		}
		if e.Name == "cache" && !strings.Contains(strings.ToLower(string(m[1])), "recommended") {
			t.Errorf("cache: its summary says nothing about when to pick it: %s", m[1])
		}
	}
}
