package dashboard

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// Delivery's live metro map (#600 P37d): the ladders the services follow,
// the gates on each step of a ladder and the changes moving through it. A
// ladder is a chain of environments, root to leaf, that at least one
// service's Stages declare through their upstream links (a Stage that reads
// another cluster's records starts its chain at that cluster's Stage), or
// that the installation ladder declares; the gates of a step are the ones the Stages
// into its environment run, one per type; a moving change is an operation
// that has not concluded. All of it is read from the Stages and operations
// the caller may list, over every page.

// The gate types a step shows, in the order they are drawn: one per type
// per step (amendment "one gate per type per step").
const (
	GateTypeCheck     = "check"
	GateTypeImpact    = "impact"
	GateTypeReadiness = "readiness"
	GateTypePerson    = "person"
	GateTypeVerify    = "verify"
	GateTypeSoak      = "soak"
	GateTypeVuln      = "vuln"
	GateTypeBudget    = "budget"
	GateTypeWaves     = "waves"
)

var gateTypeOrder = []string{GateTypeCheck, GateTypeImpact, GateTypeReadiness, GateTypeVuln, GateTypeBudget, GateTypeWaves, GateTypePerson, GateTypeVerify, GateTypeSoak}

// The states of a gate on a step.
const (
	GateClear   = "clear"
	GateHolding = "holding"
	GateUnknown = "unknown"
)

// maxLadders bounds the ladders one answer draws (the map's six line
// styles, then the rest folded by count); maxLadderDepth bounds a chain.
const (
	maxLadders     = 12
	maxLadderDepth = 16
	maxMoving      = 200
)

// DeliveryLadder is one chain of environments services are promoted along.
type DeliveryLadder struct {
	ID         string          `json:"id" doc:"Stable id: the stations joined by >"`
	Name       string          `json:"name" doc:"The ladder's name: the name the published platform map gives the ladder of the same stations, else its stations in promotion order"`
	Colour     int             `json:"colour" minimum:"0" maximum:"5" doc:"The line style key, 0 to 5, in the order the ladders are listed: the map draws each with its own colour and dash"`
	Stations   []string        `json:"stations" doc:"The environments in promotion order"`
	Provenance string          `json:"provenance" enum:"declared,confirmed,inferred" doc:"declared: the installation ladder the chart declares or the upstream links the Stages declare; confirmed: the installation ladder includes a rung a person confirmed; inferred: Pacto inferred it and nobody confirmed it"`
	Source     string          `json:"source" doc:"Where the ladder was read from, in words"`
	Services   int             `json:"services" doc:"How many services the caller can see follow it; 0 for an installation ladder no Stage follows yet"`
	Segments   []LadderSegment `json:"segments" doc:"One per step, from each station to the next"`
}

// LadderSegment is one step of a ladder and the gates a promotion passes on it.
type LadderSegment struct {
	From   string        `json:"from"`
	To     string        `json:"to"`
	Stages int           `json:"stages" doc:"How many Stages promote along this step; 0 means its gates are unknown"`
	Held   int           `json:"held" doc:"Changes on this step's Stages held for a person's decision now, over every Stage (never the moving list's page)"`
	Gates  []SegmentGate `json:"gates" doc:"At most one gate per type, in the order check, impact, readiness, vuln, budget, waves, person, verify, soak, policy, window, external, runtime"`
}

