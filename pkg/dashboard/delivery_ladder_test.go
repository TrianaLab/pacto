package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const ladderDigest = "sha256:5be1"

// ladderCluster holds a managed payments Stage in payments-staging, a
// hand-written ledger Stage in books, and an installation ladder with one
// proposed rung.
func ladderCluster() *fakeDelivery {
	managed := stage("payments-staging", "payments-staging", "payments", delivery.StageStatus{})
	managed.Spec.Environment = "staging"
	p := delivery.Placement{Namespace: "payments-staging", Provenance: delivery.PlacementInferred, Source: delivery.PlacementFromGitOps,
		Evidence: "Argo CD source github.com/acme/payments"}
	managed.Metadata.Labels = delivery.ManagedLabels(delivery.ServiceRef{Name: "payments"}, "staging")
	managed.Metadata.Annotations = delivery.PlacementAnnotations(delivery.DesiredFromLadder, p)
	managed.Metadata.Annotations[delivery.PlacementConfirmedByAnnotation] = "bob@acme.com"
	return &fakeDelivery{caller: person("acme:team-payments"), stages: []delivery.StageObject{managed, stage("books", "ledger", "ledger", delivery.StageStatus{})},
		ladder: &delivery.EnvironmentsView{Declared: []delivery.LadderRung{{Name: "staging", Source: "chart", Provenance: delivery.RungDeclared},
			{Name: "production", Upstream: "staging", Source: "chart", Provenance: delivery.RungDeclared}},
			Proposal:       delivery.LadderProposal{{Name: "preview", Source: "from namespaces *-preview, 4 found", Provenance: delivery.RungInferred}},
			ProposalDigest: ladderDigest, UnplacedCount: 2},
		placements: []delivery.PlacementRow{
			{Service: "payments", Environment: "staging", Source: delivery.DesiredFromLadder, Placement: &p, Stage: "payments-staging/payments-staging"},
			{Service: "payments", Environment: "production", Source: delivery.DesiredFromLadder,
				Placement: &delivery.Placement{Namespace: "production", Provenance: delivery.PlacementDefault, Source: delivery.PlacementFromRungName},
				Reason:    "namespace production does not exist: create it or set delivery.environments.createNamespaces=true"},
			{Service: "orders", Environment: "staging", Source: delivery.DesiredFromLadder,
				Placement: &delivery.Placement{Namespace: "orders", Provenance: delivery.PlacementUnknown, Refused: "refused: namespace orders belongs to orders (team-orders)"}},
		}, placementsReadable: true}
}

func environmentsOf(t *testing.T, f *fakeDelivery, query string) map[string]any {
	t.Helper()
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	code, envs := call(t, http.MethodGet, base+"/api/delivery/environments"+query, nil)
	expect(t, code == http.StatusOK, "environments: %d %v", code, envs)
	return envs
}

func TestEnvironmentRowSourceAndPlacement(t *testing.T) {
	row := rowOf(t, environmentsOf(t, ladderCluster(), ""), "payments")
	pl, _ := row["placement"].(map[string]any)
	expect(t, row["source"] == "ladder" && pl["namespace"] == "payments-staging" && pl["provenance"] == "inferred" && pl["source"] == "gitops-source" &&
		pl["evidence"] == "Argo CD source github.com/acme/payments" && pl["confirmedBy"] == "bob@acme.com", "managed row: %v", row)
}

func TestHandWrittenRowSource(t *testing.T) {
	row := rowOf(t, environmentsOf(t, ladderCluster(), ""), "ledger")
	pl, _ := row["placement"].(map[string]any)
	expect(t, row["source"] == "hand-written" && pl["namespace"] == "books" && pl["provenance"] == "declared" && pl["source"] == "hand-written", "hand-written row: %v", row)
}

func TestEnvironmentsNoDeliveryUnchanged(t *testing.T) {
	f := ladderCluster()
	f.ladder, f.placements = nil, nil
	envs := environmentsOf(t, f, "")
	for _, svc := range []string{"payments", "ledger"} {
		row := rowOf(t, envs, svc)
		_, hasSource := row["source"]
		_, hasPlacement := row["placement"]
		expect(t, !hasSource && !hasPlacement, "no installation ladder, no source: %v", row)
	}
	_, unplaced := envs["unplaced"]
	// a hidden count is served at 0 (tests/architecture TestHiddenCountsAlwaysServed): none hidden, never "not counted"
	expect(t, !unplaced && envs["unplacedHidden"] == float64(0) && envs["completeness"] == "complete", "nothing new: %v", envs)
}

