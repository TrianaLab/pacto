package delivery

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// conflictWavePending prefixes the conflict pacto.waves adds while a wave
// before the Stage's own has not verified the version: the promote waits.
const conflictWavePending = string(refusal.WavePending) + ": "

// wavesGate plans pacto.waves on a promote into a Stage that opts into it:
// the verdict, the waves on the plan, and what its code asks. A promote
// another gate already failed plans none: it is refused anyway.
func wavesGate(in PlanInput, p *Plan) {
	g := in.Stage.Gates.Waves
	if g == nil || slices.ContainsFunc(p.Verdicts, Verdict.Refuses) {
		return
	}
	v, w := wavesVerdict(in, *g)
	v.Gate, v.Phase = GateWaves, "pre"
	if differ := wavesMismatch(in, *g); len(differ) > 0 {
		v.Citation["note"] = string(refusal.WavesMismatch)
		v.Message += "; " + strings.Join(differ, ", ") + " declare other waves (" + string(refusal.WavesMismatch) + ")"
	}
	p.Verdicts, p.Waves = append(p.Verdicts, v), w
	switch v.Citation["code"] {
	case string(refusal.WavePending):
		p.Conflicts = append(p.Conflicts, conflictWavePending+GateWaves+": "+v.Message)
	case string(refusal.WaveFailed):
		holdFor(p, Approve, GateWaves+": "+v.Message, GateWaves+": "+v.Message+". Approve the next wave of "+short(p.To)+"?")
	case string(refusal.WavesUnknown):
		holdUnknown(p, v, GateWaves+" is unknown: "+v.Message, GateWaves+" is unknown: "+v.Message+". Accept the unknown?")
	}
}

// wavesMismatch are the Stages of in's service in its environment, in this
// cluster, whose gates.waves differs from g, the Stage's own, by key. A
// Stage of another cluster carries no spec, so it is not compared.
func wavesMismatch(in PlanInput, g WavesGate) []string {
	var out []string
	self := StageKey(ObjectMeta{Namespace: in.Namespace, Cluster: in.Cluster}, in.Name)
	for _, s := range in.Stages {
		key := StageKey(s.Metadata, s.Metadata.Name)
		if s.Spec.Service != in.Stage.Service || s.Spec.Environment != in.Stage.Environment || key == self {
			continue
		}
		if w := s.Spec.Gates.Waves; w == nil || w.Waves != g.Waves || w.Wait != g.Wait || !slices.Equal(w.Sizes, g.Sizes) {
			out = append(out, key)
		}
	}
	slices.Sort(out)
	return out
}

// wavesGateOf is the waves a progressive gate block declares.
func wavesGateOf(values map[string]any) WavesGate {
	wait, _ := values["wait"].(string)
	return WavesGate{Waves: number(values["waves"]), Sizes: stringList(values["sizes"]), Wait: wait}
}

// wavesVerdict judges where the Stage in falls among the waves g splits its
// targets into: Pass when every Stage of the waves before its own verified
// the version and the wait after them passed; Unknown cited WavePending
// while one has not, Fail cited WaveFailed when the version failed on one (a
// confirmed failure a person may approve past, see [Verdict.Refuses]), and
// WavesUnknown when Pacto cannot tell. The plan is nil only when the
// targets could not be split.
func wavesVerdict(in PlanInput, g WavesGate) (Verdict, *WavePlan) {
	var wait time.Duration
	if g.Wait != "" {
		d, err := time.ParseDuration(g.Wait)
		if err != nil || d < 0 {
			return waveVerdict(nil, Unknown, refusal.WavesUnknown, "the wait "+g.Wait+" is not a duration"), nil
		}
		wait = d
	}
	if in.StagesErr != nil {
		return waveVerdict(nil, Unknown, refusal.WavesUnknown, "the Stages of "+in.Stage.Service.Name+" in "+in.Stage.Environment+" could not be listed: "+in.StagesErr.Error()), nil
	}
	if in.PeerStagesErr != nil {
		return waveVerdict(nil, Unknown, refusal.WavesUnknown, "the Stages of "+in.Stage.Service.Name+" in "+in.Stage.Environment+" in other clusters could not all be read: "+in.PeerStagesErr.Error()), nil
	}
	targets, self, err := waveTargets(in)
	if err != nil {
		return waveVerdict(nil, Unknown, refusal.WavesUnknown, err.Error()), nil
	}
	cuts, err := waveCuts(g, len(targets))
	if err != nil {
		return waveVerdict(nil, Unknown, refusal.WavesUnknown, err.Error()), nil
	}
	plan := splitWaves(in, targets, self, cuts)
	if plan.Current == 1 {
		return waveVerdict(plan, Pass, "", fmt.Sprintf("wave 1 of %d goes first", len(plan.Waves))), plan
	}
	return earlierWaves(in, plan, targets, g.Wait, wait), plan
}

