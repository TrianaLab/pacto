package block

import (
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
		if !slices.ContainsFunc(spec.EditPaths, func(p string) bool { return pathMatches(p, key) }) {
			return withoutKey(refusal.New(refusal.ArgumentInvalid, "edit."+key, editPathsWhy(spec)), spec, c, key)
		}
	}
	return nil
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
	delete(e.Set, key)
	c.Edit = &e
	call := CallOf(c, nil)
	r = r.WithClosest(closest)
	r.CLI, r.MCP, r.Corrected = call.CLI, call.MCP, true
	return r
}

// editPathsWhy names the paths a kind's change sets, or that it sets none.
func editPathsWhy(spec KindSpec) string {
	if len(spec.EditPaths) == 0 {
		return A(spec.Kind) + " block takes no edit paths: set its values instead"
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
