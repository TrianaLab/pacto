package dashboard

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// decisionRoute names a route that decides an operation. The accept and
// declare routes sign a record with the person's own fresh login, whose
// signer every reader classifies; they decide no operation.
var decisionRoute = regexp.MustCompile(`(?i)decid|decision|approv|reject`)

// TestAgentCannotApprove: every dashboard route that decides an operation
// refuses a caller the apiserver names an agent, by agent group or as a
// service account, with AgentsMayNotApprove; a new decision route fails
// here until it is added and refuses too (sec-c A1).
func TestAgentCannotApprove(t *testing.T) {
	raw, err := ExportOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var routes []string
	for path, ops := range doc.Paths {
		for _, op := range ops {
			if decisionRoute.MatchString(path + " " + op.OperationID) {
				routes = append(routes, op.OperationID)
			}
		}
	}
	slices.Sort(routes)
	if !slices.Equal(routes, []string{"delivery-decide", "fleet-cluster-approve"}) {
		t.Fatalf("decision routes %v: add each new one to this test with an agent caller", routes)
	}
	a := &authed{state: AuthState{SignedIn: true}}
	f := &fakeDelivery{caller: person("acme:team-checkout"), ops: []delivery.OperationObject{operation("prod", "held", "payments", held("team-checkout"))},
		stages: []delivery.StageObject{{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: "payments"}}}}
	joins := memberList()
	joins.Clusters[1].KeyID = strings.Repeat("a", 64)
	base := startDeliveryWith(t, f, Options{Fleet: ownedFleet(t), Auth: a.auth(false, true), ClusterJoins: joinsOf(joins, nil)}, true, nil)
	for name, caller := range map[string]delivery.Caller{
		"agent group":     person("acme:team-checkout", "pacto:agents"),
		"service account": {Identity: delivery.Identity{User: "system:serviceaccount:agents:bot", Groups: []string{"acme:team-checkout"}}, Class: delivery.ClassAgent},
	} {
		f.caller = caller
		code, out := call(t, http.MethodPost, base+"/api/delivery/operations/prod/held/decision", map[string]string{"decision": "approve"})
		if code != http.StatusForbidden || out["code"] != "AgentsMayNotApprove" || len(f.approved) != 0 {
			t.Errorf("%s: %d %v, approved %v", name, code, out, f.approved)
		}
		code, out = call(t, http.MethodPost, base+"/api/fleet/clusters/77ad31b0/approval", map[string]string{"keyID": "sha256:" + strings.Repeat("a", 64)})
		if code != http.StatusForbidden || out["code"] != "AgentsMayNotApprove" {
			t.Errorf("%s approving a member cluster: %d %v", name, code, out)
		}
	}
}
