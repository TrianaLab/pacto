package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoNotDeliveredYet (#706 B8): the demo holds a published service no Stage delivers yet, with the first environment
// its ladder names and its digest, so Delivery's Not delivered yet and its deliver step have a row to show; no service
// with a Stage is listed.
func TestDemoNotDeliveredYet(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetPersona("alice", false); err != nil {
		t.Fatal(err)
	}
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }}
	d.wire(&opts)
	h := demoHandler(opts)
	var a facts.Answer
	if code := call(t, h, "GET", "/api/facts?keys=services.undelivered&rows=-1", "", &a); code != 200 {
		t.Fatalf("facts: %d", code)
	}
	f := a.Facts[0]
	if !f.Known || f.Total == 0 {
		t.Fatalf("services.undelivered = %d (known %v): the demo holds no published service waiting for its first Stage", f.Total, f.Known)
	}
	withEnv := 0
	for _, r := range f.Rows {
		p := strings.Split(r, "\t")
		if len(p) != 4 || p[0] == "" || p[1] == "" || !strings.HasPrefix(p[3], "sha256:") {
			t.Errorf("row %q is not service, version, first environment and digest", r)
		}
		if p[2] != "" {
			withEnv++
		}
	}
	if withEnv == 0 {
		t.Errorf("no row names a first environment: %v", f.Rows)
	}
}

// TestDemoDeliverFirst (#706 B8, spec 5.4 step 4): Deliver to <first environment> on a Not delivered yet row sends the
// CLI's own request (pacto delivery propose --service --environment --to, no --registry): it plans, proposes on the Stage
// the cluster places for it, and the service leaves Not delivered yet with a Stage moving.
func TestDemoDeliverFirst(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetPersona("alice", false); err != nil {
		t.Fatal(err)
	}
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }}
	d.wire(&opts)
	h := demoHandler(opts)
	var a facts.Answer
	call(t, h, "GET", "/api/facts?keys=services.undelivered&rows=-1", "", &a)
	var row []string
	for _, r := range a.Facts[0].Rows {
		if p := strings.Split(r, "\t"); p[2] != "" {
			row = p
			break
		}
	}
	if row == nil {
		t.Fatal("no Not delivered yet row names a first environment")
	}
	body := `{"namespace":"","service":"` + row[0] + `","environment":"` + row[2] + `","to":"` + row[3] + `"}`
	var plan struct {
		IntentDigest string `json:"intentDigest"`
		Predicted    string `json:"predicted"`
	}
	if code := call(t, h, "POST", "/api/delivery/plan", body, &plan); code != 200 || plan.IntentDigest == "" {
		t.Fatalf("plan %s: %d %+v", body, code, plan)
	}
	var out struct {
		Operation struct {
			Metadata struct{ Namespace, Name string }
			Spec     struct{ Stage string }
		}
	}
	prop := strings.TrimSuffix(body, "}") + `,"intentDigest":"` + plan.IntentDigest + `"}`
	if code := call(t, h, "POST", "/api/delivery/operations", prop, &out); code != 201 || out.Operation.Metadata.Name == "" || out.Operation.Spec.Stage == "" {
		t.Fatalf("propose: %d %+v", code, out)
	}
	call(t, h, "GET", "/api/facts?keys=services.undelivered&rows=-1", "", &a)
	for _, r := range a.Facts[0].Rows {
		if strings.HasPrefix(r, row[0]+"\t") {
			t.Errorf("%s is still Not delivered yet once its first delivery is proposed: %q", row[0], r)
		}
	}
}
