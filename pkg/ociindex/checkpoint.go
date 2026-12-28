package ociindex

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// Checkpoint bounds.
const (
	// MaxCheckpointBytes bounds a checkpoint once decompressed.
	MaxCheckpointBytes = 2 << 30
	// MaxCheckpointTries bounds the checkpoints LoadCheckpoint tries, newest
	// first, before it starts from nothing.
	MaxCheckpointTries = 8
)

var (
	// ErrNotEmpty is returned by Restore on an index that holds a repository.
	ErrNotEmpty = errors.New("the index is not empty: restore a checkpoint before the first sync")
	// ErrNoCheckpoint is returned by LoadCheckpoint when no checkpoint
	// verified: the caller starts with a full walk.
	ErrNoCheckpoint = errors.New("no checkpoint verifies")
)

// CheckpointStore keeps signed checkpoints, such as OCI artifacts in Pacto's
// own repository (pkg/ociindex/registry). The index never trusts a payload
// Load did not verify.
type CheckpointStore interface {
	// Save stores payload and signs it.
	Save(ctx context.Context, payload []byte) error
	// List names the stored checkpoints, newest first.
	List(ctx context.Context) ([]string, error)
	// Load returns the payload of ref once its signature verifies, and an
	// error otherwise.
	Load(ctx context.Context, ref string) ([]byte, error)
}

// checkpointVersion is the format Checkpoint writes and Restore reads.
const checkpointVersion = 1

type checkpoint struct {
	Version int              `json:"version"`
	Repos   []repoCheckpoint `json:"repos"`
}

type repoCheckpoint struct {
	Path        string            `json:"path"`
	Tags        map[string]string `json:"tags"`
	Entries     []*Entry          `json:"entries"`
	Pending     []string          `json:"pending,omitempty"`
	NoReferrers bool              `json:"noReferrers,omitempty"`
	AsOf        time.Time         `json:"asOf"`
	ColdKeys    []byte            `json:"coldKeys,omitempty"` // 32 bytes per folded digest
	Summaries   []Summary         `json:"summaries,omitempty"`
	Buckets     []bucketCount     `json:"buckets,omitempty"`
}

type bucketCount struct {
	bucketKey
	Count int
}

// Checkpoint encodes the index (gzip JSON) for Restore. A repository never
// synced is left out: it has nothing to start from.
//
// ponytail: the whole index is encoded in memory under the read lock; stream
// it when a checkpoint outgrows a few hundred MiB.
func (ix *Index) Checkpoint() ([]byte, error) {
	ix.mu.RLock()
	c := checkpoint{Version: checkpointVersion}
	for _, path := range slices.Sorted(maps.Keys(ix.repos)) {
		if r := ix.repos[path]; r.synced {
			c.Repos = append(c.Repos, r.checkpoint(path))
		}
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	err := json.NewEncoder(zw).Encode(c)
	ix.mu.RUnlock()
	if err != nil {
		return nil, err
	}
	_ = zw.Close() // flushes into a bytes.Buffer, whose writes never fail
	return buf.Bytes(), nil
}

func (r *repo) checkpoint(path string) repoCheckpoint {
	rc := repoCheckpoint{Path: path, Tags: r.tags, Entries: r.sorted, Pending: slices.Sorted(maps.Keys(r.pending)), NoReferrers: r.noReferrers, AsOf: r.asOf}
	for k := range r.cold.keys {
		rc.ColdKeys = append(rc.ColdKeys, k[:]...)
	}
	rc.Summaries = slices.Collect(maps.Values(r.cold.summaries))
	for k, n := range r.cold.buckets {
		rc.Buckets = append(rc.Buckets, bucketCount{bucketKey: k, Count: n})
	}
	return rc
}

// Restore starts an empty index from a checkpoint: every repository reads as
// of its checkpoint until the next Sync brings the delta. A payload that does
// not decode, or would pass the index caps, changes nothing.
func (ix *Index) Restore(payload []byte) error {
	c, err := decodeCheckpoint(payload)
	if err != nil {
		return err
	}
	repos := map[string]*repo{}
	entries, folded := 0, 0
	for _, rc := range c.Repos {
		r, err := rc.repo()
		if err != nil {
			return err
		}
		repos[rc.Path] = r
		entries, folded = entries+len(r.items), folded+len(r.cold.keys)
	}
	if entries > ix.opts.MaxEntries || folded > ix.opts.MaxCold {
		return fmt.Errorf("the checkpoint holds %s and %d folded ones: %w", words.Count(entries, "entry", "entries"), folded, ErrFull)
	}
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if len(ix.repos) > 0 {
		return ErrNotEmpty
	}
	ix.repos = repos
	ix.recount()
	return nil
}

func decodeCheckpoint(payload []byte) (checkpoint, error) {
	var c checkpoint
	zr, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return c, fmt.Errorf("the checkpoint: %w", err)
	}
	dec := json.NewDecoder(io.LimitReader(zr, MaxCheckpointBytes))
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("the checkpoint: %w", err)
	}
	if c.Version != checkpointVersion {
		return c, fmt.Errorf("the checkpoint is version %d; this index reads version %d", c.Version, checkpointVersion)
	}
	return c, nil
}

