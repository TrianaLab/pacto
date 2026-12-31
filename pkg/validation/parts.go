package validation

import (
	"fmt"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
)

// validateParts checks service.parts (pactoVersion 2.6, D3): each part of
// a composed offering is named once. The schema holds the rest (two or
// more parts, each pinned, never beside implements).
func validateParts(c *contract.Contract, result *ValidationResult) {
	seen := map[string]int{}
	for i, p := range c.Service.Parts {
		if prev, ok := seen[p.Name]; ok {
			result.AddError(fmt.Sprintf("service.parts[%d].name", i), string(finding.CodeDuplicatePartName),
				fmt.Sprintf("part %q is already listed at service.parts[%d]", p.Name, prev))
			continue
		}
		seen[p.Name] = i
	}
}
