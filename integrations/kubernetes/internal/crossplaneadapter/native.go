package crossplaneadapter

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/dynamicinformer"
	"k8s.io/client-go/tools/cache"

	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/ucond"
)

// The labels Crossplane gives every object a composite composes: the
// composite's name and, for a v1 claim, the claim's namespace and name.
const (
	labelComposite      = "crossplane.io/composite"
	labelClaimName      = "crossplane.io/claim-name"
	labelClaimNamespace = "crossplane.io/claim-namespace"
)

// byComposite is the informer index of a composed object by the composite
// or claim it belongs to (compositeKeys).
const byComposite = "composite"

// nativeKind is one native kind a provisioning report names the composed
// objects of, with the one condition each reports.
type nativeKind struct {
	gvr  schema.GroupVersionResource
	kind string
}

// nativeKinds are the native kinds the adapter watches, in report order.
var nativeKinds = []nativeKind{
	{schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "gateways"}, "Gateway"},
	{schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "httproutes"}, "HTTPRoute"},
	{schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "grpcroutes"}, "GRPCRoute"},
	{schema.GroupVersionResource{Group: "networking.k8s.io", Version: "v1", Resource: "networkpolicies"}, "NetworkPolicy"},
	{schema.GroupVersionResource{Group: "cert-manager.io", Version: "v1", Resource: "certificates"}, "Certificate"},
	{schema.GroupVersionResource{Group: "externaldns.k8s.io", Version: "v1alpha1", Resource: "dnsendpoints"}, "DNSEndpoint"},
}

// enforcingCNIs are the DaemonSets (namespace/name) of the CNIs known to
// enforce NetworkPolicies: one present lets a NetworkPolicy read Enforced.
var enforcingCNIs = [][2]string{{"kube-system", "cilium"}, {"kube-system", "calico-node"}, {"calico-system", "calico-node"}}

var daemonSets = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "daemonsets"}

// watchNatives starts an informer, until ctx ends, for each native kind the
// cluster serves and none watches yet: it lists once and then watches only
// composed objects (those Crossplane labels with their composite). A kind
// whose CRD is absent is skipped and asked for again on the next tick, so a
// cluster without Gateway API or cert-manager runs as before. Each event
// wakes the runner, so a status change is reported without waiting a tick.
func (r *Runner) watchNatives(ctx context.Context) {
	if r.Discovery == nil {
		return
	}
	if r.natives == nil {
		r.natives = map[string]cache.Indexer{}
	}
	served := map[string][]metav1.APIResource{}
	for _, k := range nativeKinds {
		if r.natives[k.kind] != nil {
			continue
		}
		gv := k.gvr.GroupVersion().String()
		if _, asked := served[gv]; !asked {
			list, err := r.Discovery.ServerResourcesForGroupVersion(gv)
			served[gv] = []metav1.APIResource{}
			if err == nil {
				served[gv] = list.APIResources
			}
		}
		if !slices.ContainsFunc(served[gv], func(a metav1.APIResource) bool { return a.Name == k.gvr.Resource }) {
			continue
		}
		inf := dynamicinformer.NewFilteredDynamicInformer(r.Dynamic, k.gvr, metav1.NamespaceAll, 0,
			cache.Indexers{byComposite: compositeKeys}, func(o *metav1.ListOptions) { o.LabelSelector = labelComposite })
		_, _ = inf.Informer().AddEventHandler(cache.ResourceEventHandlerFuncs{ // ponytail: a handler added before Run never fails
			AddFunc: func(any) { r.poke() }, UpdateFunc: func(any, any) { r.poke() }, DeleteFunc: func(any) { r.poke() }})
		go inf.Informer().RunWithContext(ctx)
		r.natives[k.kind] = inf.Informer().GetIndexer()
	}
}

// poke wakes the runner's loop; a wake already pending covers this one.
func (r *Runner) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// compositeKeys indexes a composed object by the composite of its namespace
// and, for a v1 claim's, by the claim.
func compositeKeys(obj any) ([]string, error) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok {
		return nil, nil
	}
	l := u.GetLabels()
	var keys []string
	if c := l[labelComposite]; c != "" {
		keys = append(keys, "xr/"+u.GetNamespace()+"/"+c)
	}
	if n := l[labelClaimName]; n != "" {
		keys = append(keys, "claim/"+l[labelClaimNamespace]+"/"+n)
	}
	return keys, nil
}

// objectsOf is the composite or claim obj itself, Ready, and every native
// object composed for it the informers hold, each with its one condition,
// sorted by kind then name and cut to evidence.MaxProvisionObjects. A
// NetworkPolicy reads Enforced True only when enforcing says a CNI that
// enforces policies runs; enforcing is asked only when one is composed.
func (r *Runner) objectsOf(obj *unstructured.Unstructured, enforcing func() bool) []evidence.ProvisionedObject {
	out := []evidence.ProvisionedObject{nativeObject("Claim", obj, conditionOf(obj, "Ready"))}
	for _, k := range nativeKinds {
		idx := r.natives[k.kind]
		if idx == nil {
			continue
		}
		seen := map[string]bool{}
		for _, key := range []string{"xr/" + obj.GetNamespace() + "/" + obj.GetName(), "claim/" + obj.GetNamespace() + "/" + obj.GetName()} {
			items, _ := idx.ByIndex(byComposite, key) // ponytail: the index is registered with the informer
			for _, it := range items {
				u := it.(*unstructured.Unstructured)
				if seen[u.GetNamespace()+"/"+u.GetName()] {
					continue
				}
				seen[u.GetNamespace()+"/"+u.GetName()] = true
				out = append(out, nativeObject(k.kind, u, nativeCondition(k.kind, u, enforcing)))
			}
		}
	}
	slices.SortStableFunc(out[1:], func(a, b evidence.ProvisionedObject) int {
		return cmp.Or(cmp.Compare(kindOrder(a.Kind), kindOrder(b.Kind)), cmp.Compare(a.Name, b.Name))
	})
	return out[:min(len(out), evidence.MaxProvisionObjects)]
}

