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
	"slices"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"k8s.io/client-go/util/workqueue"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	cevent "sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// ConditionRecordStoreReady is the recorder's Stage condition.
const ConditionRecordStoreReady = delivery.ConditionRecordStoreReady

// Condition statuses, and the Ready condition type.
const (
	statusTrue     = "True"
	statusFalse    = "False"
	statusUnknown  = "Unknown"
	conditionReady = delivery.ConditionReady
)

// Reasons RecordStoreReady is False.
const (
	ReasonRegistryUnavailable = "RegistryUnavailable"
	ReasonSignerUnavailable   = "SignerUnavailable"
	ReasonStreamConflict      = "StreamConflict"
)

// Reasons RecordStoreReady is True: the mode the stream's records are
// written in.
const (
	ReasonReferrersSupported = "ReferrersSupported"
	ReasonWriteOnceTags      = "WriteOnceTags"
)

// RecordsPending is how many concluded operations of each stream wait for a
// record: the lag behind the promoter.
var RecordsPending = prometheus.NewGaugeVec(prometheus.GaugeOpts{
	Name: "pacto_delivery_records_pending",
	Help: "Concluded operations per stream that have no record yet.",
}, []string{"stream"})

func init() { metrics.Registry.MustRegister(RecordsPending) }

// Recorder writes one signed record per concluded operation, per stream in
// seq order, and only then lets the operation go. It is the only holder of the
// signing key and the registry push credentials; it writes nothing in the
// cluster but status.record, status.stream.{recordedSeq,head,anchor,registryMode,approvals},
// its own Stage condition and the record finalizer; its approval recorder
// writes an Approval's status.record and an operation's status.intentRecord.
type Recorder struct {
	client.Client
	// APIReader reads operations and Stages uncached: a seq the promoter just
	// assigned must not look like a gap because the cache is behind.
	APIReader client.Reader
	Cluster   Cluster
	Store     *RecordStore
	Signer    delivery.Signer
	// Trust is the digest of the trust config Store verifies with; every
	// record cites it.
	Trust string
	// Events, when set, receives a CDEvent for every record written and when
	// a Stage is created or deleted.
	Events    *Events
	ClusterID string
	Now       func() time.Time
	// Poll is how long a transient failure backs off.
	Poll time.Duration
	// GapGrace is how long a seq may have no operation before it is
	// recorded as a gap. The promoter assigns the seq a moment before it
	// writes the operation.
	GapGrace time.Duration
	// AdmissionPolicies are the policies (the -approval one) that must guard
	// Approvals before the recorder signs one on its creator's behalf.
	AdmissionPolicies []string
	// Policy is the identity policy: its approver signers are the issuers
	// whose keyless approval records the recorder views.
	Policy delivery.ClassPolicy
	// IntentVerify verifies the cluster's provision intents as the
	// provider's adapter does (ProvisionIntentVerifier); nil verifies them
	// with Store.Verify.
	IntentVerify delivery.Verifier

	mu      sync.Mutex
	missing map[gapKey]time.Time
	// pinned are the trust operations whose pin this process pushed.
	pinned map[types.UID]bool
	// refused are the (service, Stage, digest) whose apply refusal this
	// process pushed or found.
	refused map[refusalKey]bool
	// refusals reads the apply and provision refusal streams; a manifest
	// read once is never fetched again.
	refusals deliveryrecord.Reader
	// intentMu holds one provision intent push at a time, so each takes the
	// next seq of its stream: intentSeq is the newest seq read or pushed per
	// stream, intentRecords the operation records an intent of each stream
	// cites, and intents reads the streams, each intent once.
	intentMu      sync.Mutex
	intentSeq     map[string]int64
	intentRecords map[string]map[string]bool
	intents       deliveryrecord.Reader
}

// refusalKey names one refused version on one Stage.
type refusalKey struct {
	svc                      delivery.ServiceRef
	namespace, stage, digest string
}

// refusedOnce reports whether this process pushed or found k's apply
// refusal already, and with mark remembers that it did.
func (r *Recorder) refusedOnce(k refusalKey, mark bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if mark {
		if r.refused == nil {
			r.refused = map[refusalKey]bool{}
		}
		r.refused[k] = true
	}
	return r.refused[k]
}

// pinnedOnce reports whether this process pushed op's pin already, and
// with mark remembers that it did.
func (r *Recorder) pinnedOnce(op types.UID, mark bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if mark {
		if r.pinned == nil {
			r.pinned = map[types.UID]bool{}
		}
		r.pinned[op] = true
	}
	return r.pinned[op]
}

// gapKey names a seq of one Stage: a Stage recreated with the same name
// reuses the stream but starts its seqs over.
type gapKey struct {
	stream string
	stage  types.UID
	seq    int64
}

// SetupWithManager registers the recorder. An Operation wakes its Stage.
// The approval recorder runs beside it.
func (r *Recorder) SetupWithManager(mgr ctrl.Manager) error {
	err := ctrl.NewControllerManagedBy(mgr).Named("delivery-recorder").For(&dv1.Stage{}).
		Watches(&dv1.Operation{}, handler.EnqueueRequestsFromMapFunc(operationToStage)).
		Watches(&dv1.Stage{}, handler.Funcs{UpdateFunc: r.stageStreamSeeded, DeleteFunc: r.stageGone}).
		Complete(r)
	envErr := ctrl.NewControllerManagedBy(mgr).Named("delivery-environment-recorder").
		For(&dv1.Operation{}, builder.WithPredicates(predicate.NewPredicateFuncs(isEnvironmentOperation))).
		Complete(&environmentRecorder{Recorder: r})
	return errors.Join(err, envErr, (&ApprovalRecorder{Recorder: r}).SetupWithManager(mgr))
}

