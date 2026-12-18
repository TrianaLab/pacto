package dashboard

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDeliveryShowing: Delivery's Now reads take the Showing filter. A team
// scope keeps that team's Stages and the changes on them, plus changes on
// Stages the caller cannot read and Pacto's own Stages; the answer says what it
// covers, and a scope it cannot resolve answers every Stage with the reason.
func TestDeliveryShowing(t *testing.T) {
	f := sampleCluster("acme:team-checkout", "acme:team-ledger")
	f.stages = append(f.stages, stage("pacto-system", "pacto-operator", "pacto-operator", delivery.StageStatus{Pointer: "sha256:" + strings.Repeat("e", 64)}))
	f.ops = append(f.ops, operation("prod", "elsewhere", "gone", delivery.OperationStatus{Phase: delivery.PhaseVerifying}))
	auth := (&authed{state: AuthState{SignedIn: true}}).auth(false, true)
	base := startDeliveryWith(t, f, Options{Fleet: ownedFleet(t), Auth: auth, SelfNamespace: "pacto-system"}, true, nil)
	const ledger = "?scope=teams&teams=team:team-ledger"

	_, envs := call(t, http.MethodGet, base+"/api/delivery/environments"+ledger, nil)
	var svcs []string
	for _, r := range envs["environments"].([]any) {
		svcs = append(svcs, r.(map[string]any)["service"].(string))
	}
	expect(t, strings.Join(svcs, ",") == "ledger", "only ledger's Stages: %v", svcs)
	expect(t, envs["pacto"] != nil, "Pacto's own Stages stay: %v", envs["pacto"])
	sc, _ := envs["scope"].(map[string]any)
	expect(t, sc["scope"] == fleet.ScopeTeams && envs["limitations"] == nil, "the answer says it covers the chosen team: %v", envs["scope"])

	_, inbox := call(t, http.MethodGet, base+"/api/delivery/inbox"+ledger, nil)
	expect(t, len(inbox["held"].([]any)) == 0 && len(inbox["errored"].([]any)) == 1, "payments' held changes leave, ledger's errored one stays: %v", inbox)

	_, fl := call(t, http.MethodGet, base+"/api/delivery/inflight"+ledger, nil)
	expect(t, fl["atGate"] == float64(0) && fl["moving"] == float64(1), "payments' gates leave, the change on an unreadable Stage stays: %v", fl)

	_, au := call(t, http.MethodGet, base+"/api/delivery/autonomy"+ledger, nil)
	for _, r := range au["stages"].([]any) {
		s := r.(map[string]any)["service"]
		expect(t, s == "ledger" || s == "pacto-operator", "autonomy keeps ledger's Stages: %v", s)
	}

	// History and Published keep the scope the reader chose on Now (delivery-19)
	_, hist := call(t, http.MethodGet, base+"/api/delivery/history"+ledger, nil)
	hs, _ := hist["histories"].([]any)
	expect(t, len(hs) > 0, "history keeps some Stages: %v", hist)
	for _, h := range hs {
		s, _ := h.(map[string]any)["stage"].(map[string]any)["name"].(string)
		expect(t, s == "books/ledger" || s == "pacto-system/pacto-operator", "history keeps ledger's Stages: %v", s)
	}
	expect(t, hist["scope"] != nil, "history says what it covers: %v", hist["scope"])
	_, pub := call(t, http.MethodGet, base+"/api/delivery/published"+ledger, nil)
	ps, _ := pub["services"].([]any)
	expect(t, len(ps) > 0, "published lists ledger: %v", pub)
	for _, p := range ps { // the team's versions only: Pacto's own are the platform team's (cold test 3 B2)
		s := p.(map[string]any)["service"]
		expect(t, s == "ledger", "published keeps ledger's services only: %v", s)
	}
	expect(t, pub["scope"] != nil, "published says what it covers: %v", pub["scope"])

	_, whole := call(t, http.MethodGet, base+"/api/delivery/inflight", nil)
	expect(t, whole["atGate"] == float64(3) && whole["scope"] == nil, "no scope is every Stage: %v", whole)

	// nobody signed in names no team: every Stage, with the reason
	_, me := call(t, http.MethodGet, base+"/api/delivery/inflight?scope=me", nil)
	lims, _ := me["limitations"].([]any)
	expect(t, me["atGate"] == float64(3) && len(lims) == 1 && lims[0].(map[string]any)["code"] == fleet.LimitationScopeUnresolved, "unresolved scope: %v", me)

}

// TestDeliveryShowingRefusalsAndNoSnapshot: every Now read refuses a
// malformed owner key, and with no fleet snapshot, whose each service is
// cannot be told, so the answer covers every Stage and says why.
func TestDeliveryShowingRefusalsAndNoSnapshot(t *testing.T) {
	f := sampleCluster("acme:team-checkout", "acme:team-ledger")
	auth := (&authed{state: AuthState{SignedIn: true}}).auth(false, true)
	base := startDeliveryWith(t, f, Options{Fleet: ownedFleet(t), Auth: auth}, true, nil)
	for _, read := range []string{"inbox", "inflight", "environments", "autonomy", "published", "history"} {
		code, _ := call(t, http.MethodGet, base+"/api/delivery/"+read+"?scope=teams&teams=nope", nil)
		expect(t, code == http.StatusBadRequest, "%s: a malformed owner key: %d", read, code)
	}
	none := startDeliveryWith(t, f, Options{Auth: auth}, true, nil)
	_, all := call(t, http.MethodGet, none+"/api/delivery/inflight?scope=teams&teams=team:team-ledger", nil)
	lims, _ := all["limitations"].([]any)
	expect(t, all["atGate"] == float64(3) && len(lims) == 1 && lims[0].(map[string]any)["code"] == fleet.LimitationScopeUnresolved, "no snapshot: %v", all)
}

// TestPactoSelfHub: the Pacto itself fold names this cluster when a member
// joined it, and nothing when none did or the members could not be read.
func TestPactoSelfHub(t *testing.T) {
	f := sampleCluster()
	f.stages = append(f.stages, stage("pacto-system", "pacto-operator", "pacto-operator", delivery.StageStatus{}))
	auth := (&authed{state: AuthState{SignedIn: true}}).auth(false, true)
	hubOf := func(joins func(context.Context) (delivery.ClusterJoinList, error)) any {
		base := startDeliveryWith(t, f, Options{Fleet: ownedFleet(t), Auth: auth, SelfNamespace: "pacto-system", ClusterJoins: joins}, true, nil)
		_, b := call(t, http.MethodGet, base+"/api/delivery/environments", nil)
		return b["pacto"].(map[string]any)["hub"]
	}
	list := func(state delivery.JoinState) func(context.Context) (delivery.ClusterJoinList, error) {
		return func(context.Context) (delivery.ClusterJoinList, error) {
			return delivery.ClusterJoinList{Hub: delivery.ClusterRef{Name: "production"}, Clusters: []delivery.ClusterJoinState{{Name: "eu-prod", State: state}}}, nil
		}
	}
	expect(t, hubOf(list(delivery.JoinApproved)) == "production", "a joined member makes this cluster a hub")
	expect(t, hubOf(list(delivery.JoinPending)) == nil, "a pending member does not")
	expect(t, hubOf(func(context.Context) (delivery.ClusterJoinList, error) {
		return delivery.ClusterJoinList{}, errors.New("down")
	}) == nil, "unread members name no hub")
	expect(t, hubOf(nil) == nil, "no member list, no hub")
}
