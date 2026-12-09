package delivery

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Every statement type is the same in-toto Statement v1 on the wire: the
// four fields in this order, with these tags, and the predicate's own type.
// Stored records are read back by these types, so the shape is pinned
// byte for byte against a hand-written struct per predicate.
func TestStatementTypesShareOneWireShape(t *testing.T) {
	type wire[P any] struct {
		Type          string    `json:"_type"`
		Subject       []Subject `json:"subject"`
		PredicateType string    `json:"predicateType"`
		Predicate     P         `json:"predicate"`
	}
	subject := []Subject{{Name: "s", Digest: map[string]string{"sha256": "ab"}}}
	check := func(name string, got, want any) {
		t.Helper()
		g, err1 := json.Marshal(got)
		w, err2 := json.Marshal(want)
		if err1 != nil || err2 != nil || string(g) != string(w) {
			t.Errorf("%s: %s, want %s (%v %v)", name, g, w, err1, err2)
		}
		gt, wt := reflect.TypeOf(got), reflect.TypeOf(want)
		for i := range wt.NumField() {
			if gt.NumField() != wt.NumField() || gt.Field(i).Name != wt.Field(i).Name || gt.Field(i).Tag != wt.Field(i).Tag || gt.Field(i).Type != wt.Field(i).Type {
				t.Errorf("%s: field %d differs", name, i)
			}
		}
	}
	check("acceptance", AcceptanceStatement{StatementType, subject, PredicateAcceptance, AcceptanceRecord{}}, wire[AcceptanceRecord]{StatementType, subject, PredicateAcceptance, AcceptanceRecord{}})
	check("approval", ApprovalStatement{StatementType, subject, PredicateApproval, ApprovalPredicate{}}, wire[ApprovalPredicate]{StatementType, subject, PredicateApproval, ApprovalPredicate{}})
	check("intent", IntentStatement{StatementType, subject, PredicateIntent, IntentPredicate{}}, wire[IntentPredicate]{StatementType, subject, PredicateIntent, IntentPredicate{}})
	check("cluster join", ClusterJoinStatement{StatementType, subject, PredicateClusterJoin, ClusterJoin{}}, wire[ClusterJoin]{StatementType, subject, PredicateClusterJoin, ClusterJoin{}})
	check("group mapping", ClusterGroupMappingStatement{StatementType, subject, PredicateClusterGroupMapping, ClusterGroupMapping{}}, wire[ClusterGroupMapping]{StatementType, subject, PredicateClusterGroupMapping, ClusterGroupMapping{}})
	check("eval", EvalStatement{StatementType, subject, PredicateEval, EvalResult{}}, wire[EvalResult]{StatementType, subject, PredicateEval, EvalResult{}})
	check("ladder", LadderStatement{StatementType, subject, PredicateEnvironmentLadder, LadderRecord{}}, wire[LadderRecord]{StatementType, subject, PredicateEnvironmentLadder, LadderRecord{}})
	check("operation request", OperationRequestStatement{StatementType, subject, PredicateOperationRequest, OperationRequest{}}, wire[OperationRequest]{StatementType, subject, PredicateOperationRequest, OperationRequest{}})
	check("request outcome", RequestOutcomeStatement{StatementType, subject, PredicateRequestOutcome, RequestOutcome{}}, wire[RequestOutcome]{StatementType, subject, PredicateRequestOutcome, RequestOutcome{}})
	check("pin", PinStatement{StatementType, subject, PredicateIdentityPin, IdentityPin{}}, wire[IdentityPin]{StatementType, subject, PredicateIdentityPin, IdentityPin{}})
	check("policy", PolicyStatement{StatementType, subject, PredicatePublisherPolicy, PublisherPolicy{}}, wire[PublisherPolicy]{StatementType, subject, PredicatePublisherPolicy, PublisherPolicy{}})
	check("settings", SettingsStatement{StatementType, subject, PredicateSettings, SettingsDeclaration{}}, wire[SettingsDeclaration]{StatementType, subject, PredicateSettings, SettingsDeclaration{}})
	check("placement", PlacementStatement{StatementType, subject, PredicatePlacement, PlacementPolicy{}}, wire[PlacementPolicy]{StatementType, subject, PredicatePlacement, PlacementPolicy{}})
	check("provision intent", ProvisionIntentStatement{StatementType, subject, PredicateProvisionIntent, ProvisionIntent{}}, wire[ProvisionIntent]{StatementType, subject, PredicateProvisionIntent, ProvisionIntent{}})
	check("provision refusal", ProvisionRefusalStatement{StatementType, subject, PredicateProvisionRefusal, ProvisionRefusal{}}, wire[ProvisionRefusal]{StatementType, subject, PredicateProvisionRefusal, ProvisionRefusal{}})
	check("publish refusal", RefusalStatement{StatementType, subject, PredicatePublishRefusal, PublishRefusal{}}, wire[PublishRefusal]{StatementType, subject, PredicatePublishRefusal, PublishRefusal{}})
	check("apply refusal", ApplyRefusalStatement{StatementType, subject, PredicateApplyRefusal, ApplyRefusal{}}, wire[ApplyRefusal]{StatementType, subject, PredicateApplyRefusal, ApplyRefusal{}})
	check("target snapshot", TargetSnapshotStatement{StatementType, subject, PredicateTargetSnapshot, TargetSnapshot{}}, wire[TargetSnapshot]{StatementType, subject, PredicateTargetSnapshot, TargetSnapshot{}})
	check("target adoptions", TargetAdoptionsStatement{StatementType, subject, TargetAdoptionsPredicate, TargetAdoptions{}}, wire[TargetAdoptions]{StatementType, subject, TargetAdoptionsPredicate, TargetAdoptions{}})
}
