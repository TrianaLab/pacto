package app

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// editsCanonical says c edits a published interface or adapter revision:
// it sets fields with no start or a revision start that pins the one
// edited.
func editsCanonical(c block.Change) bool {
	return c.Edit != nil && len(c.Edit.Set) > 0 && (c.Start == nil || c.Start.Revision != nil)
}

// planCanonicalEdit plans c, an edit of a published interface (its core,
// its outputs, its XRD) or adapter (its producers.yaml mapping and its
// Compositions), as an edited bundle graded against the revision it edits,
// at the version the grade needs. Nothing is written; the kind's suite
// (interface core, conformance kit) judges the edited bundle.
func planCanonicalEdit(ctx context.Context, s *Service, c block.Change) (block.Plan, error) {
	d, err := s.revisionDraftWith(ctx, c, canonicalEditor(c.Kind, c.Edit.Set))
	if err != nil {
		return block.Plan{}, err
	}
	return block.Plan{Name: path.Base(d.repo), Declarations: d.files[DefaultContractPath], Files: d.files, Diff: d.diff,
		IntentDigest: filesDigest(d.files)}, nil
}

// publishCanonicalEdit publishes the edited revision p planned, planned
// again so what is signed is what was reviewed.
func publishCanonicalEdit(ctx context.Context, s *Service, p block.Plan, a block.Approval) (block.Ref, error) {
	d, err := s.revisionDraftWith(ctx, p.Change, canonicalEditor(p.Change.Kind, p.Change.Edit.Set))
	if err != nil {
		return block.Ref{}, err
	}
	return publishDraft(ctx, s, p, a, d.repo, d.version, d.files, "the edited "+string(p.Change.Kind))
}

// canonicalEditor sets each key of set (block.InterfaceEditPaths or
// block.AdapterEditPaths) in the file of the bundle it names, in key order;
// null removes the key, or the Composition. A core property set on an
// interface is set on the spec of its embedded XRD too, so the two never
// disagree (validation.InterfaceRefusals).
func canonicalEditor(kind block.Kind, set map[string]any) fileEditor {
	return func(_ string, files map[string][]byte) (map[string][]byte, any, error) {
		files = maps.Clone(files)
		for _, key := range slices.Sorted(maps.Keys(set)) {
			if err := setCanonical(kind, files, key, set[key]); err != nil {
				return nil, nil, refusal.New(refusal.ArgumentInvalid, "edit."+key, err.Error())
			}
		}
		return files, nil, nil
	}
}

// setCanonical sets one edit path key of kind to v in files.
func setCanonical(kind block.Kind, files map[string][]byte, key string, v any) error {
	segs := strings.Split(key, ".")
	switch {
	case key == "version" || key == "summary":
		return setFile(files, DefaultContractPath, []string{"service", key}, v)
	case key == "owner":
		return setFile(files, DefaultContractPath, []string{"service", "owner", "team"}, v)
	case kind == block.KindInterface && segs[0] == "interface":
		return setFile(files, DefaultContractPath, segs, v)
	case kind == block.KindInterface && segs[0] == "core":
		return setCore(files, segs[1:], v)
	case kind == block.KindAdapter && key == "implements":
		return setFile(files, DefaultContractPath, []string{"service", "implements", "ref"}, v)
	case kind == block.KindAdapter && segs[0] == "compositions":
		name := "crossplane/" + segs[1] + ".yaml"
		if v == nil {
			delete(files, name)
			return nil
		}
		data, err := yaml.Marshal(v)
		files[name] = data
		return err
	}
	return setFile(files, block.ProducersFile, segs, v) // an adapter's mapping
}

// setFile sets segs in the YAML file name of files (a new file when
// absent) to v.
func setFile(files map[string][]byte, name string, segs []string, v any) error {
	data, err := setYAML(files[name], segs, v)
	if err == nil {
		files[name] = data
	}
	return err
}

// setCore sets segs (properties.<property> or required) in the core
// schema of the interface in files and, for a property, the same node at
// spec.<property> of every version of its embedded XRD.
func setCore(files map[string][]byte, segs []string, v any) error {
	c, err := contract.Parse(strings.NewReader(string(files[DefaultContractPath])))
	if err != nil {
		return err
	}
	core := c.SchemaOf(contract.CoreConfiguration)
	if core == "" || c.Interface == nil {
		return errNoCore
	}
	if err := setJSONFile(files, core, segs, v); err != nil || segs[0] != "properties" || c.Interface.XRD == "" {
		return err
	}
	return setXRDSpec(files, c.Interface.XRD, segs[1], v)
}

// errNoCore is why an interface's core is not set: it declares none.
var errNoCore = errors.New("the interface has no " + contract.CoreConfiguration + " configuration with a schema, which holds its core")

// setJSONFile sets segs in the JSON document name of files to v, null
// removing the key, and writes it back indented.
func setJSONFile(files map[string][]byte, name string, segs []string, v any) error {
	doc := map[string]any{}
	if raw := files[name]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return err
		}
	}
	setNested(doc, segs, v)
	out, err := json.MarshalIndent(doc, "", "  ")
	files[name] = append(out, '\n')
	return err
}

// setNested sets segs in m to v, creating each mapping on the way; nil
// removes the last key. A segment that holds no mapping is replaced by one.
func setNested(m map[string]any, segs []string, v any) {
	for _, seg := range segs[:len(segs)-1] {
		next, ok := m[seg].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[seg] = next
		}
		m = next
	}
	if last := segs[len(segs)-1]; v == nil {
		delete(m, last)
	} else {
		m[last] = v
	}
}

// setXRDSpec sets property to v under spec in the openAPIV3Schema of every
// version of the XRD file name of files.
func setXRDSpec(files map[string][]byte, name, property string, v any) error {
	var xrd map[string]any
	if err := yaml.Unmarshal(files[name], &xrd); err != nil {
		return err
	}
	spec, _ := xrd["spec"].(map[string]any)
	versions, _ := spec["versions"].([]any)
	if len(versions) == 0 {
		return errors.New("the embedded XRD " + name + " serves no version to declare the core field in")
	}
	for _, ver := range versions {
		if m, ok := ver.(map[string]any); ok {
			setNested(m, []string{"schema", "openAPIV3Schema", "properties", "spec", "properties", property}, v)
		}
	}
	out, err := yaml.Marshal(xrd)
	files[name] = out
	return err
}
