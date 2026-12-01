package dashboard

import (
	"fmt"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// pullRequestCodes are the refusals of opening a repository pull request
// (pacto block publish --pr), which only the CLI does: the dashboard never opens
// one (513 D7), so DeclareRefusal never carries them.
var pullRequestCodes = []refusal.Code{refusal.RepositoryUnknown, refusal.RepositoryUnconfirmed, refusal.GitHostUnknown,
	refusal.GitTokenMissing, refusal.PullRequestFailed, refusal.PullRequestNeedsLocalToken}

// refusalComponents are the named refusal components and the codes each may
// carry: every refusal, notes (family info) left out.
func refusalComponents() map[string][]any {
	var all, declare []any
	for _, e := range refusal.Catalog() {
		if e.Family == refusal.FamilyInfo {
			continue
		}
		all = append(all, string(e.Code))
		if !slices.Contains(pullRequestCodes, e.Code) {
			declare = append(declare, string(e.Code))
		}
	}
	return map[string][]any{"DeclareRefusal": declare, "AcceptRefusal": all, "CreateServiceRefusal": all, "PublishRefusal": all}
}

// publishRefusalCatalog sets the catalog's codes as the enum of the code
// property of every named refusal component api registered. A component
// missing is named in the error: a live host registers only the operations
// it serves, so only the full export must hold every one.
func publishRefusalCatalog(api huma.API) error {
	schemas := api.OpenAPI().Components.Schemas.Map()
	var missing []string
	for name, codes := range refusalComponents() {
		s := schemas[name]
		if s == nil || s.Properties["code"] == nil {
			missing = append(missing, name)
			continue
		}
		code := s.Properties["code"]
		code.Enum = codes
		if !strings.Contains(code.Description, refusal.CatalogVersion) {
			code.Description = strings.TrimSpace(code.Description + " A code from " + refusal.CatalogVersion + ", described in docs/refusal-reference.md.")
		}
	}
	if missing != nil {
		slices.Sort(missing)
		return fmt.Errorf("refusal components not registered: %v", missing)
	}
	return nil
}
