package block

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	mmsemver "github.com/Masterminds/semver/v3"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// LifecycleFromFolder is why a lifecycle change is not published by the
// kernel: a person publishes the next version from the service's folder.
const LifecycleFromFolder = "A lifecycle change is published from the service's folder: apply the plan's declarations there (pacto edit, or pacto_edit with lifecycle or remove_dependencies), review them, then run pacto publish."

// contractFile is the contract's path in a bundle.
const contractFile = "pacto.yaml"

// LifecycleChange says c changes a published service in place: retiring
// it, or setting only paths LifecycleDraft sets (ServiceLifecyclePaths). Any
// other set path is pacto_edit's (ServiceEditPaths).
func LifecycleChange(c Change) bool {
	if c.Action == ActionRetire {
		return true
	}
	if c.Edit == nil || len(c.Edit.Set) == 0 {
		return false
	}
	for key := range c.Edit.Set {
		if !LifecyclePath(key) {
			return false
		}
	}
	return true
}

// LifecyclePath says key is a path LifecycleDraft sets in a published
// service's next version (ServiceLifecyclePaths), never pacto_edit's.
func LifecyclePath(key string) bool {
	return slices.ContainsFunc(ServiceLifecyclePaths, func(p string) bool { return pathMatches(p, key) })
}

// ownerFields are the fields of service.owner an edit path sets, and
// contactFields those of each contact route.
var (
	ownerFields   = []string{"team", "dri", "contacts"}
	contactFields = []string{"type", "value", "purpose"}
)

// setOwner sets one field of service.owner: team or dri to a string, or
// contacts to the whole list of contact routes, null dropping it; an owner
// left with no field is dropped whole. The schema check of the draft judges
// the values (a contact type outside its enum, a team that is no name).
func setOwner(svc *yaml.Node, key, field string, v any) error {
	bad := func(why string) error { return refusal.New(refusal.ArgumentInvalid, "edit."+key, why) }
	if !slices.Contains(ownerFields, field) {
		return bad("The field service.owner takes team, dri or contacts")
	}
	owner := ensureMap(svc, "owner")
	switch s, isString := v.(string); {
	case v == nil:
		dropKey(owner, field)
	case field != "contacts" && isString:
		setScalar(owner, field, s)
	case field != "contacts":
		return bad("The field " + key + " takes a string, or null to drop it")
	default:
		list, ok := v.([]any)
		if !ok || len(list) == 0 {
			return bad("The field service.owner.contacts takes the whole list of contact routes, each {type, value, purpose}, or null to drop them")
		}
		for i, c := range list {
			m, ok := c.(map[string]any)
			_, typ := m["type"].(string)
			_, val := m["value"].(string)
			if !ok || !typ || !val || slices.ContainsFunc(slices.Collect(maps.Keys(m)), func(k string) bool { return !slices.Contains(contactFields, k) }) {
				return bad(fmt.Sprintf("contact %d is {type, value, purpose}: type and value are strings", i+1))
			}
		}
		var n yaml.Node
		_ = n.Encode(contactsOrdered(list)) // strings in ordered maps always encode
		if old := mapValue(owner, "contacts"); old != nil {
			*old = n
		} else {
			owner.Content = append(owner.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "contacts"}, &n)
		}
	}
	if len(owner.Content) == 0 {
		dropKey(svc, "owner")
	}
	return nil
}

// contactsOrdered is each contact route with its keys in the schema's
// order (type, value, purpose), so the draft reads as a person writes it.
func contactsOrdered(list []any) []yaml.Node {
	out := make([]yaml.Node, len(list))
	for i, c := range list {
		m := c.(map[string]any)
		out[i] = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, k := range contactFields {
			if s, ok := m[k].(string); ok {
				setScalar(&out[i], k, s)
			}
		}
	}
	return out
}

