package validation

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/evidence"
)

// R13-16 (RC21): a finding's sentence never carries a bare vocabulary value ("its port answers as other"). Every Protocol
// the evidence vocabulary declares reads in words, so a new value cannot reach a person raw.
func TestProtocolWordsCoverEveryProtocol(t *testing.T) {
	src, err := os.ReadFile("../evidence/facts.go")
	if err != nil {
		t.Fatal(err)
	}
	vals := regexp.MustCompile(`Protocol[A-Za-z0-9]+\s+Protocol\s*=\s*"([^"]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(vals) < 4 {
		t.Fatalf("read %d protocol values from facts.go, want at least 4", len(vals))
	}
	for _, v := range vals {
		w := protocolWords(evidence.Protocol(v[1]))
		if w == "" || strings.Contains(w, "unrecognised") || regexp.MustCompile(`\b`+regexp.QuoteMeta(v[1])+`\b`).MatchString(w) {
			t.Errorf("protocol %q reads %q: want words, never the bare value", v[1], w)
		}
	}
}
