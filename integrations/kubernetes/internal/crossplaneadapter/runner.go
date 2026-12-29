/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"bytes"
	"cmp"
	"context"
	"crypto"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/util/csaupgrade"
	"oras.land/oras-go/v2/registry/remote"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tick"
	"github.com/trianalab/pacto/v5/pkg/ucond"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Defaults of a Runner's durations.
const (
	DefaultInterval   = 30 * time.Second
	DefaultReadyBound = 10 * time.Minute
	defaultReadyPoll  = 5 * time.Second
	// failedSettle is how long a change keeps reading Failed before the
	// adapter takes it as failed: Crossplane writes Synced False for any
	// reconcile error, a write conflict with another controller included,
	// and clears it on the next reconcile.
	failedSettle = 30 * time.Second
)

// StateKey is the key of the state ConfigMap that holds the seq of the last
// intent the adapter applied from the cluster's own intent stream; the seq
// of a hand-off stream is under StateKey.<member uid> (stateKey).
const StateKey = "lastSeq"

// maxPending bounds the reports kept for the next tick while the Evidence
// Server does not take them; the oldest is dropped, and logged, past it.
const maxPending = 500

// The XRD resources, newest first: a Crossplane v1 cluster serves only v1.
var (
	xrdV2 = schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v2", Resource: "compositeresourcedefinitions"}
	xrdV1 = schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v1", Resource: "compositeresourcedefinitions"}
)

// evidenceClient posts reports, with a timeout an unanswering server cannot
// hang a tick past.
var evidenceClient = &http.Client{Timeout: 30 * time.Second}

// Runner turns the verified provision intents of one cluster into applied
// objects and signed reports. It reads only the registry (intents and
// offering bundles), its own state ConfigMap and the cluster's XRDs and the
// objects it writes; it talks to Pacto only through the Evidence Server.
// Start makes it a manager.Runnable.
type Runner struct {
	// Repo is the records repository the recorder pushes intents to.
	Repo *remote.Repository
	// Verify verifies an intent as a record of the cluster's intent stream
	// or of one of its Handoffs (LoadVerifier): only provision-scoped keys.
	Verify delivery.Verifier
	// Handoffs are the streams members hand this cluster, a hub, their
	// control-plane changes on (delivery.ProvisionHandoffStream), each one
	// a member recorder key in Verify is scoped to.
	Handoffs []string
	// Cluster is this cluster's uid.
	Cluster string
	// Placement is the hub's verified placement policy
	// (LoadHandoffPlacement): a hand-off create or update runs only where a
	// rule places it on its member. nil refuses every one.
	Placement *delivery.PlacementPolicy
	// Registry is the installation's registry (host/path): a hand-off
	// change pulls offerings and adapters only under it. Empty refuses
	// every hand-off create or update.
	Registry string
	// Dynamic reads the XRDs and reads and writes the objects.
	Dynamic dynamic.Interface
	// Discovery says which native kinds the cluster serves, so the adapter
	// watches those a composite composes (watchNatives); nil watches none.
	Discovery discovery.DiscoveryInterface
	// Client gets and updates the state ConfigMap Namespace/State, which the
	// operator creates.
	Client           client.Client
	Namespace, State string
	// Pull reads an offering bundle by its digest reference.
	Pull func(ctx context.Context, ref string) (*contract.Bundle, error)
	// SecretApprover answers who may grant the secret exceptions a bundle
	// it reads carries (settingsdecl.SecretApprover); nil is nobody, so an
	// exception never covers a secret.
	SecretApprover func(ctx context.Context, repo, digest string) string
	// Settings reads the verified settings declaration a child Pacto
	// installation starts with from its registry (settingsdecl.Seed): values
	// and digest, nil and "" when none is published, or why one is refused.
	// nil seeds nothing.
	Settings func(ctx context.Context, registry string) (values map[string]any, digest, why string, err error)
	// Budget is the installation's monthly ceiling (the chart's budget
	// values); no ceiling sets none. An agent's intent past it writes nothing.
	Budget block.Budget
	// EvidenceURL is the Evidence Server; empty posts nothing (D2).
	EvidenceURL string
	// HTTP posts reports; nil is a client with a 30s timeout.
	HTTP *http.Client
	// Key signs the reports as KeyID.
	Key   crypto.Signer
	KeyID string
	// Interval is how often Start ticks; ReadyBound how long a change is
	// watched for Ready; ReadyPoll how often it is read meanwhile.
	Interval, ReadyBound, ReadyPoll time.Duration
	Log                             logr.Logger
	Now                             func() time.Time

	reader    deliveryrecord.Reader
	offerings map[string]offeringSchema
	adapters  map[string]adapterSchema
	pending   []evidenceenvelope.Envelope
	seq       uint64
	wraps     map[string]*wrapTrack
	// applied is what the adapter last reported of each object it applied,
	// by namespace/name: its phase, reason and expiry, and when.
	applied map[string]appliedTrack
	// seen is every object observeApplied reports on, by namespace/name, as
	// the state ConfigMap holds it once seenSaved: what reports one gone.
	seen, seenSaved map[string]seenObject
	// failed is the intent (stream and seq) the last ticks failed on,
	// failedTries how many in a row.
	failed      string
	failedTries int
	// natives are the informer caches of the native kinds watched, by kind;
	// wake is the channel their events wake Start's loop on.
	natives map[string]cache.Indexer
	wake    chan struct{}
}

// outcome is what one change came to: a phase and the object it is about,
// or why the adapter wrote nothing.
type outcome struct {
	phase      evidence.ProvisionPhase
	ref        string
	mismatches []string
	wrap       string
	why        string
	// expiresAt and reason are what the object's status says: when it stops
	// being usable unless renewed, and why it is not Ready.
	expiresAt *time.Time
	reason    string
	// cluster is, for an environment, the identity of the cluster it
	// produced once Ready (nil while a status field is missing).
	cluster *evidence.ProducedCluster
	// objects are the composite itself and the native objects it composed,
	// each with its one condition (objectsOf).
	objects []evidence.ProvisionedObject
	// revision is the consumer revision the report is about when it is not
	// the intent's: a delete is about the revision whose request the object
	// served, which still declares the configuration, so its Deleting report
	// replaces that revision's last Ready one.
	revision string
	// composed is what the object composed (ComposedRefs): what it
	// composes now, or what a delete that orphaned them kept.
	composed []string
	// status are the values of a Ready object at the status paths its
	// intent named (statusValues).
	status map[string]string
}

