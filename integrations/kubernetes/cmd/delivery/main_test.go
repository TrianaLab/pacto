package main

import (
	"testing"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/managerx"
)

// TestManagerSettings (452-R1, operator-05) pins what the promoter and the
// recorder ask of their managers.
func TestManagerSettings(t *testing.T) {
	m := managerx.Metrics{Addr: ":8080"}
	s := managerSettings(m, ":8081", true, "pacto-delivery-promoter", 50, 100, nil)
	if s.Scheme == nil || s.Metrics != m || s.ProbeAddr != ":8081" || !s.LeaderElect ||
		s.LeaderElectionID != "pacto-delivery-promoter" || s.QPS != 50 || s.Burst != 100 {
		t.Fatalf("settings %+v", s)
	}
	if !s.Scheme.IsGroupRegistered("delivery.pacto.trianalab.io") {
		t.Fatal("the delivery kinds are not in the scheme")
	}
}