// TestEnvironmentsPromotionOwnedBy: the promoter's gate-only view reaches
// the board as the products that own promotion.
func TestEnvironmentsPromotionOwnedBy(t *testing.T) {
	f := ladderCluster()
	f.ladder.PromotionOwnedBy = []string{"Kargo"}
	envs := environmentsOf(t, f, "")
	expect(t, slices.Equal(toStrings(envs["promotionOwnedBy"]), []string{"Kargo"}), "owned by: %v", envs["promotionOwnedBy"])
}

// TestEnvironmentsLadderSeed: while no platform map is published, the board
// carries the platform map the chart ladder seeds, the declaration a person
// signs first; once one is published it is gone.
func TestEnvironmentsLadderSeed(t *testing.T) {
	f := ladderCluster()
	envs := environmentsOf(t, f, "")
	_, has := envs["ladderSeed"]
	expect(t, !has, "no seed without one: %v", envs["ladderSeed"])
	f.ladder.Seed = map[string]any{"ladders": []any{map[string]any{"name": "default", "path": []any{"staging", "production"}}}}
	envs = environmentsOf(t, f, "")
	seed, _ := envs["ladderSeed"].(map[string]any)
	expect(t, seed != nil && len(seed["ladders"].([]any)) == 1, "the seed reaches the board: %v", envs["ladderSeed"])
}

func TestEnvironmentsLadderUnreadableIsPartial(t *testing.T) {
	f := ladderCluster()
	f.ladder, f.ladderErr = nil, errors.New("forbidden")
	envs := environmentsOf(t, f, "")
	_, hasSource := rowOf(t, envs, "payments")["source"]
	expect(t, !hasSource && envs["completeness"] == "partial" && slices.Contains(toStrings(envs["unreadable"]), "the installation ladder: "+refusal.CauseHidden),
		"an unread ladder is unknown: %v", envs)
}

func TestUnplacedListedWithReason(t *testing.T) {
	envs := environmentsOf(t, ladderCluster(), "")
	un := envs["unplaced"].([]any)
	expect(t, len(un) == 2, "two environments have no Stage: %v", un)
	prod, orders := un[0].(map[string]any), un[1].(map[string]any)
	expect(t, prod["service"] == "payments" && prod["environment"] == "production" && prod["source"] == "ladder" &&
		prod["reason"] == "namespace production does not exist: create it or set delivery.environments.createNamespaces=true" &&
		prod["placement"].(map[string]any)["provenance"] == "default", "production: %v", prod)
	expect(t, orders["reason"] == "refused: namespace orders belongs to orders (team-orders)", "a refusal is the reason: %v", orders)
	envs = environmentsOf(t, ladderCluster(), "?service=orders")
	expect(t, len(envs["unplaced"].([]any)) == 1, "service narrows: %v", envs["unplaced"])
	envs = environmentsOf(t, ladderCluster(), "?state=failed")
	_, listed := envs["unplaced"]
	expect(t, !listed, "a state keeps no row with no Stage: %v", envs["unplaced"])
}

func TestUnplacedHiddenAndCounted(t *testing.T) {
	f := ladderCluster()
	f.placements, f.placementsReadable = nil, false
	envs := environmentsOf(t, f, "")
	_, rows := envs["unplaced"]
	expect(t, !rows && envs["unplacedHidden"] == float64(2), "hidden and counted: %v", envs)
}

func TestUnplacedNarrowedByNamespace(t *testing.T) {
	f := ladderCluster()
	f.forbidAll, f.stageNS = true, []string{"payments-staging", "books", "production"}
	f.placements = append(f.placements, delivery.PlacementRow{Service: "payments", Environment: "preview", Reason: "waiting: publisher not trusted yet"})
	envs := environmentsOf(t, f, "")
	un := envs["unplaced"].([]any)
	expect(t, len(un) == 1 && un[0].(map[string]any)["environment"] == "production" && envs["unplacedHidden"] == float64(2),
		"orders and a row with no namespace are hidden from a caller who lists three namespaces: %v %v", un, envs["unplacedHidden"])
}