// Start ticks every Interval until ctx ends. A failed tick is logged and
// retried on the next one: nothing is skipped.
func (r *Runner) Start(ctx context.Context) error {
	once := func(ctx context.Context) {
		if err := r.Tick(ctx); err != nil {
			r.Log.Error(err, "provision intents not applied; retrying on the next tick")
		}
	}
	r.wake = make(chan struct{}, 1)
	once(ctx)
	tick.Every(ctx, cmp.Or(r.Interval, DefaultInterval), nil, r.wake, once)
	return nil
}

// Tick deletes the expired sandbox instances, posts the reports a previous
// tick could not, then applies the intents
// above the last applied seq in seq order, recording each seq once its
// changes ran, and compares every wrapped workload still observe-only with
// what runs. An error leaves the seq where it was, so the intent runs
// again; what an earlier run already wrote it recognizes by its intent-seq.
func (r *Runner) Tick(ctx context.Context) error {
	r.sweepExpired(ctx)
	r.flush(ctx)
	if err := r.applyIntents(ctx); err != nil {
		return err
	}
	r.observeWraps(ctx)
	r.watchNatives(ctx)
	r.observeApplied(ctx)
	r.flush(ctx)
	return nil
}

// applyIntents applies the intents above the last applied seq of the
// cluster's own intent stream and of each hand-off stream. A failed stream
// never holds back the others.
func (r *Runner) applyIntents(ctx context.Context) error {
	streams := append([]string{delivery.ProvisionIntentStream(r.Cluster)}, r.Handoffs...)
	errs := make([]error, 0, len(streams))
	for _, stream := range streams {
		errs = append(errs, r.applyStream(ctx, stream))
	}
	return errors.Join(errs...)
}

// applyStream applies the intents of stream above its last applied seq,
// each change only where it renders: here.
func (r *Runner) applyStream(ctx context.Context, stream string) error {
	last, err := r.lastSeq(ctx, stream)
	if err != nil {
		return err
	}
	intents, gap, err := r.reader.ListProvisionIntents(ctx, r.Repo, stream, r.Verify, last)
	if err != nil {
		return err
	}
	if len(intents) == 0 {
		return nil
	}
	if gap && stream != delivery.ProvisionIntentStream(r.Cluster) {
		// A member's stream that skips seqs is applied no further: the hub
		// never takes a member's intent out of order (sec-c p12 F14).
		r.Log.Error(nil, "a hand-off stream skips provision intents: none of it is applied until the missing ones are readable",
			"stream", stream, "after", last, "next", intents[0].Intent.Seq)
		return nil
	}
	if gap {
		r.Log.Error(nil, "provision intents are missing: they are unreadable or past the listing bound, and are not applied",
			"stream", stream, "after", last, "next", intents[0].Intent.Seq)
	}
	xrds, err := r.xrds(ctx)
	if err != nil {
		return err
	}
	for _, si := range intents {
		outcomes, err := r.runIntent(ctx, stream, si.Intent, xrds)
		if err != nil {
			return err
		}
		// Reported once the whole intent ran, so a retried intent never
		// reports the changes that already ran twice.
		for i, c := range si.Intent.Changes {
			if si.Intent.RendersAt(c.ProvisionChange, r.Cluster) {
				r.report(si.Intent, c, outcomes[i])
			}
		}
		if err := r.setLastSeq(ctx, stream, si.Intent.Seq); err != nil {
			return err
		}
	}
	return nil
}

// runIntent runs the changes of p that render here and says how each
// came out; an error is a change to retry on the next tick.
func (r *Runner) runIntent(ctx context.Context, stream string, p delivery.ProvisionIntent, xrds []unstructured.Unstructured) ([]outcome, error) {
	outcomes := make([]outcome, len(p.Changes))
	done := make([]bool, len(p.Changes))
	// Every change is written before any is waited on: one may need an
	// object a later change writes (a route needs its certificate's
	// Secret), and waiting on it first would hold the intent for
	// ReadyBound. A delete, or a change that may not run, ends here.
	for _, wait := range []bool{false, true} {
		for i, c := range p.Changes {
			if done[i] || !p.RendersAt(c.ProvisionChange, r.Cluster) {
				continue
			}
			o, err := r.change(ctx, p, c, xrds, wait)
			if err != nil {
				if o, err = r.giveUp(stream, p.Seq, err); err != nil {
					return nil, err
				}
			}
			outcomes[i] = o
			done[i] = wait || o.why != "" || c.Action == delivery.ProvisionDelete || c.Action == delivery.ProvisionDeleteData
		}
	}
	return outcomes, nil
}

// MaxIntentTries is how many ticks in a row one intent may fail before the
// adapter reports its failing change Insufficient and moves on: a pinned
// offering the registry deleted or a kind the adapter may not write never
// blocks the intents after it.
const MaxIntentTries = 10

// giveUp is what a change that failed with err comes to: retried (err
// returned) until the intent at seq of stream failed MaxIntentTries ticks
// in a row, or at once when the API refused the request itself, and then why.
func (r *Runner) giveUp(stream string, seq int64, err error) (outcome, error) {
	if key := stream + "@" + strconv.FormatInt(seq, 10); r.failed != key {
		r.failed, r.failedTries = key, 0
	}
	r.failedTries++
	switch {
	case apierrors.IsInvalid(err) || apierrors.IsBadRequest(err) || apierrors.IsMethodNotSupported(err):
		return outcome{why: "the API refused it: " + err.Error()}, nil
	case r.failedTries >= MaxIntentTries:
		return outcome{why: fmt.Sprintf("failed %s in a row: %v", words.Count(r.failedTries, "tick", "ticks"), err)}, nil
	}
	return outcome{}, err
}