// SegmentGate is one gate on a step.
type SegmentGate struct {
	Type   string `json:"type" enum:"check,impact,readiness,vuln,budget,waves,person,verify,soak,policy,window,external,runtime" doc:"check: the contract check; impact: no consumer breaks; readiness: the declared readiness meets its minimum (production); vuln: the Stage's vulnerability gate (gates.vulnerabilities); budget: the error budget that must remain (gates.errorBudget); waves: the promote moves wave by wave (gates.waves), each wave verified before the next; person: a person approves; verify: the Stage's own verify gates; soak: the window the verify gates judge; policy, window, external and runtime: a gate block of that type the platform map names"`
	Rule   string `json:"rule" doc:"The rule, in words"`
	State  string `json:"state" enum:"clear,holding,unknown" doc:"holding: a change on this step is held by this gate now; unknown: a change's verdict on it is Unknown, never counted as passed; clear: nothing on this step waits on it"`
	Stages int    `json:"stages" doc:"How many of the step's Stages run this gate"`
	Holds  int    `json:"holds" doc:"Changes on this step this gate holds now: each open release change whose step judgement (the step evaluation's) fails this gate or waits on it for a person"`
	Block  string `json:"block,omitempty" doc:"The gate block the published platform map names for this gate on this step; empty for a gate only the Stages' delivery declarations set"`
	// Threshold is what the gate needs as fields (RC10): the readiness minimum, the vulnerability severity and scan age,
	// the error budget, the waves and the soak window, as declared; no page reads a figure out of Rule
	Threshold *facts.GateThreshold `json:"threshold,omitempty" doc:"What the gate needs, one field per figure, as its Stages or its gate block declare it; a figure not declared is absent"`
	// Platform is counted over the whole step, so a read narrowed to one
	// service or team says the same count as the fleet's (one count rule).
	Platform bool `json:"platform" doc:"The platform's check on this step: the published platform map names its gate block; false is a check only the Stages' delivery declarations add (added by the services), however many Stages run it"`
	// Group is pkg/facts GateGroups, the one grouping ladder.checks* count.
	// BlockKind is the gate block kind that sets this gate on a step, by its group (facts.GateGroup): an error budget is
	// set by the progressive block as waves are, so no page decides which gates one block lifts
	BlockKind string `json:"blockKind,omitempty" doc:"The gate block type (a gate document's type) that sets this gate on a step (an error budget and waves are both set by a progressive block); absent for a gate no block sets"`
	Group     string `json:"group" enum:"platform,services,after," doc:"The list the step draws this gate in: platform, services (added by the services' Stages) or after (judged once a release lands, never a check before the move); empty for a gate another gate of the same name on the step stands for (waves and an error budget are one progressive rollout)"`
	// on are the keys of the step's Stages that run it (stageGates, counted as Stages); empty for a platform map's gate
	// block no Stage runs yet; nil when unknown (a person asked by a change): the step evaluation reads a gate a Stage
	// is not on as not run here
	on map[string]bool
}

// groupGates sets every gate's Group, over each step's gates as the facts read them.
func groupGates(ladders []DeliveryLadder) {
	for _, l := range ladders {
		for _, seg := range l.Segments {
			gs := make([]facts.LadderGate, len(seg.Gates))
			for i, g := range seg.Gates {
				gs[i] = facts.LadderGate{Type: g.Type, Platform: g.Platform}
			}
			for i, grp := range facts.GateGroups(gs) {
				seg.Gates[i].Group, seg.Gates[i].BlockKind = grp, blockKindOf(seg.Gates[i].Type)
			}
		}
	}
}

// blockKindOf is the gate block kind that sets a gate of type t: the block whose gate is of t's group (facts.GateGroup).
func blockKindOf(t string) string {
	for kind, gt := range gateBlockTypes {
		if facts.GateGroup(gt) == facts.GateGroup(t) {
			return kind
		}
	}
	return ""
}

// MovingChange is one change that has not concluded, where it is on its ladder.
type MovingChange struct {
	Cluster     string            `json:"cluster,omitempty"`
	Namespace   string            `json:"namespace"`
	Name        string            `json:"name" doc:"The operation"`
	Stage       string            `json:"stage"`
	Service     string            `json:"service"`
	Type        string            `json:"type"`
	Version     string            `json:"version,omitempty" doc:"The version it moves to, when its artifact could be read"`
	Environment string            `json:"environment" doc:"The environment it moves into"`
	From        string            `json:"from,omitempty" doc:"The environment it comes from, when its Stage takes versions from an upstream Stage"`
	Ladder      string            `json:"ladder,omitempty" doc:"The id of the ladder its Stage is on"`
	State       string            `json:"state" enum:"moving,verifying,waiting" doc:"moving: planned or applying; verifying: applied, its verify gates running; waiting: held for a person at the gate into the environment"`
	Progress    *MovingProgress   `json:"progress,omitempty" doc:"While verifying: the verify gates that passed of those the Stage runs"`
	Reason      string            `json:"reason,omitempty" doc:"Why it waits, or what it is doing, in words"`
	Phase       delivery.Phase    `json:"phase"`
	Decision    delivery.Decision `json:"decision,omitempty"`
}

// MovingProgress is how far a change got.
type MovingProgress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// ladderChain is one Stage chain: its environments and the Stage into each.
type ladderChain struct {
	envs   []string
	stages []*delivery.StageObject
}

// upstreamStageOf is the Stage st takes versions from among byKey, in another
// environment; nil when it takes them from elsewhere.
func upstreamStageOf(st *delivery.StageObject, byKey map[string]*delivery.StageObject) *delivery.StageObject {
	u := st.Spec.Candidates.UpstreamStage
	if u == nil {
		return nil
	}
	up := byKey[delivery.StageKey(delivery.ObjectMeta{Cluster: st.Metadata.Cluster, Namespace: cmp.Or(u.Namespace, st.Metadata.Namespace)}, u.Name)]
	if up == nil || up.Spec.Environment == st.Spec.Environment {
		return nil
	}
	return up
}

