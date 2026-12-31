// Package story is "the payments story": the one scenario every Pacto delivery
// demo plays (browser, Compose and Kubernetes). It holds real contracts for
// every service and version in the story, a plain service that is not
// pactified yet, and the Beats table: each beat's input and the outcome
// Pacto's own planning code gives for it. story_test.go proves every outcome
// with that code, so a demo only ever shows what the test proved.
//
// It imports only wasm-safe packages (no registry client, no Kubernetes), so
// the browser demo can import it.
package story

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// Files holds contracts/<service>/<version>/ (real pactoVersion 2.1 to 2.3
// bundles with a publish section) and plain/fraud/ (a service with a Dockerfile and
// Kubernetes manifests and no pacto.yaml: the starting point of the pactify act).
//
//go:embed all:contracts all:plain
var Files embed.FS

// Domain is the registry scope every story contract is published under. A
// demo that runs its own registry rewrites only this host.
const Domain = "registry.pacto.demo/story"

// The two environments, in promotion order. Each service has one Stage per
// environment, named after the service in a namespace named after the
// environment; prod takes its versions from the test Stage.
const (
	Test = "test"
	Prod = "prod"
)

// Now is the story's fixed clock.
var Now = time.Date(2026, 10, 22, 9, 0, 0, 0, time.UTC)

// Persona is someone who acts in the story.
type Persona struct {
	Name   string
	User   string
	Groups []string
}

// The personas. pay-agent is an agent working for dana, a developer on a
// team no change asks, so the person it names never has to decide; alice is
// on team payments and is never asked by the story, and leads it (team
// payments-leads, who approve payments-service into prod in the demo); carol is on team orders and is asked;
// pat is on team platform, the team that owns and removes the platform objects (offerings, golden paths, ladders,
// environments, gates, producers, clusters, sources and settings); promoter is the delivery controller itself.
var (
	PayAgent = Persona{Name: "pay-agent", User: "system:serviceaccount:agents:pay-agent"}
	Dana     = Persona{Name: "dana", User: "dana@example.com", Groups: []string{"team-web"}}
	Alice    = Persona{Name: "alice", User: "alice@example.com", Groups: []string{"team-payments", "team-payments-leads"}}
	// carol is on team commerce-team too (R12-11, R13-08, RC38): every team that owns a demo service has a member who may
	// act for it, and commerce-team owns orders-service; its group is the policy's team- prefix and the team's own name
	Carol = Persona{Name: "carol", User: "carol@example.com", Groups: []string{"team-orders", "team-commerce-team"}}
	// sam is alice's teammate on team payments and lena is on team billing: the person who decides a
	// destructive operation (a restore) somebody else in their team asked for.
	Sam  = Persona{Name: "sam", User: "sam@example.com", Groups: []string{"team-payments"}}
	Lena = Persona{Name: "lena", User: "lena@example.com", Groups: []string{"team-billing"}}
	// pat is on the platform's own teams too (R14-07, RC38): every team that owns an offering (storage's objectstore,
	// infra-data's postgresql, data-platform's event bus, the platform-* teams' policies) has a person on the Switch person menu who may act for it
	Pat = Persona{Name: "pat", User: "pat@example.com", Groups: []string{"team-platform", "team-storage", "team-infra-data", "team-platform-data",
		"team-platform-security", "team-platform-foundations", "team-platform-foundations-security", "team-data-platform"}}
	Promoter = Persona{Name: "promoter", User: "system:serviceaccount:pacto-delivery:pacto-operator-delivery"}
)

// Policy maps the personas to actor classes and contract teams to groups:
// a member of team-orders belongs to team orders.
var Policy = delivery.ClassPolicy{ControllerUser: Promoter.User, TeamGroupPrefix: "team-", TeamNarrowing: true}

// Class is the actor class Policy gives p.
func (p Persona) Class() delivery.ActorClass {
	return Policy.Classify(delivery.Identity{User: p.User, Groups: p.Groups})
}

