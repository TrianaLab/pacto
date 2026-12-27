package main

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// RC10: one step evaluation per service, environment and candidate. Every
// surface that says something about the step into a Stage (the step route,
// the served record, its gate figures, the inbox, the changes in flight) is
// read over every Stage of the demo and of the scale fixture, and each must
// say the same gate count, the same results and the same consumers. A key that
// counts a Stage's step from another input (step.gates read the ladder's union
// of every Stage's gates: 6 where the Stage judges 3) or a surface that joins
// consumers itself fails here; so does bringing back a second record key.
func TestOneStepEvaluationOnEverySurface(t *testing.T) {
	for _, k := range []string{"step.gates", "stage.evaluation", "step.after"} {
		if slices.Contains(facts.Keys(), k) {
			t.Errorf("%s is served again: a second key for the step the step.evaluation record says", k)
		}
	}
	for name, s := range map[string]demoScale{"demo": nil, "scale": {"services": 40, "ladders": 4, "envs": 6}} {
		t.Run(name, func(t *testing.T) { stepSurfacesAgree(t, s) })
	}
}

// stepFigures are the step.* gate figures and the record's field each must equal.
var stepFigures = map[string]string{"step.checks": "gates", "step.checksPlatform": "platformGates", "step.checksFailing": "fail", "step.checksWaiting": "waiting",
	"step.checksUnknown": "unknown", "step.checksNotRun": "notRun", "step.checksNotHere": "notHere", "step.checksAccepted": "accepted", "step.checksPassing": "pass"}

func stepSurfacesAgree(t *testing.T, s demoScale) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	was := scale
	scale = s
	t.Cleanup(func() { scale = was })
	snap, _, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetPersona("alice", false); err != nil {
		t.Fatal(err)
	}
	d.orgDelivery(time.Now())
	d.useScale(s)
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }}
	d.wire(&opts)
	h := demoHandler(opts)
	get := func(key, object string) facts.Fact {
		t.Helper()
		v := url.Values{"keys": {key}, "rows": {"-1"}, "object": {object}}
		var a facts.Answer
		if code := call(t, h, "GET", "/api/facts?"+v.Encode(), "", &a); code != 200 || len(a.Facts) != 1 {
			t.Fatalf("%s %s: %d", key, object, code)
		}
		return a.Facts[0]
	}
	said := changesSaid(t, h)
	n, withConsumers := 0, 0
	seen := map[string]bool{}
	for _, st := range everyStage(t, h, d) {
		obj := st.Service + "/" + st.Environment
		if seen[obj] {
			continue
		}
		seen[obj] = true
		rec := get("step.evaluation", obj)
		if !rec.Known || len(rec.Rows) != 1 {
			t.Fatalf("%s: step.evaluation known %v rows %d", obj, rec.Known, len(rec.Rows))
		}
		r, _ := url.ParseQuery(rec.Rows[0])
		if r.Get("gates") != strconv.Itoa(len(r["gate"])) {
			t.Errorf("%s: the record counts %s gates and lists %v", obj, r.Get("gates"), r["gate"])
		}
		for k, field := range stepFigures {
			if f := get(k, obj); !f.Known || strconv.Itoa(f.Total) != r.Get(field) {
				t.Errorf("%s (candidate %q): %s says %d (known %v), the record's %s %s", obj, st.Candidate, k, f.Total, f.Known, field, r.Get(field))
			}
		}
		// the step the record is taken over (the worst toned of the Stages into the environment) is one the route served
		if st.Operation != r.Get("operation") {
			continue
		}
		if strconv.Itoa(st.Counts.In) != r.Get("gates") {
			t.Errorf("%s: the step route counts %d gates on the way in, the record %s", obj, st.Counts.In, r.Get("gates"))
		}
		if r.Get("consumersKnown") != strconv.FormatBool(st.Consumers != nil) || !slices.Equal(r["consumer"], st.Consumers) {
			t.Errorf("%s: the step route names consumers %v, the record %v (known %s)", obj, st.Consumers, r["consumer"], r.Get("consumersKnown"))
		}
		for where, c := range said[st.Namespace+"/"+st.Operation] {
			withConsumers++
			if !slices.Equal(c, st.Consumers) {
				t.Errorf("%s: %s names consumers %v, the step evaluation %v", obj, where, c, st.Consumers)
			}
		}
		n++
	}
	if n < 20 || withConsumers == 0 {
		t.Fatalf("only %d steps compared, %d decisions", n, withConsumers)
	}
}

// everyStage is the step into every Stage the delivery world holds (the story's, the org's and the scale's).
func everyStage(t *testing.T, h http.Handler, d *demoDelivery) []dashboard.StepEvaluation {
	t.Helper()
	d.mu.Lock()
	services := map[string]bool{}
	for _, st := range d.stages {
		services[st.Spec.Service.Name] = true
	}
	d.mu.Unlock()
	var out []dashboard.StepEvaluation
	for _, svc := range slices.Sorted(maps.Keys(services)) {
		out = append(out, steps(t, h, "service="+svc)...)
	}
	return out
}

// changesSaid is the consumers each surface that lists a held change names, by namespace/operation: the inbox (Home's
// To decide, the board's popover, the decision's dialogs) and the changes in flight.
func changesSaid(t *testing.T, h http.Handler) map[string]map[string][]string {
	t.Helper()
	out := map[string]map[string][]string{}
	add := func(where string, it dashboard.InboxItem) {
		k := it.Namespace + "/" + it.Name
		if out[k] == nil {
			out[k] = map[string][]string{}
		}
		out[k][where] = it.Consumers
	}
	for _, it := range inbox(t, h) {
		add("the inbox", it)
	}
	var fl struct {
		Decisions []dashboard.InflightDecision `json:"decisions"`
	}
	call(t, h, http.MethodGet, "/api/delivery/inflight", "", &fl)
	for _, d := range fl.Decisions {
		add("the changes in flight", d.InboxItem)
	}
	return out
}
