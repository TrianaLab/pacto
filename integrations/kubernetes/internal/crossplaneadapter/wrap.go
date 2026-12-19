/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// A wrapped workload ran before Pacto: its offering's composition renders
// the Helm Release or the Objects it runs as, observe only, each annotated
// AnnotationWrapPhase observe. The adapter compares what they would apply
// with what runs and reports it; it moves the workload to managed only on a
// provision update whose Wrap is manage, by annotating the composite
// WrapManaged, which the composition copies to each composed resource's
// annotation and managementPolicies (never Delete, so a delete orphans),
// and the relation wrapped, since ownership moved to Pacto.
const (
	AnnotationWrapPhase = block.AnnotationWrapPhase
	WrapObserve         = "observe"
	WrapManaged         = "managed"
)

// The annotations that let the adapter report about an object between
// intents: the consumer revision and the offering reference that wrote it.
const (
	AnnotationRevision    = "pacto.trianalab.io/revision"
	AnnotationOfferingRef = "pacto.trianalab.io/offering-ref"
)

// wrapMatches is how many reads in a row must find the render equal to what
// runs before the report says ready-to-manage.
const wrapMatches = 3

// wrapReportEvery is how often an unchanged wrap state, or an unchanged
// applied object, is reported again, so its report never goes stale and the
// adapter never reads as stopped (fleet.DefaultAdapterSilence).
const wrapReportEvery = time.Hour

// compositionResourceName is the annotation Crossplane sets on a composed
// resource: the name of its entry in the composition.
const compositionResourceName = "crossplane.io/composition-resource-name"

// wrapTrack is what the adapter remembers of one wrapped workload: the
// matches in a row and the state it last reported, and when.
type wrapTrack struct {
	matches int
	sig     string
	at      time.Time
}

// wrapState is what the composed resources of one composite say: whether
// any is wrapped, whether any is still observe-only, whether the provider
// observed every observe-only one, and where they differ from what runs.
// unobservable is an observe-only Helm Release, whose values its provider
// does not report; evidence is where its values differ from the ones the
// draft captured, evidence only.
type wrapState struct {
	wrapped, observing, observed bool
	unobservable                 bool
	diffs, evidence              []string
}

// observeWraps compares every observe-only wrapped workload the adapter
// wrote with what runs and reports it. A failed read is logged and read
// again on the next tick.
//
// ponytail: every XR the adapter labelled is read on every tick; watch them
// if a cluster holds more than a few hundred.
func (r *Runner) observeWraps(ctx context.Context) {
	xrds, err := r.xrds(ctx)
	if err != nil {
		r.Log.Error(err, "wrapped workloads not compared; retrying on the next tick")
		return
	}
	for i := range xrds {
		f, err := formOfXRD(&xrds[i])
		if err != nil || !slices.Equal(f.compositionRef, xrCompositionRef) || f.cluster {
			continue // a wrap composes from a namespaced XR only
		}
		list, err := r.Dynamic.Resource(f.gvr).List(ctx, metav1.ListOptions{LabelSelector: LabelService})
		if err != nil {
			r.Log.Error(err, "wrapped workloads not compared; retrying on the next tick", "kind", f.kind)
			continue
		}
		for j := range list.Items {
			r.observeWrap(ctx, &list.Items[j], f.kind)
		}
	}
}

// observeWrap compares one composite's wrapped workload with what runs and
// reports a change of state, or the same state once wrapReportEvery passed.
func (r *Runner) observeWrap(ctx context.Context, xr *unstructured.Unstructured, kind string) {
	key := xr.GetNamespace() + "/" + xr.GetName()
	st, err := r.wrapState(ctx, xr, r.schemaOf(ctx, xr))
	if err != nil {
		r.Log.Error(err, "wrapped workload not compared; retrying on the next tick", "resource", key)
		return
	}
	if !st.observing || !st.observed {
		delete(r.wraps, key) // managed, no wrap, or nothing observed yet: the count starts again
		return
	}
	if r.wraps == nil {
		r.wraps = map[string]*wrapTrack{}
	}
	t := r.wraps[key]
	if t == nil {
		t = &wrapTrack{}
		r.wraps[key] = t
	}
	o := outcome{phase: Phase(xr), ref: fleet.ManagedObjectRef(kind, xr.GetNamespace(), xr.GetName()), wrap: evidence.WrapObserve, mismatches: st.diffs}
	t.matches++
	switch {
	case len(st.diffs) > 0:
		t.matches = 0
		r.Log.Info("the wrapped workload stays observe-only: managing it would change what runs",
			"code", finding.CodeWrapWouldChangeWorkload, "resource", key, "paths", st.diffs)
	case st.unobservable:
		// A Helm release never reads ready on its own: a person decides,
		// shown where the render differs from the values the draft captured.
		t.matches = 0
		o.wrap, o.mismatches = evidence.WrapValuesUnobservable, st.evidence
	case t.matches >= wrapMatches:
		o.wrap = evidence.WrapReadyToManage
	}
	sig := o.wrap + " " + strings.Join(st.diffs, ",")
	if sig == t.sig && r.now().Sub(t.at) < wrapReportEvery {
		return
	}
	t.sig, t.at = sig, r.now()
	p, c := wrapContext(xr)
	r.report(p, c, o)
}