// stageChains are the root-to-leaf chains of stages through their upstream
// links: only chains of two environments or more, a cycle or a chain past
// maxLadderDepth cut where it repeats or ends.
func stageChains(stages []delivery.StageObject) []ladderChain {
	byKey := map[string]*delivery.StageObject{}
	for i := range stages {
		byKey[delivery.StageKey(stages[i].Metadata, stages[i].Metadata.Name)] = &stages[i]
	}
	down := map[*delivery.StageObject][]*delivery.StageObject{}
	var roots []*delivery.StageObject
	for i := range stages {
		st := &stages[i]
		switch up, remote := upstreamStageOf(st, byKey), remoteStation(st); {
		case up != nil:
			down[up] = append(down[up], st)
		case remote != nil:
			down[remote], roots = []*delivery.StageObject{st}, append(roots, remote)
		default:
			roots = append(roots, st)
		}
	}
	var out []ladderChain
	var walk func(path []*delivery.StageObject)
	walk = func(path []*delivery.StageObject) {
		next := down[path[len(path)-1]]
		if len(next) == 0 || len(path) >= maxLadderDepth {
			if len(path) > 1 {
				out = append(out, chainOf(path))
			}
			return
		}
		for _, n := range next {
			if !slices.Contains(path, n) {
				walk(append(slices.Clip(path), n))
			}
		}
	}
	for _, r := range roots {
		walk([]*delivery.StageObject{r})
	}
	return out
}

// remoteStation stands for the Stage in another cluster st takes versions
// from through its signed records: a station named <cluster>/<namespace>
// after the stream it reads, with no Stage of its own here (no name). nil
// when st reads no other cluster's records.
func remoteStation(st *delivery.StageObject) *delivery.StageObject {
	r := st.Spec.Candidates.UpstreamRecords
	if r == nil || r.Stream == "" {
		return nil
	}
	name := r.Stream
	if parts := strings.SplitN(r.Stream, "/", 3); len(parts) == 3 {
		name = parts[0] + "/" + parts[1]
	}
	return &delivery.StageObject{Spec: delivery.StageSpec{Environment: name, Service: st.Spec.Service}}
}

func chainOf(path []*delivery.StageObject) ladderChain {
	c := ladderChain{stages: path}
	for _, st := range path {
		c.envs = append(c.envs, st.Spec.Environment)
	}
	return c
}

// ladderAcc gathers the chains of one environment path.
type ladderAcc struct {
	ladder   DeliveryLadder
	services map[string]bool
	// into are the Stages into each station, by station index.
	into [][]*delivery.StageObject
}

// installationChains are the installation ladder's chains of declared and
// confirmed rungs, root to leaf, of two rungs or more.
func installationChains(v *delivery.EnvironmentsView) [][]delivery.LadderRung {
	if v == nil {
		return nil
	}
	rungs := slices.Concat(v.Declared, v.Confirmed)
	names := map[string]bool{}
	for _, r := range rungs {
		names[r.Name] = true
	}
	var out [][]delivery.LadderRung
	var walk func(path []delivery.LadderRung)
	walk = func(path []delivery.LadderRung) {
		last, grew := path[len(path)-1], false
		for _, r := range rungs {
			if r.Upstream == last.Name && len(path) < maxLadderDepth && !slices.ContainsFunc(path, func(p delivery.LadderRung) bool { return p.Name == r.Name }) {
				grew = true
				walk(append(slices.Clip(path), r))
			}
		}
		if !grew && len(path) > 1 {
			out = append(out, path)
		}
	}
	for _, r := range rungs {
		if r.Upstream == "" || !names[r.Upstream] {
			walk([]delivery.LadderRung{r})
		}
	}
	return out
}

