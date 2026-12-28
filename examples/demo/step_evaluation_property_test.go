package main

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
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
	for _, k := range []string{"step.gates", "stage.evaluation", "step.after", "step.held"} {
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
	h, d := stepDemoHandler(t, s)
	get := factGetter(t, h)
	said := changesSaid(t, h)
	ladderOf := laddersSaid(t, h, get)
	callersOf := callersSaid(t, h, get)
	n, withConsumers, onLadder := 0, 0, 0
	// RC10: a ladder step's gates are ONE fold of its Stages' step evaluations: each gate the map lists on the step is
	// run by exactly the Stages whose own evaluation judges it (ladder.checks' stages), and no Stage judges a gate of a
	// sibling Stage (a step read over every Stage of the service into the environment, the union a second path makes)
	ran, listed := map[string]map[string]int{}, map[string]map[string]int{}
	seen := map[string]bool{}
	for _, st := range everyStage(t, h, d) {
		if lg := ladderOf(st); lg != nil {
			listed[lg.name] = lg.stages
			if ran[lg.name] == nil {
				ran[lg.name] = map[string]int{}
			}
			for _, g := range stageGateTypes(st.Gates) {
				ran[lg.name][g]++
			}
		}
		obj := st.Service + "/" + st.Environment
		if seen[obj] {
			continue
		}
		seen[obj] = true
		r := stepRecordAgrees(t, get, obj, st)
		if lg := ladderOf(st); lg != nil {
			onLadder++
			ladderStepAgrees(t, obj, st, lg)
		}
		stepConsumersAgree(t, obj, st, callersOf)
		// the step the record is taken over (the worst toned of the Stages into the environment) is one the route served
		if st.Operation != r.Get("operation") {
			continue
		}
		withConsumers += stepRouteAgrees(t, obj, st, r, said)
		n++
	}
	// and the ladder step's gates, each with the Stages that run it, are the Stages' own evaluations folded: no gate
	// none of them judges, none a Stage judges for a sibling
	for obj, stages := range listed {
		if !maps.Equal(stages, ran[obj]) {
			t.Errorf("the ladder step %s lists gates run by %v Stages, the Stages on it judge %v", obj, stages, ran[obj])
		}
	}
	if n < 20 || withConsumers == 0 || onLadder < 20 {
		t.Fatalf("only %d steps compared, %d decisions, %d on a ladder", n, withConsumers, onLadder)
	}
}

// stepDemoHandler is the demo's handler over the fleet at scale s, with
// alice's delivery wired in, and that delivery.
func stepDemoHandler(t *testing.T, s demoScale) (http.Handler, *demoDelivery) {
	t.Helper()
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
	return demoHandler(opts), d
}

// factGetter reads one fact of h by key over object, every row.
func factGetter(t *testing.T, h http.Handler) func(key, object string) facts.Fact {
	return func(key, object string) facts.Fact {
		t.Helper()
		v := url.Values{"keys": {key}, "rows": {"-1"}, "object": {object}}
		var a facts.Answer
		if code := call(t, h, "GET", "/api/facts?"+v.Encode(), "", &a); code != 200 || len(a.Facts) != 1 {
			t.Fatalf("%s %s: %d", key, object, code)
		}
		return a.Facts[0]
	}
}

// stepRecordAgrees holds that the step.evaluation record of obj counts the
// gates it lists and that every step.* figure equals its field, and returns
// the record's fields.
func stepRecordAgrees(t *testing.T, get func(key, object string) facts.Fact, obj string, st dashboard.StepEvaluation) url.Values {
	t.Helper()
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
	return r
}

