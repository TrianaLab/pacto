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

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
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
