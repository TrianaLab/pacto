package dashboard

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// signingDelivery is a cluster whose dashboard signs a ladder confirmation
// as the person and reads day-2 facts.
type signingDelivery struct {
	*fakeDelivery
	confirmed []string
	signErr   error
	facts     delivery.Day2Facts
	factsErr  error
}

func (d *signingDelivery) ConfirmLadder(_ context.Context, digest string) (string, error) {
	d.confirmed = append(d.confirmed, digest)
	return "reg.io/ladders@" + digest, d.signErr
}

func (d *signingDelivery) Day2Facts(context.Context, string, string) (delivery.Day2Facts, error) {
	return d.facts, d.factsErr
}

// startDeliveryAPI serves api as every request's delivery client; nil
// fails to build one.
func startDeliveryAPI(t *testing.T, api DeliveryAPI, o Options) string {
	t.Helper()
	o.UI, o.MiraURL = testUI(), "http://mira"
	o.DeliveryInstalled = func(context.Context) (bool, error) { return true, nil }
	o.Delivery = func(*http.Request) (DeliveryAPI, error) {
		if api == nil {
			return nil, errors.New("no client")
		}
		return api, nil
	}
	return startServer(t, NewServer(o))
}

// TestLadderConfirmSignsExactlyTheProposalRead: a signed-in person allowed
// to approve environmentladders confirms the proposal they read, signed as
// them; a changed or unread proposal, an agent, a denied person and a host
// that signs nothing are refused, and nothing is signed.
func TestLadderConfirmSignsExactlyTheProposalRead(t *testing.T) {
	digest := "sha256:" + strings.Repeat("5", 64)
	signed := func() *signingDelivery {
		f := ladderCluster()
		f.ladder.ProposalDigest = digest
		return &signingDelivery{fakeDelivery: f}
	}
	auth := (&authed{state: ladderOwner}).auth(false, true)
	confirm := func(api DeliveryAPI, o Options, d string) (int, map[string]any) {
		o.Fleet, o.Auth = platformFleet(t), auth
		return call(t, http.MethodPost, startDeliveryAPI(t, api, o)+"/api/delivery/ladder/confirmation", map[string]string{"proposalDigest": d})
	}
	d := signed()
	if code, out := confirm(d, Options{}, digest); code != http.StatusCreated || out["record"] != "reg.io/ladders@"+digest || len(d.confirmed) != 1 {
		t.Fatalf("confirm: %d %v", code, out)
	}
	if code, out := confirm(ladderCluster(), Options{}, "sha256:5be1"+strings.Repeat("0", 60)); code != http.StatusConflict {
		t.Errorf("no signing, stale digest: %d %v", code, out)
	}
	f := ladderCluster()
	f.ladder.ProposalDigest = digest
	if code, out := confirm(f, Options{}, digest); code != http.StatusNotImplemented || out["code"] != "PersonSigningUnavailable" {
		t.Errorf("a host that signs nothing: %d %v", code, out)
	}
	if code, _ := confirm(nil, Options{}, digest); code < 400 {
		t.Errorf("no client: %d", code)
	}
	unread := signed()
	unread.ladder.LadderUnread = "the ladder records: 503"
	if code, out := confirm(unread, Options{}, digest); code != http.StatusConflict || out["code"] != "PlanStale" || len(unread.confirmed) != 0 {
		t.Errorf("ladder records read in part: %d %v", code, out)
	}
	failing := signed()
	failing.signErr = errors.New("the signer is down")
	if code, out := confirm(failing, Options{}, digest); code < 500 {
		t.Errorf("a signer that fails confirms: %d %v", code, out)
	}
}

// TestLadderConfirmRefusesOffTeamAndLocal: a person off the ladder's team
// and local mode never confirm.
func TestLadderConfirmRefusesOffTeamAndLocal(t *testing.T) {
	digest := "sha256:" + strings.Repeat("5", 64)
	d := ladderCluster()
	d.ladder.ProposalDigest = digest
	off := startDeliveryAPI(t, &signingDelivery{fakeDelivery: d}, Options{Fleet: platformFleet(t), Auth: (&authed{state: offTeam}).auth(false, true)})
	if code, out := call(t, http.MethodPost, off+"/api/delivery/ladder/confirmation", map[string]string{"proposalDigest": digest}); code != http.StatusForbidden || out["code"] != "NotPermitted" {
		t.Errorf("a person off the ladder's team confirms: %d %v", code, out)
	}
	local := (&authed{state: AuthState{SignedIn: true}}).auth(true, false)
	base := startDeliveryAPI(t, &signingDelivery{fakeDelivery: d}, Options{Fleet: ownedFleet(t), Auth: local})
	if code, out := call(t, http.MethodPost, base+"/api/delivery/ladder/confirmation", map[string]string{"proposalDigest": digest}); code != http.StatusForbidden || out["code"] != "ApproveFromCLI" {
		t.Errorf("local mode never confirms: %d %v", code, out)
	}
}

