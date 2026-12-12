/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	corev1 "k8s.io/api/core/v1"
	"slices"
	"testing"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
)

var secretGVR = schema.GroupVersionResource{Version: "v1", Resource: "secrets"}

// keptSecret is a Secret in team-billing labelled for service in staging.
func keptSecret(name, service string, owner bool) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("v1")
	u.SetKind("Secret")
	u.SetNamespace("team-billing")
	u.SetName(name)
	u.SetLabels(map[string]string{LabelService: service, LabelEnvironment: "staging"})
	if owner {
		yes := true
		u.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "v1", Kind: "ConfigMap", Name: "x", UID: "u", Controller: &yes}})
	}
	return u
}

// deleteDataIntent is invoices' delete-data at seq of what kept lists.
func deleteDataIntent(seq int64, kept ...string) delivery.ProvisionIntent {
	c := change(delivery.ProvisionDeleteData)
	c.Kind, c.Offering, c.Kept, c.DeletionPolicy = "PostgreSQLInstance", "postgresqlinstance", kept, delivery.DeletionDelete
	return delivery.ProvisionIntent{Cluster: cid, Seq: seq, Stage: "invoices-staging", Namespace: "team-billing", Environment: "staging",
		Service: svc, Revision: consumerRef, PlanDigest: delivery.ProvisionPlanDigest([]delivery.ProvisionChange{c}),
		Changes: []delivery.ProvisionIntentChange{{ProvisionChange: c}}, Record: "rec-dd"}
}

// mapSecrets gives the env a RESTMapper that serves Secrets, as the
// manager's client discovers them.
func (e *adapterEnv) mapSecrets() *adapterEnv {
	m := meta.NewDefaultRESTMapper([]schema.GroupVersion{{Version: "v1"}})
	m.Add(schema.GroupVersionKind{Version: "v1", Kind: "Secret"}, meta.RESTScopeNamespace)
	e.kube = fake.NewClientBuilder().WithObjects(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: adapterNS, Name: stateName}}).WithRESTMapper(m).Build()
	e.runner = e.newRunner()
	return e
}

func (e *adapterEnv) secret(name string) bool {
	_, err := e.dyn.Resource(secretGVR).Namespace("team-billing").Get(e.t.Context(), name, metav1.GetOptions{})
	return err == nil
}

// TestRetireReportsWhatItKeptAndDeleteDataDeletesIt: an orphaning delete
// reports what it kept, and a delete-data deletes exactly the objects it
// lists that still carry the service's labels and no controller, reporting
// Deleting with nothing kept; any other it names and leaves.
func TestRetireReportsWhatItKeptAndDeleteDataDeletesIt(t *testing.T) {
	e := newAdapterEnv(t, keptSecret("kept-a", "invoices", false), keptSecret("other", "orders", false), keptSecret("owned", "invoices", true)).mapSecrets()
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	xr := e.object()
	must(t, unstructured.SetNestedSlice(xr.Object, []any{
		map[string]any{"apiVersion": "v1", "kind": "Secret", "name": "kept-a"},
		map[string]any{"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster", "name": "db"},
		map[string]any{"apiVersion": "v1", "kind": "Secret", "name": "Not_A_Name"},
	}, "spec", "crossplane", "resourceRefs"))
	must(t, e.dyn.Tracker().Update(xrGVR, xr, "team-billing"))
	e.push(e.key, intent(2, delivery.ProvisionDelete, nil))
	e.tick()
	if p := provisioned(t, e.reports()[1]); p.Phase != evidence.PhaseDeleting || !slices.Equal(p.Composed, []string{"Cluster.postgresql.cnpg.io/db", "Secret/kept-a"}) {
		t.Fatalf("retire report %+v", p)
	}

	e.push(e.key, deleteDataIntent(3, "Secret/kept-a", "Secret/gone"))
	e.tick()
	if e.secret("kept-a") {
		t.Fatalf("the kept Secret is still there: %v", e.logs)
	}
	if p := provisioned(t, e.reports()[2]); p.Phase != evidence.PhaseDeleting || len(p.Composed) != 0 {
		t.Fatalf("delete-data report %+v", p)
	}
	e.push(e.key, deleteDataIntent(4, "Secret/other", "Secret/owned", "Cluster.postgresql.cnpg.io/db"))
	e.tick()
	if !e.secret("other") || !e.secret("owned") || e.reports()[3].Outcome != evidence.Insufficient ||
		!e.logged("Secret/other, Secret/owned, Cluster.postgresql.cnpg.io/db (no such kind is served)") {
		t.Fatalf("a delete-data deleted what the retire no longer owns: %v", e.reports()[3])
	}
}

// failingMapper maps no kind: the API server could not be asked.
type failingMapper struct{ meta.RESTMapper }

func (failingMapper) RESTMapping(schema.GroupKind, ...string) (*meta.RESTMapping, error) {
	return nil, errors.New("discovery failed")
}

// TestDeleteDataRetriesWhatFails: a kind the adapter cannot map, a read or
// a delete that fails is retried on the next tick, never reported done.
func TestDeleteDataRetriesWhatFails(t *testing.T) {
	for name, edit := range map[string]func(*adapterEnv){
		"mapping": func(e *adapterEnv) {
			e.kube = fake.NewClientBuilder().WithObjects(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: adapterNS, Name: stateName}}).
				WithRESTMapper(failingMapper{}).Build()
			e.runner = e.newRunner()
		},
		"get": func(e *adapterEnv) {
			e.dyn.PrependReactor("get", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("down") })
		},
		"delete": func(e *adapterEnv) {
			e.dyn.PrependReactor("delete", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("down") })
		},
	} {
		e := newAdapterEnv(t, keptSecret("kept-a", "invoices", false)).mapSecrets()
		edit(e)
		e.push(e.key, deleteDataIntent(1, "Secret/kept-a"))
		if err := e.runner.Tick(t.Context()); err == nil || e.lastSeq() != "" {
			t.Errorf("%s: tick %v, seq %q", name, err, e.lastSeq())
		}
	}
}

// TestHandoffDeleteDataRefused: a member's hand-off stream never names
// what a retire on the hub kept.
func TestHandoffDeleteDataRefused(t *testing.T) {
	e := newAdapterEnv(t, keptSecret("kept-a", "invoices", false))
	_, m1, _ := ed25519.GenerateKey(rand.Reader)
	e.writeHandoffTrust(map[string]ed25519.PrivateKey{"m1": m1})
	e.runner = e.newRunner()
	p := deleteDataIntent(1, "Secret/kept-a")
	p.Cluster, p.Hub = "m1", cid
	p.Changes[0].RendersOn, p.Changes[0].Cluster = "control-plane", cid
	p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange})
	e.push(m1, p)
	e.tick()
	if !e.secret("kept-a") || !e.logged("a delete-data runs only from the cluster's own intent stream") {
		t.Fatalf("a hand-off delete-data ran: %v", e.logs)
	}
}