// kindOrder is kind's place in nativeKinds.
func kindOrder(kind string) int {
	return slices.IndexFunc(nativeKinds, func(k nativeKind) bool { return k.kind == kind })
}

// condition is one reported condition and its status.
type condition struct {
	name   evidence.ProvisionedCondition
	status evidence.ProvisionedConditionStatus
}

// nativeObject is u as a reported object of kind with c.
func nativeObject(kind string, u *unstructured.Unstructured, c condition) evidence.ProvisionedObject {
	spec, _ := json.Marshal(u.Object["spec"]) // ponytail: an object read from the API server always encodes
	sum := sha256.Sum256(spec)
	name := u.GetName()
	if ns := u.GetNamespace(); ns != "" {
		name = ns + "/" + name
	}
	return evidence.ProvisionedObject{Kind: kind, Name: name, Hash: "sha256:" + hex.EncodeToString(sum[:]),
		Condition: c.name, Status: c.status}
}

// nativeCondition is the one condition of a composed object of kind.
func nativeCondition(kind string, u *unstructured.Unstructured, enforcing func() bool) condition {
	switch kind {
	case "Gateway":
		return conditionOf(u, "Programmed")
	case "HTTPRoute", "GRPCRoute":
		if c := routeCondition(u, evidence.ConditionAccepted); c.status != evidence.ConditionTrue {
			return c
		}
		return routeCondition(u, evidence.ConditionResolvedRefs)
	case "NetworkPolicy":
		if enforcing() {
			return condition{evidence.ConditionEnforced, evidence.ConditionTrue}
		}
		return condition{evidence.ConditionEnforced, evidence.ConditionUnknown}
	case "DNSEndpoint":
		return dnsSynced(u)
	}
	return conditionOf(u, "Ready") // Certificate
}

// conditionOf is u's status condition name: its status when it speaks of
// the current spec, Unknown when it is absent, stale or not a Kubernetes
// status.
func conditionOf(u *unstructured.Unstructured, name evidence.ProvisionedCondition) condition {
	c, ok := ucond.ByType(u.Object)[string(name)]
	if !ok || !c.Current {
		return condition{name, evidence.ConditionUnknown}
	}
	return condition{name, conditionStatus(c.Status)}
}

// conditionStatus is s as a reported status, Unknown when it is none of
// True and False.
func conditionStatus(s string) evidence.ProvisionedConditionStatus {
	if s == string(evidence.ConditionTrue) || s == string(evidence.ConditionFalse) {
		return evidence.ProvisionedConditionStatus(s)
	}
	return evidence.ConditionUnknown
}

// routeCondition is a route's condition name over every parent it names:
// False when one parent says False, True when every parent says True,
// Unknown otherwise (no parent yet included).
func routeCondition(u *unstructured.Unstructured, name evidence.ProvisionedCondition) condition {
	parents, _, _ := unstructured.NestedSlice(u.Object, "status", "parents")
	all := len(parents) > 0
	for _, p := range parents {
		m, _ := p.(map[string]any)
		switch conditionOf(&unstructured.Unstructured{Object: map[string]any{"status": m}}, name).status {
		case evidence.ConditionFalse:
			return condition{name, evidence.ConditionFalse}
		case evidence.ConditionUnknown:
			all = false
		}
	}
	if all {
		return condition{name, evidence.ConditionTrue}
	}
	return condition{name, evidence.ConditionUnknown}
}

// dnsSynced is a DNSEndpoint's Synced: external-dns writes no condition, so
// it reads True once status.observedGeneration reached metadata.generation,
// False while it is behind and Unknown before external-dns wrote one.
func dnsSynced(u *unstructured.Unstructured) condition {
	gen, ok, _ := unstructured.NestedInt64(u.Object, "status", "observedGeneration")
	switch {
	case !ok:
		return condition{evidence.ConditionSynced, evidence.ConditionUnknown}
	case gen >= u.GetGeneration():
		return condition{evidence.ConditionSynced, evidence.ConditionTrue}
	}
	return condition{evidence.ConditionSynced, evidence.ConditionFalse}
}

// cniEnforces reports whether one of enforcingCNIs runs: a DaemonSet the
// adapter may not read, or none found, is no evidence and reads false.
func (r *Runner) cniEnforces(ctx context.Context) bool {
	for _, d := range enforcingCNIs {
		if _, err := r.Dynamic.Resource(daemonSets).Namespace(d[0]).Get(ctx, d[1], metav1.GetOptions{}); err == nil {
			return true
		}
	}
	return false
}
