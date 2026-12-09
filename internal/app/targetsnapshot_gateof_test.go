package app

import (
	"crypto/ed25519"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

var paymentsApp = delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: "argocd", Name: "payments"}

// pushAdoptions signs a with key and pushes it on adoptions-<tagCluster>.
func (e *snapEnv) pushAdoptions(t *testing.T, key ed25519.PrivateKey, tagCluster string, a delivery.TargetAdoptions) {
	t.Helper()
	kp, _ := signing.FromPrivateKey(key)
	bundle, err := delivery.SignTargetAdoptions(t.Context(), signing.Keyed(kp, ""), delivery.NewTargetAdoptionsStatement(a))
	if err != nil {
		t.Fatal(err)
	}
	repo, _ := ocireferrer.Open(e.repo, ocireferrer.Options{})
	if _, err := deliveryrecord.PushTargetAdoptions(t.Context(), repo, tagCluster, bundle); err != nil {
		t.Fatal(err)
	}
}

// freshAdoptions is cluster's complete statement taken at asOf, listing objs.
func freshAdoptions(cluster string, asOf time.Time, objs ...delivery.DeclaredObject) delivery.TargetAdoptions {
	at := asOf.Format(time.RFC3339)
	a := delivery.TargetAdoptions{Cluster: cluster, AsOf: at, Adoptions: []delivery.Adoption{},
		Sources: []delivery.SnapshotSource{{Kind: delivery.SourceKindKubernetesAdoptions, AsOf: at, Completeness: fleet.CompletenessComplete}}}
	for _, o := range objs {
		a.Adoptions = append(a.Adoptions, delivery.Adoption{Object: o, Step: delivery.AdoptionGate, DeclaredBy: delivery.DeclaredByAnnotation, AsOf: at})
	}
	return a
}

// TestGateOfSkipsOnlyWhatAFreshScopedStatementLeavesUndeclared: the gate
// skips only when the cluster's verified, scoped, complete and fresh
// statement lists no step for the object; anything else judges, with why.
func TestGateOfSkipsOnlyWhatAFreshScopedStatementLeavesUndeclared(t *testing.T) {
	e := newSnapEnv(t)
	svc := NewService(nil, nil)
	pin := []string{"oci://" + e.repo + ":cluster-c1"}
	trust := trustFile(t, e.scoped("installation", "c1"))
	gate := func(refs []string, trust string, now time.Time) GateOf {
		t.Helper()
		g, err := svc.GateOf(t.Context(), refs, trust, paymentsApp, now)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	if _, err := svc.GateOf(t.Context(), []string{"oci://"}, trust, paymentsApp, snapNow); err == nil {
		t.Fatal("a ref that does not parse")
	}
	for want, g := range map[string]GateOf{
		"no delivery trust config": gate(pin, "", snapNow),
		"was not read":             gate(pin, trust, snapNow),
		"pins no cluster-":         gate([]string{"oci://" + e.repo + "@sha256:" + strings.Repeat("a", 64)}, trust, snapNow),
	} {
		if g.Skip || !strings.Contains(g.Reason, want) {
			t.Errorf("%s: %+v", want, g)
		}
	}
	e.pushAdoptions(t, e.key, "c1", freshAdoptions("c1", snapNow, delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: "argocd", Name: "orders"}))
	if g := gate(pin, trust, snapNow); !g.Skip || g.AsOf != snapNow.Format(time.RFC3339) {
		t.Fatalf("undeclared: %+v", g)
	}
	partial := freshAdoptions("c1", snapNow)
	partial.Sources[0].Completeness = fleet.CompletenessPartial
	for want, a := range map[string]delivery.TargetAdoptions{
		"declares a step": freshAdoptions("c1", snapNow, paymentsApp),
		"in the future":   freshAdoptions("c1", snapNow.Add(time.Hour)),
		"is partial":      partial,
	} {
		e.pushAdoptions(t, e.key, "c1", a)
		if g := gate(pin, trust, snapNow); g.Skip || !strings.Contains(g.Reason, want) {
			t.Errorf("%s: %+v", want, g)
		}
	}
	every := trustFile(t, e.scoped("installation", "*"))
	e.pushAdoptions(t, e.key, "c1", freshAdoptions("c1", snapNow))
	if g := gate(pin, every, snapNow); g.Skip || !strings.Contains(g.Reason, "not scoped to cluster c1") {
		t.Errorf("unscoped: %+v", g)
	}
	e.pushAdoptions(t, e.key, "c1", freshAdoptions("c2", snapNow))
	if g := gate(pin, every, snapNow); g.Skip || !strings.Contains(g.Reason, "names cluster c2") {
		t.Errorf("another cluster: %+v", g)
	}
}
