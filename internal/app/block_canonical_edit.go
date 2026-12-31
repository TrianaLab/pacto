package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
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
	c, err := s.pinImplements(ctx, c)
	if err != nil {
		return block.Plan{}, err
	}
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
	c, err := s.pinImplements(ctx, p.Change)
	if err != nil {
		return block.Ref{}, err
	}
	d, err := s.revisionDraftWith(ctx, c, canonicalEditor(c.Kind, c.Edit.Set))
	if err != nil {
		return block.Ref{}, err
	}
	return publishDraft(ctx, s, p, a, d.repo, d.version, d.files, "the edited "+string(p.Change.Kind))
}

// pinImplements is c with the implements edit of a published adapter
// pinned through the registry (unified audit RC95): an adapter follows
// newer revisions of the interface it implements now, so a ref to another
// interface's repository is ArgumentInvalid, and a version of that
// interface with no digest (oci://<interface>:<version>, as the
// interface plan's AdaptersMustFollow note names the version it
// publishes) is pinned to the digest the registry holds, NotPublished when
// it holds none. A ref that names no repository is left to the kernel,
// which resolves it as the test does. Every refusal's next step is the
// same plan pinned to the newest revision of the interface.
func (s *Service) pinImplements(ctx context.Context, c block.Change) (block.Change, error) {
	v, ok := c.Edit.Set["implements"].(string)
	if c.Kind != block.KindAdapter || !ok || !strings.Contains(v, "/") {
		return c, nil
	}
	caller := BlockCallerOf(ctx)
	repo := s.blockRepo(ctx, c, caller.Declare.Registry)
	_, _, b, err := newestPublished(ctx, s.store(caller.Declare), repo, AcceptOptions{})
	if err != nil || b.Contract.Service.Implements == nil {
		return c, nil // revisionDraftWith refuses what does not read
	}
	k := s.BlockKernel()
	now := block.ParseRef(b.Contract.Service.Implements.Ref).Repo
	newest := k.NewestPinned(ctx, now)
	r := block.ParseRef(v)
	refuse := func(code refusal.Code, msg string) (block.Change, error) {
		re := refusal.New(code, "edit.implements", msg)
		if newest != "" {
			call := block.CallOf(c, map[string]any{"implements": newest})
			_ = re.Corrects(call.CLI, call.MCP) // sets re in place
		}
		return c, re
	}
	switch {
	case r.Repo != now:
		return refuse(refusal.ArgumentInvalid, "The offering "+c.Name+" implements the interface at "+now+", and an adapter follows newer revisions of that interface only: "+
			r.Repo+" is another interface, which a new adapter implements")
	case r.Digest != "" || r.Version == "":
		return c, nil // the kernel resolves the digest, as the test does
	}
	head, err := s.store(caller.Declare).Head(ctx, r.Repo+":"+r.Version)
	if err != nil || head == nil {
		// publish first: the next step is the publish of the interface plan
		// (unified audit R13-34, RC18), never a listing
		return c, refusal.New(refusal.NotPublished, "edit.implements", "The repository "+r.Repo+" holds no version "+r.Version+
			": publish the plan of interface "+path.Base(r.Repo)+" that writes "+r.Version+" first (its plan file, or the pending draft pacto block drafts lists), then plan this adapter again").
			Corrects(refusal.PersonPublishCommand, `pacto_block_publish {"intent_digest":"<the interface plan's intent digest>","on_behalf_of":"`+refusal.AskPerson+`"}`)
	}
	set := maps.Clone(c.Edit.Set)
	set["implements"] = contract.OCIScheme + r.Repo + ":" + r.Version + "@" + head.Digest
	e := *c.Edit
	e.Set, c.Edit = set, &e
	return c, nil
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
				at := "edit." + key
				var sub fieldAt
				if errors.As(err, &sub) {
					at += sub.at // the part of the value it refuses (a property's default)
				}
				return nil, nil, refusal.New(refusal.ArgumentInvalid, at, validation.Sentence(err.Error())) // a field message is a sentence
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
	data, err := producer.SetYAML(files[name], segs, v)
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
	if len(segs) > 1 && segs[0] == "properties" && v != nil {
		if err := coreFieldError(segs[1], v); err != nil {
			return err
		}
	}
	if err := setJSONFile(files, core, segs, v); err != nil || segs[0] != "properties" || c.Interface.XRD == "" {
		return err
	}
	return setXRDSpec(files, c.Interface.XRD, segs[1], v)
}

// coreFieldError is why a core property cannot be named name or hold node
// v: a name that is no parameter name (schemax.ValidPropertyName), or a
// default its own type does not hold (R15-forms: the field form says this
// rule, never a copy of it). nil when it holds.
func coreFieldError(name string, v any) error {
	if !schemax.ValidPropertyName(name) {
		return fmt.Errorf("the name %q is no field name: start with a letter, then letters or digits, at most 63 characters", name)
	}
	node, _ := v.(map[string]any)
	d, set := node["default"]
	if !set || d == nil {
		return nil
	}
	holds := map[string]struct {
		ok   func(any) bool
		said string
	}{
		"integer": {integral, "a whole number"},
		"boolean": {func(x any) bool { _, ok := x.(bool); return ok }, "true or false"},
		"string":  {func(x any) bool { _, ok := x.(string); return ok }, "text"},
	}
	if t, _ := node["type"].(string); holds[t].ok != nil && !holds[t].ok(d) {
		return fieldAt{".default", fmt.Errorf("the default of %s is no %s: give %s", name, t, holds[t].said)}
	}
	return nil
}

// fieldAt is an error about the part at of the value an edit path sets (its
// refusal names edit.<path><at>), so a form shows it at that part's field.
type fieldAt struct {
	at string
	error
}

// integral reports whether x is a whole number, as JSON decodes one or as
// Go holds one.
func integral(x any) bool {
	switch n := x.(type) {
	case int, int32, int64:
		return true
	case float64:
		return n == math.Trunc(n)
	case json.Number:
		_, err := n.Int64()
		return err == nil
	}
	return false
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
	return setXRDPath(files, name, []string{"schema", "openAPIV3Schema", "properties", "spec", "properties", property}, v)
}
