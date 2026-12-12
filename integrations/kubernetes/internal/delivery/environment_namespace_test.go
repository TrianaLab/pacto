/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// created482 hands off the temporary pr-482, as its create did.
func (w *envWorld) created482(lifetime string) {
	w.t.Helper()
	w.applied("pr-482", "created", 1, delivery.EnvironmentApplied{Action: delivery.ProvisionCreate, Lifetime: lifetime,
		Expires: envLater, Offering: envOfferingRef, OfferingDigest: "sha256:4b2a", Values: `{"size":2}`})
}

// retired is a succeeded retire of environment name that handed off c, at
// seq, approved for the plan digest of c unless digest says otherwise.
func (w *envWorld) retired(name, opName string, seq int64, c delivery.ProvisionChange, digest string) {
	w.t.Helper()
	changes := []delivery.ProvisionChange{c}
	o := &dv1.Operation{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: opName, UID: types.UID("uid-" + opName),
		Labels: map[string]string{delivery.EnvironmentOperationLabel: name}},
		Spec: delivery.OperationSpec{Type: delivery.TypeProvision, Environment: name, Facet: delivery.FacetProvision, Actor: delivery.Actor{User: promoterSA},
			Params: delivery.Params{PlanDigest: cmpOr(digest, delivery.ProvisionPlanDigest(changes))}}}
	w.create(o)
	o.Status = delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: delivery.Succeeded, Seq: seq,
		Environment: &delivery.EnvironmentApplied{Action: delivery.ProvisionDelete}, Plan: &delivery.Plan{Provision: &delivery.ProvisionPlan{Changes: changes}}}
	must(w.t, w.c.Status().Update(context.Background(), o))
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// retire482 is the retire change of pr-482, deleting its namespace when
// namespace.
func retire482(namespace bool) delivery.ProvisionChange {
	return delivery.ProvisionChange{Action: delivery.ProvisionDelete, Namespace: delivery.EnvironmentNamespaceOf("pr-482"), Name: "pr-482-env",
		Configuration: "environment", Offering: "environment-vcluster", DeletionPolicy: delivery.DeletionDelete, Destructive: true, DeletesNamespace: namespace}
}

// pass482 runs a raising pass over state with no declaration.
func (w *envWorld) pass482(state managedState) *placementState {
	w.t.Helper()
	st := &placementState{complete: true, state: state, namespaces: map[string]bool{}}
	list := &corev1.NamespaceList{}
	must(w.t, w.c.List(context.Background(), list))
	for _, n := range list.Items {
		st.namespaces[n.Name] = true
	}
	w.envs.raiseEnvironments(context.Background(), st)
	return st
}

// namespaceWorld is a world where pr-482 was created temporary, with its
// namespace and a volume claim in it, nothing declares it any more and
// the adapter reports nothing about it; state records the namespace.
func namespaceWorld(t *testing.T) (*envWorld, managedState, *record.FakeRecorder) {
	t.Helper()
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envLater, 2)))
	st := w.raise()
	w.created482(contract.EnvironmentTemporary)
	envNS := delivery.EnvironmentNamespaceOf("pr-482")
	w.create(&corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: "data-vc-0"}})
	w.envs.declared = declared{read: true}
	w.envs.Cluster.Provisioned = func(context.Context) ([]fleet.RawProvisioning, string) { return nil, "" }
	rec := record.NewFakeRecorder(20)
	w.envs.Events = rec
	return w, st.state, rec
}

// TestRetireTemporaryPlanNamesItsClaims: the retire of an environment
// created temporary is planned with the volume claims in its namespace
// named before the person approves, or says they could not be read.
func TestRetireTemporaryPlanNamesItsClaims(t *testing.T) {
	w, _, _ := namespaceWorld(t)
	in := w.envs.environmentInput(context.Background(), "pr-482", nil, w.envOps("pr-482"))
	if len(in.Claims) != 1 || in.Claims[0] != "data-vc-0" || in.ClaimsWhy != "" {
		t.Fatalf("claims %v %q", in.Claims, in.ClaimsWhy)
	}
	p := delivery.PlanFor(context.Background(), delivery.PlanInput{Spec: delivery.OperationSpec{Type: delivery.TypeProvision, Environment: "pr-482",
		Facet: delivery.FacetProvision}, Class: delivery.ClassController, Environment: &in, Now: in.Now})
	if c := p.Provision.Changes[0]; !c.DeletesNamespace || !strings.Contains(c.Reason, "then namespace pacto-env-pr-482 and every volume claim in it") {
		t.Fatalf("change %+v", c)
	}
	found := false
	for _, v := range p.Verdicts {
		found = found || v.Gate == delivery.GateDestructive && strings.Contains(v.Message, "the volume claims there now: data-vc-0")
	}
	if !found {
		t.Fatalf("verdicts %+v", p.Verdicts)
	}
	w.fails["list/*v1.PersistentVolumeClaim"] = true
	if in := w.envs.environmentInput(context.Background(), "pr-482", nil, w.envOps("pr-482")); in.ClaimsWhy != "injected list failure" {
		t.Fatalf("unread claims %q", in.ClaimsWhy)
	}
}