// Beat is one step of the story: what is asked and what Pacto answers.
type Beat struct {
	ID string
	// Moment is the step of the five-moment guided path this beat is (1
	// pactify, 2 a safe change waits for a person in prod, 3 a breaking change asks only
	// the affected team, 4 a bad release is caught and rolled back, 5 every
	// step is a signed record), or 0 for "explore more". Demos play beats in
	// table order, guided or not, because each beat starts where the last one
	// left off; so the guided path shows moment 4 (B2) before moment 3 (B5).
	Moment int
	// Says is the one sentence a demo shows; Why says why it works.
	Says, Why string

	// Service and Environment name the Stage the operation is for.
	Service, Environment string
	// Type is the operation type; empty means promote.
	Type string
	// Level is the Stage's level when the beat runs; empty means autonomous,
	// which the story's Stages have climbed to. An observe beat plans what
	// a fully automatic Stage would have done (the shadow plan), so its
	// Expect is that would-have decision.
	Level delivery.Level
	// Version is the version running on the Stage in an autonomy beat,
	// whose From and To are levels.
	Version string
	// Actor raises the operation.
	Actor Persona
	// Reason is what the person says for an operation whose record keeps
	// one (an unfreeze says why it is unfrozen).
	Reason string
	// From and To are versions of Service; From empty is an empty Stage, To
	// empty means the beat plans nothing (its outcome is a verify verdict).
	From, To string
	// Base is the last published version the version rule checks To and
	// Tried against; empty means From.
	Base string
	// Tried is a version someone tried to publish instead of To.
	Tried string
	// Running is what else runs in Environment: service to version.
	Running map[string]string
	// Uncontracted are workloads that run in Environment with no contract yet
	// (the cold start), which the node agent saw calling Service.
	Uncontracted []string
	// Verified is what each consumer's test Stage verified, oldest first:
	// where a version that can move first comes from.
	Verified map[string][]string
	// Failed marks To as already failed on this Stage; Unpublished makes To a
	// copy pushed with plain oras, so pacto publish never published it;
	// Frozen freezes the Stage; Accepted means From shipped on an accepted
	// unknown, so it was never verified here.
	Failed, Unpublished, Frozen, Accepted bool

	Expect Outcome
}

// Outcome is what Pacto answers for a beat.
type Outcome struct {
	// Classification is the contract diff from Base (or From) to To.
	Classification string
	// RequiredBump is the smallest bump that classification needs.
	RequiredBump diff.Bump
	// Refused is Tried when the version rule refuses it.
	Refused string
	// Predicted is what the plan expects the promoter to do.
	Predicted delivery.Prediction
	// Refusal names what rejected the operation: a conflict code or a gate.
	Refusal string
	// Decision is what a person is asked for, empty when nobody is asked.
	Decision delivery.Decision
	// Asked are the teams asked, the only ones whose members may answer.
	Asked []string
	// MoveFirst are the consumer versions that can ship first ("checkout 1.9.0").
	MoveFirst []string
	// Verify is the verify gate's verdict after the version ships, when the
	// beat is about one.
	Verify delivery.Result
	// Concluded is "outcome/verification" for an operation the controller
	// concludes without planning it (an unfreeze), so Predicted stays empty:
	// the operator plans no freeze-facet operation
	// (TestFrozenPromoteWaitsAndUnfreeze).
	Concluded string
}

var (
	before3 = map[string]string{"checkout": "1.8.0", "orders": "1.4.0"}
	after6  = map[string]string{"checkout": "1.9.0", "orders": "1.4.0"}
	inTest  = map[string][]string{"checkout": {"1.8.0", "1.9.0"}, "orders": {"1.4.0"}}
)

