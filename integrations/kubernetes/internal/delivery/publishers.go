/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sigstore/sigstore-go/pkg/root"
	"oras.land/oras-go/v2/registry/remote"
	"sigs.k8s.io/controller-runtime/pkg/client"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Bounds of the watch's memos: how long a signature read and a failed root
// fetch are kept, how long a fetched root is used before it is fetched
// again (Sigstore rotates and adds keys through TUF) and how many digests'
// signers are kept.
const (
	signerRetry   = 5 * time.Minute
	rootRetry     = time.Minute
	rootRefresh   = time.Hour
	maxSignerMemo = 512
)

// Publishers is the promoter's registry watch (candidates.registry): it reads
// the newest version tags of a repository and judges who signed each digest
// against the installation's publisher rule. A contract never decides: the
// watch reads no contract.
type Publishers struct {
	// Marks are raised with every offering revision a gate judges accepted
	// through Offerings (OfferingRevision.Marks): the promoter's accepted
	// marks, which EnvironmentReconciler.Marks keeps. Nil keeps none.
	Marks *fleet.AcceptedMarks
	// Reg returns a registry client that reaches insecureHosts over plain HTTP.
	Reg func(insecureHosts ...string) publish.Registry
	// Root fetches the Sigstore trusted root signatures must chain to. A
	// fetched root is fetched again after rootRefresh, and kept when that
	// fails; a failure is fetched again after a minute.
	Root func() (root.TrustedMaterial, error)
	// Rule is the installation's publisher rule when HasRule; NoRule says
	// why there is none, and then only a person's pin accepts a signer.
	Rule    delivery.PublisherRule
	HasRule bool
	NoRule  string
	// Policy is the signed delivery policy's tag reference
	// (delivery.publishers.policy); empty: the rule above decides. A
	// verified policy replaces it; one never verified gives no rule.
	Policy string
	// PolicyVerify checks a policy bundle against the policy keys of
	// delivery.publishers.policySigners.
	PolicyVerify func(bundle []byte) error
	// Pins reads the pins of a service that the Stages of namespace ns use;
	// nil reads none.
	Pins func(ctx context.Context, ns string, svc delivery.ServiceRef) (deliveryrecord.PinListing, error)
	// CannotPin says why a new signer cannot be confirmed (no recorder, or
	// no key to verify the pins it writes), so no trust operation is
	// raised; empty when one can.
	CannotPin string
	// Resync is how long one listing of a repository is reused.
	Resync time.Duration
	Now    func() time.Time
	// OwnerPolicy is the installation's owner policy (the chart's declare
	// block), nil when none is mounted: who may accept a vulnerability
	// exception for a service, as the clients judge it.
	OwnerPolicy *delivery.OwnerPolicy
	// Identities is the identity policy the chart mounts
	// (delivery.identities): a person's declaration of an offering is
	// accepted only when its signers (and humanGroups) cover its verified
	// signer for the offering's service, as an approval is judged
	// (delivery.DeclarationSigners). No signers covers nobody.
	Identities delivery.ClassPolicy
	// IdentitiesFile and OwnerPolicyFile, when set, are the mounted files
	// Identities and OwnerPolicy were read from at start, read again on
	// every offering check (the kubelet updates a projected ConfigMap), so
	// a signer or team member removed out of band is no longer accepted
	// without a restart; a file that no longer reads covers nobody.
	IdentitiesFile, OwnerPolicyFile string

	mu       sync.Mutex
	policies map[string]delivery.PublisherPolicy // verified in this process, by digest
	// placement is the newest placement policy verified in this process.
	placement *delivery.PlacementPolicy
	tm        root.TrustedMaterial
	rootErr   error
	rootNext  time.Time
	listings  map[string]listing
	signers   map[string]signersRead
}

// listing is one read of a repository's newest version tags.
type listing struct {
	at   time.Time
	tags []watchedTag
	err  error
}

// watchedTag is one version tag, the digest it names and the source
// repository its artifact names (org.opencontainers.image.source).
type watchedTag struct {
	version, digest, source string
	err                     error
}

// signersRead is who signed one digest at one repository: a read, verified
// or failed, is read again after signerRetry, so a signature withdrawn at the
// registry stops counting then, and a digest
// with no signature yet (publish.ErrNoSignature) on the next pass, so a
// signature a release attaches after the watch first saw its tag is accepted
// then rather than signerRetry later.
type signersRead struct {
	at      time.Time
	signers []delivery.PublisherIdentity
	facts   []signing.SourceFacts
	err     error
}

