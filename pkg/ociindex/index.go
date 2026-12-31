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
// Entries stay in full for [Options.Window] (90 days by default). Older ones
// fold into per-object [Summary] rows and daily [Bucket] counts, so memory
// follows the window rather than the history; [Index.History] reads the detail of
// one old subject back from the registry, paged. [Index.Checkpoint] and
// [Index.Restore] (with [Index.SaveCheckpoint] and [Index.LoadCheckpoint] over
// a signed [CheckpointStore]) let a process restart from the newest verified
// checkpoint plus a delta, without a volume.
//
// Answers carry asOf and completeness. A repository never read, failed or with
// subjects still pending reads as Unknown in [Coverage.Unknown], never as empty.
//
// The package is core and k8s-free: it reaches a registry only through the
// [Registry] port. pkg/ociindex/registry adapts Pacto's referrer client to it.
//
// Experimental: not covered by semantic versioning.
package ociindex

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	// ErrReferrersUnsupported is returned by [Registry.Referrers] when the
	// registry serves no Referrers API. The index then reads the tag schema.
	ErrReferrersUnsupported = errors.New("the registry serves no Referrers API")
	// ErrFull is returned when a walk would take the index past
	// [Options.MaxEntries] or [Options.MaxCold]. What was read before the cap
	// stays indexed and the repository reads as incomplete.
	ErrFull = errors.New("the index is full")
	// ErrPagesExceeded is returned when one listing passed [Options.MaxPages]:
	// the listing failed, it was never truncated.
	ErrPagesExceeded = errors.New("a listing passed its page bound")
	// ErrTooLarge is returned by a payload read past its byte bound.
	ErrTooLarge = errors.New("a document passed its size bound")
)

// Default caps. Each is a memory or work ceiling an operator may raise.
const (
	// ponytail: every entry inside the window lives in memory (roughly 0.6
	// KiB each with its sort and field indexes, so the default is about 600
	// MiB). Shorten Options.Window before raising it.
	DefaultMaxEntries = 1 << 20
	// DefaultMaxCold bounds the entries folded past the window. Each costs a
	// 32-byte key (about 60 bytes with the map), kept so a relisting never
	// counts it twice.
	//
	// ponytail: one key per folded entry, about 500 MiB at the cap; replace
	// the keys with per-subject watermarks when an installation outgrows it.
	DefaultMaxCold = 1 << 23
	// DefaultMaxPages bounds one tag or referrers listing.
	DefaultMaxPages = 1000
	// DefaultWindow is how long an entry stays in full.
	DefaultWindow = 90 * 24 * time.Hour
	// DefaultPerRegistry is how many repositories of one registry host
	// [Index.SyncAll] walks at once.
	DefaultPerRegistry = 4
)

