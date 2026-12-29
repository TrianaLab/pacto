package block

import (
	"context"
	"maps"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/prereq"
)

// planSays sets what service plan p does in plain sentences, from the plan
// alone (review-from-plan): the service it creates, with its owner and
// whether it runs a workload; each configuration it adds to its published
// head, with the offering it claims; what each head uses (Parts); and the
// golden path it starts offering. A Review states these and nothing else.
func (k *Kernel) planSays(ctx context.Context, p *Plan) {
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
