package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

// demoAuditRegistry is the demo's registries in memory: every manifest is
// tagged (the tag schema), and a path in down answers nothing, as an
// unreachable registry does.
type demoAuditRegistry struct {
	tags map[string]map[string]ociindex.Descriptor
	down map[string]bool
}

// refer files d as a referrer of subject under the referrers tag schema, as
// a registry without the Referrers API holds it: the tag sha256-<hex> is an
// image index listing the referrers of sha256:<hex>, and a referrer carries
// no tag of its own, so the Audit log never shows a made-up version.
func (r demoAuditRegistry) refer(path, subject string, d ociindex.Descriptor) {
	tag := strings.Replace(subject, ":", "-", 1)
	idx := r.tags[path][tag]
	idx.Manifests = append(idx.Manifests, d)
	idx.MediaType = "application/vnd.oci.image.index.v1+json"
	idx.Digest = auditDemoDigest(path + "@" + tag + fmt.Sprint(len(idx.Manifests)))
	r.tags[path][tag] = idx
}

var errAuditUnreachable = errors.New("dial tcp: connection refused")

func (r demoAuditRegistry) Tags(_ context.Context, path string, fn func([]string) error) error {
	if r.down[path] {
		return errAuditUnreachable
	}
	names := make([]string, 0, len(r.tags[path]))
	for t := range r.tags[path] {
		names = append(names, t)
	}
	slices.Sort(names)
	return fn(names)
}

func (r demoAuditRegistry) Manifest(_ context.Context, path, ref string) (ociindex.Descriptor, error) {
	if r.down[path] {
		return ociindex.Descriptor{}, errAuditUnreachable
	}
	if d, ok := r.tags[path][ref]; ok {
		return d, nil
	}
	for _, d := range r.tags[path] {
		if d.Digest == ref {
			return d, nil
		}
		for _, m := range d.Manifests {
			if m.Digest == ref {
				return m, nil
			}
		}
	}
	return ociindex.Descriptor{}, fmt.Errorf("%s@%s: not found", path, ref)
}

func (demoAuditRegistry) Referrers(context.Context, string, string, func([]ociindex.Descriptor) error) error {
	return ociindex.ErrReferrersUnsupported
}

// The demo's artifact types, as Pacto writes them.
const (
	auditContract  = "application/vnd.pacto.bundle.v1+tar"
	auditOffering  = "application/vnd.pacto.block.offering.v1"
	auditSignature = "application/vnd.dev.sigstore.bundle.v0.3+json"
	auditDecision  = "application/vnd.pacto.decision.v1+json"
	auditEvidence  = "application/vnd.pacto.conformance.v1+json"
	auditSource    = "application/vnd.pacto.source.v1+json"
)

// auditDemoObject is one object of the demo history: its repository, kind
// and how many revisions it published.
type auditDemoObject struct {
	path, name, kind string
	revisions        int
	// versions are the versions it published, oldest first; none means 1.<n>.0
	versions []string
}

// version is the version of o's revision r (0 is the oldest).
func (o auditDemoObject) version(r int) string {
	if o.versions != nil {
		return o.versions[r]
	}
	return fmt.Sprintf("1.%d.0", r)
}

// second is o's second revision, or its only one.
func (o auditDemoObject) second() string { return o.version(min(1, o.revisions-1)) }

// auditDemoPublish publishes every revision of every object, each verified,
// with its signature, approval and evidence referrers; the newest revision of
// a contract is promoted too.
func auditDemoPublish(reg demoAuditRegistry, verdicts map[string]string, objects []auditDemoObject, actors []string, ci string, at func(object, revision int, step time.Duration) time.Time) {
	for oi, o := range objects {
		if reg.tags[o.path] == nil {
			reg.tags[o.path] = map[string]ociindex.Descriptor{}
		}
		for r := range o.revisions {
			version := o.version(r)
			pub := auditDemoDesc(o.path, version, o.kind, "published", ci, o.name, "", at(oi, r, 0))
			reg.tags[o.path][version] = pub
			verdicts[pub.Digest] = auditlog.VerdictVerified
			refs := []struct{ kind, action, actor string }{
				{auditSignature, "signed", ci},
				{auditDecision, "approved", actors[(oi+r)%len(actors)]},
				{auditEvidence, "evidence recorded", "pacto-evidence"},
			}
			if r == o.revisions-1 && o.kind == auditContract {
				refs = append(refs, struct{ kind, action, actor string }{auditDecision, "promoted", actors[(oi+r+1)%len(actors)]})
			}
			for k, ref := range refs {
				d := auditDemoDesc(o.path, fmt.Sprintf("%s-%d", version, k), ref.kind, ref.action, ref.actor, o.name, pub.Digest, at(oi, r, time.Duration(k+1)*17*time.Minute))
				if o.kind == auditContract {
					auditDemoEnv(d, ref.action)
				}
				reg.refer(o.path, pub.Digest, d)
				verdicts[d.Digest] = auditlog.VerdictVerified
			}
		}
	}
}