// wrapContext is the intent and change a report about xr names, read from
// the labels and annotations the adapter wrote on it: whether it produces a
// cluster too, so a report again names the cluster as the first one did.
func wrapContext(xr *unstructured.Unstructured) (delivery.ProvisionIntent, delivery.ProvisionIntentChange) {
	labels, ann := xr.GetLabels(), xr.GetAnnotations()
	seq, _ := strconv.ParseInt(ann[AnnotationIntentSeq], 10, 64)
	repo, digest := contract.SplitOCIDigest(ann[AnnotationOfferingRef])
	return delivery.ProvisionIntent{Seq: seq, Revision: ann[AnnotationRevision], Environment: labels[LabelEnvironment]},
		delivery.ProvisionIntentChange{ProvisionChange: delivery.ProvisionChange{Configuration: labels[LabelConfiguration],
			Offering: labels[LabelOffering], OfferingRepository: repo, OfferingDigest: digest, Produces: ann[envoffering.AnnotationProduces],
			Namespace: xr.GetNamespace(), Name: xr.GetName()}}
}

// schemaOf is the schema of the offering xr renders, empty when the adapter
// cannot read it: the compare lists paths only either way, and a Helm
// release then names no evidence.
func (r *Runner) schemaOf(ctx context.Context, xr *unstructured.Unstructured) offeringSchema {
	_, c := wrapContext(xr)
	if c.OfferingDigest == "" {
		return offeringSchema{}
	}
	sch, why, err := r.offering(ctx, c)
	if why != "" || err != nil {
		return offeringSchema{}
	}
	return sch
}

// mayManage says why the wrapped workload of existing (Writable checked it
// exists and is the adapter's) may not move to managed: it is no wrapped
// workload, the provider has not observed it, or
// its render differs from what runs (WrapWouldChangeWorkload), or it is a
// Helm release whose render differs from the values its draft captured
// (WrapValuesUnobservable): a person confirmed values Pacto cannot read,
// never values that differ from the draft. One already managed may.
func (r *Runner) mayManage(ctx context.Context, existing *unstructured.Unstructured, kind string, sch offeringSchema) (string, error) {
	st, err := r.wrapState(ctx, existing, sch)
	switch {
	case err != nil:
		return "", err
	case !st.wrapped:
		return "the object is no wrapped workload", nil
	case !st.observing:
		return "", nil
	case !st.observed:
		return "the provider has not observed the wrapped workload yet; it stays observe-only", nil
	case len(st.diffs) > 0:
		r.Log.Info("the wrapped workload stays observe-only: managing it would change what runs", "code", finding.CodeWrapWouldChangeWorkload,
			"resource", fleet.ManagedObjectRef(kind, existing.GetNamespace(), existing.GetName()), "paths", st.diffs)
		return string(finding.CodeWrapWouldChangeWorkload) + ": managing it would change " + strings.Join(st.diffs, ", ") + "; it stays observe-only", nil
	case st.unobservable && len(st.evidence) > 0:
		return string(finding.CodeWrapValuesUnobservable) + ": the values it renders differ from the ones captured at draft at " +
			strings.Join(st.evidence, ", ") + "; it stays observe-only", nil
	}
	return "", nil
}

// wrapped reports whether xr composes a wrapped workload, observe-only or
// managed.
func (r *Runner) wrapped(ctx context.Context, xr *unstructured.Unstructured) (bool, error) {
	st, err := r.wrapState(ctx, xr, offeringSchema{})
	return st.wrapped, err
}

// wrapComposes is the group of each kind a wrap composes: the namespaced
// Helm Release and Kubernetes Object, the only composed kinds the adapter
// may read (templates/idp/crossplane-adapter-rbac.yaml).
var wrapComposes = map[string]string{"Release": "helm.m.crossplane.io", "Object": "kubernetes.m.crossplane.io"}

