package fleet

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/validation"
	"gopkg.in/yaml.v3"
)

// consumeSnippet builds how to consume provider from newest, its newest
// readable revision (the offering page's current revision), as Entries and as
// the YAML rendered from them:
//   - a dependency when it declares a workload or an interface, with the range
//     majorRange gives for its version, or a line asking for one when none does;
//   - a configuration reference, pinned to newest's version, per required
//     configuration, with a selector when the provider declares more than one
//     and a values skeleton of the schema's required properties;
//   - a policy reference when it declares a policy, or ships the fixed-path
//     policy/schema.json, and neither applies.
//
// A deprecated newest adds a comment saying so. It is nil when no OCI
// repository is known for provider (see [consumeRepo]) or there is nothing to
// consume.
func consumeSnippet(snap *FleetSnapshot, provider *ServiceRecord, newest *ContractRevision) *ConsumeSnippet {
	if newest == nil {
		return nil
	}
	repo := consumeRepo(snap, provider, newest)
	if repo == "" {
		return nil
	}
	c := newest.Contract
	sn := &ConsumeSnippet{
		Ref:           contract.OCIScheme + repo,
		Dependency:    c.Workload != "" || len(c.Interfaces) > 0,
		Configuration: slices.ContainsFunc(c.Configurations, func(cfg contract.Configuration) bool { return cfg.Required }),
	}
	sn.Policy = !sn.Dependency && !sn.Configuration && (len(c.Policies) > 0 || newest.fixedPolicy)
	if !sn.Dependency && !sn.Configuration && !sn.Policy {
		return nil
	}
	var b strings.Builder
	writeDeprecation(&b, provider.Name, newest.Version, c.Service.Lifecycle)
	pinned := consumePinned(repo, newest)
	if sn.Dependency {
		sn.Compatibility = majorRange(newest.Version)
		sn.Entries.Dependency = &contract.Dependency{Name: provider.Name, Ref: cmp.Or(pinned, sn.Ref), Required: true, Compatibility: sn.Compatibility}
		writeDependency(&b, sn.Entries.Dependency)
	}
	head := b.String()
	if sn.Configuration {
		var skeletons []string
		var slots [][]uiSlot
		sn.Entries.Configurations, skeletons, slots = configurationRefs(snap, provider, newest, cmp.Or(pinned, versionedRef(sn.Ref, newest.Version)))
		writeConfigurationRefs(&b, sn.Entries.Configurations, skeletons, pinned != "")
		sn.ExposeUI = uiExposure(snap, head, sn.Entries.Configurations, skeletons, slots, pinned != "")
	}
	if sn.Policy {
		sn.Entries.Policy = &contract.Policy{Name: provider.Name, Ref: sn.Ref}
		fmt.Fprintf(&b, "policies:\n  - name: %s\n    ref: %s\n", sn.Entries.Policy.Name, sn.Entries.Policy.Ref)
	}
	sn.YAML = b.String()
	return sn
}

// consumeRepo is the OCI repository, without scheme or tag, consumers reference
// provider by: the one newest was read from, else the one newest publishes its
// bundle to, else the first, in order, that a consumer's resolved reference to
// provider names (registry references only). A revision read from a local
// directory has only the last two. It is "" when none is an OCI repository.
func consumeRepo(snap *FleetSnapshot, provider *ServiceRecord, newest *ContractRevision) string {
	var declared []string
	for _, rel := range snap.Relationships {
		if rel.Resolved && rel.ToService == provider.Key && strings.HasPrefix(rel.RequestedRef, contract.OCIScheme) {
			declared = append(declared, rel.RequestedRef)
		}
	}
	slices.Sort(declared)
	refs := []string{cmp.Or(newest.ResolvedRef, newest.RequestedRef)}
	if p := newest.Contract.Publish; p != nil && strings.HasPrefix(p.Bundle, contract.OCIScheme) {
		refs = append(refs, p.Bundle)
	}
	for _, ref := range append(refs, declared...) {
		if repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(ref)); repo != "" && !strings.Contains(repo, "://") {
			return repo
		}
	}
	return ""
}