// change applies one change of p, or says why it may not; with wait it then
// waits for the object to read Ready or Failed and reports it. An error is
// one the next tick may not meet: the API or the registry failed.
func (r *Runner) change(ctx context.Context, p delivery.ProvisionIntent, c delivery.ProvisionIntentChange,
	xrds []unstructured.Unstructured, wait bool) (outcome, error) {
	if c.Action != delivery.ProvisionDelete && c.Action != delivery.ProvisionDeleteData && c.OfferingDigest == "" {
		return outcome{why: "the intent pins no offering digest"}, nil
	}
	if why := r.handoffScope(p, c); why != "" {
		return outcome{why: why}, nil
	}
	if c.Action == delivery.ProvisionDeleteData {
		return r.deleteData(ctx, p, c)
	}
	ad, why, err := r.adapter(ctx, c)
	if why != "" || err != nil {
		return outcome{why: why}, err
	}
	f, err := formOf(c.Offering, target(ad.bind()), xrds)
	if err != nil {
		return r.unresolved(ctx, c, err), nil
	}
	// The object c names: c's own namespace and name, or a cluster-scoped XR.
	ns, name := objectAt(f, c.ProvisionChange)
	ri := r.Dynamic.Resource(f.gvr).Namespace(ns)
	existing, err := ri.Get(ctx, name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		existing = nil
	case err != nil:
		return outcome{}, err
	}
	at := objectRef{key: ns + "/" + name, name: name, ref: fleet.ManagedObjectRef(f.kind, ns, name)}
	if c.Action == delivery.ProvisionDelete {
		return r.delete(ctx, ri, existing, p, c, at)
	}
	return r.apply(ctx, ri, existing, p, c, ad, xrds, f.kind, at, wait)
}

// objectRef is where the object of a change sits: its key in the adapter's
// tracking (namespace/name, the namespace empty for a cluster-scoped XR),
// its name and its fleet.ManagedObjectRef.
type objectRef struct{ key, name, ref string }

// unresolved is the refusal of a change whose kind the adapter cannot find
// (err), about the revision the object at its name served when the adapter
// last reported on it when the intent names none: a delete of an
// environment nothing declares any more carries no consumer revision, and
// its refusal is still signed, never only logged.
func (r *Runner) unresolved(ctx context.Context, c delivery.ProvisionIntentChange, err error) outcome {
	o := outcome{why: "the kind to " + c.Action + " cannot be found: " + err.Error()}
	if r.loadSeen(ctx) {
		o.revision = r.seen[c.Namespace+"/"+c.Name].Revision
	}
	return o
}

// apply writes the object c asks for unless the intent already applied it,
// with the adapter ad (nil for none) rendering it; with wait it then awaits
// its phase.
func (r *Runner) apply(ctx context.Context, ri dynamic.ResourceInterface, existing *unstructured.Unstructured,
	p delivery.ProvisionIntent, c delivery.ProvisionIntentChange, ad *adapterSchema,
	xrds []unstructured.Unstructured, kind string, at objectRef, wait bool) (outcome, error) {
	sch, why, err := r.offering(ctx, c)
	if why == "" && err == nil && ad != nil {
		why = ad.implementsOf(sch.implements)
	}
	if why != "" || err != nil {
		return outcome{why: why}, err
	}
	if c.Values, err = resolveDependencyRefs(c.Values, sch.doc, p.Environment, renderedBy(p)); err != nil {
		return outcome{why: err.Error()}, nil
	}
	if existing == nil || r.otherStream(existing, p) != "" || !appliedBy(existing, p, c) {
		if why := r.budgetScope(p, c, sch, ad); why != "" {
			return outcome{why: why}, nil
		}
		if why, err := r.write(ctx, ri, existing, p, c, sch, ad, xrds, kind); why != "" || err != nil {
			return outcome{why: why}, err
		}
	}
	if !wait {
		return outcome{}, nil
	}
	return r.await(ctx, ri, p, c, sch, ad, at)
}

// await waits for the object of c to read Ready or Failed and reports it.
func (r *Runner) await(ctx context.Context, ri dynamic.ResourceInterface, p delivery.ProvisionIntent,
	c delivery.ProvisionIntentChange, sch offeringSchema, ad *adapterSchema, at objectRef) (outcome, error) {
	bound, start := cmp.Or(r.ReadyBound, DefaultReadyBound), r.now()
	log := r.Log.WithValues("intent", p.Seq, "object", at.ref)
	log.Info("waiting for the change to read Ready or Failed", "bound", bound.String())
	obj, err := r.waitReady(ctx, ri, at.name)
	if err != nil {
		return outcome{}, err
	}
	if ph := Phase(obj); ph != evidence.PhaseReady {
		log.Info("the change did not read Ready", "phase", ph, "waited", r.now().Sub(start).String(),
			"generation", obj.GetGeneration(), "conditions", ucond.List(obj.Object))
	}
	expires, unreadExpiry := statusExpiry(obj)
	o := outcome{phase: Phase(obj), ref: at.ref, expiresAt: expires, reason: reportReason(obj, unreadExpiry), composed: ComposedRefs(obj),
		objects: r.objectsOf(obj, func() bool { return r.cniEnforces(ctx) }), status: statusValues(obj)}
	// observeApplied reports it again only once its phase, reason, expiry,
	// produced cluster, composed objects or objects change.
	key := at.key
	if o.phase == evidence.PhaseReady {
		checked := r.ready(o, c, obj, sch, ad)
		if checked.why != "" {
			r.track(key, o)
			return checked, nil
		}
		o = checked
	}
	observeCluster(&o, c, obj, p.Environment)
	r.track(key, o)
	return o, nil
}

// appliedTrack is the state the adapter last reported of an applied object,
// and when.
type appliedTrack struct {
	sig string
	at  time.Time
}

// track records o as what was last reported of the object at key.
func (r *Runner) track(key string, o outcome) {
	if r.applied == nil {
		r.applied = map[string]appliedTrack{}
	}
	r.applied[key] = appliedTrack{sig: appliedSig(o), at: r.now()}
}

