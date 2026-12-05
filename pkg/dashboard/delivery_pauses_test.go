package dashboard

import (
	"context"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// TestPausesOfJudgesAMemberByItsRecords: a member Stage whose cluster's
// heartbeat was not read is judged by when its records were recorded, held
// for this cluster's heartbeat threshold: freshly recorded and reporting
// running, it is not paused.
func TestPausesOfJudgesAMemberByItsRecords(t *testing.T) {
	asOf := time.Now()
	l := &Listing{seen: map[string]remoteSeen{"eu": {asOf: &asOf}}}
	st := delivery.StageObject{Status: delivery.StageStatus{Conditions: []delivery.Condition{{Type: delivery.ConditionDeliveryPaused, Status: "False", Reason: delivery.PausedRunning}}}}
	st.Metadata.Cluster, st.Metadata.Namespace, st.Metadata.Name = "eu", "prod", "payments"
	if p := pausesOf(context.Background(), &fakeDelivery{}, l, []delivery.StageObject{st}); len(p) != 0 {
		t.Fatalf("a freshly recorded member reporting running is paused: %+v", p)
	}
}
