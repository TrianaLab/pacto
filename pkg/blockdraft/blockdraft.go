// Package blockdraft stores the pending block drafts an agent plans over
// HTTP: unsigned, written by the reviewed caller as an agent, never applied.
// Each draft is one write-once tag in the installation's drafts repository;
// a person publishes it with their own signature through the block kernel,
// and the author or a person withdraws it. A closed draft (published or
// withdrawn) gets a second write-once tag, and a draft past its expiry is
// no longer pending. Nothing that decides reads a draft: a publish plans the
// change again and refuses one that moved.
//
// Experimental: not covered by semantic versioning.
package blockdraft

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const (
	// ArtifactType is the artifact type of a pending draft.
	ArtifactType = "application/vnd.pacto.block-draft.v1"
	// ClosedType is the artifact type of a draft's closure.
	ClosedType = "application/vnd.pacto.block-draft-closed.v1"
	// DefaultTTL is how long a draft stays pending when nobody says.
	DefaultTTL = 7 * 24 * time.Hour
	// MaxDraftBytes bounds one encoded draft.
	MaxDraftBytes = 256 << 10
	draftPrefix   = "draft-"
	closedPrefix  = "closed-"
)

// MaxPending bounds the pending drafts of one repository: a write past it
// is refused, and a listing past it fails, never truncates. A var so a test
// can lower it.
var MaxPending = 500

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
	// Author is the caller as the server knew them, AuthorSource how
	// (reviewed by the apiserver, a verified token subject or local).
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

// Store is the drafts repository of one registry.
type Store struct {
	repo *remote.Repository
	// Registry is the registry the drafts are published under, and
	// Repository its drafts repository, <registry>/pacto-drafts.
	Registry, Repository string
	// TTL is how long a new draft stays pending (DefaultTTL when zero).
	TTL time.Duration
	now func() time.Time
}

// Open opens the drafts repository under registry with keychain kc, its
// writes guarded to that one repository.
func Open(registry string, kc authn.Keychain, insecure []string) (*Store, error) {
	path := oci.InstallationRepository(registry, oci.DraftsRepository)
	repo, err := ocireferrer.Open(path, ocireferrer.Options{Keychain: kc, Insecure: insecure, Scope: oci.NewPushScope("", path)})
	if err != nil {
		return nil, err
	}
	return &Store{repo: repo, Registry: registry, Repository: path, now: time.Now}, nil
}

// Put stores d as pending: it sets CreatedAt, ExpiresAt and ID and answers
// the stored draft.
func (s *Store) Put(ctx context.Context, d Draft) (Draft, error) {
	ids, err := s.pending(ctx)
	if err != nil {
		return d, err
	}
	if len(ids) >= MaxPending {
		return d, refusal.New(refusal.NotAllowed, "drafts", fmt.Sprintf("%s holds %d pending drafts, the most it keeps: a person publishes or withdraws one first (pacto block drafts)", s.Repository, MaxPending))
	}
	d.CreatedAt = s.now().UTC().Truncate(time.Second)
	d.ExpiresAt = d.CreatedAt.Add(s.ttl())
	d.ID = ""
	raw, err := json.Marshal(d)
	if err != nil {
		return d, err
	}
	sum := sha256.Sum256(raw)
	d.ID = strconv.FormatInt(d.ExpiresAt.Unix(), 10) + "-" + hex.EncodeToString(sum[:])[:16]
	raw, _ = json.Marshal(d) // it marshalled one line above
	if len(raw) > MaxDraftBytes {
		return d, refusal.New(refusal.ArgumentInvalid, "values", fmt.Sprintf("the draft is %d bytes, more than the %d a pending draft holds", len(raw), MaxDraftBytes))
	}
	art := ocireferrer.Build(ArtifactType, ArtifactType+"+json", raw, nil, nil)
	return d, ocireferrer.PushWriteOnce(ctx, s.repo, art, draftPrefix+d.ID)
}