// Beats is the story, in order. A demo plays the beats it can; a beat it
// does not play is proven by the unit tests only.
var Beats = []Beat{
	// cold-start: only payments has a contract, and the node agent saw orders
	// call it. Even a Stage that trusts declared consumers only holds.
	// Unit-proven only (TestBeats/cold-start, TestColdStartAsksToAcceptTheUnknown):
	// no demo plays it yet.
	{
		ID:      "cold-start",
		Says:    "Pacto saw orders call payments with no contract, so a breaking payments 3.0.0 waits for a person to accept that unknown or for orders to get a contract.",
		Why:     "No contract says who depends on payments yet, and what Pacto cannot see is never a yes.",
		Service: "payments", Environment: Prod, Actor: PayAgent, From: "2.3.0", To: "3.0.0", Uncontracted: []string{"orders"},
		Expect: Outcome{Classification: "BREAKING", RequiredBump: diff.BumpMajor, Predicted: delivery.PredictHeld,
			Decision: delivery.AcceptUnknown, Asked: []string{"payments"}},
	},
	// The pactify input, contracts/fraud/1.0.0, is what pacto init writes in
	// plain/fraud (TestPactifyWritesTheFraudContract), and a first version
	// ships with nobody.
	{
		ID: "pactify", Moment: 1,
		Says:    "pacto init writes fraud's contract, its Stage starts by watching, and Pacto notes it would have shipped 1.0.0 to test with nobody involved.",
		Why:     "A new Stage starts on observe, and nothing depends on fraud yet, so its first version breaks no one.",
		Service: "fraud", Environment: Test, Actor: PayAgent, To: "1.0.0", Level: delivery.LevelObserve,
		Expect: Outcome{Predicted: delivery.PredictProceeds},
	},
	// advise: Pacto earned the proposal from what fraud's test Stage
	// observed. pay-agent asks for the raise; a person of team risk, fraud's
	// owner, decides (TestRaiseIsDecidedByTheServiceTeam).
	{
		ID:      "advise",
		Says:    "Pacto proposes that fraud move up to advise, and a person of team risk other than the one who asked confirms it.",
		Why:     "Every raise is one level, earned by evidence and confirmed by the team that owns the service.",
		Service: "fraud", Environment: Test, Type: delivery.TypeAutonomy, Actor: PayAgent, From: "observe", To: "advise", Version: "1.0.0",
		Expect: Outcome{Predicted: delivery.PredictHeld, Decision: delivery.Approve, Asked: []string{"risk"}},
	},
	// B1: prod's health check reads Mira, which signs no verdict, so its pass
	// never clears a version in production: 2.3.0 runs there on an accepted
	// unknown, a rollback to it is an unknown too, and once 2.4.0 ships its
	// own check after release waits for a person again.
	{
		ID: "B1", Moment: 2,
		Says:    "payments 2.4.0 adds an endpoint that breaks nobody, and in prod it waits for a person on team payments to accept what Pacto cannot confirm.",
		Why:     "checkout and orders accept payments ^2, and prod's health check signs no verdict, so agents propose and a person decides in prod.",
		Service: "payments", Environment: Prod, Actor: PayAgent, From: "2.3.0", To: "2.4.0", Running: before3, Accepted: true,
		Expect: Outcome{Classification: "NON_BREAKING", RequiredBump: diff.BumpPatch, Predicted: delivery.PredictHeld,
			Decision: delivery.AcceptUnknown, Asked: []string{"payments"}},
	},
	// B2: the story proves the rollback is bound to the promote it undoes and
	// that a digest already in FailedDigests is refused (the test sets Failed
	// by hand). That a failed health check puts 2.4.0 there and raises the
	// rollback is proven by the operator (TestRecheckAfterRelease and
	// TestFailedVerifyRollsBackOnceAndNeverRetries).
	{
		ID: "B2", Moment: 4,
		Says:    "The prod error ratio rises after 2.4.0, the health check fails and payments rolls back to 2.3.0 on its own.",
		Why:     "The check reads the service's own traces and cites the query, and 2.4.0 is never promoted on that Stage again.",
		Service: "payments", Environment: Prod, Type: delivery.TypeRollback, Actor: Promoter, From: "2.4.0", To: "2.3.0",
		Expect: Outcome{Predicted: delivery.PredictProceeds, Verify: delivery.Fail},
	},
	// step-down: after B2's automatic rollback the promoter lowers payments in
	// prod one level. That a confirmed Fail raises it and an Unknown never does
	// is proven by the operator (ladder_test.go); the story proves a lowering
	// needs nobody.
	{
		ID:      "step-down",
		Says:    "Because a version Pacto shipped on its own failed, payments in prod steps down to auto for non-breaking changes.",
		Why:     "Lowering a level needs no approval, and the record names the failure that caused it.",
		Service: "payments", Environment: Prod, Type: delivery.TypeAutonomy, Actor: Promoter, From: "autonomous", To: "auto-nonbreaking", Version: "2.3.0",
		Expect: Outcome{Predicted: delivery.PredictProceeds},
	},
	// environment: payments 2.4.1 is the first version to declare environments,
	// and it declares only test. pacto publish validated those values; only the
	// prod Stage knows it delivers to prod, so the pacto.environment gate holds
	// the promote for team payments. 2.4.2 declares every environment.
	// Covered by unit tests (TestBeats/environment, TestEnvironmentGateAcrossTheStory)
	// and played by the browser demo; the Kubernetes demo never publishes 2.4.1.
	{
		ID:      "environment",
		Says:    "payments 2.4.1 declares values for test but none for prod, so its promote to prod waits for team payments.",
		Why:     "A contract that declares environments says what each one runs, and 2.4.1 names no environment for the prod Stage.",
		Service: "payments", Environment: Prod, Actor: PayAgent, From: "2.3.0", To: "2.4.1", Running: before3,
		Expect: Outcome{Classification: "NON_BREAKING", RequiredBump: diff.BumpPatch, Predicted: delivery.PredictHeld,
			Decision: delivery.Approve, Asked: []string{"payments"}},
	},
	// B3: the story proves that a failed 2.4.2 is refused on test again and
	// that prod refuses a version its test Stage never offered. That the
	// claim gate fails 2.4.2 and records it as failed is proven by the
	// operator (TestRuntimeClaimGate and
	// TestFailedVerifyRollsBackOnceAndNeverRetries).
	{
		ID:      "B3",
		Says:    "payments 2.4.2 calls fraud, which its contract never declares, so it fails in test and never reaches prod.",
		Why:     "The node agent saw a call the contract does not name, and a seen contradiction is a failure.",
		Service: "payments", Environment: Test, Actor: PayAgent, From: "2.4.0", To: "2.4.2",
		Expect: Outcome{Classification: "NON_BREAKING", RequiredBump: diff.BumpPatch, Predicted: delivery.PredictProceeds, Verify: delivery.Fail},
	},
	{
		ID:      "B4",
		Says:    "The fix removes a field, so publishing it as 2.4.3 is refused; 3.0.0 is published signed and a copy pushed with plain oras is never offered.",
		Why:     "Removing a field is breaking, a breaking change needs a major bump, and only what pacto publish signed is a candidate.",
		Service: "payments", Environment: Test, Actor: PayAgent, From: "2.4.0", To: "3.0.0", Base: "2.4.2", Tried: "2.4.3", Unpublished: true,
		Expect: Outcome{Classification: "BREAKING", RequiredBump: diff.BumpMajor, Refused: "2.4.3",
			Predicted: delivery.PredictRejected, Refusal: delivery.GatePublished},
	},
	{
		ID: "B5", Moment: 3,
		Says:    "payments 3.0.0 is held for prod: only checkout and orders are asked, and checkout 1.9 can ship first.",
		Why:     "checkout 1.8 and orders 1.4 accept only payments ^2, and checkout 1.9, already verified in test, accepts ^2 || ^3.",
		Service: "payments", Environment: Prod, Actor: PayAgent, From: "2.3.0", To: "3.0.0", Running: before3, Verified: inTest,
		Expect: Outcome{Classification: "BREAKING", RequiredBump: diff.BumpMajor, Predicted: delivery.PredictHeld,
			Decision: delivery.Approve, Asked: []string{"checkout", "orders"}, MoveFirst: []string{"checkout 1.9.0"}},
	},
	// B6 plans 3.0.0 again once checkout 1.9 runs in prod. On Kubernetes the
	// operation held in B5 keeps the owners it was admitted with until the
	// delivery logic re-asks only the teams still affected (ledger C); until
	// then the demo cancels and proposes 3.0.0 again. This outcome is the plan,
	// which is what both paths ask.
	{
		ID:      "B6",
		Says:    "checkout 1.9 ships first, and planning 3.0.0 again now asks only orders.",
		Why:     "checkout 1.9 accepts payments ^2 || ^3, so the only consumer left that does not accept 3.0.0 is orders 1.4.",
		Service: "payments", Environment: Prod, Actor: PayAgent, From: "2.3.0", To: "3.0.0", Running: after6, Verified: inTest,
		Expect: Outcome{Classification: "BREAKING", RequiredBump: diff.BumpMajor, Predicted: delivery.PredictHeld,
			Decision: delivery.Approve, Asked: []string{"orders"}},
	},
	// B7: the story proves only who may decide. That carol's approval counts
	// only with a fresh sign-in is proven by the operator
	// (TestBreakingChangeWaitsForTheConsumersTeam, its stale-login approval).
	{
		ID:      "B7",
		Says:    "pay-agent cannot approve, alice cannot either, and carol signs in again and approves 3.0.0.",
		Why:     "Only a person on the asked team may decide, and an agent is never a person.",
		Service: "payments", Environment: Prod, Actor: PayAgent, From: "2.3.0", To: "3.0.0", Running: after6, Verified: inTest,
		Expect: Outcome{Classification: "BREAKING", RequiredBump: diff.BumpMajor, Predicted: delivery.PredictHeld,
			Decision: delivery.Approve, Asked: []string{"orders"}},
	},
	// B8: the story proves only that Mira says Unknown on too little
	// telemetry. That the Stage waits and an accepted unknown is recorded as
	// accepted is proven by the operator (TestVerifyUnknownHoldsAfterApply)
	// and pkg/delivery's record tests.
	{
		ID:      "B8",
		Says:    "Too little telemetry arrives in the verify window, so the check says Unknown and the Stage waits until carol accepts the unknown.",
		Why:     "I don't know is never yes: an accepted unknown is recorded as accepted, never as a pass.",
		Service: "payments", Environment: Prod,
		Expect: Outcome{Verify: delivery.Unknown},
	},
	{
		ID: "B9", Moment: 5,
		Says:    "carol rolls 3.0.0 back, automation holds off, and every step so far reads back from signed records.",
		Why:     "A person's rollback sets an auto-hold so automation never undoes the choice, and each decision is a signed record.",
		Service: "payments", Environment: Prod, Type: delivery.TypeRollback, Actor: Carol, From: "3.0.0", To: "2.3.0",
		Expect: Outcome{Predicted: delivery.PredictProceeds},
	},
	// B10: the story starts from a Stage already frozen and proves that an
	// agent cannot unfreeze it, a person can and a frozen Stage ships nothing.
	// That a stream whose newest record went missing freezes the Stage is
	// proven by the operator (TestStreamConflictFreezesTheStage).
	{
		ID:      "B10",
		Says:    "A missing record freezes payments in prod until alice unfreezes it.",
		Why:     "A frozen Stage ships nothing automatically, and only a person may unfreeze it.",
		Service: "payments", Environment: Prod, Type: delivery.TypeUnfreeze, Actor: Alice, Frozen: true,
		Reason: "the missing record was found in the registry and verifies again",
		Expect: Outcome{Concluded: "Succeeded/Unverified"},
	},
	// agent: pay-agent is a service like any other. Its contract declares its
	// tools (an mcp interface), its model (an external dependency named by its
	// version) and its eval suite (a check), and its test Stage runs that suite
	// through a suite runner. 1.1.0 swaps the model, which Pacto cannot check,
	// so it needs at least a minor version. 1.0.0 shipped on an accepted
	// unknown, so a rollback would return to a version never verified here and
	// payments accepts that unknown before 1.1.0 ships.
	{
		ID:      "agent",
		Says:    "pay-agent 1.1.0 swaps its model, passes only 1 of its 2 evals in test, and rolls back without reaching prod.",
		Why:     "An agent ships like any other service, and the eval suite it ships is the check after release.",
		Service: "pay-agent", Environment: Test, Actor: PayAgent, From: "1.0.0", To: "1.1.0", Accepted: true,
		Expect: Outcome{Classification: "POTENTIAL_BREAKING", RequiredBump: diff.BumpMinor, Predicted: delivery.PredictHeld,
			Decision: delivery.AcceptUnknown, Asked: []string{"payments"}, Verify: delivery.Fail},
	},
	// B-readiness: payments 2.4.4 is 2.4.2 with its load test not done, so the
	// readiness it declares is 70 against minScore 90. A promote into a
	// production Stage needs a passing readiness, so pacto.readiness rejects
	// it and nobody is asked (TestStoryReadinessBeat).
	{
		ID:      "B-readiness",
		Says:    "payments 2.4.4 is refused in prod: its readiness is 70 and production needs 90.",
		Why:     "A promotion into production needs the readiness its contract declares to reach minScore, and the 2.4.4 load test is not done.",
		Service: "payments", Environment: Prod, Actor: PayAgent, From: "2.4.2", To: "2.4.4", Running: before3,
		Expect: Outcome{Classification: "NON_BREAKING", RequiredBump: diff.BumpPatch, Predicted: delivery.PredictRejected, Refusal: delivery.GateReadiness},
	},
}