// appliedSig is the part of a report that, when it changes, is reported
// again: the phase, the reason, the expiry and the cluster it produced.
func appliedSig(o outcome) string {
	exp, cluster := "", ""
	if o.expiresAt != nil {
		exp = o.expiresAt.UTC().Format(time.RFC3339)
	}
	if c := o.cluster; c != nil {
		cluster = c.UID + "|" + c.OIDCIssuer + "|" + c.MemberKeyID + "|" + c.KubeconfigSecret + "|" + c.IssuerCA
	}
	var sig strings.Builder
	sig.WriteString(string(o.phase) + "|" + o.reason + "|" + exp + "|" + cluster + "|" + strings.Join(o.composed, ","))
	for _, x := range o.objects {
		sig.WriteString("|" + x.Kind + " " + x.Name + " " + x.Hash + " " + string(x.Condition) + "=" + string(x.Status))
	}
	for _, k := range slices.Sorted(maps.Keys(o.status)) {
		sig.WriteString("|" + k + "=" + o.status[k])
	}
	return sig.String()
}

// statusValues are the values of obj, once Ready, at the XR status paths
// its AnnotationStatusPaths names, by core status path: each a string that
// fits a report (evidence.ValidStatusValue), at most
// evidence.MaxProvisionStatus of them in path order. Nil when it names none,
// the annotation is unreadable or obj is not Ready.
func statusValues(obj *unstructured.Unstructured) map[string]string {
	var paths map[string]string
	if Phase(obj) != evidence.PhaseReady || json.Unmarshal([]byte(obj.GetAnnotations()[AnnotationStatusPaths]), &paths) != nil {
		return nil
	}
	var out map[string]string
	for _, k := range slices.Sorted(maps.Keys(paths)) {
		v, found, _ := unstructured.NestedString(obj.Object, append([]string{"status"}, strings.Split(paths[k], ".")...)...)
		if !found || v == "" || !evidence.ValidStatusValue(v) || len(out) == evidence.MaxProvisionStatus {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[k] = v
	}
	return out
}

// observeApplied reports again every object the adapter applied whose phase,
// reason, expiry or composed objects (their spec hash or condition, read from
// the watches watchNatives started) changed since its last report (a
// certificate reissued, a route a new gateway no longer serves), and every one unchanged for
// wrapReportEvery so its report never goes stale. An observe-only wrap is
// observeWraps'. A failed read is logged and read again on the next tick.
//
// ponytail: every object the adapter labelled is read on every tick, as in
// observeWraps; watch them if a cluster holds more than a few hundred.
func (r *Runner) observeApplied(ctx context.Context) {
	xrds, err := r.xrds(ctx)
	if err != nil {
		r.Log.Error(err, "applied objects not observed; retrying on the next tick")
		return
	}
	remember := r.loadSeen(ctx)
	listed := map[string]bool{}
	enforcing, probed := false, false
	cni := func() bool {
		if !probed {
			enforcing, probed = r.cniEnforces(ctx), true
		}
		return enforcing
	}
	for i := range xrds {
		f, err := formOfXRD(&xrds[i])
		if err != nil {
			continue
		}
		list, err := r.Dynamic.Resource(f.gvr).List(ctx, metav1.ListOptions{LabelSelector: LabelService})
		if err != nil {
			r.Log.Error(err, "applied objects not observed; retrying on the next tick", "kind", f.kind)
			continue
		}
		for j := range list.Items {
			obj := &list.Items[j]
			key := obj.GetNamespace() + "/" + obj.GetName()
			listed[key] = true
			if obj.GetAnnotations()[AnnotationRevision] == "" || r.wraps[key] != nil {
				continue
			}
			expires, unread := statusExpiry(obj)
			o := outcome{phase: Phase(obj), ref: fleet.ManagedObjectRef(f.kind, obj.GetNamespace(), obj.GetName()),
				expiresAt: expires, reason: reportReason(obj, unread), composed: ComposedRefs(obj), status: statusValues(obj)}
			p, c := wrapContext(obj)
			observeCluster(&o, c, obj, p.Environment)
			o.objects = r.objectsOf(obj, cni)
			if remember {
				r.remember(key, f, obj, o)
			}
			if t, ok := r.applied[key]; ok && t.sig == appliedSig(o) && r.now().Sub(t.at) < wrapReportEvery {
				continue
			}
			r.track(key, o)
			r.report(p, c, o)
		}
	}
	if remember {
		r.reportGone(ctx, listed)
		r.saveSeen(ctx)
	}
}

// remember keeps obj, at key, as an object whose deletion outside Pacto the
// adapter reports. One already Deleting it forgets: its Deleting report is
// this one or went before.
func (r *Runner) remember(key string, f form, obj *unstructured.Unstructured, o outcome) {
	if o.phase == evidence.PhaseDeleting {
		delete(r.seen, key)
		return
	}
	r.seen[key] = seenOf(f, obj)
}

// ready is what the Ready object obj of c comes to: the paths where it
// differs from the declared values, as the adapter ad lands them, and each
// composed kind outside the allowlist (the adapter's creates when it
// renders through one, and its connection Secret) as a resources. path; unknown when what it composed
// cannot be read. A sensitive path of the offering or of the adapter's
// extensions is never one.
func (r *Runner) ready(o outcome, c delivery.ProvisionIntentChange, obj *unstructured.Unstructured, sch offeringSchema, ad *adapterSchema) outcome {
	extra, known := ComposedOutsideAllowlist(obj, c.Creates, c.ConnectionSecret)
	if !known {
		return outcome{why: "the composed resources of " + o.ref + " cannot be read, so whether they stay inside the offering's allowlist is unknown"}
	}
	if len(extra) > 0 {
		r.Log.Info("composed resources outside the offering's allowlist", "resource", o.ref, "code", refusal.ProducerResourceNotAllowed, "kinds", extra)
	}
	sensitive := maps.Clone(sch.sensitive)
	if ad != nil {
		for _, p := range ad.sensitive {
			sensitive[p] = true
		}
	}
	o.mismatches = append(Mismatches(c.Values, ad.bind(), obj, sensitive), extra...)
	slices.Sort(o.mismatches)
	o.mismatches = o.mismatches[:min(len(o.mismatches), evidence.MaxProvisionMismatches)]
	return o
}

// renderedBy names the object each configuration of p's consumer renders
// in p's environment (delivery.ResourceName), none for one p deletes.
func renderedBy(p delivery.ProvisionIntent) func(string) (string, bool) {
	return func(configuration string) (string, bool) {
		if slices.ContainsFunc(p.Changes, func(c delivery.ProvisionIntentChange) bool {
			return c.Configuration == configuration && c.Action == delivery.ProvisionDelete
		}) {
			return "", false
		}
		return delivery.ResourceName(p.Service.Domain, p.Service.Name, configuration, p.Environment), true
	}
}

// write creates or server-side applies the object c asks for, when Writable
// allows it.
func (r *Runner) write(ctx context.Context, ri dynamic.ResourceInterface, existing *unstructured.Unstructured,
	p delivery.ProvisionIntent, c delivery.ProvisionIntentChange, sch offeringSchema, ad *adapterSchema, xrds []unstructured.Unstructured, kind string) (string, error) {
	if why := r.otherStream(existing, p); why != "" {
		return why, nil
	}
	if ok, why := Writable(existing, c.Action, c.ProvisionChange, p.Service, p.Environment, p.Seq); !ok {
		return why, nil
	}
	values, why := BindIdentity(c.Values, identityField(sch, ad), c.ServiceAccount)
	if why != "" {
		return why, nil
	}
	obj, err := Render(c.ProvisionChange, values, sch.classes, ad.bind(), p.Service, p.Environment, p.Seq, p.Record, xrds)
	if err != nil {
		return err.Error(), nil
	}
	if why := cmp.Or(labelBlock(obj, c.ProvisionChange, p.Service, p.Environment, sch.version), labelExpires(obj, c.ProvisionChange)); why != "" {
		return why, nil
	}
	why, err = r.annotate(ctx, obj, existing, p, c, sch, kind)
	if why == "" && err == nil {
		why, err = r.seedSettings(ctx, obj, values)
	}
	if why != "" || err != nil {
		return why, err
	}
	if r, ok, _ := unstructured.NestedMap(existingObject(existing), "spec", restoreKey); ok && c.Restore == nil {
		// A later update keeps the restore it composed: an apply that left
		// spec.restore out would delete the restored resource.
		_ = unstructured.SetNestedMap(obj.Object, r, "spec", restoreKey)
	}
	if v, ok, _ := unstructured.NestedString(existingObject(existing), "spec", backupNowKey); ok {
		// A later update keeps the backup it asked for: an apply that left
		// spec.backupNow out would delete the backup it composed.
		_ = unstructured.SetNestedField(obj.Object, v, "spec", backupNowKey)
	}
	if c.Action == delivery.ProvisionBackup {
		_ = unstructured.SetNestedField(obj.Object, p.At, "spec", backupNowKey)
	}
	return send(ctx, ri, existing, obj, c)
}

// annotate sets the revision, offering, produces and wrap annotations of obj; a
// non-empty reason means a managed wrap may not take existing over.
func (r *Runner) annotate(ctx context.Context, obj, existing *unstructured.Unstructured, p delivery.ProvisionIntent,
	c delivery.ProvisionIntentChange, sch offeringSchema, kind string) (string, error) {
	ann := obj.GetAnnotations()
	ann[AnnotationRevision], ann[AnnotationOfferingRef] = p.Revision, c.OfferingRepository+"@"+c.OfferingDigest
	ann[AnnotationIntentStream] = p.Stream()
	if len(c.Status) > 0 {
		b, _ := json.Marshal(c.Status) // a map of strings always encodes
		ann[AnnotationStatusPaths] = string(b)
	}
	if produces(c.ProvisionChange) {
		ann[envoffering.AnnotationProduces] = envoffering.ProducesCluster // observeApplied reads the cluster it produced
	}
	if existing != nil && existing.GetAnnotations()[AnnotationWrapPhase] == WrapManaged {
		ann[AnnotationWrapPhase] = WrapManaged // a later update keeps the switch: an apply that left it out would drop it
	}
	if c.Wrap == delivery.WrapManage {
		if why, err := r.mayManage(ctx, existing, kind, sch); why != "" || err != nil {
			return why, err
		}
		ann[AnnotationWrapPhase] = WrapManaged
	}
	if ann[AnnotationWrapPhase] == WrapManaged {
		ann[block.AnnotationRelation] = string(block.RelationWrapped)
	}
	obj.SetAnnotations(ann)
	return "", nil
}

// send creates obj for a create, else server-side applies it.
func send(ctx context.Context, ri dynamic.ResourceInterface, existing, obj *unstructured.Unstructured,
	c delivery.ProvisionIntentChange) (string, error) {
	if c.Action == delivery.ProvisionCreate {
		_, err := ri.Create(ctx, obj, metav1.CreateOptions{FieldManager: FieldManager})
		if apierrors.IsAlreadyExists(err) {
			return notOurs, nil
		}
		return "", err
	}
	// ponytail: a replace is applied like an update (Crossplane recomposes on
	// a new Composition); delete and create it if a provider ever needs that.
	if err := upgradeManager(ctx, ri, existing); err != nil {
		return "", err
	}
	_, err := ri.Apply(ctx, obj.GetName(), obj, metav1.ApplyOptions{FieldManager: FieldManager})
	if apierrors.IsConflict(err) {
		// Another field manager changed what the intent sets: it is not
		// overwritten, and the API server's message names the manager and
		// the fields.
		return "another field manager owns what the intent changes, so it is not overwritten: " + err.Error(), nil
	}
	return "", err
}

// upgradeManager moves the fields the create recorded under FieldManager as
// an Update manager to FieldManager's Apply manager, once: the API server
// counts the two apart, so an apply would conflict with the adapter's own
// create on every field it changes.
func upgradeManager(ctx context.Context, ri dynamic.ResourceInterface, existing *unstructured.Unstructured) error {
	patch, err := csaupgrade.UpgradeManagedFieldsPatch(existing, sets.New(FieldManager), FieldManager)
	if err != nil || patch == nil {
		return err
	}
	_, err = ri.Patch(ctx, existing.GetName(), types.JSONPatchType, patch, metav1.PatchOptions{})
	return err
}

// identityField is the field the service account binds to: the adapter's
// identity output when an adapter renders, else the offering's.
func identityField(sch offeringSchema, ad *adapterSchema) string {
	if ad == nil {
		return sch.identityField
	}
	if id := ad.binding.Outputs.Identity; id != nil {
		return id.ServiceAccountField
	}
	return ""
}

// existingObject is u's content, nil for no object.
func existingObject(u *unstructured.Unstructured) map[string]any {
	if u == nil {
		return nil
	}
	return u.Object
}

// delete deletes the object of c when Writable and DeleteOptions allow it.
// An object already gone is deleted.
func (r *Runner) delete(ctx context.Context, ri dynamic.ResourceInterface, existing *unstructured.Unstructured,
	p delivery.ProvisionIntent, c delivery.ProvisionIntentChange, at objectRef) (outcome, error) {
	if existing == nil {
		r.forget(ctx, at.key)
		return outcome{phase: evidence.PhaseDeleting, ref: at.ref}, nil
	}
	if why := r.otherStream(existing, p); why != "" {
		return outcome{why: why}, nil
	}
	if ok, why := Writable(existing, c.Action, c.ProvisionChange, p.Service, p.Environment, p.Seq); !ok {
		return outcome{why: why}, nil
	}
	opts, refuse := DeleteOptions(existing, c.ProvisionChange)
	if refuse != "" {
		return outcome{why: refuse}, nil
	}
	wrapped, err := r.wrapped(ctx, existing)
	if err != nil {
		return outcome{}, err
	}
	if wrapped {
		orphan := metav1.DeletePropagationOrphan // a wrapped workload ran before Pacto and outlives it
		opts.PropagationPolicy = &orphan
	}
	if err := r.deleteXR(ctx, ri, existing, opts); err != nil {
		return outcome{}, err
	}
	r.forget(ctx, at.key)
	o := outcome{phase: evidence.PhaseDeleting, ref: at.ref, revision: existing.GetAnnotations()[AnnotationRevision]}
	if *opts.PropagationPolicy == metav1.DeletePropagationOrphan {
		// Kept on purpose, never silently: the report lists what stays,
		// which a delete-data operation a person approves removes.
		o.composed = ComposedRefs(existing)
	}
	return o, nil
}

// otherStream is why intent p may not update or delete existing: another
// intent stream wrote it (an object with no stream annotation is the
// cluster's own stream's). A member's hand-off stream therefore changes
// only what it created, never the hub's own objects or another member's,
// and a seq compares only within one stream (sec-c p12 F14).
func (r *Runner) otherStream(existing *unstructured.Unstructured, p delivery.ProvisionIntent) string {
	if existing == nil {
		return ""
	}
	wrote := cmp.Or(existing.GetAnnotations()[AnnotationIntentStream], delivery.ProvisionIntentStream(r.Cluster))
	if wrote == p.Stream() {
		return ""
	}
	return string(refusal.HandoffOutOfScope) + ": intent stream " + wrote + " wrote it, and a change from " + p.Stream() + " never updates or deletes it"
}

// handoffScope is why a member's hand-off change c of p may not run here:
// it names an offering or adapter outside the installation's registry, or,
// for anything but a delete (otherStream bounds that to what the member
// created), no rule of the hub's verified placement policy places p's
// service and environment on that member in c's namespace (sec-c p12 F14).
// "" for the cluster's own stream.
func (r *Runner) handoffScope(p delivery.ProvisionIntent, c delivery.ProvisionIntentChange) string {
	if p.Stream() == delivery.ProvisionIntentStream(r.Cluster) {
		return ""
	}
	prefix := fleet.RepositoryKey(contract.TrimOCIScheme(r.Registry)) + "/"
	for _, repo := range []string{c.OfferingRepository, c.Adapter} {
		if repo != "" && (r.Registry == "" || !strings.HasPrefix(fleet.RepositoryKey(contract.TrimOCIScheme(repo)), prefix)) {
			return string(refusal.HandoffRepositoryNotAllowed) + ": " + repo + " is outside the hub's registry " + r.Registry +
				", so a change from " + p.Stream() + " never pulls it"
		}
	}
	switch {
	case c.Action == delivery.ProvisionDeleteData:
		// A member never names what a retire on the hub kept.
		return string(refusal.HandoffOutOfScope) + ": a delete-data runs only from the cluster's own intent stream, never from " + p.Stream()
	case c.Action == delivery.ProvisionDelete:
		return ""
	case r.Placement == nil:
		return string(refusal.HandoffOutOfScope) + ": the hub has no verified placement policy, so a change from " + p.Stream() + " creates nothing"
	}
	if ns, ok := delivery.PlacedNamespace(r.Placement.Rules, p.Cluster, p.Service.Name, p.Environment); !ok || ns != c.Namespace {
		return string(refusal.HandoffOutOfScope) + ": no rule of the hub's placement policy places " + p.Service.Name + " in " +
			p.Environment + " on member " + p.Cluster + " in namespace " + c.Namespace
	}
	return ""
}

// appliedBy reports whether p already wrote u for c: it carries this use's
// labels, the adapter's field manager and p's seq. A run that stopped
// before its seq was recorded finds its own writes this way.
func appliedBy(u *unstructured.Unstructured, p delivery.ProvisionIntent, c delivery.ProvisionIntentChange) bool {
	return ownLabels(u.GetLabels(), Labels(c.ProvisionChange, p.Service, p.Environment)) && ownManager(u) &&
		u.GetAnnotations()[AnnotationIntentSeq] == strconv.FormatInt(p.Seq, 10)
}

// offering reads the offering c pins, once per digest: an unreadable bundle
// is an error (the registry may answer next tick), a bundle with no schema
// is why the adapter writes nothing. The plan names the repository as
// oci://host/path; the registry client parses a bare reference.
func (r *Runner) offering(ctx context.Context, c delivery.ProvisionIntentChange) (offeringSchema, string, error) {
	ref := contract.TrimOCIScheme(c.OfferingRepository) + "@" + c.OfferingDigest
	if s, ok := r.offerings[ref]; ok {
		return s, "", nil
	}
	b, err := r.Pull(ctx, ref)
	if err != nil {
		return offeringSchema{}, "", fmt.Errorf("read the offering %s: %w", ref, err)
	}
	if r := block.SecretsIn(b.FS, r.approver(ctx, ref)); r != nil { // an offering pushed around the kernel
		return offeringSchema{}, "the offering " + ref + ": " + string(r.Code) + ": " + r.Error(), nil
	}
	s, err := readOffering(b)
	if err != nil {
		return offeringSchema{}, err.Error(), nil
	}
	if r.offerings == nil {
		r.offerings = map[string]offeringSchema{}
	}
	r.offerings[ref] = s
	return s, "", nil
}

// approver is who may grant the secret exceptions of the bundle ref
// (repository@digest) pins, asked only when an exception names a finding.
func (r *Runner) approver(ctx context.Context, ref string) block.SecretApprover {
	return func() string {
		repo, digest, ok := strings.Cut(ref, "@")
		if r.SecretApprover == nil || !ok {
			return ""
		}
		return r.SecretApprover(ctx, repo, digest)
	}
}

// adapter reads the adapter bundle c renders through, once per digest, by
// the digest the signed intent pins, as the offering is read: nil for a
// change of a standalone offering. An unreadable bundle is an error (the
// registry may answer next tick); one that is no adapter is why the
// adapter writes nothing.
func (r *Runner) adapter(ctx context.Context, c delivery.ProvisionIntentChange) (*adapterSchema, string, error) {
	if c.Adapter == "" {
		return nil, "", nil
	}
	if c.AdapterDigest == "" {
		return nil, "the intent pins no digest of the adapter " + c.Adapter, nil
	}
	ref := contract.TrimOCIScheme(c.Adapter) + "@" + c.AdapterDigest
	if s, ok := r.adapters[ref]; ok {
		return &s, "", nil
	}
	b, err := r.Pull(ctx, ref)
	if err != nil {
		return nil, "", fmt.Errorf("read the adapter %s: %w", ref, err)
	}
	if r := block.SecretsIn(b.FS, r.approver(ctx, ref)); r != nil { // an adapter pushed around the kernel
		return nil, "the adapter " + ref + ": " + string(r.Code) + ": " + r.Error(), nil
	}
	s, err := readAdapter(b)
	if err != nil {
		return nil, "the adapter " + ref + ": " + err.Error(), nil
	}
	if r.adapters == nil {
		r.adapters = map[string]adapterSchema{}
	}
	r.adapters[ref] = s
	return &s, "", nil
}

// bind is a's producers file, nil for no adapter.
func (a *adapterSchema) bind() *producer.Binding {
	if a == nil {
		return nil
	}
	return &a.binding
}

// waitReady reads the object until it is Ready, has read Failed for
// failedSettle, or ReadyBound passed.
func (r *Runner) waitReady(ctx context.Context, ri dynamic.ResourceInterface, name string) (*unstructured.Unstructured, error) {
	deadline := r.now().Add(cmp.Or(r.ReadyBound, DefaultReadyBound))
	var failedSince time.Time
	for {
		obj, err := ri.Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return nil, err
		}
		now, p := r.now(), Phase(obj)
		switch {
		case p != evidence.PhaseFailed:
			failedSince = time.Time{}
		case failedSince.IsZero():
			failedSince = now
		}
		if p == evidence.PhaseReady || (p == evidence.PhaseFailed && now.Sub(failedSince) >= failedSettle) || !now.Before(deadline) {
			return obj, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(cmp.Or(r.ReadyPoll, defaultReadyPoll)):
		}
	}
}