// List is every pending draft, newest first (by ID, whose expiry leads).
func (s *Store) List(ctx context.Context) ([]Draft, error) {
	ids, err := s.pending(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Draft, 0, len(ids))
	for _, id := range ids {
		d, err := s.read(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b Draft) int { return strings.Compare(b.ID, a.ID) })
	return out, nil
}

// Get is the pending draft id; NotFound when it was never stored, closed
// or expired.
func (s *Store) Get(ctx context.Context, id string) (Draft, error) {
	ids, err := s.pending(ctx)
	if err != nil {
		return Draft{}, err
	}
	if !slices.Contains(ids, id) {
		return Draft{}, notPending(id)
	}
	return s.read(ctx, id)
}

// Close closes the pending draft id in state, by who, naming ref for a
// publish. A draft closed already, or never pending, is NotFound.
func (s *Store) Close(ctx context.Context, id, state, by, ref string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	raw, _ := json.Marshal(Closed{ID: id, State: state, By: by, At: s.now().UTC(), Ref: ref}) // strings and a time; cannot fail
	// ponytail: two closes racing leave the loser ErrTagTaken, said as is
	return ocireferrer.PushWriteOnce(ctx, s.repo, ocireferrer.Build(ClosedType, ClosedType+"+json", raw, nil, nil), closedPrefix+id)
}

func (s *Store) ttl() time.Duration {
	if s.TTL > 0 {
		return s.TTL
	}
	return DefaultTTL
}

// pending is the ids of the drafts neither closed nor expired, read from
// the tags alone.
func (s *Store) pending(ctx context.Context) ([]string, error) {
	tags, err := ocireferrer.Tags(ctx, s.repo, "")
	if ocireferrer.RepositoryNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	closed := map[string]bool{}
	for _, t := range tags {
		if id, ok := strings.CutPrefix(t, closedPrefix); ok {
			closed[id] = true
		}
	}
	now := s.now().Unix()
	var ids []string
	for _, t := range tags {
		id, ok := strings.CutPrefix(t, draftPrefix)
		if !ok || closed[id] {
			continue
		}
		exp, _, _ := strings.Cut(id, "-")
		if at, err := strconv.ParseInt(exp, 10, 64); err == nil && at > now {
			ids = append(ids, id)
		}
	}
	if len(ids) > MaxPending {
		return nil, fmt.Errorf("%s lists %d pending drafts, more than the %d a read takes", s.Repository, len(ids), MaxPending)
	}
	return ids, nil
}

// read fetches the draft id; a payload that does not name id is an error.
func (s *Store) read(ctx context.Context, id string) (Draft, error) {
	raw, _, err := ocireferrer.Fetch(ctx, s.repo, draftPrefix+id, ArtifactType, MaxDraftBytes)
	if err != nil {
		return Draft{}, err
	}
	var d Draft
	if err := json.Unmarshal(raw, &d); err != nil || d.ID != id {
		return Draft{}, fmt.Errorf("the draft %s in %s is malformed", id, s.Repository)
	}
	return d, nil
}

func notPending(id string) error {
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
	for _, r := range pinnedRefs(c) {
		if !scope[r.Repo] && block.DocumentRef(r) == nil {
			return "block"
		}
	}
	if repo := subjectRepo(c); repo != "" && !scope[repo] {
		return "name"
	}
	return ""
}

// pinnedRefs are the blocks change c names by reference: the block its
// values fill and the block its start reads.
func pinnedRefs(c block.Change) []block.Ref {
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
// with no start (an edit, an acceptance, a delete or a retire of a
// service, offering or golden path), "" for a change that starts a block
// or changes an installation's own document.
func subjectRepo(c block.Change) string {
	if c.Start != nil || c.Name == "" || (c.Kind != block.KindService && c.Kind != block.KindOffering && c.Kind != block.KindGoldenPath) {
		return ""
	}
	if name, ok := strings.CutPrefix(c.Name, "oci://"); ok {
		return block.ParseRef(name).Repo
	}
	return path.Join(c.Registry, c.Name)
}
