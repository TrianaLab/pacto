package main

import (
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The demo seeds a view-only person (B7): signed in like the others, on no
// team, who may read every page and change nothing. The cluster's access
// review says no, a propose and a decision are refused NotAllowed.
func TestDemoViewOnlyPersona(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.orgDelivery(time.Now())
	if err := d.SetPersona(viewer.Name, false); err != nil {
		t.Fatal(err)
	}
	if st := d.State(httptest.NewRequest("GET", "/", nil)); st.Name != "Val" || st.User != viewer.User || len(st.Groups) != 1 {
		t.Fatalf("state = %+v", st)
	}
	if ok, err := d.Can(t.Context(), "create", "operations", story.Prod); ok || err != nil {
		t.Fatalf("can = %v %v, want no", ok, err)
	}
	if d.WorkloadAccess(t.Context(), story.Prod, delivery.WorkloadRef{Kind: "Deployment", Name: orgShowcase}).Allowed {
		t.Fatal("a viewer may update no workload")
	}
	viewerRefused(t, d)
	// alice still may
	if err := d.SetPersona(story.Alice.Name, false); err != nil {
		t.Fatal(err)
	}
	if ok, _ := d.Can(t.Context(), "create", "operations", story.Prod); !ok {
		t.Fatal("alice may ask")
	}
}

// viewerRefused: a propose, a decision, a cancel and a ladder confirm are
// each refused NotAllowed.
func viewerRefused(t *testing.T, d *demoDelivery) {
	t.Helper()
	var r *dashboard.DeliveryError
	if _, _, err := d.Propose(t.Context(), delivery.Request{Namespace: story.Prod, Stage: orgShowcase, Type: delivery.TypeRestart}); !errors.As(err, &r) || r.Code != refusal.NotAllowed {
		t.Fatalf("propose = %v, want NotAllowed", err)
	}
	held := firstHeld(t, d)
	if _, err := d.Approve(t.Context(), held.Metadata.Namespace, held.Metadata.Name, delivery.Approve, "", nil); !errors.As(err, &r) || r.Code != refusal.NotAllowed {
		t.Fatalf("approve = %v, want NotAllowed", err)
	}
	if err := d.Cancel(t.Context(), held.Metadata.Namespace, held.Metadata.Name); !errors.As(err, &r) || r.Code != refusal.NotAllowed {
		t.Fatalf("cancel = %v, want NotAllowed", err)
	}
	v, _, _, _ := d.Environments(t.Context())
	if _, err := d.ConfirmLadder(t.Context(), v.ProposalDigest); !errors.As(err, &r) || r.Code != refusal.NotAllowed {
		t.Fatalf("confirm ladder = %v, want NotAllowed", err)
	}
}

func firstHeld(t *testing.T, d *demoDelivery) *delivery.OperationObject {
	t.Helper()
	for _, o := range d.ops {
		if o.Status.Phase == delivery.PhaseHeld {
			return o
		}
	}
	t.Fatal("no held operation")
	return nil
}

// cold test 10 B3: a withdrawn request keeps its record. Cancel concludes the
// operation Cancelled, as the promoter's finalizer does, so its decision page
// still reads it (as Withdrawn) and a second cancel is refused TooLate.
func TestDemoCancelKeepsTheRecord(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.orgDelivery(time.Now())
	held := firstHeld(t, d)
	ns, name := held.Metadata.Namespace, held.Metadata.Name
	if err := d.Cancel(t.Context(), ns, name); err != nil {
		t.Fatal(err)
	}
	op, err := d.Get(t.Context(), ns, name)
	if err != nil {
		t.Fatalf("the withdrawn request is gone: %v", err)
	}
	if op.Status.Phase != delivery.PhaseConcluded || op.Status.Outcome != delivery.Cancelled || op.Status.Times.Finished == "" {
		t.Fatalf("status = %+v, want Concluded Cancelled with its finish time", op.Status)
	}
	var r *dashboard.DeliveryError
	if err := d.Cancel(t.Context(), ns, name); !errors.As(err, &r) || r.Code != refusal.TooLate {
		t.Fatalf("second cancel = %v, want TooLate", err)
	}
}
