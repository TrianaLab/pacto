/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package changerecorder is the change recorder: the handler of a
// record-only validating admission webhook the chart installs on every
// cluster Pacto manages, and the queue behind it. Every write the webhook
// sees that did not come from Pacto's own controllers, and is not cluster
// machinery or high-churn noise, becomes a signed outside-plan record
// (delivery.OutsidePlan) on the cluster's stream in <registry>/pacto-targets,
// the registry every cluster already pushes its records to, where the hub's
// Audit log reads it. A later read of the object marks the record applied.
//
// Admission always allows and returns at once: the handler only puts the
// request on a bounded queue, and a full queue drops the write and counts
// it, so a slow registry never slows a write. A registry that cannot be
// reached keeps a bounded buffer and, once it is reached again, a record
// saying the records were delayed goes first.
package changerecorder

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus"
	"gopkg.in/yaml.v3"
	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/metadata"
	"oras.land/oras-go/v2/registry/remote"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/agentaccess"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
)

// Path is where the webhook is served.
const Path = "/record-change"

const (
	// DefaultQueue bounds the writes waiting to be recorded.
	DefaultQueue = 4096
	// DefaultBuffer bounds the records kept while the registry cannot be
	// reached.
	DefaultBuffer = 10000
	// checkAfter is how long after a write the object is read back, then
	// again every checkEvery for as long as checkFor.
	checkAfter = 5 * time.Second
	checkEvery = 10 * time.Second
	checkFor   = time.Minute
	// maxChecks bounds the objects waiting to be read back.
	maxChecks = 1000
	// retryEvery is how often a buffer is offered to the registry again.
	retryEvery = 30 * time.Second
	// cacheFor is how long a grant or a namespace's environment is reused.
	cacheFor = time.Minute
)

var (
	recordedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "pacto_change_recorder_records_total",
		Help: "Outside-plan records written to the registry, by outcome."}, []string{"outcome"})
	droppedTotal = prometheus.NewCounter(prometheus.CounterOpts{Name: "pacto_change_recorder_dropped_total",
		Help: "Writes seen but not recorded: the queue was full, or the buffer while the registry could not be reached."})
	bufferedGauge = prometheus.NewGauge(prometheus.GaugeOpts{Name: "pacto_change_recorder_buffered",
		Help: "Records kept while the registry cannot be reached."})
)

func init() { metrics.Registry.MustRegister(recordedTotal, droppedTotal, bufferedGauge) }

// Recorder records writes made outside a plan. Handle is the webhook;
// Start runs the queue, on every replica.
type Recorder struct {
	// Cluster and ClusterName name this cluster in every record.
	Cluster, ClusterName string
	// Signer signs records with the installation key.
	Signer delivery.Signer
	// Push writes a signed record and returns where it is.
	Push func(ctx context.Context, bundle []byte, p delivery.OutsidePlan) (string, error)
	// Reader reads the agent-access state and the Stages, uncached.
	Reader client.Reader
	// Namespace and Deployment name the operator: the applied agent-access
	// grant is in <Deployment>-agent-access.
	Namespace, Deployment string
	// Own are the namespaces whose service accounts are Pacto's own
	// controllers, whose writes have their own records.
	Own []string
	// Metadata reads an object back to mark its record applied; nil marks
	// none.
	Metadata metadata.Interface
	// Mapper names the workload kind of a scale write; nil names its
	// resource.
	Mapper meta.RESTMapper
	// Policy tells agents from people.
	Policy delivery.ClassPolicy
	// Queue and Buffer bound the queue and the buffer; zero is the default.
	Queue, Buffer int
	Now           func() time.Time
	Log           logr.Logger

	once  sync.Once
	queue chan change

	dropped      atomic.Int64
	droppedSince atomic.Int64 // unix seconds of the first drop not yet recorded

	// The rest belongs to Start's goroutine.
	buffer       []pending
	delayedSince time.Time
	retried      time.Time
	checks       []check
	grants       cached[grant]
	envs         map[string]cached[string]
}

