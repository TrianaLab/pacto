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