// consumePinned is newest's reference in repo pinned to its version and
// digest (oci://<repo>:<version>@<digest>), "" when newest was not read
// from repo, so its digest is not one repo serves.
func consumePinned(repo string, newest *ContractRevision) string {
	read, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(cmp.Or(newest.ResolvedRef, newest.RequestedRef)))
	if read != repo || newest.Digest == "" {
		return ""
	}
	return versionedRef(contract.OCIScheme+repo, newest.Version) + "@" + newest.Digest
}

// versionedRef is ref tagged with version, ref alone when there is none.
//
// ponytail: a version with build metadata ("+") is no valid tag; the
// digest still pins it.
func versionedRef(ref, version string) string {
	if version == "" {
		return ref
	}
	return ref + ":" + version
}

// writeDeprecation writes a comment saying version of name is deprecated,
// nothing when it is not.
func writeDeprecation(b *strings.Builder, name, version string, l *contract.InterfaceLifecycle) {
	if l == nil || l.Deprecated == "" {
		return
	}
	fmt.Fprintf(b, "# %s %s is deprecated since %s", name, version, l.Deprecated)
	if l.Successor != "" {
		fmt.Fprintf(b, "; successor %s", l.Successor)
	}
	b.WriteString("\n")
}

// writeDependency writes the dependencies block of a consume snippet.
func writeDependency(b *strings.Builder, d *contract.Dependency) {
	fmt.Fprintf(b, "dependencies:\n  - name: %s\n    ref: %s\n    required: true\n", d.Name, d.Ref)
	if d.Compatibility != "" {
		fmt.Fprintf(b, "    compatibility: %q\n", d.Compatibility)
		return
	}
	// A dependency with a ref needs a range; say so rather than omit it.
	b.WriteString("    compatibility: \"\" # set a semver range: the newest version is not semver\n")
}

// configurationRefs is one configuration entry per required configuration of
// rev, each referencing ref, named after the provider (and the
// configuration when there are several entries), with a selector when rev
// declares more than one configuration, plus the values block YAML of each.
// The ui slots of each entry's schema come third (see [uiSlots]).
func configurationRefs(snap *FleetSnapshot, provider *ServiceRecord, rev *ContractRevision, ref string) ([]ConsumeConfiguration, []string, [][]uiSlot) {
	var required []contract.Configuration
	for _, cfg := range rev.Contract.Configurations {
		if cfg.Required {
			required = append(required, cfg)
		}
	}
	entries := make([]ConsumeConfiguration, len(required))
	skeletons := make([]string, len(required))
	slots := make([][]uiSlot, len(required))
	for i, cfg := range required {
		e := &entries[i]
		e.Name, e.Ref, e.Required = provider.Name, ref, true
		if len(required) > 1 {
			e.Name += "-" + cfg.Name
		}
		if len(rev.Contract.Configurations) > 1 {
			e.ProviderConfiguration = cfg.Name
		}
		from, path := rev, cfg.Schema
		if cfg.Ref != "" {
			from, path = refSchemaFile(snap, rev, cfg.Name)
		}
		if from != nil {
			if data, reason := readBundleFile(from, path, maxSchemaBytes); reason == "" {
				e.Values, e.MissingValues, skeletons[i] = valuesSkeleton(data, path)
				slots[i] = uiSlots(data, path)
			}
		}
		if slots[i] == nil && cfg.Name == contract.CoreConfiguration {
			slots[i] = adapterUISlots(snap, rev)
		}
	}
	return entries, skeletons, slots
}

// adapterUISlots are the ui slots of the first adapter, by binding path,
// the implementing offering rev binds whose extensions declare a ui block
// (the openbao ui, a consumer-owned extension), each under that adapter's
// key; nil when none does.
func adapterUISlots(snap *FleetSnapshot, rev *ContractRevision) []uiSlot {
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
		for _, cfg := range ad.Contract.Configurations {
			if cfg.Name != contract.ExtensionsConfiguration {
				continue
			}
			data, reason := readBundleFile(ad, cfg.Schema, maxSchemaBytes)
			if s := uiSlots(data, cfg.Schema); reason == "" && s != nil {
				for i := range s {
					s[i].key = ad.Contract.Service.Implements.Adapter
				}
				return s
			}
		}
	}
	return nil
}

