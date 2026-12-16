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
	"path"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// DefaultTTL is how long a draft stays pending when nobody says.
const DefaultTTL = 7 * 24 * time.Hour

// States a draft closes in.
const (
	StatePublished = "published"
	StateWithdrawn = "withdrawn"
)

// ActorPerson is the ActorClass of a draft a signed-in person stored on
// any service, such as "Ask for access" on the service whose allow list
// admits theirs; an agent's draft is "agent".
const ActorPerson = "person"

// Draft is one pending draft, an agent's or a person's.
type Draft struct {
	// ID names the draft: its expiry (Unix seconds) and a content digest.
	ID           string       `json:"id"`
	Kind         block.Kind   `json:"kind"`
	Name         string       `json:"name,omitempty"`
	Change       block.Change `json:"change"`
	IntentDigest string       `json:"intentDigest"`
	// Author is the caller as the server knew them, AuthorSource how
	// (reviewed by the apiserver, a verified token subject or local), and
	// ActorClass agent or person (ActorPerson).
	Author       string    `json:"author"`
	AuthorSource string    `json:"authorSource"`
	ActorClass   string    `json:"actorClass"`
	CreatedAt    time.Time `json:"createdAt"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

// Closed is how a draft left the pending list.
type Closed struct {
	ID    string    `json:"id"`
	State string    `json:"state"`
	By    string    `json:"by"`
	At    time.Time `json:"at"`
	Ref   string    `json:"ref,omitempty"`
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