// change is one write admission saw.
type change struct {
	req admission.Request
	at  time.Time
}

// pending is a signed record the registry has not taken yet.
type pending struct {
	p      delivery.OutsidePlan
	bundle []byte
	check  *check
}

// check is an object to read back: applied once it shows the write.
type check struct {
	p     delivery.OutsidePlan
	gvr   schema.GroupVersionResource
	oldRV string
	at    time.Time
	due   time.Time
}

type grant struct {
	identities []string
	person     string
}

type cached[T any] struct {
	v  T
	at time.Time
}

func (r *Recorder) q() chan change {
	r.once.Do(func() { r.queue = make(chan change, cmp.Or(r.Queue, DefaultQueue)) })
	return r.queue
}

// Handle always allows. A write worth recording goes on the queue, or is
// dropped and counted when the queue is full; it never waits.
func (r *Recorder) Handle(_ context.Context, req admission.Request) admission.Response {
	if !r.noise(req) {
		select {
		case r.q() <- change{req: req, at: r.Now()}:
		default:
			r.drop(1)
		}
	}
	return admission.Allowed("")
}

func (r *Recorder) drop(n int64) {
	r.droppedSince.CompareAndSwap(0, r.Now().Unix())
	r.dropped.Add(n)
	droppedTotal.Add(float64(n))
}

// noiseResources are the group/resource pairs, "*" for a whole group,
// that change too often and too little to record.
var noiseResources = map[string]bool{"/events": true, "events.k8s.io/*": true, "coordination.k8s.io/leases": true,
	"authentication.k8s.io/*": true, "authorization.k8s.io/*": true}

// systemNamespaces hold the cluster's own machinery.
var systemNamespaces = []string{"kube-system", "kube-public", "kube-node-lease"}

// noise reports whether req is not worth a record: a dry run, high-churn
// noise, a write in a system namespace, cluster machinery or Pacto's own
// controllers. The chart's matchConditions keep the same out before they
// reach the webhook; this is the same rule where the request lands.
func (r *Recorder) noise(req admission.Request) bool {
	u := req.UserInfo.Username
	switch {
	case req.DryRun != nil && *req.DryRun,
		noiseResources[req.Resource.Group+"/"+req.Resource.Resource], noiseResources[req.Resource.Group+"/*"],
		slices.Contains(systemNamespaces, req.Namespace),
		strings.HasPrefix(u, "system:node:"), strings.HasPrefix(u, "system:serviceaccount:kube-system:"),
		u == "system:kube-controller-manager", u == "system:kube-scheduler", u == "system:apiserver":
		return true
	}
	return slices.ContainsFunc(r.Own, func(ns string) bool { return strings.HasPrefix(u, "system:serviceaccount:"+ns+":") })
}

// NeedLeaderElection is false: every replica serves the webhook and
// records what it was sent.
func (r *Recorder) NeedLeaderElection() bool { return false }

// Start records what the queue holds until ctx ends.
func (r *Recorder) Start(ctx context.Context) error {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case c := <-r.q():
			r.record(ctx, c)
		case <-tick.C:
			r.flush(ctx)
			r.readBack(ctx)
		}
	}
}

// record writes the attempted record of c. An update that changes no
// field but the apiserver's bookkeeping or status, such as a GitOps tool
// applying what is already there, changes nothing and is not recorded.
func (r *Recorder) record(ctx context.Context, c change) {
	p := r.outsidePlan(ctx, c)
	if p.Operation == string(admissionv1.Update) && c.req.SubResource == "" && len(p.Fields) == 0 {
		return
	}
	r.write(ctx, p, r.checkOf(c, p))
}

