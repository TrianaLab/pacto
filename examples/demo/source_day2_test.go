package main

import (
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// A person's day-2 operation, freeze and restore on an organization Stage plan on the Stage as it stands and are
// proposed with the plan's intent: the service page's one confirm reaches its end in the demo. A restore of a
// configuration whose offering keeps no backup is refused at its gate.
func TestDay2OperationsPlanAndPropose(t *testing.T) {
	var later []func()
	d, err := newDemoDelivery(time.Now, func(f func()) { later = append(later, f) })
	if err != nil {
		t.Fatal(err)
	}
	d.orgDelivery(time.Now())
	d.persona = story.Alice.Name
	// each operation a person asks for leaves a record in the Audit log (B5): its type once it concludes
	audit := newDemoAudit(time.Now(), nil, nil)
	d.recorded = audit.operation
	r := int32(3)
	for _, req := range []delivery.Request{
		{Type: delivery.TypeRestart, Reason: "a stuck pod"}, {Type: delivery.TypeFreeze, Reason: "incident"}, {Type: delivery.TypeUnfreeze, Reason: "the incident is over"},
		{Type: delivery.TypeScaleOverride, Reason: "load", Params: &delivery.Params{Replicas: &r, ExpiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}},
		{Type: delivery.TypeRotateSecret, Params: &delivery.Params{Claim: "secrets", Key: "token"}},
	} {
		req.Namespace, req.Stage = story.Prod, orgShowcase
		p, err := d.Plan(t.Context(), req)
		if err != nil || p.Predicted != delivery.PredictProceeds || p.IntentDigest == "" {
			t.Fatalf("%s: plan %s %v %v", req.Type, p.Predicted, p.Conflicts, err)
		}
		req.IntentDigest = p.IntentDigest
		if o, _, err := d.Propose(t.Context(), req); err != nil || o == nil {
			t.Fatalf("%s: propose %v", req.Type, err)
		}
	}
	// the promoter's next moves run (a day-2 operation once crashed here, moving the pointer to no revision)
	for len(later) > 0 {
		f := later[0]
		later = later[1:]
		f()
	}
	var got []string
	for _, e := range auditEvents(t, audit, "demo.pacto.local/decisions/"+story.Prod+"/"+orgShowcase) {
		got = append(got, e.Action+" "+e.Actor+" "+e.Environment)
	}
	slices.Sort(got)
	want := []string{"freeze " + story.Alice.User + " prod", "restart " + story.Alice.User + " prod", "rotate-secret " + story.Alice.User + " prod",
		"scale-override " + story.Alice.User + " prod", "unfreeze " + story.Alice.User + " prod"}
	if !slices.Equal(got, want) {
		t.Errorf("audit records = %q, want %q", got, want)
	}
	p, err := d.Plan(t.Context(), delivery.Request{Namespace: story.Prod, Stage: orgShowcase, Type: delivery.TypeRestore, Restore: &delivery.RestoreParams{Configuration: "nothing"}})
	if err != nil || p.Predicted != delivery.PredictRejected {
		t.Fatalf("restore of no backup: %s %v", p.Predicted, err)
	}
}

// The service page's Scale reads the pod quota of the Stage's namespace and its Restore the backups there: the board
// read of delivery-day2-facts carries both.
func TestDay2ScaleReadsTheNamespaceQuota(t *testing.T) {
	d, err := newDemoDelivery(time.Now, func(func()) {})
	if err != nil {
		t.Fatal(err)
	}
	q, err := d.Quota(t.Context(), story.Prod, delivery.WorkloadRef{Kind: "Deployment", Name: orgShowcase})
	if err != nil || q == nil || q.Running == nil || q.Room() <= 0 || q.MaxReplicas() != *q.Running+q.Room() {
		t.Fatalf("quota %+v %v", q, err)
	}
	if b, err := d.Backups(t.Context(), story.Prod); err != nil || len(b) != 3 || b[0].Taken <= b[1].Taken {
		t.Fatalf("Restore lists the backups newest first: %+v %v", b, err)
	}
}

// auditEvents are the events of the Audit log's repository path, newest first.
func auditEvents(t *testing.T, a *demoAuditStore, path string) []auditlog.Event {
	t.Helper()
	all, _, err := a.reader.Collect(auditlog.Filter{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(all, func(e auditlog.Event) bool { return e.Registry+"/"+e.Repository != path })
}

// R17-10 (RC99): an operation record names the environment its Stage delivers to, never the Stage's namespace, so a data
// box's Audit section (scoped to that environment) lists the restore its Backups section shows. The subscriptions Stage
// lives in namespace subscriptions and delivers to production.
func TestOperationRecordNamesTheStageEnvironment(t *testing.T) {
	d, err := newDemoDelivery(time.Now, func(func()) {})
	if err != nil {
		t.Fatal(err)
	}
	st := &delivery.StageObject{}
	st.Metadata.Namespace, st.Metadata.Name, st.Spec.Environment = "subscriptions", "subscriptions", "production"
	d.stages = append(d.stages, st)
	var env string
	d.recorded = func(_ *delivery.OperationObject, _, e, _ string, _ time.Time) error { env = e; return nil }
	o := &delivery.OperationObject{}
	o.Metadata.Namespace, o.Spec.Stage = "subscriptions", "subscriptions"
	d.record(o, "held")
	if env != st.Spec.Environment {
		t.Fatalf("the record names %q, the Stage delivers to %q", env, st.Spec.Environment)
	}
	d.record(&delivery.OperationObject{Metadata: o.Metadata, Spec: delivery.OperationSpec{Stage: "nowhere"}}, "held")
	if env != "subscriptions" {
		t.Fatalf("a Stage Pacto cannot read keeps its namespace: %q", env)
	}
}
