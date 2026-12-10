/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidence"
)

// kubectlDelete deletes the object of change("") as kubectl delete would,
// outside Pacto: no intent, no adapter.
func (e *adapterEnv) kubectlDelete() {
	e.t.Helper()
	must(e.t, e.dyn.Tracker().Delete(xrGVR, "team-billing", change("").Name))
}

// gone asserts the last of n reports is the Deleting report of an object
// deleted outside Pacto, naming it.
func gone(t *testing.T, r []evidence.Observation, n int) {
	t.Helper()
	if len(r) != n {
		t.Fatalf("%d reports, want %d: %+v", len(r), n, r)
	}
	p := provisioned(t, r[n-1])
	if p.Phase != evidence.PhaseDeleting || p.Reason != GoneReason || p.Provider != "postgresql" || p.Environment != "staging" ||
		p.ExternalRef != "PostgreSQLInstance team-billing/"+change("").Name || r[n-1].Subject.Name != "database" {
		t.Fatalf("report %+v", p)
	}
}

// An object the adapter reported Ready and someone deletes outside Pacto
// (kubectl delete) is reported Deleting, with why, on the next tick: its
// Ready report no longer stands for the 24 hours its window would keep it.
// It is reported once.
func TestRunnerReportsAnObjectDeletedOutsidePacto(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	if p := provisioned(t, e.reports()[0]); p.Phase != evidence.PhaseReady {
		t.Fatalf("phase %s", p.Phase)
	}
	e.kubectlDelete()
	e.tick()
	gone(t, e.reports(), 2)
	e.tick()
	if n := len(e.reports()); n != 2 {
		t.Fatalf("a gone object was reported again: %d reports", n)
	}
}

// The adapter keeps what it reports on in its state, so an object deleted
// while it was down (a restart, an upgrade) is reported gone once it runs.
func TestRunnerReportsAnObjectDeletedWhileItWasDown(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	e.kubectlDelete()
	e.runner = e.newRunner()
	e.tick()
	gone(t, e.reports(), 2)
	cm := &corev1.ConfigMap{}
	must(t, e.kube.Get(t.Context(), client.ObjectKey{Namespace: adapterNS, Name: stateName}, cm))
	if cm.Data[SeenKey] != "{}" {
		t.Fatalf("state still holds the gone object: %q", cm.Data[SeenKey])
	}
}

// A delete outside Pacto is reported about the revision the object served,
// its annotation: the revision whose Ready report an unchanged later
// revision carries. The Deleting report replaces that Ready report, so the
// carry stops too.
func TestRunnerReportsAGoneObjectAboutItsRevision(t *testing.T) {
	const earlier = "ghcr.io/acme/invoices@sha256:5a0e000000000000000000000000000000000000000000000000000000000000"
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	u := e.object()
	ann := u.GetAnnotations()
	ann[AnnotationRevision] = earlier
	u.SetAnnotations(ann)
	must(t, e.dyn.Tracker().Update(xrGVR, u, "team-billing"))
	e.tick()
	e.kubectlDelete()
	e.tick()
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.got) != 2 || e.got[1].EvidenceSet.ContractRef != "oci://"+earlier {
		t.Fatalf("reports %+v", e.got)
	}
}

// A Pacto delete is reported Deleting by the delete itself, once: the
// object it deleted is never reported gone after it.
func TestRunnerPactoDeleteIsNotReportedGone(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	e.push(e.key, intent(2, delivery.ProvisionDelete, nil))
	e.tick()
	e.tick()
	r := e.reports()
	if len(r) != 2 || provisioned(t, r[1]).Phase != evidence.PhaseDeleting || provisioned(t, r[1]).Reason != "" {
		t.Fatalf("reports %+v", r)
	}
	// Deleting what is already gone is reported by the delete, not again.
	e2 := newAdapterEnv(t)
	e2.push(e2.key, intent(1, delivery.ProvisionCreate, values(20)))
	e2.tick()
	e2.kubectlDelete()
	e2.runner = e2.newRunner() // the delete runs before any tick read the state
	e2.push(e2.key, intent(2, delivery.ProvisionDelete, nil))
	e2.tick()
	e2.tick()
	if r := e2.reports(); len(r) != 2 || provisioned(t, r[1]).Reason != "" {
		t.Fatalf("reports %+v", r)
	}
}