// root is the trusted root, fetched again after rootRefresh: a refresh that
// fails keeps the last good root and is tried again after rootRetry, as is a
// first fetch that fails.
func (p *Publishers) root() (root.TrustedMaterial, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.Now()
	if now.Before(p.rootNext) {
		return p.tm, p.rootErr
	}
	tm, err := p.Root()
	switch {
	case err == nil:
		p.tm, p.rootErr, p.rootNext = tm, nil, now.Add(rootRefresh)
	case p.tm != nil:
		p.rootNext = now.Add(rootRetry) // the last good root stays
	default:
		p.rootErr, p.rootNext = err, now.Add(rootRetry)
	}
	return p.tm, p.rootErr
}

// list reads repo's newest MaxWatchedTags version tags, reusing a read
// younger than Resync.
func (p *Publishers) list(ctx context.Context, reg publish.Registry, repo string) ([]watchedTag, error) {
	now := p.Now()
	p.mu.Lock()
	l, ok := p.listings[repo]
	p.mu.Unlock()
	if ok && now.Sub(l.at) < cmp.Or(p.Resync, DefaultResync) {
		return l.tags, l.err
	}
	l = listing{at: now}
	tags, err := reg.Tags(ctx, repo)
	if l.err = err; err == nil {
		l.tags = heads(ctx, reg, repo, semver.Filter(tags))
	}
	p.mu.Lock()
	if p.listings == nil {
		p.listings = map[string]listing{}
	}
	p.listings[repo] = l
	p.mu.Unlock()
	return l.tags, l.err
}

// heads reads the digest and source of the newest MaxWatchedTags of
// versions (newest first). A tag that no longer exists is left out.
func heads(ctx context.Context, reg publish.Registry, repo string, versions []string) []watchedTag {
	var out []watchedTag
	for _, v := range versions[:min(len(versions), delivery.MaxWatchedTags)] {
		h, err := reg.Head(ctx, repo+":"+v)
		switch {
		case err != nil:
			out = append(out, watchedTag{version: v, err: err})
		case h != nil:
			out = append(out, watchedTag{version: v, digest: h.Digest, source: h.Annotations[publish.AnnotationSource]})
		}
	}
	return out
}

// signersOf reads who signed repo@digest and what each one's certificate
// attests, memoised per repo@digest (signersRead): the referrers are the
// repository's, so a digest read at one repository says nothing at another.
func (p *Publishers) signersOf(ctx context.Context, reg publish.Registry, tm root.TrustedMaterial, repo, digest string) ([]delivery.PublisherIdentity, []signing.SourceFacts, error) {
	now := p.Now()
	p.mu.Lock()
	key := repo + "@" + digest
	s, ok := p.signers[key]
	p.mu.Unlock()
	// ponytail: an unsigned tag costs one referrers read per pass, up to
	// MaxWatchedTags; back it off like a failed read if a registry rate-limits.
	if ok && !errors.Is(s.err, publish.ErrNoSignature) && now.Sub(s.at) < signerRetry {
		return s.signers, s.facts, s.err
	}
	signers, facts, err := publish.SignersAndFactsOf(ctx, reg, tm, len(tm.RekorLogs()) > 0, repo, digest)
	p.mu.Lock()
	if p.signers == nil || len(p.signers) >= maxSignerMemo {
		// ponytail: dropping the whole memo at its bound re-reads up to 512
		// digests once; an LRU if a promoter watches that many.
		p.signers = map[string]signersRead{}
	}
	p.signers[key] = signersRead{at: now, signers: signers, facts: facts, err: err}
	p.mu.Unlock()
	return signers, facts, err
}

// watch judges the newest version tags of repo for svc, newest first. The
// signature read is memoised per digest; the judgement and the signers'
// classes run on every pass, with this service, rule and policy, so two
// services never share a verdict and a new policy reclassifies at once.
func (p *Publishers) watch(ctx context.Context, reg publish.Registry, tm root.TrustedMaterial, svc delivery.ServiceRef, repo string, b basis) ([]delivery.PublisherVerdict, error) {
	tags, err := p.list(ctx, reg, repo)
	if err != nil {
		return nil, err
	}
	out := make([]delivery.PublisherVerdict, 0, len(tags))
	for _, t := range tags {
		var v delivery.PublisherVerdict
		if t.err != nil {
			v = publish.JudgeRead(t.digest, nil, t.err, svc, t.source, b.rules, b.source, b.pins, nil)
		} else {
			signers, _, err := p.signersOf(ctx, reg, tm, repo, t.digest)
			signers = slices.Clone(signers) // the memo's, classified on every pass like the verdict
			for i := range signers {
				signers[i] = delivery.Classified(signers[i], b.classes)
			}
			v = publish.JudgeRead(t.digest, signers, err, svc, t.source, b.rules, b.source, b.pins, nil)
		}
		v.Version = t.version
		out = append(out, b.unknownIfDegraded(v))
	}
	return out, nil
}