// deliveryLadders are the ladders of stages and the installation ladder v,
// each step with its gates judged from ops; and, by Stage key, the id of the
// first ladder each Stage is on.
// minScores, by Stage key, is the readiness minimum the contract each Stage
// runs declares (liveMap reads it); a Stage missing from it names none.
func deliveryLadders(stages []delivery.StageObject, ops []delivery.OperationObject, v *delivery.EnvironmentsView, minScores map[string]int) ([]DeliveryLadder, map[string]string) {
	accs := map[string]*ladderAcc{}
	var order []string
	get := func(envs []string) *ladderAcc {
		id := strings.Join(envs, ">")
		if a := accs[id]; a != nil {
			return a
		}
		a := &ladderAcc{ladder: DeliveryLadder{ID: id, Name: strings.Join(envs, " → "), Stations: envs, Provenance: "declared",
			Source: "the upstream links the Stages declare"}, services: map[string]bool{}, into: make([][]*delivery.StageObject, len(envs))}
		accs[id], order = a, append(order, id)
		return a
	}
	for _, c := range installationChains(v) {
		var envs []string
		for _, r := range c {
			envs = append(envs, r.Name)
		}
		a := get(envs)
		a.ladder.Source = cmp.Or(c[0].Source, "the installation ladder")
		if slices.ContainsFunc(c, func(r delivery.LadderRung) bool { return r.Provenance == delivery.RungConfirmed }) {
			a.ladder.Provenance = "confirmed"
		}
	}
	onLadder := map[string]string{}
	for _, c := range stageChains(stages) {
		a := get(c.envs)
		for i, st := range c.stages {
			a.services[st.Spec.Service.Name] = true
			if st.Metadata.Name == "" { // another cluster's Stage: nothing of it is read here
				continue
			}
			k := delivery.StageKey(st.Metadata, st.Metadata.Name)
			if _, seen := onLadder[k]; !seen {
				onLadder[k] = a.ladder.ID
			}
			if !slices.Contains(a.into[i], st) {
				a.into[i] = append(a.into[i], st)
			}
		}
	}
	production := v.Production()
	opsOf := operationsByStage(ops)
	release, _ := stepOps(ops)
	out := make([]DeliveryLadder, 0, len(order))
	for _, id := range order {
		a := accs[id]
		a.ladder.Services = len(a.services)
		for i := 1; i < len(a.ladder.Stations); i++ {
			a.ladder.Segments = append(a.ladder.Segments, segmentOf(a.ladder.Stations[i-1], a.ladder.Stations[i], a.into[i], production, opsOf, release, minScores))
		}
		out = append(out, a.ladder)
	}
	// Declared first (the chart's own), then the ladders most services follow.
	slices.SortStableFunc(out, func(x, y DeliveryLadder) int {
		return cmp.Or(cmp.Compare(rankOf(x), rankOf(y)), cmp.Compare(y.Services, x.Services), cmp.Compare(x.Name, y.Name))
	})
	out = out[:min(len(out), maxLadders)]
	for i := range out {
		out[i].Colour = i % 6
	}
	return out, onLadder
}

// markPlatform sets Platform on every gate of ladders: a gate the platform
// map names (its YAML declares the gate block on the step) is the platform's;
// any other is added by the services' Stages, however many run it (unified
// audit round 1, U11: one rule, so the map's counts match the YAML plus the
// Stages). A gate of wide, the same step over every Stage the caller may read
// (the step of the ladder of the same id, else of any ladder; ladders' own
// when wide has neither), that no Stage the read kept runs is listed too,
// with no Stage and clear (nothing the read kept waits on it), so a read
// narrowed to a team or a service lists the step's checks as the fleet's does.
func markPlatform(ladders, wide []DeliveryLadder) {
	for i := range ladders {
		for k := range ladders[i].Segments {
			seg := &ladders[i].Segments[k]
			w := cmp.Or(wideSegment(wide, ladders[i].ID, seg.From, seg.To), seg)
			for _, wg := range w.Gates {
				if w != seg && !slices.ContainsFunc(seg.Gates, func(x SegmentGate) bool { return x.Type == wg.Type }) {
					seg.Gates = append(seg.Gates, SegmentGate{Type: wg.Type, Rule: wg.Rule + " (on other Stages of this step)", State: GateClear, Block: wg.Block})
				}
			}
			slices.SortStableFunc(seg.Gates, func(a, b SegmentGate) int {
				return cmp.Compare(slices.Index(mapGateOrder, a.Type), slices.Index(mapGateOrder, b.Type))
			})
			for g := range seg.Gates {
				seg.Gates[g].Platform = seg.Gates[g].Block != ""
			}
		}
	}
}

// wideSegment is the step from > to of the ladder id in wide, else of the
// first ladder that takes it; nil when none does.
func wideSegment(wide []DeliveryLadder, id, from, to string) *LadderSegment {
	var first *LadderSegment
	for i := range wide {
		for k := range wide[i].Segments {
			if s := &wide[i].Segments[k]; s.From == from && s.To == to {
				if wide[i].ID == id {
					return s
				}
				first = cmp.Or(first, s)
			}
		}
	}
	return first
}

// rankOf puts the installation ladder before the ladders only Stages declare.
func rankOf(l DeliveryLadder) int {
	if strings.HasPrefix(l.Source, "the upstream links") {
		return 1
	}
	return 0
}

// operationsByStage are the operations that have not concluded, by Stage key.
func operationsByStage(ops []delivery.OperationObject) map[string][]*delivery.OperationObject {
	out := map[string][]*delivery.OperationObject{}
	for i := range ops {
		if o := &ops[i]; o.Status.Phase != delivery.PhaseConcluded {
			k := delivery.StageKey(o.Metadata, o.Spec.Stage)
			out[k] = append(out[k], o)
		}
	}
	return out
}