// stageStreamSeeded posts environment.created when the promoter first gives a
// hand-written Stage its stream id (or gives it again after its status was
// lost). Informer replays on restart are creates, so a restart posts nothing.
// The promoter's EnvironmentReconciler posts those of managed Stages.
func (r *Recorder) stageStreamSeeded(ctx context.Context, e cevent.UpdateEvent, _ workqueue.TypedRateLimitingInterface[reconcile.Request]) {
	old, stage := e.ObjectOld.(*dv1.Stage), e.ObjectNew.(*dv1.Stage)
	if old.Status.Stream.ID == "" && stage.Status.Stream.ID != "" && !managed(stage) {
		r.Events.emitEnvironment(ctx, stage, true, r.Now())
	}
}

// stageGone posts environment.deleted for a deleted hand-written Stage that
// was given a stream id. One never seeded got no environment.created and has no subject
// id, which CDEvents requires.
func (r *Recorder) stageGone(ctx context.Context, e cevent.DeleteEvent, _ workqueue.TypedRateLimitingInterface[reconcile.Request]) {
	if stage := e.Object.(*dv1.Stage); stage.Status.Stream.ID != "" && !managed(stage) {
		r.Events.emitEnvironment(ctx, stage, false, r.Now())
	}
}

// item is one local seq to record: an operation, or a gap where none is. A
// wait item is a seq an existing operation took but has not yet concluded:
// nothing after it is recorded until it is.
type item struct {
	seq  int64
	op   *dv1.Operation
	wait bool
	// leftover is an operation an earlier Stage of the same name gave its
	// seq: it is recorded under that Stage and moves nothing of this one.
	leftover bool
}

// passTimeout bounds one pass over a Stage: a registry or signer that stops
// answering must not hold the worker forever.
const passTimeout = 5 * time.Minute

// Reconcile implements reconcile.Reconciler.
func (r *Recorder) Reconcile(ctx context.Context, req reconcile.Request) (reconcile.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, passTimeout)
	defer cancel()
	stage := &dv1.Stage{}
	if err := r.APIReader.Get(ctx, req.NamespacedName, stage); err != nil {
		return reconcile.Result{}, client.IgnoreNotFound(err)
	}
	stream := stage.Status.Stream
	if stream.ID == "" {
		return reconcile.Result{}, nil
	}
	items, err := r.pending(ctx, stage)
	if err != nil {
		return reconcile.Result{}, err
	}
	RecordsPending.WithLabelValues(stream.ID).Set(float64(len(items)))
	if len(items) == 0 && hasCondition(stage, ConditionRecordStoreReady, statusTrue) && r.approvalsAnchored(stream) {
		return reconcile.Result{}, nil
	}
	anchor, err := r.anchor(ctx, stream)
	if err != nil {
		return r.notReady(ctx, stage, storeReason(err), err)
	}
	recs, ignored, err := r.Store.list(ctx, anchor)
	if err != nil {
		return r.notReady(ctx, stage, storeReason(err), err)
	}
	if msg := conflict(recs, stream.Head); msg != "" {
		return r.notReady(ctx, stage, ReasonStreamConflict, errors.New(msg))
	}
	if len(ignored) > 0 {
		ctrl.LoggerFrom(ctx).Info("ignoring records no trusted key signed", "stage", stage.Name, "records", ignored)
	}
	// The approvals repository serves only keyless approvals: failing to
	// anchor it never stops operation records, and is tried again.
	approvals, err := r.approvals(ctx, stream)
	if err != nil {
		ctrl.LoggerFrom(ctx).Info("the approvals repository could not be anchored, so keyless approvals wait", "stage", stage.Name,
			"repository", r.Store.Approvals, "error", err.Error())
	}
	if err := r.ready(ctx, stage, ignored, anchor.mode, approvals); err != nil {
		return reconcile.Result{}, err
	}
	return r.writeAll(ctx, &writer{Recorder: r, stage: stage, anchor: anchor, recs: recs}, items)
}

// writeAll records items in order, stopping at the first that must wait.
func (r *Recorder) writeAll(ctx context.Context, w *writer, items []item) (reconcile.Result, error) {
	for i, it := range items {
		wait, err := w.record(ctx, it)
		if err != nil {
			return r.notReady(ctx, w.stage, storeReason(err), err)
		}
		if wait > 0 {
			return reconcile.Result{RequeueAfter: wait}, nil
		}
		RecordsPending.WithLabelValues(w.stage.Status.Stream.ID).Set(float64(len(items) - i - 1))
	}
	return reconcile.Result{}, nil
}

// pending lists what this Stage still owes a record, in local seq order: every
// concluded operation that keeps the record finalizer or whose seq is after
// recordedSeq, a wait for every later seq the Stage gave an operation that
// has not concluded yet, and a gap for every later seq no operation holds.
// ponytail: one uncached list of the namespace's operations per event; add a
// field index on spec.stage if that ever shows on the apiserver.
func (r *Recorder) pending(ctx context.Context, stage *dv1.Stage) ([]item, error) {
	list := &dv1.OperationList{}
	if err := r.APIReader.List(ctx, list, client.InNamespace(stage.Namespace)); err != nil {
		return nil, err
	}
	stream := stage.Status.Stream
	items, held, exists := owedOps(list.Items, stage)
	// The promoter takes the seq on the Stage before it writes the
	// operation's status: that seq is late, not gone.
	for _, c := range stream.Concluded {
		if c.Seq > stream.RecordedSeq && !held[c.Seq] && exists[c.UID] {
			held[c.Seq] = true
			items = append(items, item{seq: c.Seq, wait: true})
		}
	}
	gaps := map[int64]bool{}
	for seq := stream.RecordedSeq + 1; seq <= stream.Seq; seq++ {
		if !held[seq] {
			gaps[seq] = true
			items = append(items, item{seq: seq})
		}
	}
	r.trackGaps(stream.ID, stage.UID, gaps)
	// Leftovers go first, in the order the old Stage numbered them.
	slices.SortStableFunc(items, func(a, b item) int {
		return cmp.Or(cmp.Compare(rank(b.leftover), rank(a.leftover)), cmp.Compare(a.seq, b.seq))
	})
	return items, nil
}

