package main

import (
	"context"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"gopkg.in/yaml.v3"
)

// tabPublished is what a person published in the tab from Path to
// production: the platform map and the gate blocks it names, newest first.
// The tab's block registry lists them before its seeded blocks, so every
// read after a publish (Build, Delivery, a service, a Stage) sees the newest
// map as an installation's registry would. onMap is the promoter's turn: it
// gets the map before and after each publish of the platform map.
type tabPublished struct {
	mu     sync.Mutex
	blocks []block.Block
	onMap  func(was, now block.PlatformMap)
	// onRevision folds a service's next revision a person published (a
	// request from Offerings) into the fleet the tab reads
	onRevision func(fleet.RawRevision) error
	// onPublished is the Audit log's turn after a person published a
	// revision that is not a preview's, whichever button published it; nil
	// records nothing.
	onPublished func(rev fleet.RawRevision, who string)
	// onRelease is the promoter's turn after a person published a change of
	// a published service: it carries the new revision up the service's
	// Stages (demoDelivery.release); nil carries nothing.
	onRelease func(rev fleet.RawRevision, who string)
	// onRequest is the provider's turn after a person published a request
	// from Offerings: it reports the resources the request added; nil
	// reports none.
	onRequest func(rev fleet.RawRevision, c block.Change)
	// onFound declares an offering a person offered from what Pacto found (the offer wizard's inferred start) as the
	// declarer accepts one, and refolds the fleet the tab reads (R17-12: one flow); nil folds nothing
	onFound func(name, text, record, who string) (block.Ref, error)
	// onPreview is the adapter's turn after a person published a preview
	// revision: it provisions the preview's environment; nil provisions
	// nothing.
	onPreview func(rev fleet.RawRevision)
	// onRetire is the tab's turn after a person published a retire of a
	// service version: it drops the version from the fleet when the tab
	// published it itself, and reports whether it did; nil drops nothing.
	onRetire func(c block.Change, who string) (bool, error)
	// onException folds a vulnerability exception who published or
	// withdrew into the fleet the tab reads and records it in the Audit
	// log (source_exception.go); nil keeps it as a block, as before.
	onException func(e tabException, who string) error
	// onWrote is the Audit log's turn after any write a person or an agent made through the tab's writer (R10-09, RC33):
	// it records the one event naming the exact object and revision (storyWorld.wroteBlock) and answers the reference
	// with the record's digest; nil records nothing.
	onWrote func(who string, p block.Plan, ref block.Ref, draft bool) (block.Ref, error)
	// onDraft is the same recorder's turn for a draft asked of another team or withdrawn (storyWorld.wroteDraft).
	onDraft func(d blockdraft.Draft, who, action string) error
	// taken are the versions of a service already on their way, published
	// or not (demoDelivery.versionsOf), so a draft never takes one; nil
	// knows none.
	taken func(service string) []string
	// runs are the environments a service has Stages in
	// (demoDelivery.runsIn), what the kernel judges a route against; nil
	// knows none.
	runs func(service string) []string
}

// newTab is the tab's publish wiring as main_wasm.go runs it: a platform
// map change turns into Stages through d, every revision a person publishes
// folds into the fleet folder holds and is recorded in world's Audit log
// (report gets a failure to record), every published version is carried up
// the service's Stages, and what a Stage is moved to is what its workloads
// run.
func newTab(folder *demoFolder, world *storyWorld, d *demoDelivery, report func(error)) *tabPublished {
	folder.staged = d.hasStages
	d.invalid = func(ref string) []delivery.FindingView { return invalidAt(folder.cur.Load(), ref) }
	d.onDelivered = func(env, service, ref string) { // the workloads run what the promoter moved the Stage to
		if err := folder.delivered(env, service, ref); err != nil {
			report(err)
		}
	}
	return &tabPublished{onMap: d.applyMap, onRevision: publishedTo(folder, d), taken: d.versionsOf, runs: d.runsIn, onRelease: d.release, onWrote: world.wroteBlock, onDraft: world.wroteDraft,
		onPublished: func(rev fleet.RawRevision, who string) {
			if err := world.personPublished(who, rev); err != nil {
				report(err)
			}
		},
		onRetire: func(c block.Change, who string) (bool, error) {
			if !folder.retire(c.Name, c.Version) {
				return false, nil
			}
			return true, folder.fold() // the writer records it (onWrote), removed when it was the last version
		},
		onException: func(e tabException, who string) error {
			folder.excepted = append(folder.excepted, e)
			if err := folder.fold(); err != nil {
				folder.excepted = folder.excepted[:len(folder.excepted)-1]
				return err
			}
			return nil // the writer records it (onWrote), on the revision it excepts
		}}
}

