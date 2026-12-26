package ociindex

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeRegistry is an in-memory Registry: tags, manifests and referrers per
// repository path, listings paged by page, and call counters.
type fakeRegistry struct {
	mu        sync.Mutex
	page      int
	tags      map[string]map[string]string     // path -> tag -> digest
	manifests map[string]map[string]Descriptor // path -> digest -> manifest
	referrers map[string]map[string][]Descriptor
	noAPI     map[string]bool
	fail      error
	calls     map[string]int
}

func newFake() *fakeRegistry {
	return &fakeRegistry{
		page: 2, tags: map[string]map[string]string{}, manifests: map[string]map[string]Descriptor{},
		referrers: map[string]map[string][]Descriptor{}, noAPI: map[string]bool{}, calls: map[string]int{},
	}
}

func (f *fakeRegistry) tag(path, tag string, d Descriptor) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tags[path] == nil {
		f.tags[path], f.manifests[path] = map[string]string{}, map[string]Descriptor{}
	}
	f.tags[path][tag] = d.Digest
	f.manifests[path][d.Digest] = d
}

func (f *fakeRegistry) refer(path, subject string, d Descriptor) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.referrers[path] == nil {
		f.referrers[path] = map[string][]Descriptor{}
	}
	f.referrers[path][subject] = append(f.referrers[path][subject], d)
	if f.manifests[path] == nil {
		f.manifests[path] = map[string]Descriptor{}
	}
	m := d
	m.Subject = subject
	f.manifests[path][d.Digest] = m
}

func (f *fakeRegistry) count(op string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[op]
}

func (f *fakeRegistry) enter(op string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[op]++
	return f.fail
}

