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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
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
