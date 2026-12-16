package orgfleet

import (
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/validation"
)

// TestShowcaseValid: every published revision of Showcase and Second, with its SPIFFE
// identity and its configurations, is a valid contract.
func TestShowcaseValid(t *testing.T) {
	for _, name := range []string{Showcase, Second} {
		s, _ := ByName(name)
		for _, v := range s.Versions() {
			b, _, err := s.Bundle(v, GoldenDigest, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if r := validation.Validate(b.Contract, b.RawYAML, b.FS); !r.IsValid() {
				t.Errorf("%s %s: %v", name, v, r.Errors)
			}
		}
	}
}

// TestSummaryWords: a new version says "the chargebacks service", never
// "chargebacks service service"; a published version keeps its words.
func TestSummaryWords(t *testing.T) {
	s, _ := ByName("chargebacks-service")
	for v, want := range map[string]string{s.Version(0): "The chargebacks service service of the payments domain", s.Version(2): "The chargebacks service of the payments domain"} {
		b, _, err := s.Bundle(v, "", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if got := b.Contract.Service.Summary; got != want {
			t.Errorf("%s: summary %q, want %q", v, got, want)
		}
	}
}
