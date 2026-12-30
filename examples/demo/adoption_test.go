package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoShowsAdoption: the demo lists one Application whose declared gate
// reads clear and one declared delivery: oci whose source switch waits for a
// person, planned by PlanAdoption and PlanFor, with its objects diff, served
// through GET /api/delivery/adoptions as main_wasm.go wires it.
func TestDemoShowsAdoption(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.adoption()
	var opts dashboard.Options
	opts.Fleet = func(context.Context) (*fleet.Query, error) { return fleet.NewQuery(demoFleet(t)), nil }
	d.wireFor("", &opts)
	h := demoHandler(opts)

	oci := wantAdoptionRows(t, h)
	wantAdoptOperation(t, d, h, oci)
	wantAdoptApproved(t, d, h, oci)
}

// wantAdoptionRows checks the two rows and returns the delivery: oci one.
func wantAdoptionRows(t *testing.T, h http.Handler) delivery.AdoptionRow {
	t.Helper()
	var page dashboard.AdoptionPage
	if code := call(t, h, "GET", "/api/delivery/adoptions", "", &page); code != 200 {
		t.Fatalf("adoptions %d", code)
	}
	if page.Completeness != "complete" || page.AsOf == "" || len(page.Adoptions) != 2 {
		t.Fatalf("page %+v", page)
	}
	gate, oci := page.Adoptions[0], page.Adoptions[1]
	want := delivery.AdoptionRow{Adoption: delivery.Adoption{Object: demoGateObject, Step: delivery.AdoptionGate, DeclaredBy: delivery.DeclaredByAnnotation,
		Gate: delivery.GateVerdictClear, ReconciledAt: gate.ReconciledAt, AsOf: gate.AsOf}, Revert: "remove the annotation; the gate stops"}
	if gate != want || gate.ReconciledAt == "" {
		t.Errorf("gate row %+v", gate)
	}
	if oci.Object != demoAdoptObject || oci.Step != delivery.AdoptionOCI || oci.Service != demoAdoptService ||
		oci.Stage == "" || oci.Operation == "" || oci.Approval != "a person approves the source switch" || !strings.Contains(oci.Revert, "git source") {
		t.Errorf("oci row %+v", oci)
	}
	return oci
}

// wantAdoptOperation: the open adopt Operation carries the switch its
// intent digest binds, held for a person, and its objects diff.
func wantAdoptOperation(t *testing.T, d *demoDelivery, h http.Handler, oci delivery.AdoptionRow) {
	t.Helper()
	var got struct {
		Operation delivery.OperationObject `json:"operation"`
	}
	if code := call(t, h, "GET", "/api/delivery/operations/"+oci.Object.Namespace+"/"+oci.Operation, "", &got); code != 200 {
		t.Fatalf("operation %d", code)
	}
	o := got.Operation
	p := o.Status.Plan
	if o.Spec.Type != delivery.TypeAdopt || o.Status.Phase != delivery.PhaseHeld || p == nil || !p.Floor.Human {
		t.Fatalf("operation %+v", o)
	}
	if sw := o.Spec.Source; sw == nil || sw.From.Kind != "git" || sw.To.Kind != "oci" || !strings.HasPrefix(sw.To.Revision, "sha256:") {
		t.Fatalf("source %+v", sw)
	}
	if p.Source == nil || p.Objects == nil {
		t.Fatalf("plan source %+v objects %+v", p.Source, p.Objects)
	}
	if line := p.Objects.Line(); line != "0 added, 0 removed, 1 changed, 0 unknown (complete)" || p.Objects.Unchanged != 2 {
		t.Errorf("objects %s, %d unchanged", line, p.Objects.Unchanged)
	}
	if o.Spec.IntentDigest != delivery.IntentDigest(o.Spec, d.stage(oci.Object.Namespace, oci.Stage).Spec) {
		t.Error("the intent digest does not bind the switch")
	}
}

// wantAdoptApproved: a person approves the switch, it runs and the row has
// no open Operation.
func wantAdoptApproved(t *testing.T, d *demoDelivery, h http.Handler, oci delivery.AdoptionRow) {
	t.Helper()
	if err := d.SetPersona(story.Alice.Name, true); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Approve(context.Background(), oci.Object.Namespace, oci.Operation, delivery.Approve, "the bundle applies what git does", nil); err != nil {
		t.Fatal(err)
	}
	after, _ := d.Get(context.Background(), oci.Object.Namespace, oci.Operation)
	if after.Status.Phase != delivery.PhaseConcluded || after.Status.Outcome != delivery.Succeeded || !after.Status.Applied {
		t.Errorf("after approval %+v", after.Status)
	}
	var switched dashboard.AdoptionPage
	if code := call(t, h, "GET", "/api/delivery/adoptions", "", &switched); code != 200 || switched.Adoptions[1].Operation != "" || switched.Adoptions[1].Stage == "" {
		t.Errorf("after approval %+v", switched.Adoptions)
	}
}

// TestDemoObserveClusterShowsFirstValue: the second demo cluster runs profile
// observe: its installation says so (the Overview's First value card reads
// it), it serves no delivery and still lists the declared gate.
func TestDemoObserveClusterShowsFirstValue(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.adoption()
	q := fleet.NewQuery(demoFleet(t))
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }}
	d.wireFor(demoObserveCluster, &opts)
	if opts.InstallationConfig, err = demoInstallationConfig(demoObserveCluster); err != nil {
		t.Fatal(err)
	}
	if opts.Delivery != nil {
		t.Error("profile observe serves delivery")
	}
	h := demoHandler(opts)
	var caps struct {
		Installation fleet.Installation `json:"installation"`
	}
	if code := call(t, h, "GET", "/api/capabilities", "", &caps); code != 200 || !slices.Equal(caps.Installation.Profile.Value, []string{"observe"}) {
		t.Fatalf("capabilities %d %+v", code, caps.Installation.Profile)
	}
	var page dashboard.AdoptionPage
	if code := call(t, h, "GET", "/api/delivery/adoptions", "", &page); code != 200 || len(page.Adoptions) != 1 ||
		page.Adoptions[0].Step != delivery.AdoptionGate || page.Adoptions[0].Gate != delivery.GateVerdictClear {
		t.Fatalf("adoptions %d %+v", code, page.Adoptions)
	}
	var ov fleet.Overview
	// Each first risk names real items or why Pacto cannot tell, never a bare zero.
	if code := call(t, h, "GET", "/api/fleet/overview", "", &ov); code != 200 {
		t.Fatalf("overview %d", code)
	}
	if r := ov.FirstRisks; len(r.UndeclaredCalls.Items)+len(r.OutOfRange.Items)+len(r.Unowned.Items) == 0 {
		t.Fatalf("first risks %+v", r)
	}
}
