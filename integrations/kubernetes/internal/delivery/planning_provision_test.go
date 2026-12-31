/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestPlanSourcesContractReadsThroughApplyRegistry: a provision's consumer
// contract is read with the apply repository's registry client, and an
// applier the promoter cannot read says so.
func TestPlanSourcesContractReadsThroughApplyRegistry(t *testing.T) {
	e := baseEnv(t, nil)
	e.reg.bundles = map[string]*contract.Bundle{contractRef(c1): {Contract: &contract.Contract{Service: contract.Service{Name: "payments", Version: "1.0.0"}}}}
	s := stageObject(e.getStage())
	if r := (planSources{e.op.Cluster}).Contract(context.Background(), s, contractRef(c1)); r.Bundle == nil || r.Digest != c1 || e.reg.hosts[0] != "reg.example" {
		t.Fatalf("got %+v (hosts %v)", r, e.reg.hosts)
	}
	s.Spec.ApplyRef.Name = "gone"
	if r := (planSources{e.op.Cluster}).Contract(context.Background(), s, contractRef(c1)); r.Bundle != nil || !strings.HasPrefix(r.Err, "the applier: ") {
		t.Fatalf("unreadable applier: %+v", r)
	}
}

// TestPlanSourcesLastProvisionedUnlisted: operations the promoter cannot
// list are an error, never "nothing was provisioned".
func TestPlanSourcesLastProvisionedUnlisted(t *testing.T) {
	e := baseEnv(t, nil)
	c := e.op.Cluster
	c.Client = interceptor.NewClient(e.c, interceptor.Funcs{List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
		return errors.New("forbidden")
	}})
	if last, err := (planSources{c}).LastProvisioned(context.Background(), stageObject(e.getStage())); err == nil || last != "" {
		t.Fatalf("got %q, %v", last, err)
	}
}

// TestPlanSourcesOfferingsVerifiesSignature: the offerings' signatures are
// checked by the configured checker only; with none, nothing is checked, so
// every offering reads acceptance unknown and a person decides.
func TestPlanSourcesOfferingsVerifiesSignature(t *testing.T) {
	var asked []string
	c := Cluster{Offerings: func(_ context.Context, refs []string) []delivery.OfferingRevision {
		asked = refs
		return []delivery.OfferingRevision{{Ref: refs[0], Signature: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule"}}}}
	}}
	got := (planSources{c}).Offerings(context.Background(), delivery.StageObject{}, []string{"oci://reg.example/offerings/pg@" + c1})
	if len(got) != 1 || got[0].Signature.Signature.Status != fleet.SignatureVerified || !slices.Equal(asked, []string{"oci://reg.example/offerings/pg@" + c1}) {
		t.Fatalf("got %+v asked %v", got, asked)
	}
	if got := (planSources{c}).Offerings(context.Background(), delivery.StageObject{}, nil); got != nil {
		t.Errorf("no refs: got %+v", got)
	}
	if got := (planSources{}).Offerings(context.Background(), delivery.StageObject{}, []string{"x"}); got != nil {
		t.Errorf("no checker: got %+v", got)
	}
}

// TestPlanSourcesProvisionedPartialWhenEvidenceOff: with no report source
// the reports are unread with why, never an empty complete answer.
func TestPlanSourcesProvisionedPartialWhenEvidenceOff(t *testing.T) {
	if raws, why := (planSources{}).Provisioned(context.Background()); raws != nil || why != noProvisioningReports {
		t.Fatalf("got %+v %q", raws, why)
	}
	c := Cluster{Provisioned: func(context.Context) ([]fleet.RawProvisioning, string) {
		return []fleet.RawProvisioning{{Service: "invoices"}}, ""
	}}
	if raws, why := (planSources{c}).Provisioned(context.Background()); len(raws) != 1 || why != "" {
		t.Fatalf("got %+v %q", raws, why)
	}
}

// TestPlanSourcesNamespace: a restore's target namespace is read live: a
// missing one is empty, a namespace or kind the promoter may not read is
// unknown with why, and a readable one lists its restore kinds.
func TestPlanSourcesNamespace(t *testing.T) {
	e := baseEnv(t, nil)
	src := planSources{e.op.Cluster}
	if v := src.Namespace(context.Background(), ns); v.Exists || v.Why != "" {
		t.Errorf("missing: %+v", v)
	}
	if err := e.c.Create(context.Background(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}); err != nil {
		t.Fatal(err)
	}
	if v := src.Namespace(context.Background(), ns); !v.Exists || v.Why != "" || !slices.Equal(v.Objects, []string{"Deployment/payments"}) {
		t.Errorf("readable: %+v", v)
	}
	e.fails["list/StatefulSet"] = true
	if v := src.Namespace(context.Background(), ns); !v.Exists || !strings.HasPrefix(v.Why, "listing statefulsets: ") || v.Objects != nil {
		t.Errorf("unlisted kind: %+v", v)
	}
	e.fails["get/Namespace"] = true
	if v := src.Namespace(context.Background(), ns); v.Exists || v.Why == "" {
		t.Errorf("unreadable: %+v", v)
	}
}

// TestPlanSourcesBackupInventory (cold test 11 B3): the promoter's restore
// gate reads the backups and the continuous logs the dashboard's restore
// dialog reads, through the same reader (delivery.ListBackups and
// delivery.ListContinuousLogs): a completed snapshot and a CloudNativePG
// cluster's WAL archive with its first point; a kind the cluster does not
// serve lists none, and one the promoter may not list is the error.
// inventoryReads: the backups, the continuous logs and the gate's inventory
// read what the cluster holds.
func inventoryReads(t *testing.T, src planSources) {
	t.Helper()
	bs, err := src.Backups(context.Background(), ns)
	if err != nil || len(bs) != 1 || bs[0] != (delivery.Backup{Name: "payments-db-prod-0600", Kind: "VolumeSnapshot", Taken: "2026-12-18T06:00:00Z"}) {
		t.Fatalf("backups: %+v %v", bs, err)
	}
	logs, err := src.ContinuousLogs(context.Background(), ns)
	if err != nil || len(logs) != 1 || logs[0].Name != "payments-db-prod" || logs[0].Days != 7 || logs[0].Since != "2026-12-18T05:00:00Z" {
		t.Fatalf("logs: %+v %v", logs, err)
	}
	if inv := delivery.ReadBackups(context.Background(), src, ns); inv == nil || len(inv.Runs) != 1 || len(inv.Logs) != 1 || inv.Why != "" {
		t.Fatalf("the gate's inventory: %+v", inv)
	}
}

func TestPlanSourcesBackupInventory(t *testing.T) {
	e := baseEnv(t, nil)
	src := planSources{e.op.Cluster}
	for _, o := range []map[string]any{
		{"apiVersion": "snapshot.storage.k8s.io/v1", "kind": "VolumeSnapshot", "metadata": map[string]any{"name": "payments-db-prod-0600", "namespace": ns},
			"status": map[string]any{"readyToUse": true, "creationTime": "2026-12-18T06:00:00Z"}},
		{"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster", "metadata": map[string]any{"name": "payments-db-prod", "namespace": ns},
			"spec": map[string]any{"backup": map[string]any{"retentionPolicy": "7d"}}, "status": map[string]any{"firstRecoverabilityPoint": "2026-12-18T05:00:00Z"}},
	} {
		if err := e.c.Create(context.Background(), &unstructured.Unstructured{Object: o}); err != nil {
			t.Fatal(err)
		}
	}
	inventoryReads(t, src)
	e.fails["list/Cluster"] = true
	if _, err := src.ContinuousLogs(context.Background(), ns); err == nil {
		t.Error("an unlistable cluster kind reads as no log")
	}
}

// TestPlanSourcesBackupInventoryUnserved: a cluster that serves none of the
// inventory kinds lists none, without error.
func TestPlanSourcesBackupInventoryUnserved(t *testing.T) {
	unserved := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
		return &meta.NoKindMatchError{GroupKind: schema.GroupKind{Group: "postgresql.cnpg.io", Kind: "Cluster"}}
	}}).Build()
	if inv := delivery.ReadBackups(context.Background(), planSources{Cluster{Client: unserved}}, ""); inv == nil || len(inv.Runs) != 0 || len(inv.Logs) != 0 || inv.Why != "" {
		t.Fatalf("unserved: %+v", inv)
	}
}

