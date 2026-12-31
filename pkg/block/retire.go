package block

import (
	"cmp"
	"context"
	"maps"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// PartRemoval is what a service plan proposes when it drops a head no use
// still needs: the parts only that head used, which the plan keeps. The
// plan never removes them itself: a person plans again without them.
type PartRemoval struct {
	Heading        string   `json:"heading"`
	Configurations []string `json:"configurations"`
}

// removedHeads sets p.RemoveParts when the service plan p drops a
// configuration of the head contract was whose interface serves a name and
// no use (users, read without error) still needs a name it served: the
// parts only it headed (PartsOf over was's needs) that p keeps. A dropped
// head some use still needs is usersBehind's BlockInUse instead.
// ponytail: the first such head by name; a plan dropping two heads at once
// proposes the second's parts on the next plan.
func (k *Kernel) removedHeads(ctx context.Context, p *Plan, was, now *contract.Contract, users []Use, usersErr error) {
	if usersErr != nil {
		return
	}
	kept := map[string]bool{}
	for _, cfg := range now.Configurations {
		kept[cfg.Name] = true
	}
	parts := PartsOf(k.needsOf(ctx, was), was.Configurations)
	for _, head := range was.Configurations {
		served := k.interfaceOf(ctx, head.Ref).Serves
		if kept[head.Name] || len(served) == 0 || slices.ContainsFunc(users, func(u Use) bool {
			return u.Via != "" && slices.ContainsFunc(served, func(s contract.InterfaceServe) bool { return s.Name == u.Serves })
		}) {
			continue
		}
		var only []string
		for _, part := range slices.Sorted(maps.Keys(parts.Head)) {
			if parts.Head[part] == head.Name && kept[part] {
				only = append(only, part)
			}
		}
		if only != nil {
			p.RemoveParts = &PartRemoval{Heading: "Remove the " + k.title(ctx, head) + " and the parts only it uses", Configurations: only}
			return
		}
	}
}

// needsOf maps each configuration of c to the sibling configurations the
// needs (schemax.SlotNeed) of its offering's schema name in its values.
// ponytail: adapter extension needs are left out, as the kernel reads no
// adapter schema here; the provision plan's PartOf reads them.
func (k *Kernel) needsOf(ctx context.Context, c *contract.Contract) map[string][]string {
	names := map[string]bool{}
	for _, cfg := range c.Configurations {
		names[cfg.Name] = true
	}
	needs := map[string][]string{}
	for _, cfg := range c.Configurations {
		needs[cfg.Name] = nil
		b, _ := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(cfg.Ref))) // unread: no slots, so no needs
		for _, s := range schemax.Slots(b.Params) {
			if v, _ := s.Value(cfg.Values).(string); s.Kind == schemax.SlotNeed && names[v] && v != cfg.Name {
				needs[cfg.Name] = append(needs[cfg.Name], v)
			}
		}
	}
	return needs
}

// title is the title of the schema of the offering cfg configures (the
// "LGTM stack"), else cfg's name.
func (k *Kernel) title(ctx context.Context, cfg contract.Configuration) string {
	b, _ := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(cfg.Ref)))
	t, _ := b.Params["title"].(string)
	return cmp.Or(t, cfg.Name)
}
