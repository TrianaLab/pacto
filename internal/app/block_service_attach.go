package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// attachEdit is one attachment of a service edit's attach
// (block.AttachPath): the configuration that claims the attachable and the
// one it attaches to, empty for the service itself.
type attachEdit struct {
	Attachable string `json:"attachable"`
	Target     string `json:"target"`
}

// attachConfigs is the service an attach edit reads: its configurations,
// those the edit adds included, resolved, its environments and where each
// added configuration sits in the edit's add_configuration_refs.
type attachConfigs struct {
	cfgs  map[string]contract.Configuration
	refs  validation.ConfigRefs
	res   validation.ValidationResult
	envs  []string
	added map[string]int
}

// attachInto resolves the attach of set against files, every file of the
// revision of repo edited, through block.Attach, the one attach rule: each
// attachable configuration's name is set at the input its target takes
// (the target's inline values in pacto.yaml, or the values of the entry of
// add_configuration_refs that adds it), and attaching to the service itself
// sets nothing, since its claim is the attachment. It answers the files and
// set without attach, for pacto_edit to check. An attachment the target does not take
// is AttachmentNotAccepted, naming the targets of the service that take it.
func (s *Service) attachInto(ctx context.Context, repo string, files map[string][]byte, set map[string]any) (map[string][]byte, map[string]any, error) {
	raw, ok := set[block.AttachPath]
	if !ok {
		return files, set, nil
	}
	rest := maps.Clone(set)
	delete(rest, block.AttachPath)
	var edits []attachEdit
	data, _ := json.Marshal(raw) //nolint:errchkjson // decoded JSON always re-encodes
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&edits); err != nil {
		return nil, nil, refusal.New(refusal.ArgumentInvalid, "edit."+block.AttachPath, "The field attach takes [{attachable, target}], each a configuration name: "+err.Error())
	}
	c, err := contract.Parse(bytes.NewReader(files[DefaultContractPath]))
	if err != nil {
		return nil, nil, refusal.New(refusal.ContractInvalid, DefaultContractPath, err.Error())
	}
	sc, err := s.attachConfigs(ctx, repo, c, files, rest)
	if err != nil {
		return nil, nil, err
	}
	for i, e := range edits {
		at := fmt.Sprintf("edit.%s[%d]", block.AttachPath, i)
		a, ok := sc.side(e.Attachable)
		if !ok {
			return nil, nil, refusal.New(refusal.ArgumentInvalid, at+".attachable", sc.unusable(e.Attachable).String())
		}
		t, ok := sc.side(e.Target)
		if !ok {
			return nil, nil, refusal.New(refusal.ArgumentInvalid, at+".target", refusal.Clause(sc.unusable(e.Target).String())+"; or leave target empty to attach to the service itself")
		}
		out, r := block.Attach(a, t, sc.envs)
		if r != nil {
			r.Path = at
			if len(out) == 0 {
				if ok := sc.accepting(a, e.Attachable); len(ok) > 0 {
					r = r.WithCLI("attach it to one of: " + strings.Join(ok, ", "))
				}
			}
			return nil, nil, r
		}
		for _, o := range out {
			if o.Input == block.AttachClaim {
				continue
			}
			files, rest = sc.setValue(files, rest, e.Target, o.Input, e.Attachable)
		}
	}
	return files, rest, nil
}

// attachConfigs reads c, the revision of repo whose files are files, with
// the configurations add (the edit's add_configuration_refs) adds, each by
// its name, resolved as validation resolves them.
func (s *Service) attachConfigs(ctx context.Context, repo string, c *contract.Contract, files map[string][]byte, rest map[string]any) (attachConfigs, error) {
	sc := attachConfigs{cfgs: map[string]contract.Configuration{}, added: map[string]int{}}
	var added []contract.Configuration
	data, _ := json.Marshal(rest["add_configuration_refs"]) //nolint:errchkjson // decoded JSON always re-encodes
	if err := json.Unmarshal(data, &added); err != nil {
		return sc, refusal.New(refusal.ArgumentInvalid, "edit.add_configuration_refs", "The field add_configuration_refs takes [{name, ref, configuration, values}]: "+err.Error())
	}
	for i, cfg := range added {
		if cfg.Name != "" { // an unnamed one is named by pacto_edit, and attaches nothing here
			sc.added[cfg.Name] = i
			c.Configurations = append(c.Configurations, cfg)
		}
	}
	for _, cfg := range c.Configurations {
		sc.cfgs[cfg.Name] = cfg
	}
	for _, e := range c.Environments {
		sc.envs = append(sc.envs, e.Name)
	}
	sc.refs, sc.res = validation.ResolveConfigRefs(ctx, c, mapFS(files), validation.ConfigRefOptions{Resolver: s.PolicyResolver(contract.OCIScheme + repo)})
	return sc, nil
}