// TestDay2FactsBoundTheScale: max is the scale-override's bound lowered to
// the room the pod quota leaves; a host that reads nothing says why, a read
// error is the answer and a namespace out of scope is refused.
func TestDay2FactsBoundTheScale(t *testing.T) {
	i32, i64 := func(v int32) *int32 { return &v }, func(v int64) *int64 { return &v }
	auth := (&authed{state: AuthState{SignedIn: true}}).auth(false, true)
	facts := func(api DeliveryAPI, o Options, query string) (int, map[string]any) {
		o.Fleet, o.Auth = ownedFleet(t), auth
		return call(t, http.MethodGet, startDeliveryAPI(t, api, o)+"/api/delivery/day2-facts?"+query, nil)
	}
	d := &signingDelivery{fakeDelivery: ladderCluster(), facts: delivery.Day2Facts{Replicas: i32(2), Pods: i64(10), PodsUsed: i64(9)}}
	if code, out := facts(d, Options{}, "namespace=shop&stage=pay"); code != http.StatusOK || out["max"] != float64(3) {
		t.Fatalf("quota room: %d %v", code, out)
	}
	// with the workload unread, the quota's whole pod limit: the bound the plan refuses past (delivery.NamespaceQuota.MaxReplicas)
	unread := &signingDelivery{fakeDelivery: ladderCluster(), facts: delivery.Day2Facts{Pods: i64(10), PodsUsed: i64(9)}}
	if code, out := facts(unread, Options{}, "namespace=shop&stage=pay"); code != http.StatusOK || out["max"] != float64(10) {
		t.Fatalf("workload unread: %d %v", code, out)
	}
	if code, out := facts(ladderCluster(), Options{}, "namespace=shop"); code != http.StatusOK || out["why"] != "this dashboard reads no workload or ResourceQuota" ||
		out["max"] != float64(delivery.MaxReplicas) {
		t.Fatalf("reads nothing: %d %v", code, out)
	}
	if code, _ := facts(nil, Options{}, "namespace=shop"); code < 400 {
		t.Fatalf("no client: %d", code)
	}
	d.factsErr = errors.New("forbidden")
	if code, _ := facts(d, Options{}, "namespace=shop"); code < 400 {
		t.Fatalf("a read error: %d", code)
	}
	if code, out := facts(d, Options{DeliveryNamespace: "prod"}, "namespace=shop"); code != http.StatusNotFound || out["code"] != "OutOfScope" {
		t.Fatalf("out of scope: %d %v", code, out)
	}
}

// TestLadderConfirmRefusals: a changed or unread proposal, a denied person,
// an agent, an unread caller and a failed signature are refused, and
// nothing is signed.
func TestLadderConfirmRefusals(t *testing.T) {
	digest := "sha256:" + strings.Repeat("5", 64)
	auth := (&authed{state: AuthState{SignedIn: true}}).auth(false, true)
	signed := func() *signingDelivery {
		f := ladderCluster()
		f.ladder.ProposalDigest = digest
		return &signingDelivery{fakeDelivery: f}
	}
	confirm := func(api DeliveryAPI, o Options, d string) (int, map[string]any) {
		o.Fleet, o.Auth = ownedFleet(t), auth
		return call(t, http.MethodPost, startDeliveryAPI(t, api, o)+"/api/delivery/ladder/confirmation", map[string]string{"proposalDigest": d})
	}
	for name, c := range map[string]struct {
		edit func(*signingDelivery)
		d    string
		code string
	}{
		"changed":     {func(*signingDelivery) {}, "sha256:" + strings.Repeat("6", 64), "PlanStale"},
		"unread":      {func(s *signingDelivery) { s.ladder.LadderUnread = "the confirmed ladder: forbidden" }, digest, "PlanStale"},
		"denied":      {func(s *signingDelivery) { s.deny = map[string]bool{"approve environmentladders": true} }, digest, "NotPermitted"},
		"agent":       {func(s *signingDelivery) { s.caller.User = "system:serviceaccount:agents:bot" }, digest, "AgentsMayNotApprove"},
		"who unread":  {func(s *signingDelivery) { s.callerErr = errors.New("apiserver down") }, digest, ""},
		"sign failed": {func(s *signingDelivery) { s.signErr = errors.New("no key") }, digest, ""},
	} {
		s := signed()
		c.edit(s)
		code, out := confirm(s, Options{}, c.d)
		if code < 400 || c.code != "" && out["code"] != c.code || c.code != "" && len(s.confirmed) != 0 {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
}