// owedOps lists the records the Stage's concluded operations ops still owe,
// and a leftover for every operation an older Stage of the same name
// numbered that keeps the record finalizer. held is every seq of this Stage
// an operation holds; exists is the UID of every operation of the Stage.
func owedOps(ops []dv1.Operation, stage *dv1.Stage) (items []item, held map[int64]bool, exists map[string]bool) {
	held, exists = map[int64]bool{}, map[string]bool{}
	for i := range ops {
		op := &ops[i]
		if op.Spec.Environment != "" || op.Spec.Stage != stage.Name {
			continue // an environment operation is recorded on its environment's stream
		}
		exists[string(op.UID)] = true
		if op.Status.Phase != delivery.PhaseConcluded || op.Status.Seq < 1 {
			continue
		}
		if op.Status.StageUID != "" && op.Status.StageUID != string(stage.UID) {
			if controllerutil.ContainsFinalizer(op, dv1.RecordFinalizer) {
				items = append(items, item{seq: op.Status.Seq, op: op, leftover: true})
			}
			continue
		}
		held[op.Status.Seq] = true
		// The finalizer is not proof the record is owed: admission may be
		// off, or someone removed it. A seq after recordedSeq always is.
		if op.Status.Seq > stage.Status.Stream.RecordedSeq || controllerutil.ContainsFinalizer(op, dv1.RecordFinalizer) {
			items = append(items, item{seq: op.Status.Seq, op: op})
		}
	}
	return items, held, exists
}

// trackGaps remembers when each of the Stage's gaps was first missed. A seq
// that is no longer a gap of this Stage forgets when it was first missed, so
// a later miss of it starts its grace over. Every gap starts its grace now,
// not when the records before it are written, so N gaps wait one grace, not N.
func (r *Recorder) trackGaps(stream string, stage types.UID, gaps map[int64]bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k := range r.missing {
		if k.stream == stream && (k.stage != stage || !gaps[k.seq]) {
			delete(r.missing, k)
		}
	}
	if r.missing == nil {
		r.missing = map[gapKey]time.Time{}
	}
	for seq := range gaps {
		k := gapKey{stream: stream, stage: stage, seq: seq}
		if _, seen := r.missing[k]; !seen {
			r.missing[k] = r.Now()
		}
	}
}

func rank(leftover bool) int {
	if leftover {
		return 1
	}
	return 0
}

// conflict says why the recorder must not extend this stream, or "". Two
// records with one seq or a record whose parent is not its predecessor is a
// fork; a head the Stage names that the registry does not hold means the
// registry lost history the cluster saw. A registry that is ahead of the
// Stage (an etcd restore) is not a conflict: the recorder chains from it.
func conflict(recs []stored, head string) string {
	bySeq := map[int64]stored{}
	for _, r := range recs {
		seq := r.Statement.Predicate.Chain.Seq
		if prev, dup := bySeq[seq]; dup {
			return fmt.Sprintf("records %s and %s both claim seq %d", prev.ID, r.ID, seq)
		}
		bySeq[seq] = r
	}
	ids := map[string]bool{}
	for seq, r := range bySeq {
		ids[r.ID] = true
		if prev, ok := bySeq[seq-1]; ok && r.Statement.Predicate.Chain.Parent != prev.ID {
			return fmt.Sprintf("record %s at seq %d does not chain from %s", r.ID, seq, prev.ID)
		}
	}
	if head != "" && !ids[head] {
		return "the stream head " + head + " the Stage names is not in the registry"
	}
	return ""
}

// errSigner marks a failure of the signer (a KMS key, a keyless token), so
// on-call is not sent to the registry for it.
var errSigner = errors.New("signing failed")

// storeReason names a registry or signer failure for the condition.
func storeReason(err error) string {
	if errors.Is(err, errSigner) {
		return ReasonSignerUnavailable
	}
	return ReasonRegistryUnavailable
}

// notReady records why the stream is not being written and backs off.
func (r *Recorder) notReady(ctx context.Context, stage *dv1.Stage, reason string, cause error) (reconcile.Result, error) {
	ctrl.LoggerFrom(ctx).Info("not recording", "stage", stage.Name, "reason", reason, "error", cause.Error())
	c := delivery.Condition{Type: ConditionRecordStoreReady, Status: statusFalse, Reason: reason, Message: cause.Error()}
	if err := r.setCondition(ctx, stage, c); err != nil {
		return reconcile.Result{}, err
	}
	return reconcile.Result{RequeueAfter: r.Poll}, nil
}

func hasCondition(stage *dv1.Stage, typ, status string) bool {
	return slices.ContainsFunc(stage.Status.Conditions, func(c delivery.Condition) bool { return c.Type == typ && c.Status == status })
}

// errDowngrade: a stream recorded as native now probes as write-once tags.
// One ambiguous answer must not silently narrow a Stage's evidence, so the
// recorder stops instead.
var errDowngrade = errors.New("the registry served the Referrers API for this stream and no longer does")

// anchor opens the stream's anchor and refuses a downgrade from native
// referrers to write-once tags. A stream anchored before the mode was
// recorded (anchor set, no mode) is native: the recorder only anchored a
// stream on a registry that served the Referrers API.
func (r *Recorder) anchor(ctx context.Context, stream delivery.Stream) (*place, error) {
	recorded := stream.RegistryMode
	if recorded == "" && stream.Anchor != "" {
		recorded = string(capabilities.ReferrersNative)
	}
	a, err := r.Store.anchor(ctx, stream.ID)
	if err == nil && recorded == string(capabilities.ReferrersNative) && a.mode != capabilities.ReferrersNative {
		err = errDowngrade
	}
	return a, err
}

// approvalsAnchored says the stream's approvals reference is set, or there
// is none to set: no approvals repository, or no approver signer whose
// keyless approvals it would hold.
func (r *Recorder) approvalsAnchored(stream delivery.Stream) bool {
	return stream.Approvals != "" || r.Store.Approvals == "" || len(r.Policy.Signers) == 0
}