// unknownIfDegraded is v, or unknown when the basis could not be read in
// full and v is a refusal or a new signer: the pin or policy rule that would
// accept the signer may be the one not read, and unknown never asks a person
// nor drops a published digest.
func (b basis) unknownIfDegraded(v delivery.PublisherVerdict) delivery.PublisherVerdict {
	if b.degraded == "" || (v.Verdict != delivery.VerdictNewSigner && v.Verdict != delivery.VerdictRefused) {
		return v
	}
	v.Verdict, v.Source, v.Reason = delivery.VerdictUnknown, delivery.PublisherSourceNone, v.Reason+"; not decided, because "+b.degraded
	return v
}

// rejudge is what a watch that could not read the registry or the trusted
// root says about the verdicts it judged before: each accepted one judged
// again under the current basis (b), so a narrowed policy or a newer pin
// stops accepting a signer it no longer covers at once, reached at. The rest
// stay.
func rejudge(svc delivery.ServiceRef, old *delivery.PublisherStatus, b basis, at string) []delivery.PublisherVerdict {
	if old == nil {
		return []delivery.PublisherVerdict{}
	}
	out := slices.Clone(old.Verdicts)
	for i, v := range out {
		if v.Verdict != delivery.VerdictAccepted || v.Identity == nil {
			continue
		}
		// It was accepted, so its source matched: only the rules and pins decide again.
		n := b.unknownIfDegraded(delivery.JudgePublisher(svc, *v.Identity, "", b.rules, b.source, b.pins, nil))
		if n.Verdict != delivery.VerdictAccepted {
			n.Digest, n.Version, n.At = v.Digest, v.Version, at
			out[i] = n
		}
	}
	return out
}

// registryReady runs the registry watch of a Stage with candidates.registry
// and returns its Ready condition. Accepted digests join status.published, a
// judged digest no longer accepted leaves it, and every verdict lands in
// status.publisher, in one status write. Unknown never publishes: a watch
// that cannot judge leaves status.published as it is.
func (r *StageReconciler) registryReady(ctx context.Context, stage *dv1.Stage) (delivery.Condition, error) {
	p := r.Publishers
	if p == nil {
		return notReady(delivery.ReadyReasonPublisherUnverifiable, "the promoter has no publisher check configured (delivery.publishers), so the Stage never promotes"), nil
	}
	repo, insecure, err := r.watchedRepo(ctx, stage)
	switch {
	case readyNamesIt(err):
		return notReady(delivery.ReadyReasonRegistryUnreadable, "the applier the registry watch reads its repository from cannot be read: "+err.Error()), nil
	case err != nil:
		return delivery.Condition{}, err
	}
	reg := p.Reg(insecure...)
	svc := stage.Spec.Service
	b := p.basisFor(ctx, reg, stage.Namespace, svc, stage.Status.Publisher)
	tm, err := p.root()
	if err != nil {
		why := "Sigstore's trusted root could not be fetched (" + err.Error() + "), so no version of " + repo + " is judged"
		return notReady(delivery.ReadyReasonPublisherUnverifiable, why), r.writePublisher(ctx, stage, b, rejudge(svc, stage.Status.Publisher, b, r.Now().UTC().Format(time.RFC3339)), why)
	}
	verdicts, err := p.watch(ctx, reg, tm, svc, repo, b)
	verdicts = stageVerdicts(verdicts, stage.Spec.Environment)
	if err != nil {
		why := "the registry " + repo + " cannot be listed (" + err.Error() + "), so no version is published until it can"
		return notReady(delivery.ReadyReasonRegistryUnreadable, why), r.writePublisher(ctx, stage, b, rejudge(svc, stage.Status.Publisher, b, r.Now().UTC().Format(time.RFC3339)), why)
	}
	ask := trust{}
	if b.degraded == "" { // nobody is asked about a signer the unread pin or policy may cover
		if ask, err = r.trustAsk(ctx, stage, verdicts, b); err != nil {
			return delivery.Condition{}, err
		}
	}
	msg := strings.Join(slices.DeleteFunc(append(b.msgs, ask.why), func(m string) bool { return m == "" }), "; ")
	want := delivery.Condition{Type: conditionReady, Status: statusTrue, Reason: conditionReady, Message: "the Stage can promote published versions"}
	switch {
	case b.degradedPolicy:
		want = notReady(delivery.ReadyReasonPublisherUnverifiable, msg)
	case b.degraded != "":
		want = notReady(delivery.ReadyReasonRegistryUnreadable, msg)
	}
	if err := r.writePublisher(ctx, stage, b, verdicts, msg); err != nil {
		return want, err
	}
	if ask.spec == nil {
		return want, nil
	}
	return want, r.raiseNamed(ctx, stage, ask.name, *ask.spec)
}

// stageVerdicts is verdicts without the revisions a preview published that
// may not run in env (block.PreviewEligible): a Stage judges, publishes and
// offers a preview's revision only in the preview's own environment.
// ponytail: previews still take places in the MaxWatchedTags window; one
// sorts below the release it previews, so only releases older than it,
// already judged, can fall out.
func stageVerdicts(verdicts []delivery.PublisherVerdict, env string) []delivery.PublisherVerdict {
	return slices.DeleteFunc(verdicts, func(v delivery.PublisherVerdict) bool { return !block.PreviewEligible(v.Version, env) })
}

