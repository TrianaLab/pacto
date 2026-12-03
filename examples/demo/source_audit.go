package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/auditlog"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ociindex"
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
}

// demoAuditStore is the demo's Audit log with its registry: append writes a
// manifest to it as a push does, and the index reads it back.
type demoAuditStore struct {
	reg      demoAuditRegistry
	verdicts map[string]string
	ix       *ociindex.Index
	reader   *auditlog.Reader
}

// append tags d as tag in the repository path, with its signature verdict,
// and re-syncs the index for that path: a new path joins the log. The demo
// world (source_story.go) writes every record it makes through it.
func (a *demoAuditStore) append(path, tag string, d ociindex.Descriptor, verdict string) error {
	if a.reg.tags[path] == nil {
		a.reg.tags[path] = map[string]ociindex.Descriptor{}
		a.reader.Paths = append(a.reader.Paths, path)
		slices.Sort(a.reader.Paths)
	}
	a.reg.tags[path][tag] = d
	a.verdicts[d.Digest] = verdict
	return a.ix.Sync(context.Background(), path)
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

// demoAudit is newDemoAudit's reader and its existence and verdict check.
func demoAudit(now time.Time, services []string, extra ...auditDemoObject) (*auditlog.Reader, auditlog.Checker) {
	a := newDemoAudit(now, services, extra...)
	return a.reader, a.check
}

// newDemoAudit is the Audit log of the browser demo: a deterministic history of
// the services and offerings it shows over the last 30 days, in three
// registries (one unreachable, so its part reads unknown), with exactly one
// referrer whose subject is gone, one invalid signature, one signer the
// installation does not trust and one unsigned revision.
func newDemoAudit(now time.Time, services []string, extra ...auditDemoObject) *demoAuditStore {
	reg := demoAuditRegistry{tags: map[string]map[string]ociindex.Descriptor{}, down: map[string]bool{"harbor.labs.acme.io/platform/catalogs": true}}
	verdicts := map[string]string{}
	var objects []auditDemoObject
	for i, s := range services[:min(len(services), 12)] {
		objects = append(objects, auditDemoObject{path: "ghcr.io/acme/" + s, name: s, kind: auditContract, revisions: 2 + i%4})
	}
	// one repository per offering (oci://<registry>/platform/offerings/<name>), so each keeps its own versions
	for _, o := range []string{"postgresql", "bucket", "queue"} {
		objects = append(objects, auditDemoObject{path: "registry.eu.acme.io/platform/offerings/" + o, name: o, kind: auditOffering, revisions: 3})
	}
	// the golden path the catalog offers: its template contract
	objects = append(objects, auditDemoObject{path: "ghcr.io/acme/golden-paths/http-service", name: "http-service", kind: auditContract, revisions: 2})
	objects = append(objects, extra...) // the organization's objects (source_org.go)
	actors := []string{"alice@acme.io", "ana@acme.io", "agent:claude on behalf of ana@acme.io", "bob@acme.io"}
	ci := "repo:acme/payments:ref:refs/heads/main"
	// each object starts on its own day and every later revision is newer, so a revision timeline reads in date order
	// (catalog-11): at most 1+11+16 = 28 days back, for at most five revisions
	at := func(object, revision int, step time.Duration) time.Time {
		return now.Add(-time.Duration(1+(object*2)%12+(4-revision)*4)*24*time.Hour + step).Truncate(time.Minute)
	}
	for oi, o := range objects {
		if reg.tags[o.path] == nil {
			reg.tags[o.path] = map[string]ociindex.Descriptor{}
		}
		for r := range o.revisions {
			version := fmt.Sprintf("1.%d.0", r)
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
				reg.refer(o.path, pub.Digest, d)
				verdicts[d.Digest] = auditlog.VerdictVerified
			}
		}
	}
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
	// What each persona the demo signs in as did today (Home's Done today
	// fold reads the Audit log by actor since midnight): alice, the default,
	// approved two promotions; pay-agent asked for one, as an agent may; carol
	// approved one.
	day := now.UTC().Truncate(24 * time.Hour)
	for i, t := range []struct {
		actor, action string
	}{{story.Alice.User, "approved"}, {story.Alice.User, "approved"}, {story.PayAgent.User, "requested"}, {story.Carol.User, "approved"}} {
		o := objects[i]
		last := fmt.Sprintf("1.%d.0", o.revisions-1)
		d := auditDemoDesc(o.path, last+"-today", auditDecision, t.action, t.actor, o.name, reg.tags[o.path][last].Digest,
			day.Add(now.Sub(day)*time.Duration(i+1)/5).Truncate(time.Minute))
		reg.refer(o.path, d.Subject, d)
		verdicts[d.Digest] = auditlog.VerdictVerified
	}
	// The deliberate breaks, each on a different object.
	first := objects[0]
	verdicts[reg.tags[first.path]["1.1.0"].Digest] = auditlog.VerdictInvalid
	verdicts[reg.tags[objects[1].path][strings.Replace(reg.tags[objects[1].path]["1.0.0"].Digest, ":", "-", 1)].Manifests[0].Digest] = auditlog.VerdictUntrusted
	verdicts[reg.tags[objects[2].path]["1.1.0"].Digest] = auditlog.VerdictUnsigned
	lost := auditDemoDesc(objects[3].path, "lost", auditDecision, "approved", actors[3], objects[3].name, auditDemoDigest("deleted"), at(3, 0, time.Hour))
	reg.refer(objects[3].path, lost.Subject, lost)
	verdicts[lost.Digest] = auditlog.VerdictVerified
	paths := []string{"harbor.labs.acme.io/platform/catalogs"}
	for p := range reg.tags {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	a := &demoAuditStore{reg: reg, verdicts: verdicts}
	// The index's clock is the wall clock: a record the world appends later
	// is never newer than the index's now.
	a.ix = ociindex.New(reg, ociindex.Options{Now: time.Now, Verdict: func(_ context.Context, _ string, d ociindex.Descriptor) string {
		return a.verdicts[d.Digest]
	}})
	_ = a.ix.SyncAll(context.Background(), paths) // the unreachable registry reads unknown
	a.reader = &auditlog.Reader{Index: a.ix, Paths: paths}
	return a
}

func auditDemoDigest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func auditDemoDesc(path, id, kind, action, actor, object, subject string, at time.Time) ociindex.Descriptor {
	return ociindex.Descriptor{Digest: auditDemoDigest(path + "@" + id + "#" + kind), MediaType: "application/vnd.oci.image.manifest.v1+json", ArtifactType: kind, Subject: subject,
		Annotations: map[string]string{ociindex.AnnAction: action, ociindex.AnnActor: actor, ociindex.AnnObject: object, ociindex.AnnCreated: at.UTC().Format(time.RFC3339)}}
}

// auditServices are the declared services of q by name, sorted: the objects
// of the demo's history.
func auditServices(q *fleet.Query) []string {
	var out []string
	for _, s := range q.SnapshotForSerialization().Services {
		if !s.Inferred() {
			out = append(out, s.Name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