// An object Crossplane holds while it deletes it (its finalizer) reads
// Deleting and is reported so once; when it is gone at last nothing more is
// reported.
func TestRunnerReportsATerminatingObjectOnce(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	u := e.object()
	now := metav1.Now()
	u.SetDeletionTimestamp(&now)
	must(t, e.dyn.Tracker().Update(xrGVR, u, "team-billing"))
	e.tick()
	e.kubectlDelete()
	e.tick()
	r := e.reports()
	if len(r) != 2 || provisioned(t, r[1]).Phase != evidence.PhaseDeleting || provisioned(t, r[1]).Reason != "" {
		t.Fatalf("reports %+v", r)
	}
}

// What the adapter cannot observe it never calls gone: an object it cannot
// read, or one that still exists but no longer carries its labels, keeps
// its last report.
func TestRunnerNeverCallsAnUnobservedObjectGone(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	u := e.object()
	u.SetLabels(nil)
	must(t, e.dyn.Tracker().Update(xrGVR, u, "team-billing"))
	e.tick()
	if n := len(e.reports()); n != 1 {
		t.Fatalf("an unlabelled object that exists was reported: %d reports", n)
	}
	e.kubectlDelete()
	fail := true
	e.dyn.PrependReactor("get", "postgresqlinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		if fail {
			return true, nil, errors.New("the API server is unreachable")
		}
		return false, nil, nil
	})
	e.tick()
	if n := len(e.reports()); n != 1 || !e.logged("whether an object still exists is unknown") {
		t.Fatalf("an unreadable object was reported: %d reports", n)
	}
	fail = false
	e.tick()
	gone(t, e.reports(), 2)
}

// While the state cannot be read nothing is remembered or reported gone;
// an unreadable state starts afresh, logged; a state the adapter cannot
// write is logged and written on the next tick.
func TestRunnerSeenState(t *testing.T) {
	t.Run("unreadable state", func(t *testing.T) {
		e := newAdapterEnv(t)
		e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
		e.tick()
		must(t, e.kube.Delete(t.Context(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: adapterNS, Name: stateName}}))
		e.runner = e.newRunner()
		e.runner.observeApplied(t.Context())
		if e.runner.seen != nil || !e.logged("objects deleted outside Pacto not looked for") {
			t.Fatalf("seen %+v", e.runner.seen)
		}
	})
	t.Run("unreadable value", func(t *testing.T) {
		e := newAdapterEnv(t)
		cm := &corev1.ConfigMap{}
		must(t, e.kube.Get(t.Context(), client.ObjectKey{Namespace: adapterNS, Name: stateName}, cm))
		cm.Data = map[string]string{SeenKey: "{"}
		must(t, e.kube.Update(t.Context(), cm))
		e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
		e.tick()
		if len(e.runner.seen) != 1 || !e.logged("starts afresh") {
			t.Fatalf("seen %+v", e.runner.seen)
		}
	})
	t.Run("state gone before the write", func(t *testing.T) {
		e := newAdapterEnv(t)
		e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
		e.tick()
		e.runner.seen["team-billing/other"] = seenObject{}
		must(t, e.kube.Delete(t.Context(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: adapterNS, Name: stateName}}))
		e.runner.saveSeen(t.Context())
		if !e.logged("the objects the adapter reports on not recorded") {
			t.Fatal("a state that cannot be read was not logged")
		}
	})
	t.Run("empty state", func(t *testing.T) {
		e := newAdapterEnv(t)
		if !e.runner.loadSeen(t.Context()) {
			t.Fatal("the state was not read")
		}
		e.runner.seen["team-billing/other"] = seenObject{Version: "v1"}
		e.runner.saveSeen(t.Context())
		cm := &corev1.ConfigMap{}
		must(t, e.kube.Get(t.Context(), client.ObjectKey{Namespace: adapterNS, Name: stateName}, cm))
		if cm.Data[SeenKey] == "" {
			t.Fatalf("state %+v", cm.Data)
		}
	})
	t.Run("refused write", func(t *testing.T) {
		e := newAdapterEnv(t)
		refuse := true
		e.runner.Client = interceptor.NewClient(e.kube.(client.WithWatch), interceptor.Funcs{
			Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				if refuse {
					if cm, ok := obj.(*corev1.ConfigMap); ok && cm.Data[SeenKey] != "" {
						return errors.New("forbidden")
					}
				}
				return c.Update(ctx, obj, opts...)
			},
		})
		e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
		e.tick()
		if !e.logged("the objects the adapter reports on not recorded") || len(e.runner.seenSaved) != 0 {
			t.Fatalf("saved %+v", e.runner.seenSaved)
		}
		refuse = false
		e.tick()
		if len(e.runner.seenSaved) != 1 {
			t.Fatalf("saved %+v", e.runner.seenSaved)
		}
	})
}