// publishedTo is the tab's onRevision: rev folds into folder's fleet and
// writes its publish record (emitPublish), a preview's extend and discard
// too, so each publish is a run record Metrics count.
func publishedTo(folder *demoFolder, d *demoDelivery) func(fleet.RawRevision) error {
	return func(r fleet.RawRevision) error {
		if err := folder.publish(r); err != nil {
			return err
		}
		d.emitPublish(r)
		return nil
	}
}

// fold folds rev, a revision who published, into the fleet the tab reads,
// and records it in the Audit log unless a preview published it: the one
// path every published revision takes.
// A version that was published once is never published again (cold test 6,
// B3): its history is append-only, so a second revision under the same
// version is refused with VersionConflict and plans again on the next.
func (t *tabPublished) fold(rev fleet.RawRevision, who string) error {
	if c := rev.Bundle.Contract; slices.Contains(t.takenBy(c.Service.Name), c.Service.Version) {
		return refusal.New(refusal.VersionConflict, "service.version", c.Service.Name+" "+c.Service.Version+" is published already: plan again for the next version")
	}
	if err := t.onRevision(rev); err != nil {
		return err
	}
	if _, preview := block.PreviewOf(rev.Bundle.Contract.Service.Version); t.onPublished != nil && !preview {
		t.onPublished(rev, who)
	}
	return nil
}

// wrote is t's onWrote, nil-safe: every write the tab's writer answers passes through it (demoBlockWriter.Publish).
func (t *tabPublished) wrote(who string, p block.Plan, ref block.Ref, draft bool) (block.Ref, error) {
	if t == nil || t.onWrote == nil {
		return ref, nil
	}
	return t.onWrote(who, p, ref, draft)
}

// takenBy is t's taken, nil-safe.
func (t *tabPublished) takenBy(service string) []string {
	if t == nil || t.taken == nil {
		return nil
	}
	return t.taken(service)
}

// tabStored are the kinds the tab keeps once a person publishes them; every
// other kind publishes nothing, as before.
var tabStored = []block.Kind{block.KindLadder, block.KindPolicy}

// stores reports whether t keeps a publish of plan p.
func (t *tabPublished) stores(p block.Plan) bool {
	return t != nil && slices.Contains(tabStored, p.Change.Kind) && p.Change.Action != block.ActionDelete && p.Change.Action != block.ActionRetire
}

// newest is a copy of the published blocks, newest first.
func (t *tabPublished) newest() []block.Block {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.blocks)
}

// publish keeps p's declarations as the newest block of its kind and name,
// signed by signer, and answers its reference: version ladder-<n> after the
// seeded map's for the platform map, <name>-<n> for a gate block.
func (t *tabPublished) publish(p block.Plan, signer string) block.Ref {
	t.mu.Lock()
	n := 1
	for _, b := range t.blocks {
		if b.Kind == p.Change.Kind && b.Name == p.Name {
			n++
		}
	}
	repo, tag := demoProducerRegistry+"/"+oci.GatesRepository, p.Name+"-"+strconv.Itoa(n+1)
	var was block.PlatformMap
	if p.Change.Kind == block.KindLadder {
		repo, tag = demoProducerRegistry+"/"+oci.LadderRepository, delivery.LadderTagPrefix+strconv.Itoa(n+4)
		was = *t.mapLocked()
	}
	b := block.Block{Ref: block.Ref{Repo: repo, Version: tag, Digest: digestOf(string(p.Change.Kind) + " " + tag + "\n" + string(p.Declarations))},
		Kind: p.Change.Kind, Name: p.Name, Version: tag, Files: map[string][]byte{string(p.Change.Kind) + ".yaml": p.Declarations},
		Provenance: block.Provenance{Signer: "oidc:" + signer}}
	t.blocks = slices.Insert(t.blocks, 0, b)
	now, onMap := t.mapLocked(), t.onMap
	t.mu.Unlock()
	if p.Change.Kind == block.KindLadder && onMap != nil {
		onMap(was, *now)
	}
	return b.Ref
}

