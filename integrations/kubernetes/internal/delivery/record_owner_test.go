package delivery

import (
	"context"
	"strings"
	"testing"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestRecordOwnerIsTheServiceContracts: an operation record is owned as the
// first readable contract of the versions it names declares (the version it
// delivers before the one running), which is the owner the fleet serves for
// the Stage's service; a record about anything else, with no apply
// repository or with no readable contract, names no owner.
func TestRecordOwnerIsTheServiceContracts(t *testing.T) {
	to, gone := "sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("2", 64)
	reg := &fakeRegistry{contracts: map[string]string{to: contractRef(to)}, bundles: map[string]*contract.Bundle{contractRef(to): bundle("1.0.0")}}
	w := &writer{Recorder: &Recorder{Cluster: Cluster{Registry: func(...string) delivery.Registry { return reg }}},
		stage: &dv1.Stage{Spec: delivery.StageSpec{Service: delivery.ServiceRef{Name: "payments"}}}}
	apply := &source{repo: "reg.example/apply"}
	ctx := context.Background()
	owners := w.serviceOwners(ctx, apply, "", gone, to)
	if got := owners("payments"); got != "team:team-payments" {
		t.Fatalf("owner %q", got)
	}
	if owners("payments-prod") != "" || w.serviceOwners(ctx, nil, to)("payments") != "" || w.serviceOwners(ctx, apply, gone)("payments") != "" {
		t.Fatal("a record about anything else, with no apply repository or no readable contract, named an owner")
	}
}
