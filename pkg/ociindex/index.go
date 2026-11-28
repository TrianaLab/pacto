// Package ociindex is an incremental index of the artifacts and referrers held
// in OCI repositories, so a reader can filter registry history without walking
// a repository end to end per request.
//
// The index is a derived cache, never the source of truth: the registry is.
// Dropping an Index loses nothing, and [Index.Sync] over the same repositories
// rebuilds it. The first Sync of a repository walks it (every tag, then the
// referrers of every artifact found); every later Sync is a delta: tag names
// are listed again (names only), and only tags the index has not seen and
// subjects marked by [Index.Notify] (a registry webhook) are fetched.
// [Index.Reconcile] is the periodic full pass that re-reads every tag and
// relists every subject, and forgets what the registry no longer holds.
//
// A registry without the Referrers API (GHCR and Docker Hub today) is read
// through the tag schema instead: a tagged manifest that names a subject is a
// referrer of it, and a sha256-<hex> tag holding an image index lists the
// referrers of that digest.
//
// Answers carry asOf and completeness. A repository never read, failed or with
// subjects still pending reads as Unknown in [Page.Unknown], never as empty.
//
// The package is core and k8s-free: it reaches a registry only through the
// [Registry] port. pkg/ociindex/registry adapts Pacto's referrer client to it.
//
// Experimental: not covered by semantic versioning.
package ociindex

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	// ErrReferrersUnsupported is returned by [Registry.Referrers] when the
	// registry serves no Referrers API. The index then reads the tag schema.
	ErrReferrersUnsupported = errors.New("the registry serves no Referrers API")
	// ErrFull is returned when a walk would take the index past
	// [Options.MaxEntries]. What was read before the cap stays indexed and the
	// repository reads as incomplete.
	ErrFull = errors.New("the index is full")
	// ErrPagesExceeded is returned when one listing passed [Options.MaxPages]:
	// the listing failed, it was never truncated.
	ErrPagesExceeded = errors.New("a listing passed its page bound")
)

// Default caps. Each is a memory or work ceiling an operator may raise.
const (
	// ponytail: every entry lives in memory (roughly 0.5 KiB each, so the
	// default is about 500 MiB). Spill the cold tail to per-object summaries
	// when an installation outgrows it.
	DefaultMaxEntries = 1 << 20
	// DefaultMaxPages bounds one tag or referrers listing.
	DefaultMaxPages = 1000
)

// Descriptor is one manifest as the registry describes it.
type Descriptor struct {
	Digest       string
	MediaType    string
	ArtifactType string
	Annotations  map[string]string
	// Subject is the digest this manifest refers to, or "".
	Subject string
	// Manifests lists what an image index holds; the index reads it only for
	// a sha256-<hex> tag (the referrers tag schema).
	Manifests []Descriptor
}

// Registry is the port the index reads a registry through. path is
// "<registry>/<repository>". A listing calls fn once per page, in order, and
// stops with fn's error.
type Registry interface {
	Tags(ctx context.Context, path string, fn func(tags []string) error) error
	Manifest(ctx context.Context, path, reference string) (Descriptor, error)
	// Referrers returns ErrReferrersUnsupported (wrapped or not) when the
	// registry serves no Referrers API.
	Referrers(ctx context.Context, path, subject string, fn func(page []Descriptor) error) error
}

// Fields are the values a reader filters on, read from a descriptor.
type Fields struct {
	Time    time.Time
	Kind    string
	Action  string
	Actor   string
	Object  string
	Verdict string
}

// Options configures an [Index]. The zero value is usable.
type Options struct {
	MaxEntries int
	MaxPages   int
	// Classify reads the filter fields of a descriptor. The default reads the
	// kind from the artifact type (or media type), the time from
	// org.opencontainers.image.created and the object from io.pacto.name; each
	// record family supplies its own classifier for action, actor and verdict
	// (the signature verdict comes from the caller's verifier).
	Classify func(Descriptor) Fields
	Now      func() time.Time
}

// Entry is one indexed manifest.
type Entry struct {
	Registry     string
	Repository   string
	Digest       string
	MediaType    string
	ArtifactType string
	Subject      string
	Tags         []string
	Fields
}