// The annotations the default classifier reads: one schema, whose one home is
// here, so a reader filters records of any family the same way. Evidence
// referrers (pkg/publish), the helm export's record, block sources,
// accepted evidence records (internal/evidenceoci) and delivery operation
// records (deliveryrecord.IndexAnnotations) write all of it; every other
// delivery record and a publish refusal name their
// kind as the action and, where it has one, its time (deliveryrecord.Push),
// its actor staying inside the signed statement.
const (
	AnnAction = "io.pacto.action"
	AnnActor  = "io.pacto.actor"
	AnnObject = "io.pacto.object"
	// AnnCode is the refusal code a refused record cites.
	AnnCode = "io.pacto.code"
	// AnnRun is the id of the run record the record is the decision of (the
	// operation's uid, runrecord.Record.ID), so a run opens its own record
	// by id, never the nearest event in time (R14-12, RC33).
	AnnRun = "io.pacto.run"
	// AnnOutcome is how the operation the record decides ended (a
	// delivery.Outcome such as Succeeded or Failed), so its Audit row says the
	// outcome its run says, never "promoted" alone over a failed run.
	AnnOutcome = "io.pacto.outcome"
	// AnnName is the object of a record written before AnnObject existed.
	AnnName = "io.pacto.name"
	// AnnEnvironment is the environment a record is about, when it is about
	// one: a Stage's decision names the environment it moves the service into.
	AnnEnvironment = "io.pacto.environment"
	// AnnCluster is the cluster a record is about, when it is about one:
	// the cluster an outside-plan record was seen on.
	AnnCluster = "io.pacto.cluster"
	// AnnAccepted is what an approval record accepted: each Unknown by step
	// gate and check (gate/check), a JSON array (delivery.AcceptedAnnotation);
	// absent when it accepted none.
	AnnAccepted = "io.pacto.accepted"
	// AnnApprovedPast is what an approval record approved past: each Fail
	// a person may approve past by step gate and check, a JSON array as
	// AnnAccepted is; absent when it approved past none.
	AnnApprovedPast = "io.pacto.approvedPast"
	// AnnNote is the reason an approval record gives (its note), as signed;
	// absent when it gives none.
	AnnNote = "io.pacto.note"
	// AnnTo is the digest of the version an approval record's operation
	// moves to; absent when it moves none.
	AnnTo = "io.pacto.to"
	// AnnGates are the gates as the promoter judged them when the person
	// signed, a JSON array of gate/check=Result (delivery.SignedGatesAnnotation);
	// absent when the record names none.
	AnnGates   = "io.pacto.gates"
	AnnCreated = "org.opencontainers.image.created"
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
	// Manifest reads a manifest by tag or by digest.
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
	// Environment is the environment the record is about (AnnEnvironment), or "".
	Environment string
	// Cluster is the cluster the record is about (AnnCluster), or "".
	Cluster string
	// Code is the refusal code a refused record cites (AnnCode).
	Code string
	// Run is the run record id the record is the decision of (AnnRun), or "".
	Run string
	// Outcome is how the operation ended (AnnOutcome), or "".
	Outcome string
	// Accepted is what an approval accepted (AnnAccepted), or "".
	Accepted string
	// ApprovedPast is what an approval approved past (AnnApprovedPast), or "".
	ApprovedPast string
	// Note is the reason an approval gives (AnnNote), or "".
	Note string
	// To is the version digest an approval's operation moves to (AnnTo), or "".
	To string
	// Gates are the gates when an approval was signed (AnnGates), or "".
	Gates string
}