// demoAudit is the Audit log's reader and check over newDemoAudit's store.
func demoAudit(now time.Time, services []string, versions map[string][]string, extra ...auditDemoObject) (*auditlog.Reader, auditlog.Checker) {
	a := newDemoAudit(now, services, versions, extra...)
	return a.reader, a.check
}

// demoAuditStore is the demo's Audit log with its registry: append writes a
// manifest to it as a push does, and the index reads it back.
type demoAuditStore struct {
	reg      demoAuditRegistry
	verdicts map[string]string
	ix       *ociindex.Index
	reader   *auditlog.Reader
	// ownerOf is the owner key the fleet names for an object now ("" for none or no fleet); owners is the one each
	// object's newest record named, what a record about an object the fleet no longer knows (a retired service) names
	ownerOf func(object string) string
	owners  map[string]string
	// gen counts the syncs after the first: what the index reads changes only then (append), so a read derived from
	// the whole log (the Metrics' promotions) is kept per generation
	gen atomic.Int64
}

// generation is how many times the log changed since it was built.
func (a *demoAuditStore) generation() int64 { return a.gen.Load() }

// append tags d as tag in the repository path, with its signature verdict,
// and re-syncs the index for that path: a new path joins the log. The demo
// story (source_story.go) writes every record it makes through it.
func (a *demoAuditStore) append(path, tag string, d ociindex.Descriptor, verdict string) error {
	if a.reg.tags[path] == nil {
		a.reg.tags[path] = map[string]ociindex.Descriptor{}
		a.reader.Paths = append(a.reader.Paths, path)
		slices.Sort(a.reader.Paths)
	}
	a.own(d)
	a.reg.tags[path][tag] = d
	a.verdicts[d.Digest] = verdict
	defer a.gen.Add(1)
	return a.ix.Sync(context.Background(), path)
}

// own stamps d, and every referrer an index lists, with the owner key its
// object has when recorded (ociindex.AnnOwner), as a writer records it: the
// fleet's owner now, else the one the object's earlier records named, so a
// record keeps the team it belonged to once its service is retired.
func (a *demoAuditStore) own(d ociindex.Descriptor) {
	for _, m := range d.Manifests {
		a.own(m)
	}
	obj := d.Annotations[ociindex.AnnObject]
	if obj == "" {
		return
	}
	ociindex.Record(a.ownerFor, d.Annotations)
	if o := d.Annotations[ociindex.AnnOwner]; o != "" {
		a.owners[obj] = o
	}
}

// ownerFor is the store's owner resolver (ociindex.Owners): the fleet's
// owner of obj now, else the one obj's earlier records named.
func (a *demoAuditStore) ownerFor(obj string) string {
	o := a.owners[obj]
	if a.ownerOf != nil {
		o = cmp.Or(a.ownerOf(obj), o)
	}
	return o
}

// ownedOnWrite is the resolver of a record the demo builds before it is
// written: the demo's store is its registry, and it stamps each record's
// owner as the record is written (own), the way every writer stamps it.
func ownedOnWrite(string) string { return "" }

// auditOwners is the owner key q names for each service by name (its
// summary owner, contract.Owner.KeyString), read once per fleet.
func auditOwners(q *fleet.Query) map[string]string {
	return q.Memo("demo.auditOwners", func() any { return q.SnapshotForSerialization().ServedOwners() }).(map[string]string)
}

