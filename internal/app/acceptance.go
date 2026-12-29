package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"

	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/sigstore/sigstore-go/pkg/root"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// acceptanceReadTimeout bounds reading the acceptances of one subject.
var acceptanceReadTimeout = 15 * time.Second

const (
	// maxAcceptanceManifest is the largest acceptance manifest a reader
	// fetches; the record layer is bounded by delivery.MaxAcceptanceBytes.
	maxAcceptanceManifest = 4 << 10
	// AcceptancesTruncated says the bound was reached before a counted
	// record was found: the answer reads unverified, never accepted.
	AcceptancesTruncated = "ACCEPTANCES_TRUNCATED"
	publicGoodNote       = "no installation signer policy was read; acceptances judged with public-good issuers"
)

// acceptanceStore reads the acceptance records attached to a service's
// bundle in its own repository, verified with the installation signer
// policy (else public-good Sigstore) and judged by delivery.JudgeAcceptance.
// listings remembers each subject's attached listing for one run.
type acceptanceStore struct {
	open     func(path string) (*remote.Repository, error)
	pull     func() publish.Registry
	verify   func(ctx context.Context, raw []byte) (delivery.PublisherIdentity, time.Time, error)
	rules    []delivery.SignerClassRule
	note     string
	now      func() time.Time
	listings map[string][]acceptanceCandidate
	// ownerPolicy reads a bundle repository's owner policy and provenance
	// checks the signature an attested owner is read from; with no
	// ownerPolicy the declared owner alone accepts. owners remembers each
	// subject's answer for one run.
	ownerPolicy OwnerPolicyFunc
	provenance  *ProvenanceChecker
	owners      map[string]delivery.AcceptanceOwner
}

// ownerRuled is st judging acceptances under the owner rule: the owner
// policy Service.OwnerPolicy reads beside each bundle repository, and the
// owners attested in bundles prov checks (none when nil).
func (s *Service) ownerRuled(st *acceptanceStore, prov *ProvenanceChecker) *acceptanceStore {
	st.ownerPolicy, st.provenance, st.owners = s.fleetOwnerPolicy(""), prov, map[string]delivery.AcceptanceOwner{}
	return st
}

// acceptProvenance checks bundle signatures over env's registry against
// what trust reads, as the fleet does; nil for a registry that lists no
// referrers.
func acceptProvenance(env sysDeps, trust func(context.Context) (Installation, error)) *ProvenanceChecker {
	return acceptProvenanceOver(env.publishRegistry(), trust)
}

// acceptProvenanceOver is acceptProvenance over reg.
func acceptProvenanceOver(reg publish.Registry, trust func(context.Context) (Installation, error)) *ProvenanceChecker {
	pr, ok := reg.(provenanceRegistry)
	if !ok {
		return nil
	}
	p := newProvenanceChecker(pr)
	p.Trust = trust
	return p
}

// acceptanceOwner is who may accept for q's subject: its declared owner,
// and under q.Repo's verified owner policy that owner or, when it declares
// none, the owner its record attests (fleet.AttestedOwner), judged by the
// policy. With no policy it is the declared owner alone, as before owner
// policies.
func (st *acceptanceStore) acceptanceOwner(ctx context.Context, q acceptanceQuery) delivery.AcceptanceOwner {
	o := delivery.DeclaredAcceptanceOwner(q.Owner)
	if st.ownerPolicy == nil {
		return o
	}
	if got, ok := st.owners[q.Subject]; ok {
		return got
	}
	if o.Policy, _ = st.ownerPolicy(ctx, q.Repo); o.Policy != nil && q.Owner.IsEmpty() && st.provenance != nil {
		rev := &fleet.ContractRevision{Record: q.Record, Provenance: st.provenance.Check(ctx, "oci", "oci://"+q.Subject, q.Contract)}
		if owner, citation, _, ok := fleet.AttestedOwner(rev); ok {
			o.Claim = delivery.OwnerClaim{Owner: owner, Provenance: fleet.OwnerProvenanceAttested, Source: citation}
		}
	}
	st.owners[q.Subject] = o
	return o
}

// newAcceptanceStore builds the store over env's registry credentials and
// the installation signer policy trust reads; with none read, records are
// verified under public-good Sigstore and the store's note says so.
// ponytail: signers are classified by the default rule, as signed approvals
// are; the verified policy's class rules are the upgrade path.
func newAcceptanceStore(ctx context.Context, env sysDeps, trust func(context.Context) (Installation, error)) *acceptanceStore {
	st := &acceptanceStore{open: env.refusalRepo, pull: env.publishRegistry, now: env.now, listings: map[string][]acceptanceCandidate{}}
	var signers []delivery.PersonSigner
	if trust != nil {
		if in, err := trust(ctx); err == nil {
			signers = in.Signers
		}
	}
	if len(signers) > 0 {
		st.verify = policyVerifier(signers)
		return st
	}
	st.note, st.verify = publicGoodNote, publicGoodVerifier()
	return st
}

// policyVerifier verifies a record under each installation signer in turn.
func policyVerifier(signers []delivery.PersonSigner) func(context.Context, []byte) (delivery.PublisherIdentity, time.Time, error) {
	return func(_ context.Context, raw []byte) (delivery.PublisherIdentity, time.Time, error) {
		return signing.VerifyAnyPerson(raw, signers)
	}
}

// publicGoodVerifier verifies a record under public-good Sigstore's root,
// fetched on the first record.
func publicGoodVerifier() func(context.Context, []byte) (delivery.PublisherIdentity, time.Time, error) {
	var tm root.TrustedMaterial
	return func(_ context.Context, raw []byte) (delivery.PublisherIdentity, time.Time, error) {
		if tm == nil {
			got, err := publicGoodRoot(signing.PublicTUF)
			if err != nil {
				return delivery.PublisherIdentity{}, time.Time{}, fmt.Errorf("public-good Sigstore's trusted root: %w", err)
			}
			tm = got
		}
		return signing.VerifyKeyless(raw, tm)
	}
}

// acceptanceQuery is what readAcceptances reads: the acceptances attached
// to Subject (<repository>@sha256:<hex>, of Service at Version, owned by
// Owner as that bundle declares) in Repo, on Subject's host only. Expires
// is the expiry of a break a record accepts, "" when unknown; Wants stops
// the read at the first counted record it accepts. Contract and Record are
// the subject's, read for an owner it attests.
type acceptanceQuery struct {
	Subject, Repo    string
	Service, Version string
	Owner            contract.Owner
	Contract         *contract.Contract
	Record           *contract.InferredRecord
	Expires          func(delivery.AcceptedBreak) string
	Wants            func(impact.Acceptance) bool
}

// acceptanceCandidate is one listed record: a referrer manifest, or a
// write-once tag resolved when it is read.
type acceptanceCandidate struct {
	name string
	desc ocispec.Descriptor
	tag  string
}