// outsidePlan is the attempted record of c.
func (r *Recorder) outsidePlan(ctx context.Context, c change) delivery.OutsidePlan {
	req := c.req
	p := delivery.OutsidePlan{Cluster: r.Cluster, ClusterName: r.ClusterName, Outcome: delivery.OutsidePlanAttempted,
		At: c.at.UTC().Format(time.RFC3339), User: req.UserInfo.Username, Operation: string(req.Operation),
		Group: req.Kind.Group, Kind: req.Kind.Kind, Namespace: req.Namespace, Name: req.Name}
	class := r.Policy.Classify(delivery.Identity{User: req.UserInfo.Username, Groups: req.UserInfo.Groups})
	p.Agent = class == delivery.ClassAgent
	if p.Agent {
		p.OnBehalfOf = r.grantedFor(ctx, p.User)
	}
	obj := objectMeta(req.Object.Raw)
	if req.Operation == admissionv1.Delete || len(req.Object.Raw) == 0 {
		obj = objectMeta(req.OldObject.Raw)
	}
	if p.Name == "" {
		p.Name = cmp.Or(obj.Name, obj.GenerateName+"*")
	}
	switch {
	case req.Operation == admissionv1.Connect && req.SubResource != "":
		p.Group, p.Kind, p.Fields = req.Resource.Group, "Pod", []string{req.SubResource}
	case req.Operation == admissionv1.Update:
		p.Fields, p.More = delivery.ChangedFields(req.OldObject.Raw, req.Object.Raw)
	}
	if req.SubResource == "scale" {
		// kubectl scale writes the Scale of a workload: the record names
		// the workload, whose labels the Scale does not carry.
		p.Group, p.Kind = req.Resource.Group, r.kindOf(req.Resource)
		obj.Labels = r.labelsOf(ctx, req)
	}
	if p.Kind == "Namespace" && p.Group == "" {
		p.Namespace = "" // the apiserver names a Namespace's own namespace after it
	}
	p.Environment = cmp.Or(obj.Labels[fleet.TargetEnvironmentLabel], obj.Labels[block.LabelEnvironment], r.environment(ctx, req.Namespace))
	return p
}

// objectMeta is the metadata of the JSON object raw, empty when it is none.
func objectMeta(raw []byte) metav1.ObjectMeta {
	var o struct {
		Metadata metav1.ObjectMeta `json:"metadata"`
	}
	_ = json.Unmarshal(raw, &o) // a write admission let through is an object, or nothing
	return o.Metadata
}

// checkOf is the read-back of c's object, nil for a write that cannot be
// read back.
func (r *Recorder) checkOf(c change, p delivery.OutsidePlan) *check {
	if r.Metadata == nil || c.req.SubResource != "" && c.req.SubResource != "scale" || p.Name == "" || strings.HasSuffix(p.Name, "*") {
		return nil
	}
	gvr := schema.GroupVersionResource{Group: c.req.Resource.Group, Version: c.req.Resource.Version, Resource: c.req.Resource.Resource}
	return &check{p: p, gvr: gvr, oldRV: objectMeta(c.req.OldObject.Raw).ResourceVersion, at: c.at, due: c.at.Add(checkAfter)}
}

// labelsOf are the labels of the object req writes a subresource of, nil
// when it cannot be read.
func (r *Recorder) labelsOf(ctx context.Context, req admission.Request) map[string]string {
	if r.Metadata == nil {
		return nil
	}
	gvr := schema.GroupVersionResource{Group: req.Resource.Group, Version: req.Resource.Version, Resource: req.Resource.Resource}
	o, err := r.Metadata.Resource(gvr).Namespace(req.Namespace).Get(ctx, req.Name, metav1.GetOptions{})
	if err != nil {
		return nil
	}
	return o.Labels
}

// kindOf is the kind the Mapper names for res, else its resource name.
func (r *Recorder) kindOf(res metav1.GroupVersionResource) string {
	if r.Mapper != nil {
		if gvk, err := r.Mapper.KindFor(schema.GroupVersionResource{Group: res.Group, Version: res.Version, Resource: res.Resource}); err == nil {
			return gvk.Kind
		}
	}
	return res.Resource
}

