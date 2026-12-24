package dashboard

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// inflightShown is how many moves and decisions the in-flight read names:
// Home's Now strip lists a few and links the rest to Delivery.
const inflightShown = 3

// inflightWindow is how far back a concluded change still counts as a move.
const inflightWindow = 24 * time.Hour

// InflightMove is one change moving now or concluded in the last 24 hours.
type InflightMove struct {
	Cluster     string           `json:"cluster,omitempty" doc:"The cluster the operation was read from, when the answer reads several"`
	Namespace   string           `json:"namespace"`
	Name        string           `json:"name"`
	Stage       string           `json:"stage"`
	Service     string           `json:"service" doc:"The service the Stage delivers"`
	Environment string           `json:"environment" doc:"The environment the Stage delivers to"`
	Type        string           `json:"type"`
	ToVersion   string           `json:"toVersion,omitempty" doc:"The version the change moves to, when its artifact could be read"`
	Phase       delivery.Phase   `json:"phase"`
	Outcome     delivery.Outcome `json:"outcome,omitempty"`
	At          string           `json:"at,omitempty" doc:"When the change last moved: finished, applied, started or admitted, the newest it has"`
}

// InflightDecision is one change held for a person.
type InflightDecision struct {
	InboxItem
	MayDecide bool `json:"mayDecide" doc:"The promoter would count the caller's decision on it (the inbox lists it)"`
}

type inflightInput struct{ ShowingInput }

type inflightOutput struct {
	Body struct {
		Listing
		Showing
		Moving  int            `json:"moving" doc:"Changes the promoter is carrying out now: pending, running or verifying"`
		AtGate  int            `json:"atGate" doc:"Changes held at a gate for a person"`
		Held    int            `json:"held" doc:"Stages that stopped promoting: frozen or on auto-hold"`
		NeedYou int            `json:"needYou" doc:"Of the changes at a gate, those whose decision by the caller the promoter would count; a change whose update rights could not be checked is left out and marks the answer partial"`
		Moves   []InflightMove `json:"moves" doc:"At most 3 changes on Stages the caller can read, moving now or concluded in the last 24 hours, newest first"`
		// AllDecisions is every change at a gate on Stages the caller can read
		// (GET /api/facts counts them: todo.decide, step.held); Decisions shows 3.
		AllDecisions []InflightDecision `json:"-"`
		Decisions    []InflightDecision `json:"decisions" doc:"At most 3 changes at a gate on Stages the caller can read, the ones the caller may decide first, each group newest held first"`
	}
}

// deliveryInflight is the fleet-wide summary of what moves through delivery
// now: Home's Now strip.
func (s *Server) deliveryInflight(ctx context.Context, in *inflightInput) (*inflightOutput, error) {
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	caller, err := api.WhoAmI(ctx)
	if err != nil {
		return nil, err
	}
	stages, ops, l, f, err := s.listsAll(ctx, api, true)
	if err != nil {
		return nil, err
	}
	stages, ops, sh, err := s.showing(ctx, in.ShowingInput, stages, ops)
	if err != nil {
		return nil, err
	}
	// The held changes the caller's inbox lists (errored ones are not asked).
	need, _, unchecked := inboxQueues(ctx, ops, "", nil, caller, f.access(stages))
	need = decidable(ctx, api, &l, need, delivery.StagesByName(stages))
	out := &inflightOutput{}
	b := &out.Body
	b.Listing, b.Showing, b.NeedYou = uncheckedPartial(l, caller, unchecked), sh, len(need)
	for _, st := range stages {
		b.Held += b2n(st.Status.Frozen || st.Status.AutoHold)
	}
	byStage := delivery.StagesByName(stages)
	var moves, gated []delivery.OperationObject
	b.Moving, b.AtGate, moves, gated = splitInflight(ops, byStage, s.now().Add(-inflightWindow).UTC().Format(time.RFC3339))
	b.Moves = inflightMoves(ctx, f, newestFirst(moves, movedAt), byStage)
	// The caller's own decisions first, so Home's Waiting for you lists what waits for them.
	b.AllDecisions = inflightDecisions(gated, byStage, need)
	b.Decisions = inflightDecisions(newestFirst(gated, func(o delivery.OperationObject) string {
		return strconv.Itoa(b2n(inNeed(need, inboxItem(o)))) + o.Status.Times.Held
	}), byStage, need)
	items := make([]InboxItem, len(b.Decisions))
	for i := range b.Decisions {
		items[i] = b.Decisions[i].InboxItem
	}
	holdItems(ctx, api, &b.Listing, items, byStage)
	for i := range b.Decisions {
		b.Decisions[i].InboxItem = items[i] // need left out a held step's change, so MayDecide is false there
	}
	return out, nil
}

