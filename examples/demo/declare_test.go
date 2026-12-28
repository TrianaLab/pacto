package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// declareDemo is the demo's dashboard with its in-memory declarer, signed in
// as who.
func declareDemo(t *testing.T, who *string) http.Handler {
	t.Helper()
	q := fleet.NewQuery(demoFleet(t))
	state := func(*http.Request) dashboard.AuthState {
		return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Method: "oidc", User: *who}
	}
	return demoHandler(dashboard.Options{
		Fleet:   func(context.Context) (*fleet.Query, error) { return q, nil },
		Auth:    &dashboard.Auth{Login: true, State: state},
		Declare: newDemoDeclarer(func(r *http.Request) string { return state(r).User }),
	})
}

// post answers one JSON POST through h into out.
func post(t *testing.T, h http.Handler, path string, in, out any) {
	t.Helper()
	body, _ := json.Marshal(in)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "browser-demo")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
		t.Fatal(err)
	}
}

var billingKey = string(fleet.NewServiceKey(fleet.K8sCaller(prodClusterID, "shop", "Deployment", "legacy-billing")))

// code is r's refusal code, "" when nothing was refused.
func code(r *dashboard.DeclareRefusal) string {
	if r == nil {
		return ""
	}
	return string(r.Code)
}

// plan asks the demo for legacy-billing's plan with in.
func plan(t *testing.T, h http.Handler, in dashboard.DeclareInput) dashboard.DeclareAnswer {
	t.Helper()
	in.ServiceKey = billingKey
	var a dashboard.DeclareAnswer
	post(t, h, "/api/fleet/declare", in, &a)
	return a
}

// accept carries out in for legacy-billing.
func accept(t *testing.T, h http.Handler, in dashboard.DeclareAcceptInput) dashboard.DeclareAcceptAnswer {
	t.Helper()
	in.ServiceKey = billingKey
	var a dashboard.DeclareAcceptAnswer
	post(t, h, "/api/fleet/declare/accept", in, &a)
	return a
}

// TestDemoDeclarePlanRows: legacy-billing plans version 0.1.0 with no
// deploy artifact, a person signs through the tab's simulated fresh login,
// and one row per observed call proposes the
// range production runs, each unknown until a person accepts it.
func TestDemoDeclarePlanRows(t *testing.T) {
	who := "alice@example.com"
	a := plan(t, declareDemo(t, &who), dashboard.DeclareInput{})
	p := a.Plan
	type view struct {
		version, deploy, mode, reason, command string
		write                                  bool
		drafts                                 int
	}
	got := view{p.Version, p.Deploy, a.Signing.Mode, a.Signing.Reason, a.Command, a.Write.Available, len(a.Drafts)}
	want := view{"0.1.0", "none", "fresh-login", "", "pacto block publish service --start workload:legacy-billing --namespace shop --registry demo.pacto.local --intent " + p.IntentDigest, true, 0}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	rows := []dashboard.DeclareRange{{Dependency: "payments-service", Compatibility: "unknown", Proposed: "^2.1.0", Observed: "2.1.0"},
		{Dependency: "orders-service", Compatibility: "unknown", Proposed: "^1.2.0", Observed: "1.2.0"},
		{Dependency: "fraud-service", Compatibility: "unknown", Proposed: "^1.0.0", Observed: "1.0.0"},
		{Dependency: "auth-service", Compatibility: "unknown", Proposed: "^1.0.0", Observed: "1.0.0"},
		{Dependency: "postgresql", Compatibility: "unknown", Proposed: "^16.1.0", Observed: "16.1.0"},
		{Dependency: "loyalty-service", Compatibility: "unknown"}}
	if !slices.Equal(p.Ranges, rows) {
		t.Fatalf("ranges %+v", p.Ranges)
	}
}