// grantedFor is the person the applied agent-access grant was published
// for when it names user, else "".
func (r *Recorder) grantedFor(ctx context.Context, user string) string {
	if r.Reader == nil || r.Deployment == "" {
		return ""
	}
	if r.Now().Sub(r.grants.at) > cacheFor {
		g := grant{}
		cm := &corev1.ConfigMap{}
		if err := r.Reader.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: r.Deployment + "-agent-access"}, cm); err == nil {
			var v struct {
				Identities []string `yaml:"identities"`
			}
			_ = yaml.Unmarshal([]byte(cm.Data[settings.ValuesKey]), &v) // only the agent-access reconciler writes it
			g = grant{identities: v.Identities, person: cm.Data[agentaccess.ForKey]}
		}
		r.grants = cached[grant]{v: g, at: r.Now()}
	}
	if slices.Contains(r.grants.v.identities, user) {
		return r.grants.v.person
	}
	return ""
}

// environment is the one environment the Stages in namespace deliver to,
// "" when there are none, several or they cannot be read.
func (r *Recorder) environment(ctx context.Context, namespace string) string {
	if r.Reader == nil || namespace == "" {
		return ""
	}
	if c, ok := r.envs[namespace]; ok && r.Now().Sub(c.at) <= cacheFor {
		return c.v
	}
	env := ""
	list := &dv1.StageList{}
	if err := r.Reader.List(ctx, list, client.InNamespace(namespace)); err == nil {
		var all []string
		for _, s := range list.Items {
			all = append(all, s.Spec.Environment)
		}
		slices.Sort(all)
		if all = slices.Compact(all); len(all) == 1 {
			env = all[0]
		}
	}
	if r.envs == nil || len(r.envs) > 10000 {
		r.envs = map[string]cached[string]{} // ponytail: a full reset bounds it; an LRU when namespaces churn
	}
	r.envs[namespace] = cached[string]{v: env, at: r.Now()}
	return env
}

// write signs p and pushes it, keeping it in the buffer when the registry
// cannot be reached or records wait there already, so they stay in order.
func (r *Recorder) write(ctx context.Context, p delivery.OutsidePlan, chk *check) {
	bundle, err := delivery.SignOutsidePlan(ctx, r.Signer, p)
	if err != nil {
		r.Log.Error(err, "A change was not recorded: signing failed", "object", p.Object())
		r.drop(1)
		return
	}
	if len(r.buffer) == 0 && r.push(ctx, pending{p: p, bundle: bundle, check: chk}) {
		return
	}
	r.keep(pending{p: p, bundle: bundle, check: chk})
}

// push writes one record and starts its read-back.
func (r *Recorder) push(ctx context.Context, pd pending) bool {
	ref, err := r.Push(ctx, pd.bundle, pd.p)
	if err != nil {
		if r.delayedSince.IsZero() {
			r.Log.Error(err, "The registry cannot be reached: records are kept until it can", "cluster", cmp.Or(r.ClusterName, r.Cluster))
		}
		return false
	}
	recordedTotal.WithLabelValues(pd.p.Outcome).Inc()
	if pd.check != nil && len(r.checks) < maxChecks {
		c := *pd.check
		c.p.Attempted = ref
		r.checks = append(r.checks, c)
	}
	return true
}

// keep buffers pd, dropping the oldest and counting it when full.
func (r *Recorder) keep(pd pending) {
	if r.delayedSince.IsZero() {
		r.delayedSince = r.Now()
		r.retried = r.Now()
	}
	if len(r.buffer) >= cmp.Or(r.Buffer, DefaultBuffer) {
		r.buffer = r.buffer[1:]
		r.drop(1)
	}
	r.buffer = append(r.buffer, pd)
	bufferedGauge.Set(float64(len(r.buffer)))
}