// TestRetireTemporaryDeletesItsNamespace: once the person-approved retire
// that deletes the namespace concluded and the adapter reports the
// composite deleting, the next pass deletes the namespace Pacto created,
// never creating it again, and forgets it once it is gone.
func TestRetireTemporaryDeletesItsNamespace(t *testing.T) {
	w, state, rec := namespaceWorld(t)
	w.retired("pr-482", "retire", 2, retire482(true), "")
	envNS := delivery.EnvironmentNamespaceOf("pr-482")
	w.envs.Cluster.Provisioned = func(context.Context) ([]fleet.RawProvisioning, string) {
		return []fleet.RawProvisioning{{Verified: true, Name: fleet.EnvironmentUse, Environment: "pr-482", Phase: string(evidence.PhaseReady)}}, ""
	}
	st := w.pass482(state)
	if len(st.missed) != 1 || !strings.Contains(st.missed[0], "waits: the adapter has not reported the composite deleting yet (Ready)") {
		t.Fatalf("missed %v", st.missed)
	}
	w.envs.Cluster.Provisioned = func(context.Context) ([]fleet.RawProvisioning, string) {
		return []fleet.RawProvisioning{{Verified: true, Name: fleet.EnvironmentUse, Environment: "pr-482", Phase: string(evidence.PhaseDeleting)}}, ""
	}
	st = w.pass482(state)
	if len(st.missed) != 0 {
		t.Fatalf("missed %v", st.missed)
	}
	if err := w.c.Get(context.Background(), client.ObjectKey{Name: envNS}, &corev1.Namespace{}); !apierrors.IsNotFound(err) {
		t.Fatalf("namespace %v", err)
	}
	st = w.pass482(st.state)
	if len(st.missed) != 0 || len(st.state.Objects) != 0 {
		t.Fatalf("missed %v, state %+v", st.missed, st.state)
	}
	if err := w.c.Get(context.Background(), client.ObjectKey{Name: envNS}, &corev1.Namespace{}); !apierrors.IsNotFound(err) {
		t.Fatalf("the namespace was created again: %v", err)
	}
	for _, want := range []string{"Normal NamespaceDeleting deleting namespace pacto-env-pr-482", "Normal NamespaceDeleted namespace pacto-env-pr-482"} {
		if got := <-rec.Events; !strings.HasPrefix(got, want) {
			t.Fatalf("event %q, want %q", got, want)
		}
	}
	if st := w.pass482(st.state); len(st.missed) != 0 {
		t.Fatalf("a namespace Pacto no longer records: %v", st.missed)
	}
}

// lingeringWorld is namespaceWorld after the retire of pr-482 ended at the
// world's clock, with the adapter reporting its composite deleting while
// the composite and a HelmRelease are still in the namespace.
func lingeringWorld(t *testing.T) (*envWorld, managedState, *record.FakeRecorder, *unstructured.Unstructured, *unstructured.Unstructured) {
	envNS := delivery.EnvironmentNamespaceOf("pr-482")
	w, state, rec := namespaceWorld(t)
	w.retired("pr-482", "retire", 2, retire482(true), "")
	op := &dv1.Operation{}
	must(t, w.c.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: "retire"}, op))
	op.Status.Times.Finished = w.now.Format(time.RFC3339)
	must(t, w.c.Status().Update(context.Background(), op))
	w.envs.Cluster.Provisioned = func(context.Context) ([]fleet.RawProvisioning, string) {
		return []fleet.RawProvisioning{{Verified: true, Name: fleet.EnvironmentUse, Environment: "pr-482", Phase: string(evidence.PhaseDeleting),
			ExternalRef: fleet.ManagedObjectRef("XEnvironment", envNS, "pr-482-env")}}, ""
	}
	w.envs.Cluster.Discovery = served(apiList(gvkXEnvironment.GroupVersion().String(), "XEnvironment"))
	xr := &unstructured.Unstructured{}
	xr.SetGroupVersionKind(gvkXEnvironment)
	xr.SetNamespace(envNS)
	xr.SetName("pr-482-env")
	w.create(xr)
	hr := &unstructured.Unstructured{}
	hr.SetGroupVersionKind(gvkHelmRelease)
	hr.SetNamespace(envNS)
	hr.SetName("pr-482-member")
	w.create(hr)
	return w, state, rec, xr, hr
}

