package validation

import (
	"fmt"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// OfferingClaimRefusals refuses, with OfferingClaimsDirectly, each
// configuration with a ref of c, an offering: an offering names what it
// needs in its core (x-pacto-dependency) and the service that uses it makes
// the claims. Nil for a contract that is no offering.
func OfferingClaimRefusals(c *contract.Contract) []refusal.Refusal {
	if c.Service.Offering == "" {
		return nil
	}
	var out []refusal.Refusal
	for i, cfg := range c.Configurations {
		if cfg.Ref == "" {
			continue
		}
		at := fmt.Sprintf("configurations[%d].ref", i)
		out = append(out, *refusal.New(refusal.OfferingClaimsDirectly, at, "the offering "+c.Service.Name+" claims "+cfg.Ref+" directly in configuration "+cfg.Name).
			WithCLI("move the ref into a core field with x-pacto-dependency and remove configurations[" + fmt.Sprint(i) + "].ref"))
	}
	return out
}