func (rc repoCheckpoint) repo() (*repo, error) {
	if len(rc.ColdKeys)%32 != 0 {
		return nil, fmt.Errorf("the checkpoint of %s: folded keys are not 32 bytes each", rc.Path)
	}
	r := newRepo()
	r.synced, r.asOf, r.noReferrers = true, rc.AsOf, rc.NoReferrers
	maps.Copy(r.tags, rc.Tags)
	host, repository, _ := strings.Cut(rc.Path, "/")
	for _, e := range rc.Entries {
		if e == nil || e.Digest == "" {
			return nil, fmt.Errorf("the checkpoint of %s holds an entry with no digest", rc.Path)
		}
		e.Registry, e.Repository = host, repository
		r.items[e.Digest] = e
	}
	for _, d := range rc.Pending {
		r.pending[d] = true
	}
	for k := range slices.Chunk(rc.ColdKeys, 32) {
		r.cold.keys[[32]byte(k)] = true
	}
	for _, s := range rc.Summaries {
		r.cold.summaries[summaryKey{Object: s.Object, Kind: s.Kind}] = s
	}
	for _, b := range rc.Buckets {
		r.cold.buckets[b.bucketKey] += b.Count
	}
	r.derive()
	return r, nil
}

// SaveCheckpoint stores a checkpoint of the index in s.
func (ix *Index) SaveCheckpoint(ctx context.Context, s CheckpointStore) error {
	payload, err := ix.Checkpoint()
	if err != nil {
		return err
	}
	return s.Save(ctx, payload)
}

// LoadCheckpoint restores the empty index from the newest checkpoint in s
// that verifies and decodes, and returns its reference. A checkpoint that
// fails either is logged and skipped, never trusted. With none it returns
// ErrNoCheckpoint and the index stays empty: the next Sync walks in full.
func (ix *Index) LoadCheckpoint(ctx context.Context, s CheckpointStore) (string, error) {
	refs, err := s.List(ctx)
	if err != nil {
		return "", fmt.Errorf("listing checkpoints: %w", err)
	}
	for _, ref := range refs[:min(len(refs), MaxCheckpointTries)] {
		payload, err := s.Load(ctx, ref)
		if err == nil {
			err = ix.Restore(payload)
		}
		if errors.Is(err, ErrNotEmpty) {
			return "", err
		}
		if err != nil {
			ix.opts.Logger.WarnContext(ctx, "ignoring an index checkpoint", "ref", ref, "error", err)
			continue
		}
		return ref, nil
	}
	return "", ErrNoCheckpoint
}
