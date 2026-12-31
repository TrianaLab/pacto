package block

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// Need is one need (schemax.SlotNeed) of an offering's schema: the core
// path it is set at, the offering a sibling configuration there provides
// and whether the schema requires it.
type Need struct {
	Path     string `json:"path" doc:"The configuration field the need is set at"`
	Offering string `json:"offering" doc:"The offering a sibling configuration there provides"`
	Required bool   `json:"required,omitempty" doc:"The schema requires it"`
}

// EmptySlot is a required need a configuration of a service plan leaves
// unset: the configuration, the path, the offering it needs and the call
// that fills it.
type EmptySlot struct {
	Configuration string        `json:"configuration"`
	Path          string        `json:"path"`
	Needs         string        `json:"needs"`
	Next          *refusal.Call `json:"next,omitempty"`
}

// Summary is a block's summary as every surface answers it: the needs of
// its schema, the names its interface serves, the rows they read as and
// what an instance costs per environment.
type Summary struct {
	Needs  []Need
	Serves []contract.InterfaceServe
	Rows   []string
	Cost   map[string]producer.CostSummary
}

// Summary is b's summary, the one composition of its needs, its serves,
// the rows they read as (SummaryRows) and its cost (costOf) that the CLI,
// MCP and the dashboard answer.
func (k *Kernel) Summary(ctx context.Context, b Block) Summary {
	needs, serves := k.needsAndServes(ctx, b)
	return Summary{Needs: needs, Serves: serves, Rows: SummaryRows(NeedOfferings(needs), serves), Cost: k.costOf(ctx, b)}
}

// AnyEnvironment is the Summary.Cost key of every environment no override
// of the offering's producers file names.
const AnyEnvironment = "*"

// costOf is what an instance of b costs per environment, each read through
// producer.Cost.Summary and nowhere else: an adapter's own cost (in
// AnyEnvironment), an implementing offering's the Summary of the adapter
// each environment binds (per class when its classes bind different
// adapters; an adapter that does not read is unknown) and a producer
// offering's own cost in each environment it names. nil for a block with
// no producers file.
func (k *Kernel) costOf(ctx context.Context, b Block) map[string]producer.CostSummary {
	data, ok := b.Files[ProducersFile]
	if !ok {
		return nil
	}
	pb, err := producer.ParseBinding(data)
	if err != nil {
		return nil
	}
	today := time.Now()
	if !pb.Implementing() {
		envs := slices.Collect(maps.Keys(pb.Producers))
		if len(envs) == 0 {
			envs = []string{AnyEnvironment}
		}
		out := map[string]producer.CostSummary{}
		for _, env := range envs {
			out[env] = pb.Cost.Summary(today)
		}
		return out
	}
	read := map[string]producer.CostSummary{}
	return OfferingCost(b.Files, pb, func(ref string) producer.CostSummary {
		if s, done := read[ref]; done {
			return s
		}
		s := producer.Cost{}.Summary(today)
		if ab, re := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(ref))); re == nil {
			if abp, err := producer.ParseBinding(ab.Files[ProducersFile]); err == nil {
				s = abp.Cost.Summary(today)
			}
		}
		read[ref] = s
		return s
	})
}

// OfferingCost is what an instance of the implementing offering (files,
// its producers file pb) costs per environment (AnyEnvironment for every
// environment no override names): the summary adapterCost gives the
// adapter each environment binds, per class when its classes bind
// different adapters (producer.ByClass). The one rule block get's summary
// and the fleet's offering rows price an offering by.
func OfferingCost(files map[string][]byte, pb producer.Binding, adapterCost func(ref string) producer.CostSummary) map[string]producer.CostSummary {
	classes := offeringClasses(files)
	if len(classes) == 0 {
		classes = slices.DeleteFunc(bindingClasses(pb), func(c string) bool { return c == "" })
	}
	if len(classes) == 0 {
		classes = []string{producer.DefaultClass}
	}
	out := map[string]producer.CostSummary{}
	for _, env := range append(slices.Collect(maps.Keys(pb.Adapters)), AnyEnvironment) {
		by := map[string]string{}
		for _, c := range classes {
			by[c], _ = pb.AdapterFor(env, c) // AnyEnvironment names no override: the defaults
		}
		refs := slices.Compact(slices.Sorted(maps.Values(by)))
		if len(refs) == 1 {
			out[env] = adapterCost(refs[0])
			continue
		}
		bound := map[string]producer.CostSummary{}
		for c, ref := range by {
			bound[c] = adapterCost(ref)
		}
		out[env] = producer.ByClass(bound)
	}
	return out
}