// approvals is the stream's approvals reference: the one it has, which
// never changes once set, or a new anchor in the approvals repository.
func (r *Recorder) approvals(ctx context.Context, stream delivery.Stream) (string, error) {
	if r.approvalsAnchored(stream) {
		return stream.Approvals, nil
	}
	return r.Store.AnchorApprovals(ctx, stream.ID)
}

// ready marks the stream writable and names where and how its records are
// written, and the first of the records it ignored because no trusted key
// signed them. It records the mode and the approvals reference on the
// stream in the same write.
func (r *Recorder) ready(ctx context.Context, stage *dv1.Stage, ignored []string, mode capabilities.ReferrersMode, approvals string) error {
	want := delivery.Condition{Type: ConditionRecordStoreReady, Status: statusTrue,
		Reason: ReasonReferrersSupported, Message: "records are written to " + r.Store.Streams}
	if mode == capabilities.ReferrersWriteOnceTags {
		want.Reason = ReasonWriteOnceTags
		want.Message += " as write-once tags: the registry serves no Referrers API"
	}
	if len(ignored) > 0 {
		want.Message += fmt.Sprintf("; %d record(s) on the anchor are ignored because no key trusted for this stream signed them, the first: %s",
			len(ignored), ignored[0])
	}
	ref := deliveryrecord.AnchorRef(r.Store.Streams, stage.Status.Stream.ID)
	want.ObservedGeneration = stage.Generation
	if _, changed := delivery.SetCondition(stage.Status.Conditions, want, r.Now()); !changed &&
		stage.Status.Stream.Anchor == ref && stage.Status.Stream.RegistryMode == string(mode) && stage.Status.Stream.Approvals == approvals {
		return nil
	}
	return r.casStage(ctx, stage, func(s *dv1.Stage) {
		s.Status.Stream.Anchor = ref
		s.Status.Stream.RegistryMode = string(mode)
		s.Status.Stream.Approvals = approvals
		s.Status.Conditions, _ = delivery.SetCondition(s.Status.Conditions, want, r.Now())
	})
}

// setCondition writes the recorder's condition when it changed.
func (r *Recorder) setCondition(ctx context.Context, stage *dv1.Stage, want delivery.Condition) error {
	want.ObservedGeneration = stage.Generation
	if _, changed := delivery.SetCondition(stage.Status.Conditions, want, r.Now()); !changed {
		return nil
	}
	return r.casStage(ctx, stage, func(s *dv1.Stage) {
		s.Status.Conditions, _ = delivery.SetCondition(s.Status.Conditions, want, r.Now())
	})
}

// casStage applies fn to a fresh Stage and writes its status, retrying on a
// conflict with the promoter.
func (r *Recorder) casStage(ctx context.Context, stage *dv1.Stage, fn func(*dv1.Stage)) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		fresh := &dv1.Stage{}
		if err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(stage), fresh); err != nil {
			return err
		}
		fn(fresh)
		if err := r.Status().Update(ctx, fresh); err != nil {
			return err
		}
		*stage = *fresh
		return nil
	})
}

// writer records one Stage's items against the stream as the registry holds it.
type writer struct {
	*Recorder
	stage  *dv1.Stage
	anchor *place
	recs   []stored
}

// head is the newest record in the stream, or the zero value for a new one.
func (w *writer) head() stored {
	var h stored
	for _, r := range w.recs {
		if r.Statement.Predicate.Chain.Seq > h.Statement.Predicate.Chain.Seq {
			h = r
		}
	}
	return h
}

// find returns the first record whose predicate matches.
func (w *writer) find(match func(delivery.RecordPredicate) bool) *stored {
	for i := range w.recs {
		if match(w.recs[i].Statement.Predicate) {
			return &w.recs[i]
		}
	}
	return nil
}

func (w *writer) recordOf(uid string) string {
	if uid == "" {
		return ""
	}
	if s := w.find(func(p delivery.RecordPredicate) bool { return p.Intent.UID == uid }); s != nil {
		return s.ID
	}
	return ""
}

// record writes or adopts the record of one item. It returns how long to wait
// when a gap is still inside its grace period.
func (w *writer) record(ctx context.Context, it item) (time.Duration, error) {
	if it.wait {
		return w.Poll, nil
	}
	if it.op == nil {
		return w.gap(ctx, it.seq)
	}
	op := it.op
	// Adopt only the record of this conclusion: after an etcd restore the
	// same operation can conclude again, differently, and that is recorded.
	// The finished time stands in for the payload digest, which a record
	// written at another stream head could never match.
	rec := w.find(func(p delivery.RecordPredicate) bool {
		return p.Intent.UID == string(op.UID) && p.Time.Finished == op.Status.Times.Finished
	})
	if rec == nil {
		if err := w.pin(ctx, op); err != nil {
			return 0, err
		}
		written, err := w.write(ctx, op)
		if err != nil {
			return 0, err
		}
		rec = written
	}
	if err := w.applyRefusal(ctx, op, rec); err != nil {
		return 0, err
	}
	if err := w.provision(ctx, op, rec); err != nil {
		return 0, err
	}
	if !it.leftover {
		if err := w.advance(ctx, it.seq); err != nil {
			return 0, err
		}
	}
	return 0, w.release(ctx, op, rec)
}

// serviceOwners is the owner resolver of a record of the Stage's service:
// the owner the first readable contract of digests (on the Stage's apply
// repository) declares, the version the operation delivers before the one
// running, which is the owner the fleet serves for the service. A record
// about anything else, or with no apply repository, names no owner.
func (w *writer) serviceOwners(ctx context.Context, apply *source, digests ...string) ociindex.Owners {
	return func(obj string) string {
		if apply == nil || obj != w.stage.Spec.Service.Name {
			return ""
		}
		for _, d := range digests {
			if d == "" {
				continue
			}
			if rev := delivery.ResolveRevision(ctx, w.Cluster.registryFor(apply), apply.repo, d); rev.Bundle != nil && rev.Bundle.Contract != nil {
				return rev.Bundle.Contract.Service.Owner.KeyString()
			}
		}
		return ""
	}
}

