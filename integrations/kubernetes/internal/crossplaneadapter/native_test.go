package crossplaneadapter

import (
	"context"
	"strconv"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	discoveryfake "k8s.io/client-go/discovery/fake"
	dynfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
	"k8s.io/client-go/tools/cache"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
)

// native is a composed object of kind in ns, labelled with labels, with
// status st and generation gen.
func native(kind, ns, name string, labels map[string]string, gen int64, st map[string]any) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"name": name}}}
	if st != nil {
		u.Object["status"] = st
	}
	for _, k := range nativeKinds {
		if k.kind == kind {
			u.SetAPIVersion(k.gvr.GroupVersion().String())
		}
	}
	u.SetKind(kind)
	u.SetNamespace(ns)
	u.SetName(name)
	u.SetLabels(labels)
	u.SetGeneration(gen)
	return u
}

func conds(kv ...string) map[string]any {
	var out []any
	for i := 0; i < len(kv); i += 2 {
		out = append(out, map[string]any{"type": kv[i], "status": kv[i+1]})
	}
	return map[string]any{"conditions": out}
}

func parents(ps ...map[string]any) map[string]any {
	out := make([]any, len(ps))
	for i, p := range ps {
		out[i] = p
	}
	return map[string]any{"parents": out}
}

// indexers are informer caches of every native kind holding objs.
func indexers(t *testing.T, objs ...*unstructured.Unstructured) map[string]cache.Indexer {
	t.Helper()
	out := map[string]cache.Indexer{}
	for _, k := range nativeKinds {
		out[k.kind] = cache.NewIndexer(cache.MetaNamespaceKeyFunc, cache.Indexers{byComposite: compositeKeys})
	}
	for _, o := range objs {
		must(t, out[o.GetKind()].Add(o))
	}
	return out
}