// watchedRepo is the repository the Stage's registry watch reads: the one it
// names, or its applier's, reached over plain HTTP when the applier says so.
func (r *StageReconciler) watchedRepo(ctx context.Context, stage *dv1.Stage) (string, []string, error) {
	if repo := stage.Spec.Candidates.Registry.Repository; repo != "" {
		return repo, nil, nil
	}
	a, err := r.Cluster.applier(ctx, stage.Namespace, stage.Spec.ApplyRef)
	if err != nil {
		return "", nil, err
	}
	src, hosts := a.src(), []string(nil)
	if src.insecure {
		hosts = []string{src.host()}
	}
	return src.repo, hosts, nil
}

// writePublisher writes what the watch judged, verdicts, and msg. It writes
// only on a change, or once per resync to move checkedAt.
func (r *StageReconciler) writePublisher(ctx context.Context, stage *dv1.Stage, b basis, verdicts []delivery.PublisherVerdict, msg string) error {
	now, old := r.Now(), stage.Status.Publisher
	next := publisherStatus(b, old, verdicts, msg)
	published := applyVerdicts(stage.Status.Published, verdicts)
	if old != nil && samePublisher(*old, next) && slices.Equal(published, stage.Status.Published) &&
		now.Sub(parseOr(old.CheckedAt)) < cmp.Or(r.Resync, DefaultResync) {
		return nil
	}
	next.CheckedAt = now.UTC().Format(time.RFC3339)
	return r.updateStatus(ctx, stage, func(s *dv1.Stage) {
		s.Status.Published = applyVerdicts(s.Status.Published, verdicts)
		s.Status.Publisher = &next
	})
}

// publisherStatus is the next status.publisher: what the watch judged
// against (b), msg and the verdicts, each keeping the time it was first
// reached while it holds. nil verdicts keep the last ones. The policy and
// pin high-water marks only move forward: b leaves them empty when it read
// nothing newer. PolicyDigest is a mark, so Source says whether the policy
// is in force.
func publisherStatus(b basis, old *delivery.PublisherStatus, verdicts []delivery.PublisherVerdict, msg string) delivery.PublisherStatus {
	if old == nil {
		old = &delivery.PublisherStatus{}
	}
	next := delivery.PublisherStatus{Source: b.source, Rule: b.rule, PolicyRef: b.policyRef, Pins: len(b.pins), Message: msg,
		PolicyDigest: cmp.Or(b.policyDigest, old.PolicyDigest), PolicyAt: cmp.Or(b.policyAt, old.PolicyAt),
		PinDigest: cmp.Or(b.pinDigest, old.PinDigest), PinAt: cmp.Or(b.pinAt, old.PinAt)}
	if verdicts == nil {
		next.Verdicts = old.Verdicts
		return next
	}
	next.Verdicts = make([]delivery.PublisherVerdict, 0, len(verdicts))
	for _, v := range verdicts[:min(len(verdicts), delivery.MaxPublisherVerdicts)] {
		if i := slices.IndexFunc(old.Verdicts, func(o delivery.PublisherVerdict) bool { return sameVerdict(o, v) }); i >= 0 {
			v.At = old.Verdicts[i].At
		}
		next.Verdicts = append(next.Verdicts, v)
	}
	return next
}

// sameVerdict reports whether two verdicts say the same thing about the same
// tag, whenever each was reached.
func sameVerdict(a, b delivery.PublisherVerdict) bool {
	a.At, b.At = "", ""
	return reflect.DeepEqual(a, b)
}

// samePublisher reports whether two publisher statuses differ only in
// checkedAt.
func samePublisher(a, b delivery.PublisherStatus) bool {
	a.CheckedAt, b.CheckedAt = "", ""
	return reflect.DeepEqual(a, b)
}

// applyVerdicts adds every accepted digest to published (oldest tag first)
// and drops a digest judged decisively no longer accepted. An unknown verdict
// (a read that failed, or a basis read only in part) changes nothing, and a
// digest outside the window stays.
// ponytail: the window (MaxWatchedTags) bounds the registry reads; re-judging
// all of status.published is the upgrade path.
func applyVerdicts(published []string, verdicts []delivery.PublisherVerdict) []string {
	out := slices.Clone(published)
	for _, v := range slices.Backward(verdicts) {
		switch {
		case v.Digest == "", v.Verdict == delivery.VerdictUnknown:
		case v.Verdict == delivery.VerdictAccepted:
			if !slices.Contains(out, v.Digest) {
				out = delivery.AddDigest(out, v.Digest, delivery.MaxPublished)
			}
		default: // two tags of one digest get one verdict: it is judged per digest
			out = delivery.RemoveDigest(out, v.Digest)
		}
	}
	return out
}