// TestDemoLegacyBillingPlanRepository: the plan names the shop repository
// from its GitOps source, records it, and hands the person the pull request
// command with no intent to replay; accepting a draft keeps --from-draft.
func TestDemoLegacyBillingPlanRepository(t *testing.T) {
	who := "alice@example.com"
	h := declareDemo(t, &who)
	a := plan(t, h, dashboard.DeclareInput{})
	want := &contract.InferredSourceRepository{URL: "https://github.com/example/shop", Rung: "gitops", Folder: "deploy/legacy", FolderRung: "gitops"}
	if !reflect.DeepEqual(a.Plan.Repository, want) || !strings.Contains(a.Plan.Record.Text, "folder: deploy/legacy") {
		t.Fatalf("repository %+v\n%s", a.Plan.Repository, a.Plan.Record.Text)
	}
	if a.PRCLI != "pacto block plan service --start workload:legacy-billing --namespace shop --registry demo.pacto.local --pr" {
		t.Fatalf("prCli %q", a.PRCLI)
	}
	d := saveDraft(t, h, nil)
	_, digest, _ := strings.Cut(d.Published, "@")
	a = plan(t, h, dashboard.DeclareInput{FromDraft: &dashboard.DraftRef{Tag: d.Tag, Digest: digest}})
	if a.PRCLI != a.Command+" --pr" || !strings.Contains(a.PRCLI, "--from-draft "+d.Tag) {
		t.Fatalf("draft prCli %q", a.PRCLI)
	}
}

