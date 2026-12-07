package main

import (
	"strings"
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

// TestRunPromoterRefusesBadFlags: the promoter refuses a malformed
// --linked-configmap, appliers without a deployer role and an unreadable
// --environment-offerings before it reaches the cluster.
func TestRunPromoterRefusesBadFlags(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"linked": {[]string{"--linked-configmap=nameonly"}, `"nameonly" is not namespace/name`},
		"appliers": {[]string{"--environment-create-appliers"},
			"--environment-create-appliers needs --environment-deployer-role"},
		"offerings": {[]string{"--environment-offerings=" + t.TempDir() + "/absent.yaml"}, "absent.yaml"},
	} {
		if err := runPromoter(tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", name, err, tc.want)
		}
	}
}

// TestPeerTrustNamesTheFlag: an unreadable pin signer or record trust config
// fails naming its flag.
func TestPeerTrustNamesTheFlag(t *testing.T) {
	absent := t.TempDir() + "/absent.yaml"
	if _, _, err := peerTrust(absent, ""); err == nil || !strings.HasPrefix(err.Error(), "--pin-signer-config: ") {
		t.Errorf("pin signer: %v", err)
	}
	if _, _, err := peerTrust("", absent); err == nil || !strings.HasPrefix(err.Error(), "--record-trust-config: ") {
		t.Errorf("record trust: %v", err)
	}
	if signer, rule, err := peerTrust("", ""); signer != nil || rule != nil || err != nil {
		t.Errorf("none named: %v %v %v", signer, rule, err)
	}
}