// newestAccepted is the digest of the newest verdict the watch accepted, ""
// when none.
func newestAccepted(p *delivery.PublisherStatus) string {
	if p == nil {
		return ""
	}
	if i := slices.IndexFunc(p.Verdicts, func(v delivery.PublisherVerdict) bool { return v.Verdict == delivery.VerdictAccepted }); i >= 0 {
		return p.Verdicts[i].Digest
	}
	return ""
}

// basis is what a Stage's watch judges against on one pass: the rules and
// what they are (rule, policy or none), the policy's signer classes, the service's pins and the policy
// and pin high-water marks they moved to, and what could not be read.
type basis struct {
	rules                  []delivery.PublisherRule
	classes                []delivery.SignerClassRule
	source                 string
	rule                   *delivery.PublisherRule
	policyRef              string
	policyDigest, policyAt string
	pins                   []delivery.IdentityPin
	pinDigest, pinAt       string
	msgs                   []string
	// degraded says why the pins or the policy could not be read in full
	// (degradedPolicy: the policy); empty when they were.
	degraded       string
	degradedPolicy bool
}

// basisFor reads what svc's watch in namespace ns judges against: the
// verified policy when one is configured (its rules replace the derived rule,
// and one never verified gives no rule), else the derived rule, and the pin
// ns uses. old is the Stage's status.publisher, which holds the high-water
// marks.
func (p *Publishers) basisFor(ctx context.Context, reg publish.Registry, ns string, svc delivery.ServiceRef, old *delivery.PublisherStatus) basis {
	if old == nil {
		old = &delivery.PublisherStatus{}
	}
	b := basis{source: delivery.PublisherSourceNone}
	switch {
	case p.Policy != "":
		b.policyRef = p.Policy
		pol, digest, why, unread := p.policy(ctx, reg, old)
		if pol != nil {
			b.rules, b.classes, b.source, b.policyDigest, b.policyAt = pol.Publishers, pol.Signers, delivery.PublisherSourcePolicy, digest, pol.At
		}
		if unread {
			b.degraded, b.degradedPolicy = why, true
		}
		b.msgs = append(b.msgs, why)
	case p.HasRule:
		rule := p.Rule
		b.rules, b.source, b.rule = []delivery.PublisherRule{rule}, delivery.PublisherSourceRule, &rule
	default:
		b.msgs = append(b.msgs, p.NoRule)
	}
	pr := p.pinsFor(ctx, ns, svc, old)
	b.pins, b.pinDigest, b.pinAt = pr.pins, pr.digest, pr.at
	b.msgs = append(b.msgs, pr.why)
	if pr.degraded && b.degraded == "" {
		b.degraded = pr.why
	}
	return b
}

// policy is the delivery policy in force: the one its tag names, verified,
// unless that cannot be read or verified or was signed before the policy the
// Stage already used (policyAt), and then that last one, verified again. nil
// when neither verifies; why says what happened, and unread that a registry
// read failed on the way, so which policy is in force is not known.
func (p *Publishers) policy(ctx context.Context, reg publish.Registry, old *delivery.PublisherStatus) (pol *delivery.PublisherPolicy, digest, why string, unread bool) {
	keep := func(why string, unread bool) (*delivery.PublisherPolicy, string, string, bool) {
		if old.PolicyDigest != "" {
			last, err := p.verifiedPolicy(ctx, reg, old.PolicyDigest)
			if err == nil {
				return &last, old.PolicyDigest, why + "; the policy " + old.PolicyDigest + " stays", false
			}
			unread = errors.Is(err, errPolicyRead)
		}
		return nil, "", why + ", so only pinned signers are accepted", unread
	}
	h, err := reg.Head(ctx, p.Policy)
	switch {
	case err != nil:
		return keep("the delivery policy "+p.Policy+" could not be read ("+err.Error()+")", true)
	case h == nil:
		return keep("the delivery policy "+p.Policy+" could not be read (it does not exist)", false)
	}
	got, err := p.verifiedPolicy(ctx, reg, h.Digest)
	switch {
	case err != nil:
		return keep("the delivery policy "+p.Policy+" could not be verified ("+err.Error()+")", errors.Is(err, errPolicyRead))
	case h.Digest != old.PolicyDigest && parseOr(got.At).Before(parseOr(old.PolicyAt)):
		return keep(fmt.Sprintf("the delivery policy %s now names %s signed at %s, older than %s", p.Policy, h.Digest, got.At, old.PolicyAt), false)
	}
	return &got, h.Digest, "", false
}

// VerifiedPolicy is the delivery policy its tag names, verified against
// PolicyVerify, for a reader that keeps no high-water mark (the manager's
// owner check); nil and why when it cannot be read or verified.
func (p *Publishers) VerifiedPolicy(ctx context.Context) (*delivery.PublisherPolicy, string) {
	pol, _, why, _ := p.policy(ctx, p.Reg(), &delivery.PublisherStatus{})
	return pol, why
}