// Index is the incremental index. It is safe for concurrent use: walks of one
// repository run one at a time, without the read lock, and apply their result
// under it, so queries never wait on the registry.
type Index struct {
	reg   Registry
	opts  Options
	mu    sync.RWMutex
	repos map[string]*repo
	count int
}

type repo struct {
	walking     sync.Mutex        // one walk per repository at a time
	tags        map[string]string // tag -> digest
	items       map[string]*Entry // digest -> entry
	pending     map[string]bool   // subjects whose referrers are to be listed
	noReferrers bool
	synced      bool
	asOf        time.Time
	err         error
}

// New returns an empty index over reg.
func New(reg Registry, opts Options) *Index {
	opts.MaxEntries = cmp.Or(opts.MaxEntries, DefaultMaxEntries)
	opts.MaxPages = cmp.Or(opts.MaxPages, DefaultMaxPages)
	if opts.Classify == nil {
		opts.Classify = defaultFields
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Index{reg: reg, opts: opts, repos: map[string]*repo{}}
}

func defaultFields(d Descriptor) Fields {
	f := Fields{Kind: cmp.Or(d.ArtifactType, d.MediaType), Object: d.Annotations["io.pacto.name"]}
	f.Time, _ = time.Parse(time.RFC3339, d.Annotations["org.opencontainers.image.created"]) // unparsable reads as unknown (zero)
	return f
}

// Sync brings path up to date with a delta (a full walk the first time).
func (ix *Index) Sync(ctx context.Context, path string) error { return ix.sync(ctx, path, false) }

// Reconcile re-reads every tag and subject of path, probes the Referrers API
// again and forgets what the registry no longer holds.
//
// ponytail: a full pass per call; walk a round-robin slice per period when one
// repository's pass outlasts the reconcile period.
func (ix *Index) Reconcile(ctx context.Context, path string) error {
	return ix.sync(ctx, path, true)
}

// Notify marks subject in path for a referrers listing on the next Sync; a
// registry webhook calls it with the subject of a pushed referrer.
func (ix *Index) Notify(path, subject string) error {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	r := ix.repo(path)
	if len(r.pending) >= ix.opts.MaxEntries {
		return ErrFull
	}
	r.pending[subject] = true
	return nil
}

func (ix *Index) repo(path string) *repo {
	r := ix.repos[path]
	if r == nil {
		r = &repo{tags: map[string]string{}, items: map[string]*Entry{}, pending: map[string]bool{}}
		ix.repos[path] = r
	}
	return r
}

func (ix *Index) sync(ctx context.Context, path string, full bool) error {
	ix.mu.Lock()
	r := ix.repo(path)
	ix.mu.Unlock()
	r.walking.Lock()
	defer r.walking.Unlock()
	w := ix.begin(path, full)
	err := w.run(ctx)
	ix.finish(path, w, full, err)
	if err != nil {
		return fmt.Errorf("indexing %s: %w", path, err)
	}
	return nil
}

// begin snapshots what the walk needs under the lock.
func (ix *Index) begin(path string, full bool) *walk {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	r := ix.repo(path)
	w := &walk{
		ix: ix, path: path, full: full,
		known: maps.Clone(r.tags), have: map[string]bool{}, budget: ix.opts.MaxEntries - ix.count,
		noReferrers: r.noReferrers && !full, found: map[string]*Entry{}, tags: map[string]string{}, done: map[string]bool{},
	}
	for d := range r.items {
		w.have[d] = true
	}
	w.queue = append(w.queue, mapKeys(r.pending)...)
	if full {
		w.queue = append(w.queue, mapKeys(w.have)...)
	}
	return w
}

func mapKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// finish applies a walk under the lock. A failed walk keeps what it read and
// leaves the repository incomplete.
func (ix *Index) finish(path string, w *walk, full bool, err error) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	r := ix.repo(path)
	for d, e := range w.found {
		r.items[d] = e
	}
	if w.tagsListed {
		r.tags = w.tags
	} else {
		maps.Copy(r.tags, w.tags)
	}
	if full && err == nil {
		maps.DeleteFunc(r.items, func(d string, _ *Entry) bool { return w.found[d] == nil })
	}
	for s := range w.done {
		delete(r.pending, s)
	}
	for _, s := range w.queue { // unlisted after a failure: the next Sync lists them
		r.pending[s] = true
	}
	retag(r)
	r.noReferrers = w.noReferrers
	r.err = err
	if err == nil {
		r.synced, r.asOf = true, ix.opts.Now()
	}
	ix.count = 0
	for _, rr := range ix.repos {
		ix.count += len(rr.items)
	}
}