// write builds, checks, signs and pushes the record of op at the stream head.
func (w *writer) write(ctx context.Context, op *dv1.Operation) (*stored, error) {
	in, err := w.input(ctx, op)
	if err != nil {
		return nil, err
	}
	a, err := w.Cluster.applier(ctx, w.stage.Namespace, w.stage.Spec.ApplyRef)
	var apply *source // nil: records still go on the anchor
	var refused *refusedApplier
	switch {
	case apierrors.IsNotFound(err) || errors.As(err, &refused):
	case err != nil:
		return nil, err
	default:
		apply = a.src()
	}
	l, err := w.Store.locate(ctx, w.anchor, apply, op.Spec.Params.From, op.Spec.Params.To)
	if err != nil {
		return nil, err
	}
	in.Subjects = l.subjects()
	st := delivery.NewOperationRecord(in)
	if check, msg := delivery.CheckRecord(in, st); check != "" {
		st, l = delivery.NewUnrecordable(in, check, msg), locations{anchor: w.anchor}
	}
	rec, err := w.sign(ctx, st, l, &in, w.serviceOwners(ctx, apply, op.Spec.Params.To, op.Spec.Params.From, w.stage.Status.Pointer))
	if err == nil {
		w.Events.emit(ctx, w.stage, rec.Statement, rec.ID, op.Status.Applied, w.Now())
	}
	return rec, err
}

// pin writes the identity pin a succeeded trust operation owes, before its
// operation record: the pin is what the registry watch reads, and the
// operation record the history. It names the person whose approval counted
// and cites that approval's signed record, and the namespace whose Stages
// use it. A writer pins each operation once: a retry after the operation
// record failed pushes no second pin to take a reader's bound.
// ponytail: an Approval deleted before its operation concluded leaves no
// record to cite, so no pin is written and the signer stays a question until
// the operation is collected; the stream is never held for it.
func (w *writer) pin(ctx context.Context, op *dv1.Operation) error {
	n := len(op.Status.Approvals)
	if op.Spec.Type != delivery.TypeTrust || op.Status.Outcome != delivery.Succeeded || n == 0 || w.pinnedOnce(op.UID, false) {
		return nil
	}
	a := op.Status.Approvals[n-1]
	obj := &dv1.Approval{}
	if err := w.APIReader.Get(ctx, types.NamespacedName{Namespace: op.Namespace, Name: a.Name}, obj); err != nil {
		return client.IgnoreNotFound(err)
	}
	ref := obj.Spec.Record
	if obj.Status.Record != nil {
		ref = obj.Status.Record.Ref
	}
	id, svc := op.Spec.Params.Publisher, w.stage.Spec.Service
	p := delivery.IdentityPin{Service: svc, Namespace: op.Namespace, Issuer: id.Issuer, Subject: id.Subject, Repository: id.Repository,
		Approver: a.By, Approval: ref, Operation: string(op.UID), At: op.Status.Times.Finished}
	bundle, _, err := delivery.SignPin(ctx, w.Signer, delivery.NewPinStatement(p))
	if err != nil {
		return fmt.Errorf("%w: %w", errSigner, err)
	}
	at, err := w.Store.anchorIn(ctx, w.Store.Streams, delivery.PinStream(svc))
	if err != nil {
		return err
	}
	if _, err = deliveryrecord.PushPin(ctx, at.repo, at.mode, bundle); err != nil {
		return err
	}
	w.pinnedOnce(op.UID, true) // ponytail: per process; a restart between the pin and the record pushes one more
	return nil
}

// applyRefusal writes the signed apply refusal a promote the manifest
// inspector rejected owes, citing its operation record rec, once per
// (service, Stage, digest): neither a retry, a restart nor another Operation
// proposing the same digest pushes a second one, so re-proposing a refused
// version cannot push other refusals out of a reader's bound.
func (w *writer) applyRefusal(ctx context.Context, op *dv1.Operation, rec *stored) error {
	svc := w.stage.Spec.Service
	r, ok := delivery.ApplyRefusalOf(svc, delivery.OperationObject{Metadata: delivery.ObjectMeta{Name: op.Name, Namespace: op.Namespace, UID: string(op.UID)},
		Spec: op.Spec, Status: op.Status})
	key := refusalKey{svc: svc, namespace: r.Namespace, stage: r.Stage, digest: r.Digest}
	if !ok || w.refusedOnce(key, false) {
		return nil
	}
	r.Record = rec.ID
	stream := delivery.ApplyRefusalStream(svc)
	at, err := w.Store.anchorIn(ctx, w.Store.Streams, stream)
	if err != nil {
		return err
	}
	// ponytail: the list holds the newest MaxApplyRefusals, so after a
	// restart a version refused before 20 newer refusals gets one more
	// record; the once-map covers the running process.
	l, err := w.refusals.ListApplyRefusals(ctx, at.repo, svc, func(b []byte) error { return w.Store.Verify(stream, 0, b) })
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(l.Refusals, func(a deliveryrecord.ApplyRefusal) bool {
		return a.Refusal.Namespace == r.Namespace && a.Refusal.Stage == r.Stage && a.Refusal.Digest == r.Digest
	}) {
		bundle, _, err := delivery.SignApplyRefusal(ctx, w.Signer, delivery.NewApplyRefusalStatement(r.Digest, r))
		if err != nil {
			return fmt.Errorf("%w: %w", errSigner, err)
		}
		if _, err := deliveryrecord.PushApplyRefusal(ctx, at.repo, at.mode, bundle); err != nil {
			return err
		}
	}
	w.refusedOnce(key, true)
	return nil
}

