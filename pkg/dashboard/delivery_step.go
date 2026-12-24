package dashboard

import (
	"context"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// StepHold is what holds a step apart from its gates and decisions (unified
// audit R10-03, RC10): a paused promoter (nothing applies until it reads the
// Stage again; no person decides it) or a freeze (nothing promotes until a
// person unfreezes it). A held step offers no decision on any surface.
type StepHold struct {
	Kind string `json:"kind" enum:"paused,frozen" doc:"paused: the promoter is down or degraded for the Stage; frozen: a person or an incident froze it"`
	Why  string `json:"why,omitempty" doc:"Why, in the promoter's words"`
}

// stepHold is the one evaluation of what holds the step into st (nil when
// nothing does). paused is the Stage's pause (pausesOf), nil when it runs. A
// pause is said before a freeze: while paused, nothing reads the freeze.
func stepHold(st *delivery.StageObject, paused *delivery.Paused) *StepHold {
	switch {
	case st == nil:
		return nil
	case paused != nil:
		return &StepHold{Kind: "paused", Why: paused.Message}
	case st.Status.Frozen:
		return &StepHold{Kind: "frozen", Why: st.Status.FrozenReason}
	}
	return nil
}

// holdItems sets each held item's step hold from its Stage, reading the pauses
// of those Stages once. An item on a Stage the caller cannot read keeps none.
func holdItems(ctx context.Context, api DeliveryAPI, l *Listing, items []InboxItem, byStage map[string]*delivery.StageObject) {
	var on []delivery.StageObject
	for _, it := range items {
		if st := byStage[it.key()]; st != nil {
			on = append(on, *st)
		}
	}
	if len(on) == 0 {
		return
	}
	paused := pausesOf(ctx, api, l, on)
	for i, it := range items {
		items[i].Hold = stepHold(byStage[it.key()], paused[it.key()])
	}
}

// decidable keeps, of the held changes waiting on the caller, those whose
// step nothing holds: a paused or frozen step's change waits on no person
// (stepHold), so no inbox, To decide list, Home row or Stage header offers it.
// The operation read says why (heldActions).
func decidable(ctx context.Context, api DeliveryAPI, l *Listing, held []InboxItem, byStage map[string]*delivery.StageObject) []InboxItem {
	holdItems(ctx, api, l, held, byStage)
	// a change in another cluster is decided there (read-only here, with its command): it stays listed
	return slices.DeleteFunc(held, func(it InboxItem) bool { return it.Cluster == "" && it.Hold.blocks(it.Decision) })
}

// blocks reports whether h keeps decision d from counting (unified audit
// RC10: a paused or frozen step never offers Approve). A pause keeps every
// decision: nothing applies until the promoter reads the Stage again. A
// freeze keeps Approve: nothing promotes until a person unfreezes the Stage.
// It keeps accept-unknown offered, the decision that ends a freeze a
// verification left Unknown.
func (h *StepHold) blocks(d delivery.Decision) bool {
	return h != nil && (h.Kind == "paused" || h.Kind == "frozen" && d == delivery.Approve)
}

// decisionRefusalOf is the refusal a held step gives a decision it blocks
// (heldActions calls it only once h blocked one).
func (h *StepHold) decisionRefusalOf() string {
	if h.Kind == "frozen" {
		return string(refusal.StageFrozen)
	}
	return string(refusal.StagePaused)
}

// heldActions drops the decision h blocks from acts and names why: the one rule the operation read, the inbox,
// Home and the Stage page offer Approve by. Reject stays: turning a change
// down moves nothing.
func heldActions(acts []string, refusal string, h *StepHold) ([]string, string) {
	out := slices.DeleteFunc(slices.Clone(acts), func(a string) bool {
		return (a == string(delivery.Approve) || a == string(delivery.AcceptUnknown)) && h.blocks(delivery.Decision(a))
	})
	if len(out) == len(acts) {
		return acts, refusal
	}
	return out, h.decisionRefusalOf()
}

// operationHold is the step hold of the Stage an operation read: its pause
// read for that Stage alone.
func operationHold(ctx context.Context, api DeliveryAPI, st *delivery.StageObject) *StepHold {
	if st == nil {
		return nil
	}
	if st.Metadata.Cluster != "" {
		// ponytail: a member cluster's pause is judged from the heartbeats the
		// board reads (Listing.seen); one operation read has none, so only its
		// freeze is said here.
		return stepHold(st, nil)
	}
	return stepHold(st, pausesOf(ctx, api, &Listing{}, []delivery.StageObject{*st})[delivery.StageKey(st.Metadata, st.Metadata.Name)])
}