// ladderStepAgrees holds that the ladder step the Stage climbs (the map's ladder.checks over <ladder>/<from>><to>) says
// the gates the Stage judges: the platform's are the same gates, and each gate the Stage adds is one the ladder step lists.
func ladderStepAgrees(t *testing.T, obj string, st dashboard.StepEvaluation, lg *ladderGates) {
	t.Helper()
	mine := gateTypes(st.Gates, func(g dashboard.StepGateResult) bool { return g.Platform })
	if !slices.Equal(mine, lg.platform) {
		t.Errorf("%s: the ladder step %s lists the platform's gates %v, the Stage judges %v", obj, lg.name, lg.platform, mine)
	}
	for _, g := range gateTypes(st.Gates, func(g dashboard.StepGateResult) bool { return true }) {
		if !slices.Contains(lg.all, g) {
			t.Errorf("%s: the Stage judges the %s gate, the ladder step %s lists only %v", obj, g, lg.name, lg.all)
		}
	}
}

// stepConsumersAgree holds that who the change reaches holds every caller of the service as the service's page, its
// drawing and the map say it (service.callers): one set, never a second the page joins itself (a service outside the
// fleet's view, Pacto's own, has its consumers unread: nil, never none); and that a gate's reason never counts the
// consumers itself: who the change reaches is the record's one set.
func stepConsumersAgree(t *testing.T, obj string, st dashboard.StepEvaluation, callersOf func(obj, svc string) []string) {
	t.Helper()
	var callers []string
	if st.Consumers != nil {
		callers = callersOf(obj, st.Service)
	}
	for _, c := range callers {
		if !slices.Contains(st.Consumers, c) {
			t.Errorf("%s: service.callers names %s, the step evaluation's consumers %v do not", obj, c, st.Consumers)
		}
	}
	for _, c := range st.Consumers {
		if strings.Contains(c, " ") {
			t.Errorf("%s: the step evaluation names a consumer %q, not a service", obj, c)
		}
	}
	for _, g := range st.Gates {
		if m := countedConsumers.FindStringSubmatch(g.Reason); m != nil && (st.Consumers == nil || m[1] != strconv.Itoa(len(st.Consumers))) {
			t.Errorf("%s: the %s gate says %q, the step evaluation names consumers %v", obj, g.Type, g.Reason, st.Consumers)
		}
	}
}

// stepRouteAgrees holds that the step route's gate count and consumers are the record r's, and that every change in
// flight said of the step names the same consumers; it returns how many such changes it compared.
func stepRouteAgrees(t *testing.T, obj string, st dashboard.StepEvaluation, r url.Values, said map[string]map[string][]string) int {
	t.Helper()
	if strconv.Itoa(st.Counts.In) != r.Get("gates") {
		t.Errorf("%s: the step route counts %d gates on the way in, the record %s", obj, st.Counts.In, r.Get("gates"))
	}
	if r.Get("consumersKnown") != strconv.FormatBool(st.Consumers != nil) || !slices.Equal(r["consumer"], st.Consumers) {
		t.Errorf("%s: the step route names consumers %v, the record %v (known %s)", obj, st.Consumers, r["consumer"], r.Get("consumersKnown"))
	}
	compared := 0
	for where, c := range said[st.Namespace+"/"+st.Operation] {
		compared++
		if !slices.Equal(c, st.Consumers) {
			t.Errorf("%s: %s names consumers %v, the step evaluation %v", obj, where, c, st.Consumers)
		}
	}
	return compared
}

// callersSaid is, for a service, the names service.callers serves (each row the caller's fields, name first: callerRow),
// after holding that every caller the fleet map draws beside it (its focus, one hop) is one of them: the map, the
// service page and its drawing say one set of callers.
func callersSaid(t *testing.T, h http.Handler, get func(key, object string) facts.Fact) func(obj, svc string) []string {
	t.Helper()
	memo := map[string][]string{}
	return func(obj, svc string) []string {
		if c, ok := memo[svc]; ok {
			return c
		}
		f := get("service.callers", svc)
		var names []string
		for _, r := range f.Rows {
			v, _ := url.ParseQuery(r)
			names = append(names, v.Get("name"))
		}
		var mf struct {
			Columns []struct {
				Hop   int `json:"hop"`
				Total int `json:"total"`
				Nodes []struct {
					Name  string `json:"name"`
					Label string `json:"label"`
				} `json:"nodes"`
			} `json:"columns"`
		}
		if code := call(t, h, http.MethodGet, "/api/fleet/map/focus?service="+url.QueryEscape(svc), "", &mf); code == http.StatusOK {
			for _, c := range mf.Columns {
				for _, n := range c.Nodes {
					if name := cmp.Or(n.Label, n.Name); c.Hop == -1 && !slices.Contains(names, name) {
						t.Errorf("%s: the fleet map draws %s calling %s, service.callers names %v", obj, name, svc, names)
					}
				}
			}
		}
		memo[svc] = names
		return names
	}
}

