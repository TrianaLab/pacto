/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"testing"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// TestClusterGateWithoutSubject: a check with no version under it is Unknown,
// not an index out of range.
func TestClusterGateWithoutSubject(t *testing.T) {
	v := clusterGate{}.Check(context.Background(), delivery.GateInput{}, nil)
	if v.Result != delivery.Unknown || v.Message != "no version to check" {
		t.Fatalf("no subject: %+v", v)
	}
}

// TestGateInputSaysProduction: a Stage the policy counts as production
// marks its gate input, so an advisory verdict holds it for a person.
func TestGateInputSaysProduction(t *testing.T) {
	p := delivery.ClassPolicy{ProductionEnvironments: []string{"live"}}
	for env, want := range map[string]bool{"live": true, "production": true, "staging": false} {
		stage := &dv1.Stage{Spec: delivery.StageSpec{Environment: env}}
		if got := inProduction(delivery.GateInput{}, stage, p).Production; got != want {
			t.Errorf("%s: production %v", env, got)
		}
	}
}