// Options configures an [Index]. The zero value is usable.
type Options struct {
	MaxEntries int
	MaxCold    int
	MaxPages   int
	// Window is how long an entry stays in full; older entries fold into
	// summaries and daily buckets. An entry with no time stays in full.
	Window time.Duration
	// PerRegistry caps the repositories of one registry host walked at once
	// by [Index.SyncAll] and [Index.ReconcileAll].
	PerRegistry int
	// Classify reads the filter fields of a descriptor. The default reads the
	// kind from the artifact type (or media type), the time from AnnCreated,
	// action, actor and object from AnnAction, AnnActor and AnnObject
	// (AnnName when AnnObject is absent), the environment from
	// AnnEnvironment, the cluster from AnnCluster and the refusal code from
	// AnnCode.
	Classify func(Descriptor) Fields
	// Verdict, when set, is the signature verdict of an entry inside the
	// window: the caller's verifier, which may read the registry. It replaces
	// whatever Classify set.
	Verdict func(ctx context.Context, path string, d Descriptor) string
	Now     func() time.Time
	// Logger receives what the index drops, such as a checkpoint that fails
	// verification. The default is slog.Default().
	Logger *slog.Logger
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
	// SubjectTags are the tags of the subject a referrer names, when its repository holds it inside the window: a
	// record about a version (a signature, a decision) carries no tag of its own, so the version it is about is its
	// subject's (derive sets them; nil for an entry with tags or no subject)
	SubjectTags []string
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

// The fields with a value index, in the order of [Fields.values].
const nFields = 6

type repo struct {
	walking     sync.Mutex        // one walk per repository at a time
	tags        map[string]string // tag -> digest
	items       map[string]*Entry // digest -> entry inside the window
	pending     map[string]bool   // digests to read and list the referrers of
	noReferrers bool
	synced      bool
	asOf        time.Time
	err         error
	cold        cold // what fell out of the window
	// Derived from items after every change: newest first, per field value,
	// and daily counts.
	sorted []*Entry
	by     [nFields]map[string][]*Entry
	hot    map[bucketKey]int
}

// New returns an empty index over reg.
func New(reg Registry, opts Options) *Index {
	opts.MaxEntries = cmp.Or(opts.MaxEntries, DefaultMaxEntries)
	opts.MaxCold = cmp.Or(opts.MaxCold, DefaultMaxCold)
	opts.MaxPages = cmp.Or(opts.MaxPages, DefaultMaxPages)
	opts.Window = cmp.Or(opts.Window, DefaultWindow)
	opts.PerRegistry = cmp.Or(opts.PerRegistry, DefaultPerRegistry)
	if opts.Classify == nil {
		opts.Classify = defaultFields
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &Index{reg: reg, opts: opts, repos: map[string]*repo{}}
}

// evidenceActions is the action of vulnerability evidence another tool
// attached without AnnAction, by artifact type, so it filters like the
// evidence Pacto attaches. A CycloneDX document reads as an SBOM: its
// artifact type does not say whether it is VEX.
var evidenceActions = map[string]string{
	"application/spdx+json":              "sbomAttached",
	"application/vnd.cyclonedx+json":     "sbomAttached",
	"application/vnd.pacto.scan.v1+json": "scanAttached",
	"application/sarif+json":             "scanAttached",
	"application/vnd.osv+json":           "scanAttached",
	"application/vnd.openvex+json":       "vexAttached",
}

// KindDecision is the kind a signed delivery decision reads as: an operation
// or approval record is a sigstore bundle, and its predicate type, not its
// artifact type, says it is a decision (Delivery's History lists this kind).
const KindDecision = "application/vnd.pacto.decision.v1+json"

// decisionPredicates are the predicate types (pkg/delivery) of the records
// that read as KindDecision, under the annotation pkg/deliveryrecord writes.
var decisionPredicates = map[string]bool{"delivery.pacto.trianalab.io/operation/v1": true, "delivery.pacto.trianalab.io/approval/v1": true}

func defaultFields(d Descriptor) Fields {
	a := d.Annotations
	kind := cmp.Or(d.ArtifactType, d.MediaType)
	if decisionPredicates[a["dev.sigstore.bundle.predicateType"]] {
		kind = KindDecision
	}
	f := Fields{Kind: kind, Action: cmp.Or(a[AnnAction], evidenceActions[kind]), Actor: a[AnnActor], Object: cmp.Or(a[AnnObject], a[AnnName]), Environment: a[AnnEnvironment], Cluster: a[AnnCluster], Code: a[AnnCode], Run: a[AnnRun], Outcome: a[AnnOutcome], Accepted: a[AnnAccepted], ApprovedPast: a[AnnApprovedPast], Note: a[AnnNote], To: a[AnnTo], Gates: a[AnnGates]}
	f.Time, _ = time.Parse(time.RFC3339, a[AnnCreated]) // unparsable reads as unknown (zero)
	return f
}

// Sync brings path up to date with a delta (a full walk the first time).
func (ix *Index) Sync(ctx context.Context, path string) error { return ix.sync(ctx, path, false) }

// Reconcile re-reads every tag and subject of path, probes the Referrers API
// again and forgets what the registry no longer holds; the summaries past the
// window are recounted from what it still holds.
//
// ponytail: a full pass per call; walk a round-robin slice per period when one
// repository's pass outlasts the reconcile period.
func (ix *Index) Reconcile(ctx context.Context, path string) error {
	return ix.sync(ctx, path, true)
}

// Notify marks digest in path for the next Sync: a manifest the index does
// not hold is read (a referrer pushed by digest), and the referrers of digest
// are listed. A registry webhook calls it with the digest of a push, or with
// the subject of a pushed referrer.
func (ix *Index) Notify(path, digest string) error {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	r := ix.repo(path)
	if len(r.pending) >= ix.opts.MaxEntries {
		return ErrFull
	}
	r.pending[digest] = true
	return nil
}

// indexed reports whether path has been walked or restored.
func (ix *Index) indexed(path string) bool {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.repos[path] != nil
}

func (ix *Index) repo(path string) *repo {
	r := ix.repos[path]
	if r == nil {
		r = newRepo()
		ix.repos[path] = r
	}
	return r
}

func newRepo() *repo {
	return &repo{tags: map[string]string{}, items: map[string]*Entry{}, pending: map[string]bool{}, cold: newCold()}
}

func (ix *Index) sync(ctx context.Context, path string, full bool) error {
	ix.mu.Lock()
	r := ix.repo(path)
	ix.mu.Unlock()
	r.walking.Lock()
	defer r.walking.Unlock()
	w := ix.begin(path, r, full)
	err := w.run(ctx)
	ix.finish(path, w, full, err)
	if err != nil {
		return fmt.Errorf("indexing %s: %w", path, err)
	}
	return nil
}

// begin snapshots what the walk needs under the lock.
func (ix *Index) begin(path string, r *repo, full bool) *walk {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	w := &walk{
		ix: ix, path: path, full: full, r: r, cutoff: ix.opts.Now().Add(-ix.opts.Window),
		known: maps.Clone(r.tags), have: map[string]bool{}, budget: ix.opts.MaxEntries - ix.count,
		noReferrers: r.noReferrers && !full, found: map[string]*Entry{}, tags: map[string]string{}, done: map[string]bool{},
		seen: map[[32]byte]bool{},
	}
	for d := range r.items {
		w.have[d] = true
	}
	w.notified = mapKeys(r.pending)
	w.queue = append(w.queue, w.notified...)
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
	if full && err == nil {
		r.cold = newCold() // the walk saw everything the registry still holds
	}
	for _, e := range w.folded {
		r.cold.add(e)
	}
	for d, e := range w.found {
		r.items[d] = e
	}
	before := len(r.items)
	changed := len(w.found) > 0 || !maps.Equal(r.tags, w.tags)
	if w.tagsListed {
		r.tags = w.tags
	} else {
		maps.Copy(r.tags, w.tags)
	}
	if full && err == nil {
		maps.DeleteFunc(r.items, func(d string, _ *Entry) bool { return w.found[d] == nil })
	}
	r.age(w.cutoff)
	if changed || len(r.items) != before {
		r.derive()
	}
	for s := range w.done {
		delete(r.pending, s)
	}
	for _, s := range w.queue { // unlisted after a failure: the next Sync lists them
		r.pending[s] = true
	}
	r.noReferrers = w.noReferrers
	r.err = err
	if err == nil {
		r.synced, r.asOf = true, ix.opts.Now()
	}
	ix.recount()
}

func (ix *Index) recount() {
	ix.count = 0
	for _, rr := range ix.repos {
		ix.count += len(rr.items)
	}
}

// age folds the entries the clock moved past the window.
func (r *repo) age(cutoff time.Time) {
	for d, e := range r.items {
		if old(e.Time, cutoff) {
			delete(r.items, d)
			r.cold.add(e)
		}
	}
}

func old(t, cutoff time.Time) bool { return !t.IsZero() && t.Before(cutoff) }

// derive rebuilds the tag lists, the order, the field indexes and the daily
// counts of the entries inside the window.
//
// ponytail: O(n log n) in the repository's window per sync; maintain the
// order incrementally when a repository's sync shows up in a profile.
func (r *repo) derive() {
	for _, e := range r.items {
		e.Tags = nil
	}
	for _, t := range slices.Sorted(maps.Keys(r.tags)) {
		if e := r.items[r.tags[t]]; e != nil {
			e.Tags = append(e.Tags, t)
		}
	}
	for _, e := range r.items {
		e.SubjectTags = nil
		if s := r.items[e.Subject]; s != nil && e.Subject != "" && len(e.Tags) == 0 {
			e.SubjectTags = s.Tags
		}
	}
	r.sorted = slices.SortedFunc(maps.Values(r.items), compare)
	for i := range r.by {
		r.by[i] = map[string][]*Entry{}
	}
	r.hot = map[bucketKey]int{}
	for _, e := range r.sorted {
		for i, v := range e.values() {
			if v != "" {
				r.by[i][v] = append(r.by[i][v], e)
			}
		}
		if !e.Time.IsZero() {
			r.hot[bucketOf(e.Kind, e.Action, e.Time)]++
		}
	}
}

// values are the indexed fields of e.
func (e *Entry) values() [nFields]string {
	return [nFields]string{e.Kind, e.Action, e.Actor, e.Object, e.Subject, e.Verdict}
}

// walk is one Sync or Reconcile of one repository, run without the lock. It
// reads r.cold without the lock too: only the walk that holds r.walking
// writes it, in finish.
type walk struct {
	ix          *Index
	r           *repo
	path        string
	full        bool
	cutoff      time.Time
	known       map[string]string // tag -> digest before the walk
	have        map[string]bool   // digests indexed before the walk
	budget      int
	noReferrers bool
	notified    []string
	queue       []string
	found       map[string]*Entry
	folded      []*Entry // read past the window: summarized, never kept
	seen        map[[32]byte]bool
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
	for _, d := range w.notified {
		if err := w.readNotified(ctx, d); err != nil {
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

// readNotified reads a notified digest the index does not hold.
func (w *walk) readNotified(ctx context.Context, d string) error {
	if w.have[d] || w.found[d] != nil || w.seen[coldKey(d)] || (!w.full && w.r.cold.has(d)) {
		return nil
	}
	m, err := w.ix.reg.Manifest(ctx, w.path, d)
	if err != nil {
		return err
	}
	return w.add(ctx, m, m.Subject)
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
	if !referrersTag.MatchString(tag) {
		return w.add(ctx, m, m.Subject)
	}
	// the referrers index is the registry's listing, never an event of its own
	subject := strings.Replace(tag, "-", ":", 1)
	for _, d := range m.Manifests {
		if err := w.add(ctx, d, subject); err != nil {
			return err
		}
	}
	return nil
}

// add indexes d and queues it as a subject when it is new to the index. An
// entry past the window is summarized instead, once.
func (w *walk) add(ctx context.Context, d Descriptor, subject string) error {
	host, repository, _ := strings.Cut(w.path, "/")
	e := &Entry{
		Registry: host, Repository: repository, Digest: d.Digest, MediaType: d.MediaType,
		ArtifactType: d.ArtifactType, Subject: cmp.Or(subject, d.Subject), Fields: w.ix.opts.Classify(d),
	}
	if old(e.Time, w.cutoff) && !w.have[d.Digest] {
		return w.fold(e)
	}
	if w.ix.opts.Verdict != nil {
		d.Subject = e.Subject // a referrer listed under its subject's tag names it here
		e.Verdict = w.ix.opts.Verdict(ctx, w.path, d)
		// A verdict reached past the caller's deadline says nothing and would
		// stay: a delta never judges a held entry again. Stop the walk before
		// keeping it, so the next Sync lists its subject and judges it anew.
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if !w.have[d.Digest] && w.found[d.Digest] == nil {
		if w.budget--; w.budget < 0 {
			return ErrFull
		}
		w.queue = append(w.queue, d.Digest)
	}
	w.found[d.Digest] = e
	return nil
}

// fold records e, past the window, for its summary; a delta skips what the
// summaries already count.
func (w *walk) fold(e *Entry) error {
	k := coldKey(e.Digest)
	if w.seen[k] || (!w.full && w.r.cold.has(e.Digest)) {
		return nil
	}
	if len(w.r.cold.keys)+len(w.seen) >= w.ix.opts.MaxCold {
		return ErrFull
	}
	w.seen[k] = true
	w.folded = append(w.folded, e)
	w.queue = append(w.queue, e.Digest)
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
			if err := w.add(ctx, d, subject); err != nil {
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

func coldKey(digest string) [32]byte { return sha256.Sum256([]byte(digest)) }
