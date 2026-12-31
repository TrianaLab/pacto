// Package blockdraft defines the pending block drafts an agent plans over
// HTTP: unsigned, written by the reviewed caller as an agent, never applied.
// A person publishes one with their own signature through the block kernel,
// and the author or a person withdraws it; a draft past its expiry is no
// longer pending. Nothing that decides reads a draft: a publish plans the
// change again and refuses one that moved. pkg/blockdraft/registry stores
// them in the installation's drafts repository.
//
// Experimental: not covered by semantic versioning.
package blockdraft

import (
	"cmp"
	"encoding/json"
	"maps"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/shellquote"
)

// DefaultTTL is how long a draft stays pending when nobody says.
const DefaultTTL = 7 * 24 * time.Hour

// States a draft closes in.
const (
	StatePublished = "published"
	StateWithdrawn = "withdrawn"
)

// Draft is one pending agent draft.
type Draft struct {
	// ID names the draft: its expiry (Unix seconds) and a content digest.
	ID           string       `json:"id"`
	Kind         block.Kind   `json:"kind"`
	Name         string       `json:"name,omitempty"`
	Change       block.Change `json:"change"`
	IntentDigest string       `json:"intentDigest"`
	// Preview is the environment of the preview the draft is a reviewed plan
	// of (preview-<id>), "" for a draft a person publishes: a person starts
	// it with pacto block preview --pending <id> (cold test r16 C22).
	Preview string `json:"preview,omitempty"`
	// PreviewFlags are the flags beyond --pending and --registry the
	// person's pacto block preview takes for a preview draft (its offering,
	// values, lifetime and change set, PreviewFlags), so the draft names its
	// one start command (AcceptCommand, cold test r17 M14).
	PreviewFlags string `json:"previewFlags,omitempty"`
	// BaseDigest is the head of the block's repository the draft was
	// planned on ("" for a new block): the revision its review diffs
	// against, and a draft whose block moved since is stale.
	BaseDigest string `json:"baseDigest,omitempty"`
	// Author is the caller as the server knew them, AuthorSource how
	// (reviewed by the apiserver, a verified token subject or local).
	Author       string `json:"author"`
	AuthorSource string `json:"authorSource"`
	// OnBehalfOf is the person an agent's draft is written for, as the
	// agent named them (pacto block publish --draft --on-behalf-of,
	// pacto_block_publish on_behalf_of): every listing names it beside the
	// author, so a draft never loses the person it is for (unified audit
	// R14-32, RC89). Empty for a person's own ask.
	OnBehalfOf string    `json:"onBehalfOf,omitempty"`
	ActorClass string    `json:"actorClass"`
	CreatedAt  time.Time `json:"createdAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
}

// Closed is how a draft left the pending list.
type Closed struct {
	ID    string    `json:"id"`
	State string    `json:"state"`
	By    string    `json:"by"`
	At    time.Time `json:"at"`
	Ref   string    `json:"ref,omitempty"`
}

// AcceptCommand is the one command a person runs to accept the pending
// drafts ds stored under registry, the same on every surface that wrote or
// lists them (the CLI, MCP and pacto block drafts, cold test r17 C21 and
// M14): the drafts of one preview start together with pacto block preview
// and the flags the preview took; each other draft publishes with pacto
// block publish --pending.
func AcceptCommand(registry string, ds ...Draft) string {
	if len(ds) == 0 {
		return ""
	}
	if ds[0].Preview != "" {
		cmd := "pacto block preview"
		for _, d := range ds {
			cmd += " --pending " + d.ID
		}
		return cmd + " --registry " + registry + ds[0].PreviewFlags
	}
	cmds := make([]string, len(ds))
	for i, d := range ds {
		cmds[i] = "pacto block publish --pending " + d.ID + " --registry " + registry
	}
	return strings.Join(cmds, " && ")
}

// AcceptCommandOf is the command a person accepts d with, d one of all
// the pending drafts: a preview's drafts start together, so its command
// names every draft of the same preview. pacto block drafts and
// pacto_block_drafts both answer it (cold test r18 R18-6).
func AcceptCommandOf(registry string, d Draft, all []Draft) string {
	group := []Draft{d}
	if d.Preview != "" {
		group = slices.DeleteFunc(slices.Clone(all), func(o Draft) bool { return o.Preview != d.Preview })
		if !slices.ContainsFunc(group, func(o Draft) bool { return o.ID == d.ID }) {
			group = append(group, d) // all may not hold d, a draft read on its own
		}
	}
	return AcceptCommand(registry, group...)
}

// PreviewFlags are the flags of a preview's start beyond --pending and
// --registry, as pacto block preview takes them: the environment offering
// and its compatibility, the values it sets, its lifetime and its change set.
func PreviewFlags(offering, compatibility string, values map[string]any, ttl time.Duration, changeSet string) string {
	var out string
	if offering != "" {
		out += " --offering " + shellquote.Quote(offering)
	}
	if compatibility != "" {
		out += " --compatibility " + shellquote.Quote(compatibility)
	}
	if len(values) > 0 {
		v, _ := json.Marshal(values) // decoded from JSON, so it encodes
		out += " --values " + shellquote.Quote(string(v))
	}
	if ttl > 0 {
		out += " --ttl " + strconv.Itoa(int(ttl/time.Minute)) + "m"
	}
	if changeSet != "" {
		out += " --change-set " + changeSet
	}
	return out
}

// NotPending is the refusal of a draft id that is not pending.
func NotPending(id string) error {
	return refusal.New(refusal.NotFound, "draft", "no pending draft "+id+": it was published, withdrawn or expired (pacto block drafts lists the pending ones)")
}

// Page is the drafts of ds (newest first, as List answers them) after the
// draft ID after names, at most limit of them, and the ID the next page
// starts after ("" on the last). A draft closed since the previous page
// moves nothing: the position is an ID, never an index.
func Page(ds []Draft, after string, limit int) ([]Draft, string) {
	i := 0
	if after != "" {
		i, _ = slices.BinarySearchFunc(ds, after, func(d Draft, id string) int { return strings.Compare(id, d.ID) })
		if i < len(ds) && ds[i].ID == after {
			i++
		}
	}
	end := min(i+limit, len(ds))
	if end < len(ds) {
		return ds[i:end], ds[end-1].ID
	}
	return ds[i:end], ""
}

// Outside is the field naming why change c lies outside scope, the bundle
// repositories a caller's view of the fleet holds: "block" for a block it
// pins (its values' block or its start's), "name" for the published
// service, offering or golden path it changes with no start; "" when c is
// in scope. An installation's own documents (a ladder, a gate, settings)
// are no one's block, so they are in every scope.
func Outside(c block.Change, scope map[string]bool) string {
	for _, r := range PinnedRefs(c) {
		if !scope[r.Repo] && block.DocumentRef(r) == nil {
			return "block"
		}
	}
	if repo := subjectRepo(c); repo != "" && !scope[repo] {
		return "name"
	}
	return ""
}

// PinnedRefs are the blocks change c names by reference: the block its
// values fill and the block its start reads.
func PinnedRefs(c block.Change) []block.Ref {
	var out []block.Ref
	if c.Edit != nil && c.Edit.Block != nil {
		out = append(out, *c.Edit.Block)
	}
	if s := c.Start; s != nil {
		for _, r := range []*block.Ref{s.Inferred, s.GoldenPath, s.Catalog, s.Import, s.UpgradeOrigin} {
			if r != nil && r.Repo != "" {
				out = append(out, *r)
			}
		}
	}
	return out
}

// subjectRepo is the repository of the published block change c changes
// with no start or a revision start pinning one of its versions (an edit,
// an acceptance, a delete or a retire of a service, offering or golden
// path), "" for a change that starts a block or changes an installation's
// own document.
func subjectRepo(c block.Change) string {
	if c.Start != nil && c.Start.Revision == nil || c.Name == "" || (c.Kind != block.KindService && c.Kind != block.KindOffering && c.Kind != block.KindGoldenPath) {
		return ""
	}
	if name, ok := strings.CutPrefix(c.Name, "oci://"); ok {
		return block.ParseRef(name).Repo
	}
	return path.Join(c.Registry, c.Name)
}

// Repeat is the pending draft of ds that d repeats, nil when none: one
// action is one draft (unified audit R14-08 and R14-32, RC46 and RC89), so
// a store writing d again answers the pending one instead. A repeat has
// d's intent digest, author, person it is for and preview. A draft with no
// intent digest repeats nothing.
func Repeat(ds []Draft, d Draft) *Draft {
	for i := range ds {
		o := &ds[i]
		if d.IntentDigest != "" && o.IntentDigest == d.IntentDigest && o.Author == d.Author && For(*o) == For(d) && o.Preview == d.Preview {
			return o
		}
	}
	return nil
}

// For is the person draft d is written for: its OnBehalfOf, else the one
// its change names.
func For(d Draft) string { return cmp.Or(d.OnBehalfOf, d.Change.OnBehalfOf) }

// Byline is how every listing names who wrote draft d and for whom, the
// same words on the CLI, MCP and the dashboard: "<author> (<class>)", then
// " for <person>" when an agent wrote it for someone.
func Byline(d Draft) string {
	out := d.Author + " (" + d.ActorClass + ")"
	if p := For(d); p != "" {
		out += " for " + p
	}
	return out
}

// Open is the pending draft of ds that author holds on the block kind and
// name name, nil when they hold none: the one draft a person keeps per
// object, which every new change of theirs joins (Join).
func Open(ds []Draft, author string, kind block.Kind, name string) *Draft {
	for i := range ds {
		if d := &ds[i]; d.Author == author && d.Kind == kind && d.Name == name && name != "" {
			return d
		}
	}
	return nil
}

// Join is change next planned on top of open, the change of a person's open
// draft on the same block: one edit holding both, next winning where both set
// the same field. It reports false when the two cannot be one change: either
// starts or removes the block, they name different blocks or previews, or
// both set a different overlay, values block or vulnerability exception.
func Join(open, next block.Change) (block.Change, bool) {
	edits := func(c block.Change) bool { return c.Start == nil && (c.Action == "" || c.Action == block.ActionEdit) }
	if !edits(open) || !edits(next) || open.Kind != next.Kind || open.Name != next.Name || open.Registry != next.Registry || open.Preview != next.Preview {
		return next, false
	}
	j := open
	j.Version, j.Owner = cmp.Or(next.Version, open.Version), cmp.Or(next.Owner, open.Owner)
	j.Origin, j.OnBehalfOf = cmp.Or(next.Origin, open.Origin), cmp.Or(next.OnBehalfOf, open.OnBehalfOf)
	a, b := open.Edit, next.Edit
	if a == nil || b == nil {
		j.Edit = cmpPtr(b, a)
		return j, true
	}
	e, ok := joinEdits(a, b)
	if !ok {
		return next, false
	}
	j.Edit = e
	return j, true
}

// joinEdits is edit b planned on top of edit a, false when both set a
// different overlay, values block or vulnerability exception.
func joinEdits(a, b *block.Edit) (*block.Edit, bool) {
	for _, pair := range [][2]any{{a.Overlay, b.Overlay}, {a.Block, b.Block}, {a.Vulnerability, b.Vulnerability}} {
		if !empty(pair[0]) && !empty(pair[1]) && !reflect.DeepEqual(pair[0], pair[1]) {
			return nil, false
		}
	}
	e := &block.Edit{}
	e.Overlay = cmpBytes(b.Overlay, a.Overlay)
	e.Block, e.Vulnerability = cmpPtr(b.Block, a.Block), cmpPtr(b.Vulnerability, a.Vulnerability)
	e.Set = joined(a.Set, b.Set)
	e.Values = joined(a.Values, b.Values)
	e.Environments = joinedEnvironments(a.Environments, b.Environments)
	for _, r := range a.Accept {
		if !slices.ContainsFunc(b.Accept, func(x block.AcceptRange) bool { return x.Field == r.Field }) {
			e.Accept = append(e.Accept, r)
		}
	}
	e.Accept = append(e.Accept, b.Accept...)
	// a key b sets is no longer reset, and a key b resets is no longer set
	for _, k := range a.Reset {
		if _, set := b.Set[k]; !set && !slices.Contains(b.Reset, k) {
			e.Reset = append(e.Reset, k)
		}
	}
	e.Reset = append(e.Reset, b.Reset...)
	for _, k := range b.Reset {
		delete(e.Set, k)
	}
	return e, true
}

func joinedEnvironments(a, b map[string]map[string]any) map[string]map[string]any {
	if a == nil && b == nil {
		return nil
	}
	out := map[string]map[string]any{}
	for env, v := range a {
		out[env] = maps.Clone(v)
	}
	for env, v := range b {
		out[env] = joined(out[env], v)
	}
	return out
}

func joined(a, b map[string]any) map[string]any {
	if a == nil && b == nil {
		return nil
	}
	out := maps.Clone(a)
	if out == nil {
		out = map[string]any{}
	}
	maps.Copy(out, b)
	return out
}

func empty(v any) bool {
	r := reflect.ValueOf(v)
	return !r.IsValid() || r.IsZero() || (r.Kind() == reflect.Slice && r.Len() == 0)
}

func cmpBytes(a, b []byte) []byte {
	if len(a) > 0 {
		return a
	}
	return b
}

func cmpPtr[T any](a, b *T) *T {
	if a != nil {
		return a
	}
	return b
}

// Matching is the drafts of ds whose name holds q, ignoring case, as a
// block listing's q keeps blocks (unified audit R8-32: pacto block list --q
// team-postgres said no match beside the pending draft of team-postgres).
// An empty q matches none: a listing names pending drafts only when it
// searches.
func Matching(ds []Draft, q string) []Draft {
	if q == "" {
		return nil
	}
	var out []Draft
	for _, d := range ds {
		if strings.Contains(strings.ToLower(d.Name), strings.ToLower(q)) {
			out = append(out, d)
		}
	}
	return out
}