// segmentOf is the step from to to: the gates its Stages run, one per type,
// each judged from their open operations.
func segmentOf(from, to string, into []*delivery.StageObject, production []string, opsOf, release map[string][]*delivery.OperationObject, minScores map[string]int) LadderSegment {
	seg := LadderSegment{From: from, To: to, Stages: len(into), Gates: []SegmentGate{}}
	byType := map[string]*SegmentGate{}
	states, holds, mixed := map[string]string{}, map[string]int{}, map[string]bool{}
	// the readiness gate names the minimums its Stages' contracts declare, one
	// figure or the range they span; a Stage whose contract declares no
	// readiness has no minimum, so the gate is unknown there, said once
	undeclared, lo, hi := 0, -1, -1
	for _, st := range into {
		key := delivery.StageKey(st.Metadata, st.Metadata.Name)
		// the gates the Stage's own step evaluation judges (judgedGates over judgeGates, the one judgement the step
		// evaluation reads): the ladder step is ONE fold of its Stages' evaluations, so a gate the evaluation adds
		// (a person a change needs) is the ladder's too, and no rule here decides a Stage's gates a second time (RC10)
		base := stageGates(st, production, minScores)
		j := gateJudgement{env: st.Spec.Environment, approvals: []StepApproval{}}
		if op := candidateOf(st, release[key]); op != nil {
			j = judgementOf(op, st.Spec.Environment, "")
		}
		j.stage = key
		for _, g := range judgedGates(base, j) {
			if g.Type == GateTypeReadiness {
				if m, ok := minScores[delivery.StageKey(st.Metadata, st.Metadata.Name)]; !ok {
					undeclared++
				} else {
					lo, hi = minOr(lo, m), max(hi, m)
				}
			}
			if have := byType[g.Type]; have != nil {
				have.on[key] = true
				mixed[g.Type] = mixed[g.Type] || (g.Type != GateTypeReadiness && have.Rule != g.Rule)
				continue
			}
			g.on = map[string]bool{key: true}
			byType[g.Type] = &g
		}
		seg.Held += judgeAll(states, holds, base, opsOf[key], gateJudgement{env: st.Spec.Environment, stage: key})
	}
	// the gates of one group (facts.GateGroup: waves and an error budget are one progressive rollout) run on the same
	// Stages: a Stage runs the group once whichever of its gates it declares
	for t, g := range byType {
		for u, h := range byType {
			if t != u && facts.GateGroup(t) == facts.GateGroup(u) {
				maps.Copy(g.on, h.on)
			}
		}
	}
	for _, t := range gateTypeOrder {
		g := byType[t]
		if g == nil {
			continue
		}
		g.Stages = len(g.on) // the Stages whose own evaluation judges it
		if t == GateTypeReadiness && lo >= 0 {
			g.Rule = readinessRuleOf(lo, hi, undeclared)
			g.Threshold = &facts.GateThreshold{MinScore: &lo}
			if hi != lo {
				g.Threshold.MaxScore = &hi
			}
		}
		switch {
		case g.Stages < len(into):
			g.Rule += " (on " + strconv.Itoa(g.Stages) + " of " + strconv.Itoa(len(into)) + " Stages)"
		case mixed[t]:
			g.Rule += " (other Stages differ)"
		}
		g.State, g.Holds = cmp.Or(states[t], GateClear), holds[t]
		seg.Gates = append(seg.Gates, *g)
	}
	return seg
}

// readinessRuleOf is the readiness gate's rule: the minimum its Stages'
// contracts declare, or the range they span, and how many declare none.
func readinessRuleOf(lo, hi, undeclared int) string {
	rule := readinessRule + " of " + strconv.Itoa(lo)
	if hi != lo {
		rule += " to " + strconv.Itoa(hi) + ", by Stage"
	}
	if undeclared > 0 {
		rule += "; unknown on the " + strconv.Itoa(undeclared) + " whose contract declares no readiness"
	}
	return rule
}

// judge marks in states, by gate type, how the step's one gate judgement
// (judgeGates, which the step evaluation reads) judges o on gates: a gate that
// fails or waits for a person holds, and counts o in holds; one Pacto cannot
// tell is unknown; one a person approved or accepted past is clear. Only a
// change that moves a version passes a step's release gates: a held restore,
// backup or any other one-off request is never counted as the step waiting
// (cold test 17 C9); judge reports whether o is one. at is the Stage o moves on (its environment and key): o is
// judged as the Stage's own step evaluation judges a change (judgementOf on its environment), so a gate the Stage does
// not run here never holds the ladder's step (RC10 debt 2: one judgement, never a step-less second one).
func judge(states map[string]string, holds map[string]int, gates []SegmentGate, o *delivery.OperationObject, at gateJudgement) bool {
	if _, release := promotionVerbs[o.Spec.Type]; !release {
		return false
	}
	j := judgementOf(o, at.env, "")
	j.stage = at.stage
	for _, r := range judgeGates(gates, j) {
		switch r.Result {
		case StepFail, StepWaiting:
			states[r.Type] = GateHolding
			holds[r.Type]++
		case StepUnknown:
			if states[r.Type] != GateHolding {
				states[r.Type] = GateUnknown
			}
		}
	}
	return true
}