// provision writes what a concluded provision or restore owes after its
// record rec: the signed intent of a succeeded one, the only thing the
// provider's adapter acts on, or the signed refusal of a provision its gates
// rejected. A restore's intent is its one restore change.
func (w *writer) provision(ctx context.Context, op *dv1.Operation, rec *stored) error {
	if !delivery.HandsOffIntent(op.Spec.Type) {
		return nil
	}
	obj := delivery.OperationObject{Metadata: delivery.ObjectMeta{Name: op.Name, Namespace: op.Namespace, UID: string(op.UID)},
		Spec: op.Spec, Status: op.Status}
	if op.Status.Outcome == delivery.Succeeded {
		return w.provisionIntent(ctx, op, obj, rec)
	}
	r, ok := delivery.ProvisionRefusalOf(w.stage.Spec.Service, obj)
	if !ok {
		return nil
	}
	return w.provisionRefusal(ctx, r, rec)
}

// provisionIntent pushes the intent of the succeeded provision op once to
// each cluster a change of it renders on, at the next seq of the stream that
// cluster's adapter reads: this cluster's intent stream, or its hand-off
// stream of the hub a control-plane change renders on. Its changes are the
// approved plan's and its values what the running revision renders for them
// now. A revision the registry does not answer for is an error, retried.
// When it no longer matches the plan its approval covered, no intent is
// pushed: the adapter is never asked for what nobody approved. The operation
// is then marked NoIntentAnnotation, so the next provision plans from what
// was handed off before, and a signed refusal says why.
func (w *writer) provisionIntent(ctx context.Context, live *dv1.Operation, op delivery.OperationObject, rec *stored) error {
	w.intentMu.Lock()
	defer w.intentMu.Unlock()
	at, done, err := w.handedOff(ctx, op, rec)
	if done || err != nil {
		return err
	}
	var to delivery.Revision
	if sb := op.Spec.Params.Sandbox; sb != nil {
		offering := planSources{w.Cluster}.Contract(ctx, stageObject(w.stage), sb.Ref())
		if offering.Err != "" {
			return fmt.Errorf("read %s for the intent of %s: %s", sb.Ref(), op.Metadata.Name, offering.Err)
		}
		to = delivery.SandboxRevision(ctx, sb, offering)
	} else if op.Spec.Params.To != "" {
		to = planSources{w.Cluster}.Contract(ctx, stageObject(w.stage), op.Spec.Params.To)
		if to.Err != "" {
			return fmt.Errorf("read %s for the intent of %s: %s", op.Spec.Params.To, op.Metadata.Name, to.Err)
		}
		if op.Status.Plan != nil {
			to = delivery.PlannedInterfaces(ctx, to, op.Status.Plan.Provision, planSources{w.Cluster}.Interfaces(ctx, stageObject(w.stage)).Resolve)
		}
	}
	p, err := delivery.ProvisionIntentOf(w.ClusterID, w.stage.Spec.Service, op, to, workloadServiceAccount(ctx, w.Cluster.Client, w.stage))
	if err != nil {
		return w.noIntent(ctx, live, op, rec, err)
	}
	for _, dest := range p.Destinations() {
		if p.Hub = ""; dest != w.ClusterID {
			p.Hub = dest
		}
		if err := w.pushIntent(ctx, p, at[p.Stream()], rec); err != nil {
			return err
		}
	}
	return nil
}

// pushBuiltIntent pushes the intent build gives for the operation live
// once, at the next seq of this cluster's intent stream, citing its record
// rec. A failed read in build is an error, retried. When build says why no
// intent is owed, the operation is marked NoIntentAnnotation, so the next
// plan reads what was handed off before, and noIntent says what else it
// owes.
func (w *writer) pushBuiltIntent(ctx context.Context, live *dv1.Operation, rec *stored, build func() (delivery.ProvisionIntent, error, error), noIntent func(error) error) error {
	w.intentMu.Lock()
	defer w.intentMu.Unlock()
	stream := delivery.ProvisionIntentStream(w.ClusterID)
	at, err := w.Store.anchorIn(ctx, w.Store.Streams, stream)
	if err == nil {
		err = w.readIntents(ctx, at, stream)
	}
	if err != nil || w.intentRecords[stream][rec.ID] {
		return err
	}
	p, why, err := build()
	if err != nil {
		return err
	}
	if why != nil {
		ctrl.LoggerFrom(ctx).Info("no provision intent", "operation", live.Name, "why", why.Error())
		if err := w.markNoIntent(ctx, live, why.Error()); err != nil {
			return err
		}
		return noIntent(why)
	}
	return w.pushIntent(ctx, p, at, rec)
}

// markNoIntent sets NoIntentAnnotation to why on the operation live unless
// it carries one. The recorder's Role grants update on operations, not
// patch, so it writes a fresh read back, retrying a conflict with the
// promoter.
func (w *writer) markNoIntent(ctx context.Context, live *dv1.Operation, why string) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		fresh := &dv1.Operation{}
		if err := w.APIReader.Get(ctx, client.ObjectKeyFromObject(live), fresh); err != nil {
			return err
		}
		if fresh.Annotations[delivery.NoIntentAnnotation] == "" {
			if fresh.Annotations == nil {
				fresh.Annotations = map[string]string{}
			}
			fresh.Annotations[delivery.NoIntentAnnotation] = why
			if err := w.Update(ctx, fresh); err != nil {
				return err
			}
		}
		*live = *fresh
		return nil
	})
}

// workloadServiceAccount is the ServiceAccount the pod template of the
// Stage's workload runs as, default when it names none, and "" when the
// workload cannot be read: an identity output then binds nothing.
func workloadServiceAccount(ctx context.Context, c client.Reader, stage *dv1.Stage) string {
	ref := stage.Spec.WorkloadOf()
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: ref.Kind})
	if err := c.Get(ctx, client.ObjectKey{Namespace: stage.Namespace, Name: ref.Name}, u); err != nil {
		return ""
	}
	sa, _, _ := unstructured.NestedString(u.Object, "spec", "template", "spec", "serviceAccountName")
	return cmp.Or(sa, "default")
}