// report queues the signed report of one change for the Evidence Server.
// A change the adapter did not apply is logged with why and reported
// Insufficient (the reason stays in the log: the evidence format carries no
// producer text).
func (r *Runner) report(p delivery.ProvisionIntent, c delivery.ProvisionIntentChange, o outcome) {
	log := r.Log.WithValues("intent", p.Seq, "resource", c.Namespace+"/"+c.Name)
	if o.why != "" {
		log.Info("change not applied", "action", c.Action, "why", o.why)
	}
	p.Revision = cmp.Or(o.revision, p.Revision)
	switch {
	case p.Revision == "" && o.why != "":
		log.Error(nil, "change not applied and no report signed: no consumer revision to report about", "why", o.why)
		return
	case p.Revision == "":
		log.Info("no consumer revision to report about")
		return
	case r.EvidenceURL == "":
		log.Info("no Evidence Server: the report is not posted")
		return
	}
	env, err := r.envelope(p, c, o)
	if err != nil {
		log.Error(err, "report not signed")
		return
	}
	if len(r.pending) == maxPending {
		log.Error(nil, "too many reports wait for the Evidence Server: the oldest is dropped", "dropped", r.pending[0].ID)
		r.pending = r.pending[1:]
	}
	r.pending = append(r.pending, env)
}