// judgeAll judges each of ops on gates (judge) and counts the release changes
// among them held for a person's decision.
func judgeAll(states map[string]string, holds map[string]int, gates []SegmentGate, ops []*delivery.OperationObject, at gateJudgement) int {
	held := 0
	for _, o := range ops {
		if judge(states, holds, gates, o, at) && o.Status.Phase == delivery.PhaseHeld {
			held++
		}
	}
	return held
}

// GateHold is what one gate type holds now over every step it guards.
type GateHold struct {
	Type    string `json:"type"`
	Holds   int    `json:"holds" doc:"Changes it holds over every step, each step counted once however many ladders draw it"`
	Unknown bool   `json:"unknown,omitempty" doc:"A change's verdict on it is Unknown on some step: what it holds there is unknown, never counted as passed"`
}

// gateHolds is what each gate type holds over every step of ladders, a step
// drawn by several ladders counted once: the one figure the gate dialog, the
// drawing's gate label and Build say.
func gateHolds(ladders []DeliveryLadder) []GateHold {
	by, seen := map[string]*GateHold{}, map[string]bool{}
	for _, l := range ladders {
		for _, seg := range l.Segments {
			if seen[seg.From+">"+seg.To] {
				continue
			}
			seen[seg.From+">"+seg.To] = true
			for _, g := range seg.Gates {
				h := by[g.Type]
				if h == nil {
					h = &GateHold{Type: g.Type}
					by[g.Type] = h
				}
				h.Holds += g.Holds
				h.Unknown = h.Unknown || g.State == GateUnknown
			}
		}
	}
	out := []GateHold{}
	for _, t := range mapGateOrder {
		if h := by[t]; h != nil {
			out = append(out, *h)
		}
	}
	return out
}

// typedVerdicts are a change's verdicts on one gate type: a failing, an
// unknown and a passing one (nil when none).
type typedVerdicts struct{ fail, unknown, pass *delivery.Verdict }

// gateVerdicts sorts vs by the gate type each shows as (gateTypeOfVerdict),
// leaving out the pre-gates no step draws: the one classification the step
// evaluation's gate judgement (judgeGates) reads.
func gateVerdicts(vs []delivery.Verdict) map[string]typedVerdicts {
	out := map[string]typedVerdicts{}
	for i, v := range vs {
		t := gateTypeOfVerdict(v.Gate)
		if t == "" {
			continue
		}
		tv := out[t]
		switch v.Result {
		case delivery.Fail:
			tv.fail = &vs[i]
		case delivery.Pass:
			tv.pass = &vs[i]
		default:
			tv.unknown = &vs[i]
		}
		out[t] = tv
	}
	return out
}

// gateTypeOfVerdict is the gate type a verdict's gate shows as; "" for the
// pre-gates every promote runs that no step draws.
func gateTypeOfVerdict(gate string) string {
	switch gate {
	case delivery.GateContract:
		return GateTypeCheck
	case delivery.GateImpact, delivery.GateDiff:
		return GateTypeImpact
	case delivery.GateReadiness:
		return GateTypeReadiness
	case delivery.GateVulnerabilities:
		return GateTypeVuln
	case delivery.GateErrorBudget:
		return GateTypeBudget
	case delivery.GateWaves:
		return GateTypeWaves
	case delivery.GateAutonomy:
		return GateTypePerson
	case delivery.GateRuntime, delivery.GateSuites:
		return GateTypeVerify
	}
	if strings.HasPrefix(gate, "pacto.") {
		return ""
	}
	return GateTypeVerify // a provider the Stage names
}

// minOr is the smaller of a and b, b when a is -1 (none yet).
func minOr(a, b int) int {
	if a < 0 {
		return b
	}
	return min(a, b)
}

// readinessRule is a readiness gate whose contract declares no minimum.
const readinessRule = "The declared readiness meets its minimum score"