// handedOff reports whether every stream the approved plan of op renders a
// change on already holds an intent citing rec, read before the revision is
// (a retried or restarted push asks the registry nothing it already
// answered), and the place of each of those streams, read up to its newest.
func (w *writer) handedOff(ctx context.Context, op delivery.OperationObject, rec *stored) (map[string]*place, bool, error) {
	p := delivery.ProvisionIntent{Cluster: w.ClusterID}
	if op.Status.Plan != nil && op.Status.Plan.Provision != nil {
		for _, c := range op.Status.Plan.Provision.Changes {
			p.Changes = append(p.Changes, delivery.ProvisionIntentChange{ProvisionChange: c})
		}
	}
	at, done := map[string]*place{}, len(p.Changes) > 0
	for _, dest := range p.Destinations() {
		if p.Hub = ""; dest != w.ClusterID {
			p.Hub = dest
		}
		stream := p.Stream()
		a, err := w.Store.anchorIn(ctx, w.Store.Streams, stream)
		if err == nil {
			err = w.readIntents(ctx, a, stream)
		}
		if err != nil {
			return nil, false, err
		}
		at[stream], done = a, done && w.intentRecords[stream][rec.ID]
	}
	return at, done, nil
}

// pushIntent pushes p, citing rec, at the next seq of its stream, read up to
// its newest at at, unless an intent on that stream already cites rec.
func (w *writer) pushIntent(ctx context.Context, p delivery.ProvisionIntent, at *place, rec *stored) error {
	stream := p.Stream()
	if w.intentRecords[stream][rec.ID] {
		return nil
	}
	p.Seq, p.Record = w.intentSeq[stream]+1, rec.ID
	bundle, _, err := delivery.SignProvisionIntent(ctx, w.Signer, delivery.NewProvisionIntentStatement(p))
	if err != nil {
		return fmt.Errorf("%w: %w", errSigner, err)
	}
	if _, err := deliveryrecord.PushProvisionIntent(ctx, at.repo, at.mode, bundle); err != nil {
		return err
	}
	w.intentSeq[stream], w.intentRecords[stream][rec.ID] = p.Seq, true
	return nil
}

// noIntent marks the provision op NoIntentAnnotation with why no intent was
// pushed, and pushes the signed refusal that says it.
func (w *writer) noIntent(ctx context.Context, live *dv1.Operation, op delivery.OperationObject, rec *stored, err error) error {
	ctrl.LoggerFrom(ctx).Info("no provision intent", "operation", op.Metadata.Name, "why", err.Error())
	if err := w.markNoIntent(ctx, live, err.Error()); err != nil {
		return err
	}
	r := delivery.ProvisionRefusal{Service: w.stage.Spec.Service, Stage: op.Spec.Stage, Namespace: op.Metadata.Namespace,
		Revision: op.Spec.Params.To, Codes: []refusal.Code{refusal.PlanStale}, Refused: []string{err.Error()},
		Next: "plan the provision again and review the new changes", Message: op.Status.Message, Operation: op.Metadata.Name, At: op.Status.Times.Finished}
	if op.Status.Plan != nil && op.Status.Plan.Provision != nil {
		r.Environment = op.Status.Plan.Provision.Environment
	}
	return w.provisionRefusal(ctx, r, rec)
}

// readIntents reads the intents of stream pushed past its intentSeq, so
// intentSeq[stream] is the stream's newest and intentRecords[stream] holds
// every record they cite. IntentVerify verifies this cluster's own stream;
// a hand-off stream, which only this recorder writes, is read with
// Store.Verify like every stream without one.
// ponytail: a process reads each whole stream once, then only what is new;
// a stream of many thousand intents makes a restart slow to its first push.
func (w *writer) readIntents(ctx context.Context, at *place, stream string) error {
	if w.intentRecords == nil {
		w.intentSeq, w.intentRecords = map[string]int64{}, map[string]map[string]bool{}
	}
	if w.intentRecords[stream] == nil {
		w.intentRecords[stream] = map[string]bool{}
	}
	verify := w.IntentVerify
	if verify == nil || stream != delivery.ProvisionIntentStream(w.ClusterID) {
		verify = w.Store.Verify
	}
	for {
		l, _, err := w.intents.ListProvisionIntents(ctx, at.repo, stream, verify, w.intentSeq[stream])
		if err != nil || len(l) == 0 {
			return err
		}
		for _, i := range l {
			w.intentRecords[stream][i.Intent.Record] = true
		}
		w.intentSeq[stream] = l[len(l)-1].Intent.Seq
	}
}

// provisionRefusal pushes the refusal r of a provision, citing its record
// rec, once per operation: a retry or a restart finds it on the service's
// stream.
func (w *writer) provisionRefusal(ctx context.Context, r delivery.ProvisionRefusal, rec *stored) error {
	svc := w.stage.Spec.Service
	r.Record = rec.ID
	stream := delivery.ProvisionRefusalStream(svc)
	at, err := w.Store.anchorIn(ctx, w.Store.Streams, stream)
	if err != nil {
		return err
	}
	l, err := w.refusals.ListProvisionRefusals(ctx, at.repo, svc, func(b []byte) error { return w.Store.Verify(stream, 0, b) })
	if err != nil || slices.ContainsFunc(l.Refusals, func(a deliveryrecord.ProvisionRefusal) bool { return a.Refusal.Record == rec.ID }) {
		return err
	}
	bundle, _, err := delivery.SignProvisionRefusal(ctx, w.Signer, delivery.NewProvisionRefusalStatement(r))
	if err != nil {
		return fmt.Errorf("%w: %w", errSigner, err)
	}
	_, err = deliveryrecord.PushProvisionRefusal(ctx, at.repo, at.mode, bundle)
	return err
}