func TestObjectsOfReadsOneConditionPerObject(t *testing.T) {
	xr := map[string]string{labelComposite: "db"}
	claim := map[string]string{labelComposite: "db-x7k2", labelClaimName: "db", labelClaimNamespace: "team"}
	both := map[string]string{labelComposite: "db", labelClaimName: "db", labelClaimNamespace: "team"}
	r := &Runner{natives: indexers(t,
		native("Gateway", "team", "gw", xr, 1, conds("Programmed", "True")),
		native("HTTPRoute", "team", "r-refs", xr, 1, parents(conds("Accepted", "True", "ResolvedRefs", "False"))),
		native("HTTPRoute", "team", "r-none", xr, 1, nil),
		native("GRPCRoute", "team", "g-ok", claim, 1, parents(conds("Accepted", "True", "ResolvedRefs", "True"), conds("Accepted", "True", "ResolvedRefs", "True"))),
		native("GRPCRoute", "team", "g-refused", xr, 1, parents(conds("Accepted", "True"), conds("Accepted", "False"))),
		native("GRPCRoute", "team", "g-half", xr, 1, parents(conds("Accepted", "True"), conds())),
		native("NetworkPolicy", "team", "deny", both, 1, nil),
		native("Certificate", "team", "tls", xr, 2, map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": "True", "observedGeneration": int64(1)}}}),
		native("Certificate", "team", "tls-odd", xr, 1, conds("Ready", "Maybe")),
		native("DNSEndpoint", "team", "dns-new", xr, 1, nil),
		native("DNSEndpoint", "team", "dns-ok", xr, 2, map[string]any{"observedGeneration": int64(2)}),
		native("DNSEndpoint", "team", "dns-behind", xr, 3, map[string]any{"observedGeneration": int64(2)}),
		native("Certificate", "other", "tls", xr, 1, conds("Ready", "True")),
	)}
	owner := native("Claim", "team", "db", nil, 1, conds("Ready", "True"))
	asked := 0
	got := r.objectsOf(owner, func() bool { asked++; return true })
	want := map[string]string{
		"Claim team/db":               "Ready=True",
		"Gateway team/gw":             "Programmed=True",
		"HTTPRoute team/r-refs":       "ResolvedRefs=False",
		"HTTPRoute team/r-none":       "Accepted=Unknown",
		"GRPCRoute team/g-ok":         "ResolvedRefs=True",
		"GRPCRoute team/g-refused":    "Accepted=False",
		"GRPCRoute team/g-half":       "Accepted=Unknown",
		"NetworkPolicy team/deny":     "Enforced=True",
		"Certificate team/tls":        "Ready=Unknown",
		"Certificate team/tls-odd":    "Ready=Unknown",
		"DNSEndpoint team/dns-new":    "Synced=Unknown",
		"DNSEndpoint team/dns-ok":     "Synced=True",
		"DNSEndpoint team/dns-behind": "Synced=False",
	}
	if len(got) != len(want) || got[0].Kind != "Claim" || got[1].Kind != "Gateway" || got[len(got)-1].Kind != "DNSEndpoint" || asked != 1 {
		t.Fatalf("objects %+v (asked %d)", got, asked)
	}
	for _, o := range got {
		if w := want[o.Kind+" "+o.Name]; w != string(o.Condition)+"="+string(o.Status) {
			t.Errorf("%s %s: %s=%s, want %s", o.Kind, o.Name, o.Condition, o.Status, w)
		}
		if err := o.Validate(); err != nil {
			t.Error(err)
		}
	}
	// Without a known enforcing CNI a NetworkPolicy is Unknown, never False.
	for _, o := range r.objectsOf(owner, func() bool { return false }) {
		if o.Kind == "NetworkPolicy" && o.Status != evidence.ConditionUnknown {
			t.Errorf("unproven enforcement %+v", o)
		}
	}
	// A kind not watched adds nothing; a report holds at most MaxProvisionObjects.
	many := make([]*unstructured.Unstructured, 0, evidence.MaxProvisionObjects+5)
	for i := range evidence.MaxProvisionObjects + 5 {
		many = append(many, native("Certificate", "team", "c"+strconv.Itoa(i), xr, 1, nil))
	}
	r.natives = indexers(t, many...)
	delete(r.natives, "Gateway")
	if n := len(r.objectsOf(owner, nil)); n != evidence.MaxProvisionObjects {
		t.Errorf("%d objects", n)
	}
	if keys, _ := compositeKeys("not an object"); keys != nil {
		t.Errorf("keys %v", keys)
	}
}

func TestWatchNativesSkipsAbsentKindsAndWakes(t *testing.T) {
	(&Runner{}).watchNatives(t.Context()) // no discovery: nothing is watched
	route := native("HTTPRoute", "team", "web", map[string]string{labelComposite: "db"}, 1, nil)
	dyn := dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{nativeKinds[1].gvr: "HTTPRouteList"}, route)
	disco := &discoveryfake.FakeDiscovery{Fake: &k8stesting.Fake{Resources: []*metav1.APIResourceList{
		{GroupVersion: "gateway.networking.k8s.io/v1", APIResources: []metav1.APIResource{{Name: "httproutes"}}},
	}}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := &Runner{Discovery: disco, Dynamic: dyn, wake: make(chan struct{}, 1)}
	r.watchNatives(ctx)
	if len(r.natives) != 1 || r.natives["HTTPRoute"] == nil {
		t.Fatalf("watched %v; only the served HTTPRoute should be", r.natives)
	}
	select {
	case <-r.wake:
	case <-time.After(5 * time.Second):
		t.Fatal("the composed route did not wake the runner")
	}
	r.poke()
	r.poke() // a pending wake covers this one
	asked := len(disco.Actions())
	r.watchNatives(ctx)
	if len(r.natives) != 1 || len(disco.Actions()) == asked {
		t.Fatalf("a watched kind started again, or the absent ones were not asked again")
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(r.natives["HTTPRoute"].List()) != 1 {
		if time.Now().After(deadline) {
			t.Fatal("the informer never held the route")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// An update and a delete wake it too.
	<-r.wake
	route.SetLabels(map[string]string{labelComposite: "db", "x": "y"})
	_, err := dyn.Resource(nativeKinds[1].gvr).Namespace("team").Update(ctx, route, metav1.UpdateOptions{})
	must(t, err)
	<-r.wake
	must(t, dyn.Resource(nativeKinds[1].gvr).Namespace("team").Delete(ctx, "web", metav1.DeleteOptions{}))
	<-r.wake
}

func TestCNIEnforcesOnlyWithAKnownCNI(t *testing.T) {
	ds := &unstructured.Unstructured{}
	ds.SetAPIVersion("apps/v1")
	ds.SetKind("DaemonSet")
	ds.SetNamespace("calico-system")
	ds.SetName("calico-node")
	kinds := map[schema.GroupVersionResource]string{daemonSets: "DaemonSetList"}
	with := &Runner{Dynamic: dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds, ds)}
	without := &Runner{Dynamic: dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds)}
	if !with.cniEnforces(t.Context()) || without.cniEnforces(t.Context()) {
		t.Fatal("enforcement is claimed only with a known CNI's DaemonSet")
	}
}

// TestReportCarriesComposedObjects: a report names the composite and the
// native objects it composed; a route's status change alone is reported
// again with its new condition.
func TestReportCarriesComposedObjects(t *testing.T) {
	e := newAdapterEnv(t)
	name := change("").Name
	route := native("HTTPRoute", "team-billing", "web", map[string]string{labelComposite: name}, 1, parents(conds("Accepted", "False")))
	label := map[string]string{labelComposite: name}
	e.runner.natives = indexers(t, route, native("NetworkPolicy", "team-billing", "a", label, 1, nil), native("NetworkPolicy", "team-billing", "b", label, 1, nil))
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	p := provisioned(t, e.reports()[0])
	if len(p.Objects) != 4 || p.Objects[0].Kind != "Claim" || p.Objects[1].Name != "team-billing/web" || p.Objects[1].Status != evidence.ConditionFalse ||
		p.Objects[3].Status != evidence.ConditionUnknown {
		t.Fatalf("objects %+v", p.Objects)
	}
	accepted := route.DeepCopy()
	accepted.Object["status"] = parents(conds("Accepted", "True", "ResolvedRefs", "True"))
	must(t, e.runner.natives["HTTPRoute"].Update(accepted))
	e.runner.observeApplied(t.Context())
	e.runner.flush(t.Context())
	r := e.reports()
	if got := provisioned(t, r[len(r)-1]); len(r) != 2 || got.Objects[1].Condition != evidence.ConditionResolvedRefs || got.Objects[1].Status != evidence.ConditionTrue {
		t.Fatalf("a route Accepted again was not reported: %d reports", len(r))
	}
}