// waveVerdict is a pacto.waves verdict citing code and, with a plan, the
// Stage's wave and how many there are.
func waveVerdict(plan *WavePlan, r Result, code refusal.Code, msg string) Verdict {
	cite := map[string]string{}
	if code != "" {
		cite["code"] = string(code)
	}
	if plan != nil {
		cite["wave"], cite["waves"] = strconv.Itoa(plan.Current), strconv.Itoa(len(plan.Waves))
	}
	return Verdict{Result: r, Message: msg, Citation: cite}
}

// earlierWaves judges the waves before the Stage's own (plan.Current > 1):
// a failure holds, a Stage that has not verified waits, and so does the
// wait after the newest of them verified.
func earlierWaves(in PlanInput, plan *WavePlan, targets []StageObject, waitText string, wait time.Duration) Verdict {
	var failed []string
	verified, total := 0, 0
	for _, w := range plan.Waves[:plan.Current-1] {
		for _, t := range w.Stages {
			total++
			switch t.State {
			case WaveStateFailed:
				failed = append(failed, t.Stage)
			case WaveStateVerified:
				verified++
			}
		}
	}
	to, wave, earlier := short(in.Spec.Params.To), strconv.Itoa(plan.Current), fmt.Sprintf("waves 1-%d", plan.Current-1)
	switch {
	case len(failed) > 0:
		return waveVerdict(plan, Fail, refusal.WaveFailed, to+" failed on "+strings.Join(failed, ", ")+" in "+earlier+", so wave "+wave+" holds for a person")
	case verified < total:
		return waveVerdict(plan, Unknown, refusal.WavePending, fmt.Sprintf("%d of %d Stages of %s verified %s; wave %s waits", verified, total, earlier, to, wave))
	case wait == 0:
		return waveVerdict(plan, Pass, "", "every Stage of "+earlier+" verified "+to)
	case in.Now.IsZero():
		return waveVerdict(plan, Unknown, refusal.WavesUnknown, "Pacto has no clock to judge the wait by")
	}
	var last time.Time
	for _, s := range targets {
		key := StageKey(s.Metadata, s.Metadata.Name)
		if waveOf(plan, key) >= plan.Current {
			continue
		}
		at, err := time.Parse(time.RFC3339, s.Status.VerifiedAt)
		if err != nil {
			return waveVerdict(plan, Unknown, refusal.WavesUnknown, "when "+key+" verified "+to+" is not recorded")
		}
		if at.After(last) {
			last = at
		}
	}
	if until := last.Add(wait); in.Now.Before(until) {
		v := waveVerdict(plan, Unknown, refusal.WavePending, "every Stage of "+earlier+" verified "+to+"; wave "+wave+" waits until "+until.UTC().Format(time.RFC3339))
		v.Citation["until"] = until.UTC().Format(time.RFC3339)
		return v
	}
	return waveVerdict(plan, Pass, "", "every Stage of "+earlier+" verified "+to+" and the wait of "+waitText+" passed")
}

// The states of a wave and of a Stage in it.
const (
	WaveStateVerified = "verified"
	WaveStateFailed   = "failed"
	WaveStatePending  = "pending"
)