// writeConfigurationRefs writes the configurations block of a consume snippet
// from its entries and the values block YAML of each, asking for pacto
// lock when the entries pin no digest.
func writeConfigurationRefs(b *strings.Builder, entries []ConsumeConfiguration, skeletons []string, pinned bool) {
	b.WriteString("# values and configuration need pactoVersion \"2.4\"")
	if !pinned {
		b.WriteString("; run pacto lock to pin the reference")
	}
	b.WriteString("\nconfigurations:\n")
	for i, e := range entries {
		fmt.Fprintf(b, "  - name: %s\n    ref: %s\n", e.Name, e.Ref)
		if e.ProviderConfiguration != "" {
			fmt.Fprintf(b, "    configuration: %s\n", e.ProviderConfiguration)
		}
		b.WriteString("    required: true\n")
		b.WriteString(skeletons[i])
	}
}

// secretPlaceholder stands for the Secret name a consumer fills in.
const secretPlaceholder = "<secret>"

// valuesSkeleton is the values of the schema's required top-level properties
// and their values block, indented for a configuration entry. Each property
// takes the first candidate its schema accepts: its default, its first enum
// value, its minimum (numbers) or the empty value of its type; a line comments
// the type, the allowed values and the default. A property no candidate fits
// is left out of values, listed in missing and written as a comment asking for
// a value. A property that is writeOnly or holds a writeOnly node never
// takes a literal, its default or an enum value included, since any can
// hold that node's value: it takes a Secret reference whose name is a
// placeholder (the shape block.InputSchema gives it), is listed in missing
// and its comment says sensitive. It is all empty when the schema cannot be
// parsed or requires nothing.
func valuesSkeleton(schema []byte, path string) (values map[string]any, missing []string, block string) {
	doc, err := schemax.Parse(schema, path)
	required, _ := doc["required"].([]any)
	if err != nil || len(required) == 0 {
		return nil, nil, ""
	}
	props, _ := doc["properties"].(map[string]any)
	values = map[string]any{}
	var lines strings.Builder
	for _, k := range required {
		key := fmt.Sprint(k)
		prop, _ := props[key].(map[string]any)
		if prop == nil {
			prop = map[string]any{}
		}
		typ := schemaType(prop["type"])
		enum, _ := prop["enum"].([]any)
		def, hasDef := prop["default"]
		if schemax.HoldsWriteOnly(prop) {
			values[key] = map[string]any{"secretKeyRef": map[string]any{"name": secretPlaceholder, "key": key}}
			missing = append(missing, key)
			fmt.Fprintf(&lines, "      %s: {secretKeyRef: {name: %s, key: %s}} # %s, sensitive: name the Secret that holds it\n",
				yamlKey(key), secretPlaceholder, yamlKey(key), strings.TrimSpace("required "+typ))
			continue
		}
		value, ok := skeletonValue(prop, typ, enum, def, hasDef)
		if !ok {
			missing = append(missing, key)
			fmt.Fprintf(&lines, "      # %s: %s, set a value\n", yamlKey(key), strings.TrimSpace("required "+typ))
			continue
		}
		values[key] = value
		comment := strings.TrimSpace("required " + typ)
		if len(enum) > 0 {
			opts := make([]string, len(enum))
			for i, e := range enum {
				opts[i] = plainValue(e)
			}
			comment += ", one of " + strings.Join(opts, "|")
		}
		if hasDef {
			comment += ", default " + plainValue(def)
		}
		fmt.Fprintf(&lines, "      %s: %s # %s\n", yamlKey(key), jsonValue(value), comment)
	}
	head := "    values:\n"
	if len(values) == 0 {
		// Every line is a comment: an empty block would read as null.
		head = "    values: {}\n"
	}
	return values, missing, head + lines.String()
}

