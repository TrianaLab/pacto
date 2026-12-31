package block

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// PartsPath is the edit path that makes an offering a composed offering
// (D3): service.parts, [{name, ref, values, open}].
const PartsPath = "parts"

// MaxPartDepth is how deep composed offerings nest through their parts.
const MaxPartDepth = 8

// PartReader reads the offering a pinned part reference names: its
// contract and its closed parameter schema; a nil contract when it does
// not read.
type PartReader func(ref string) (*contract.Contract, schemax.Doc)

// DecodeParts is the parts an edit's parts value names, refused
// ArgumentInvalid when it is no list of two or more {name, ref, values,
// open}.
func DecodeParts(raw any) ([]contract.Part, error) {
	var parts []contract.Part
	data, _ := json.Marshal(raw) //nolint:errchkjson // decoded JSON always re-encodes
	if err := json.Unmarshal(data, &parts); err != nil {
		return nil, refusal.New(refusal.ArgumentInvalid, PartsPath, "The field parts takes [{name, ref, values, open}]: "+err.Error()).WithCLI(ComposedOfferingCLI).WithMCP(ComposedOfferingMCP)
	}
	if len(parts) < 2 {
		return nil, refusal.New(refusal.ArgumentInvalid, PartsPath, "A composed offering is made of two or more offerings: name each part").WithCLI(ComposedOfferingCLI).WithMCP(ComposedOfferingMCP)
	}
	return parts, nil
}

// ComposeRefusal judges the pinned parts of the composed offering published
// in repo (D3), the one rule every planner of one runs: each part reads as
// an offering, none holds repo at any depth (BlockCycle) and each open
// field of a part that is no composed offering is a field its schema
// declares (ParameterNotDeclared). nil when every part passes.
func ComposeRefusal(repo string, parts []contract.Part, read PartReader) error {
	for i, p := range parts {
		at := fmt.Sprintf("%s[%d]", PartsPath, i)
		pc, params := read(p.Ref)
		if pc == nil || pc.Service.Offering == "" && len(pc.Service.Parts) == 0 {
			return refusal.New(refusal.ArgumentInvalid, at+".ref", "The reference "+p.Ref+" is no offering: a part is an offering pacto block list --kind offering lists")
		}
		if ParseRef(contract.TrimOCIScheme(p.Ref)).Repo == repo || holds(pc, repo, read, 1) {
			return refusal.New(refusal.BlockCycle, at+".ref", "The part "+p.Name+" holds "+repo+" itself: a composed offering never contains itself")
		}
		for j, f := range p.Open {
			// ponytail: a composed part's open paths name its parts' fields, judged where a service claims it
			if len(pc.Service.Parts) == 0 && schemax.NodeAt(map[string]any(params), strings.Split(f, ".")) == nil {
				return refusal.New(refusal.ParameterNotDeclared, fmt.Sprintf("%s.open[%d]", at, j), "The part "+p.Name+" declares no field "+f+": leave open a field its schema declares")
			}
		}
	}
	return nil
}

// holds says the composed offering c, or a composed part of it down to
// MaxPartDepth, has a part published in repo; deeper counts as holding it.
func holds(c *contract.Contract, repo string, read PartReader, depth int) bool {
	if len(c.Service.Parts) > 0 && depth > MaxPartDepth {
		return true
	}
	for _, p := range c.Service.Parts {
		if ParseRef(contract.TrimOCIScheme(p.Ref)).Repo == repo {
			return true
		}
		if pc, _ := read(p.Ref); pc != nil && holds(pc, repo, read, depth+1) { // a part that does not read holds nothing here: its own plan judges it
			return true
		}
	}
	return false
}

// PartNames is each part of the composed offering raw declares, by name,
// under name: a plan's head and parts; nil for any other contract.
func PartNames(name string, raw []byte) map[string][]string {
	c, err := contract.Parse(strings.NewReader(string(raw)))
	if err != nil || len(c.Service.Parts) == 0 {
		return nil
	}
	names := make([]string, len(c.Service.Parts))
	for i, p := range c.Service.Parts {
		names[i] = p.Name
	}
	return map[string][]string{name: names}
}