// waveTargets are the Stages that deliver in's service to its environment,
// the Stage itself included as in reads it, by StageKey, and the Stage's own
// key. Once Stages of other member clusters are read (PeerStages), every
// Stage carries its cluster, so each cluster orders the same Stages the
// same way; a cluster that cannot tell its own uid cannot place itself.
func waveTargets(in PlanInput) ([]StageObject, string, error) {
	home := ""
	if len(in.PeerStages) > 0 {
		if home = cmp.Or(in.Cluster, in.Place.Cluster); home == "" {
			return nil, "", errors.New("this cluster's uid is unknown, so its Stages cannot be placed among those of other clusters")
		}
	}
	key := func(s StageObject) string {
		m := s.Metadata
		m.Cluster = cmp.Or(m.Cluster, home)
		return StageKey(m, m.Name)
	}
	self := StageObject{Metadata: ObjectMeta{Name: in.Name, Namespace: in.Namespace, Cluster: cmp.Or(in.Cluster, home)}, Spec: in.Stage, Status: in.Status}
	out, seen := []StageObject{self}, map[string]bool{key(self): true}
	add := func(s StageObject) {
		s.Metadata.Cluster = cmp.Or(s.Metadata.Cluster, home)
		if k := key(s); !seen[k] {
			seen[k], out = true, append(out, s)
		}
	}
	for _, s := range in.Stages {
		if s.Spec.Service == in.Stage.Service && s.Spec.Environment == in.Stage.Environment {
			add(s)
		}
	}
	for _, s := range in.PeerStages {
		if s.Spec.Service == in.Stage.Service && SameEnvironment(s.Spec.Environment, in.Stage.Environment) {
			add(s)
		}
	}
	slices.SortFunc(out, func(a, b StageObject) int { return cmp.Compare(key(a), key(b)) })
	return out, key(self), nil
}

// waveCuts are the number of targets the waves up to each one cover, one
// per wave of g, the last total.
func waveCuts(g WavesGate, total int) ([]int, error) {
	if g.Waves < 1 {
		return nil, fmt.Errorf("the gate declares %s, and it needs at least one", words.Count(g.Waves, "wave", "waves"))
	}
	if len(g.Sizes) > 0 && len(g.Sizes) != g.Waves-1 {
		return nil, fmt.Errorf("the gate lists %s for %s: list one for every wave but the last", words.Count(len(g.Sizes), "siz", "sizes"), words.Count(g.Waves, "wave", "waves"))
	}
	cuts, prev := make([]int, g.Waves), 0
	for i := range cuts {
		n := total
		switch {
		case i == g.Waves-1:
		case len(g.Sizes) > 0:
			var err error
			if n, err = waveSize(g.Sizes[i], total); err != nil {
				return nil, err
			}
		default:
			n = ((i+1)*total + g.Waves - 1) / g.Waves
		}
		cuts[i] = min(max(n, prev), total)
		prev = cuts[i]
	}
	return cuts, nil
}

// waveSize is how many of total targets size covers: a count or a
// percentage, rounded up.
func waveSize(size string, total int) (int, error) {
	pct, isPct := strings.CutSuffix(size, "%")
	n, err := strconv.Atoi(pct)
	if err != nil || n < 1 || isPct && n > 100 {
		return 0, fmt.Errorf("the wave size %q is neither a count nor a percentage", size)
	}
	if isPct {
		return (n*total + 99) / 100, nil
	}
	return n, nil
}

// splitWaves places targets into the waves cuts end at, dropping a wave
// that holds none, with each Stage's state for in's version; self is the
// Stage's own key.
func splitWaves(in PlanInput, targets []StageObject, self string, cuts []int) *WavePlan {
	plan, start := &WavePlan{Waves: []Wave{}}, 0
	for _, end := range cuts {
		if end == start {
			continue
		}
		w := Wave{Number: len(plan.Waves) + 1, State: WaveStateVerified}
		for _, s := range targets[start:end] {
			t := WaveTarget{Stage: StageKey(s.Metadata, s.Metadata.Name), State: waveState(s.Status, in.Spec.Params.To)}
			if t.Stage == self {
				plan.Current = w.Number
			}
			switch {
			case t.State == WaveStateFailed:
				w.State = WaveStateFailed
			case t.State == WaveStatePending && w.State == WaveStateVerified:
				w.State = WaveStatePending
			}
			w.Stages = append(w.Stages, t)
		}
		plan.Waves, start = append(plan.Waves, w), end
	}
	return plan
}

// waveState is what a Stage whose status is st did with digest to.
func waveState(st StageStatus, to string) string {
	switch {
	case slices.Contains(st.FailedDigests, to):
		return WaveStateFailed
	case slices.Contains(st.Verified, to):
		return WaveStateVerified
	}
	return WaveStatePending
}

// waveOf is the wave the Stage key is in, 0 for none.
func waveOf(p *WavePlan, key string) int {
	for _, w := range p.Waves {
		if slices.ContainsFunc(w.Stages, func(t WaveTarget) bool { return t.Stage == key }) {
			return w.Number
		}
	}
	return 0
}