// LifecycleDraft is the next version of the contract raw under c, on day
// now: a retire marks the service deprecated (unless it already is) and
// sunset on that day; each edit path sets service.lifecycle.<field> (null
// drops it), sets a dependency's range (dependencies.<name>.compatibility)
// or drops dependencies.<name> (null; a golden path also adds one with its
// ref and compatibility). The minor version is
// raised, and a 2.x pactoVersion to 2.4 for a lifecycle; comments and key
// order stay. The intent digest names the draft.
func LifecycleDraft(raw []byte, c Change, now time.Time) (Plan, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return Plan{}, refusal.New(refusal.ArgumentInvalid, "name", "the published contract of "+c.Name+" does not parse")
	}
	root := doc.Content[0]
	svc := mapValue(root, "service")
	ver := mapValue(svc, "version")
	if ver == nil {
		return Plan{}, refusal.New(refusal.ArgumentInvalid, "name", "the published contract of "+c.Name+" declares no service.version to raise")
	}
	v, err := mmsemver.NewVersion(ver.Value)
	if err != nil {
		return Plan{}, refusal.New(refusal.ArgumentInvalid, "name", "The version "+ver.Value+" is no version Pacto can raise")
	}
	ver.Value = v.IncMinor().String()
	if c.Action == ActionRetire {
		day := now.UTC().Format(time.DateOnly)
		lc := ensureMap(svc, "lifecycle")
		if mapValue(lc, "deprecated") == nil {
			setScalar(lc, "deprecated", day)
		}
		setScalar(lc, "sunset", day)
	}
	if c.Edit != nil {
		for _, key := range slices.Sorted(maps.Keys(c.Edit.Set)) {
			if err := setPath(root, svc, key, c.Edit.Set[key], c.Kind == KindGoldenPath); err != nil {
				return Plan{}, err
			}
		}
	}
	raiseForLifecycle(root, svc)
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	_ = enc.Encode(&doc) // a node decoded above always encodes
	files := map[string][]byte{contractFile: out.Bytes()}
	return Plan{Name: c.Name, Declarations: files[contractFile], Files: files, IntentDigest: digestOf(files[contractFile])}, nil
}

// raiseForLifecycle raises a 2.x pactoVersion below 2.4, where the service
// lifecycle arrived, to 2.4 when the draft carries one; any other version
// stays as declared.
func raiseForLifecycle(root, svc *yaml.Node) {
	pv := mapValue(root, "pactoVersion")
	if pv == nil || mapValue(svc, "lifecycle") == nil {
		return
	}
	if v, err := mmsemver.NewVersion(pv.Value); err == nil && v.Major() == 2 && v.Minor() < 4 {
		pv.Value = "2.4"
	}
}

// setPath applies one edit path of a lifecycle change. addDep: a golden
// path's dependencies.<name> may also add the offering it bundles.
func setPath(root, svc *yaml.Node, key string, v any, addDep bool) error {
	if key == "service.summary" {
		switch s, isString := v.(string); {
		case v == nil:
			dropKey(svc, "summary")
		case isString && s != "":
			setScalar(svc, "summary", s)
		default:
			return refusal.New(refusal.ArgumentInvalid, "edit."+key, "The field "+key+" takes one line of text, or null to drop it")
		}
		return nil
	}
	if field, ok := strings.CutPrefix(key, "service.owner."); ok {
		return setOwner(svc, key, field, v)
	}
	if field, ok := strings.CutPrefix(key, "service.lifecycle."); ok {
		lc := ensureMap(svc, "lifecycle")
		switch s, isString := v.(string); {
		case v == nil:
			dropKey(lc, field)
		case isString:
			setScalar(lc, field, s)
		default:
			return refusal.New(refusal.ArgumentInvalid, "edit."+key, "The field "+key+" takes a string, or null to drop it")
		}
		if len(lc.Content) == 0 {
			dropKey(svc, "lifecycle")
		}
		return nil
	}
	return setDependency(root, key, v, addDep)
}