// envelope is the signed ResourceProvisioned report of one change, about
// the consumer revision p renders.
func (r *Runner) envelope(p delivery.ProvisionIntent, c delivery.ProvisionIntentChange, o outcome) (evidenceenvelope.Envelope, error) {
	ref := contract.TrimOCIScheme(evidenceingest.CanonicalContractRef(contract.OCIScheme + contract.TrimOCIScheme(p.Revision)))
	repo := contract.OCIRepository(ref)
	now := r.now().UTC()
	use := evidence.SubjectRef{Kind: "configuration", Name: c.Configuration}
	prov := evidence.Provenance{Collector: ProducerID, DetectedAt: now}
	var obs evidence.Observation
	if o.why == "" {
		obs = evidence.NewResourceProvisioned(use, evidence.ProvisionedObservation{Provider: provider(c), ExternalRef: o.ref,
			Phase: o.phase, Environment: p.Environment, UsageNotReported: true, Mismatches: o.mismatches, Wrap: o.wrap,
			ExpiresAt: o.expiresAt, Reason: o.reason, ConnectionSecret: c.ConnectionSecret, Cluster: o.cluster, Composed: o.composed, Objects: o.objects, Status: o.status}, prov)
	} else {
		use.Environment = p.Environment
		obs, _ = evidence.NewUnobserved(evidence.ResourceProvisioned, use, evidence.Insufficient, prov) // never Observed: no error
	}
	set := evidence.EvidenceSet{Subject: evidence.SubjectRef{Kind: "resource", Name: repo + "/" + p.Environment + "/configuration/" + c.Configuration},
		ContractRef: "oci://" + ref, Source: ProducerID, ObservedAt: now, Observations: []evidence.Observation{obs}}
	if errs := evidence.ValidateEvidenceSet(set); len(errs) > 0 {
		return evidenceenvelope.Envelope{}, errors.Join(errs...)
	}
	r.seq = max(r.seq+1, uint64(now.UnixNano()))
	env := evidenceenvelope.Envelope{ID: ProducerID + "-" + strconv.FormatUint(r.seq, 10),
		Producer: evidenceenvelope.Producer{ID: ProducerID, KeyID: r.KeyID}, Sequence: r.seq, IssuedAt: now, EvidenceSet: set}
	signed, _ := evidenceenvelope.Sign(env, r.Key) // a validated set always encodes
	return signed, nil
}