// TestDemoDeclareTextsParse: the planned pacto.yaml and pacto.inferred.yaml
// are files pacto reads back, the record naming the workload and the person.
func TestDemoDeclareTextsParse(t *testing.T) {
	who := "alice@example.com"
	p := plan(t, declareDemo(t, &who), dashboard.DeclareInput{Accept: []string{"payments-service"}}).Plan
	if _, _, err := contract.ParseDocument([]byte(p.Contract.Text)); err != nil {
		t.Fatalf("pacto.yaml: %v\n%s", err, p.Contract.Text)
	}
	rec, err := contract.ParseInferredRecord([]byte(p.Record.Text))
	if err != nil {
		t.Fatalf("record: %v\n%s", err, p.Record.Text)
	}
	d := rec.Declaration
	got := []string{d.State, d.OnBehalfOf, d.InferredFrom, d.Requested[0].Range}
	if want := []string{contract.DeclarationDraft, who, "k8s:shop/Deployment/legacy-billing", "^2.1.0"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// TestDemoDeclareAcceptRange: a checked range is declared, moves the intent
// and the command; a range nothing proposes is refused.
func TestDemoDeclareAcceptRange(t *testing.T) {
	who := "alice@example.com"
	h := declareDemo(t, &who)
	before := plan(t, h, dashboard.DeclareInput{})
	a := plan(t, h, dashboard.DeclareInput{Accept: []string{"payments-service"}})
	r := a.Plan.Ranges[0]
	if !r.Accepted || r.Compatibility != "^2.1.0" || a.Plan.IntentDigest == before.Plan.IntentDigest {
		t.Fatalf("%+v", a.Plan)
	}
	if want := "pacto block publish service --start workload:legacy-billing --namespace shop --registry demo.pacto.local --accept payments-service --intent " + a.Plan.IntentDigest; a.Command != want {
		t.Fatalf("command %q, want %q", a.Command, want)
	}
	if refused := plan(t, h, dashboard.DeclareInput{Accept: []string{"shipping-rates"}}); code(refused.Refusal) != "RangeNotProposed" || refused.Plan != nil {
		t.Fatalf("%+v", refused)
	}
}

// saveDraft plans legacy-billing with ranges and saves it as a draft.
func saveDraft(t *testing.T, h http.Handler, ranges []string) dashboard.DeclareAcceptAnswer {
	t.Helper()
	p := plan(t, h, dashboard.DeclareInput{Accept: ranges})
	return accept(t, h, dashboard.DeclareAcceptInput{Accept: ranges, IntentDigest: p.Plan.IntentDigest, Mode: "draft"})
}

// TestDemoDeclareDraftNumbering: Save draft writes draft-1, the same draft
// again keeps draft-1, a changed one writes draft-2, and the next plan
// lists them newest first, unsigned and written for the person.
func TestDemoDeclareDraftNumbering(t *testing.T) {
	who := "alice@example.com"
	h := declareDemo(t, &who)
	first := saveDraft(t, h, []string{"payments-service"})
	if want := (dashboard.DeclareAcceptAnswer{Tag: "draft-1", Draft: true, Published: first.Published,
		Command: "pacto block plan service --start workload:legacy-billing --registry demo.pacto.local --from-draft draft-1"}); first != want {
		t.Fatalf("got %+v, want %+v", first, want)
	}
	tags := []string{saveDraft(t, h, []string{"payments-service"}).Tag, saveDraft(t, h, nil).Tag}
	if !slices.Equal(tags, []string{"draft-1", "draft-2"}) {
		t.Fatalf("the same draft again, then a changed one: %v", tags)
	}
	a := plan(t, h, dashboard.DeclareInput{})
	if a.DraftsTotal != 2 || a.Drafts[0].Tag != "draft-2" {
		t.Fatalf("%+v", a.Drafts)
	}
	d := a.Drafts[1]
	want := dashboard.DeclareDraft{Tag: "draft-1", Digest: d.Digest, State: contract.DeclarationDraft, Asker: unsignedAsker, OnBehalfOf: who,
		Requested: []string{"payments-service ^2.1.0"}}
	if d.Tag != want.Tag || d.State != want.State || d.Asker != want.Asker || d.OnBehalfOf != who || d.Signed || !slices.Equal(d.Requested, want.Requested) {
		t.Fatalf("got %+v, want %+v", d, want)
	}
}

// TestDemoDeclareAcceptDraft: accepting a draft loads its own plan with the
// command that accepts it, a person signs it as 0.1.0, a draft that moved is
// not found and a plan that moved is stale.
func TestDemoDeclareAcceptDraft(t *testing.T) {
	who := "alice@example.com"
	h := declareDemo(t, &who)
	saveDraft(t, h, []string{"payments-service"})
	ref := &dashboard.DraftRef{Tag: "draft-1", Digest: plan(t, h, dashboard.DeclareInput{}).Drafts[0].Digest}
	// A draft's requested range comes back unknown unless the person accepts it.
	d := plan(t, h, dashboard.DeclareInput{FromDraft: ref})
	if d.Plan.Ranges[0].Accepted || len(d.Plan.Unbacked) != 0 || len(d.Plan.Notes) != 2 || !strings.HasSuffix(d.Command, "--from-draft draft-1") {
		t.Fatalf("%+v %s", d.Plan, d.Command)
	}
	kept := plan(t, h, dashboard.DeclareInput{FromDraft: ref, Accept: []string{"payments-service"}})
	if !kept.Plan.Ranges[0].Accepted || !strings.HasSuffix(kept.Command, "--from-draft draft-1 --accept payments-service") {
		t.Fatalf("%+v %s", kept.Plan, kept.Command)
	}
	signed := accept(t, h, dashboard.DeclareAcceptInput{IntentDigest: d.Plan.IntentDigest, Mode: "sign", FromDraft: ref})
	moved := plan(t, h, dashboard.DeclareInput{FromDraft: &dashboard.DraftRef{Tag: "draft-1", Digest: "sha256:" + strings.Repeat("0", 64)}})
	stale := accept(t, h, dashboard.DeclareAcceptInput{IntentDigest: "sha256:" + strings.Repeat("1", 64), Mode: "draft"})
	got := []string{code(signed.Refusal), signed.Tag, code(moved.Refusal), code(stale.Refusal)}
	if want := []string{"", "0.1.0", "DraftNotFound", "PlanStale"}; !slices.Equal(got, want) || stale.Plan == nil || !signed.Signed {
		t.Fatalf("got %v, want %v (stale plan %v)", got, want, stale.Plan)
	}
}

// TestDemoDeclareWithdraw: withdrawing a draft closes it and the next plan
// no longer lists it; a draft that is not there is not found, and an agent
// is never offered a signature.
func TestDemoDeclareWithdraw(t *testing.T) {
	who := "alice@example.com"
	h := declareDemo(t, &who)
	saveDraft(t, h, []string{"payments-service"})
	ref := &dashboard.DraftRef{Tag: "draft-1", Digest: plan(t, h, dashboard.DeclareInput{}).Drafts[0].Digest}
	w := accept(t, h, dashboard.DeclareAcceptInput{IntentDigest: "sha256:" + strings.Repeat("2", 64), Mode: "withdraw", FromDraft: ref})
	again := accept(t, h, dashboard.DeclareAcceptInput{IntentDigest: "sha256:" + strings.Repeat("2", 64), Mode: "withdraw", FromDraft: ref})
	if w.Refusal != nil || w.Tag != "draft-1" || code(again.Refusal) != "DraftNotFound" || plan(t, h, dashboard.DeclareInput{}).DraftsTotal != 0 {
		t.Fatalf("withdraw %+v, again %+v", w, again)
	}
	agent := "system:serviceaccount:pacto:agent"
	if a := plan(t, declareDemo(t, &agent), dashboard.DeclareInput{}); a.Signing.Mode != "none" || a.Signing.Reason != demoNoSignIn {
		t.Fatalf("an agent is offered %+v", a.Signing)
	}
}

// TestDemoDeclarerPlansNoAcceptance: the demo plans no acceptances, so the
// accept offer signs nothing and carrying one out is refused.
func TestDemoDeclarerPlansNoAcceptance(t *testing.T) {
	d := newDemoDeclarer(func(*http.Request) string { return "" })
	if o := d.AcceptOffer(nil, ""); o.Signing.Mode != "none" || o.SignTicket != "" {
		t.Fatalf("%+v", o)
	}
	if a, err := d.AcceptRanges(nil, dashboard.AcceptTarget{Key: "orders"}, dashboard.AcceptExecuteInput{}); err != nil || a.Refusal == nil || a.Refusal.Code != refusal.AcceptNothingProposed {
		t.Fatalf("%+v %v", a, err)
	}
}

// claimDemo is the demo's dashboard signed in as who, whose declarer hands
// each claim it signs to the fleet the way the tab refolds it: the claimed
// revisions it last got are in *claims.
func claimDemo(t *testing.T, who *string, claims *[]fleet.RawRevision) (http.Handler, *demoDeclarer) {
	t.Helper()
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	state := func(*http.Request) dashboard.AuthState {
		return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Method: "oidc", User: *who}
	}
	d := newDemoDeclarer(func(r *http.Request) string { return state(r).User })
	d.bundle = func(ref string) *contract.Bundle { return byRef[ref] }
	d.claimed = func(revs []fleet.RawRevision) error { *claims = revs; return nil }
	return demoHandler(dashboard.Options{
		Fleet:   func(context.Context) (*fleet.Query, error) { return q, nil },
		Auth:    &dashboard.Auth{Login: true, State: state},
		Declare: d,
	}), d
}

// unownedExternals are the UNOWNED_EXTERNAL items of snap, by entity key.
func unownedExternals(t *testing.T, snap *fleet.FleetSnapshot) []string {
	t.Helper()
	var out []string
	l, err := fleet.NewQuery(snap).Attention(fleet.AttentionFilter{Category: "unowned", Limit: fleet.MaxAttentionLimit})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range l.Items {
		if it.Code == "UNOWNED_EXTERNAL" {
			out = append(out, it.Entity.Key)
		}
	}
	return out
}

// TestDemoDeclarerClaimsExternal: a person claims stripe in the tab. The
// plan names the owner, the claimed repository and inferredFrom
// external:stripe, signs through the simulated fresh login and saves no
// draft; an agent signs nothing. Publishing hands the claimed revision to
// the fleet, which then links stripe to its owner and stops routing it.
func TestDemoDeclarerClaimsExternal(t *testing.T) {
	f := &claimFlow{t: t, who: "alice@example.com"}
	f.h, _ = claimDemo(t, &f.who, &f.claims)
	f.ownerRequired()
	p := f.planInferredFrom()
	f.signFlowRefusals(p)
	f.agentSignsNothing(p)
	before := unownedExternals(t, demoFleet(t))
	if !slices.Contains(before, "stripe") {
		t.Fatalf("stripe is not routed before the claim: %v", before)
	}
	f.personSignsAndPublishes(p)
	f.fleetReadsClaimed(before)
	f.claimAgain()
}

// claimFlow drives the claim of external:stripe through the demo tab as who.
type claimFlow struct {
	t      *testing.T
	h      http.Handler
	who    string
	claims []fleet.RawRevision
	// version is the version the claim plans: the next of stripe-api's series
	version string
}

var claimTeam = dashboard.ClaimInput{Owner: "team-platform"}

func (f *claimFlow) ask(in dashboard.DeclareInput) dashboard.DeclareAnswer {
	f.t.Helper()
	in.ServiceKey = "external:stripe"
	var a dashboard.DeclareAnswer
	post(f.t, f.h, "/api/fleet/declare", in, &a)
	return a
}

func (f *claimFlow) do(in dashboard.DeclareAcceptInput) dashboard.DeclareAcceptAnswer {
	f.t.Helper()
	in.ServiceKey = "external:stripe"
	var a dashboard.DeclareAcceptAnswer
	post(f.t, f.h, "/api/fleet/declare/accept", in, &a)
	return a
}

func (f *claimFlow) ownerRequired() {
	if r := f.ask(dashboard.DeclareInput{}); code(r.Refusal) != "OwnerRequired" || r.Plan != nil {
		f.t.Fatalf("no owner: %+v", r)
	}
}

// planInferredFrom (R15-claim): the claim continues stripe-api, the
// contract that already stands for stripe: its next version, migrated from
// pactoVersion 2.4 with a note that says so, naming the owner and inferredFrom
// external:stripe, and signs through the simulated fresh login.
func (f *claimFlow) planInferredFrom() *dashboard.DeclarePlan {
	t := f.t
	a := f.ask(dashboard.DeclareInput{ClaimInput: claimTeam})
	p := a.Plan
	if p == nil || semver.Compare(p.Version, "2024.01.03") <= 0 {
		t.Fatalf("the claim does not continue stripe-api's series above 2024.01.03: %+v %+v", p, a.Refusal)
	}
	f.version = p.Version
	got := []string{p.Service, p.BundleRepo, p.State, p.InferredFrom, p.Owner, a.Signing.Mode, a.Signing.Identity, a.Command}
	want := []string{"stripe-api", "demo.pacto.local/stripe-api", contract.DeclarationDeclared, "external:stripe", "team-platform", "fresh-login", f.who,
		"pacto block publish service/stripe-api --start external:stripe --owner team-platform --registry demo.pacto.local --intent " + p.IntentDigest}
	if !slices.Equal(got, want) || a.SignTicket == "" || a.SignedIn || a.NoDraft == "" || !a.Write.Available {
		t.Fatalf("got %v %+v, want %v", got, a, want)
	}
	if note := "the baseline stripe-api 2024.01.03 is at pactoVersion 2.4; this claim migrates it to " + contract.Current(); !slices.Contains(p.Notes, note) {
		t.Fatalf("no migration note %q in %q", note, p.Notes)
	}
	f.inferredFilesAgree(p)
	return p
}

// inferredFilesAgree: the claim's pacto.yaml is the next version at the
// current pactoVersion for external stripe, owned by team-platform, and its
// record says inferredFrom external:stripe, asked by the one signing in.
func (f *claimFlow) inferredFilesAgree(p *dashboard.DeclarePlan) {
	t := f.t
	c, _, err := contract.ParseDocument([]byte(p.Contract.Text))
	if err != nil || c.PactoVersion != contract.Current() || c.Service.Version != p.Version || c.Service.External != "stripe" || c.Service.Owner.DisplayString() != "team-platform" {
		t.Fatalf("pacto.yaml %v\n%s", err, p.Contract.Text)
	}
	if rec, err := contract.ParseInferredRecord([]byte(p.Record.Text)); err != nil || rec.Declaration.InferredFrom != "external:stripe" || rec.Declaration.Asker.Subject != f.who {
		t.Fatalf("record %v\n%s", err, p.Record.Text)
	}
}

// signFlowRefusals: back from the sign-in the tab is signed in; a claim
// saves no draft and a stale intent is refused with the fresh plan.
func (f *claimFlow) signFlowRefusals(p *dashboard.DeclarePlan) {
	if back := f.ask(dashboard.DeclareInput{ClaimInput: claimTeam, IntentDigest: p.IntentDigest}); !back.SignedIn {
		f.t.Fatalf("back from the simulated sign-in: %+v", back)
	}
	if r := f.do(dashboard.DeclareAcceptInput{ClaimInput: claimTeam, IntentDigest: p.IntentDigest, Mode: "draft"}); code(r.Refusal) != "DraftNotOffered" {
		f.t.Fatalf("draft: %+v", r)
	}
	if r := f.do(dashboard.DeclareAcceptInput{ClaimInput: claimTeam, IntentDigest: "sha256:" + strings.Repeat("1", 64), Mode: "sign"}); code(r.Refusal) != "PlanStale" || r.Plan == nil {
		f.t.Fatalf("stale: %+v", r)
	}
}

// agentSignsNothing: an agent gets a plan with no signing and is refused.
func (f *claimFlow) agentSignsNothing(p *dashboard.DeclarePlan) {
	person := f.who
	f.who = "system:serviceaccount:agents:pay-agent"
	defer func() { f.who = person }()
	if r := f.ask(dashboard.DeclareInput{ClaimInput: claimTeam}); r.Signing.Mode != "none" || r.SignTicket != "" || !strings.Contains(r.Signing.Reason, "agent") {
		f.t.Fatalf("agent plan: %+v", r)
	}
	if r := f.do(dashboard.DeclareAcceptInput{ClaimInput: claimTeam, IntentDigest: p.IntentDigest, Mode: "sign"}); code(r.Refusal) != "NotAllowed" || f.claims != nil {
		f.t.Fatalf("agent sign: %+v", r)
	}
}

// personSignsAndPublishes hands the one claimed revision to the fleet.
func (f *claimFlow) personSignsAndPublishes(p *dashboard.DeclarePlan) {
	done := f.do(dashboard.DeclareAcceptInput{ClaimInput: claimTeam, IntentDigest: p.IntentDigest, Mode: "sign"})
	if done.Refusal != nil || done.Tag != f.version || !done.Signed || !strings.HasPrefix(done.Published, "demo.pacto.local/stripe-api@sha256:") || len(f.claims) != 1 {
		f.t.Fatalf("sign: %+v (%d claims)", done, len(f.claims))
	}
}

// fleetReadsClaimed: the refolded fleet links stripe to its owner and stops
// routing it.
func (f *claimFlow) fleetReadsClaimed(before []string) {
	t := f.t
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := buildDemoFleet(bundlesFS(t), partners, f.claims...)
	if err != nil {
		t.Fatal(err)
	}
	cl := snap.Externals["stripe"].Claim
	if cl == nil || cl.Owner != "team-platform" || cl.By != f.who || cl.Version != f.version {
		t.Fatalf("claim %+v, limitations %+v", cl, snap.Limitations)
	}
	if after := unownedExternals(t, snap); slices.Contains(after, "stripe") || len(after) != len(before)-1 {
		t.Fatalf("still routed after the claim: %v (before %v)", after, before)
	}
}

// claimAgain: the same claim is unchanged; a new owner is the next version.
func (f *claimFlow) claimAgain() {
	if again := f.ask(dashboard.DeclareInput{ClaimInput: claimTeam}); again.Plan.Unchanged != f.version {
		f.t.Fatalf("the same claim again: %+v", again.Plan)
	}
	other := f.ask(dashboard.DeclareInput{ClaimInput: dashboard.ClaimInput{Owner: "team-payments"}})
	if semver.Compare(other.Plan.Version, f.version) <= 0 || other.Plan.Unchanged != "" {
		f.t.Fatalf("a new owner: %+v", other.Plan)
	}
}

// TestDemoClaimEdges: a claim names its service with --name, accepting a
// plan with no owner or with nothing changed writes nothing, a fleet that
// cannot refold refuses the claim, and a tab with no fleet to refold still
// records it.
func TestDemoClaimEdges(t *testing.T) {
	const who = "alice@example.com"
	in := dashboard.ClaimInput{Owner: "team-platform", Name: "payments-stripe"}
	d := newDemoDeclarer(nil)
	a, _ := d.planClaim(who, "stripe", in, "", nil)
	if a.Plan.Service != "payments-stripe" || a.Plan.BundleRepo != "demo.pacto.local/payments-stripe" ||
		a.Command != "pacto block publish service/payments-stripe --start external:stripe --owner team-platform --registry demo.pacto.local --intent "+a.Plan.IntentDigest {
		t.Fatalf("%+v %s", a.Plan, a.Command)
	}
	if r, err := d.acceptClaim(who, "stripe", dashboard.DeclareAcceptInput{Mode: "sign"}, nil); err != nil || code(r.Refusal) != "OwnerRequired" {
		t.Fatalf("no owner: %+v %v", r, err)
	}
	ok := dashboard.DeclareAcceptInput{Mode: "sign", IntentDigest: a.Plan.IntentDigest, ClaimInput: in}
	if r, err := d.acceptClaim(who, "stripe", ok, nil); err != nil || r.Tag != "0.1.0" {
		t.Fatalf("no fleet to refold: %+v %v", r, err)
	}
	if r, err := d.acceptClaim(who, "stripe", ok, nil); err != nil || code(r.Refusal) != "AlreadyDeclared" {
		t.Fatalf("nothing changed: %+v %v", r, err)
	}
	broken := newDemoDeclarer(nil)
	broken.claimed = func([]fleet.RawRevision) error { return os.ErrInvalid }
	if _, err := broken.acceptClaim(who, "stripe", ok, nil); err != os.ErrInvalid {
		t.Fatalf("a fleet that cannot refold: %v", err)
	}
}

// springWorkload is a golden path the demo catalog holds.
func springWorkload() dashboard.DeclareWorkload {
	return dashboard.DeclareWorkload{Key: "template:default/springboot-service", Name: "springboot-service",
		Template: &fleet.InferredTemplate{Name: "springboot-service", Entity: "template:default/springboot-service", Summary: "A Spring Boot service",
			From: "Backstage (backstage.acme.example)", OwnerKey: "group:default/platform-team", Acceptable: true}}
}

// TestDemoDeclareTemplatePlan: a golden path the demo catalog holds plans a
// contract-only golden path that infers nothing, under its template:
// subject.
func TestDemoDeclareTemplatePlan(t *testing.T) {
	d := newDemoDeclarer(func(*http.Request) string { return "alice@example.com" })
	w := springWorkload()
	r := httptest.NewRequest(http.MethodPost, "/api/fleet/declare", nil)
	a, err := d.Plan(r, w, dashboard.DeclareInput{ServiceKey: w.Key})
	if err != nil || a.Refusal != nil || !d.MayDeclareTemplate(r.Context()) {
		t.Fatalf("%v %+v", err, a)
	}
	p := a.Plan
	doc, _, err := contract.ParseDocument([]byte(p.Contract.Text))
	if err != nil || doc.Service.Template == nil || doc.Service.Summary != "A Spring Boot service" {
		t.Fatalf("pacto.yaml: %v\n%s", err, p.Contract.Text)
	}
	rec, err := contract.ParseInferredRecord([]byte(p.Record.Text))
	if err != nil || rec.Inputs.Cluster != nil || rec.Declaration.InferredFrom != "" || p.InferredFrom != "" || len(p.Notes) != 3 || a.PRCLI != "" {
		t.Fatalf("%v %+v %+v", err, rec, p)
	}
	if a.Command != "pacto block publish golden-path/springboot-service --start inferred:default/springboot-service --backstage-url https://backstage.acme.example --registry demo.pacto.local --intent "+p.IntentDigest {
		t.Fatalf("command %q", a.Command)
	}
}

// TestDemoDeclareTemplateBare: a template the catalog names no owner or
// description of plans no owner note and no summary.
func TestDemoDeclareTemplateBare(t *testing.T) {
	w := springWorkload()
	w.Template.OwnerKey, w.Template.Summary = "", ""
	if p := demoTemplatePlan(w, "alice@example.com"); len(p.Notes) != 2 || strings.Contains(p.Contract.Text, "summary") {
		t.Fatalf("%+v", p)
	}
}

// TestDemoDeclareTemplateDraft: Save draft writes draft-1 under the
// template: subject, and accepting it names that subject again.
func TestDemoDeclareTemplateDraft(t *testing.T) {
	d := newDemoDeclarer(func(*http.Request) string { return "alice@example.com" })
	w := springWorkload()
	r := httptest.NewRequest(http.MethodPost, "/api/fleet/declare", nil)
	a, _ := d.Plan(r, w, dashboard.DeclareInput{ServiceKey: w.Key})
	out, err := d.Accept(r, w, dashboard.DeclareAcceptInput{ServiceKey: w.Key, IntentDigest: a.Plan.IntentDigest, Mode: "draft"})
	const accept = "pacto block plan golden-path/springboot-service --start inferred:default/springboot-service --backstage-url https://backstage.acme.example --registry demo.pacto.local --from-draft draft-1"
	if err != nil || out.Tag != "draft-1" || out.Command != accept {
		t.Fatalf("%v %+v", err, out)
	}
	_, digest, _ := strings.Cut(out.Published, "@")
	a, _ = d.Plan(r, w, dashboard.DeclareInput{ServiceKey: w.Key, FromDraft: &dashboard.DraftRef{Tag: "draft-1", Digest: digest}})
	if a.Command != accept || a.PRCLI != "" {
		t.Fatalf("from draft %q %q", a.Command, a.PRCLI)
	}
}

// The accept routes are served: a declared service answers that nothing is
// proposed, with the command; an unknown one is a 404 problem on both.
func TestDemoAcceptPlanRoutes(t *testing.T) {
	who := "alice@acme.io"
	q := fleet.NewQuery(demoFleet(t))
	state := func(*http.Request) dashboard.AuthState {
		return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Method: "oidc", User: who}
	}
	h := demoHandler(dashboard.Options{
		Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Auth: &dashboard.Auth{Login: true, State: state},
		Declare: newDemoDeclarer(func(*http.Request) string { return who }), AcceptPlan: demoAcceptPlan,
	})
	var a dashboard.AcceptPlanAnswer
	post(t, h, "/api/fleet/accept", map[string]string{"serviceKey": string(fleet.NewServiceKey("payments-service"))}, &a)
	if a.Refusal == nil || a.Refusal.Code != "AcceptNothingProposed" || !strings.Contains(a.Refusal.CLI, "--proposed") {
		t.Fatalf("%+v", a)
	}
	for _, p := range []string{"/api/fleet/accept", "/api/fleet/accept/execute"} {
		body := `{"serviceKey":"service:no-such","intentDigest":"sha256:00","mode":"sign"}`
		if p == "/api/fleet/accept" {
			body = `{"serviceKey":"service:no-such"}`
		}
		req := httptest.NewRequest(http.MethodPost, p, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", "browser-demo")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "detail") {
			t.Errorf("%s: %d %s", p, rec.Code, rec.Body)
		}
	}
}

