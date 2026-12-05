package validation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/finding"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// interfaceFindings refuses, with InterfaceInvalid, a canonical interface c
// whose core (its CoreConfiguration) breaks a rule: it is open, lacks the
// reserved extensions property, marks a field x-pacto-owner, has a field
// with no tier or with neither a required entry nor a default, or is not a
// subset of the v<major> spec of its embedded XRD, or whose outputs name a
// status path the XRD cannot report.
func interfaceFindings(c *contract.Contract, fsys fs.FS, result *ValidationResult) {
	if c.Interface == nil || fsys == nil {
		return
	}
	add := func(msg string) {
		addOfferingFinding(result.AddError, "interface", refusal.InterfaceInvalid, msg)
	}
	i := slices.IndexFunc(c.Configurations, func(cfg contract.Configuration) bool {
		return cfg.Name == contract.CoreConfiguration && cfg.Schema != ""
	})
	if i < 0 {
		add("the interface has no " + contract.CoreConfiguration + " configuration with a schema, which holds its core")
		return
	}
	var core map[string]any
	data, err := fs.ReadFile(fsys, c.Configurations[i].Schema)
	if err != nil || json.Unmarshal(data, &core) != nil || schemax.CheckBounds(core) != nil {
		return // the file and bounds checks report it
	}
	for _, msg := range coreFindings(core) {
		add("the core " + c.Configurations[i].Schema + " " + msg)
	}
	for _, msg := range xrdFindings(c.Interface, core, fsys) {
		add(msg)
	}
}

// coreFindings is each rule of a canonical core the schema core breaks.
func coreFindings(core map[string]any) []string {
	var out []string
	if open := schemax.OpenPaths(core); len(open) > 0 || core["additionalProperties"] != false {
		out = append(out, "is open"+strings.TrimSuffix(" at "+strings.Join(open, ", "), " at "))
	}
	props, _ := core["properties"].(map[string]any)
	if !schemax.ReservedExtensions(props[schemax.ExtensionsProperty]) {
		out = append(out, `lacks the reserved property extensions: {"type": "object"}`)
	}
	if schemax.UsesKeyword(core, schemax.OwnerKeyword) {
		out = append(out, "marks a field "+schemax.OwnerKeyword+", which only an adapter's extensions schema carries")
	}
	required, _ := core["required"].([]any)
	var untiered, unset []string
	for _, name := range slices.Sorted(maps.Keys(props)) {
		node, _ := props[name].(map[string]any)
		if name == schemax.ExtensionsProperty {
			continue
		}
		if t, _ := node[schemax.TierKeyword].(string); t != schemax.TierContract && t != schemax.TierTunable {
			untiered = append(untiered, name)
		}
		if _, def := node["default"]; !def && !slices.Contains(required, any(name)) {
			unset = append(unset, name)
		}
	}
	if len(untiered) > 0 {
		out = append(out, "has fields with no "+schemax.TierKeyword+" (contract or tunable): "+strings.Join(untiered, ", "))
	}
	if len(unset) > 0 {
		out = append(out, "has fields with neither a required entry nor a default, so an omitted value means different things across adapters: "+strings.Join(unset, ", "))
	}
	return out
}

// xrdFindings is each way the embedded XRD of the interface ci differs
// from what ci and its core declare: its group, version or kind, a core
// field its v<major> spec does not declare with the same type (class and
// extensions aside: the class picks the Composition and extensions are
// each adapter's), a status path it cannot report and an echo that names
// no core field.
func xrdFindings(ci *contract.CanonicalInterface, core map[string]any, fsys fs.FS) []string {
	root, version, problem := embeddedXRD(ci, fsys)
	if problem != "" {
		return []string{problem}
	}
	var out []string
	props, _ := core["properties"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(props)) {
		if name == schemax.ClassProperty || name == schemax.ExtensionsProperty {
			continue
		}
		want, _ := props[name].(map[string]any)
		got := schemaNode(root, []string{"spec", name})
		if got == nil || want["type"] != nil && got["type"] != want["type"] {
			out = append(out, fmt.Sprintf("the core field %s is not declared with the same type in the %s spec of the embedded XRD %s", name, version, ci.XRD))
		}
	}
	for _, st := range ci.Outputs.Status {
		if schemaNode(root, append([]string{"status"}, strings.Split(st.Path, ".")...)) == nil {
			out = append(out, fmt.Sprintf("the output status path %s is not in the %s status of the embedded XRD %s, so no adapter can report it", st.Path, version, ci.XRD))
		}
		if _, ok := props[st.Echoes]; st.Echoes != "" && !ok {
			out = append(out, fmt.Sprintf("the output status path %s echoes %s, which is no core field", st.Path, st.Echoes))
		}
	}
	return out
}