// wrapState reads the composed resources xr references that a wrap can
// compose; any other kind (a ConfigMap an offering composes directly) is
// never a wrap and is not read. One not created yet was never compared with
// what runs, so the wrap is not observed in whole; any other failed read is
// an error.
func (r *Runner) wrapState(ctx context.Context, xr *unstructured.Unstructured, sch offeringSchema) (wrapState, error) {
	refs, _, _ := unstructured.NestedSlice(xr.Object, "spec", "crossplane", "resourceRefs")
	st := wrapState{observed: true}
	for _, ref := range refs {
		m, _ := ref.(map[string]any)
		apiVersion, _ := m["apiVersion"].(string)
		kind, _ := m["kind"].(string)
		name, _ := m["name"].(string)
		gv, err := schema.ParseGroupVersion(apiVersion)
		if group, ok := wrapComposes[kind]; err != nil || name == "" || !ok || group != gv.Group {
			continue
		}
		u, err := r.Dynamic.Resource(gv.WithResource(strings.ToLower(kind)+"s")).Namespace(xr.GetNamespace()).Get(ctx, name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			st.observed = false
			continue
		}
		if err != nil {
			return wrapState{}, err
		}
		phase, ok := u.GetAnnotations()[AnnotationWrapPhase]
		st.wrapped = st.wrapped || ok
		if phase != WrapObserve {
			continue
		}
		st.observing = true
		diffs, observed := ComposedDiff(u, sch.sensitive)
		st.observed = st.observed && observed
		st.diffs = append(st.diffs, diffs...)
		if kind == "Release" {
			values, _, _ := unstructured.NestedMap(u.Object, "spec", "forProvider", "values")
			st.unobservable, st.evidence = true, append(st.evidence, DraftEvidence(values, sch.doc, sch.sensitive)...)
		}
	}
	slices.Sort(st.diffs)
	st.diffs = st.diffs[:min(len(st.diffs), evidence.MaxProvisionMismatches)]
	slices.Sort(st.evidence)
	st.evidence = st.evidence[:min(len(st.evidence), evidence.MaxProvisionMismatches)]
	return st, nil
}

// ComposedDiff is where one composed resource of a wrap would change what
// runs, in the wrap's choice paths, and false when its provider has not
// observed what runs yet. An Object compares the manifest it would apply
// with the one its provider observed, each path under its composition
// entry's name. A Release's provider reports no values, and while it is
// observe-only it reads synced whatever they are, so its values are never
// compared here (wrapState reads them as unobservable): a chart version
// other than the deployed one is chart.version, and a release that is not
// deployed is values. Any other kind is never observed, so it never reads
// ready.
func ComposedDiff(u *unstructured.Unstructured, sensitive map[string]bool) ([]string, bool) {
	switch u.GetKind() {
	case "Object":
		running, ok, _ := unstructured.NestedMap(u.Object, "status", "atProvider", "manifest")
		if !ok {
			return nil, false
		}
		rendered, _, _ := unstructured.NestedMap(u.Object, "spec", "forProvider", "manifest")
		entry := u.GetAnnotations()[compositionResourceName]
		var out []string
		for _, p := range WrapDiff(rendered, running, scoped(sensitive, entry+".")) {
			out = append(out, cleanPath(entry+"."+p))
		}
		return out, true
	case "Release":
		state, _, _ := unstructured.NestedString(u.Object, "status", "atProvider", "state")
		if state == "" {
			return nil, false
		}
		var out []string
		want, _, _ := unstructured.NestedString(u.Object, "spec", "forProvider", "chart", "version")
		got, _, _ := unstructured.NestedString(u.Object, "status", "atProvider", "version")
		if want != got {
			out = append(out, "chart.version")
		}
		if state != "deployed" {
			out = append(out, "values")
		}
		return out, true
	}
	return nil, false
}

// DraftEvidence is the dot paths, sorted and at most
// evidence.MaxProvisionMismatches, where values, what a wrapped Helm release
// renders, differ from the defaults of doc, the offering's schema, which
// hold the values the draft captured from what ran: each choice's parameter
// sits at the values path it sets. It is evidence captured at draft, never a
// verdict on what runs now. The class and the Secret references are no
// captured value, and a path sensitive marks is skipped; with no schema it
// names nothing.
func DraftEvidence(values, doc map[string]any, sensitive map[string]bool) []string {
	var out []string
	props, _ := doc["properties"].(map[string]any)
	props = maps.Clone(props)
	delete(props, schemax.ClassProperty)
	delete(props, wrapSecretsProperty)
	draftEvidence("", values, props, sensitive, &out)
	slices.Sort(out)
	return out[:min(len(out), evidence.MaxProvisionMismatches)]
}

// wrapSecretsProperty is the parameter a wrap takes its Secret references
// under (pkg/wrapgen).
const wrapSecretsProperty = "secrets"

func draftEvidence(prefix string, values, props map[string]any, sensitive map[string]bool, out *[]string) {
	for k, n := range props {
		node, _ := n.(map[string]any)
		path := prefix + k
		if sensitive[path] {
			continue
		}
		if d, ok := node["default"]; ok {
			if v, found := values[k]; !found || !jsonEqual(v, d) {
				*out = append(*out, cleanPath(path))
			}
			continue
		}
		if sub, ok := node["properties"].(map[string]any); ok {
			child, _ := values[k].(map[string]any)
			draftEvidence(path+".", child, sub, sensitive, out)
		}
	}
}

// scoped is the paths of sensitive under prefix, the prefix removed.
func scoped(sensitive map[string]bool, prefix string) map[string]bool {
	out := map[string]bool{}
	for p := range sensitive {
		if rest, ok := strings.CutPrefix(p, prefix); ok {
			out[rest] = true
		}
	}
	return out
}