// provider is the provider slug of a report: the offering repository's last
// segment, its service, else the offering.
func provider(c delivery.ProvisionIntentChange) string {
	if c.OfferingRepository == "" {
		return c.Offering
	}
	return path.Base(c.OfferingRepository)
}

// flush posts the queued reports in order and keeps the rest from the first
// that fails for the next tick.
func (r *Runner) flush(ctx context.Context) {
	for len(r.pending) > 0 {
		err := r.post(ctx, r.pending[0])
		var refused refusedReport
		switch {
		case errors.As(err, &refused):
			// The server refuses this report for what it says and would again:
			// kept, it would hold every later report behind it for good.
			r.Log.Error(err, "report refused for good; dropped", "waiting", len(r.pending)-1)
		case err != nil:
			r.Log.Error(err, "report not posted; retrying on the next tick", "waiting", len(r.pending))
			return
		}
		r.pending = r.pending[1:]
	}
}

// refusedReport is a report the Evidence Server refused for its content (400
// or 422): sending it again gets the same answer. An authorization refusal
// (401, 403) is retried, since the server's trust in the key may still come.
type refusedReport struct{ status int }

func (e refusedReport) Error() string {
	return fmt.Sprintf("the Evidence Server refused it (%d)", e.status)
}

// post sends one signed report. A conflict is a report the server already
// took: sending it again changes nothing.
// ponytail: plain net/http, no client package for one POST.
func (r *Runner) post(ctx context.Context, env evidenceenvelope.Envelope) error {
	body, _ := json.Marshal(env) // a signed envelope always encodes
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(r.EvidenceURL, "/")+evidenceingest.EnvelopesPath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := cmp.Or(r.HTTP, evidenceClient).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 && resp.StatusCode != http.StatusConflict {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		err := fmt.Errorf("the Evidence Server answered %d: %s", resp.StatusCode, bytes.TrimSpace(msg))
		if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnprocessableEntity {
			err = errors.Join(refusedReport{resp.StatusCode}, err)
		}
		return err
	}
	return nil
}