// Bundle reads the story contract of service at version.
func Bundle(service, version string) (*contract.Bundle, error) {
	sub, err := fs.Sub(Files, path.Join("contracts", service, version))
	if err != nil {
		return nil, err
	}
	raw, err := fs.ReadFile(sub, "pacto.yaml")
	if err != nil {
		return nil, fmt.Errorf("%s %s is not in the story: %w", service, version, err)
	}
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", service, version, err)
	}
	return &contract.Bundle{Contract: c, RawYAML: raw, FS: sub}, nil
}

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ArtifactDigest stands in for the digest of the deploy artifact pacto
// publish pushes for service at version. A real registry gives other digests;
// the story compares versions and teams, never digests.
func ArtifactDigest(service, version string) string {
	if version == "" {
		return ""
	}
	return sha("manifests " + service + "@" + version)
}

// orasCopy is the digest of a copy of service at version pushed with plain oras.
func orasCopy(service, version string) string { return sha("oras copy " + service + "@" + version) }

// Revision is service at version as a Stage sees it: its artifact digest and
// the contract it names, pinned by the digest of its pacto.yaml.
func Revision(service, version string) (delivery.Revision, error) {
	if version == "" {
		return delivery.Revision{}, nil
	}
	b, err := Bundle(service, version)
	if err != nil {
		return delivery.Revision{}, err
	}
	return delivery.Revision{Digest: ArtifactDigest(service, version),
		ContractRef: "oci://" + Domain + "/" + service + "@" + sha(string(b.RawYAML)), Bundle: b, ConfigRefs: configRefs(b),
		SourceRevision: SourceRevision(service, version)}, nil
}

