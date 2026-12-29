package validation

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// interfaceFindings adds to result each InterfaceRefusals of c, with its
// next step.
func interfaceFindings(c *contract.Contract, fsys fs.FS, result *ValidationResult) {
	for _, r := range InterfaceRefusals(c, fsys) {
		result.AddError(r.Path, string(r.Code), refusal.Clause(r.Message)+". Next: "+r.CLI)
	}
}

// InterfaceRefusals refuses, with InterfaceInvalid, a canonical interface
// c whose core (its CoreConfiguration) breaks a rule: it is open, lacks the
// reserved extensions property, marks a field x-pacto-owner, has a field
// with no tier or with neither a required entry nor a default (a field
// that only names other configurations needs neither, see namesOnly, nor
// does one a use fills), or
// is not a
// subset of the v<major> spec of its embedded XRD, or whose outputs name a
// status path the XRD cannot report; and, with ProducerResourceNotAllowed,
// a core Secret in its creates, which no adapter composes through creates.
// A core file that does not read is the file and bounds checks' to report.
// Nil for a contract that is no interface.
func InterfaceRefusals(c *contract.Contract, fsys fs.FS) []refusal.Refusal {
	if c.Interface == nil || fsys == nil {
		return nil
	}
	out := createsRefusals(c.Interface)
	add := func(msg string) { out = append(out, *refusal.New(refusal.InterfaceInvalid, "interface", msg)) }
	if a := c.Interface.Attaches; a != nil && a.Hint != "" && !slices.Contains(a.To, a.Hint) {
		out = append(out, *refusal.New(refusal.InterfaceInvalid, "interface.attaches.hint",
			"The field interface.attaches.hint "+a.Hint+" is none of attaches.to ("+strings.Join(a.To, ", ")+"): a hint is one of the targets"))
	}
	p := c.SchemaOf(contract.CoreConfiguration)
	if p == "" {
		add("the interface has no " + contract.CoreConfiguration + " configuration with a schema, which holds its core")
		return out
	}
	var core map[string]any
	data, err := fs.ReadFile(fsys, p)
	if err != nil || json.Unmarshal(data, &core) != nil || schemax.CheckBounds(core) != nil {
		return out
	}
	for _, f := range coreFindings(core) {
		// a finding about one field is at that field's path, so the next
		// step sets it there (unified audit R16-13); the rest are about the
		// core document, never the interface flag a path "interface" read as
		out = append(out, *refusal.New(refusal.InterfaceInvalid, cmp.Or(f.at, "core"), "the core "+p+" "+f.msg))
	}
	for _, msg := range xrdFindings(c.Interface, core, fsys) {
		add(msg)
	}
	for _, msg := range servesFindings(c.Interface, core) {
		add(msg)
	}
	return out
}

// createsRefusals is ProducerResourceNotAllowed for each core Secret in
// ci.Creates, which no adapter composes through creates.
func createsRefusals(ci *contract.CanonicalInterface) []refusal.Refusal {
	var out []refusal.Refusal
	for i, r := range ci.Creates {
		if r.Group == "" && r.Kind == "Secret" {
			at := fmt.Sprintf("interface.creates[%d]", i)
			out = append(out, *refusal.New(refusal.ProducerResourceNotAllowed, at,
				"The field "+at+" lists the core Secret, which no adapter composes through creates").
				WithCLI("remove it from interface.creates: a Secret comes through outputs.keys"))
		}
	}
	return out
}

// servesFindings is each way an entry of ci.Serves breaks a rule: a name
// served twice, a route that names no need of the core, or an allow that
// is neither ServeAllowAny nor the path of a list of strings whose items
// pattern refuses "*".
func servesFindings(ci *contract.CanonicalInterface, core map[string]any) []string {
	var out []string
	needs := map[string]bool{}
	for _, s := range schemax.Slots(core) {
		needs[s.Path] = s.Kind == schemax.SlotNeed
	}
	seen := map[string]bool{}
	for i, s := range ci.Serves {
		if seen[s.Name] {
			out = append(out, "serves names "+s.Name+" twice")
		}
		seen[s.Name] = true
		if s.Route != "" && !needs[s.Route] {
			out = append(out, fmt.Sprintf("The route %s of serves[%d] is not a need of the core", s.Route, i))
		}
		if s.Allow != "" && s.Allow != contract.ServeAllowAny && !allowList(schemax.NodeAt(core, strings.Split(s.Allow, "."))) {
			out = append(out, fmt.Sprintf("serves[%d].allow %s is neither %s nor a list of strings whose items pattern refuses *", i, s.Allow, contract.ServeAllowAny))
		}
	}
	return out
}