func pages[T any](items []T, n int, fn func([]T) error) error {
	for i := 0; i < len(items); i += n {
		if err := fn(items[i:min(i+n, len(items))]); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeRegistry) Tags(_ context.Context, path string, fn func([]string) error) error {
	if err := f.enter("tags"); err != nil {
		return err
	}
	f.mu.Lock()
	names := slices.Sorted(maps.Keys(f.tags[path]))
	f.mu.Unlock()
	return pages(names, f.page, fn)
}

func (f *fakeRegistry) Manifest(_ context.Context, path, ref string) (Descriptor, error) {
	if err := f.enter("manifest"); err != nil {
		return Descriptor{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.manifests[path][cmp.Or(f.tags[path][ref], ref)]
	if !ok {
		return Descriptor{}, fmt.Errorf("%s@%s: not found", path, ref)
	}
	return m, nil
}

func (f *fakeRegistry) Referrers(_ context.Context, path, subject string, fn func([]Descriptor) error) error {
	if err := f.enter("referrers"); err != nil {
		return err
	}
	f.mu.Lock()
	if f.noAPI[path] {
		f.mu.Unlock()
		return fmt.Errorf("listing: %w", ErrReferrersUnsupported)
	}
	list := slices.Clone(f.referrers[path][subject])
	f.mu.Unlock()
	return pages(list, f.page, fn)
}

const repoPath = "ghcr.io/acme/payments"

func digestOf(s string) string { return "sha256:" + strings.Repeat("0", 64-len(s)) + s }

func desc(name, kind string, at time.Time) Descriptor {
	ann := map[string]string{"io.pacto.name": name}
	if !at.IsZero() {
		ann["org.opencontainers.image.created"] = at.Format(time.RFC3339)
	}
	return Descriptor{Digest: digestOf(name), MediaType: "application/vnd.oci.image.manifest.v1+json", ArtifactType: kind, Annotations: ann}
}

// t0 is a week ago, so the entries tests write stay inside the default window.
var t0 = time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -7)

func all(t *testing.T, ix *Index, q Query) Page {
	t.Helper()
	p, err := ix.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func digests(es []Entry) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = strings.TrimLeft(strings.TrimPrefix(e.Digest, "sha256:"), "0")
	}
	return out
}

// seed: a bundle tagged v1, five records referring to it (paged by two) and
// a signature referring to the first record.
func seed() *fakeRegistry {
	f := newFake()
	f.tag(repoPath, "v1", desc("b1", "bundle", t0))
	for i := range 5 {
		f.refer(repoPath, digestOf("b1"), desc(fmt.Sprintf("r%d", i), "record", t0.Add(time.Duration(i+1)*time.Hour)))
	}
	f.refer(repoPath, digestOf("r0"), desc("s0", "signature", t0.Add(10*time.Hour)))
	return f
}

func TestInitialWalkIndexesTagsReferrersAndTheirReferrers(t *testing.T) {
	f := seed()
	ix := New(f, Options{Now: func() time.Time { return t0 }})
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	p := all(t, ix, Query{})
	if got := digests(p.Entries); !slices.Equal(got, []string{"s0", "r4", "r3", "r2", "r1", "r0", "b1"}) {
		t.Fatalf("entries = %v", got)
	}
	if !p.Complete || !p.AsOf.Equal(t0) || p.Unknown != nil {
		t.Fatalf("page = %+v", p)
	}
	b := p.Entries[6]
	if b.Registry != "ghcr.io" || b.Repository != "acme/payments" || !slices.Equal(b.Tags, []string{"v1"}) || b.Kind != "bundle" || b.Object != "b1" {
		t.Fatalf("bundle = %+v", b)
	}
	if p.Entries[0].Subject != digestOf("r0") || p.Entries[1].Subject != digestOf("b1") {
		t.Fatalf("subjects = %+v", p.Entries[:2])
	}
}

// TestVerdictPastTheDeadlineIsJudgedAgain: a verdict the verifier reached
// once the caller's deadline passed is not kept, so the next Sync judges the
// entry anew instead of holding a spent-budget verdict for good.
func TestVerdictPastTheDeadlineIsJudgedAgain(t *testing.T) {
	f := seed()
	ctx, cancel := context.WithCancel(t.Context())
	spent := true
	ix := New(f, Options{Verdict: func(ctx context.Context, _ string, d Descriptor) string {
		if spent && d.Digest == digestOf("r2") {
			cancel()
			return "unknown"
		}
		return "verified"
	}})
	if err := ix.Sync(ctx, repoPath); !errors.Is(err, context.Canceled) {
		t.Fatalf("spent sync: %v", err)
	}
	spent = false
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	p := all(t, ix, Query{})
	if len(p.Entries) != 7 || !p.Complete {
		t.Fatalf("page = %+v", p)
	}
	for _, e := range p.Entries {
		if e.Verdict != "verified" {
			t.Errorf("%s kept verdict %q", e.Digest, e.Verdict)
		}
	}
}

func TestSyncIsADelta(t *testing.T) {
	f := seed()
	ix := New(f, Options{})
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	manifests, referrers := f.count("manifest"), f.count("referrers")
	f.tag(repoPath, "v2", desc("b2", "bundle", t0))
	f.refer(repoPath, digestOf("b2"), desc("r9", "record", t0))
	f.refer(repoPath, digestOf("b1"), desc("late", "record", t0)) // not notified: unseen until Reconcile
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	if got := f.count("manifest") - manifests; got != 1 {
		t.Fatalf("delta fetched %d manifests, want 1 (the new tag)", got)
	}
	if got := f.count("referrers") - referrers; got != 2 {
		t.Fatalf("delta listed %d subjects, want 2 (b2 and r9)", got)
	}
	got := digests(all(t, ix, Query{}).Entries)
	if !slices.Contains(got, "r9") || slices.Contains(got, "late") {
		t.Fatalf("entries = %v", got)
	}
}

func TestNotifyListsTheSubjectOnTheNextSync(t *testing.T) {
	f := seed()
	ix := New(f, Options{})
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	f.refer(repoPath, digestOf("b1"), desc("hook", "record", t0))
	if err := ix.Notify(repoPath, digestOf("b1")); err != nil {
		t.Fatal(err)
	}
	if p := all(t, ix, Query{}); p.Complete || !slices.Equal(p.Unknown, []string{repoPath + ": subjects pending"}) {
		t.Fatalf("pending page = %+v", p)
	}
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	p := all(t, ix, Query{})
	if !p.Complete || !slices.Contains(digests(p.Entries), "hook") {
		t.Fatalf("page = %+v", p)
	}
}

func TestNotifyIsBounded(t *testing.T) {
	ix := New(newFake(), Options{MaxEntries: 1})
	if err := ix.Notify(repoPath, "a"); err != nil {
		t.Fatal(err)
	}
	if err := ix.Notify(repoPath, "b"); !errors.Is(err, ErrFull) {
		t.Fatalf("err = %v", err)
	}
}

func TestTagSchemaFallback(t *testing.T) {
	f := newFake()
	f.noAPI[repoPath] = true
	f.tag(repoPath, "v1", desc("b1", "bundle", t0))
	rec := desc("w1", "record", t0.Add(time.Hour))
	rec.Subject = digestOf("b1")
	f.tag(repoPath, "pacto-record-w1", rec) // a write-once record tag
	idx := Descriptor{Digest: digestOf("i1"), MediaType: "application/vnd.oci.image.index.v1+json",
		Manifests: []Descriptor{desc("t1", "signature", t0.Add(2*time.Hour))}}
	f.tag(repoPath, "sha256-"+strings.TrimPrefix(digestOf("b1"), "sha256:"), idx)
	f.tag(repoPath, "sha256-short", Descriptor{Digest: digestOf("x1"), Manifests: []Descriptor{desc("ignored", "x", t0)}})
	ix := New(f, Options{})
	for range 2 {
		if err := ix.Sync(t.Context(), repoPath); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.count("referrers"); got != 1 {
		t.Fatalf("referrers called %d times, want 1 (then the tag schema)", got)
	}
	p := all(t, ix, Query{Subject: digestOf("b1")})
	if got := digests(p.Entries); !slices.Equal(got, []string{"t1", "w1"}) {
		t.Fatalf("referrers of b1 = %v", got)
	}
	if got := digests(all(t, ix, Query{Kind: "x"}).Entries); len(got) != 0 {
		t.Fatalf("a malformed referrers tag was read: %v", got)
	}
}

func TestReconcileRereadsAndForgets(t *testing.T) {
	f := seed()
	f.noAPI["other.io/x"] = true
	ix := New(f, Options{})
	ctx := t.Context()
	if err := ix.Sync(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.referrers[repoPath][digestOf("b1")] = f.referrers[repoPath][digestOf("b1")][1:] // r0 deleted
	f.mu.Unlock()
	f.tag(repoPath, "v1", desc("b2", "bundle", t0)) // v1 moved
	if err := ix.Sync(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	if e := all(t, ix, Query{Object: "b1"}).Entries; len(e) != 1 || !slices.Equal(e[0].Tags, []string{"v1"}) {
		t.Fatalf("a delta does not re-resolve known tags: %+v", e)
	}
	if err := ix.Notify(repoPath, digestOf("b1")); err != nil { // queued twice: listed once
		t.Fatal(err)
	}
	if err := ix.Reconcile(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	got := digests(all(t, ix, Query{}).Entries)
	// s0 stays: the registry still lists it as a referrer of the deleted r0.
	if !slices.Equal(got, []string{"s0", "r4", "r3", "r2", "r1", "b2"}) {
		t.Fatalf("after reconcile = %v", got)
	}
	if e := all(t, ix, Query{Object: "b2"}).Entries; !slices.Equal(e[0].Tags, []string{"v1"}) {
		t.Fatalf("moved tag = %+v", e)
	}
}

func TestReconcileProbesTheReferrersAPIAgain(t *testing.T) {
	f := seed()
	f.noAPI[repoPath] = true
	ix := New(f, Options{})
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	f.noAPI[repoPath] = false
	if err := ix.Reconcile(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	if got := len(all(t, ix, Query{}).Entries); got != 7 {
		t.Fatalf("entries = %d, want 7", got)
	}
}

func TestCaps(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts Options
		f    func() *fakeRegistry
		want error
	}{
		{"entries", Options{MaxEntries: 3}, seed, ErrFull},
		{"referrer pages", Options{MaxPages: 2}, seed, ErrPagesExceeded},
		{"tag pages", Options{MaxPages: 1}, func() *fakeRegistry {
			f := seed()
			f.tag(repoPath, "v2", desc("b2", "bundle", t0))
			f.tag(repoPath, "v3", desc("b3", "bundle", t0))
			return f
		}, ErrPagesExceeded},
		{"tags", Options{MaxEntries: 1}, func() *fakeRegistry {
			f := seed()
			f.tag(repoPath, "v2", desc("b2", "bundle", t0))
			return f
		}, ErrFull},
		{"index tag", Options{MaxEntries: 1}, func() *fakeRegistry {
			f := newFake()
			f.tag(repoPath, "sha256-"+strings.Repeat("a", 64), Descriptor{Digest: digestOf("i"), Manifests: []Descriptor{desc("m", "x", t0), desc("n", "x", t0)}})
			return f
		}, ErrFull},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ix := New(tc.f(), tc.opts)
			if err := ix.Sync(t.Context(), repoPath); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			p := all(t, ix, Query{})
			if p.Complete || len(p.Unknown) != 1 || !strings.Contains(p.Unknown[0], tc.want.Error()) {
				t.Fatalf("page = %+v", p)
			}
		})
	}
}

func TestRegistryFailureIsUnknown(t *testing.T) {
	boom := errors.New("503 from the registry")
	for _, op := range []string{"tags", "manifest", "referrers"} {
		t.Run(op, func(t *testing.T) {
			f := seed()
			ix := New(f, Options{Now: func() time.Time { return t0 }})
			if err := ix.Sync(t.Context(), repoPath); err != nil {
				t.Fatal(err)
			}
			f.tag(repoPath, "v2", desc("b2", "bundle", t0))
			f.refer(repoPath, digestOf("b2"), desc("r9", "record", t0))
			wrap := &failOn{fakeRegistry: f, op: op, err: boom}
			ix.reg = wrap
			if err := ix.Sync(t.Context(), repoPath); !errors.Is(err, boom) {
				t.Fatalf("err = %v", err)
			}
			p := all(t, ix, Query{})
			if p.Complete || !p.AsOf.Equal(t0) || !strings.Contains(p.Unknown[0], boom.Error()) || len(p.Entries) < 7 {
				t.Fatalf("page = %+v", p)
			}
			ix.reg = f // the registry recovers: the next delta finishes the work
			if err := ix.Sync(t.Context(), repoPath); err != nil {
				t.Fatal(err)
			}
			if p := all(t, ix, Query{}); !p.Complete || !slices.Contains(digests(p.Entries), "r9") {
				t.Fatalf("after recovery = %+v", digests(p.Entries))
			}
		})
	}
}

// failOn fails one operation of the wrapped fake.
type failOn struct {
	*fakeRegistry
	op  string
	err error
}

func (f *failOn) Tags(ctx context.Context, path string, fn func([]string) error) error {
	if f.op == "tags" {
		return f.err
	}
	return f.fakeRegistry.Tags(ctx, path, fn)
}

func (f *failOn) Manifest(ctx context.Context, path, ref string) (Descriptor, error) {
	if f.op == "manifest" {
		return Descriptor{}, f.err
	}
	return f.fakeRegistry.Manifest(ctx, path, ref)
}

func (f *failOn) Referrers(ctx context.Context, path, subject string, fn func([]Descriptor) error) error {
	if f.op == "referrers" {
		return f.err
	}
	return f.fakeRegistry.Referrers(ctx, path, subject, fn)
}

func TestClassify(t *testing.T) {
	f := seed()
	ix := New(f, Options{Classify: func(d Descriptor) Fields {
		return Fields{Kind: "k", Action: "promote", Actor: "alice", Object: d.Annotations["io.pacto.name"], Verdict: "verified", Time: t0}
	}})
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	if p := all(t, ix, Query{Action: "promote", Actor: "alice", Verdict: "verified", Object: "r3"}); len(p.Entries) != 1 {
		t.Fatalf("entries = %+v", p.Entries)
	}
	if got := defaultFields(Descriptor{MediaType: "m", Annotations: map[string]string{"org.opencontainers.image.created": "yesterday"}}); got.Kind != "m" || !got.Time.IsZero() {
		t.Fatalf("default fields = %+v", got)
	}
}

func TestConcurrentSyncAndQuery(t *testing.T) {
	ix := New(seed(), Options{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 20 {
				_ = ix.Reconcile(t.Context(), repoPath)
				_ = ix.Notify(repoPath, digestOf("b1"))
				_, _ = ix.Query(Query{})
			}
		})
	}
	wg.Wait()
}

// TestDefaultFieldsActionFallback: evidence another tool attached without
// io.pacto.action reads the action of its artifact type; an annotated
// action and any other type keep theirs, and the kind stays the type.
func TestDefaultFieldsActionFallback(t *testing.T) {
	for typ, want := range map[string]string{"application/spdx+json": "sbomAttached", "application/vnd.cyclonedx+json": "sbomAttached",
		"application/vnd.pacto.scan.v1+json": "scanAttached", "application/sarif+json": "scanAttached", "application/vnd.osv+json": "scanAttached",
		"application/vnd.openvex+json": "vexAttached", "application/vnd.in-toto+json": ""} {
		if got := defaultFields(Descriptor{ArtifactType: typ}); got.Action != want || got.Kind != typ {
			t.Errorf("%s: %+v", typ, got)
		}
	}
	if got := defaultFields(Descriptor{ArtifactType: "application/spdx+json", Annotations: map[string]string{AnnAction: "promote"}}); got.Action != "promote" {
		t.Errorf("annotated: %+v", got)
	}
}

// TestDefaultFieldsDecisionKind: a signed delivery operation or approval
// record (a sigstore bundle whose predicate type is Pacto's) reads as a
// decision, the kind Delivery's History and pacto fleet audit list; every
// other sigstore bundle stays a signature.
func TestDefaultFieldsDecisionKind(t *testing.T) {
	const bundle = "application/vnd.dev.sigstore.bundle.v0.3+json"
	for pred, want := range map[string]string{"delivery.pacto.trianalab.io/operation/v1": KindDecision, "delivery.pacto.trianalab.io/approval/v1": KindDecision,
		"delivery.pacto.trianalab.io/operation-request/v1": bundle, "https://slsa.dev/provenance/v1": bundle, "": bundle} {
		if got := defaultFields(Descriptor{ArtifactType: bundle, Annotations: map[string]string{"dev.sigstore.bundle.predicateType": pred, AnnAction: "promote"}}); got.Kind != want || got.Action != "promote" {
			t.Errorf("%q: %+v", pred, got)
		}
	}
}

// TestTagSchemaIndexIsNoEntry: the image index under a sha256-<hex> tag is
// the registry's listing of referrers, so it is never indexed as an artifact.
func TestTagSchemaIndexIsNoEntry(t *testing.T) {
	f := newFake()
	f.noAPI[repoPath] = true
	f.tag(repoPath, "v1", desc("b1", "bundle", t0))
	idx := Descriptor{Digest: digestOf("i1"), MediaType: "application/vnd.oci.image.index.v1+json",
		Manifests: []Descriptor{desc("t1", "signature", t0.Add(time.Hour))}}
	f.tag(repoPath, "sha256-"+strings.TrimPrefix(digestOf("b1"), "sha256:"), idx)
	ix := New(f, Options{})
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	if got := digests(all(t, ix, Query{}).Entries); slices.Contains(got, "i1") || !slices.Contains(got, "t1") {
		t.Fatalf("entries = %v, want t1 and never the index i1", got)
	}
}

// TestDefaultFieldsRunAndOutcome is R14-12 (RC33): the index reads the run a
// record decides and how it ended, the keys an Audit row and a run's link use.
func TestDefaultFieldsRunAndOutcome(t *testing.T) {
	f := defaultFields(Descriptor{Annotations: map[string]string{AnnRun: "r-1", AnnOutcome: "Failed"}})
	if f.Run != "r-1" || f.Outcome != "Failed" {
		t.Fatalf("got run %q outcome %q", f.Run, f.Outcome)
	}
}