// splitInflight counts the changes moving and at a gate, and returns those on
// Stages in byStage that moved since (RFC 3339) and those held.
func splitInflight(ops []delivery.OperationObject, byStage map[string]*delivery.StageObject, since string) (moving, atGate int, moves, gated []delivery.OperationObject) {
	for _, o := range ops {
		now := o.Status.Phase == delivery.PhasePending || o.Status.Phase == delivery.PhaseRunning || o.Status.Phase == delivery.PhaseVerifying
		held := o.Status.Phase == delivery.PhaseHeld
		moving, atGate = moving+b2n(now), atGate+b2n(held)
		if byStage[delivery.StageKey(o.Metadata, o.Spec.Stage)] == nil {
			continue // a Stage the caller cannot read: counted, never named
		}
		switch {
		case held:
			gated = append(gated, o)
		case now || o.Status.Phase == delivery.PhaseConcluded && movedAt(o) >= since:
			moves = append(moves, o)
		}
	}
	return moving, atGate, moves, gated
}

// b2n is 1 for true.
func b2n(v bool) int {
	if v {
		return 1
	}
	return 0
}

// movedAt is when o last moved, as RFC 3339 so it compares as text.
func movedAt(o delivery.OperationObject) string {
	t := o.Status.Times
	return cmp.Or(t.Finished, t.Applied, t.Started, t.Admitted)
}

// newestFirst is the first inflightShown of ops, newest at first.
func newestFirst(ops []delivery.OperationObject, at func(delivery.OperationObject) string) []delivery.OperationObject {
	slices.SortStableFunc(ops, func(a, c delivery.OperationObject) int { return cmp.Compare(at(c), at(a)) })
	return ops[:min(len(ops), inflightShown)]
}

// inflightMoves describes ops, reading the versions they move to in one go.
func inflightMoves(ctx context.Context, api DeliveryAPI, ops []delivery.OperationObject, byStage map[string]*delivery.StageObject) []InflightMove {
	var on []digestsOn
	for _, o := range ops {
		on = append(on, digestsOn{byStage[delivery.StageKey(o.Metadata, o.Spec.Stage)], []string{o.Spec.Params.To}})
	}
	read := describedAll(ctx, api, nil, on...)
	out := []InflightMove{}
	for _, o := range ops {
		st := byStage[delivery.StageKey(o.Metadata, o.Spec.Stage)]
		out = append(out, InflightMove{Cluster: o.Metadata.Cluster, Namespace: o.Metadata.Namespace, Name: o.Metadata.Name, Stage: o.Spec.Stage,
			Service: st.Spec.Service.Name, Environment: st.Spec.Environment, Type: o.Spec.Type, ToVersion: read[o.Spec.Params.To].Version,
			Phase: o.Status.Phase, Outcome: o.Status.Outcome, At: movedAt(o)})
	}
	return out
}

// inflightDecisions describes the held ops, marking those in need (the
// caller's inbox).
func inflightDecisions(ops []delivery.OperationObject, byStage map[string]*delivery.StageObject, need []InboxItem) []InflightDecision {
	out := []InflightDecision{}
	for _, o := range ops {
		it := inboxItem(o)
		it.Service = byStage[it.key()].Spec.Service.Name
		out = append(out, InflightDecision{InboxItem: it, MayDecide: inNeed(need, it)})
	}
	return out
}

// inNeed reports whether it is one of the caller's inbox items.
func inNeed(need []InboxItem, it InboxItem) bool {
	return slices.ContainsFunc(need, func(n InboxItem) bool {
		return n.Cluster == it.Cluster && n.Namespace == it.Namespace && n.Name == it.Name
	})
}