// allowList reports whether node is an array of strings whose items
// pattern compiles and refuses "*".
func allowList(node map[string]any) bool {
	items, _ := node["items"].(map[string]any)
	pattern, _ := items["pattern"].(string)
	re, err := regexp.Compile(pattern)
	return node["type"] == "array" && items["type"] == "string" && pattern != "" && err == nil && !re.MatchString("*")
}

// coreFinding is one rule of a canonical core the schema core breaks: what
// it says and, when it is about a field the plan sets, the path it is at.
type coreFinding struct{ msg, at string }

// coreFindings is each rule of a canonical core the schema core breaks.
func coreFindings(core map[string]any) []coreFinding {
	var out []coreFinding
	if open := schemax.OpenPaths(core); len(open) > 0 || core["additionalProperties"] != false {
		out = append(out, coreFinding{msg: "is open" + strings.TrimSuffix(" at "+strings.Join(open, ", "), " at ")})
	}
	props, _ := core["properties"].(map[string]any)
	if !schemax.ReservedExtensions(props[schemax.ExtensionsProperty]) {
		out = append(out, coreFinding{msg: `lacks the reserved property extensions: {"type": "object"}`})
	}
	if schemax.UsesKeyword(core, schemax.OwnerKeyword) {
		out = append(out, coreFinding{msg: "marks a field " + schemax.OwnerKeyword + ", which only an adapter's extensions schema carries"})
	}
	required, _ := core["required"].([]any)
	filled := filledFields(core)
	var untiered, unset []string
	for _, name := range slices.Sorted(maps.Keys(props)) {
		node, _ := props[name].(map[string]any)
		if name == schemax.ExtensionsProperty {
			continue
		}
		if t, _ := node[schemax.TierKeyword].(string); t != schemax.TierContract && t != schemax.TierTunable {
			untiered = append(untiered, name)
		}
		if _, def := node["default"]; !def && !namesOnly(node) && !filled[name] && !slices.Contains(required, any(name)) {
			unset = append(unset, name)
		}
	}
	if len(untiered) > 0 {
		out = append(out, coreFinding{msg: "has fields with no " + schemax.TierKeyword + " (contract or tunable): " + strings.Join(untiered, ", "),
			at: "core.properties." + untiered[0] + "." + schemax.TierKeyword})
	}
	if len(unset) > 0 {
		out = append(out, coreFinding{msg: "has fields with neither a required entry nor a default, so an omitted value means different things across adapters: " + strings.Join(unset, ", ")})
	}
	return out
}

// filledFields are the root fields of core that need neither a required
// entry nor a default: one a root use fills (absent, the use fills it) and
// backend, which Pacto renders on a part route only (absent, the route is
// no part): one meaning everywhere.
func filledFields(core map[string]any) map[string]bool {
	out := map[string]bool{schemax.BackendProperty: true}
	for _, sl := range schemax.Slots(core) {
		for sibling := range sl.Fills {
			if !strings.Contains(sl.Path, ".") {
				out[sibling] = true
			}
		}
	}
	return out
}

// namesOnly reports whether node, a core field, names other configurations
// and nothing else: a dependency, a gateway service (x-pacto-service), an
// interface of the consumer (x-pacto-interface), or an object each of
// whose fields is a dependency or carries a default (a tls slot, a ui
// block). Absent, it
// names none and its fields keep their defaults: one meaning everywhere.
func namesOnly(node map[string]any) bool {
	_, dependency := schemax.Dependency(node)
	_, service := schemax.Service(node)
	_, iface := schemax.Interface(node)
	if dependency || service || iface {
		return true
	}
	props, _ := node["properties"].(map[string]any)
	if node["type"] != "object" || len(props) == 0 {
		return false
	}
	for _, p := range props {
		sub, _ := p.(map[string]any)
		_, dependency := schemax.Dependency(sub)
		if _, def := sub["default"]; !def && !dependency {
			return false
		}
	}
	return true
}