// embeddedXRD is the openAPIV3Schema of the version of the embedded XRD of
// ci that ci.APIVersion names, and that version, or why it cannot be read:
// the file does not read, it defines another group or kind, or it serves
// no such version.
func embeddedXRD(ci *contract.CanonicalInterface, fsys fs.FS) (root map[string]any, version, problem string) {
	group, version, _ := strings.Cut(ci.APIVersion, "/")
	var xrd struct {
		Spec struct {
			Group string `yaml:"group"`
			Names struct {
				Kind string `yaml:"kind"`
			} `yaml:"names"`
			Versions []xrdVersion `yaml:"versions"`
		} `yaml:"spec"`
	}
	data, err := fs.ReadFile(fsys, ci.XRD)
	if err == nil {
		err = yaml.NewDecoder(bytes.NewReader(data)).Decode(&xrd)
	}
	if err != nil {
		return nil, version, fmt.Sprintf("the embedded XRD %s does not read: %v", ci.XRD, err)
	}
	if xrd.Spec.Group != group || xrd.Spec.Names.Kind != ci.Kind {
		return nil, version, fmt.Sprintf("the embedded XRD %s defines %s in group %s, not %s in group %s", ci.XRD, xrd.Spec.Names.Kind, xrd.Spec.Group, ci.Kind, group)
	}
	v := slices.IndexFunc(xrd.Spec.Versions, func(x xrdVersion) bool { return x.Name == version })
	if v < 0 {
		return nil, version, fmt.Sprintf("the embedded XRD %s serves no version %s", ci.XRD, version)
	}
	return xrd.Spec.Versions[v].Schema.OpenAPIV3Schema, version, ""
}

// xrdVersion is one version an XRD serves and its schema.
type xrdVersion struct {
	Name   string `yaml:"name"`
	Schema struct {
		OpenAPIV3Schema map[string]any `yaml:"openAPIV3Schema"`
	} `yaml:"schema"`
}

// adapterFindings refuses an adapter c's extensions schema (its
// ExtensionsConfiguration) when it breaks a rule of ExtensionSchemaFindings.
// The interface core is not in the adapter's bundle, so shadowing is the
// conformance kit's to judge.
func adapterFindings(c *contract.Contract, fsys fs.FS, result *ValidationResult) {
	if c.Service.Implements == nil || c.Service.Implements.Adapter == "" || fsys == nil {
		return
	}
	for i, cfg := range c.Configurations {
		if cfg.Name != contract.ExtensionsConfiguration || cfg.Schema == "" {
			continue
		}
		var ext map[string]any
		data, err := fs.ReadFile(fsys, cfg.Schema)
		if err != nil || json.Unmarshal(data, &ext) != nil || schemax.CheckBounds(ext) != nil {
			continue // the file and bounds checks report it
		}
		for _, r := range ExtensionSchemaFindings(ext, nil) {
			addOfferingFinding(result.AddError, fmt.Sprintf("configurations[%d].schema", i), r.Code, "the extensions schema "+cfg.Schema+": "+r.Message)
		}
	}
}

