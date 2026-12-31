package deliveryrecord

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/identity"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

// TestOperationRecordNamesWhoAnAgentActedFor (W9 cold approver): an operation record an agent asked for on behalf of a
// person is indexed with that person, so its Audit log row reads "pay-agent on behalf of dana@example.com" as every
// other agent row does, and the identity record still counts it as the agent.
func TestOperationRecordNamesWhoAnAgentActedFor(t *testing.T) {
	st := delivery.Statement{Predicate: delivery.RecordPredicate{Actor: &delivery.RecordActor{User: "agent:pay-agent", OnBehalfOf: &delivery.OnBehalfOf{User: "dana@example.com"}}}}
	got := IndexAnnotations(st)[ociindex.AnnActor]
	if got != "agent:pay-agent on behalf of dana@example.com" || identity.Of(got).ID != "agent:pay-agent" {
		t.Fatalf("actor annotation %q (identity %+v)", got, identity.Of(got))
	}
	st.Predicate.Actor.OnBehalfOf = nil
	if got := IndexAnnotations(st)[ociindex.AnnActor]; got != "agent:pay-agent" {
		t.Fatalf("an actor alone reads %q", got)
	}
}