func inboxLadderOf(t *testing.T, f *fakeDelivery) map[string]any {
	t.Helper()
	return inboxLadderAs(t, f, ladderOwner)
}

// ladderOwner is a person of team platform, the ladder's owner (kindOwners), by session group; offTeam is one of none.
var ladderOwner, offTeam = AuthState{SignedIn: true, User: "https://idp#pat", Groups: []string{"platform"}}, AuthState{SignedIn: true, User: "https://idp#carol", Groups: []string{"payments"}}

// platformFleet is ownedFleet with a service of team platform, so the session group names a team the fleet knows.
func platformFleet(t *testing.T) func(context.Context) (*fleet.Query, error) {
	t.Helper()
	b := func(name, team string) *contract.Bundle {
		return &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: team}}}}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", &fleet.Collection{
		Revisions: []fleet.RawRevision{{Bundle: b("payments", "payments")}, {Bundle: b("pipelines", "platform")}}}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	return func(context.Context) (*fleet.Query, error) { return q, nil }
}

func inboxLadderAs(t *testing.T, f *fakeDelivery, st AuthState) map[string]any {
	t.Helper()
	base := startDeliveryWith(t, f, Options{Fleet: platformFleet(t), Auth: (&authed{state: st}).auth(false, true)}, true, nil)
	code, inbox := call(t, http.MethodGet, base+"/api/delivery/inbox", nil)
	expect(t, code == http.StatusOK, "inbox: %d %v", code, inbox)
	l, _ := inbox["ladder"].(map[string]any)
	return l
}

func TestInboxLadderCanConfirmBySAR(t *testing.T) {
	f := ladderCluster()
	l := inboxLadderOf(t, f)
	expect(t, l["canConfirm"] == true && f.cans.Load() == 1, "a person allowed to approve environmentladders: %v", l)
	// the ladder is team platform's (kindOwners): a person the apiserver allows who is off that team is offered no Confirm,
	// as the To do lists no row for them and the write refuses them (ladderFor, the one rule)
	expect(t, inboxLadderAs(t, ladderCluster(), offTeam)["canConfirm"] == false, "a person off the ladder's team")
	f.deny = map[string]bool{"approve environmentladders": true}
	expect(t, inboxLadderOf(t, f)["canConfirm"] == false, "denied")
	f.deny, f.canErr = nil, errors.New("timeout")
	expect(t, inboxLadderOf(t, f)["canConfirm"] == false, "a review that fails says no")
	f.canErr, f.caller = nil, delivery.Caller{Identity: delivery.Identity{User: "system:serviceaccount:agents:bot"}, Class: delivery.ClassAgent}
	before := f.cans.Load()
	expect(t, inboxLadderOf(t, f)["canConfirm"] == false && f.cans.Load() == before, "an agent never confirms, and is not asked about")
}

func TestInboxLadderCommandExact(t *testing.T) {
	l := inboxLadderOf(t, ladderCluster())
	expect(t, l["command"] == "pacto delivery ladder confirm --proposal "+ladderDigest && l["proposalDigest"] == ladderDigest &&
		len(l["declared"].([]any)) == 2 && len(l["confirmed"].([]any)) == 0 && l["proposal"].([]any)[0].(map[string]any)["name"] == "preview", "ladder: %v", l)
}

func TestInboxLadderAbsentWithoutProposal(t *testing.T) {
	f := ladderCluster()
	f.ladder.Proposal, f.ladder.ProposalDigest = nil, ""
	expect(t, inboxLadderOf(t, f) == nil, "no proposal, no block")
	f.ladder = nil
	expect(t, inboxLadderOf(t, f) == nil, "no installation ladder, no block")
}

// TestUnplacedUnknownSaysWhy: an environment whose placement is unknown (a
// workload Helm owns) gives its evidence as the reason, never an empty one.
func TestUnplacedUnknownSaysWhy(t *testing.T) {
	f := ladderCluster()
	f.placements = append(f.placements, delivery.PlacementRow{Service: "payments", Environment: "preview", Source: delivery.DesiredFromConfirmed,
		Placement: &delivery.Placement{Namespace: "payments-staging", Provenance: delivery.PlacementUnknown,
			Evidence: "owned by Helm (release payments): Pacto does not add another applier"}})
	un := environmentsOf(t, f, "?environment=preview")["unplaced"].([]any)
	expect(t, len(un) == 1 && un[0].(map[string]any)["reason"] == "owned by Helm (release payments): Pacto does not add another applier", "reason: %v", un)
}

