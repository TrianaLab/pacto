package main

import (
	"net/url"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
)

// TestTourRegressedStepCitesEvidence: the tour's regression step named by a
// digest opens the Changes page of a service whose name names one service, the
// Stage filter keeps that service's Stages, and the digest is one delivery
// recorded a failure and a rollback against, so the step shows evidence rather
// than a limitation.
func TestTourRegressedStepCitesEvidence(t *testing.T) {
	js, err := os.ReadFile("tours.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`var REGRESSED = "#/services/([^"/?]+)/changes\?event=regressed&rev=(sha256:[0-9a-f]+)";`).FindSubmatch(js)
	if m == nil {
		t.Fatal("no regression step named by a digest in tours.js")
	}
	name, err := url.PathUnescape(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	rev := string(m[2])
	if rev != digest("payments", "2.4.2") {
		t.Fatalf("the step names %s, not the story's payments 2.4.2", rev)
	}
	// the page resolves the name as the dashboard does: exactly one service
	res, err := fleet.NewQuery(demoFleet(t)).Entities(fleet.EntityFilter{Name: name, Kinds: []fleet.EntityKind{fleet.KindService}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entities) != 1 {
		t.Fatalf("%d services are named %s", len(res.Entities), name)
	}
	domain, svc := fleet.ParseServiceKey(fleet.ServiceKey(res.Entities[0].Key))
	stages, hs := demoServiceStages(t, svc, domain)
	if len(stages) == 0 {
		t.Fatalf("service %s keeps no Stage", res.Entities[0].Key)
	}
	ev, unknown := delivery.RegressionEvidence(stages, hs, rev)
	kinds := map[string]bool{}
	for _, e := range ev {
		kinds[e.Kind] = true
	}
	if !kinds[impact.RegressionFailed] || !kinds[impact.RegressionRollback] || len(unknown) > 0 {
		t.Fatalf("evidence %+v, unknown %v", ev, unknown)
	}
}

// demoServiceStages are the demo delivery's Stages of one service, each with its history.
func demoServiceStages(t *testing.T, svc, domain string) ([]delivery.StageObject, []delivery.StageHistory) {
	t.Helper()
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	all, err := d.Stages(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	var stages []delivery.StageObject
	var hs []delivery.StageHistory
	for _, st := range all {
		if delivery.OfService(st, svc, domain) {
			stages = append(stages, st)
			h, err := d.History(t.Context(), st.Metadata.Namespace, st.Metadata.Name, &st)
			if err != nil {
				t.Fatal(err)
			}
			hs = append(hs, delivery.StageHistory{Namespace: st.Metadata.Namespace, History: *h})
		}
	}
	return stages, hs
}
