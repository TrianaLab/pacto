package app

import (
	"errors"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The skeleton of a brand-new interface: its core configuration, its XRD
// and the group the XRD defines its kind in.
const (
	scratchCore  = "configuration/" + contract.CoreConfiguration + ".schema.json"
	scratchXRD   = "crossplane/xrd.yaml"
	scratchGroup = "catalog.pacto.trianalab.io"
)

// planCanonicalScratch drafts a brand-new interface or adapter (start
// scratch): a skeleton bundle named by c, then c's edit paths set over it
// as an edit of a published revision sets them. An interface's XRD is
// written from its core and its outputs, so the two agree; the interface
// core check refuses a draft whose XRD still does not (InterfaceInvalid),
// such as an output that echoes no core field. Nothing is written.
func planCanonicalScratch(c block.Change) (block.Plan, error) {
	if !contract.ValidServiceName(c.Name) {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "name", "a new "+string(c.Kind)+" names itself: a lower-case name of letters, digits and dashes")
	}
	if c.Owner != "" && !contract.ValidSlug(c.Owner) {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "owner", "the owner is a team name: lower-case letters, digits and dashes, such as team-platform")
	}
	var set map[string]any
	if c.Edit != nil {
		set = c.Edit.Set
	}
	files, _, err := canonicalEditor(c.Kind, set)("", canonicalSkeleton(c))
	if err != nil {
		return block.Plan{}, err
	}
	if c.Kind == block.KindInterface {
		if err := xrdStatus(files); err != nil {
			return block.Plan{}, refusal.New(refusal.InterfaceInvalid, "interface.outputs", err.Error())
		}
	}
	return block.Plan{Name: c.Name, Declarations: files[DefaultContractPath], Files: files, IntentDigest: filesDigest(files)}, nil
}

// canonicalSkeleton is the smallest bundle of c's kind: the contract that
// names it, its version and owner and, for an interface, the interface
// block, a closed core with the reserved extensions and the XRD that
// defines the interface's kind with the same spec.
func canonicalSkeleton(c block.Change) map[string][]byte {
	head := "pactoVersion: \"" + contract.Current() + "\"\nservice:\n  name: " + c.Name + "\n  version: " + firstVersion + "\n"
	if c.Owner != "" {
		head += "  owner: {team: " + c.Owner + "}\n"
	}
	if c.Kind == block.KindAdapter {
		return map[string][]byte{DefaultContractPath: []byte(head)}
	}
	kind, plural := pascal(c.Name), strings.ReplaceAll(c.Name, "-", "")+"s"
	head += "interface:\n  apiVersion: " + scratchGroup + "/v1\n  kind: " + kind + "\n  xrd: " + scratchXRD + "\n" +
		"configurations:\n  - {name: " + contract.CoreConfiguration + ", schema: " + scratchCore + ", required: true}\n"
	core := `{"type": "object", "additionalProperties": false, "properties": {"extensions": {"type": "object"}}}` + "\n"
	xrd := "apiVersion: apiextensions.crossplane.io/v2\nkind: CompositeResourceDefinition\nmetadata: {name: " + plural + "." + scratchGroup + "}\n" +
		"spec:\n  group: " + scratchGroup + "\n  names: {kind: " + kind + ", plural: " + plural + "}\n  scope: Namespaced\n  versions:\n" +
		"    - name: v1\n      served: true\n      referenceable: true\n      schema:\n        openAPIV3Schema:\n          type: object\n          properties:\n" +
		"            spec:\n              type: object\n              properties:\n" +
		"                extensions: {type: object, x-kubernetes-preserve-unknown-fields: true}\n" +
		"            status: {type: object}\n"
	return map[string][]byte{DefaultContractPath: []byte(head), scratchCore: []byte(core), scratchXRD: []byte(xrd)}
}

// xrdStatus declares, in the status of every version of the scratch XRD,
// each output status path the interface declares, typed as the core field
// it echoes or a string.
func xrdStatus(files map[string][]byte) error {
	c, err := contract.Parse(strings.NewReader(string(files[DefaultContractPath])))
	if err != nil || c.Interface == nil {
		return err
	}
	var core struct {
		Properties map[string]map[string]any `json:"properties"`
	}
	_ = yaml.Unmarshal(files[scratchCore], &core) // the core check refuses a core that does not read
	for _, st := range c.Interface.Outputs.Status {
		node := map[string]any{"type": "string"}
		if t := core.Properties[st.Echoes]["type"]; t != nil {
			node["type"] = t
		}
		segs := []string{"schema", "openAPIV3Schema", "properties", "status"}
		for _, s := range strings.Split(st.Path, ".") {
			segs = append(segs, "properties", s)
		}
		if err := setXRDPath(files, scratchXRD, segs, node); err != nil {
			return err
		}
	}
	return nil
}

// setXRDPath sets segs, from a version of the XRD file name of files, to
// v in every version.
func setXRDPath(files map[string][]byte, name string, segs []string, v any) error {
	var xrd map[string]any
	if err := yaml.Unmarshal(files[name], &xrd); err != nil {
		return err
	}
	spec, _ := xrd["spec"].(map[string]any)
	versions, _ := spec["versions"].([]any)
	if len(versions) == 0 {
		return errors.New("the embedded XRD " + name + " serves no version to declare the field in")
	}
	for _, ver := range versions {
		if m, ok := ver.(map[string]any); ok {
			setNested(m, segs, v)
		}
	}
	out, err := yaml.Marshal(xrd)
	files[name] = out
	return err
}

// pascal is name in PascalCase, each dash a word break: object-store is
// ObjectStore.
func pascal(name string) string {
	var b strings.Builder
	for _, w := range strings.Split(name, "-") {
		if w != "" {
			b.WriteString(strings.ToUpper(w[:1]) + w[1:])
		}
	}
	return b.String()
}
