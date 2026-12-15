package fleet

import (
	"maps"
	"slices"
	"strings"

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