// retag rebuilds every entry's tag list from the tag map.
//
// ponytail: O(entries in the repository) per sync; keep a reverse map when a
// repository's sync shows up in a profile.
func retag(r *repo) {
	for _, e := range r.items {
		e.Tags = nil
	}
	for _, t := range sortedKeys(r.tags) {
		if e := r.items[r.tags[t]]; e != nil {
			e.Tags = append(e.Tags, t)
		}
	}
}

// walk is one Sync or Reconcile of one repository, run without the lock.
type walk struct {
	ix          *Index
	path        string
	full        bool
	known       map[string]string // tag -> digest before the walk
	have        map[string]bool   // digests indexed before the walk
	budget      int
	noReferrers bool
	queue       []string
	found       map[string]*Entry
	tags        map[string]string
	tagsListed  bool
	done        map[string]bool // subjects listed
}

func (w *walk) run(ctx context.Context) error {
	names, err := w.listTags(ctx)
	if err != nil {
		return err
	}
	w.tagsListed = true
	for _, t := range names {
		if err := w.readTag(ctx, t); err != nil {
			return err
		}
	}
	for len(w.queue) > 0 {
		s := w.queue[0]
		w.queue = w.queue[1:]
		if err := w.listReferrers(ctx, s); err != nil {
			delete(w.done, s)
			w.queue = append(w.queue, s)
			return err
		}
	}
	return nil
}

func (w *walk) listTags(ctx context.Context) ([]string, error) {
	var names []string
	pages := 0
	err := w.ix.reg.Tags(ctx, w.path, func(tags []string) error {
		if pages++; pages > w.ix.opts.MaxPages {
			return ErrPagesExceeded
		}
		names = append(names, tags...)
		return nil
	})
	return names, err
}

// referrersTag is the referrers tag schema: the tag sha256-<hex> holds an
// image index listing the referrers of sha256:<hex>.
var referrersTag = regexp.MustCompile(`^sha256-[0-9a-f]{64}$`)

func (w *walk) readTag(ctx context.Context, tag string) error {
	if d := w.known[tag]; d != "" && !w.full {
		w.tags[tag] = d
		return nil
	}
	m, err := w.ix.reg.Manifest(ctx, w.path, tag)
	if err != nil {
		return err
	}
	w.tags[tag] = m.Digest
	if err := w.add(m, m.Subject); err != nil {
		return err
	}
	if !referrersTag.MatchString(tag) {
		return nil
	}
	subject := strings.Replace(tag, "-", ":", 1)
	for _, d := range m.Manifests {
		if err := w.add(d, subject); err != nil {
			return err
		}
	}
	return nil
}

// add indexes d and queues it as a subject when it is new to the index.
func (w *walk) add(d Descriptor, subject string) error {
	isNew := !w.have[d.Digest] && w.found[d.Digest] == nil
	if isNew {
		if w.budget--; w.budget < 0 {
			return ErrFull
		}
		w.queue = append(w.queue, d.Digest)
	}
	host, repository, _ := strings.Cut(w.path, "/")
	w.found[d.Digest] = &Entry{
		Registry: host, Repository: repository, Digest: d.Digest, MediaType: d.MediaType,
		ArtifactType: d.ArtifactType, Subject: cmp.Or(subject, d.Subject), Fields: w.ix.opts.Classify(d),
	}
	return nil
}

func (w *walk) listReferrers(ctx context.Context, subject string) error {
	if w.done[subject] {
		return nil
	}
	w.done[subject] = true
	if w.noReferrers {
		return nil // the tag schema already gave every referrer
	}
	pages := 0
	err := w.ix.reg.Referrers(ctx, w.path, subject, func(page []Descriptor) error {
		if pages++; pages > w.ix.opts.MaxPages {
			return ErrPagesExceeded
		}
		for _, d := range page {
			if err := w.add(d, subject); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, ErrReferrersUnsupported) {
		w.noReferrers = true
		return nil
	}
	return err
}
