package fleet

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// ConfigurationSlots are the needs and uses (schemax.Slots) of rev's
// configuration named configuration, read from its schema or the one its
// ref selects; for the core with no slot of its own, the slots of the first
// adapter, by binding path, whose extensions declare any. unread says why
// the schema could not be read, with nil slots.
func ConfigurationSlots(snap *FleetSnapshot, rev *ContractRevision, configuration string) (slots []schemax.Slot, unread string) {
	i := slices.IndexFunc(rev.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == configuration })
	if i < 0 {
		return nil, "the revision declares no configuration " + configuration
	}
	data, path, unread := configurationSchema(snap, rev, rev.Contract.Configurations[i])
	if unread != "" {
		return nil, unread
	}
	doc, err := schemax.Parse(data, path)
	if err != nil {
		return nil, "the schema " + path + " does not parse: " + err.Error()
	}
	slots = schemax.Slots(doc)
	if slots == nil && configuration == contract.CoreConfiguration {
		slots = adapterSlots(snap, rev, func(_ map[string]any, s []schemax.Slot) []schemax.Slot { return s })
	}
	return slots, ""
}

// configurationSchema is the schema file of rev's configuration cfg, and
// its path: its own, or the one its ref selects. unread says why it could
// not be read.
func configurationSchema(snap *FleetSnapshot, rev *ContractRevision, cfg contract.Configuration) (data []byte, path, unread string) {
	from, path := rev, cfg.Schema
	if cfg.Ref != "" {
		from, path = refSchemaFile(snap, rev, cfg.Name)
	}
	if from == nil {
		return nil, "", "the configuration ref does not resolve to a readable schema"
	}
	data, unread = readBundleFile(from, path, maxSchemaBytes)
	return data, path, unread
}

// revisionUseEdges builds a service reference per use (schemax.Slots) a
// configuration of rev sets: to the service the value names in rev's
// domain, Via "<configuration>.<path>", with the cluster of a target of
// the consumer running rev. A value that does not parse makes no edge (the
// kernel refuses it); a service the fleet does not hold, an unresolved one.
// ponytail: only configurations that set values through a ref are read,
// one schema per configuration per revision.
func revisionUseEdges(snap *FleetSnapshot, rk RevisionKey, rev *ContractRevision) []Relationship {
	var out []Relationship
	domain, _ := ParseServiceKey(rev.ServiceKey)
	for _, cfg := range rev.Contract.Configurations {
		if cfg.Ref == "" || len(cfg.Values) == 0 {
			continue
		}
		slots, _ := ConfigurationSlots(snap, rev, cfg.Name)
		for _, s := range slots {
			v, set := s.Value(cfg.Values).(string)
			u, err := block.ParseUseValue(v)
			if s.Kind != schemax.SlotUse || !set || err != nil {
				continue
			}
			rel := Relationship{FromService: rev.ServiceKey, FromRevision: rk, To: u.Service, Type: RelationshipServiceRef,
				Provenance: ProvenanceDeclared, Via: cfg.Name + "." + s.Path, Cluster: consumerCluster(snap, rev.ServiceKey, rk)}
			if to := NewServiceKeyDomain(domain, u.Service); snap.Services[to] != nil {
				rel.Resolved, rel.ToService = true, to
				indexConsumption(snap, rk, rev.ServiceKey, to)
			} else {
				rel.Reason = "the fleet holds no service " + u.Service + " in " + cmp.Or(domain, "the default domain")
			}
			out = append(out, rel)
		}
	}
	return out
}

// consumerCluster is the cluster of the first target of service, by key,
// that reports one, preferring a target running revision rk; "" when none
// does.
func consumerCluster(snap *FleetSnapshot, service ServiceKey, rk RevisionKey) string {
	first := ""
	for _, tk := range slices.Sorted(slices.Values(snap.Services[service].Targets)) {
		t := snap.Targets[tk]
		if t == nil || t.Cluster == "" {
			continue
		}
		if t.ContractRevision == rk {
			return t.Cluster
		}
		first = cmp.Or(first, t.Cluster)
	}
	return first
}

// UsedName is what the service reference rel uses: the served name of the
// slot its Via names and the configuration its value names ("" for any).
// unread says why it could not be read.
func UsedName(snap *FleetSnapshot, rel Relationship) (serves, configuration, unread string) {
	rev := snap.Revisions[rel.FromRevision]
	cfgName, path, _ := strings.Cut(rel.Via, ".")
	if rev == nil || rev.Contract == nil {
		return "", "", "the consumer's revision was not read"
	}
	slots, unread := ConfigurationSlots(snap, rev, cfgName)
	i := slices.IndexFunc(slots, func(s schemax.Slot) bool { return s.Path == path && s.Kind == schemax.SlotUse })
	if i < 0 {
		return "", "", cmp.Or(unread, "the configuration "+cfgName+" sets no use at "+path)
	}
	j := slices.IndexFunc(rev.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == cfgName })
	v, _ := slots[i].Value(rev.Contract.Configurations[j].Values).(string)
	u, _ := block.ParseUseValue(v)
	return slots[i].Serves, u.Configuration, ""
}