// TestDemoSeededDrafts: legacy-billing opens with three drafts, newest
// first; bob's requests the payments-service range and loads its own plan.
func TestDemoSeededDrafts(t *testing.T) {
	who := "alice@example.com"
	q := fleet.NewQuery(demoFleet(t))
	d := newDemoDeclarer(func(*http.Request) string { return who })
	d.seedDrafts()
	h := demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Declare: d,
		Auth: &dashboard.Auth{Login: true, State: func(*http.Request) dashboard.AuthState {
			return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Method: "oidc", User: who}
		}}})
	a := plan(t, h, dashboard.DeclareInput{})
	if a.DraftsTotal != 3 || a.Drafts[0].Tag != "draft-3" || a.Drafts[0].OnBehalfOf != "bob@acme.io" || !slices.Equal(a.Drafts[0].Requested, []string{"payments-service ^2.1.0"}) {
		t.Fatalf("%+v", a.Drafts)
	}
	got := plan(t, h, dashboard.DeclareInput{FromDraft: &dashboard.DraftRef{Tag: "draft-3", Digest: a.Drafts[0].Digest}})
	if got.Refusal != nil || got.Plan == nil || !strings.HasSuffix(got.Command, "--from-draft draft-3") {
		t.Fatalf("%+v", got)
	}
}

