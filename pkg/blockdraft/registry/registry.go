// Package registry stores the pending block drafts (pkg/blockdraft) in the
// installation's drafts repository, <registry>/pacto-drafts: each draft is
// one write-once draft-<id> tag, and a closed draft (published or
// withdrawn) gets a second write-once closed-<id> tag.
//
// Experimental: not covered by semantic versioning.
package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/pkg/blockdraft"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const (
	// ArtifactType is the artifact type of a pending draft.
	ArtifactType = "application/vnd.pacto.block-draft.v1"
	// ClosedType is the artifact type of a draft's closure.
	ClosedType = "application/vnd.pacto.block-draft-closed.v1"
	// MaxDraftBytes bounds one encoded draft.
	MaxDraftBytes = 256 << 10
	draftPrefix   = "draft-"
	closedPrefix  = "closed-"
)

// MaxPending bounds the pending drafts of one repository: a write past it
// is refused, and a listing past it fails, never truncates. A var so a test
// can lower it.
var MaxPending = 500

// Store is the drafts repository of one registry.
type Store struct {
	repo *remote.Repository
	// Registry is the registry the drafts are published under, and
	// Repository its drafts repository, <registry>/pacto-drafts.
	Registry, Repository string
	// TTL is how long a new draft stays pending (blockdraft.DefaultTTL when zero).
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
func (s *Store) Put(ctx context.Context, d blockdraft.Draft) (blockdraft.Draft, error) {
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
func (s *Store) List(ctx context.Context) ([]blockdraft.Draft, error) {
	ids, err := s.pending(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]blockdraft.Draft, 0, len(ids))
	for _, id := range ids {
		d, err := s.read(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b blockdraft.Draft) int { return strings.Compare(b.ID, a.ID) })
	return out, nil
}

// Get is the pending draft id; NotFound when it was never stored, closed
// or expired.
func (s *Store) Get(ctx context.Context, id string) (blockdraft.Draft, error) {
	ids, err := s.pending(ctx)
	if err != nil {
		return blockdraft.Draft{}, err
	}
	if !slices.Contains(ids, id) {
		return blockdraft.Draft{}, blockdraft.NotPending(id)
	}
	return s.read(ctx, id)
}

// Close closes the pending draft id in state, by who, naming ref for a
// publish. A draft closed already, or never pending, is NotFound.
func (s *Store) Close(ctx context.Context, id, state, by, ref string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	raw, _ := json.Marshal(blockdraft.Closed{ID: id, State: state, By: by, At: s.now().UTC(), Ref: ref}) // strings and a time; cannot fail
	// ponytail: two closes racing leave the loser ErrTagTaken, said as is
	return ocireferrer.PushWriteOnce(ctx, s.repo, ocireferrer.Build(ClosedType, ClosedType+"+json", raw, nil, nil), closedPrefix+id)
}

func (s *Store) ttl() time.Duration {
	if s.TTL > 0 {
		return s.TTL
	}
	return blockdraft.DefaultTTL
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
func (s *Store) read(ctx context.Context, id string) (blockdraft.Draft, error) {
	raw, _, err := ocireferrer.Fetch(ctx, s.repo, draftPrefix+id, ArtifactType, MaxDraftBytes)
	if err != nil {
		return blockdraft.Draft{}, err
	}
	var d blockdraft.Draft
	if err := json.Unmarshal(raw, &d); err != nil || d.ID != id {
		return blockdraft.Draft{}, fmt.Errorf("the draft %s in %s is malformed", id, s.Repository)
	}
	return d, nil
}