// Serves are the names c serves, each with the configurations that serve
// it: the serves of the canonical interface each configuration's ref
// resolves to in snap, the interface itself or the one the offering it
// names implements. A configuration whose ref resolves to neither serves
// nothing.
func Serves(snap *FleetSnapshot, c *contract.Contract) map[string][]string {
	q := NewQuery(snap)
	out := map[string][]string{}
	for _, cfg := range c.Configurations {
		rev := q.revisionAt(cfg.Ref)
		if rev != nil && rev.Contract.Interface == nil && rev.Contract.Service.Implements != nil {
			rev = q.revisionAt(rev.Contract.Service.Implements.Ref)
		}
		if rev == nil || rev.Contract.Interface == nil {
			continue
		}
		for _, sv := range rev.Contract.Interface.Serves {
			out[sv.Name] = append(out[sv.Name], cfg.Name)
		}
	}
	return out
}

// adapterSlots are the slots keep returns for the extensions schema of
// the first adapter, by binding path, of the implementing offering rev
// binds for which keep returns any, each under that adapter's key; nil
// when none does.
func adapterSlots(snap *FleetSnapshot, rev *ContractRevision, keep func(map[string]any, []schemax.Slot) []schemax.Slot) []schemax.Slot {
	b, err := bindingOf(rev)
	if err != nil || !b.Implementing() {
		return nil
	}
	q, refs := NewQuery(snap), b.AdapterRefs()
	for _, at := range slices.Sorted(maps.Keys(refs)) {
		ad := q.revisionAt(refs[at])
		if ad == nil || ad.Contract.Service.Implements == nil {
			continue
		}
		p := ad.Contract.SchemaOf(contract.ExtensionsConfiguration)
		if p == "" {
			continue
		}
		data, reason := readBundleFile(ad, p, maxSchemaBytes)
		if reason != "" {
			continue
		}
		doc, _ := schemax.Parse(data, p)
		if s := keep(doc, schemax.ExtensionSlots(ad.Contract.Service.Implements.Adapter, doc)); s != nil {
			return s
		}
	}
	return nil
}

// uiSlots are the slots of the ui block a provider's schema doc declares
// for its web UI (26e): needs directly under a ui object that has an expose
// switch. It is nil when the schema has none.
func uiSlots(doc map[string]any, slots []schemax.Slot) []schemax.Slot {
	if schemax.NodeAt(doc, []string{"ui", "expose"}) == nil {
		return nil
	}
	var out []schemax.Slot
	for _, s := range slots {
		if name, ok := strings.CutPrefix(s.Path, "ui."); ok && s.Kind == schemax.SlotNeed && !strings.Contains(name, ".") {
			out = append(out, s)
		}
	}
	return out
}

// ServiceParts is how the configurations of a service's newest revision
// fold: each part reached from one head (Head: part -> head), each part
// two or more heads reach (Shared: part -> heads, sorted, folding under
// neither) and each required need left unset (Empty). A head is in
// neither map.
type ServiceParts struct {
	Head   map[string]string   `json:"head,omitempty" doc:"Each part reached from one head, by configuration: the head it folds under"`
	Shared map[string][]string `json:"shared,omitempty" doc:"Each part two or more heads reach, by configuration: those heads, sorted; it folds under neither"`
	Empty  []ServiceSlot       `json:"empty,omitempty" doc:"Each required need a configuration leaves unset"`
}

// ServiceSlot is a required need configuration leaves unset at path: the
// offering it needs.
type ServiceSlot struct {
	Configuration string `json:"configuration"`
	Path          string `json:"path"`
	Offering      string `json:"offering"`
}

// servicePartsOf folds the configurations of rev (block.PartsOf over the
// needs each sets, read through ConfigurationSlots); nil when nothing
// folds and no need is empty. A configuration whose slots do not read
// needs nothing here.
func servicePartsOf(snap *FleetSnapshot, rev *ContractRevision) *ServiceParts {
	if rev == nil || rev.Contract == nil {
		return nil
	}
	needs := map[string][]string{}
	out := &ServiceParts{}
	for _, cfg := range rev.Contract.Configurations {
		needs[cfg.Name] = nil
		slots, _ := ConfigurationSlots(snap, rev, cfg.Name)
		for _, s := range slots {
			if s.Kind != schemax.SlotNeed {
				continue
			}
			if v, _ := s.Value(cfg.Values).(string); v != "" {
				needs[cfg.Name] = append(needs[cfg.Name], v)
			} else if s.Required {
				out.Empty = append(out.Empty, ServiceSlot{Configuration: cfg.Name, Path: s.Path, Offering: s.Offering})
			}
		}
	}
	idx := block.PartsOf(needs)
	if len(idx.Head) > 0 {
		out.Head = idx.Head
	}
	if len(idx.Shared) > 0 {
		out.Shared = idx.Shared
	}
	if out.Head == nil && out.Shared == nil && out.Empty == nil {
		return nil
	}
	return out
}