// TestRetireWaitsForLingeringComposite: once the adapter reports the
// composite deleting, the namespace still waits while the composite it
// names is there and while a HelmRelease in the namespace is still
// uninstalling the member release, saying so on every pass; it is
// deleted once both are gone.
func TestRetireWaitsForLingeringComposite(t *testing.T) {
	envNS := delivery.EnvironmentNamespaceOf("pr-482")
	namespaceLeft := func(w *envWorld) bool {
		return w.c.Get(context.Background(), client.ObjectKey{Name: envNS}, &corev1.Namespace{}) == nil
	}

	w, state, rec, xr, hr := lingeringWorld(t)
	waits := "namespace pacto-env-pr-482 of retired environment pr-482 waits: "
	st := w.pass482(state)
	if want := waits + "composite XEnvironment pacto-env-pr-482/pr-482-env is still deleting; HelmRelease pr-482-member is still uninstalling the member release"; len(st.missed) != 1 || st.missed[0] != want || !namespaceLeft(w) {
		t.Fatalf("lingering composite: missed %v", st.missed)
	}
	must(t, w.c.Delete(context.Background(), xr))
	st = w.pass482(state)
	if want := waits + "HelmRelease pr-482-member is still uninstalling the member release"; len(st.missed) != 1 || st.missed[0] != want || !namespaceLeft(w) {
		t.Fatalf("lingering release: missed %v", st.missed)
	}
	must(t, w.c.Delete(context.Background(), hr))
	if st = w.pass482(state); len(st.missed) != 0 || namespaceLeft(w) {
		t.Fatalf("both gone: missed %v, namespace left %v", st.missed, namespaceLeft(w))
	}
	if got := <-rec.Events; !strings.HasPrefix(got, "Normal NamespaceDeleting deleting namespace pacto-env-pr-482") {
		t.Fatalf("event %q", got)
	}
}

// TestRetireLingeringBound: past the bound from the retire's end the
// namespace goes, with a Warning naming what was left; what cannot be
// read waits too.
func TestRetireLingeringBound(t *testing.T) {
	envNS := delivery.EnvironmentNamespaceOf("pr-482")
	namespaceLeft := func(w *envWorld) bool {
		return w.c.Get(context.Background(), client.ObjectKey{Name: envNS}, &corev1.Namespace{}) == nil
	}
	w, state, rec, _, _ := lingeringWorld(t)
	w.envs.Now = func() time.Time { return w.now.Add(namespaceRetireBound + time.Minute) }
	if st := w.pass482(state); len(st.missed) != 0 || namespaceLeft(w) {
		t.Fatalf("past the bound: missed %v", st.missed)
	}
	if got := <-rec.Events; !strings.HasPrefix(got, "Warning NamespaceWaitEnded deleting namespace pacto-env-pr-482 of retired environment pr-482 11m0s after its retire although composite XEnvironment") {
		t.Fatalf("event %q", got)
	}

	// What cannot be read waits too.
	w, state, _, _, _ = lingeringWorld(t)
	w.envs.Cluster.Discovery = &Discovery{Client: brokenDiscovery{err: errors.New("connection refused")}, Now: time.Now}
	w.fails["list/*v1.PartialObjectMetadata"] = true
	st := w.pass482(state)
	if len(st.missed) != 1 || !strings.Contains(st.missed[0], "Pacto cannot tell whether composite XEnvironment pacto-env-pr-482/pr-482-env is gone") ||
		!strings.Contains(st.missed[0], "its HelmReleases could not be read: injected list failure") {
		t.Fatalf("unread: missed %v", st.missed)
	}
}