// stageGates are the gates a promotion into st passes, in gateTypeOrder.
func stageGates(st *delivery.StageObject, production []string, minScores map[string]int) []SegmentGate {
	g := []SegmentGate{{Type: GateTypeCheck, Rule: "The contract check passes"}}
	if st.Spec.Gates.Impact.DeclaredConsumersOnly {
		g = append(g, SegmentGate{Type: GateTypeImpact, Rule: "No declared consumer breaks"})
	} else {
		g = append(g, SegmentGate{Type: GateTypeImpact, Rule: "No consumer breaks; a break with no consumer in sight waits for a person"})
	}
	if delivery.ProductionEnvironment(st.Spec.Environment, production) {
		rule, th := readinessRule, (*facts.GateThreshold)(nil)
		if m, ok := minScores[delivery.StageKey(st.Metadata, st.Metadata.Name)]; ok {
			rule += " of " + strconv.Itoa(m)
			th = &facts.GateThreshold{MinScore: &m}
		}
		g = append(g, SegmentGate{Type: GateTypeReadiness, Rule: rule, Threshold: th})
	}
	if v := st.Spec.Gates.Vulnerabilities; v != nil {
		// a severity or a scan age the Stage leaves out is the installation's, said as such, never a figure made up here
		g = append(g, SegmentGate{Type: GateTypeVuln, Rule: "No open vulnerability at or above " + cmp.Or(v.MinSeverity, "the installation's severity") +
			" in a signed scan no older than " + cmp.Or(v.MaxScanAge, "the installation's scan age"), Threshold: &facts.GateThreshold{Severity: v.MinSeverity, MaxScanAge: v.MaxScanAge}})
	}
	if b := st.Spec.Gates.ErrorBudget; b != nil {
		g = append(g, SegmentGate{Type: GateTypeBudget, Rule: "At least " + strconv.Itoa(b.Min) + "% of the error budget remains", Threshold: &facts.GateThreshold{BudgetMin: &b.Min}})
	}
	if w := st.Spec.Gates.Waves; w != nil {
		g = append(g, SegmentGate{Type: GateTypeWaves, Rule: "Moves in " + strconv.Itoa(w.Waves) + " waves, each verified before the next", Threshold: &facts.GateThreshold{Waves: &w.Waves, Sizes: w.Sizes, Wait: w.Wait}})
	}
	switch lvl := st.Status.Level; {
	case st.Spec.Approval.Always:
		g = append(g, SegmentGate{Type: GateTypePerson, Rule: "A person approves every promotion"})
	case lvl == "" || lvl == delivery.LevelObserve || lvl == delivery.LevelAdvise:
		g = append(g, SegmentGate{Type: GateTypePerson, Rule: "A person approves: the Stage is at level " + string(cmp.Or(lvl, delivery.LevelObserve))})
	}
	if checks := st.Spec.Gates.Verify.Checks; len(checks) > 0 {
		names := make([]string, 0, len(checks))
		for _, c := range checks {
			names = append(names, c.Name)
		}
		g = append(g, SegmentGate{Type: GateTypeVerify, Rule: "Verified after release by " + strings.Join(names, ", ")})
	}
	if w := st.Spec.Gates.Verify.Window; w != "" {
		g = append(g, SegmentGate{Type: GateTypeSoak, Rule: "Judged over " + w + " after release", Threshold: &facts.GateThreshold{Window: w}})
	}
	return g
}

// movingChanges are the version changes (the pointer facet) of ops that have not concluded on
// a Stage of byKey, held ones first, then by environment and service, at
// most maxMoving. read names the versions. How many there are is the facts'
// (delivery.moving and delivery.envChanges count allMovingChanges), never a
// second count here.
func movingChanges(ops []delivery.OperationObject, byKey map[string]*delivery.StageObject, onLadder map[string]string, read map[string]delivery.Described) []MovingChange {
	out := allMovingChanges(ops, byKey, onLadder, read)
	return out[:min(len(out), maxMoving)]
}

// allMovingChanges is every moving change, never cut: the rows the fact
// delivery.envChanges counts (pkg/facts) and movingChanges pages.
func allMovingChanges(ops []delivery.OperationObject, byKey map[string]*delivery.StageObject, onLadder map[string]string, read map[string]delivery.Described) []MovingChange {
	out := []MovingChange{}
	for _, o := range ops {
		k := delivery.StageKey(o.Metadata, o.Spec.Stage)
		st := byKey[k]
		if t, _ := delivery.TypeByID(o.Spec.Type); st == nil || o.Status.Phase == delivery.PhaseConcluded || t.Facet != delivery.FacetPointer {
			continue
		}
		m := MovingChange{Cluster: o.Metadata.Cluster, Namespace: o.Metadata.Namespace, Name: o.Metadata.Name, Stage: o.Spec.Stage,
			Service: st.Spec.Service.Name, Type: o.Spec.Type, Version: read[o.Spec.Params.To].Version, Environment: st.Spec.Environment,
			Ladder: onLadder[k], Phase: o.Status.Phase, Reason: cmp.Or(o.Status.Question, o.Status.Message)}
		if up := upstreamStageOf(st, byKey); up != nil {
			m.From = up.Spec.Environment
		}
		if p := o.Status.Plan; p != nil {
			m.Decision = p.Floor.Decision
		}
		m.State, m.Progress = movingState(o, st)
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b MovingChange) int {
		return cmp.Or(cmp.Compare(stateRank(a.State), stateRank(b.State)), cmp.Compare(a.Environment, b.Environment), cmp.Compare(a.Service, b.Service), cmp.Compare(a.Name, b.Name))
	})
	return out
}