// TestPlanSourcesAdapterProofsAndInterfaces: the adapters' conformance
// proofs and the interface reader come from the configured readers; with
// none, every adapter's conformance and every interface reference is
// unknown and says why, so a person decides.
func TestPlanSourcesAdapterProofsAndInterfaces(t *testing.T) {
	s := delivery.StageObject{}
	refs := []string{"reg.example/adapters/postgresql/aws-rds@" + c1}
	none := planSources{}
	if got := none.AdapterProofs(context.Background(), s, refs); len(got) != 1 || got[0].Ref != refs[0] || got[0].Err != "the promoter reads no conformance proofs" {
		t.Fatalf("no reader: %+v", got)
	}
	if r := none.Interfaces(context.Background(), s); r.Map != nil || r.Why != "the promoter reads no platform map" {
		t.Fatalf("no reader: %+v", r)
	}
	var asked []string
	read := planSources{Cluster{
		AdapterProofs: func(_ context.Context, refs []string) []delivery.AdapterProofs {
			asked = append(asked, refs...)
			return []delivery.AdapterProofs{{Ref: refs[0], Publisher: "release@acme"}}
		},
		Interfaces: func(context.Context) delivery.InterfaceReader {
			return delivery.InterfaceReader{Why: "the platform map could not be read: denied"}
		},
	}}
	if got := read.AdapterProofs(context.Background(), s, refs); len(got) != 1 || got[0].Publisher != "release@acme" || !slices.Equal(asked, refs) {
		t.Fatalf("reader: %+v asked %v", got, asked)
	}
	if r := read.Interfaces(context.Background(), s); r.Why != "the platform map could not be read: denied" {
		t.Fatalf("reader: %+v", r)
	}
}

// A known error budget below its gate fails but holds for a person, so the
// refusal names the gate that refuses, never the budget.
func TestPlanRefusalSkipsAHeldBudgetFail(t *testing.T) {
	p := delivery.Plan{Verdicts: []delivery.Verdict{
		{Gate: delivery.GateErrorBudget, Result: delivery.Fail, Message: "12% left", Citation: map[string]string{"code": string(refusal.ErrorBudgetLow)}},
		{Gate: delivery.GateImpact, Result: delivery.Fail, Message: "breaks orders"}}}
	if got := planRefusal(p); got != "GateFailed: "+delivery.GateImpact+": breaks orders" {
		t.Fatalf("planRefusal = %q", got)
	}
}