// TestRetireKeepsNamespace: a retire that deletes no namespace (persistent,
// or with no lifetime declared), an expiry, a change whose plan digest is
// not the approved one, and a namespace another one replaced all keep it.
func TestRetireKeepsNamespace(t *testing.T) {
	envNS := delivery.EnvironmentNamespaceOf("pr-482")
	for name, retire := range map[string]func(w *envWorld){
		"persistent": func(w *envWorld) { w.retired("pr-482", "retire", 2, retire482(false), "") },
		"expiry": func(w *envWorld) {
			c := retire482(false)
			c.Destructive, c.DeletionPolicy, c.Reason = false, delivery.DeletionOrphan, "expired temporary environment"
			w.retired("pr-482", "retire", 2, c, "")
		},
		"tampered": func(w *envWorld) { w.retired("pr-482", "retire", 2, retire482(true), "sha256:other") },
	} {
		w, state, _ := namespaceWorld(t)
		retire(w)
		if st := w.pass482(state); len(st.missed) != 0 {
			t.Fatalf("%s: missed %v", name, st.missed)
		}
		if err := w.c.Get(context.Background(), client.ObjectKey{Name: envNS}, &corev1.Namespace{}); err != nil {
			t.Fatalf("%s: namespace %v", name, err)
		}
	}
	w, state, _ := namespaceWorld(t)
	w.retired("pr-482", "retire", 2, retire482(true), "")
	for i := range state.Objects {
		state.Objects[i].UID = "another"
	}
	if st := w.pass482(state); len(st.missed) != 0 || len(st.state.Objects) != 0 {
		t.Fatalf("replaced: missed %v, state %+v", st.missed, st.state)
	}
	if err := w.c.Get(context.Background(), client.ObjectKey{Name: envNS}, &corev1.Namespace{}); err != nil {
		t.Fatalf("a namespace Pacto did not create was deleted: %v", err)
	}
	if st := w.pass482(managedState{}); len(st.missed) != 0 {
		t.Fatalf("unrecorded: %v", st.missed)
	}
}

// TestRetireNamespaceReported: a namespace still terminating past the bound,
// one that cannot be read or deleted, and reports that cannot tell the
// composite is deleting are reported on every pass, never waited on.
func TestRetireNamespaceReported(t *testing.T) {
	envNS := delivery.EnvironmentNamespaceOf("pr-482")
	w, state, rec := namespaceWorld(t)
	w.retired("pr-482", "retire", 2, retire482(true), "")
	n := &corev1.Namespace{}
	must(t, w.c.Get(context.Background(), client.ObjectKey{Name: envNS}, n))
	n.Finalizers = []string{"kubernetes"}
	n.Status.Conditions = []corev1.NamespaceCondition{{Type: corev1.NamespaceContentRemaining, Status: corev1.ConditionTrue, Message: "Some resources are remaining: persistentvolumeclaims. has 1 resource instances"},
		{Type: corev1.NamespaceDeletionDiscoveryFailure, Status: corev1.ConditionFalse, Message: "All resources successfully discovered"}}
	must(t, w.c.Update(context.Background(), n))
	must(t, w.c.Get(context.Background(), client.ObjectKey{Name: envNS}, n))
	n.Status.Conditions = []corev1.NamespaceCondition{{Type: corev1.NamespaceContentRemaining, Status: corev1.ConditionTrue, Message: "Some resources are remaining: persistentvolumeclaims. has 1 resource instances"},
		{Type: corev1.NamespaceDeletionDiscoveryFailure, Status: corev1.ConditionFalse, Message: "All resources successfully discovered"}}
	must(t, w.c.Status().Update(context.Background(), n))
	must(t, w.c.Delete(context.Background(), n))
	must(t, w.c.Get(context.Background(), client.ObjectKey{Name: envNS}, n))
	w.envs.Now = func() time.Time { return n.DeletionTimestamp.Add(time.Minute) }
	if st := w.pass482(state); len(st.missed) != 0 {
		t.Fatalf("within the bound: %v", st.missed)
	}
	w.envs.Now = func() time.Time { return n.DeletionTimestamp.Add(namespaceRetireBound + time.Minute) }
	st := w.pass482(state)
	want := "namespace pacto-env-pr-482 of retired environment pr-482 is still terminating 11m0s after its delete: Some resources are remaining: persistentvolumeclaims. has 1 resource instances"
	if len(st.missed) != 1 || st.missed[0] != want {
		t.Fatalf("missed %v", st.missed)
	}
	if got := <-rec.Events; got != "Warning NamespaceNotRetired "+want {
		t.Fatalf("event %q", got)
	}
	n.Status.Conditions = nil
	if terminatingWhy(n) != "" {
		t.Fatal("no condition holds it")
	}

	for name, arm := range map[string]func(w *envWorld) string{
		"read": func(w *envWorld) string {
			w.fails["get/*v1.Namespace/"+envNS] = true
			return "namespace pacto-env-pr-482 of retired environment pr-482 could not be read: injected get failure"
		},
		"delete": func(w *envWorld) string {
			w.fails["delete/*v1.Namespace"] = true
			return "namespace pacto-env-pr-482 of retired environment pr-482 could not be deleted: injected delete failure"
		},
		"no reports": func(w *envWorld) string {
			w.envs.Cluster.Provisioned = nil
			return "namespace pacto-env-pr-482 of retired environment pr-482 waits: the provisioning reports are not read here, so Pacto cannot tell the composite is deleting"
		},
		"unread reports": func(w *envWorld) string {
			w.envs.Cluster.Provisioned = func(context.Context) ([]fleet.RawProvisioning, string) { return nil, "evidence down" }
			return "namespace pacto-env-pr-482 of retired environment pr-482 waits: the provisioning reports could not be read: evidence down"
		},
	} {
		w, state, _ := namespaceWorld(t)
		w.retired("pr-482", "retire", 2, retire482(true), "")
		want := arm(w)
		if st := w.pass482(state); len(st.missed) != 1 || st.missed[0] != want {
			t.Fatalf("%s: missed %v", name, st.missed)
		}
	}
}