// SourceRevision is the git commit pacto publish stamped on service at
// version (org.opencontainers.image.revision): a 40-character SHA, as a
// pipeline passes it.
func SourceRevision(service, version string) string {
	return sha("source " + service + "@" + version)[len("sha256:"):][:40]
}

// configRefs resolves b's configuration refs to story contracts, as
// delivery.ResolveRevision resolves them from a registry, so the environment
// gate checks their values the same way.
func configRefs(b *contract.Bundle) validation.ConfigRefs {
	refs, _ := validation.ResolveConfigRefs(context.Background(), b.Contract, b.FS, validation.ConfigRefOptions{Resolver: storyResolver{}})
	return refs
}

// storyResolver resolves oci://<Domain>/<service>:<version> to that story
// contract.
type storyResolver struct{}

func (storyResolver) ResolveBundle(_ context.Context, ref string) (*contract.Bundle, error) {
	rest, ok := strings.CutPrefix(ref, "oci://"+Domain+"/")
	service, version, tagged := strings.Cut(rest, ":")
	if !ok || !tagged {
		return nil, fmt.Errorf("%s names no story contract", ref)
	}
	return Bundle(service, version)
}

// pacto is the Pacto object that checks service at version in env, as the
// operator reports it once reconciled.
func pacto(env string, r delivery.Revision) delivery.PactoView {
	c := r.Bundle.Contract
	var p delivery.PactoView
	p.Metadata.Namespace, p.Metadata.Name = env, c.Service.Name
	p.Status.ContractStatus, p.Status.StatusFormat = "Compliant", delivery.StatusFormatGuarantees
	p.Status.LastReconciledAt = Now.Format(time.RFC3339)
	owner := c.Service.Owner
	p.Status.Contract = &delivery.ContractInfoView{ServiceName: c.Service.Name, Version: c.Service.Version,
		Owner: &owner, ResolvedRef: r.ContractRef}
	p.Status.EvaluatedRevision = &delivery.EvaluatedView{ContractDigest: delivery.ContractDigest(r.ContractRef)}
	for _, d := range c.Dependencies {
		p.Status.Dependencies = append(p.Status.Dependencies, delivery.DependencyView{Name: d.Name, Ref: d.Ref, Required: d.Required, Compatibility: d.Compatibility, External: d.External, Version: d.Version})
	}
	return p
}

