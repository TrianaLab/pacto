package delivery

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestAdmissionPrefixUsesCatalog: an admit-time refusal's reason is the
// catalog code the refusal starts with, the rest its message.
func TestAdmissionPrefixUsesCatalog(t *testing.T) {
	e := baseEnv(t, opObj("u3", delivery.TypeUnfreeze, "", "", "bob", "team-orders"))
	e.setStage(func(s *delivery.StageStatus) { s.Frozen, s.FrozenReason = true, "Errored" })
	o := e.drive("u3")
	wantOutcome(t, o, delivery.Rejected, string(refusal.NotYourTeam))
	if _, ok := refusal.Lookup(refusal.Code(o.Status.Reason)); !ok || !strings.HasPrefix(o.Status.Message, "bob is not in ") {
		t.Fatalf("reason %q message %q", o.Status.Reason, o.Status.Message)
	}
}
