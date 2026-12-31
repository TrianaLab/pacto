package block

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/prereq"
)

// planSays sets what service plan p does in plain sentences, from the plan
// alone (review-from-plan): the service it creates, with its owner and
// whether it runs a workload; each configuration it adds to its published
// head, with the offering it claims; what each head uses (Parts); and the
// golden path it starts offering. A Review states these and nothing else.
func (k *Kernel) planSays(ctx context.Context, p *Plan) {
	if p.Kind == KindOffering {
		k.composedSays(ctx, p)
	}
	if p.Kind != KindService {
		return
	}
	c, head := declaredContract(*p), k.headContract(ctx, *p)
	if head == nil {
		said := "Create " + c.Service.Name
		if t := c.Service.Owner.Team; t != "" {
			said += ", owned by " + t
		}
		if c.Workload == "" && len(c.Interfaces) == 0 {
			said += ", a service that runs no workload"
		}
		p.Says = append(p.Says, said)
		head = &contract.Contract{}
	}
	for _, cfg := range c.Configurations {
		if slices.ContainsFunc(head.Configurations, func(h contract.Configuration) bool { return h.Name == cfg.Name }) {
			continue
		}
		said := "Add " + cfg.Name
		if o := prereq.OfferingOfRef(cfg.Ref); o != "" && o != cfg.Name {
			said += ", " + withArticle(o)
		}
		if len(cfg.Values) > 0 {
			said += ", with the values it sets"
		}
		p.Says = append(p.Says, said)
	}
	for _, h := range slices.Sorted(maps.Keys(p.Parts)) {
		for _, part := range p.Parts[h] {
			p.Says = append(p.Says, h+" uses "+part)
		}
	}
	if c.Service.Template != nil && head.Service.Template == nil {
		p.Says = append(p.Says, "Offer "+c.Service.Name+" to teams: a new service starts from it as a golden path")
	}
}

// composedSays sets what the plan p of a composed offering (D3) does: the
// offering it creates, with its owner, or the one whose parts it changes,
// then each part with the offering it claims, whether the composer set
// values on it and the fields teams fill. Any other offering plan says
// nothing here.
func (k *Kernel) composedSays(ctx context.Context, p *Plan) {
	c := declaredContract(*p)
	if len(c.Service.Parts) == 0 {
		return
	}
	said := "Change the parts of " + c.Service.Name
	if k.headContract(ctx, *p) == nil {
		said = "Create " + c.Service.Name
		if t := c.Service.Owner.Team; t != "" {
			said += ", owned by " + t
		}
		said += ", one offering teams request for its parts"
	}
	p.Says = append(p.Says, said)
	for _, part := range c.Service.Parts {
		said := "Part " + part.Name
		if o := prereq.OfferingOfRef(part.Ref); o != "" && o != part.Name {
			said += ", " + withArticle(o)
		}
		if len(part.Values) > 0 {
			said += ", with the values it sets"
		}
		if len(part.Open) > 0 {
			said += "; teams fill " + strings.Join(part.Open, ", ")
		}
		p.Says = append(p.Says, said)
	}
}