// xrds lists the cluster's XRDs at v2, or at v1 on a cluster that serves no
// v2.
func (r *Runner) xrds(ctx context.Context) ([]unstructured.Unstructured, error) {
	l, err := r.Dynamic.Resource(xrdV2).List(ctx, metav1.ListOptions{})
	if apierrors.IsNotFound(err) {
		l, err = r.Dynamic.Resource(xrdV1).List(ctx, metav1.ListOptions{})
	}
	if err != nil {
		return nil, fmt.Errorf("list the XRDs: %w", err)
	}
	return l.Items, nil
}

// state reads the state ConfigMap.
func (r *Runner) state(ctx context.Context) (*corev1.ConfigMap, error) {
	cm := &corev1.ConfigMap{}
	if err := r.Client.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: r.State}, cm); err != nil {
		return nil, fmt.Errorf("read the adapter state: %w", err)
	}
	return cm, nil
}

// stateKey is the state ConfigMap key of the seq of stream: StateKey for the
// cluster's own intent stream, StateKey.<member uid> for a hand-off stream.
func (r *Runner) stateKey(stream string) string {
	member, ok := strings.CutPrefix(stream, delivery.ProvisionIntentStream(r.Cluster)+"/")
	if !ok {
		return StateKey
	}
	return StateKey + "." + strings.Map(func(c rune) rune {
		if c == '-' || c == '.' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			return c
		}
		return '_'
	}, member)
}

// lastSeq is the seq of the last intent of stream applied, 0 for none.
func (r *Runner) lastSeq(ctx context.Context, stream string) (int64, error) {
	cm, err := r.state(ctx)
	if err != nil {
		return 0, err
	}
	v, ok := cm.Data[r.stateKey(stream)]
	if !ok {
		return 0, nil
	}
	seq, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("the adapter state holds no seq: %w", err)
	}
	return seq, nil
}

// setLastSeq records seq as the last intent of stream applied.
func (r *Runner) setLastSeq(ctx context.Context, stream string, seq int64) error {
	cm, err := r.state(ctx)
	if err != nil {
		return err
	}
	if cm.Data == nil {
		cm.Data = map[string]string{}
	}
	cm.Data[r.stateKey(stream)] = strconv.FormatInt(seq, 10)
	if err := r.Client.Update(ctx, cm); err != nil {
		return fmt.Errorf("record the adapter state: %w", err)
	}
	return nil
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}