// readAcceptances reads at most delivery.MaxAcceptances records attached
// to q.Subject and judges each. Referrers come first in listing order, then
// tags sorted by name. A record that does not verify or belongs to another
// subject, service or version is ignored, with a note, and never listed.
// The read stops at the first counted record q.Wants accepts; reaching the
// bound without one adds the AcceptancesTruncated note.
func (st *acceptanceStore) readAcceptances(ctx context.Context, q acceptanceQuery) ([]delivery.JudgedAcceptance, []string, error) {
	subjRepo, dgst, _ := strings.Cut(q.Subject, "@")
	if hostOf(q.Repo) != hostOf(subjRepo) {
		return nil, nil, fmt.Errorf("the acceptances of %s are read only on %s, never on %s", q.Subject, hostOf(subjRepo), hostOf(q.Repo))
	}
	ctx, cancel := context.WithTimeout(ctx, acceptanceReadTimeout)
	defer cancel()
	repo, err := st.open(q.Repo)
	if err != nil {
		return nil, nil, err
	}
	cands, err := st.candidates(ctx, repo, q.Repo, dgst)
	if err != nil {
		return nil, nil, fmt.Errorf("listing the acceptances of %s: %w", q.Subject, err)
	}
	var notes []string
	if st.note != "" {
		notes = append(notes, st.note)
	}
	var out []delivery.JudgedAcceptance
	seen, read := map[digest.Digest]bool{}, 0
	for _, c := range cands {
		d, why, err := resolveCandidate(ctx, repo, c)
		if err != nil {
			return nil, nil, fmt.Errorf("reading the acceptance %s: %w", c.name, err)
		}
		if why == "" && seen[d.Digest] {
			continue // a record that is both a referrer and a tag
		}
		if read++; read > delivery.MaxAcceptances {
			notes = append(notes, fmt.Sprintf("%s: more than %d acceptance records are attached to %s and none read counts, so it reads unverified",
				AcceptancesTruncated, delivery.MaxAcceptances, q.Subject))
			break
		}
		seen[d.Digest] = why == ""
		j, why, err := st.judgeOne(ctx, repo, d, why, q, dgst)
		if err != nil {
			return nil, nil, fmt.Errorf("reading the acceptance %s: %w", c.name, err)
		}
		if why != "" {
			notes = append(notes, "ignored acceptance "+c.name+": "+why)
			continue
		}
		out = append(out, j)
		if j.State == impact.AcceptCounted && q.Wants(j.ForImpact()) {
			break
		}
	}
	return out, notes, nil
}

// candidates lists what is attached to repo@dgst once per run: acceptance
// referrers and the write-once acceptance tags of that subject, sorted.
func (st *acceptanceStore) candidates(ctx context.Context, repo *remote.Repository, path, dgst string) ([]acceptanceCandidate, error) {
	key := path + "@" + dgst
	if c, ok := st.listings[key]; ok {
		return c, nil
	}
	subject, err := repo.Resolve(ctx, dgst)
	if err != nil {
		return nil, err
	}
	descs, tags, err := ocireferrer.Attached(ctx, repo, subject, delivery.AcceptanceTagPrefix+subject.Digest.Encoded()+"-")
	if err != nil {
		return nil, err
	}
	var out []acceptanceCandidate
	for _, d := range descs {
		// A registry that ignores a manifest's artifactType lists the config
		// media type, the empty JSON for every ocireferrer artifact: the
		// manifest read says what it is.
		if d.ArtifactType == delivery.AcceptanceArtifactType || d.ArtifactType == ocispec.MediaTypeEmptyJSON {
			out = append(out, acceptanceCandidate{name: d.Digest.String(), desc: d})
		}
	}
	slices.Sort(tags)
	for _, t := range tags {
		out = append(out, acceptanceCandidate{name: t, tag: t})
	}
	st.listings[key] = out
	return out, nil
}

// judgeOne reads and judges the record manifest d: the judged record, or
// why it is ignored (resolved, when resolving its tag already said why), or
// a registry failure.
func (st *acceptanceStore) judgeOne(ctx context.Context, repo *remote.Repository, d ocispec.Descriptor, resolved string, q acceptanceQuery, dgst string) (delivery.JudgedAcceptance, string, error) {
	if resolved != "" {
		return delivery.JudgedAcceptance{}, resolved, nil
	}
	layer, _, why, err := acceptanceLayer(ctx, repo, d, dgst)
	if why != "" || err != nil {
		return delivery.JudgedAcceptance{}, why, err
	}
	bundle, err := content.FetchAll(ctx, repo, layer)
	if err != nil {
		return delivery.JudgedAcceptance{}, "", err
	}
	var signer delivery.PublisherIdentity
	var at time.Time
	stmt, id, err := delivery.OpenAcceptance(bundle, func(b []byte) (err error) {
		signer, at, err = st.verify(ctx, b)
		return err
	})
	if err != nil {
		return delivery.JudgedAcceptance{}, "it does not verify: " + err.Error(), nil
	}
	if why := delivery.ForeignAcceptance(stmt, q.Service, q.Version, dgst); why != "" {
		return delivery.JudgedAcceptance{}, why, nil
	}
	expires := ""
	if b := stmt.Predicate.Break; b != nil && q.Expires != nil {
		expires = q.Expires(*b)
	}
	state, reason := delivery.JudgeAcceptance(stmt, signer, st.rules, st.acceptanceOwner(ctx, q), expires, at, st.now())
	return delivery.JudgedAcceptance{Record: stmt.Predicate, ID: id, Ref: q.Repo + "@" + d.Digest.String(), Signer: signer.Subject,
		Issuer: signer.Issuer, State: state, Reason: reason, SignedAt: at}, "", nil
}

// resolveCandidate is the manifest descriptor of c: a referrer's own, or
// what its tag names when the tag's suffix is that manifest's 12 hex.
func resolveCandidate(ctx context.Context, repo *remote.Repository, c acceptanceCandidate) (ocispec.Descriptor, string, error) {
	if c.tag == "" {
		return c.desc, "", nil
	}
	d, err := repo.Resolve(ctx, c.tag)
	switch {
	case errors.Is(err, errdef.ErrNotFound):
		return d, "the tag was listed and is gone", nil
	case err != nil:
		return d, "", err
	}
	if suffix := c.tag[strings.LastIndex(c.tag, "-")+1:]; len(suffix) != 12 || !strings.HasPrefix(d.Digest.Encoded(), suffix) {
		return d, "the tag does not name the manifest it points at", nil
	}
	return d, "", nil
}

// acceptanceLayer reads the manifest d, at most maxAcceptanceManifest
// bytes, and returns its one record layer and its subject when it is an
// acceptance (of dgst, unless dgst is "") of at most
// delivery.MaxAcceptanceBytes. Sizes are checked on each descriptor before
// anything is fetched.
func acceptanceLayer(ctx context.Context, repo *remote.Repository, d ocispec.Descriptor, dgst string) (ocispec.Descriptor, string, string, error) {
	if d.Size > maxAcceptanceManifest {
		return ocispec.Descriptor{}, "", fmt.Sprintf("its manifest is larger than %s", words.Count(maxAcceptanceManifest, "byte", "bytes")), nil
	}
	raw, err := content.FetchAll(ctx, repo, d)
	if err != nil {
		return ocispec.Descriptor{}, "", "", err
	}
	var m ocispec.Manifest
	_ = json.Unmarshal(raw, &m) // a manifest that does not decode is no acceptance
	switch {
	case m.ArtifactType != delivery.AcceptanceArtifactType || len(m.Layers) != 1:
		return ocispec.Descriptor{}, "", "it is no acceptance record", nil
	case m.Subject == nil || dgst != "" && m.Subject.Digest != digest.Digest(dgst):
		return ocispec.Descriptor{}, "", "it is attached to another subject", nil
	case m.Layers[0].Size > delivery.MaxAcceptanceBytes:
		return ocispec.Descriptor{}, "", fmt.Sprintf("its record is larger than %s", words.Count(delivery.MaxAcceptanceBytes, "byte", "bytes")), nil
	}
	return m.Layers[0], m.Subject.Digest.String(), "", nil
}

