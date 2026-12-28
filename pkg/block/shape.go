package block

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// segment is one <name> of an edit path: a name a document key carries.
const segment = `[A-Za-z0-9][A-Za-z0-9_-]*`

// shapeOf refuses a change whose shape the kind's row does not take: a
// live start or a reset on a kind that reads nothing running, and a set
// path the kind's document does not list.
func shapeOf(spec KindSpec, c Change) *refusal.Refusal {
	if c.Start != nil && c.Start.AdoptLive && !spec.Live {
		return refusal.New(refusal.ArgumentInvalid, "start.adopt_live", A(spec.Kind)+" block keeps no running values to adopt: adopt_live starts a draft of a kind that reads what runs, such as settings")
	}
	if c.Edit == nil {
		return nil
	}
	if len(c.Edit.Reset) > 0 && !spec.Live {
		return refusal.New(refusal.ArgumentInvalid, "edit.reset", A(spec.Kind)+" block has no running values to reset: set its values instead")
	}
	for _, key := range slices.Sorted(maps.Keys(c.Edit.Set)) {
		if key == previewEnvironmentsKey && c.Preview != "" {
			continue // a preview's own environment is preview metadata, on every start a preview runs (cold test r13 B4)
		}
		if len(spec.EditPaths) == 0 {
			return asValues(refusal.New(refusal.ArgumentInvalid, "edit."+key, editPathsWhy(spec)), c)
		}
		if !slices.ContainsFunc(spec.EditPaths, func(p string) bool { return pathMatches(p, key) }) {
			return withoutKey(refusal.New(refusal.ArgumentInvalid, "edit."+key, editPathsWhy(spec)), spec, c, key)
		}
	}
	return nil
}

// asValues is r, the refusal of a set path on a kind whose change is its
// whole document (no edit paths), with its next step the caller's own call
// with every --set moved into the document --values-json carries, each at
// its dotted path (unified audit R16-13, RC18): one step to the form the
// kind takes, never one dropped --set per round trip.
func asValues(r *refusal.Refusal, c Change) *refusal.Refusal {
	e := *c.Edit
	e.Values = maps.Clone(e.Values)
	if e.Values == nil {
		e.Values = map[string]any{}
	}
	for _, key := range slices.Sorted(maps.Keys(e.Set)) {
		setDotted(e.Values, key, e.Set[key])
	}
	e.Set = nil
	c.Edit = &e
	call := CallOf(c, nil)
	return r.Corrects(call.CLI, call.MCP)
}

// withoutKey is r, the refusal of key, a set path the kind does not list,
// with its next step the caller's own call without that key, or with it
// renamed to the closest path the kind lists: never the rejected key again
// (unified audit R4-37).
func withoutKey(r *refusal.Refusal, spec KindSpec, c Change, key string) *refusal.Refusal {
	var listed []string
	for _, p := range spec.EditPaths {
		if !placeholder.MatchString(p) {
			listed = append(listed, p)
		}
	}
	closest := contract.Closest(key, listed)
	e := *c.Edit
	e.Set = maps.Clone(e.Set)
	if closest != "" && e.Set[closest] == nil {
		e.Set[closest] = e.Set[key]
	}
	value := e.Set[key]
	delete(e.Set, key)
	c.Edit = &e
	r = r.WithClosest(closest)
	if noOp(c) {
		// the call without the key plans nothing: name where the key is
		// set instead, never a plan that does nothing (unified audit R6-17)
		return elsewhere(r, c, key, value)
	}
	call := CallOf(c, nil)
	return r.Corrects(call.CLI, call.MCP)
}

// noOp reports whether c, a change with no start, changes nothing: no
// edit, no owner, version or action.
func noOp(c Change) bool {
	e := c.Edit
	return c.Start == nil && c.Owner == "" && c.Version == "" && c.Action == "" &&
		(e == nil || len(e.Set) == 0 && len(e.Values) == 0 && len(e.Environments) == 0 && len(e.Reset) == 0 &&
			len(e.Accept) == 0 && len(e.Overlay) == 0 && e.Block == nil && e.Vulnerability == nil)
}

// parameterKey is an offering's parameters.<field>[.<rest>]: a field
// consumers fill, which the interface the offering implements declares.
var parameterKey = regexp.MustCompile(`^parameters\.(` + segment + `)(?:\.(.+))?$`)

// elsewhere is r, the refusal of key on c's kind, with its next step where
// key is set: a parameter's default on the interface the offering
// implements (core.properties.<field>), the kind whose edit paths list it,
// else a read of c's schema, which lists every field it takes.
func elsewhere(r *refusal.Refusal, c Change, key string, value any) *refusal.Refusal {
	registry := cmp.Or(c.Registry, refusal.RegistryPlaceholder)
	if m := parameterKey.FindStringSubmatch(key); m != nil && c.Kind == KindOffering {
		v := value
		if m[2] != "" {
			v = map[string]any{m[2]: value}
		}
		call := CallOf(Change{Kind: KindInterface, Name: "<interface>", Registry: c.Registry}, map[string]any{"core.properties." + m[1]: v})
		r.Message += "; a field consumers fill, and its default, is the interface's: set core.properties." + m[1] +
			" (its type, default and x-pacto-tier) on the interface the offering implements"
		return r.Corrects(call.CLI, call.MCP)
	}
	for _, spec := range Kinds() {
		if spec.Kind != c.Kind && slices.ContainsFunc(spec.EditPaths, func(p string) bool { return pathMatches(p, key) }) {
			call := CallOf(Change{Kind: spec.Kind, Name: "<" + string(spec.Kind) + ">", Registry: c.Registry}, map[string]any{key: value})
			r.Message += "; " + key + " is set on " + A(spec.Kind)
			return r.Corrects(call.CLI, call.MCP)
		}
	}
	// the kind's schema, which lists every field it takes and reads for a
	// block not yet published too: never kind/name, NotFound until the
	// first publish (unified audit R16-13)
	cli, mcp := SchemaRead(c.Kind, registry)
	return r.Corrects(cli, mcp)
}

// editPathsWhy names the paths a kind's change sets, or that it sets none.
func editPathsWhy(spec KindSpec) string {
	if len(spec.EditPaths) == 0 {
		return A(spec.Kind) + " block takes its whole document as values, not edit paths: the next step plans every field you set as one values document"
	}
	why := A(spec.Kind) + " change sets only " + strings.Join(spec.EditPaths, ", ")
	if spec.Kind == KindLadder {
		why += "; " + ladderGatesKey
	}
	return why
}

// placeholder is a <name> in an edit path.
var placeholder = regexp.MustCompile(`<[a-z]+>`)

// pathMatches is whether key is an instance of pattern, each <name> of the
// pattern one segment of the key.
func pathMatches(pattern, key string) bool {
	return regexp.MustCompile("^" + placeholder.ReplaceAllString(regexp.QuoteMeta(pattern), segment) + "$").MatchString(key)
}

// InputSchemaCommand is the one command that reads the parameters of the
// block ref (an oci:// reference, or kind/name with --registry): every
// refusal about a value names it, never a fleet read that does not list an
// offering's parameters (unified audit R14-30, RC18).
func InputSchemaCommand(ref string) string {
	return "pacto block get " + shellQuote(ref) + " --detail input_schema"
}