// unusable is why name is no configuration an attach takes, the real
// problem rather than a guess (cold test r11 C25): the service declares
// none of that name (naming the closest), its ref is no oci:// reference,
// or the ref did not resolve to an offering (with the resolver's reason).
func (sc attachConfigs) unusable(name string) refusal.Text {
	cfg, ok := sc.cfgs[name]
	switch {
	case !ok:
		return refusal.Sentence("the service declares no configuration " + name + contract.DidYouMean(name, slices.Sorted(maps.Keys(sc.cfgs))) +
			": attach names configurations, the names of configurations or add_configuration_refs, never a block ref")
	case !strings.HasPrefix(cfg.Ref, contract.OCIScheme):
		return refusal.Sentence("configuration " + name + " names its offering as " + cmp.Or(cfg.Ref, "no ref") + ", which is no oci:// reference: give it ref " +
			contract.OCIScheme + strings.TrimPrefix(cfg.Ref, "/") + ", as pacto_block_list answers it")
	}
	why := ""
	for _, e := range sc.res.Errors {
		if strings.Contains(e.Path, name) || strings.Contains(e.Message, cfg.Ref) {
			why = ": " + e.Message
			break
		}
	}
	return refusal.Sentence("configuration " + name + " names " + cfg.Ref + ", which did not resolve to an offering" + why)
}

// side is the configuration name as the attach rule reads it, the service
// itself for ""; false when the service declares no configuration name
// that names an offering by ref.
func (sc attachConfigs) side(name string) (block.AttachSide, bool) {
	if name == "" {
		return block.AttachSide{Offering: contract.AttachService}, true
	}
	r, ok := sc.refs[name]
	if !ok || r.Provider == nil {
		return block.AttachSide{}, false
	}
	out := block.AttachSide{Offering: r.Provider.Service.Name, Interface: r.Interface}
	switch {
	case r.Offering != nil:
		out.Offering = r.Offering.Service.Offering
	case r.Provider.Interface != nil:
		// a portable claim names the interface itself
		out.Interface = &adapterkit.Bundle{Contract: r.Provider, Files: adapterkit.FilesOf(r.ProviderFS)}
	}
	if r.Adapters != nil {
		out.Adapters = *r.Adapters
	}
	out.Class, _ = sc.cfgs[name].Values[schemax.ClassProperty].(string)
	return out, true
}

// accepting names the targets of the service that take the attachable a,
// the configuration name: each other configuration, then the service
// itself.
func (sc attachConfigs) accepting(a block.AttachSide, name string) []string {
	var out []string
	for _, n := range slices.Sorted(maps.Keys(sc.cfgs)) {
		if t, ok := sc.side(n); ok && n != name {
			if _, r := block.Attach(a, t, sc.envs); r == nil {
				out = append(out, n)
			}
		}
	}
	if _, r := block.Attach(a, block.AttachSide{Offering: contract.AttachService}, sc.envs); r == nil {
		out = append(out, "the service itself (an empty target)")
	}
	return out
}

// setValue sets input, a dotted path of the values of the configuration
// target, to value: in the entry of add_configuration_refs that adds it,
// else in pacto.yaml, which parsed.
func (sc attachConfigs) setValue(files map[string][]byte, rest map[string]any, target, input, value string) (map[string][]byte, map[string]any) {
	segs := strings.Split(input, ".")
	if i, ok := sc.added[target]; ok {
		var refs []map[string]any
		data, _ := json.Marshal(rest["add_configuration_refs"]) //nolint:errchkjson // read above
		_ = json.Unmarshal(data, &refs)
		refs[i]["values"] = setPath(refs[i]["values"], segs, value)
		rest["add_configuration_refs"] = refs
		return files, rest
	}
	var m map[string]any
	_ = contract.DecodeYAML(files[DefaultContractPath], &m) // it parsed as a contract
	cfgs, _ := m["configurations"].([]any)
	for _, raw := range cfgs {
		if cfg, _ := raw.(map[string]any); cfg["name"] == target {
			cfg["values"] = setPath(cfg["values"], segs, value)
		}
	}
	files = maps.Clone(files)
	files[DefaultContractPath], _ = yaml.Marshal(m) //nolint:errcheck // decoded YAML always encodes
	return files, rest
}

// setPath is node, a values object, with the dotted path segs set to v;
// a missing object on the way is added.
func setPath(node any, segs []string, v any) map[string]any {
	m, _ := node.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	if len(segs) == 1 {
		m[segs[0]] = v
		return m
	}
	m[segs[0]] = setPath(m[segs[0]], segs[1:], v)
	return m
}
