package block

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"path"
	"reflect"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// AcceptArg is one dependency range a change accepts, as the block tools
// and routes take it.
type AcceptArg struct {
	Field string `json:"field"`
	Range string `json:"range"`
}

// ChangeArgs is one change as pacto_block_plan and POST /api/block/plan
// take it: typed JSON values, never key=value, so the same input reaches
// the kernel as the same Change on every surface.
type ChangeArgs struct {
	Kind         string                    `json:"kind"`
	Name         string                    `json:"name"`
	Action       string                    `json:"action"`
	Registry     string                    `json:"registry"`
	Version      string                    `json:"version"`
	Owner        string                    `json:"owner"`
	Start        json.RawMessage           `json:"start"`
	Language     string                    `json:"language"`
	Variables    map[string]any            `json:"variables"`
	Without      []string                  `json:"without"`
	Block        string                    `json:"block"`
	Values       map[string]any            `json:"values"`
	Environments map[string]map[string]any `json:"environments"`
	Accept       []AcceptArg               `json:"accept"`
	Overlay      map[string]any            `json:"overlay"`
	// Edit sets fields of the kind's document by dotted path; its key
	// reset lists the keys dropped back to their defaults.
	Edit       map[string]any `json:"edit"`
	OnBehalfOf string         `json:"on_behalf_of"`
	// AcceptVulnerability is the vulnerability a service owner accepts.
	AcceptVulnerability *AcceptVulnerability `json:"accept_vulnerability"`
	// Origin is the surface that drew the change: canvas, or empty.
	Origin string `json:"origin"`
	// AvailableIn is the environments the same set's platform map change
	// offers an offering in.
	AvailableIn []string `json:"available_in"`
}

// startArgs is a change's start: exactly one key, each the
// kernel's start of the same name.
type startArgs struct {
	Scratch *struct {
		Dir        string            `json:"dir"`
		Interfaces []InlineInterface `json:"interfaces"`
		Domain     string            `json:"domain"`
	} `json:"scratch"`
	Workload   *string     `json:"workload"`
	Inferred   *string     `json:"inferred"`
	Wrap       *WrapSource `json:"wrap"`
	GoldenPath *string     `json:"golden_path"`
	Catalog    *string     `json:"catalog"`
	Import     *string     `json:"import"`
	External   *struct {
		Identity   string            `json:"identity"`
		Offering   string            `json:"offering"`
		Interfaces []InlineInterface `json:"interfaces"`
	} `json:"external"`
	UpgradeOrigin *struct {
		To string `json:"to"`
	} `json:"upgrade_origin"`
	Revision *struct {
		Digest string `json:"digest"`
	} `json:"revision"`
	AdoptLive *bool `json:"adopt_live"`
}

// StartKeys are the keys a start takes, as the tool documents them.
const StartKeys = "scratch {dir} or {interfaces: [{name, port, protocol}], domain}, workload, inferred, wrap, golden_path, catalog, import, external {identity, offering, interfaces}, upgrade_origin {to}, revision {digest} or adopt_live (true)"

// jsonWhy is a decoding error of the argument arg in plain words, never Go's
// own (a struct type, a Go field name): a value of the wrong JSON type names
// the field and the type it takes (unified audit U20).
func jsonWhy(arg string, err error) string {
	var te *json.UnmarshalTypeError
	if !errors.As(err, &te) {
		return err.Error()
	}
	field := arg
	if te.Field != "" {
		field += "." + te.Field
	}
	want := map[reflect.Kind]string{reflect.Struct: "an object", reflect.Map: "an object", reflect.Slice: "a list", reflect.String: "a string",
		reflect.Bool: "true or false", reflect.Pointer: "an object"}[te.Type.Kind()]
	return field + " is " + cmp.Or(map[string]string{"string": "a string", "number": "a number", "bool": "true or false", "array": "a list", "object": "an object"}[te.Value], te.Value) +
		", and it takes " + cmp.Or(want, "a "+te.Type.Kind().String())
}