// NewestAccepted is the verdict on the newest version of svc in its bundle
// repository repo that the watch accepts, judged as a Stage's registry
// watch judges it (the rule or verified policy, and svc's pins in every
// namespace); nil and why when none is accepted, and an error when the watch
// cannot judge, so a read that failed never reads as an untrusted publisher.
func (p *Publishers) NewestAccepted(ctx context.Context, svc delivery.ServiceRef, repo string) (*delivery.PublisherVerdict, string, error) {
	reg := p.Reg()
	b := p.basisFor(ctx, reg, "", svc, nil)
	tm, err := p.root()
	if err != nil {
		return nil, "", fmt.Errorf("the Sigstore trusted root could not be fetched (%w)", err)
	}
	verdicts, err := p.watch(ctx, reg, tm, svc, repo, b)
	if err != nil {
		return nil, "", fmt.Errorf("the registry %s cannot be listed (%w)", repo, err)
	}
	for _, v := range verdicts {
		if v.Verdict == delivery.VerdictAccepted {
			return &v, "", nil
		}
	}
	return nil, "no version of " + repo + " has a signer the publisher rule, policy or a pin accepts", nil
}

// AcceptedVersion is the deploy artifact of version in repo when the watch
// accepts its signer, judged as NewestAccepted judges a version: the switch
// of a declared application changes its source, never its version. Nil and
// why when the version is not among the newest tags the watch reads or its
// signer is not accepted; an error when the watch cannot judge.
// ponytail: only the delivery.MaxWatchedTags newest tags are read; an older
// version reads no signed bundle until it is published again.
func (p *Publishers) AcceptedVersion(ctx context.Context, svc delivery.ServiceRef, repo, version string) (*delivery.AdoptionCandidate, string, error) {
	reg := p.Reg()
	b := p.basisFor(ctx, reg, "", svc, nil)
	tm, err := p.root()
	if err != nil {
		return nil, "", fmt.Errorf("the Sigstore trusted root could not be fetched (%w)", err)
	}
	verdicts, err := p.watch(ctx, reg, tm, svc, repo, b)
	if err != nil {
		return nil, "", fmt.Errorf("the registry %s cannot be listed (%w)", repo, err)
	}
	return acceptedVersion(verdicts, repo, version)
}

// acceptedVersion is the candidate verdicts give version of repo.
func acceptedVersion(verdicts []delivery.PublisherVerdict, repo, version string) (*delivery.AdoptionCandidate, string, error) {
	i := slices.IndexFunc(verdicts, func(v delivery.PublisherVerdict) bool { return v.Version == version })
	switch {
	case i < 0:
		return nil, "version " + version + " is not among the newest tags of " + repo, nil
	case verdicts[i].Verdict != delivery.VerdictAccepted:
		return nil, "version " + version + " of " + repo + ": " + verdicts[i].Reason, nil
	}
	c := &delivery.AdoptionCandidate{URL: repo, Digest: verdicts[i].Digest, Version: version, Signed: true}
	if id := verdicts[i].Identity; id != nil {
		c.Publisher = id.Subject
	}
	return c, "", nil
}