// keep keeps a publish of a kind the tab does not fold (a golden path, an
// exception, an offering edit) as the newest block of its kind and name,
// signed by signer, so the block list reads it back instead of the tab
// answering a reference it never wrote (unified audit round 1, U03).
func (t *tabPublished) keep(p block.Plan, signer string) block.Ref {
	repo := strings.TrimSuffix(p.Change.Registry, "/")
	if repo == "" {
		repo = demoProducerRegistry
	}
	ref := block.Ref{Repo: repo + "/" + p.Name, Version: p.Change.Version, Digest: digestOf(string(p.Declarations))}
	if t == nil {
		return ref
	}
	files := p.Files
	if len(files) == 0 {
		files = map[string][]byte{string(p.Change.Kind) + ".yaml": p.Declarations}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.blocks = slices.Insert(t.blocks, 0, block.Block{Ref: ref, Kind: p.Change.Kind, Name: p.Name, Version: p.Change.Version, Files: files, Provenance: block.Provenance{Signer: "oidc:" + signer}})
	return ref
}

// listed lists p, which a person published and the fleet folded as ref, in
// the tab's block list too (W01 RC03): Build's catalog, the block list a
// publish reads back from and Offerings then read the same new offering.
func (t *tabPublished) listed(p block.Plan, ref block.Ref, signer string) {
	if t == nil {
		return
	}
	files := p.Files
	if len(files) == 0 {
		files = map[string][]byte{string(p.Change.Kind) + ".yaml": p.Declarations}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.blocks = slices.Insert(t.blocks, 0, block.Block{Ref: ref, Kind: p.Change.Kind, Name: p.Name, Version: p.Change.Version, Files: files, Provenance: block.Provenance{Signer: "oidc:" + signer}})
}

// platformMap is the newest platform map: the one a person published in
// the tab, else the seeded one.
func (t *tabPublished) platformMap() *block.PlatformMap {
	if t == nil {
		return demoPlatformMapFacts()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.mapLocked()
}

func (t *tabPublished) mapLocked() *block.PlatformMap {
	for _, b := range t.blocks {
		if b.Kind == block.KindLadder && b.Name == "platform-map" {
			var v map[string]any
			_ = yaml.Unmarshal(b.Declarations(), &v) // the planner wrote it from decoded values
			if m, err := block.ParsePlatformMap(v); err == nil {
				return &m
			}
		}
	}
	return demoPlatformMapFacts()
}

// list is q's page of the published blocks, for the first page only (the
// registry pages the seeded ones after them).
func (t *tabPublished) list(q block.ListQuery) []block.Block {
	if q.Cursor != "" {
		return nil
	}
	return slices.DeleteFunc(t.newest(), func(b block.Block) bool { return q.Kind != "" && b.Kind != q.Kind })
}

func (t *tabPublished) resolve(_ context.Context, ref block.Ref) (block.Block, bool) {
	for _, b := range t.newest() {
		if b.Ref.Repo == ref.Repo && b.Ref.Digest == ref.Digest {
			return b, true
		}
	}
	return block.Block{}, false
}

// runsOf is the environments the service published at repo has Stages in,
// none when the tab knows no Stages (a nil tab or runs).
func (t *tabPublished) runsOf(_ context.Context, repo string) []string {
	if t == nil || t.runs == nil {
		return nil
	}
	return t.runs(path.Base(repo))
}

// invalidAt is each error the fleet's validator recorded on the revision
// whose contract digest ref names, as the Pacto evaluation reports it.
func invalidAt(q *fleet.Query, ref string) []delivery.FindingView {
	want := delivery.ContractDigest(ref)
	if q == nil || want == "" {
		return nil
	}
	var out []delivery.FindingView
	for _, r := range q.SnapshotForSerialization().Revisions {
		if r.Valid || delivery.ContractDigest(r.ResolvedRef) != want {
			continue
		}
		for _, f := range r.Validation {
			if f.Severity == finding.SeverityError {
				out = append(out, delivery.FindingView{Code: string(f.Code), Severity: string(f.Severity), Message: validation.InvalidAt(r.Contract.Service.Name, f.ContractPath, f.Message)})
			}
		}
	}
	return out
}