// xrdFindings is each way the embedded XRD of the interface ci differs
// from what ci and its core declare: its group, version or kind, a core
// field its v<major> spec does not declare with the same type (class and
// extensions aside: the class picks the Composition and extensions are
// each adapter's), a status path it cannot report and an echo that names
// no core field (restore, on a core that declares x-pacto-restore, is one).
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
		got := schemax.NodeAt(root, []string{"spec", name})
		if got == nil || want["type"] != nil && got["type"] != want["type"] {
			out = append(out, fmt.Sprintf("the core field %s is not declared with the same type in the %s spec of the embedded XRD %s", name, version, ci.XRD))
		}
	}
	for _, st := range ci.Outputs.Status {
		if schemax.NodeAt(root, append([]string{"status"}, strings.Split(st.Path, ".")...)) == nil {
			out = append(out, fmt.Sprintf("the output status path %s is not in the %s status of the embedded XRD %s, so no adapter can report it", st.Path, version, ci.XRD))
		}
		if _, ok := props[st.Echoes]; st.Echoes != "" && !ok && (st.Echoes != restoreField || len(schemax.Restores(core)) == 0) {
			out = append(out, fmt.Sprintf("the output status path %s echoes %s, which is no core field", st.Path, st.Echoes))
		}
	}
	return out
}

// restoreField is the spec field a governed restore writes on a composite
// whose core declares x-pacto-restore: an output may echo it.
const restoreField = "restore"

// embeddedXRD is the openAPIV3Schema of the version of the embedded XRD of
// ci that ci.APIVersion names, and that version, or why it cannot be read:
// the file does not read, it defines another group or kind, or it serves
// no such version.
func embeddedXRD(ci *contract.CanonicalInterface, fsys fs.FS) (root map[string]any, version, problem string) {
	group, version, _ := strings.Cut(ci.APIVersion, "/")
	data, err := fs.ReadFile(fsys, ci.XRD)
	var xrd adapterkit.XRD
	if err == nil {
		xrd, err = adapterkit.ReadXRD(data)
	}
	if err != nil {
		return nil, version, fmt.Sprintf("the embedded XRD %s does not read: %v", ci.XRD, err)
	}
	if xrd.Spec.Group != group || xrd.Spec.Names.Kind != ci.Kind {
		return nil, version, fmt.Sprintf("the embedded XRD %s defines %s in group %s, not %s in group %s", ci.XRD, xrd.Spec.Names.Kind, xrd.Spec.Group, ci.Kind, group)
	}
	root, ok := xrd.Schema(version)
	if !ok {
		return nil, version, fmt.Sprintf("the embedded XRD %s serves no version %s", ci.XRD, version)
	}
	return root, version, ""
}

// adapterFindings refuses an adapter c's extensions schema (its
// ExtensionsConfiguration) when it breaks a rule of adapterkit.ExtensionSchemaFindings.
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
		for _, r := range adapterkit.ExtensionSchemaFindings(ext, nil) {
			addOfferingFinding(result.AddError, fmt.Sprintf("configurations[%d].schema", i), r.Code, "the extensions schema "+cfg.Schema+": "+r.Message)
		}
	}
}

// ExtensionOwnerFindings refuses, with ExtensionOwnerMismatch, each field
// of values, the extension values one adapter key receives, that the
// adapter's extensions schema ext gives to another owner than setter
// (schemax.OwnerConsumer for a consumer's values, schemax.OwnerPlatform for
// the offering's binding). prefix is the path values sit at. Messages name
// fields, never values.
func ExtensionOwnerFindings(ext, values map[string]any, setter, prefix, adapter string) []refusal.Refusal {
	var out []refusal.Refusal
	props, _ := ext["properties"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(values)) {
		node, declared := props[name].(map[string]any)
		if owner, _ := schemax.Owner(node); declared && owner != setter {
			at := prefix + "." + name
			cli, mcp := refusal.OwnerNext(owner, "", adapter, name)
			out = append(out, *refusal.New(refusal.ExtensionOwnerMismatch, at, "The field "+at+" is "+owner+"-owned, so the "+setter+" does not set it").WithCLI(cli).WithMCP(mcp))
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
