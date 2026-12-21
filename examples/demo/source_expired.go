package main

import (
	"encoding/json"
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
	var c delivery.OperationObject
	if b, err := json.Marshal(src); err != nil || json.Unmarshal(b, &c) != nil {
		return
	}
	asked := d.now().Add(-72 * time.Hour)
	c.Metadata.Name, c.Metadata.UID, c.Metadata.CreationTimestamp = expiredDecisionName, "op-"+expiredDecisionName, stamp(asked)
	c.Status.Times.Started = stamp(asked)
	c.Status.Approvals = nil
	c.Status.Reason, c.Status.Message = string(delivery.Expired), "nobody decided within the 72 hours the Stage waits for a person, so it stopped waiting"
	d.ops = append(d.ops, &c)
	d.conclude(&c, delivery.Expired, "")
}
