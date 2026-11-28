package block

import (
	"fmt"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// ProfilePlatform is the installation profile under which an offering
// reference that names no digest is refused rather than warned about.
// ponytail: the profile is still spelled idp; the rename to platform
// changes this one constant.
const ProfilePlatform = "idp"

// UnpinnedOfferings is OfferingRefNotPinned for each configuration of c
// whose registry reference resolved (refs) to an offering and names no
// digest, and for each dependency whose registry reference names that
// offering's repository with no digest. refused says f's profile is
// ProfilePlatform, which refuses them; under any other profile, or none
// read, they warn.
func UnpinnedOfferings(c *contract.Contract, refs validation.ConfigRefs, f Facts) (found []refusal.Refusal, refused bool) {
	offerings := map[string]string{} // repository -> offering
	for i, cfg := range c.Configurations {
		r := refs[cfg.Name]
		repo, digest, ok := registryRef(cfg.Ref)
		if !ok || r.Offering == nil || r.Offering.Service.Offering == "" {
			continue
		}
		slug := r.Offering.Service.Offering
		offerings[repo] = slug
		if digest == "" {
			found = append(found, *refusal.New(refusal.OfferingRefNotPinned, fmt.Sprintf("configurations[%d].ref", i),
				"configuration "+cfg.Name+" names offering "+slug+" by "+cfg.Ref+", which pins no digest"))
		}
	}
	for i, d := range c.Dependencies {
		repo, digest, ok := registryRef(d.Ref)
		if slug := offerings[repo]; ok && slug != "" && digest == "" {
			found = append(found, *refusal.New(refusal.OfferingRefNotPinned, fmt.Sprintf("dependencies[%d].ref", i),
				"dependency "+d.Name+" names offering "+slug+" by "+d.Ref+", which pins no digest"))
		}
	}
	return found, f.Profile == ProfilePlatform
}

// registryRef is ref's repository and digest when it is a registry
// reference.
func registryRef(ref string) (repo, digest string, ok bool) {
	if !strings.HasPrefix(ref, contract.OCIScheme) {
		return "", "", false
	}
	repo, _, digest = contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	return repo, digest, true
}