// setDependency applies a dependencies.<name> edit path: null drops the
// dependency, and on a golden path a mapping adds the offering it bundles.
func setDependency(root *yaml.Node, key string, v any, addDep bool) error {
	name, _ := strings.CutPrefix(key, "dependencies.")
	if dep, ok := strings.CutSuffix(name, ".compatibility"); ok {
		return setCompatibility(root, key, dep, v)
	}
	if m, ok := v.(map[string]any); ok && addDep {
		return addDependency(root, key, name, m)
	}
	if v != nil {
		return refusal.New(refusal.ArgumentInvalid, "edit."+key, "a dependency is dropped by setting it to null; add one with pacto edit")
	}
	deps := mapValue(root, "dependencies")
	if deps != nil {
		for i, d := range deps.Content {
			if n := mapValue(d, "name"); n != nil && n.Value == name {
				deps.Content = slices.Delete(deps.Content, i, i+1)
				return nil
			}
		}
	}
	return refusal.New(refusal.ArgumentInvalid, "edit."+key, fmt.Sprintf("the contract declares no dependency named %s", name))
}

// setCompatibility sets the range of the dependency named dep: one line of
// the contract, so a person widens it from the finding that asks for it.
func setCompatibility(root *yaml.Node, key, dep string, v any) error {
	r, ok := v.(string)
	if !ok || strings.TrimSpace(r) == "" {
		return refusal.New(refusal.ArgumentInvalid, "edit."+key, "The field "+key+" takes the range of versions the service accepts, such as ^1.0.0")
	}
	if deps := mapValue(root, "dependencies"); deps != nil {
		for _, d := range deps.Content {
			if n := mapValue(d, "name"); n != nil && n.Value == dep {
				setScalar(d, "compatibility", strings.TrimSpace(r))
				return nil
			}
		}
	}
	return refusal.New(refusal.ArgumentInvalid, "edit."+key, fmt.Sprintf("the contract declares no dependency named %s", dep))
}

// mapValue is the value of key in mapping m, nil when absent.
func mapValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// ensureMap is the mapping at key in m, added when absent.
func ensureMap(m *yaml.Node, key string) *yaml.Node {
	if n := mapValue(m, key); n != nil {
		return n
	}
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, n)
	return n
}

// setScalar sets key in m to the string s.
func setScalar(m *yaml.Node, key, s string) {
	if n := mapValue(m, key); n != nil {
		n.Kind, n.Tag, n.Value, n.Content = yaml.ScalarNode, "!!str", s, nil
		return
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s})
}

// dropKey removes key from m.
func dropKey(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = slices.Delete(m.Content, i, i+2)
			return
		}
	}
}

// addDependency appends the dependency name to a golden path's contract: the
// offering it bundles, by its OCI reference and an optional compatibility
// range, required by every service created from it (#600 M15l D4).
func addDependency(root *yaml.Node, key, name string, m map[string]any) error {
	ref, _ := m["ref"].(string)
	if !strings.HasPrefix(ref, "oci://") {
		return refusal.New(refusal.ArgumentInvalid, "edit."+key+".ref", "a bundled offering names its oci:// reference")
	}
	compat, isString := m["compatibility"].(string)
	if m["compatibility"] != nil && !isString {
		return refusal.New(refusal.ArgumentInvalid, "edit."+key+".compatibility", "compatibility takes a version range, such as ^1.0.0")
	}
	deps := mapValue(root, "dependencies")
	if deps == nil {
		deps = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "dependencies"}, deps)
	}
	for _, d := range deps.Content {
		if n := mapValue(d, "name"); n != nil && n.Value == name {
			return refusal.New(refusal.ArgumentInvalid, "edit."+key, fmt.Sprintf("the contract already declares a dependency named %s", name))
		}
	}
	d := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	setScalar(d, "name", name)
	setScalar(d, "ref", ref)
	d.Content = append(d.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "required"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
	if compat != "" {
		setScalar(d, "compatibility", compat)
	}
	deps.Content = append(deps.Content, d)
	return nil
}

// RemovalAction is the Audit log action of a delete or a retire c, on every
// surface and in the demo alike: "removed" when it leaves no version of its
// object (a delete always does), the word the Remove service dialog uses,
// and "retired" when versionsLeft.
func RemovalAction(c Change, versionsLeft bool) string {
	if c.Action == ActionRetire && versionsLeft {
		return "retired"
	}
	return "removed"
}