// TestDemoDeclareProposesCatalogFields: the Backstage catalog's owner and
// domain for legacy-billing are proposed and stay out of pacto.yaml until
// accepted.
func TestDemoDeclareProposesCatalogFields(t *testing.T) {
	who := "ana@acme.io"
	h := declareDemo(t, &who)
	a := plan(t, h, dashboard.DeclareInput{})
	want := []dashboard.DeclareField{{Field: "service.owner", Value: "team:billing-ops", Source: "acme-billing-codeowners line 7 in acme/billing"},
		{Field: "service.domain", Value: "billing", Source: "backstage-catalog component:default/legacy-billing"}}
	if a.Plan == nil || !reflect.DeepEqual(a.Plan.Fields, want) || strings.Contains(a.Plan.Contract.Text, "owner") {
		t.Fatalf("%+v", a.Plan)
	}
	a = plan(t, h, dashboard.DeclareInput{Accept: []string{"service.owner", "service.domain"}})
	if code(a.Refusal) != "" || !a.Plan.Fields[0].Accepted || !strings.Contains(a.Plan.Contract.Text, "  owner:\n    team: billing-ops\n") ||
		!strings.Contains(a.Plan.Contract.Text, "  domain: billing\n") || !strings.Contains(a.Command, "--accept service.owner") {
		t.Fatalf("%+v %s", a.Refusal, a.Plan.Contract.Text)
	}
}