// observedBy is p as the operator reports it once the node agent saw each
// uncontracted Deployment in env call it, with complete coverage.
func observedBy(p delivery.PactoView, env string, callers []string) delivery.PactoView {
	for _, c := range callers {
		p.Status.ObservedCallers = append(p.Status.ObservedCallers,
			delivery.ObservedCallerView{Namespace: env, Kind: "Deployment", Name: c, Source: "ebpf"})
	}
	p.Status.ObservedCallersCoverage = &delivery.CallerCoverageView{State: "complete", RefreshSeconds: 300}
	return p
}

// Checks are the verify checks a Stage of the story runs beside the Pacto
// contract check: pay-agent's test Stage runs the eval suite pay-agent ships
// through a suite runner and needs 95% of its cases to pass.
func Checks(service, env string) []delivery.GateCheck {
	if service != "pay-agent" || env != Test {
		return nil
	}
	return []delivery.GateCheck{{Name: "evals", Provider: "evals", Suite: "evals", Params: map[string]string{"minPassRate": "0.95"}}}
}

func stage(service, env string) delivery.StageSpec {
	s := delivery.StageSpec{Service: delivery.ServiceRef{Name: service}, Environment: env, ApplyRef: delivery.ApplyRef{Name: service}}
	s.Gates.Impact.DeclaredConsumersOnly = true // an observed uncontracted caller still holds
	s.Gates.Verify.Checks = Checks(service, env)
	if env == Test {
		s.Candidates.OCIRepositoryRef = &delivery.LocalRef{Name: service + "-candidates"}
	} else {
		s.Candidates.UpstreamStage = &delivery.StageRef{Name: service, Namespace: Test}
	}
	return s
}

