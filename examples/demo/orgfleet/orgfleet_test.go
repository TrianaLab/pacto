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

// TestSummaryNamesServiceOnce: a service named for what it is (chargebacks-service) reads "The chargebacks service",
// never "service service" (cold test 4, C19).
func TestSummaryNamesServiceOnce(t *testing.T) {
	s := Service{Name: "chargebacks-service", Domain: "payments"}
	b, _, err := s.Bundle("1.0.0", "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Contract.Service.Summary; got != "The chargebacks service of the payments domain" {
		t.Errorf("summary %q", got)
	}
}