func stateRank(s string) int { return slices.Index([]string{"waiting", "verifying", "moving"}, s) }

// movingState is where o is and, while it verifies, how many of st's verify
// gates (its checks and the contract check that always verifies) passed.
func movingState(o delivery.OperationObject, st *delivery.StageObject) (string, *MovingProgress) {
	switch o.Status.Phase {
	case delivery.PhaseHeld:
		return "waiting", nil
	case delivery.PhaseVerifying:
		p := &MovingProgress{Total: len(st.Spec.Gates.Verify.Checks) + 1}
		n := 0
		for _, v := range o.Status.Verdicts {
			if v.Phase == "verify" {
				n++
				if v.Result == delivery.Pass {
					p.Done++
				}
			}
		}
		p.Total = max(p.Total, n)
		return "verifying", p
	}
	return "moving", nil
}

// liveMap is the metro map's part of the environments answer: the ladders
// of stages and v and the changes moving on stages, with the versions they
// move to read through api.
func liveMap(ctx context.Context, api DeliveryAPI, stages []delivery.StageObject, ops []delivery.OperationObject, v *delivery.EnvironmentsView) ([]DeliveryLadder, []MovingChange) {
	ladders, onLadder := deliveryLadders(stages, ops, v, readinessMinimums(ctx, api, stages, v.Production()))
	byKey := map[string]*delivery.StageObject{}
	for i := range stages {
		byKey[delivery.StageKey(stages[i].Metadata, stages[i].Metadata.Name)] = &stages[i]
	}
	var on []digestsOn
	for _, o := range ops {
		if st := byKey[delivery.StageKey(o.Metadata, o.Spec.Stage)]; st != nil && o.Status.Phase != delivery.PhaseConcluded {
			on = append(on, digestsOn{st, []string{o.Spec.Params.To}})
		}
	}
	return ladders, movingChanges(ops, byKey, onLadder, describedAll(ctx, api, nil, on...))
}

// readinessMinimums are, by Stage key, the readiness minimum the contract each
// production Stage runs declares: its readiness.minScore, 100 when it declares
// readiness with none. A Stage whose contract cannot be read, or declares no
// readiness, is left out, so its gate names no figure.
func readinessMinimums(ctx context.Context, api DeliveryAPI, stages []delivery.StageObject, production []string) map[string]int {
	var at []*delivery.StageObject
	for i := range stages {
		if st := &stages[i]; st.Metadata.Name != "" && st.Status.Pointer != "" && delivery.ProductionEnvironment(st.Spec.Environment, production) {
			at = append(at, st)
		}
	}
	out := map[string]int{}
	for i, r := range describeAll(ctx, api, len(at), func(i int) (*delivery.StageObject, string) { return at[i], at[i].Status.Pointer }) {
		if r.Bundle == nil || r.Bundle.Contract == nil || r.Bundle.Contract.Readiness == nil {
			continue
		}
		m := 100
		if p := r.Bundle.Contract.Readiness.MinScore; p != nil {
			m = *p
		}
		out[delivery.StageKey(at[i].Metadata, at[i].Metadata.Name)] = m
	}
	return out
}

// temporaryEnvironments are the temporary environments of the fleet as the
// caller sees it, of the services that match q and service; none on a host
// with no fleet, and a fleet that cannot be read marks l partial and names
// none.
func (s *Server) temporaryEnvironments(ctx context.Context, in *environmentsInput, l *Listing) []fleet.TemporaryEnvironment {
	if s.opts.Fleet == nil {
		return []fleet.TemporaryEnvironment{}
	}
	q, err := s.fleetQuery(ctx)
	if err != nil {
		l.Completeness, l.Unreadable = "partial", append(l.Unreadable, "the temporary environments: the fleet snapshot is unavailable")
		return []fleet.TemporaryEnvironment{}
	}
	return filter(q.TemporaryEnvironments(s.now()), func(e fleet.TemporaryEnvironment) bool {
		return matches(in.Q, e.Service) && (in.Service == "" || e.Service == in.Service)
	})
}