// flush offers the buffer to the registry again, after a record saying
// the records were delayed, and records how many writes were dropped.
func (r *Recorder) flush(ctx context.Context) {
	if len(r.buffer) > 0 && r.Now().Sub(r.retried) >= retryEvery {
		r.retried = r.Now()
		d := r.summary(delivery.OutsidePlanDelayed, len(r.buffer), r.delayedSince)
		if bundle, err := delivery.SignOutsidePlan(ctx, r.Signer, d); err == nil && r.push(ctx, pending{p: d, bundle: bundle}) {
			n := 0
			for n < len(r.buffer) && r.push(ctx, r.buffer[n]) {
				n++
			}
			r.buffer = r.buffer[n:]
			if len(r.buffer) == 0 {
				r.buffer, r.delayedSince = nil, time.Time{}
			}
			bufferedGauge.Set(float64(len(r.buffer)))
		}
	}
	if n := r.dropped.Swap(0); n > 0 {
		since := time.Unix(r.droppedSince.Swap(0), 0)
		d := r.summary(delivery.OutsidePlanNotRecorded, int(n), since)
		bundle, err := delivery.SignOutsidePlan(ctx, r.Signer, d)
		if err != nil || len(r.buffer) > 0 || !r.push(ctx, pending{p: d, bundle: bundle}) {
			r.droppedSince.CompareAndSwap(0, since.Unix())
			r.dropped.Add(n) // said once the registry takes it
		}
	}
}

func (r *Recorder) summary(outcome string, n int, since time.Time) delivery.OutsidePlan {
	return delivery.OutsidePlan{Cluster: r.Cluster, ClusterName: r.ClusterName, Outcome: outcome, Count: n,
		At: r.Now().UTC().Format(time.RFC3339), Since: since.UTC().Format(time.RFC3339)}
}

// readBack reads each due object back and records it applied once it
// shows the write: created, updated past the version admission saw, or
// deleted. One that cannot be read (Pacto may not read every kind) or
// never shows it within checkFor stays attempted.
// ponytail: the reads run on the recording goroutine under the operator's
// client rate limit, so a burst of writes slows recording and fills the
// queue sooner; a reader goroutine of its own when that drops records.
func (r *Recorder) readBack(ctx context.Context) {
	if len(r.buffer) > 0 {
		return // the registry is out of reach
	}
	now := r.Now()
	keep := r.checks[:0]
	for _, c := range r.checks {
		if now.Before(c.due) {
			keep = append(keep, c)
			continue
		}
		applied, known := r.applied(ctx, c)
		switch {
		case applied:
			p := c.p
			p.Outcome, p.At = delivery.OutsidePlanApplied, now.UTC().Format(time.RFC3339)
			r.write(ctx, p, nil)
		case known && now.Sub(c.at) < checkFor:
			c.due = now.Add(checkEvery)
			keep = append(keep, c)
		}
	}
	r.checks = keep
}

// applied reports whether the object of c shows its write, and whether
// that could be told.
func (r *Recorder) applied(ctx context.Context, c check) (bool, bool) {
	ri := r.Metadata.Resource(c.gvr)
	var get metadata.ResourceInterface = ri
	if c.p.Namespace != "" {
		get = ri.Namespace(c.p.Namespace)
	}
	o, err := get.Get(ctx, c.p.Name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return c.p.Operation == string(admissionv1.Delete), true
	case err != nil:
		return false, false
	case c.p.Operation == string(admissionv1.Delete):
		return o.DeletionTimestamp != nil, true
	case c.p.Operation == string(admissionv1.Create):
		return true, true
	}
	return o.ResourceVersion != c.oldRV, true
}

// PushTo is the Push of records to repo, the cluster's pacto-targets
// repository: it anchors the stream on the first push and again after a
// failure, in case the registry lost it. Only Start's goroutine calls it.
func PushTo(repo *remote.Repository) func(context.Context, []byte, delivery.OutsidePlan) (string, error) {
	var mode capabilities.ReferrersMode
	return func(ctx context.Context, bundle []byte, p delivery.OutsidePlan) (string, error) {
		if mode == "" {
			caps, err := deliveryrecord.EnsureAnchor(ctx, repo, delivery.OutsidePlanStream(p.Cluster))
			if err != nil {
				return "", err
			}
			mode = caps.Referrers
		}
		ref, err := deliveryrecord.PushOutsidePlan(ctx, repo, mode, bundle, p)
		if err != nil {
			mode = ""
		}
		return ref, err
	}
}