// history is what the Stage has seen before the beat: a freeze, the
// verified and failed versions and where the version was published.
func (b Beat) history(in *delivery.PlanInput, from, to delivery.Revision) {
	if b.Frozen {
		in.Status.FrozenReason = "a record of this Stage does not verify"
	}
	if from.Digest != "" && !b.Accepted {
		in.Status.Verified = []string{from.Digest}
	}
	if b.Failed {
		in.Status.FailedDigests = []string{to.Digest}
	}
	published := []string{ArtifactDigest(b.Service, b.To)} // what pacto publish signed
	if b.Environment == Test {
		in.Status.Published = published
	} else {
		in.Upstream = &delivery.StageStatus{Verified: published, Offered: published}
	}
}

// PlanInput is everything delivery.PlanFor reads for the beat, built from the
// story contracts. It errors for a beat that plans nothing.
func (b Beat) PlanInput(ctx context.Context) (delivery.PlanInput, error) {
	if b.To == "" && b.Type != delivery.TypeUnfreeze {
		return delivery.PlanInput{}, fmt.Errorf("beat %s plans nothing", b.ID)
	}
	if b.Type == delivery.TypeAutonomy {
		return b.autonomyInput()
	}
	from, err := Revision(b.Service, b.From)
	if err != nil {
		return delivery.PlanInput{}, err
	}
	to, err := Revision(b.Service, b.To)
	if err != nil {
		return delivery.PlanInput{}, err
	}
	if b.Unpublished {
		to.Digest = orasCopy(b.Service, b.To)
	}
	in := delivery.PlanInput{
		Spec: delivery.OperationSpec{Type: b.Type, Stage: b.Service, Facet: delivery.FacetPointer,
			Params: delivery.Params{From: from.Digest, To: to.Digest}, Actor: delivery.Actor{User: b.Actor.User}, Reason: b.Reason},
		Stage: stage(b.Service, b.Environment), From: from, To: to, Class: b.Actor.Class(),
		// The story's prod canonicalizes to production; readiness expiry is
		// judged on the story clock.
		ProductionEnvironments: []string{"production"}, Now: Now,
		// The story's Stages have been raised to autonomous, one approved
		// level at a time, so each beat shows what the graph alone decides.
		Status: delivery.StageStatus{Level: delivery.LevelAutonomous, Pointer: from.Digest, Frozen: b.Frozen},
	}
	if b.Actor.Class() == delivery.ClassAgent {
		in.Spec.OnBehalfOf = &delivery.Principal{User: Dana.User} // an agent names the person it acts for
	}
	switch b.Type {
	case "":
		in.Spec.Type = delivery.TypePromote
	case delivery.TypeUnfreeze:
		in.Spec.Facet, in.Spec.Params = delivery.FacetFreeze, delivery.Params{}
	}
	b.history(&in, from, to)

	pactos, known, err := others(b, &in)
	if err != nil {
		return delivery.PlanInput{}, err
	}
	if len(b.Uncontracted) > 0 {
		pactos = append(pactos, observedBy(pacto(b.Environment, from), b.Environment, b.Uncontracted))
	}
	in.Candidates = func(_ context.Context, _ delivery.StageObject, d string) delivery.Revision {
		if r, ok := known[d]; ok {
			return r
		}
		return delivery.Revision{Digest: d, Err: "not a story version"}
	}
	in.Snapshot, err = delivery.Snapshot(ctx, pactos, nil, []delivery.Revision{from, to}, Now, delivery.Members{})
	return in, err
}