// VerifiedPlacement is the signed placement policy at the tag placement of
// the delivery policy's repository, verified against PolicyVerify: the newest
// by its signed at this process verified, so an older policy pushed over it
// is ignored. nil with no why when no delivery policy is configured or none
// sits at the tag; nil and why when it cannot be verified; the last one
// verified (nil when none was) and why when it cannot be read.
func (p *Publishers) VerifiedPlacement(ctx context.Context) (*delivery.PlacementPolicy, string) {
	if p.Policy == "" {
		return nil, ""
	}
	repo := policyRepo(p.Policy)
	ref := repo + ":" + delivery.PlacementPolicyTag
	reg := p.Reg()
	unread := func(err error) (*delivery.PlacementPolicy, string) {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.placement, "the placement policy " + ref + " could not be read (" + err.Error() + ")"
	}
	h, err := reg.Head(ctx, ref)
	switch {
	case err != nil:
		return unread(err)
	case h == nil:
		return nil, ""
	}
	bundle, _, err := reg.Layer(ctx, repo, h.Digest)
	if err != nil {
		return unread(err)
	}
	pol, err := delivery.OpenPlacementPolicy(bundle, p.PolicyVerify)
	if err != nil {
		return nil, "the placement policy " + ref + " could not be verified (" + err.Error() + ")"
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if last := p.placement; last != nil && parseOr(pol.At).Before(parseOr(last.At)) {
		return last, fmt.Sprintf("the placement policy %s now names one signed at %s, older than %s, which stays", ref, pol.At, last.At)
	}
	p.placement = &pol
	return &pol, ""
}

// errPolicyRead marks a policy that could not be read, as opposed to one
// that was read and does not verify.
var errPolicyRead = errors.New("the policy could not be read")

// verifiedPolicy reads and verifies the policy at digest, once per process:
// a digest a status names is verified again after a restart.
func (p *Publishers) verifiedPolicy(ctx context.Context, reg publish.Registry, digest string) (delivery.PublisherPolicy, error) {
	p.mu.Lock()
	pol, ok := p.policies[digest]
	p.mu.Unlock()
	if ok {
		return pol, nil
	}
	bundle, _, err := reg.Layer(ctx, policyRepo(p.Policy), digest)
	if err != nil {
		return delivery.PublisherPolicy{}, fmt.Errorf("%w: %w", errPolicyRead, err)
	}
	if pol, err = delivery.OpenPolicy(bundle, p.PolicyVerify); err != nil {
		return delivery.PublisherPolicy{}, err
	}
	p.mu.Lock()
	if p.policies == nil {
		p.policies = map[string]delivery.PublisherPolicy{}
	}
	p.policies[digest] = pol
	p.mu.Unlock()
	return pol, nil
}

// policyRepo is the repository of a policy reference, repo:tag or
// repo@digest.
func policyRepo(ref string) string {
	repo, _, _ := contract.SplitOCIRef(ref)
	return repo
}

// pinRead is the pin a watch uses, the high-water mark it moves to and what
// could not be read: degraded when the pins could not be read in full, so
// a signer no pin read covers is unknown.
type pinRead struct {
	pins       []delivery.IdentityPin
	digest, at string
	why        string
	degraded   bool
}

// pinsFor reads the pin the Stages of namespace ns use for svc: the newest
// one, so confirming a changed signer stops trusting the one it replaced.
// When the newest readable pin is older than the Stage's mark (pinAt), the
// newer one was deleted: no pin is used, so deleting a pin never brings an
// older signer back. A listing that read only part of the pins, or a pin
// whose approval record could not be read, never trips that guard: it is a
// partial read.
func (p *Publishers) pinsFor(ctx context.Context, ns string, svc delivery.ServiceRef, old *delivery.PublisherStatus) pinRead {
	if p.Pins == nil {
		return pinRead{}
	}
	l, err := p.Pins(ctx, ns, svc)
	if err != nil {
		return pinRead{why: "the pins of " + svc.Name + " could not be read (" + err.Error() + ")", degraded: true}
	}
	var r pinRead
	if len(l.Unreadable) > 0 {
		r.why = fmt.Sprintf("%s of %s could not be used: %s", words.Count(len(l.Unreadable), "pin", "pins"), svc.Name, strings.Join(l.Unreadable, "; "))
	}
	stale := old.PinAt != "" && (len(l.Pins) == 0 || parseOr(l.Pins[0].Pin.At).Before(parseOr(old.PinAt)))
	switch {
	case stale && (l.Cut || l.Incomplete):
		r.why = strings.TrimPrefix(r.why+"; the newest pin "+old.PinDigest+" signed at "+old.PinAt+" was not among the pins read", "; ")
		r.degraded = true
		return r
	case l.Incomplete:
		r.degraded = true // the pin whose approval could not be read may be the newest
		return r
	case stale:
		r.why = strings.TrimPrefix(r.why+"; the newest pin "+old.PinDigest+" signed at "+old.PinAt+" is gone; no older pin is used", "; ")
		return r
	case len(l.Pins) == 0:
		return r
	}
	newest := l.Pins[0]
	r.pins, r.digest, r.at = []delivery.IdentityPin{newest.Pin}, newest.Manifest, newest.Pin.At
	return r
}

// PinVerifier is the verifier of identity pins: the keys of pinSigner, this
// cluster's recorder (the chart's pin-signer.yaml), and those keys of
// recordTrust, the recorder's trust config, that list an explicit pins/
// stream. Either may be empty; ok is false when neither names a key.
func PinVerifier(pinSigner, recordTrust []byte) (verify delivery.Verifier, ok bool, err error) {
	var keys delivery.TrustConfig
	for i, raw := range [][]byte{pinSigner, recordTrust} {
		if len(raw) == 0 {
			continue
		}
		t, err := delivery.ParseTrust(raw)
		if err != nil {
			return nil, false, err
		}
		if i == 1 {
			t = t.PinKeys()
			keys.RequirePostQuantum = t.RequirePostQuantum
		}
		keys.Keys = append(keys.Keys, t.Keys...)
	}
	if len(keys.Keys) == 0 {
		return nil, false, nil
	}
	verify, err = signing.TrustVerifier(keys)
	return verify, err == nil, err
}

// PinReader reads a service's pins from the streams repository repo: each
// verified with verify as a record of the service's pin stream (this
// cluster's recorder key, or a recorder.trust key scoped to pins/), and each
// citing an approval record that verifies: a person's keyless record against
// policy, a recorder-signed one with the same keys as the pin.
func PinReader(repo string, opts ocireferrer.Options, verify delivery.Verifier, policy delivery.ClassPolicy) func(context.Context, string, delivery.ServiceRef) (deliveryrecord.PinListing, error) {
	reader := &deliveryrecord.Reader{} // one per process: a manifest read once is never fetched again
	return func(ctx context.Context, ns string, svc delivery.ServiceRef) (deliveryrecord.PinListing, error) {
		r, err := ocireferrer.Open(repo, opts)
		if err != nil {
			return deliveryrecord.PinListing{}, err
		}
		ctx, cancel := delivery.WithRegistryTimeout(ctx)
		defer cancel()
		stream := delivery.PinStream(svc)
		v := func(b []byte) error { return verify(stream, 0, b) }
		return reader.ListPins(ctx, r, ns, svc, v, approvalAt(opts, policy, v))
	}
}

// approvalAt reads and verifies the approval record a pin cites and names
// who decided: the person a keyless record's certificate names, or the
// person a recorder-signed record was signed for.
func approvalAt(opts ocireferrer.Options, policy delivery.ClassPolicy, verify func([]byte) error) deliveryrecord.ApprovalCheck {
	open := func(path string) (*remote.Repository, error) { return ocireferrer.Open(path, opts) }
	return deliveryrecord.PinApproval(open, func(bundle []byte) (delivery.ApprovalStatement, string, error) {
		s, err := openSigned(bundle, policy)
		if why := s.proposal(); err == nil && why != "" {
			err = errors.New(why)
		}
		return s.st, s.identity.User, err
	}, verify)
}

// trust is the trust operation a pass raises, or why none is raised.
type trust struct {
	name string
	spec *delivery.OperationSpec
	why  string
}

// trustAsk is the trust operation the newest digest the watch did not
// accept asks for, when a CI identity no rule, pin or policy covers signed
// it: one per identity (its name), and one pending per Stage, so a stream of
// tags signed by arbitrary CI identities never floods the inbox. A pinned
// service whose next signer differs is asked again, never accepted.
func (r *StageReconciler) trustAsk(ctx context.Context, stage *dv1.Stage, verdicts []delivery.PublisherVerdict, b basis) (trust, error) {
	i := slices.IndexFunc(verdicts, func(v delivery.PublisherVerdict) bool { return v.Verdict != delivery.VerdictAccepted })
	if i < 0 || verdicts[i].Verdict != delivery.VerdictNewSigner {
		return trust{}, nil
	}
	v := verdicts[i]
	if r.Publishers.CannotPin != "" {
		return trust{why: r.Publishers.CannotPin}, nil
	}
	name := delivery.TrustOperationName(stage.Name, *v.Identity)
	ops, err := stageOps(ctx, r.Client, stage.Namespace, stage.Name)
	if err != nil {
		return trust{}, err
	}
	if why, err := r.clearTrustOps(ctx, ops, name, v.Identity.Subject); why != "" || err != nil {
		return trust{why: why}, err
	}
	reason := "new signer " + v.Identity.Subject
	if len(b.pins) > 0 {
		reason = "signer changed from " + b.pins[0].Subject + " to " + v.Identity.Subject
	}
	q, err := r.Environments.question(ctx, stage, false)
	if err != nil {
		return trust{}, err
	}
	if q != "" {
		reason = q + " " + reason
	}
	return trust{name: name, spec: &delivery.OperationSpec{Type: delivery.TypeTrust, Stage: stage.Name, Facet: delivery.FacetTrust,
		Params: delivery.Params{From: stage.Status.Pointer, To: v.Digest, Publisher: v.Identity}, Reason: reason,
		Actor: delivery.Actor{User: r.Policy.ControllerUser}}}, nil
}

// clearTrustOps deletes the concluded trust operation called name among the
// Stage's ops that nobody answered or that failed, so it is asked again, and
// says why none is asked while another trust operation is pending.
func (r *StageReconciler) clearTrustOps(ctx context.Context, ops []dv1.Operation, name, subject string) (string, error) {
	for _, o := range ops {
		switch {
		case o.Spec.Type != delivery.TypeTrust:
		case o.Name == name && o.Status.Phase == delivery.PhaseConcluded && o.Status.Outcome != delivery.Rejected &&
			o.Status.Outcome != delivery.Succeeded:
			// Nobody answered it (expired) or it failed: it is asked again, so
			// the one of the same name goes. A person's answer stays until it is
			// collected.
			if err := r.Delete(ctx, &o); client.IgnoreNotFound(err) != nil {
				return "", err
			}
		case o.Status.Phase != delivery.PhaseConcluded && o.Name != name:
			return "the trust operation " + o.Name + " is pending, so " + subject + " is asked once it concludes", nil
		}
	}
	return "", nil
}
