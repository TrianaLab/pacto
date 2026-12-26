package main

import (
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// expiredDecisionName is the decision the audit opens after it stopped
// waiting (unified audit round 1, U44): #/delivery/decisions/<ns>/<name>.
const expiredDecisionName = "pay-agent-promote-expired"

// expiredDecision seeds one promotion that waited for a person until its
// time ran out: a copy of pay-agent's held promote (else the first held
// promote), asked three days earlier and concluded Expired, so every
// decision page has a fixture of a decision nobody can take any more.
func (d *demoDelivery) expiredDecision() {
	d.mu.Lock()
	defer d.mu.Unlock()
	var src *delivery.OperationObject
	for _, o := range d.ops {
		if o.Spec.Type != delivery.TypePromote || o.Status.Phase != delivery.PhaseHeld {
			continue
		}
		if src == nil || (o.Spec.Stage == "pay-agent" && src.Spec.Stage != "pay-agent") {
			src = o
		}
	}
	if src == nil {
		return
	}
	// asked again three days earlier as the promoter admitted it, then concluded Expired once its time ran out
	req := delivery.Request{Namespace: src.Metadata.Namespace, Stage: src.Spec.Stage, Type: src.Spec.Type, From: src.Spec.Params.From,
		To: src.Spec.Params.To, Reason: src.Spec.Reason, CorrelationID: src.Spec.CorrelationID}
	if b := src.Spec.OnBehalfOf; b != nil {
		req.OnBehalfOf = b.User
	}
	p, spec, err := d.plan(req, personaOf(src.Spec.Actor.User))
	if err != nil || p.Predicted != delivery.PredictHeld {
		return
	}
	o := d.admit(d.stage(src.Metadata.Namespace, src.Spec.Stage), spec, p,
		delivery.ObjectMeta{Namespace: src.Metadata.Namespace, Name: expiredDecisionName, UID: "op-" + expiredDecisionName}, d.now().Add(-72*time.Hour))
	o.Status.Message = "nobody decided within the 72 hours the Stage allows, so it stopped waiting"
	d.conclude(o, delivery.Expired, "")
}
