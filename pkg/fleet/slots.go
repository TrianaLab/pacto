package fleet

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/words"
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

// partsFold is how the configurations of a service's newest revision
// fold: each part reached from one head (Head: part -> head), each part
// two or more heads reach (Shared: part -> heads, sorted, folding under
// neither), each required need left unset (Empty) and, sorted, each
// configuration whose needs could not be read with why (Unread): with any,
// the fold is partial. A head is in neither map.
type partsFold struct {
	Head   map[string]string
	Shared map[string][]string
	Empty  []ServiceSlot
	Unread []string
}

// ServiceParts is a composed service as every drawing of it says it
// (#452 composable blocks): each head with its parts, each part two or
// more heads share and each required need left empty. Every phase, tone,
// word and count is the server's, so no page judges a stack itself.
type ServiceParts struct {
	Heads  []StackHead   `json:"heads,omitempty" doc:"Each head configuration, with the parts that fold under it, in name order"`
	Shared []StackShared `json:"shared,omitempty" doc:"Each part two or more heads reach, folding under none of them, in name order"`
	Empty  []StackEmpty  `json:"empty,omitempty" doc:"Each required need a configuration leaves unset"`
	// Unread names each configuration whose needs could not be read:
	// with any, Heads, Shared and Empty are partial and what that
	// configuration needs is unknown.
	Unread string `json:"unread,omitempty" doc:"Why the needs of some configurations could not be read; when set, heads, shared parts and empty needs are partial and what those configurations need is unknown"`
}

// StackPart is one configuration of a composed service: the title of the
// offering it claims (its schema's title, else the offering its reference
// names), its provisioning phase bucket and the tone and word every
// surface says that phase in (ClaimWords).
type StackPart struct {
	Configuration string `json:"configuration"`
	Title         string `json:"title"`
	Offering      string `json:"offering,omitempty"`
	// Phase is the phase bucket its provider reports for it (unknown when
	// none does): what Tone, Word and a head's Said read, never served
	// beside them.
	Phase string `json:"-"`
	Tone  string `json:"tone" enum:"ok,warn,err,unknown"`
	Word  string `json:"word"`
}

// StackHead is a head and its parts: Worst is the tone of the head's box
// (the worst of its own, its parts' and warn for an empty need of any of
// them) and Said its parts in one line ("3 parts, all Ready"), "" for a
// head with none.
type StackHead struct {
	StackPart
	Parts []StackPart `json:"parts,omitempty"`
	Worst string      `json:"worst" enum:"ok,warn,err,unknown"`
	Said  string      `json:"said,omitempty"`
}

// StackShared is a part two or more heads reach: those heads, sorted.
type StackShared struct {
	StackPart
	Heads []string `json:"heads"`
}

// StackEmpty is a required need left unset, with the service's other
// configurations of the offering it needs (which could fill it), sorted.
type StackEmpty struct {
	ServiceSlot
	Existing []string `json:"existing,omitempty"`
}

// toneRank orders the tones worst first.
var toneRank = map[string]int{"err": 0, "warn": 1, "unknown": 2, "ok": 3}

// serviceStack is fold f as the service page draws it, each configuration
// phased from the uses consumed (claimPhaseOf over its provisioning) and
// titled from cfgs; nil for no fold.
func serviceStack(f *partsFold, consumed []OfferingUse, cfgs []ConfigurationSummary) *ServiceParts {
	if f == nil {
		return nil
	}
	sp := stackParts{statuses: entryStatuses(consumed), byName: map[string]ConfigurationSummary{}}
	for _, c := range cfgs {
		sp.byName[c.Name] = c
	}
	out := &ServiceParts{}
	if len(f.Unread) > 0 {
		out.Unread = "the needs of " + strings.Join(f.Unread, ", ") + " were not read, so what they need is unknown"
	}
	empty := map[string]bool{}
	for _, e := range f.Empty {
		empty[e.Configuration] = true
		out.Empty = append(out.Empty, StackEmpty{ServiceSlot: e, Existing: existingOf(e, cfgs)})
	}
	for _, h := range f.heads() {
		out.Heads = append(out.Heads, sp.head(f, h, empty))
	}
	for _, p := range slices.Sorted(maps.Keys(f.Shared)) {
		out.Shared = append(out.Shared, StackShared{StackPart: sp.part(p), Heads: f.Shared[p]})
	}
	return out
}