// ExtensionSchemaFindings judges an adapter's extensions schema ext: open
// (OfferingSchemaOpen, an x-pacto-owner naming neither owner included), a
// consumer-owned field listed in required (ExtensionRequired: an absent
// extension leaves the adapter's own default) and, when core, the
// interface core, is given, a field named like a core field
// (ExtensionShadowsCore). Paths are extensions.<field>.
func ExtensionSchemaFindings(ext, core map[string]any) []refusal.Refusal {
	var out []refusal.Refusal
	if open := schemax.OpenPaths(ext); len(open) > 0 || ext["additionalProperties"] != false {
		out = append(out, *refusal.New(refusal.OfferingSchemaOpen, "extensions", "the extensions schema is open"+strings.TrimSuffix(" at "+strings.Join(open, ", "), " at ")))
	}
	props, _ := ext["properties"].(map[string]any)
	coreProps, _ := core["properties"].(map[string]any)
	required, _ := ext["required"].([]any)
	for _, name := range slices.Sorted(maps.Keys(props)) {
		node, _ := props[name].(map[string]any)
		at := "extensions." + name
		owner, ok := schemax.Owner(node)
		switch {
		case !ok:
			out = append(out, *refusal.New(refusal.OfferingSchemaOpen, at, at+" marks "+schemax.OwnerKeyword+" with neither "+schemax.OwnerConsumer+" nor "+schemax.OwnerPlatform))
		case owner == schemax.OwnerConsumer && slices.Contains(required, any(name)):
			out = append(out, *refusal.New(refusal.ExtensionRequired, at, at+" is consumer-owned and required, so a consumer that sets no extension could not use the adapter"))
		}
		if _, shadows := coreProps[name]; shadows {
			out = append(out, *refusal.New(refusal.ExtensionShadowsCore, at, at+" carries the name of the core field "+name))
		}
	}
	return out
}

// ExtensionOwnerFindings refuses, with ExtensionOwnerMismatch, each field
// of values, the extension values one adapter key receives, that the
// adapter's extensions schema ext gives to another owner than setter
// (schemax.OwnerConsumer for a consumer's values, schemax.OwnerPlatform for
// the offering's binding). prefix is the path values sit at. Messages name
// fields, never values.
func ExtensionOwnerFindings(ext, values map[string]any, setter, prefix string) []refusal.Refusal {
	var out []refusal.Refusal
	props, _ := ext["properties"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(values)) {
		node, declared := props[name].(map[string]any)
		if owner, _ := schemax.Owner(node); declared && owner != setter {
			at := prefix + "." + name
			out = append(out, *refusal.New(refusal.ExtensionOwnerMismatch, at, at+" is "+owner+"-owned, so the "+setter+" does not set it"))
		}
	}
	return out
}

// CheckVendoredCore refuses, with AdapterInterfaceMismatch, an implementing
// offering whose parameter schema local is not a byte-identical copy of
// the interface core canonical at the digest it pins; nil when they are.
func CheckVendoredCore(local, canonical []byte, path string) *refusal.Refusal {
	if bytes.Equal(local, canonical) {
		return nil
	}
	return refusal.New(refusal.AdapterInterfaceMismatch, path, "the offering's parameter schema "+path+" is not a byte-identical copy of the core of the interface it implements")
}

// extensionNotes is an EXTENSION_NOT_PORTABLE note for each adapter key
// set, a consumer's values, sets under the reserved extensions property of
// doc, an interface core: the configuration only works where that adapter
// is bound.
func extensionNotes(doc map[string]any, prefix string, set map[string]any) []OfferingValueRefusal {
	props, _ := doc["properties"].(map[string]any)
	ext, _ := set[schemax.ExtensionsProperty].(map[string]any)
	if !schemax.ReservedExtensions(props[schemax.ExtensionsProperty]) {
		return nil
	}
	var out []OfferingValueRefusal
	for _, key := range slices.Sorted(maps.Keys(ext)) {
		field := fieldAt(prefix, []string{schemax.ExtensionsProperty, key})
		out = append(out, OfferingValueRefusal{Code: finding.CodeExtensionNotPortable, Field: field,
			Message: field + " sets extensions of adapter " + key + ": the configuration only works where that adapter is bound"})
	}
	return out
}