// startOf is the kernel start raw names: nil for none, a refusal for an
// unknown key or more than one start.
func startOf(raw json.RawMessage) (*Start, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var a startArgs
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return nil, refusal.New(refusal.ArgumentInvalid, "start", "The field start takes one of "+StartKeys+": "+jsonWhy("start", err))
	}
	ref := func(s *string) *Ref {
		if s == nil {
			return nil
		}
		r := ParseRef(*s)
		return &r
	}
	s := &Start{Workload: a.Workload, Wrap: a.Wrap, Inferred: ref(a.Inferred), GoldenPath: ref(a.GoldenPath), Catalog: ref(a.Catalog), Import: ref(a.Import)}
	if a.Scratch != nil {
		s.Scratch = &Scratch{Dir: a.Scratch.Dir, Interfaces: a.Scratch.Interfaces, Domain: a.Scratch.Domain}
	}
	if a.External != nil {
		s.External = &ExternalRef{Identity: a.External.Identity, Offering: a.External.Offering, Interfaces: a.External.Interfaces}
	}
	if a.UpgradeOrigin != nil {
		s.UpgradeOrigin = ref(&a.UpgradeOrigin.To)
	}
	if a.Revision != nil {
		s.Revision = &Ref{Digest: a.Revision.Digest}
	}
	s.AdoptLive = a.AdoptLive != nil && *a.AdoptLive
	var keys map[string]json.RawMessage
	_ = json.Unmarshal(raw, &keys) // it decoded above
	if len(keys) != 1 {
		return nil, refusal.New(refusal.ArgumentInvalid, "start", "The field start names exactly one of "+StartKeys)
	}
	return s, nil
}

// goldenPathOptions sets the skeleton (language), the template variables
// and the offerings left out (without) a golden-path start creates with;
// any of them on another start is ArgumentInvalid.
func (a ChangeArgs) goldenPathOptions(start *Start) error {
	for _, o := range []struct {
		path, why string
		set       bool
	}{{"language", "language picks a golden path's skeleton", a.Language != ""}, {"variables", "variables set a golden path's template variables", a.Variables != nil},
		{"without", "without leaves out what a golden path requests", a.Without != nil}} {
		if o.set && start.Name() != "golden-path" {
			return refusal.New(refusal.ArgumentInvalid, o.path, o.why+": they go with start golden_path")
		}
	}
	if start != nil {
		start.Skeleton, start.Variables, start.Without = a.Language, a.Variables, a.Without
	}
	return nil
}

// Change is the kernel change a names; a refusal for a start that names
// no known key or more than one.
func (a ChangeArgs) Change() (Change, error) {
	c := Change{Kind: Kind(a.Kind), Name: a.Name, Registry: a.Registry, Version: a.Version, Owner: a.Owner,
		Action: Action(a.Action), OnBehalfOf: a.OnBehalfOf, Origin: a.Origin, AvailableIn: a.AvailableIn}
	if a.Origin != "" && a.Origin != OriginCanvas {
		return c, refusal.New(refusal.ArgumentInvalid, "origin", "The field origin is "+OriginCanvas+" or empty, never "+a.Origin)
	}
	start, err := startOf(a.Start)
	if err != nil {
		return c, err
	}
	c.Start = start
	if err := a.goldenPathOptions(start); err != nil {
		return c, err
	}
	if start != nil && start.Revision != nil {
		start.Revision.Repo = path.Join(a.Registry, a.Name) // a revision pins a digest of the subject's repository, as pacto block plan names it
	}
	c.Edit, err = a.edit()
	return c, err
}

// edit is the edit a names; nil when a names none.
func (a ChangeArgs) edit() (*Edit, error) {
	if a.Values == nil && a.Environments == nil && a.Accept == nil && a.Overlay == nil && a.Block == "" && a.Edit == nil && a.AcceptVulnerability == nil {
		return nil, nil
	}
	e := &Edit{Values: a.Values, Environments: a.Environments, Vulnerability: a.AcceptVulnerability}
	if err := e.paths(a.Edit); err != nil {
		return nil, err
	}
	for _, r := range a.Accept {
		e.Accept = append(e.Accept, AcceptRange(r))
	}
	if a.Overlay != nil {
		e.Overlay, _ = json.Marshal(a.Overlay) // a decoded JSON object always marshals
	}
	if a.Block != "" {
		r := ParseRef(a.Block)
		e.Block = &r
	}
	return e, nil
}

// paths sets e's Set and Reset from edit: its key reset is the keys reset
// to their defaults, a list of strings, and every other key a path set to
// its value.
func (e *Edit) paths(edit map[string]any) error {
	for key, v := range edit {
		if key != "reset" {
			if e.Set == nil {
				e.Set = map[string]any{}
			}
			e.Set[key] = v
			continue
		}
		keys, _ := v.([]any)
		for _, k := range keys {
			if s, ok := k.(string); ok {
				e.Reset = append(e.Reset, s)
			}
		}
		if len(e.Reset) != len(keys) || keys == nil {
			return refusal.New(refusal.ArgumentInvalid, "edit.reset", "reset lists the keys dropped back to their defaults, as strings")
		}
	}
	return nil
}