// countedConsumers is a count of consumers said in words ("3 consumers").
var countedConsumers = regexp.MustCompile(`\b(\d+) consumers?\b`)

// ladderGates is one ladder step's gate types as the map's ladder.checks lists them: every one, and the platform's.
type ladderGates struct {
	name          string
	all, platform []string
	// stages is how many Stages run each gate (ladder.checks and ladder.checksAfter, the row's stages)
	stages map[string]int
}

// stageGateTypes is each gate type a Stage's evaluation judges once, before or after release, waves and an error budget
// as one rollout: a gate the Stage does not run (nothere: a sibling Stage on the step runs it) is not the Stage's, and a
// gate a verdict names that the step draws no gate for is listed by its own name, as the ladder lists none for it.
func stageGateTypes(gs []dashboard.StepGateResult) []string {
	var out []string
	for _, g := range gs {
		if g.Name == "" && g.Result != "nothere" {
			out = append(out, rollout(g.Type))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// gateTypes is the sorted gate types of the gates keep takes on the way in, judged before release (verify and soak judge
// after it lands and are listed apart), waves and an error budget as one rollout.
func gateTypes(gs []dashboard.StepGateResult, keep func(dashboard.StepGateResult) bool) []string {
	var out []string
	for _, g := range gs {
		if g.In && g.Name == "" && g.Type != "verify" && g.Type != "soak" && keep(g) {
			out = append(out, rollout(g.Type))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func rollout(t string) string {
	if t == "waves" || t == "budget" || t == "errorBudget" {
		return "rollout"
	}
	return t
}

// laddersSaid is, for a Stage's step, the ladder step it climbs as the map's ladder.checks says it (nil on a first rung
// or off every ladder): the ladder whose stations are the step's path (the one the step evaluation reads).
func laddersSaid(t *testing.T, h http.Handler, get func(key, object string) facts.Fact) func(dashboard.StepEvaluation) *ladderGates {
	t.Helper()
	var env struct {
		Ladders []dashboard.DeliveryLadder `json:"ladders"`
	}
	call(t, h, http.MethodGet, "/api/delivery/environments", "", &env)
	return func(st dashboard.StepEvaluation) *ladderGates {
		if st.From == "" {
			return nil
		}
		i := slices.IndexFunc(env.Ladders, func(l dashboard.DeliveryLadder) bool { return slices.Equal(l.Stations, st.Path) })
		if i < 0 {
			return nil
		}
		obj := env.Ladders[i].Name + "/" + st.From + ">" + st.Environment
		lg := &ladderGates{name: obj, stages: map[string]int{}}
		for _, k := range []string{"ladder.checks", "ladder.checksAfter"} {
			for _, r := range get(k, obj).Rows {
				q, _ := url.ParseQuery(r)
				n, _ := strconv.Atoi(q.Get("stages"))
				lg.stages[rollout(q.Get("type"))] = n
			}
		}
		for k, dst := range map[string]*[]string{"ladder.checks": &lg.all, "ladder.checksPlatform": &lg.platform} {
			f := get(k, obj)
			if !f.Known {
				t.Fatalf("%s: %s unknown", obj, k)
			}
			for _, r := range f.Rows {
				q, _ := url.ParseQuery(r)
				*dst = append(*dst, rollout(q.Get("type")))
			}
			slices.Sort(*dst)
			*dst = slices.Compact(*dst)
		}
		return lg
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