// readCited reads the acceptance record a bundle cites
// (<repository>@sha256:<hex>) by digest, on host only, and judges it
// against the bundle it is attached to, which must be service's; expires
// is a break's expiry, as acceptanceQuery.Expires. It returns why the
// record no longer counts as cited (gone, elsewhere, another service's or
// not verifying) or a registry failure.
//
// ponytail: the manifest is fetched twice, here for its subject and in
// judgeOne; both reads are bounded at maxAcceptanceManifest.
func (st *acceptanceStore) readCited(ctx context.Context, ref, host, service string, expires func(delivery.AcceptedBreak) string) (delivery.JudgedAcceptance, string, error) {
	path, dgst, _ := strings.Cut(ref, "@")
	if _, err := digest.Parse(dgst); err != nil {
		return delivery.JudgedAcceptance{}, "it names no manifest digest", nil
	}
	if h := hostOf(path); h != host {
		return delivery.JudgedAcceptance{}, "it is on " + h + ", read only on " + host, nil
	}
	ctx, cancel := context.WithTimeout(ctx, acceptanceReadTimeout)
	defer cancel()
	repo, err := st.open(path)
	if err != nil {
		return delivery.JudgedAcceptance{}, "", err
	}
	d, err := repo.Resolve(ctx, dgst)
	switch {
	case errors.Is(err, errdef.ErrNotFound):
		return delivery.JudgedAcceptance{}, "the record is gone", nil
	case err != nil:
		return delivery.JudgedAcceptance{}, "", err
	}
	_, subject, why, err := acceptanceLayer(ctx, repo, d, "")
	if why != "" || err != nil {
		return delivery.JudgedAcceptance{}, why, err
	}
	b, err := st.pull().Pull(ctx, path+"@"+subject)
	if err != nil {
		return delivery.JudgedAcceptance{}, "", fmt.Errorf("reading %s@%s: %w", path, subject, err)
	}
	rec, _ := contract.ReadInferredRecord(b.FS) // an unreadable record makes the owner declared as written
	q := acceptanceQuery{Subject: path + "@" + subject, Repo: path, Service: string(fleet.NewServiceKeyDomain(contract.OCIDomain(path), b.Contract.Service.Name)),
		Version: b.Contract.Service.Version, Owner: delivery.DeclaredOwner(b.Contract, rec), Contract: b.Contract, Record: rec, Expires: expires}
	if q.Service != service {
		return delivery.JudgedAcceptance{}, "it is attached to " + q.Service + ", not " + service, nil
	}
	return st.judgeOne(ctx, repo, d, "", q, subject)
}

// AcceptOptions is one accept edit (pacto block plan service/<ref> with no start): the accepting service (Ref, a
// bundle repository, or Dir, its checkout), what it accepts (every proposed
// range, named fields as key or key=value, or a break as
// <provider>@<version>, read from From when that version is unpublished),
// the intent digest of a plan reviewed earlier, and the reader of the
// installation signer policy (nil reads none).
type AcceptOptions struct {
	Ref, Dir string
	Proposed bool
	Fields   []string
	Break    string
	From     string
	Intent   string
	// Vulnerability is the exception the edit accepts: one vulnerability
	// until a date at most delivery.MaxExceptionDays ahead, and why.
	Vulnerability *delivery.AcceptedVulnerability
	Trust         func(context.Context) (Installation, error)
	// Signing is how Accept signs: 513-S3's declare signer, where only a
	// person's interactive login signs the record and every other signer
	// writes a draft on behalf of OnBehalfOf.
	Signing    declareSigning
	OnBehalfOf string
	// Agent is a run on an agent's behalf (pacto_block_publish): it writes a
	// draft and never logs a person in.
	Agent bool
	// Draft is an acceptance draft (<repo>:pacto-accept-draft-<n>) a
	// person accepts: its record is planned again and signed by them.
	Draft string
	// Write opens the repository the record or draft is written to; nil
	// opens it with the CLI's credentials. A server writes through a push
	// scope that holds the accepting service's repository alone.
	Write func(path string) (*remote.Repository, error)
	// Getenv reads SOURCE_DATE_EPOCH for the default expiry of an undated
	// break read from a checkout, as pacto ci does; nil reads git alone.
	Getenv func(string) string
	// draftOf is the draft a replanned run comes from, so every command it
	// names accepts that draft again.
	draftOf string
}

// AcceptPlan is what an accept edit would sign: the record for Service at
// Version, attached to Subject, who may accept it, the acceptances already
// attached and the intent digest that names exactly this plan.
type AcceptPlan struct {
	Service       string                          `json:"service"`
	Version       string                          `json:"version"`
	Subject       string                          `json:"subject"`
	Kind          string                          `json:"kind"`
	Ranges        []delivery.AcceptedRange        `json:"ranges,omitempty"`
	Break         *delivery.AcceptedBreak         `json:"break,omitempty"`
	Vulnerability *delivery.AcceptedVulnerability `json:"vulnerability,omitempty"`
	Expires       string                          `json:"expires,omitempty"`
	WhoMayAccept  string                          `json:"whoMayAccept"`
	Existing      []impact.Acceptance             `json:"existing,omitempty"`
	Notes         []string                        `json:"notes,omitempty"`
	IntentDigest  string                          `json:"intentDigest"`
	// Draft and OnBehalfOf are the acceptance draft a person accepts and
	// the person it asserts it was written for.
	Draft      string `json:"draft,omitempty"`
	OnBehalfOf string `json:"onBehalfOf,omitempty"`
	// Drafts are the accepting service's acceptance drafts, newest first and
	// at most MaxListedDrafts; DraftsTotal counts them all.
	Drafts      []AcceptDraftView `json:"drafts,omitempty"`
	DraftsTotal int               `json:"draftsTotal,omitempty"`
	// owner, repo and record are who may accept, the accepting service's
	// bundle repository and the record the plan would sign.
	owner  delivery.AcceptanceOwner
	repo   string
	record delivery.AcceptanceRecord
}