// cachedDiscovery serves lists after an Invalidate and none before, as a
// cache that missed a CRD installed after it was filled.
type cachedDiscovery struct {
	brokenDiscovery
	after       []*metav1.APIResourceList
	invalidated bool
}

func (c *cachedDiscovery) ServerGroupsAndResources() ([]*metav1.APIGroup, []*metav1.APIResourceList, error) {
	if c.invalidated {
		return nil, c.after, nil
	}
	return nil, nil, nil
}
func (c *cachedDiscovery) Fresh() bool { return !c.invalidated }
func (c *cachedDiscovery) Invalidate() { c.invalidated = true }

// TestDiscoveryKind: a nil discovery tells nothing; a cached one that
// misses a kind is invalidated and read again.
func TestDiscoveryKind(t *testing.T) {
	if gvs, known := (*Discovery)(nil).Kind("XEnvironment"); gvs != nil || known {
		t.Fatal("a nil discovery told something")
	}
	c := &cachedDiscovery{after: []*metav1.APIResourceList{apiList(gvkXEnvironment.GroupVersion().String(), "XEnvironment")}}
	d := &Discovery{Client: c, Now: time.Now}
	if gvs, known := d.Kind("XEnvironment"); !known || len(gvs) != 1 || gvs[0] != gvkXEnvironment.GroupVersion() || !c.invalidated {
		t.Fatalf("%v %v", gvs, known)
	}
}

// TestCompositeLeftEdges: a reference with no namespace names nothing to
// wait for, a composite that cannot be read waits, and an operation that
// never says when it ended is bound from its creation.
func TestCompositeLeftEdges(t *testing.T) {
	w, _, _, _, _ := lingeringWorld(t)
	if why := w.envs.compositeLeft(context.Background(), "XEnvironment", "pr-482-env"); why != "" {
		t.Fatalf("no namespace: %q", why)
	}
	w.fails["get/*v1.PartialObjectMetadata"] = true
	if why := w.envs.compositeLeft(context.Background(), "XEnvironment", "pacto-env-pr-482/pr-482-env"); !strings.Contains(why, "could not be read: injected get failure") {
		t.Fatalf("unread: %q", why)
	}
	created := metav1.NewTime(time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC))
	if got := finishedAt(&dv1.Operation{ObjectMeta: metav1.ObjectMeta{CreationTimestamp: created}}); !got.Equal(created.Time) {
		t.Fatalf("finishedAt %v", got)
	}
}