// sign signs st and attaches it at l. A record of in whose bundle is larger
// than a reader fetches is signed as unrecordable instead, on the anchor only:
// a record no reader can read would stop the stream.
// owners stamps the record's owner (ociindex.Record).
func (w *writer) sign(ctx context.Context, st delivery.Statement, l locations, in *delivery.RecordInput, owners ociindex.Owners) (*stored, error) {
	bundle, id, err := delivery.SignRecord(ctx, w.Signer, st)
	if n := int64(len(bundle)); err == nil && in != nil && n > deliveryrecord.MaxBytes {
		st, l = delivery.NewUnrecordable(*in, delivery.CheckSize,
			fmt.Sprintf("the signed record is %s, more than the %d a reader fetches", words.Count(n, "byte", "bytes"), deliveryrecord.MaxBytes)), locations{anchor: w.anchor}
		bundle, id, err = delivery.SignRecord(ctx, w.Signer, st)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errSigner, err)
	}
	if err := w.Store.write(ctx, bundle, st, l, owners); err != nil {
		return nil, err
	}
	w.recs = append(w.recs, stored{ID: id, Statement: st})
	return &w.recs[len(w.recs)-1], nil
}

// input gathers what the record of op is built from.
func (w *writer) input(ctx context.Context, op *dv1.Operation) (delivery.RecordInput, error) {
	h := w.head()
	in := delivery.RecordInput{
		ClusterID: w.ClusterID,
		Stage: delivery.StageObject{Metadata: delivery.ObjectMeta{Name: w.stage.Name, Namespace: w.stage.Namespace,
			UID: cmp.Or(op.Status.StageUID, string(w.stage.UID))}, Spec: *cmp.Or(op.Status.Policy, &w.stage.Spec)},
		Operation: delivery.OperationObject{Metadata: delivery.ObjectMeta{Name: op.Name, Namespace: op.Namespace,
			UID: string(op.UID)}, Spec: op.Spec, Status: op.Status},
		Trust: w.Trust,
		Chain: delivery.Chain{Stream: w.stage.Status.Stream.ID, Seq: h.Statement.Predicate.Chain.Seq + 1, Parent: h.ID,
			Undoes: w.recordOf(op.Spec.Params.Undoes)},
	}
	if op.Spec.Cause != nil {
		in.Chain.Cause = w.recordOf(op.Spec.Cause.Operation)
	}
	var err error
	in.Approvals, err = w.approvalSpecs(ctx, op)
	return in, err
}

// approvalSpecs are the Approval objects op's status.approvals name, by
// name; a gone one is left out.
func (w *writer) approvalSpecs(ctx context.Context, op *dv1.Operation) (map[string]delivery.ApprovalSpec, error) {
	out := map[string]delivery.ApprovalSpec{}
	for _, a := range op.Status.Approvals {
		obj := &dv1.Approval{}
		err := w.APIReader.Get(ctx, types.NamespacedName{Namespace: op.Namespace, Name: a.Name}, obj)
		switch {
		case apierrors.IsNotFound(err):
		case err != nil:
			return out, err
		default:
			out[a.Name] = obj.Spec
		}
	}
	return out, nil
}

// gap records a local seq no operation holds, once its grace has passed.
func (w *writer) gap(ctx context.Context, seq int64) (time.Duration, error) {
	key := gapKey{stream: w.stage.Status.Stream.ID, stage: w.stage.UID, seq: seq}
	w.mu.Lock()
	first := w.missing[key] // pending stamped it
	w.mu.Unlock()
	if wait := w.GapGrace - w.Now().Sub(first); wait > 0 {
		return wait, nil
	}
	// A Stage recreated with the same name reuses the stream and starts its
	// seqs over, so only this Stage's gap record of seq counts.
	if w.find(func(p delivery.RecordPredicate) bool {
		return p.Gap != nil && p.Gap.Seq == seq && p.Intent.Stage.UID == string(w.stage.UID)
	}) == nil {
		h := w.head()
		meta := delivery.ObjectMeta{Name: w.stage.Name, Namespace: w.stage.Namespace, UID: string(w.stage.UID)}
		chain := delivery.Chain{Stream: w.stage.Status.Stream.ID, Seq: h.Statement.Predicate.Chain.Seq + 1, Parent: h.ID}
		st := delivery.NewGap(w.ClusterID, meta, seq, chain, w.anchor.desc.Digest.String(), w.Now().UTC().Format(time.RFC3339))
		st.Predicate.Trust = w.Trust
		if _, err := w.sign(ctx, st, locations{anchor: w.anchor}, nil, w.serviceOwners(ctx, nil)); err != nil {
			return 0, err
		}
	}
	w.mu.Lock()
	delete(w.missing, key)
	w.mu.Unlock()
	return 0, w.advance(ctx, seq)
}

// advance moves recordedSeq up to seq and the head to the registry's newest
// record, in one compare-and-swap: the head only ever fast-forwards.
func (w *writer) advance(ctx context.Context, seq int64) error {
	head := w.head().ID
	return w.casStage(ctx, w.stage, func(s *dv1.Stage) {
		s.Status.Stream.RecordedSeq = max(s.Status.Stream.RecordedSeq, seq)
		s.Status.Stream.Head = head
	})
}

// release names the record on the operation and drops the record finalizer.
func (w *writer) release(ctx context.Context, op *dv1.Operation, rec *stored) error {
	p := rec.Statement.Predicate
	ref := &delivery.RecordRef{Digest: rec.ID, Seq: p.Chain.Seq, Kind: p.Kind}
	if p.Unrecordable != nil {
		ref.Refused = p.Unrecordable.Check + ": " + p.Unrecordable.Message
	}
	if op.Status.Record == nil || *op.Status.Record != *ref {
		op.Status.Record = ref
		if err := w.Status().Update(ctx, op); err != nil {
			return err
		}
	}
	if !controllerutil.RemoveFinalizer(op, dv1.RecordFinalizer) {
		return nil
	}
	return w.Update(ctx, op)
}
