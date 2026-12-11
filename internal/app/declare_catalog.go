package app

import (
	"context"
	"strings"

	"github.com/trianalab/pacto/v4/internal/fleetsrc"
	"github.com/trianalab/pacto/v4/pkg/backstage"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// CatalogProposals are the owner and domain the Backstage catalog at baseURL
// reports for the workload name: the service fields its declaration
// proposes, as the dashboard proposes them from its own catalog source. A
// catalog that names the workload in no record, or in more than one,
// proposes nothing.
func (s *Service) CatalogProposals(ctx context.Context, baseURL, token, name string) ([]ProposedField, error) {
	src, err := fleetsrc.NewBackstageSource(backstage.SourceKind, baseURL, token, s.env().now)
	if err != nil {
		return nil, refusal.New(refusal.TemplateCatalogUnset, "--backstage-url", err.Error())
	}
	col, _ := src.Collect(ctx) // ponytail: Collect never fails; its state says why
	if st := col.State; st.Status == fleet.SourceUnavailable {
		return nil, refusal.New(refusal.TemplateCatalogUnavailable, "--backstage-url", "the catalog at "+baseURL+" could not be read: "+st.Error.Message)
	}
	var hit []fleet.RawServiceFact
	for _, f := range col.ServiceFacts {
		if !f.Exported && strings.EqualFold(f.Name, name) {
			hit = append(hit, f)
		}
	}
	if len(hit) != 1 {
		return nil, nil
	}
	f, where := hit[0], strings.TrimSpace(src.ID()+" "+hit[0].Entity)
	var out []ProposedField
	if k := f.Owner.KeyString(); k != "" {
		out = append(out, ProposedField{Field: fieldOwner, Value: k, Source: where})
	}
	if f.BusinessDomain != "" {
		out = append(out, ProposedField{Field: fieldDomain, Value: f.BusinessDomain, Source: where})
	}
	return out, nil
}