// TestUnplacedHiddenIsInstallationWide: a caller who may not read the
// placement rows is told the hidden count is across the installation,
// whatever the filters, since it names no service.
func TestUnplacedHiddenIsInstallationWide(t *testing.T) {
	f := ladderCluster()
	f.placements, f.placementsReadable = nil, false
	envs := environmentsOf(t, f, "?service=orders")
	expect(t, envs["unplacedHidden"] == float64(2) && envs["unplacedUnreadable"] == true, "installation-wide: %v", envs)
	_, marked := environmentsOf(t, ladderCluster(), "")["unplacedUnreadable"]
	expect(t, !marked, "a reader of the rows: %v", marked)
}

// TestPartialViewMarksTheListing: a view the promoter marked partial marks
// the answer partial with its reason, and an idle promoter's rows are named
// as an earlier pass's.
func TestPartialViewMarksTheListing(t *testing.T) {
	f := ladderCluster()
	f.ladder.Completeness, f.ladder.CompletenessReason, f.ladder.AsOf = "partial", "could not read the organization index: 503", "2026-11-22T10:00:00Z"
	f.ladder.Idle = "the organization index could not be read (503), so Pacto places no service"
	envs := environmentsOf(t, f, "")
	expect(t, envs["completeness"] == "partial" && slices.Contains(toStrings(envs["unreadable"]),
		"the installation ladder: could not read the organization index: 503; the environments not placed are from an earlier pass as of 2026-11-22T10:00:00Z "+
			"(the organization index could not be read (503), so Pacto places no service)"), "partial: %v", envs["unreadable"])
}

// TestInboxLadderUnreadNeverConfirms: while the promoter read the ladder
// records in part, nobody is offered the confirmation, and the block carries
// the view's asOf and completeness.
func TestInboxLadderUnreadNeverConfirms(t *testing.T) {
	f := ladderCluster()
	f.ladder.LadderUnread, f.ladder.Completeness, f.ladder.AsOf = "the ladder records: 503", "partial", "2026-11-23T10:00:00Z"
	l := inboxLadderOf(t, f)
	expect(t, l["canConfirm"] == false && l["unread"] == "the ladder records: 503" && l["completeness"] == "partial" && l["asOf"] == "2026-11-23T10:00:00Z" &&
		f.cans.Load() == 0, "ladder: %v", l)
}

func TestUnplacedWithoutPlacement(t *testing.T) {
	f := ladderCluster()
	f.placements = append(f.placements, delivery.PlacementRow{Service: "payments", Environment: "preview", Reason: "waiting: publisher not trusted yet"})
	un := environmentsOf(t, f, "?environment=preview")["unplaced"].([]any)
	row := un[0].(map[string]any)
	_, hasPlacement := row["placement"]
	expect(t, len(un) == 1 && !hasPlacement && row["reason"] == "waiting: publisher not trusted yet", "an environment with no placement has none: %v", un)
}

// TestTodoReviewListsTheLadderProposal: the installation ladder proposal a
// person may confirm is a row of To do's Review (todo.review); a cluster
// Pacto cannot read, a caller it cannot name or no proposal lists none.
func TestTodoReviewListsTheLadderProposal(t *testing.T) {
	review := func(f *fakeDelivery, factoryErr error) string {
		t.Helper()
		base := startDeliveryWith(t, f, Options{Fleet: ownedFleet(t)}, true, factoryErr)
		_, a := call(t, http.MethodGet, base+"/api/facts?rows=-1&keys=todo.review", nil)
		return fmt.Sprint(a)
	}
	expect(t, strings.Contains(review(ladderCluster(), nil), "ladder:"+ladderDigest), "the proposal is no review row")
	noCaller := ladderCluster()
	noCaller.callerErr = errors.New("timeout")
	noProposal := ladderCluster()
	noProposal.ladder = nil
	for name, got := range map[string]string{"no client": review(ladderCluster(), errors.New("no client")), "no caller": review(noCaller, nil), "no proposal": review(noProposal, nil)} {
		expect(t, !strings.Contains(got, "ladder:"), "%s lists the proposal: %s", name, got)
	}
}
