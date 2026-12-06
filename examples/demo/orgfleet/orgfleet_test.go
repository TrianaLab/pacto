package orgfleet

import (
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/validation"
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