// ClaimRefs is refs, a service edit's add_configuration_refs, with each
// entry whose offering is composed (read answers parts) expanded into one
// configuration per part (D3), named <claim>-<part> with partOf: <claim>:
// the one expansion every service planner runs. The entry's values map
// each part's name to the values the service sets for it, merged over the
// composer's; a part the offering lacks is ParameterNotDeclared and a
// field its composer did not leave open ParameterHidden. A composed part
// expands in place, its parts under the same claim. expanded says any
// entry was.
func ClaimRefs(refs []any, read PartReader) (out []any, expanded bool, err error) {
	for i, raw := range refs {
		m, _ := raw.(map[string]any)
		ref, _ := m["ref"].(string)
		parts := partsAt(ref, read)
		if parts == nil {
			out = append(out, raw)
			continue
		}
		expanded = true
		claim, _ := m["name"].(string)
		claim = cmp.Or(claim, path.Base(ParseRef(contract.TrimOCIScheme(ref)).Repo))
		values, _ := m["values"].(map[string]any)
		entries, err := expandParts(claim, claim, parts, values, fmt.Sprintf("edit.add_configuration_refs[%d].values", i), read, 1)
		if err != nil {
			return nil, false, err
		}
		for _, e := range entries {
			if req, ok := m["required"]; ok {
				e["required"] = req
			}
			out = append(out, e)
		}
	}
	return out, expanded, nil
}

// partsAt is the parts of the composed offering the pinned oci:// ref
// names, nil for any other reference or one that does not read.
func partsAt(ref string, read PartReader) []contract.Part {
	if !strings.HasPrefix(ref, contract.OCIScheme) || ParseRef(contract.TrimOCIScheme(ref)).Digest == "" {
		return nil
	}
	if c, _ := read(ref); c != nil {
		return c.Service.Parts
	}
	return nil
}

// expandParts is one configuration entry per part of parts, each named
// prefix-<part>, carrying partOf: claim and the values (by part name) set
// over the composer's.
func expandParts(claim, prefix string, parts []contract.Part, values map[string]any, at string, read PartReader, depth int) ([]map[string]any, error) {
	for _, k := range slices.Sorted(maps.Keys(values)) {
		if !slices.ContainsFunc(parts, func(p contract.Part) bool { return p.Name == k }) {
			return nil, refusal.New(refusal.ParameterNotDeclared, at+"."+k, "The offering has no part "+k+": set values under the name of one of its parts")
		}
	}
	var out []map[string]any
	for _, p := range parts {
		mine, _ := values[p.Name].(map[string]any)
		for _, f := range leafPaths(mine, "") {
			if !slices.ContainsFunc(p.Open, func(o string) bool { return f == o || strings.HasPrefix(f, o+".") }) {
				return nil, refusal.New(refusal.ParameterHidden, at+"."+p.Name+"."+f, "The composed offering sets "+p.Name+"."+f+" for every service: leave it out, or set a field it leaves open ("+
					cmp.Or(strings.Join(p.Open, ", "), "none")+")")
			}
		}
		merged := mergeOver(p.Values, mine)
		name := prefix + "-" + p.Name
		if sub := partsAt(p.Ref, read); sub != nil {
			if depth >= MaxPartDepth {
				return nil, refusal.New(refusal.BlockCycle, at+"."+p.Name, "The part "+p.Name+" nests deeper than "+fmt.Sprint(MaxPartDepth)+" composed offerings")
			}
			nested, err := expandParts(claim, name, sub, merged, at+"."+p.Name, read, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, nested...)
			continue
		}
		e := map[string]any{"name": name, "ref": p.Ref, "partOf": claim}
		if len(merged) > 0 {
			e["values"] = merged
		}
		out = append(out, e)
	}
	return out, nil
}

// leafPaths is the dotted path of every value of m that is no object.
func leafPaths(m map[string]any, prefix string) []string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if sub, ok := m[k].(map[string]any); ok && len(sub) > 0 {
			out = append(out, leafPaths(sub, prefix+k+".")...)
			continue
		}
		out = append(out, prefix+k)
	}
	return out
}

// mergeOver is over set on a copy of base, object by object; neither is
// changed.
func mergeOver(base, over map[string]any) map[string]any {
	out := maps.Clone(base)
	if out == nil {
		out = map[string]any{}
	}
	for k, v := range over {
		b, bok := out[k].(map[string]any)
		o, ook := v.(map[string]any)
		if bok && ook {
			out[k] = mergeOver(b, o)
			continue
		}
		out[k] = v
	}
	return out
}