// skeletonValue is the first candidate value prop accepts: def, the first enum
// value, the minimum of a number, then the empty value of typ.
func skeletonValue(prop map[string]any, typ string, enum []any, def any, hasDef bool) (any, bool) {
	var candidates []any
	if hasDef {
		candidates = append(candidates, def)
	}
	if len(enum) > 0 {
		candidates = append(candidates, enum[0])
	}
	if minimum, ok := prop["minimum"]; ok && (typ == "integer" || typ == "number") {
		candidates = append(candidates, minimum)
	}
	zero := map[string]any{"string": "", "integer": 0, "number": 0, "boolean": false, "object": map[string]any{}, "array": []any{}}[typ]
	if zero == nil {
		zero = ""
	}
	candidates = append(candidates, zero)
	for _, v := range candidates {
		if validation.ValueAccepted(prop, v) {
			return v, true
		}
	}
	return nil, false
}

// schemaType is a JSON Schema type keyword: the type, or the first of a list.
func schemaType(t any) string {
	if list, ok := t.([]any); ok && len(list) > 0 {
		t = list[0]
	}
	s, _ := t.(string)
	return s
}

// jsonValue renders v as JSON, which YAML reads as the same flow value.
func jsonValue(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

// plainValue renders v for a comment: a string as is, anything else as JSON.
func plainValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return jsonValue(v)
}

// yamlKey renders key as a YAML mapping key, quoted when YAML would read it as
// something other than that string.
func yamlKey(key string) string {
	data, _ := yaml.Marshal(key)
	return strings.TrimSuffix(string(data), "\n")
}

// majorRange is the widest caret range that admits version: ^MAJOR.0.0, or
// ^0.MINOR.0 for a 0.x version, or ^version for a prerelease, which a range
// admits only when it names it. It is empty when none does, so a version that is
// not semver never gets a wrong range.
func majorRange(version string) string {
	major, rest, _ := strings.Cut(version, ".")
	minor, _, _ := strings.Cut(rest, ".")
	candidates := []string{"^" + major + ".0.0"}
	if major == "0" {
		candidates = append(candidates, "^0."+minor+".0")
	}
	for _, r := range append(candidates, "^"+version) {
		if CheckRange(r, version) == RangeSatisfied {
			return r
		}
	}
	return ""
}

// uiSlot is one slot of a web UI exposure: a property of the schema's ui
// block that names another configuration of the consumer providing offering;
// key is the adapter whose extensions hold the block, "" for the core.
type uiSlot struct{ name, offering, description, key string }

// uiSlots are the slots of the ui block a provider's schema declares for its
// web UI (26e): an object with an expose switch and properties typed by
// x-pacto-dependency, sorted by name. It is nil when the schema has none.
func uiSlots(schema []byte, path string) []uiSlot {
	doc, _ := schemax.Parse(schema, path)
	props, _ := doc["properties"].(map[string]any)
	ui, _ := props["ui"].(map[string]any)
	inner, _ := ui["properties"].(map[string]any)
	if _, ok := inner["expose"]; !ok {
		return nil
	}
	var out []uiSlot
	for _, name := range slices.Sorted(maps.Keys(inner)) {
		prop, _ := inner[name].(map[string]any)
		if offering, _ := prop["x-pacto-dependency"].(string); offering != "" {
			desc, _ := prop["description"].(string)
			out = append(out, uiSlot{name: name, offering: offering, description: desc})
		}
	}
	return out
}

// ConsumeUIExposure is "Expose the UI" for a provider whose configuration
// declares a ui block: each slot filled from the catalog with a provider of
// its offering, the address the team gets, what each slot adds, and the
// composite as one declaration.
type ConsumeUIExposure struct {
	Configuration string          `json:"configuration" doc:"The configuration entry whose ui block the slots fill"`
	URL           string          `json:"url" doc:"The address the team gets: https on the host set on the route slot"`
	Slots         []ConsumeUISlot `json:"slots"`
	YAML          string          `json:"yaml" doc:"The consume snippet with ui.expose on and one configuration per slot, as one declaration"`
}