// AcceptPlan plans one accept edit against the accepting service's
// newest published version and writes nothing.
func (s *Service) AcceptPlan(ctx context.Context, opts AcceptOptions) (*AcceptPlan, error) {
	if err := acceptConflict(opts); err != nil {
		return nil, err
	}
	if opts.Draft != "" {
		return s.planDraft(ctx, opts)
	}
	env := s.env()
	reg := env.publishRegistry()
	repo, err := acceptRepo(opts)
	if err != nil {
		return nil, err
	}
	version, dgst, b, err := newestPublished(ctx, reg, repo, opts)
	if err != nil {
		return nil, err
	}
	c := b.Contract
	rec, err := contract.ReadInferredRecord(b.FS)
	if err != nil {
		return nil, fmt.Errorf("the inferred record of %s:%s: %w", repo, version, err)
	}
	p := &AcceptPlan{Service: string(fleet.NewServiceKeyDomain(contract.OCIDomain(repo), c.Service.Name)), Version: version, Subject: repo + "@" + dgst}
	r := delivery.AcceptanceRecord{Service: p.Service, Version: version}
	if err := s.planRecord(ctx, reg, repo, b, rec, &opts, p, &r); err != nil {
		return nil, err
	}
	p.Kind, p.Ranges, p.Break, p.Vulnerability = r.Kind, r.Ranges, r.Break, r.Vulnerability
	st := s.ownerRuled(newAcceptanceStore(ctx, env, opts.Trust), acceptProvenance(env, opts.Trust))
	q := acceptanceQuery{Subject: p.Subject, Repo: repo, Service: p.Service, Version: version, Owner: delivery.DeclaredOwner(c, rec), Contract: c, Record: rec,
		Expires: sameBreakExpiry(r.Break, p.Expires), Wants: wantsSame(r.Break)}
	p.owner, p.repo, p.record = st.acceptanceOwner(ctx, q), repo, r
	p.WhoMayAccept, _ = delivery.OwnerRoute(c.Service.Name, p.owner.Claim.Owner)
	judged, notes, err := st.readAcceptances(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, j := range judged {
		p.Existing = append(p.Existing, j.ForImpact())
	}
	if v := r.Vulnerability; v != nil && v.Withdrawn && !liveException(judged, v.ID) {
		return nil, refusal.New(refusal.ExceptionNotFound, "--withdraw-vulnerability",
			fmt.Sprintf("%s %s has no exception for %s to withdraw", p.Service, version, v.ID)).WithCLI("pacto fleet affected " + v.ID)
	}
	p.Notes = notes
	if opts.draftOf == "" {
		p.Drafts, p.DraftsTotal, p.Notes = s.acceptDrafts(ctx, repo, p.Notes)
	}
	p.IntentDigest = delivery.AcceptanceIntent(r, p.Subject)
	if opts.Intent != "" && opts.Intent != p.IntentDigest {
		return p, refusal.StalePlan("--intent", opts.Intent, p.IntentDigest).WithCLI(acceptCommand(opts, "--intent "+p.IntentDigest))
	}
	return p, nil
}

// planRecord fills what r accepts: the vulnerability opts names, the
// break, with its expiry in p, else the ranges it selects.
func (s *Service) planRecord(ctx context.Context, reg publish.Registry, repo string, b *contract.Bundle, rec *contract.InferredRecord, opts *AcceptOptions, p *AcceptPlan, r *delivery.AcceptanceRecord) (err error) {
	if v := opts.Vulnerability; v != nil {
		r.Kind, r.Vulnerability, p.Expires = delivery.AcceptKindVulnerability, v, v.Until
		return checkException(*v, s.env().now())
	}
	if opts.Break == "" {
		r.Kind = delivery.AcceptKindRanges
		r.Ranges, err = acceptFields(rec, *opts)
		return err
	}
	r.Kind = delivery.AcceptKindBreak
	if r.Break, p.Expires, err = acceptBreak(ctx, reg, repo, b.Contract, rec, opts); err != nil {
		return err
	}
	if p.Expires == "" && opts.From != "" && !strings.HasPrefix(opts.From, contract.OCIScheme) {
		// An undated break in a checkout expires as pacto ci and pacto impact
		// date it: HEAD's commit time + 30 days.
		p.Expires, _ = s.checkoutExpiry(ctx, ImpactOptions{NewPath: opts.From, Getenv: opts.Getenv})()
	}
	return nil
}

// liveException reports whether judged leaves an exception for id: its
// newest record the owner signed, unexpired and not withdrawn.
func liveException(judged []delivery.JudgedAcceptance, id string) bool {
	var js []delivery.JudgedException
	for _, j := range judged {
		if x, ok := j.Judged(); ok && x.ID == id {
			js = append(js, x)
		}
	}
	return len(delivery.NewestExceptions(js)) > 0
}

// vulnerabilityID is the shape of a vulnerability id an exception names:
// CVE-…, GHSA-…, a distribution's or a scanner's own id.
var vulnerabilityID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// checkException refuses an exception whose id is not an id,
// whose until date is not after today or more than delivery.MaxExceptionDays ahead
// of now, or whose reason is empty or over 500 characters.
//
// A withdrawal names the id and why, and no until.
func checkException(v delivery.AcceptedVulnerability, now time.Time) error {
	until, err := time.Parse(time.DateOnly, v.Until)
	field, msg := "", ""
	switch {
	case !vulnerabilityID.MatchString(v.ID) && v.Withdrawn:
		field, msg = "--withdraw-vulnerability", "Name the vulnerability whose exception you withdraw by its id, such as CVE-2026-0001."
	case !vulnerabilityID.MatchString(v.ID):
		field, msg = "--accept-vulnerability", "Name the vulnerability you accept by its id, such as CVE-2026-0001 or GHSA-xxxx-xxxx-xxxx."
	case v.Withdrawn && v.Until != "":
		field, msg = "--until", "A withdrawal ends the exception now: drop --until."
	case v.Withdrawn:
	case err != nil:
		field, msg = "--until", "The last day the exception covers is a YYYY-MM-DD date, not "+strconv.Quote(v.Until)+"."
	case !until.After(now) || until.After(now.AddDate(0, 0, delivery.MaxExceptionDays)):
		field, msg = "--until", fmt.Sprintf("The exception ends after today and at most %s ahead: %s is outside that.", words.Count(delivery.MaxExceptionDays, "day", "days"), v.Until)
	default:
	}
	if field == "" {
		ask := "why the vulnerability is accepted"
		if v.Withdrawn {
			ask = "why you withdraw it"
		}
		if r := validation.ReasonRefusal("--reason", ask, v.Reason); r != nil {
			return r
		}
		return nil
	}
	return refusal.New(refusal.ArgumentInvalid, field, msg)
}

// acceptConflict refuses a run that names two kinds of record: one record
// accepts ranges, a break or a vulnerability, and a draft is accepted as it
// was written.
func acceptConflict(opts AcceptOptions) error {
	ranges := opts.Proposed || len(opts.Fields) > 0
	vuln := opts.Vulnerability != nil
	var msg string
	switch {
	case opts.Draft != "" && (ranges || opts.Break != "" || vuln):
		msg = "--from-draft accepts the draft as it was written: drop --proposed, --accept, --break and --accept-vulnerability"
	case opts.Break != "" && ranges:
		msg = "one record accepts ranges or a break: plan --break and --proposed or --accept as two changes"
	case vuln && (ranges || opts.Break != ""):
		msg = "one record accepts ranges, a break or a vulnerability: plan --accept-vulnerability as its own change"
	default:
		return nil
	}
	return refusal.New(refusal.FieldNotAcceptable, "--from-draft", msg).WithCLI(acceptCommand(AcceptOptions{Dir: opts.Dir, Ref: opts.Ref}, "--proposed"))
}

// planDraft plans accepting the acceptance draft opts.Draft: the draft's
// record planned again against the registry now, refused PlanStale when
// anything moved since the draft was written, with the person it is on
// behalf of and what its signature shows.
func (s *Service) planDraft(ctx context.Context, opts AcceptOptions) (*AcceptPlan, error) {
	repo, err := acceptRepo(opts)
	if err != nil {
		return nil, err
	}
	notFound := refusal.New(refusal.DraftNotFound, "--from-draft", opts.Draft+" holds no acceptance draft for "+repo).WithCLI(acceptCommand(AcceptOptions{Ref: repo}, "--proposed"))
	if contract.OCIRepository(opts.Draft) != repo {
		return nil, notFound
	}
	d, signed, err := s.readAcceptanceDraft(ctx, opts.Draft)
	if err != nil {
		return nil, err
	}
	if subject, _, _ := strings.Cut(d.Subject, "@"); subject != repo || d.Record.Intent == "" {
		return nil, notFound
	}
	note, err := draftSignature(d, signed, opts.Signing.TrustedRoot)
	if err != nil {
		return nil, err
	}
	p, err := s.AcceptPlan(ctx, draftOptions(opts, d, repo))
	if p != nil {
		p.Draft, p.OnBehalfOf, p.Notes = opts.Draft, d.OnBehalfOf, append(p.Notes, note)
	}
	return p, err
}

// draftOptions is the accept edit that plans d's record again: its
// fields (key=value where the value is not the proposal) or its break, with
// the intent digest the person reviewed, else the draft's.
func draftOptions(opts AcceptOptions, d delivery.AcceptanceDraft, repo string) AcceptOptions {
	o := opts
	o.Ref, o.Dir, o.Draft, o.Proposed, o.Fields, o.Break, o.draftOf = repo, "", "", false, nil, "", opts.Draft
	o.Vulnerability = d.Record.Vulnerability
	o.Intent = cmp.Or(opts.Intent, d.Record.Intent)
	if b := d.Record.Break; b != nil {
		_, name := fleet.ParseServiceKey(fleet.ServiceKey(b.Provider))
		o.Break = name + "@" + b.Version
	}
	for _, r := range d.Record.Ranges {
		f := r.Field
		if r.Proposed != "" && r.Value != r.Proposed {
			f += "=" + r.Value
		}
		o.Fields = append(o.Fields, f)
	}
	return o
}

// draftSignature says what an acceptance draft's signature shows: nothing
// for an unsigned draft or a signer naming no identity (its proposer is
// asserted), else the asker it names, verified. bundle is the signed draft,
// nil when it is unsigned.
func draftSignature(d delivery.AcceptanceDraft, bundle []byte, trustedRoot string) (string, error) {
	a := d.Asker
	switch {
	case bundle == nil:
		return "unsigned draft, proposer asserted", nil
	case a.Subject == "" || a.Issuer == signerKey:
		return "the draft's signer names no identity Pacto can check: its proposer is asserted", nil
	}
	tm, err := declareRoot(trustedRoot)
	if err != nil {
		return "", err
	}
	got, _, err := signing.VerifyKeyless(bundle, tm)
	if err == nil {
		err = sameSigner(delivery.PublisherIdentity{Subject: a.Subject, Issuer: a.Issuer}, []delivery.PublisherIdentity{got})
	}
	if err != nil {
		return "", refusal.New(refusal.SignerUnverified, "--from-draft", "the draft is not signed by the asker it names").WithCause(err)
	}
	return "the draft is signed by " + a.Subject + " (" + a.Issuer + ")", nil
}

// acceptCommand is the pacto block command that plans opts again, with
// its --from and extra flags: the draft again for a run from a draft. With
// an --intent extra it is pacto block publish, bound to that plan.
func acceptCommand(opts AcceptOptions, extra string) string {
	cmd := "pacto block plan service/" + cmp.Or(opts.Dir, opts.Ref)
	if strings.HasPrefix(extra, "--intent") {
		cmd = "pacto block publish service/" + cmp.Or(opts.Dir, opts.Ref)
	}
	fields := opts.Fields
	switch {
	case opts.draftOf != "":
		cmd, fields = cmd+" --from-draft "+opts.draftOf, nil
	case opts.Break != "":
		cmd += " --break " + opts.Break
	case opts.Vulnerability != nil && opts.Vulnerability.Withdrawn:
		cmd += " --withdraw-vulnerability " + opts.Vulnerability.ID + " --reason " + strconv.Quote(opts.Vulnerability.Reason)
	case opts.Vulnerability != nil:
		v := opts.Vulnerability
		cmd += " --accept-vulnerability " + v.ID + " --until " + v.Until + " --reason " + strconv.Quote(v.Reason)
	case opts.Proposed:
		cmd += " --proposed"
	}
	for _, f := range fields {
		cmd += " --accept '" + f + "'"
	}
	if opts.From != "" {
		cmd += " --from " + opts.From
	}
	return strings.TrimSpace(cmd + " " + extra)
}

// acceptRepo is the accepting service's bundle repository: Ref, or the
// publish.bundle its checkout Dir declares.
func acceptRepo(opts AcceptOptions) (string, error) {
	if opts.Dir == "" {
		return contract.OCIRepository(opts.Ref), nil // a tag or digest names the repository's newest version too
	}
	b, err := loadLocalBundle(opts.Dir)
	if err != nil {
		return "", err
	}
	if b.Contract.Publish == nil || b.Contract.Publish.Bundle == "" {
		return "", refusal.New(refusal.NotPublished, "--dir", opts.Dir+" declares no publish.bundle, so no published version can be accepted for it").WithCLI("pacto ci --publish " + opts.Dir)
	}
	return publish.Repo(b.Contract.Publish.Bundle), nil
}

// newestPublished is repo's newest final version: its tag, manifest digest
// and bundle. A repository with none is NotPublished.
func newestPublished(ctx context.Context, reg publish.Registry, repo string, opts AcceptOptions) (string, string, *contract.Bundle, error) {
	t, d, b, _, err := newestFinal(ctx, reg, repo, opts, 0, nil)
	return t, d, b, err
}

// newestFinal is newestPublished of the newest final versions keep takes
// (nil takes any): keep says why it passes a version over, "" to take it.
// Past limit versions (0 for no limit) it stops; passed says why the newest
// was passed over, and with none taken err is nil and the tag "".
func newestFinal(ctx context.Context, reg publish.Registry, repo string, opts AcceptOptions, limit int,
	keep func(digest string, b *contract.Bundle) string) (tag, digest string, b *contract.Bundle, passed string, err error) {
	tags, err := reg.Tags(ctx, repo)
	if err != nil {
		return "", "", nil, "", fmt.Errorf("listing the versions in %s: %w", repo, err)
	}
	n := 0
	for _, t := range semver.Filter(tags) {
		if strings.Contains(t, "-") {
			continue // a candidate is never what an acceptance attaches to
		}
		if n++; limit > 0 && n > limit {
			break
		}
		head, err := reg.Head(ctx, repo+":"+t)
		if err != nil || head == nil {
			return "", "", nil, "", fmt.Errorf("reading %s:%s: %w", repo, t, cmp.Or(err, errdef.ErrNotFound))
		}
		b, err := reg.Pull(ctx, repo+"@"+head.Digest)
		if err != nil {
			return "", "", nil, "", fmt.Errorf("reading %s:%s: %w", repo, t, err)
		}
		why := ""
		if keep != nil {
			why = keep(head.Digest, b)
		}
		if why == "" {
			return t, head.Digest, b, passed, nil
		}
		if n == 1 {
			passed = t + " " + why
		}
	}
	if n == 0 {
		return "", "", nil, "", refusal.New(refusal.NotPublished, repo, repo+" holds no published version to attach an acceptance to").WithCLI("pacto ci --publish " + cmp.Or(opts.Dir, "."))
	}
	return "", "", nil, passed, nil
}

// acceptFields selects the fields a ranges acceptance accepts: every
// proposed range with --proposed, and each named field (a proposed range,
// with an optional =<value>, or a proposed ref).
func acceptFields(rec *contract.InferredRecord, opts AcceptOptions) ([]delivery.AcceptedRange, error) {
	proposals := map[string]contract.Inferred{}
	var ranges []string
	if rec != nil {
		for _, f := range rec.Fields {
			switch {
			case strings.HasSuffix(f.Field, ".compatibility") && f.Proposed != "":
				proposals[f.Field], ranges = f, append(ranges, f.Field)
			case strings.HasSuffix(f.Field, ".ref") && strings.HasPrefix(f.Source, contract.SourceIndex):
				proposals[f.Field] = f
			}
		}
	}
	chosen := map[string]delivery.AcceptedRange{}
	if opts.Proposed {
		for _, k := range ranges {
			f := proposals[k]
			chosen[k] = delivery.AcceptedRange{Field: k, Value: f.Proposed, Proposed: f.Proposed, Source: f.Source}
		}
	}
	for _, arg := range opts.Fields {
		a, err := acceptField(proposals, arg)
		if err != nil {
			return nil, err
		}
		chosen[a.Field] = a
	}
	if len(chosen) == 0 {
		return nil, refusal.New(refusal.AcceptNothingProposed, "--proposed", "the newest published version proposes no dependency range to accept").WithCLI("pacto ci --publish " + cmp.Or(opts.Dir, "."))
	}
	out := make([]delivery.AcceptedRange, 0, len(chosen))
	for _, k := range slices.Sorted(maps.Keys(chosen)) {
		out = append(out, chosen[k])
	}
	return out, nil
}

// acceptField is one --accept: key or key=value, a field the record proposes.
func acceptField(proposals map[string]contract.Inferred, arg string) (delivery.AcceptedRange, error) {
	key, value, hasValue := strings.Cut(arg, "=")
	f, ok := proposals[key]
	refuse := func(msg string) error {
		return refusal.New(refusal.FieldNotAcceptable, "--accept", msg).WithCLI("pacto block plan service --start workload:<service> --registry <registry>")
	}
	switch {
	case !ok:
		return delivery.AcceptedRange{}, refuse(key + " is no proposed dependency ref or range of the newest published version: declare other fields with pacto block plan service --start workload:<service>")
	case !hasValue && f.Proposed != "":
		return delivery.AcceptedRange{Field: key, Value: f.Proposed, Proposed: f.Proposed, Source: f.Source}, nil
	case !hasValue:
		return delivery.AcceptedRange{Field: key, Value: f.Value, Source: f.Source}, nil
	case f.Proposed == "":
		return delivery.AcceptedRange{}, refuse(key + " is accepted as proposed: drop =" + value)
	}
	if _, err := contract.ParseRange(value); err != nil || value == contract.CompatibilityUnknown {
		return delivery.AcceptedRange{}, refuse(value + " is not a semver range to accept for " + key)
	}
	return delivery.AcceptedRange{Field: key, Value: value, Proposed: f.Proposed, Source: f.Source}, nil
}

// acceptBreak reads the break opts.Break names (<provider>@<version>) from
// that provider version, published or in opts.From, and returns what the
// record names and the break's expiry ("" when none is recorded).
func acceptBreak(ctx context.Context, reg publish.Registry, repo string, c *contract.Contract, rec *contract.InferredRecord, opts *AcceptOptions) (*delivery.AcceptedBreak, string, error) {
	i := strings.LastIndex(opts.Break, "@")
	if i <= 0 || i == len(opts.Break)-1 {
		return nil, "", fmt.Errorf("--break takes <provider>@<version>, not %q", opts.Break)
	}
	name, version := opts.Break[:i], opts.Break[i+1:]
	notAnnounced := func(msg string) error {
		o := *opts
		o.From = ""
		return refusal.New(refusal.BreakNotAnnounced, "--break", msg).WithCLI(acceptCommand(o, "--from <checkout of "+name+" "+version+">"))
	}
	prepo := providerRepo(c, rec, name)
	pb, bundle, err := breakSource(ctx, reg, prepo, name, version, opts.From)
	if err != nil || pb == nil {
		return nil, "", cmp.Or(err, notAnnounced(name+" "+version+" is not published and no --from names its checkout or a pushed ref"))
	}
	if pb.Contract.Service.Name != name {
		return nil, "", notAnnounced("--from " + opts.From + " holds " + pb.Contract.Service.Name + ", not " + name)
	}
	for k, b := range pb.Contract.Breaks {
		if slices.Contains(b.Consumers, c.Service.Name) {
			prec, _ := contract.ReadInferredRecord(pb.FS) // an unreadable record proposes no expiry
			// A dependency by name resolves in the consumer's domain.
			provider := fleet.NewServiceKeyDomain(contract.OCIDomain(cmp.Or(prepo, repo)), name)
			return &delivery.AcceptedBreak{Provider: string(provider), Version: version,
				Announcement: delivery.BreakAnnouncement(b), Bundle: bundle}, cmp.Or(b.Expires, recordedExpiry(prec, k)), nil
		}
	}
	return nil, "", notAnnounced(name + " " + version + " announces no break for " + c.Service.Name)
}

// providerRepo is the bundle repository of c's dependency name: its ref,
// else the ref the record proposes for it; "" when neither names one.
func providerRepo(c *contract.Contract, rec *contract.InferredRecord, name string) string {
	for _, d := range c.Dependencies {
		if d.Name == name && d.Ref != "" && !d.External {
			return contract.OCIRepository(d.Ref)
		}
	}
	if rec != nil {
		for _, f := range rec.Fields {
			if f.Field == "dependencies["+name+"].ref" {
				return contract.OCIRepository(f.Value)
			}
		}
	}
	return ""
}

// breakSource reads the provider version: published in repo, else from
// from (a checkout or an oci:// ref). It returns the bundle and, when
// published, <repo>@<digest>; nil when neither holds it.
func breakSource(ctx context.Context, reg publish.Registry, repo, name, version, from string) (*contract.Bundle, string, error) {
	if repo != "" {
		head, err := reg.Head(ctx, repo+":"+version)
		if err != nil {
			return nil, "", fmt.Errorf("reading %s %s: %w", name, version, err)
		}
		if head != nil {
			b, err := reg.Pull(ctx, repo+"@"+head.Digest)
			return b, repo + "@" + head.Digest, err
		}
	}
	switch {
	case from == "":
		return nil, "", nil
	case strings.HasPrefix(from, "oci://"):
		b, err := reg.Pull(ctx, publish.Repo(from))
		return b, "", err
	}
	b, err := loadLocalBundle(from)
	return b, "", err
}

// recordedExpiry is the breaks[i].expires the record proposes, "" when none.
func recordedExpiry(rec *contract.InferredRecord, i int) string {
	if rec == nil {
		return ""
	}
	key := fmt.Sprintf("breaks[%d].expires", i)
	for _, f := range rec.Fields {
		if f.Field == key {
			return f.Value
		}
	}
	return ""
}

// sameBreakExpiry is the expiry of b for a record that accepts exactly b,
// "" for any other break.
func sameBreakExpiry(b *delivery.AcceptedBreak, expires string) func(delivery.AcceptedBreak) string {
	return func(got delivery.AcceptedBreak) string {
		if b != nil && got.Provider == b.Provider && got.Version == b.Version && got.Announcement == b.Announcement {
			return expires
		}
		return ""
	}
}

// wantsSame accepts a counted record of the same kind: the same break, or
// any ranges acceptance.
func wantsSame(b *delivery.AcceptedBreak) func(impact.Acceptance) bool {
	return func(a impact.Acceptance) bool {
		if b == nil || a.Break == nil {
			return b == nil && a.Break == nil
		}
		return *a.Break == impact.BreakRef{Provider: b.Provider, Version: b.Version, Announcement: b.Announcement}
	}
}

// writeRepo opens repo with open, else with the CLI's credentials.
func (s *Service) writeRepo(open func(string) (*remote.Repository, error), repo string) (*remote.Repository, error) {
	if open == nil {
		open = s.env().refusalRepo
	}
	return open(repo)
}

// acceptanceDraftPrefix starts every acceptance draft tag.
const acceptanceDraftPrefix = delivery.AcceptanceDraftTagPrefix

// writeAcceptance attaches the signed acceptance bundle to subject in repo:
// a native referrer the Referrers API lists, else a write-once tag. It
// returns where the record is (<repo>@sha256:<hex>). dgst is the subject's
// manifest digest.
// open is how the repository is opened, nil for the CLI's credentials.
func (s *Service) writeAcceptance(ctx context.Context, open func(string) (*remote.Repository, error), repo, dgst string, bundle []byte) (string, error) {
	r, err := s.writeRepo(open, repo)
	if err != nil {
		return "", err
	}
	subject, err := r.Resolve(ctx, dgst)
	if err != nil {
		return "", fmt.Errorf("reading %s@%s: %w", repo, dgst, err)
	}
	art := ocireferrer.Build(delivery.AcceptanceArtifactType, delivery.AcceptanceArtifactType, bundle, &subject, nil)
	caps, err := ocireferrer.Probes.Probe(ctx, r, subject.Digest.String(), false)
	switch {
	case err != nil:
		return "", fmt.Errorf("probing %s: %w", repo, err)
	case caps.Referrers == capabilities.ReferrersNative:
		if err = ocireferrer.Push(ctx, r, art); err == nil {
			err = ocireferrer.Confirm(ctx, r, subject, art.ManifestDesc)
		}
	default:
		err = ocireferrer.PushWriteOnce(ctx, r, art, delivery.AcceptanceTag(subject.Digest, art.ManifestDesc.Digest))
	}
	if err != nil {
		return "", fmt.Errorf("writing the acceptance to %s: %w", repo, err)
	}
	return repo + "@" + art.ManifestDesc.Digest.String(), nil
}

// readAcceptanceDraft reads the acceptance draft ref
// (<repo>:pacto-accept-draft-<n>), strictly decoded and unverified, and
// its signed bundle (nil when it is unsigned). A tag that is not there, or
// does not hold one acceptance draft within the acceptance bounds, is
// DraftNotFound.
func (s *Service) readAcceptanceDraft(ctx context.Context, ref string) (delivery.AcceptanceDraft, []byte, error) {
	repo := contract.OCIRepository(ref)
	tag := ref[strings.LastIndex(ref, ":")+1:]
	notFound := refusal.New(refusal.DraftNotFound, ref, "there is no acceptance draft "+ref)
	if !strings.HasPrefix(tag, acceptanceDraftPrefix) {
		return delivery.AcceptanceDraft{}, nil, notFound
	}
	r, err := s.env().refusalRepo(repo)
	if err != nil {
		return delivery.AcceptanceDraft{}, nil, err
	}
	desc, err := r.Resolve(ctx, tag)
	if errors.Is(err, errdef.ErrNotFound) {
		return delivery.AcceptanceDraft{}, nil, notFound
	}
	var raw []byte
	if err == nil && desc.Size <= maxAcceptanceManifest {
		raw, err = content.FetchAll(ctx, r, desc)
	}
	if err != nil {
		return delivery.AcceptanceDraft{}, nil, fmt.Errorf("reading %s: %w", ref, err)
	}
	var m ocispec.Manifest
	_ = json.Unmarshal(raw, &m) // a manifest that does not decode is no draft
	if m.ArtifactType != delivery.AcceptanceDraftArtifactType || len(m.Layers) != 1 || m.Layers[0].Size > delivery.MaxAcceptanceBytes {
		return delivery.AcceptanceDraft{}, nil, notFound
	}
	payload, err := content.FetchAll(ctx, r, m.Layers[0])
	if err != nil {
		return delivery.AcceptanceDraft{}, nil, fmt.Errorf("reading %s: %w", ref, err)
	}
	d, err := delivery.DecodeAcceptanceDraft(m.Layers[0].MediaType, payload)
	if err != nil {
		notFound.Message = ref + " holds no acceptance draft: " + err.Error()
		return delivery.AcceptanceDraft{}, nil, notFound
	}
	if m.Layers[0].MediaType != delivery.BundleMediaType {
		payload = nil
	}
	return d, payload, nil
}

// AcceptResult is what an accept edit did: the plan it carried out, who
// signed, and either the record it attached with how it is judged, or the
// draft it wrote and the command a person accepts it with.
type AcceptResult struct {
	Plan      *AcceptPlan `json:"plan,omitempty"`
	Executed  bool        `json:"executed"`
	Signer    SignerView  `json:"signer"`
	Record    string      `json:"record,omitempty"`
	State     string      `json:"state,omitempty"`
	Reason    string      `json:"reason,omitempty"`
	Draft     string      `json:"draft,omitempty"`
	AcceptCLI string      `json:"acceptCli,omitempty"`
}

// Accept plans opts and carries it out. Only a person's interactive Sigstore
// login signs the acceptance, checked to be signed by exactly that person
// before anything is written; every other signer (a key, an ambient token)
// writes the next pacto-accept-draft-<n> a person accepts. Both go to the
// accepting service's own bundle repository with the caller's credentials.
func (s *Service) Accept(ctx context.Context, opts AcceptOptions) (*AcceptResult, error) {
	p, err := s.AcceptPlan(ctx, opts)
	res := &AcceptResult{Plan: p}
	if err != nil {
		return res, err
	}
	sign := opts.Signing
	if sign.Policy == nil {
		sign.Policy = installationSigners(ctx, opts.Trust)
	}
	if opts.Draft != "" {
		// A draft is accepted by a person or not at all: refused before any
		// signer is built, and again below for a login that names no person.
		pc, err := plannedSigner(ctx, sign, opts.Agent)
		if err == nil && !pc.MayDeclare {
			err = personSigningUnavailable(pc, p.repo, opts.Draft)
		}
		if err != nil {
			return res, err
		}
	}
	c, err := s.declareSigner(ctx, sign, opts.Agent)
	if err != nil {
		return res, err
	}
	res.Signer = SignerView{Subject: c.Identity.Subject, Issuer: c.Identity.Issuer, Class: string(c.Class), Source: c.Source, Why: c.Why}
	r := p.record
	r.Intent = p.IntentDigest
	switch {
	case !c.MayDeclare && opts.Draft != "":
		return res, personSigningUnavailable(c, p.repo, opts.Draft)
	case !c.MayDeclare:
		return res, s.draftAcceptance(ctx, res, r, c, opts)
	}
	return res, s.signAcceptance(ctx, res, r, c, sign.Rules, opts.Write)
}

// personSigningUnavailable refuses accepting draft with c, a signer that
// names no person.
func personSigningUnavailable(c signerChoice, repo, draft string) error {
	return refusal.New(refusal.PersonSigningUnavailable, "--from-draft", "accepting a draft needs a person's signature: "+c.Why+
		"; run it without --sign-key and with no ambient OIDC token (SIGSTORE_ID_TOKEN), so you sign after a Sigstore login").WithCLI(acceptCommand(AcceptOptions{Ref: repo, draftOf: draft}, ""))
}

// installationSigners is the installation signer policy trust reads, nil
// when it reads none: then nobody is refused before signing.
func installationSigners(ctx context.Context, trust func(context.Context) (Installation, error)) *delivery.ClassPolicy {
	if trust == nil {
		return nil
	}
	in, err := trust(ctx)
	if err != nil || len(in.Signers) == 0 {
		return nil
	}
	return &delivery.ClassPolicy{Signers: in.Signers}
}

// AcceptDraftView is one pacto-accept-draft-<n> of the accepting service:
// the record it asks a person to sign, for whom and by whom, or why it
// cannot be read.
type AcceptDraftView struct {
	Ref        string                   `json:"ref"`
	State      string                   `json:"state"`
	Reason     string                   `json:"reason,omitempty"`
	Kind       string                   `json:"kind,omitempty"`
	Ranges     []delivery.AcceptedRange `json:"ranges,omitempty"`
	Break      *delivery.AcceptedBreak  `json:"break,omitempty"`
	OnBehalfOf string                   `json:"onBehalfOf,omitempty"`
	Asker      contract.InferredSigner  `json:"asker"`
	// Signed says the draft carries a signature; it is verified when a
	// person accepts the draft.
	Signed bool `json:"signed"`
	// Intent is the intent digest the draft's record was planned with.
	Intent string `json:"intent,omitempty"`
}

// acceptDrafts lists repo's acceptance drafts, newest first and at most
// MaxListedDrafts, each read; a draft that cannot be read is listed with
// why, and a listing that fails is a note, never "no drafts".
func (s *Service) acceptDrafts(ctx context.Context, repo string, notes []string) ([]AcceptDraftView, int, []string) {
	r, err := s.env().refusalRepo(repo)
	var tags []string
	if err == nil {
		tags, err = ocireferrer.Tags(ctx, r, acceptanceDraftPrefix)
	}
	if err != nil {
		return nil, 0, append(notes, "the acceptance drafts of "+repo+" could not be listed: "+err.Error())
	}
	var ns []int
	for _, t := range tags {
		if n, ok := publish.DraftNumber(t, acceptanceDraftPrefix); ok {
			ns = append(ns, n)
		}
	}
	slices.SortFunc(ns, func(a, b int) int { return cmp.Compare(b, a) })
	var out []AcceptDraftView
	for _, n := range ns[:min(len(ns), MaxListedDrafts)] {
		ref := repo + ":" + acceptanceDraftPrefix + strconv.Itoa(n)
		d, bundle, err := s.readAcceptanceDraft(ctx, ref)
		if err != nil {
			out = append(out, AcceptDraftView{Ref: ref, State: draftUnreadable, Reason: err.Error()})
			continue
		}
		out = append(out, AcceptDraftView{Ref: ref, State: "draft", Kind: d.Record.Kind, Ranges: d.Record.Ranges, Break: d.Record.Break,
			OnBehalfOf: d.OnBehalfOf, Asker: d.Asker, Signed: bundle != nil, Intent: d.Record.Intent})
	}
	return out, len(ns), notes
}

// revisionAcceptances reads and judges every acceptance record attached to
// repo@digest, a bundle of c, for the revision page: ranges and breaks, with
// why they could not all be read.
// ponytail: an attested owner is not read here (prov.Check would check this
// same bundle again) and a break's expiry is not looked up from the
// provider, so such records read routed or expired; impact judges them in
// full.
func (s *Service) revisionAcceptances(prov *ProvenanceChecker) func(ctx context.Context, repo, dgst string, c *contract.Contract) *fleet.RevisionAcceptances {
	return func(ctx context.Context, repo, dgst string, c *contract.Contract) *fleet.RevisionAcceptances {
		out := &fleet.RevisionAcceptances{Ranges: []fleet.RevisionAcceptance{}, Breaks: []fleet.RevisionAcceptance{}}
		st := s.ownerRuled(newAcceptanceStore(ctx, s.env(), prov.Trust), nil)
		judged, notes, err := st.readAcceptances(ctx, acceptanceQuery{Subject: repo + "@" + dgst, Repo: repo,
			Service: string(fleet.NewServiceKeyDomain(contract.OCIDomain(repo), c.Service.Name)), Version: c.Service.Version,
			Owner: delivery.DeclaredOwner(c, nil), Contract: c, Wants: func(impact.Acceptance) bool { return false }})
		switch {
		case err != nil:
			out.Unavailable = capReason("The acceptance records could not be read: " + err.Error())
			return out
		case slices.ContainsFunc(notes, func(n string) bool { return strings.HasPrefix(n, AcceptancesTruncated) }):
			out.Unavailable = fmt.Sprintf("More than %d acceptance records are attached: only the first were read.", delivery.MaxAcceptances)
		}
		for _, j := range judged {
			a := j.ForImpact()
			v := fleet.RevisionAcceptance{Record: a.Record, State: a.State, Reason: capReason(a.Reason), Signer: a.By, Fields: a.Fields}
			if !a.SignedAt.IsZero() {
				v.SignedAt = &a.SignedAt
			}
			if a.Break == nil {
				out.Ranges = append(out.Ranges, v)
				continue
			}
			v.Provider, v.Version = fleet.ServiceKey(a.Break.Provider), a.Break.Version
			out.Breaks = append(out.Breaks, v)
		}
		return out
	}
}