// autonomyInput is the plan input of a level change: the Stage runs Version,
// its applyRef is labelled, the recorder writes its records and, for a raise,
// Pacto proposes the level asked for.
func (b Beat) autonomyInput() (delivery.PlanInput, error) {
	run, err := Revision(b.Service, b.Version)
	if err != nil {
		return delivery.PlanInput{}, err
	}
	from, to := delivery.Level(b.From), delivery.Level(b.To)
	in := delivery.PlanInput{
		Spec: delivery.OperationSpec{Type: delivery.TypeAutonomy, Stage: b.Service, Facet: delivery.FacetLevel,
			Params: delivery.Params{From: b.From, To: b.To}, Actor: delivery.Actor{User: b.Actor.User}},
		Stage: stage(b.Service, b.Environment), Class: b.Actor.Class(), ProductionEnvironments: []string{"production"}, Now: Now,
		Status: delivery.StageStatus{Level: from, ObservedRevision: &delivery.ObservedRevision{Digest: run.Digest, Since: Now.Format(time.RFC3339)},
			Conditions: []delivery.Condition{{Type: delivery.ConditionRecordStoreReady, Status: "True"}}},
	}
	if from == delivery.LevelObserve {
		in.Status.Conditions = append(in.Status.Conditions, delivery.Condition{Type: "Ready", Status: "True", Reason: delivery.ReasonObservingGuarded})
	} else {
		in.Status.Pointer, in.Status.Verified = run.Digest, []string{run.Digest}
	}
	if below, _ := from.Below(); to != from && to != below {
		in.From = run
		in.Status.Proposal = &delivery.Proposal{Level: to, Evidence: []string{run.Digest}}
		// The status that earned it: the planner checks the proposal against it.
		for i := range cmp.Or(in.Stage.Autonomy.ProposeAfter, delivery.DefaultProposeAfter) {
			if from == delivery.LevelObserve {
				in.Status.Shadow = append(in.Status.Shadow, delivery.Shadow{Candidate: run.Digest, ObservedAt: Now.Format(time.RFC3339), Verification: delivery.Verified})
				continue
			}
			in.Status.Stream.Concluded = append(in.Status.Stream.Concluded, delivery.Concluded{UID: fmt.Sprint("earned-", i),
				Type: delivery.TypePromote, Outcome: delivery.Succeeded, Verification: delivery.Verified, ClearedBreaking: i == 0})
		}
	}
	return in, nil
}

// others places the beat's other services: the Pacto of each one running in
// the beat's environment, its Stages in in.Stages and, by digest, the versions
// its test Stage verified.
func others(b Beat, in *delivery.PlanInput) ([]delivery.PactoView, map[string]delivery.Revision, error) {
	var pactos []delivery.PactoView
	known := map[string]delivery.Revision{}
	for _, svc := range services(b) {
		test := delivery.StageStatus{}
		for _, v := range b.Verified[svc] {
			r, err := Revision(svc, v)
			if err != nil {
				return nil, nil, err
			}
			known[r.Digest] = r
			test.Verified, test.Offered, test.Pointer = append(test.Verified, r.Digest), append(test.Offered, r.Digest), r.Digest
		}
		here := delivery.StageStatus{}
		if v := b.Running[svc]; v != "" {
			r, err := Revision(svc, v)
			if err != nil {
				return nil, nil, err
			}
			pactos = append(pactos, pacto(b.Environment, r))
			here.Pointer, here.Verified = r.Digest, []string{r.Digest}
		}
		if b.Environment == Test {
			test = here
		}
		in.Stages = append(in.Stages,
			delivery.StageObject{Metadata: delivery.ObjectMeta{Name: svc, Namespace: Test}, Spec: stage(svc, Test), Status: test})
		if b.Environment == Prod {
			in.Stages = append(in.Stages,
				delivery.StageObject{Metadata: delivery.ObjectMeta{Name: svc, Namespace: Prod}, Spec: stage(svc, Prod), Status: here})
		}
	}
	return pactos, known, nil
}

// services are the other services of the beat, sorted.
func services(b Beat) []string {
	var out []string
	for s := range b.Running {
		out = append(out, s)
	}
	for s := range b.Verified {
		out = append(out, s)
	}
	slices.Sort(out)
	return slices.Compact(out)
}
