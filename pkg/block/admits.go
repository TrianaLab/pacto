package block

import (
	"context"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// Admit is an allow-list entry a service plan adds: the entry as written
// (ParseAllowEntry) and the service it admits, <domain>/<service>, the
// label a consumer of that service reads as (fleet UseConsumer.Label).
type Admit struct {
	Entry  string `json:"entry" doc:"The allow-list entry the change adds, <domain>/<service> or <domain>/<service>@<environment>"`
	Admits string `json:"admits" doc:"The service the entry admits, <domain>/<service>: the label of a service that sends here"`
}

// planAdmits sets the allow-list entries service plan p adds: each entry
// of an allow list its configurations' interfaces serve through
// (serves[].allow) that its published head does not hold.
func (k *Kernel) planAdmits(ctx context.Context, p *Plan) {
	if p.Kind != KindService {
		return
	}
	was := k.allowEntries(ctx, k.headContract(ctx, *p))
	for _, e := range k.allowEntries(ctx, declaredContract(*p)) {
		if !slices.Contains(was, e) {
			a, _ := ParseAllowEntry(e) // allowEntries keeps the entries that parse
			p.Admits = append(p.Admits, Admit{Entry: e, Admits: a.Domain + "/" + a.Service})
		}
	}
}

// allowEntries are the entries, sorted and once each, of every allow list
// c's configurations (nil: none) set for a name their interface serves;
// an entry that does not parse admits nobody and is left out.
func (k *Kernel) allowEntries(ctx context.Context, c *contract.Contract) []string {
	if c == nil {
		return nil
	}
	var out []string
	for _, cfg := range c.Configurations {
		for _, sv := range k.interfaceOf(ctx, cfg.Ref).Serves {
			if sv.Allow == "" || sv.Allow == contract.ServeAllowAny {
				continue
			}
			list, _ := valueAt(cfg.Values, strings.Split(sv.Allow, "."))
			items, _ := list.([]any)
			for _, item := range items {
				if s, _ := item.(string); s != "" {
					if _, err := ParseAllowEntry(s); err == nil {
						out = append(out, s)
					}
				}
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