// operation records o in the Audit log as the recorder's registry index
// lists an operation record (deliveryrecord.IndexAnnotations): the action by
// who asked, about the service, in the Stage's environment, tagged in the
// repository of that environment's decisions about the service.
func (a *demoAuditStore) operation(o *delivery.OperationObject, svc, env, action string, at time.Time) error {
	p := storyAuditRegistry + "decisions/" + o.Metadata.Namespace + "/" + svc
	d := auditDemoDesc(p, o.Metadata.Name+"/"+action, auditDecision, action, o.Spec.Actor.User, auditObjectOf(o, svc), "", at)
	d.Annotations[ociindex.AnnEnvironment] = env
	// R14-12 (RC33): the run record emitRun writes carries this id, so the run opens this record by it (never by time)
	d.Annotations[ociindex.AnnRun] = demoUID(o.Metadata.UID)
	if o.Status.Outcome != "" {
		d.Annotations[ociindex.AnnOutcome] = string(o.Status.Outcome)
	}
	return a.append(p, o.Metadata.Name+"-"+action, d, auditlog.VerdictVerified)
}

// auditObjectOf is the exact object an operation record is about (R4-18, RC33): a restore or a data deletion is about one
// data box of the service, <service>/<configuration>, so it shows on that box's page and no other box's; every other
// operation is about the service.
func auditObjectOf(o *delivery.OperationObject, svc string) string {
	switch p := o.Spec.Params; {
	case p.Restore != nil && p.Restore.Configuration != "":
		return svc + "/" + p.Restore.Configuration
	case p.DeleteData != nil && p.DeleteData.Configuration != "":
		return svc + "/" + p.DeleteData.Configuration
	}
	return svc
}

// promotions records every promote operation the run records hold as the
// recorder indexes it, so the Audit log and the run records agree (round 3
// W10, RC33). A promote whose record waited on a person (heldFor) has that
// person's approval in the Stage's environment, recorded just before it
// applied, and the promotion names it as its subject; a promote that did not
// wait was the promoter's own, and names none. So every approval the Audit
// log shows is a wait Metrics count as held, and none is invented for a
// promotion nobody approved (R11-02, RC13). The approver is a person of
// approvers, never an agent.
func (a *demoAuditStore) promotions(records []runrecord.Record, approvers []string, versions map[string]string) error {
	for i, r := range records {
		if r.Kind != runrecord.KindOperation || r.Type != "promote" || r.RecordedAt.IsZero() {
			continue
		}
		env := r.Environment
		if env == "" && r.Stage != nil {
			env = r.Stage.Name
		}
		if env == "" || r.Service == "" {
			continue
		}
		p := storyAuditRegistry + "decisions/" + env + "/" + r.Service
		tag := fmt.Sprintf("run-%04d", i)
		// R17-24 (RC33): the version it moved to, resolved from the digest the run record names through the fleet's
		// version/digest map, leads its tags, so History and every section name the version, never the run
		approvedTag, promotedTag := tag+"-approved", tag+"-promoted"
		if v := cmp.Or(versions[r.Contract], versions[r.To]); v != "" { // the contract digest the run cites, else the pointer's
			approvedTag, promotedTag = fmt.Sprintf("%s-approved-%04d", v, i), fmt.Sprintf("%s-promoted-%04d", v, i)
		}
		subject := ""
		if held, err := time.ParseDuration(r.HeldFor); err == nil && held > 0 {
			ap := auditDemoDesc(p, tag+"/approved", auditDecision, "approved", approvers[i%len(approvers)], r.Service, "", r.RecordedAt.Add(-5*time.Minute))
			ap.Annotations[ociindex.AnnEnvironment] = env
			ap.Annotations[ociindex.AnnRun] = r.ID
			if err := a.append(p, approvedTag, ap, auditlog.VerdictVerified); err != nil {
				return err
			}
			subject = ap.Digest
		}
		pr := auditDemoDesc(p, tag+"/promoted", auditDecision, "promoted", "pacto-promoter", r.Service, subject, r.RecordedAt)
		pr.Annotations[ociindex.AnnEnvironment] = env
		// R14-12 (RC33): the promotion names its run and how it ended, so a failed run opens a record that says failed
		pr.Annotations[ociindex.AnnRun] = r.ID
		pr.Annotations[ociindex.AnnOutcome] = r.Outcome
		if err := a.append(p, promotedTag, pr, auditlog.VerdictVerified); err != nil {
			return err
		}
	}
	return nil
}