// ConsumeUISlot is one filled slot. Ref is empty when the fleet has no
// readable provider of Offering, and the declaration asks for one.
type ConsumeUISlot struct {
	Slot          string            `json:"slot"`
	Offering      string            `json:"offering"`
	Configuration string            `json:"configuration" doc:"The configuration the slot names in the composite"`
	Ref           string            `json:"ref,omitempty"`
	Adds          string            `json:"adds" doc:"What the slot adds: its provider's summary, else the slot's description"`
	Labels        map[string]string `json:"labels" doc:"The labelling contract on every object the slot adds, placeholders in angle brackets"`
}

// uiExposure is the first entry's UI exposure, nil when no entry's schema
// declares a ui block. head is the snippet's YAML before its
// configurations block.
func uiExposure(snap *FleetSnapshot, head string, entries []ConsumeConfiguration, skeletons []string, slots [][]uiSlot, pinned bool) *ConsumeUIExposure {
	i := slices.IndexFunc(slots, func(s []uiSlot) bool { return len(s) > 0 })
	if i < 0 {
		return nil
	}
	x := &ConsumeUIExposure{Configuration: entries[i].Name, URL: "https://<host>"}
	all, skels := slices.Clone(entries), slices.Clone(skeletons)
	ui := []string{"expose: true"}
	for _, slot := range slots[i] {
		e, skel, s := uiSlotEntry(snap, x.Configuration+"-ui-"+slot.name, slot)
		x.Slots = append(x.Slots, s)
		all, skels = append(all, e), append(skels, skel)
		ui = append(ui, slot.name+": "+s.Configuration)
	}
	skel := strings.Replace(cmp.Or(skels[i], "    values:\n"), "    values: {}\n", "    values:\n", 1)
	block := "ui: {" + strings.Join(ui, ", ") + "}"
	if key := slots[i][0].key; key != "" {
		block = "extensions: {" + key + ": {" + block + "}}"
	}
	skels[i] = skel + "      " + block + "\n"
	var b strings.Builder
	b.WriteString(head)
	writeConfigurationRefs(&b, all, skels, pinned)
	x.YAML = b.String()
	return x
}

// uiSlotEntry fills slot with the first readable, declared provider of its
// offering (by service key), as a configuration entry named name with its
// values skeleton.
func uiSlotEntry(snap *FleetSnapshot, name string, slot uiSlot) (ConsumeConfiguration, string, ConsumeUISlot) {
	s := ConsumeUISlot{Slot: slot.name, Offering: slot.offering, Configuration: name, Adds: slot.description,
		Labels: block.Labels(block.Block{Name: slot.offering, Version: "<version>"}, "<service>", "<environment>")}
	for _, key := range slices.Sorted(maps.Keys(snap.Services)) {
		p := snap.Services[key]
		if p.Offering != slot.offering || p.Inferred() {
			continue
		}
		var revs []*ContractRevision
		for _, rk := range p.Revisions {
			revs = append(revs, snap.Revisions[rk])
		}
		newest := newestReadable(slices.DeleteFunc(revs, func(r *ContractRevision) bool { return r == nil }))
		repo := ""
		if newest != nil {
			repo = consumeRepo(snap, p, newest)
		}
		if repo == "" {
			continue
		}
		ref := cmp.Or(consumePinned(repo, newest), versionedRef(contract.OCIScheme+repo, newest.Version))
		entries, skels, _ := configurationRefs(snap, p, newest, ref)
		if len(entries) == 0 {
			continue
		}
		e := entries[0]
		e.Name, s.Ref, s.Adds = name, ref, cmp.Or(p.Summary, s.Adds)
		s.Labels[block.LabelBlockVersion] = newest.Version
		return e, skels[0], s
	}
	e := ConsumeConfiguration{Configuration: contract.Configuration{Name: name, Ref: "<" + slot.offering + " ref>", Required: true}}
	return e, "    # no provider of " + slot.offering + " in the fleet: name one in ref\n", s
}