// needsAndServes are the needs of b's schema and the names its interface
// serves (b's own, or the one the offering b implements), each nil for
// none.
func (k *Kernel) needsAndServes(ctx context.Context, b Block) ([]Need, []contract.InterfaceServe) {
	var needs []Need
	for _, s := range schemax.Slots(b.Params) {
		if s.Kind == schemax.SlotNeed {
			needs = append(needs, Need{Path: s.Path, Offering: s.Offering, Required: s.Required})
		}
	}
	c, r := ContractOf(b)
	switch {
	case r != nil:
		return needs, nil
	case c.Interface != nil:
		return needs, c.Interface.Serves
	case c.Service.Implements != nil:
		return needs, k.interfaceOf(ctx, c.Service.Implements.Ref).Serves
	}
	return needs, nil
}

// planSlots sets the parts (head -> its parts, PartsOf) and the empty
// required needs of the service plan p.
func (k *Kernel) planSlots(ctx context.Context, p *Plan) {
	if !writesService(*p) {
		return
	}
	c := declaredContract(*p)
	for part, head := range PartsOf(k.needsOf(ctx, c)).Head {
		if p.Parts == nil {
			p.Parts = map[string][]string{}
		}
		p.Parts[head] = append(p.Parts[head], part)
	}
	for _, parts := range p.Parts {
		slices.Sort(parts)
	}
	offerings, filled := map[string]string{}, map[string]bool{}
	for _, cfg := range c.Configurations {
		b, _ := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(cfg.Ref))) // unread: no slots
		offerings[cfg.Name] = b.Name
		for _, s := range schemax.Slots(b.Params) {
			if v, _ := s.Value(cfg.Values).(string); s.Kind == schemax.SlotNeed && v != "" {
				filled[v] = true
			}
		}
	}
	for _, cfg := range c.Configurations {
		b, _ := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(cfg.Ref)))
		for _, s := range schemax.Slots(b.Params) {
			if v, _ := s.Value(cfg.Values).(string); s.Kind != schemax.SlotNeed || !s.Required || v != "" {
				continue
			}
			p.Slots = append(p.Slots, EmptySlot{Configuration: cfg.Name, Path: s.Path, Needs: s.Offering,
				Next: k.fillNext(ctx, *p, cfg.Name, s, offerings, filled)})
		}
	}
}

// fillNext is the call that fills the need s of configuration cfg: set it
// to a sibling of its offering nothing needs yet (offerings by name,
// filled the siblings a need names), else add a configuration of the
// offering, named after it (or after cfg and the path when that name is
// taken), at the newest version the service's registry holds.
func (k *Kernel) fillNext(ctx context.Context, p Plan, cfg string, s schemax.Slot, offerings map[string]string, filled map[string]bool) *refusal.Call {
	set := cfg + "." + s.Path + "="
	for _, name := range slices.Sorted(maps.Keys(offerings)) {
		if offerings[name] == s.Offering && name != cfg && !filled[name] {
			return &refusal.Call{Set: set + name}
		}
	}
	name := s.Offering
	if _, taken := offerings[name]; taken {
		name = cfg + "-" + strings.ReplaceAll(s.Path, ".", "-")
	}
	return &refusal.Call{AddConfigurationRefs: name + "=" + k.offeringRef(ctx, serviceRegistry(p), s.Offering), Set: set + name}
}

// offeringRef is the pinned reference of the newest version of offering
// in registry, "<offering ref>" when the registry holds none.
func (k *Kernel) offeringRef(ctx context.Context, registry, offering string) string {
	repo := repoOf(KindOffering, registry, offering)
	if k.o.Registry == nil {
		return "<" + offering + " ref>"
	}
	if head, err := k.o.Registry.Head(ctx, repo); err == nil && head != "" {
		if b, r := k.resolve(ctx, Ref{Repo: repo, Digest: head}); r == nil {
			return contract.OCIScheme + b.Ref.String()
		}
	}
	return "<" + offering + " ref>"
}