// entryStatuses is the provisioning of the uses consumed by the
// configuration each reports, a use requesting one configuration naming it
// for a report that names none.
func entryStatuses(consumed []OfferingUse) map[string][]ProvisioningStatus {
	statuses := map[string][]ProvisioningStatus{}
	for _, u := range consumed {
		one := ""
		if len(u.Requested) == 1 {
			one = u.Requested[0].Entry
		}
		for _, p := range u.Provisioning {
			if e := cmp.Or(p.Entry, one); e != "" {
				statuses[e] = append(statuses[e], p)
			}
		}
	}
	return statuses
}

// existingOf is the service's other configurations of cfgs of the offering
// empty need e needs, sorted.
func existingOf(e ServiceSlot, cfgs []ConfigurationSummary) []string {
	var existing []string
	for _, c := range cfgs {
		if c.Name != e.Configuration && c.Ref != "" && prereq.OfferingOfRef(c.Ref) == e.Offering {
			existing = append(existing, c.Name)
		}
	}
	slices.Sort(existing)
	return existing
}

// heads is every configuration f folds parts under (its Head targets and
// every head of a shared part), sorted.
func (f *partsFold) heads() []string {
	heads := map[string]bool{}
	for _, h := range f.Head {
		heads[h] = true
	}
	for _, hs := range f.Shared {
		for _, h := range hs {
			heads[h] = true
		}
	}
	return slices.Sorted(maps.Keys(heads))
}

// stackParts says each configuration of a service as a StackPart: its
// provisioning by configuration and its summaries by name.
type stackParts struct {
	statuses map[string][]ProvisioningStatus
	byName   map[string]ConfigurationSummary
}

// part is configuration name, titled and phased.
func (s stackParts) part(name string) StackPart {
	c := s.byName[name]
	offering := ""
	if c.Ref != "" {
		offering = prereq.OfferingOfRef(c.Ref)
	}
	title := offering
	if c.Content != nil && c.Content.Title != "" {
		title = c.Content.Title
	}
	ph := claimPhaseOf(s.statuses[name])
	tone, word := ClaimWords(ph)
	return StackPart{Configuration: name, Title: cmp.Or(title, name), Offering: offering, Phase: ph, Tone: tone, Word: word}
}

// head is head h of f with its parts, the worst tone among them (an empty
// need is warn) and how many are not Ready.
func (s stackParts) head(f *partsFold, h string, empty map[string]bool) StackHead {
	sh := StackHead{StackPart: s.part(h)}
	worst, notReady := sh.Tone, 0
	if empty[h] {
		worst = worseTone(worst, "warn")
	}
	for _, p := range slices.Sorted(maps.Keys(f.Head)) {
		if f.Head[p] != h {
			continue
		}
		sp := s.part(p)
		sh.Parts = append(sh.Parts, sp)
		worst = worseTone(worseTone(worst, sp.Tone), map[bool]string{true: "warn", false: "ok"}[empty[p]])
		if sp.Phase != PhaseBucketReady {
			notReady++
		}
	}
	sh.Worst = worst
	if n := len(sh.Parts); n > 0 {
		sh.Said = words.Count(n, "part", "parts") + ", all Ready"
		if notReady > 0 {
			sh.Said = words.Count(n, "part", "parts") + ", " + strconv.Itoa(notReady) + " not Ready"
		}
	}
	return sh
}

// worseTone is the worse of tones a and b.
func worseTone(a, b string) string {
	if toneRank[b] < toneRank[a] {
		return b
	}
	return a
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
// folds, no need is empty and every configuration's slots read. A
// configuration whose slots do not read is Unread: what it needs is
// unknown, so the fold is partial.
func servicePartsOf(snap *FleetSnapshot, rev *ContractRevision) *partsFold {
	if rev == nil || rev.Contract == nil {
		return nil
	}
	needs := map[string][]string{}
	out := &partsFold{}
	for _, cfg := range rev.Contract.Configurations {
		needs[cfg.Name] = nil
		slots, why := ConfigurationSlots(snap, rev, cfg.Name)
		if why != "" {
			out.Unread = append(out.Unread, cfg.Name+" ("+why+")")
		}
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
	idx := block.PartsOf(needs, rev.Contract.Configurations)
	if len(idx.Head) > 0 {
		out.Head = idx.Head
	}
	if len(idx.Shared) > 0 {
		out.Shared = idx.Shared
	}
	if out.Head == nil && out.Shared == nil && out.Empty == nil && out.Unread == nil {
		return nil
	}
	return out
}