// check is the Audit log's existence and verdict check over the store.
func (a *demoAuditStore) check(ctx context.Context, e auditlog.Event) (bool, string, error) {
	if _, err := a.reg.Manifest(ctx, e.Registry+"/"+e.Repository, e.Digest); err != nil {
		if errors.Is(err, errAuditUnreachable) {
			return false, "", err
		}
		return false, "", nil
	}
	return true, a.verdicts[e.Digest], nil
}

// newDemoAudit is the Audit log of the browser demo: a deterministic history of
// the services and offerings it shows over the last 30 days, in three
// registries (one unreachable, so its part reads unknown), with exactly one
// referrer whose subject is gone, one invalid signature, one signer the
// installation does not trust and one unsigned revision. A service publishes
// the newest of the versions the fleet holds for it (versions), so every
// version the Audit log names opens its revision.
func newDemoAudit(now time.Time, services []string, versions map[string][]string, extra ...auditDemoObject) *demoAuditStore {
	return newOwnedDemoAudit(now, nil, services, versions, extra...)
}

// newOwnedDemoAudit is newDemoAudit whose every record, seeded or appended,
// names the owner its object has when it is recorded (demoAuditStore.own).
func newOwnedDemoAudit(now time.Time, ownerOf func(object string) string, services []string, versions map[string][]string, extra ...auditDemoObject) *demoAuditStore {
	reg := demoAuditRegistry{tags: map[string]map[string]ociindex.Descriptor{}, down: map[string]bool{"harbor.labs.acme.io/platform/catalogs": true}}
	verdicts := map[string]string{}
	objects := auditDemoObjects(services, versions, extra)
	actors := []string{story.Alice.User, "ana@acme.io", "agent:claude on behalf of ana@acme.io", "bob@acme.io"}
	ci := "repo:acme/payments:ref:refs/heads/main"
	// The seed anchors to the start of the day (history) and of the hour
	// (today), never to the second the demo loaded, so a reload reads the
	// same event times (cold test 2, C9).
	day, hour := now.UTC().Truncate(24*time.Hour), now.UTC().Truncate(time.Hour)
	// each object starts on its own day and every later revision is newer, so a revision timeline reads in date order
	// (catalog-11): at most 1+11+16 = 28 days back, for at most five revisions
	at := func(object, revision int, step time.Duration) time.Time {
		return day.Add(-time.Duration(1+(object*2)%12+(4-revision)*4)*24*time.Hour + step).Truncate(time.Minute)
	}
	auditDemoPublish(reg, verdicts, objects, actors, ci, at)
	// The mesh data source, as the installation publishes each source
	// declaration it connects: two signed revisions, so a source page has
	// Audit log events about that source.
	srcPath := "registry.eu.acme.io/platform/sources/" + demoMeshID
	reg.tags[srcPath] = map[string]ociindex.Descriptor{}
	for r := range 2 {
		version := fmt.Sprintf("1.%d.0", r)
		pub := auditDemoDesc(srcPath, version, auditSource, "published", actors[r], demoMeshID, "", at(len(objects), r, 0))
		sig := auditDemoDesc(srcPath, version+"-sig", auditSignature, "signed", ci, demoMeshID, pub.Digest, at(len(objects), r, 17*time.Minute))
		reg.tags[srcPath][version] = pub
		reg.refer(srcPath, pub.Digest, sig)
		verdicts[pub.Digest], verdicts[sig.Digest] = auditlog.VerdictVerified, auditlog.VerdictVerified
	}
	// The installation's settings declarations (source_settings.go), each
	// published by its signer and signed, oldest first, so Settings has Audit
	// log events about the settings it reads.
	setPath := demoProducerRegistry + "/" + oci.SettingsRepository
	reg.tags[setPath] = map[string]ociindex.Descriptor{}
	for i, b := range slices.Backward(demoSettingsHistory()) {
		r := len(demoSettingsDocs) - 1 - i
		pub := auditDemoDesc(setPath, b.Version, delivery.SettingsArtifactType, "published", b.Provenance.Signer, oci.SettingsRepository, "", at(len(objects), r, 2*time.Hour))
		pub.Digest = b.Ref.Digest
		sig := auditDemoDesc(setPath, b.Version+"-sig", auditSignature, "signed", b.Provenance.Signer, oci.SettingsRepository, pub.Digest, at(len(objects), r, 2*time.Hour+17*time.Minute))
		reg.tags[setPath][b.Version] = pub
		reg.refer(setPath, pub.Digest, sig)
		verdicts[pub.Digest], verdicts[sig.Digest] = auditlog.VerdictVerified, auditlog.VerdictVerified
	}
	// The platform map's environments and gates, each published as its own signed declaration (a placement per
	// environment, a gate document per gate type) six times, so the Build map's environment and gate cards have Audit
	// log events about them, newest five shown.
	for _, x := range []struct {
		repo  string
		names []string
	}{
		{oci.PlacementsRepository, []string{"test", "prod", "prod-eu", "prod-us"}},
		{oci.GatesRepository, []string{"check", "impact", "readiness", "vuln", "person", "verify", "soak"}},
	} {
		docPath := demoProducerRegistry + "/" + x.repo
		reg.tags[docPath] = map[string]ociindex.Descriptor{}
		for ni, n := range x.names {
			for r := range 6 {
				d := auditDemoDesc(docPath, fmt.Sprintf("%s-%d", n, r+1), delivery.SettingsArtifactType, "published", actors[(ni+r)%len(actors)], n, "", at(len(objects)+ni, min(r, 4), time.Duration(r)*3*time.Hour))
				reg.tags[docPath][fmt.Sprintf("%s-%d", n, r+1)] = d
				verdicts[d.Digest] = auditlog.VerdictVerified
			}
		}
	}
	auditVulnEvidence(reg, verdicts, func(i int) time.Time { return at(len(objects)+1+i, 0, 0) })
	// What each persona the demo signs in as did today (Home's Done today
	// fold reads the Audit log by actor since midnight): alice, the default,
	// approved two promotions; pay-agent asked for one, as an agent may; carol
	// approved one.
	for i, t := range []struct {
		actor, action string
	}{{story.Alice.User, "approved"}, {story.Alice.User, "approved"}, {story.PayAgent.User, "requested"}, {story.Carol.User, "approved"}} {
		o := objects[i]
		last := o.version(o.revisions - 1)
		d := auditDemoDesc(o.path, last+"-today", auditDecision, t.action, t.actor, o.name, reg.tags[o.path][last].Digest,
			day.Add(hour.Sub(day)*time.Duration(i+1)/5).Truncate(time.Minute))
		d.Annotations[ociindex.AnnEnvironment] = story.Prod // today's decisions are about production
		reg.refer(o.path, d.Subject, d)
		verdicts[d.Digest] = auditlog.VerdictVerified
	}
	// api-gateway's runtime image (eu-prod's edge, the newest object its
	// cluster page reads; the first object when the fleet has none), pushed
	// by CI as any image is (no Pacto object annotation), and the
	// conformance evidence Pacto recorded on it today about that object: an
	// entity page reads the object's events, so its chain draws the evidence
	// as a referrer whose subject the filters hide.
	{
		o := objects[max(0, slices.IndexFunc(objects, func(o auditDemoObject) bool { return o.name == "api-gateway" }))]
		img := auditDemoDesc(o.path, "runtime", "application/vnd.oci.image.manifest.v1+json", "published", ci, "", "", at(0, 0, 0))
		delete(img.Annotations, ociindex.AnnObject)
		reg.tags[o.path]["runtime"] = img
		d := auditDemoDesc(o.path, "runtime-evidence", auditEvidence, "evidence recorded", "pacto-evidence", o.name, img.Digest, day.Add(hour.Sub(day)/10).Truncate(time.Minute))
		reg.refer(o.path, img.Digest, d)
		verdicts[img.Digest], verdicts[d.Digest] = auditlog.VerdictVerified, auditlog.VerdictVerified
	}
	// The deliberate breaks, each on a different object.
	first := objects[0]
	verdicts[reg.tags[first.path][first.second()].Digest] = auditlog.VerdictInvalid
	verdicts[reg.tags[objects[1].path][strings.Replace(reg.tags[objects[1].path][objects[1].version(0)].Digest, ":", "-", 1)].Manifests[0].Digest] = auditlog.VerdictUntrusted
	verdicts[reg.tags[objects[2].path][objects[2].second()].Digest] = auditlog.VerdictUnsigned
	lost := auditDemoDesc(objects[3].path, "lost", auditDecision, "approved", actors[3], objects[3].name, auditDemoDigest("deleted"), at(3, 0, time.Hour))
	reg.refer(objects[3].path, lost.Subject, lost)
	verdicts[lost.Digest] = auditlog.VerdictVerified
	paths := []string{"harbor.labs.acme.io/platform/catalogs"}
	for p := range reg.tags {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	a := &demoAuditStore{reg: reg, verdicts: verdicts, ownerOf: ownerOf, owners: map[string]string{}}
	for _, p := range paths {
		for _, t := range slices.Sorted(maps.Keys(reg.tags[p])) {
			a.own(reg.tags[p][t])
		}
	}
	// The index's clock runs from the history's now at wall-clock pace: a record
	// the story appends later is never newer than the index's now, and the
	// 90-day window is measured from the history's now, so the oldest seeded
	// record never ages out as the real date moves on (a fixed-clock test failed
	// once the wall clock passed 90 days after a seeded promotion).
	a.ix = ociindex.New(reg, ociindex.Options{Now: storyPace(now), Verdict: func(_ context.Context, _ string, d ociindex.Descriptor) string {
		return a.verdicts[d.Digest]
	}})
	_ = a.ix.SyncAll(context.Background(), paths) // the unreachable registry reads unknown
	a.reader = &auditlog.Reader{Index: a.ix, Paths: paths}
	return a
}

// auditDemoObjects is what the demo's Audit log is about: the first twelve
// services, one repository per offering (oci://<registry>/platform/offerings/<name>,
// so each keeps its own versions), the golden path's template contract and the
// organization's objects, each contract with the newest versions the fleet holds.
func auditDemoObjects(services []string, versions map[string][]string, extra []auditDemoObject) []auditDemoObject {
	var objects []auditDemoObject
	for i, s := range services[:min(len(services), 12)] {
		if s == "" { // a canonical record's place (auditServices)
			continue
		}
		objects = append(objects, auditDemoObject{path: "ghcr.io/acme/" + s, name: s, kind: auditContract, revisions: 2 + i%4})
	}
	for _, o := range []string{"postgresql", "bucket", "queue"} {
		objects = append(objects, auditDemoObject{path: "registry.eu.acme.io/platform/offerings/" + o, name: o, kind: auditOffering, revisions: 3})
	}
	objects = append(objects, auditDemoObject{path: "ghcr.io/acme/golden-paths/http-service", name: "http-service", kind: auditContract, revisions: 2})
	objects = append(objects, extra...) // the organization's objects (source_org.go)
	for i, o := range objects {
		if vs := versions[o.name]; o.kind == auditContract && len(vs) > 0 {
			objects[i].revisions = min(o.revisions, len(vs))
			objects[i].versions = vs[len(vs)-objects[i].revisions:]
		}
	}
	return objects
}

// auditVulnEvidence records, on the image of each service the demo attaches
// vulnerability evidence to (source_vulnerabilities.go), the CI identity
// attaching its SBOM and scan and, for payments-ledger, its owner's VEX
// statement, with the action ids the registry index writes for them.
func auditVulnEvidence(reg demoAuditRegistry, verdicts map[string]string, at func(int) time.Time) {
	ci := "repo:acme/payments:ref:refs/heads/main"
	for i, svc := range []string{orgShowcase, "payments-ledger", "payments-batch"} {
		path := "ghcr.io/acme/" + svc
		if reg.tags[path] == nil {
			reg.tags[path] = map[string]ociindex.Descriptor{}
		}
		img := auditDemoDesc(path, "image", "application/vnd.oci.image.manifest.v1+json", "published", ci, svc, "", at(i))
		reg.tags[path]["image"] = img
		refs := [][2]string{{"application/spdx+json", "sbomAttached"}, {"application/vnd.pacto.scan.v1+json", "scanAttached"}}
		if svc == "payments-ledger" {
			refs = append(refs, [2]string{"application/vnd.openvex+json", "vexAttached"})
		}
		for k, r := range refs {
			d := auditDemoDesc(path, fmt.Sprintf("image-%d", k), r[0], r[1], ci, svc, img.Digest, at(i).Add(time.Duration(k+1)*7*time.Minute))
			reg.refer(path, img.Digest, d)
			verdicts[d.Digest] = auditlog.VerdictVerified
		}
		verdicts[img.Digest] = auditlog.VerdictVerified
	}
}

// auditDemoEnv names the environment a service's Stage decision is about, as
// the promoter annotates it: an approval lets a revision into test, a
// promotion moves it into production.
func auditDemoEnv(d ociindex.Descriptor, action string) {
	switch action {
	case "approved":
		d.Annotations[ociindex.AnnEnvironment] = story.Test
	case "promoted":
		d.Annotations[ociindex.AnnEnvironment] = story.Prod
	}
}

func auditDemoDigest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func auditDemoDesc(path, id, kind, action, actor, object, subject string, at time.Time) ociindex.Descriptor {
	return ociindex.Descriptor{Digest: auditDemoDigest(path + "@" + id + "#" + kind), MediaType: "application/vnd.oci.image.manifest.v1+json", ArtifactType: kind, Subject: subject,
		Annotations: ociindex.Record(ownedOnWrite, map[string]string{ociindex.AnnAction: action, ociindex.AnnActor: actor, ociindex.AnnObject: object, ociindex.AnnCreated: at.UTC().Format(time.RFC3339)})}
}

// auditServices are the declared services of q by name, sorted: the objects
// of the demo's history. An event about one opens its service page, so a name
// only a starter interface or adapter carries (a canonical record, listed as
// its own kind with no service page) is "": it keeps its place, so every
// service keeps the history its position gives it, and names no object.
func auditServices(q *fleet.Query) []string {
	var out []string
	page := map[string]bool{}
	for _, s := range q.SnapshotForSerialization().Services {
		if !s.Inferred() && !slices.Contains(s.Sources, scaleFleetSource) { // the story's, not ?scale='s
			out = append(out, s.Name)
			page[s.Name] = page[s.Name] || (s.Canonical == "" && s.External == "")
		}
	}
	slices.Sort(out)
	out = slices.Compact(out)
	for i, n := range out {
		if !page[n] {
			out[i] = ""
		}
	}
	return out
}

// auditVersions are the versions the fleet q holds for each service, oldest
// first.
func auditVersions(q *fleet.Query) map[string][]string {
	by := map[string][]*semver.Version{}
	for _, r := range q.SnapshotForSerialization().Revisions {
		if v, err := semver.NewVersion(r.Version); err == nil {
			by[r.Service] = append(by[r.Service], v)
		}
	}
	out := map[string][]string{}
	for svc, vs := range by {
		slices.SortFunc(vs, func(a, b *semver.Version) int { return a.Compare(b) })
		vs = slices.CompactFunc(vs, func(a, b *semver.Version) bool { return a.Equal(b) })
		for _, v := range vs {
			out[svc] = append(out[svc], v.Original())
		}
	}
	return out
}

// auditDigestVersions is every revision of q by its digest: the version/digest map a promotion record's run digest is
// resolved through.
func auditDigestVersions(q *fleet.Query) map[string]string {
	out := map[string]string{}
	for _, r := range q.SnapshotForSerialization().Revisions {
		if r.Digest != "" && r.Version != "" {
			out[r.Digest] = r.Version
		}
	}
	return out
}

// storyPace is a clock that starts at now and runs at wall-clock pace: one of the demo's clock definitions, beside
// writeNow, which pkg/dashboard's TestServerMethodsReadTheOneClock lets read the wall clock.
func storyPace(now time.Time) func() time.Time {
	start := time.Now()
	return func() time.Time { return now.Add(time.Since(start)) }
}
