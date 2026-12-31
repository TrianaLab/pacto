package story

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
)

// The demo run records: about 90 days of the unsigned statistics Pacto writes,
// placed at fixed offsets before a caller's now so a window that ends at now
// always holds the same records. The newest 30 days are the payments story;
// days 31 to 90 repeat a small weekly pattern over synthetic revisions no
// fleet holds.

// StatsStage is a Stage the demo records operations on. Upstream is
// "stage:<namespace>/<name>", "artifact" or "records".
type StatsStage struct {
	Namespace, Name, Environment string
	Upstream                     string
}

// StatsRevision is one version of a service: its contract digest, the
// revision the fleet keys it with, and its deploy artifact digest.
type StatsRevision struct {
	Version, Digest, Artifact string
}

// StatsService is a service the demo records runs for: its revisions oldest
// to newest and its Stages.
type StatsService struct {
	Name      string
	Revisions []StatsRevision
	Stages    []StatsStage
}

// StatsEvent is one run, placed At before now. From and To index the
// service's Revisions (-1 is none), or synthetic history revisions when
// History is set. Kind is a run record kind; an operation event names its
// Stage by namespace (the Stage is named after the service), its Type, its
// Outcome and its Actor.
type StatsEvent struct {
	At                   time.Duration
	Kind, Service, Stage string
	From, To             int
	History              bool
	Classification       string
	Verdict, Reason      string
	Blocking, Compatible int
	Type, Outcome        string
	Verification         string
	Held                 time.Duration
	Actor                Persona
}

// StatsServices is the demo's topology: the story services on test then prod,
// checkout's and pay-agent's prod-eu and prod-us fed by test, audit-log's prod Stage fed by
// new artifacts, notification-worker's prod Stage fed by another cluster's
// records, receipts, whose Stages Pacto created, on test then prod, and
// search-indexer, which climbs test, prod-eu then prod-us while the tab is
// open (the demo's source_delivery_rollout.go), shipping-rates, whose two
// production Stages fed by test move in waves, and carrier-gateway, whose
// production Stage fed by test reads its error budget (the demo's source_delivery_waves.go).
func StatsServices() []StatsService {
	var out []StatsService
	for _, name := range []string{"payments", "checkout", "orders", "fraud", "pay-agent"} {
		s := StatsService{Name: name, Stages: []StatsStage{
			{Namespace: Test, Name: name, Environment: Test, Upstream: "artifact"},
			{Namespace: Prod, Name: name, Environment: Prod, Upstream: "stage:" + Test + "/" + name},
		}}
		versions, err := fs.ReadDir(Files, "contracts/"+name)
		if err != nil {
			panic(err) // ponytail: embedded at build time; TestEveryContractValidates reads the same files
		}
		for _, v := range versions {
			if slices.Contains(promoteRefused[name], v.Name()) {
				continue
			}
			rev, err := Revision(name, v.Name())
			if err != nil {
				panic(err)
			}
			s.Revisions = append(s.Revisions, StatsRevision{Version: v.Name(), Digest: delivery.ContractDigest(rev.ContractRef), Artifact: rev.Digest})
		}
		if name == "checkout" || name == "pay-agent" {
			for _, region := range []string{"prod-eu", "prod-us"} {
				s.Stages = append(s.Stages, StatsStage{Namespace: region, Name: name, Environment: region, Upstream: "stage:" + Test + "/" + name})
			}
		}
		out = append(out, s)
	}
	return append(out,
		StatsService{Name: "audit-log", Stages: []StatsStage{{Namespace: Prod, Name: "audit-log", Environment: Prod, Upstream: "artifact"}}},
		StatsService{Name: "notification-worker", Stages: []StatsStage{{Namespace: Prod, Name: "notification-worker", Environment: Prod, Upstream: "records"}}},
		StatsService{Name: "receipts", Stages: []StatsStage{
			{Namespace: Test, Name: "receipts", Environment: Test, Upstream: "artifact"},
			{Namespace: Prod, Name: "receipts", Environment: Prod, Upstream: "stage:" + Test + "/receipts"},
		}},
		StatsService{Name: "search-indexer", Stages: []StatsStage{
			{Namespace: Test, Name: "search-indexer", Environment: Test, Upstream: "artifact"},
			{Namespace: "prod-eu", Name: "search-indexer", Environment: "prod-eu", Upstream: "stage:" + Test + "/search-indexer"},
			{Namespace: "prod-us", Name: "search-indexer", Environment: "prod-us", Upstream: "stage:prod-eu/search-indexer"},
		}},
		StatsService{Name: "shipping-rates", Stages: []StatsStage{
			{Namespace: Test, Name: "shipping-rates", Environment: Test, Upstream: "artifact"},
			{Namespace: "shipping-eu", Name: "shipping-rates", Environment: Prod, Upstream: "stage:" + Test + "/shipping-rates"},
			{Namespace: "shipping-us", Name: "shipping-rates", Environment: Prod, Upstream: "stage:" + Test + "/shipping-rates"},
		}},
		StatsService{Name: "carrier-gateway", Stages: []StatsStage{
			{Namespace: Test, Name: "carrier-gateway", Environment: Test, Upstream: "artifact"},
			{Namespace: Prod, Name: "carrier-gateway", Environment: Prod, Upstream: "stage:" + Test + "/carrier-gateway"},
		}})
}

// promoteRefused are the published story versions no Stage ever runs: a gate
// refuses every promote of them (payments 2.4.4, B-readiness). The run records
// keep them out of the services' revisions, so the stats never count one as a
// service's newest revision and the revision indexes below do not move.
var promoteRefused = map[string][]string{"payments": {"2.4.4"}}

// historyDigest is the contract digest of synthetic history revision n.
func historyDigest(service string, n int) string {
	return sha("history " + service + " " + strconv.Itoa(n))
}

// HistoryRevision is synthetic history revision n of service: the version, contract digest and artifact the run records
// of the history before the window name.
func HistoryRevision(service string, n int) StatsRevision {
	return StatsRevision{Version: fmt.Sprintf("0.%d.0", n), Digest: historyDigest(service, n),
		Artifact: sha("history manifests " + service + " " + strconv.Itoa(n))}
}

// operationUID is a Kubernetes-shaped UID for an operation.
func operationUID(service, stage string, n int) string {
	sum := sha256.Sum256([]byte("op " + service + " " + stage + " " + strconv.Itoa(n)))
	h := hex.EncodeToString(sum[:16])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func (s StatsService) revision(i int, history bool) (StatsRevision, error) {
	switch {
	case i == -1:
		return StatsRevision{}, nil
	case i < -1 || (!history && i >= len(s.Revisions)):
		return StatsRevision{}, fmt.Errorf("%s has no revision %d", s.Name, i)
	case history:
		return HistoryRevision(s.Name, i), nil
	}
	return s.Revisions[i], nil
}

func (s StatsService) stage(namespace string) (StatsStage, bool) {
	i := slices.IndexFunc(s.Stages, func(st StatsStage) bool { return st.Namespace == namespace && st.Name == s.Name })
	if i < 0 {
		return StatsStage{}, false
	}
	return s.Stages[i], true
}

// Records builds the run record of every event at its offset before now,
// sorted by recordedAt then id. An event naming a service, revision or Stage
// services lacks is an error.
func Records(now time.Time, services []StatsService, events []StatsEvent) ([]runrecord.Record, error) {
	out := make([]runrecord.Record, 0, len(events))
	for _, ev := range events {
		r, err := record(now, services, ev)
		if err != nil {
			return nil, fmt.Errorf("%s %s %v before now: %w", ev.Kind, ev.Service, ev.At, err)
		}
		if _, err := runrecord.Encode(r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b runrecord.Record) int {
		return cmp.Or(a.RecordedAt.Compare(b.RecordedAt), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

func record(now time.Time, services []StatsService, ev StatsEvent) (runrecord.Record, error) {
	if ev.Kind == runrecord.KindFeedback { // names a tool, never a service of the topology
		return feedbackRecord(now, ev), nil
	}
	i := slices.IndexFunc(services, func(s StatsService) bool { return s.Name == ev.Service })
	if i < 0 {
		return runrecord.Record{}, fmt.Errorf("service %s is not in the topology", ev.Service)
	}
	s := services[i]
	from, err := s.revision(ev.From, ev.History)
	if err != nil {
		return runrecord.Record{}, err
	}
	to, err := s.revision(ev.To, ev.History)
	if err != nil {
		return runrecord.Record{}, err
	}
	switch ev.Kind {
	case runrecord.KindDiff, runrecord.KindImpact, runrecord.KindPublish:
		return ciRecord(now, s, ev, from, to), nil
	case runrecord.KindOperation:
		return operationRecord(now, s, ev, from, to)
	}
	return runrecord.Record{}, fmt.Errorf("unknown kind %q", ev.Kind)
}

var impactOutcomes = map[string]string{
	runrecord.VerdictClear: runrecord.OutcomePassed, runrecord.VerdictBlocked: runrecord.OutcomeFailed,
	runrecord.VerdictUnverified: runrecord.OutcomeUnverified,
}

// CIRef is the ref every story CI run checked: the story's repositories
// plan and publish from main.
const CIRef = "refs/heads/main"

// CIRepository is the GitHub repository a story service's CI runs in, as
// GITHUB_REPOSITORY names it; its certificate attests
// https://github.com/<CIRepository>.
func CIRepository(service string) string { return "trianalab/" + service }

// gatedEnvironment is the environment of the step a CI impact gate gates: the
// Stage that reads new artifacts, the first step of the service's path; ""
// when none does (the record then counts under stats.EnvironmentUnknown).
func gatedEnvironment(s StatsService) string {
	for _, st := range s.Stages {
		if st.Upstream == "artifact" {
			return st.Environment
		}
	}
	return ""
}

// ciRecord is a diff, impact or publish record as the CLI writes it with
// --stats-context repository,ref,ciRunUrl: diff and impact name bundle
// digests, publish names versions and the image the bundle deploys, and
// impact and publish name the ref and the CI run they ran on.
func ciRecord(now time.Time, s StatsService, ev StatsEvent, from, to StatsRevision) runrecord.Record {
	at := now.Add(-ev.At).UTC().Truncate(time.Second)
	r := runrecord.Record{Version: runrecord.Version, Kind: ev.Kind, Service: s.Name, OldRevision: from.Digest, NewRevision: to.Digest,
		Classification: ev.Classification, Outcome: runrecord.OutcomePassed, PactoVersion: "dev", RecordedAt: at, Repository: CIRepository(s.Name)}
	if ev.Kind == runrecord.KindImpact || ev.Kind == runrecord.KindPublish {
		r.Ref = CIRef
	}
	switch ev.Kind {
	case runrecord.KindDiff:
		if ev.Classification == "BREAKING" {
			r.Outcome = runrecord.OutcomeFailed
		}
	case runrecord.KindImpact:
		asOf := at.Add(-time.Minute)
		r.Gate, r.Outcome = &runrecord.Gate{Verdict: ev.Verdict, Reason: ev.Reason}, impactOutcomes[ev.Verdict]
		r.Consumers = &runrecord.Consumers{Incompatible: ev.Blocking, Compatible: ev.Compatible, Blocking: ev.Blocking}
		r.Completeness, r.AsOf = "complete", &asOf
		r.Environment = gatedEnvironment(s)
	case runrecord.KindPublish:
		r.OldRevision, r.NewRevision = from.Version, to.Version
		if ev.Verdict == runrecord.VerdictRefused {
			r.Gate, r.Outcome = &runrecord.Gate{Verdict: ev.Verdict, Reason: ev.Reason}, runrecord.OutcomeRefused
		} else {
			r.Outcome, r.BundleDigest, r.DeployDigest = runrecord.OutcomePublished, to.Digest, to.Artifact
			r.Images = []string{storyImage(s.Name, to.Version)}
		}
	}
	if ev.Actor.User != "" { // a run the event names a persona for, such as pay-agent's PACTO_AGENT diff
		r.ActorClass = string(ev.Actor.Class())
	}
	if r.Ref != "" {
		r.CIRunURL = ciRunURL(r)
	}
	r.ID = runrecord.ID(r.Kind, r.Service, r.OldRevision, r.NewRevision)
	return r
}

// ciRunURL is the GitHub Actions run of the record r: its run id is over
// what ran, never over when, so the records shift with the story's clock.
func ciRunURL(r runrecord.Record) string {
	d := sha256.Sum256([]byte(r.Kind + r.Service + r.OldRevision + r.NewRevision))
	return "https://github.com/" + CIRepository(r.Service) + "/actions/runs/" + strconv.FormatUint(uint64(d[0])<<24|uint64(d[1])<<16|uint64(d[2])<<8|uint64(d[3]), 10)
}

// storyImage is the image a story service's version deploys, by digest.
func storyImage(service, version string) string {
	d := sha256.Sum256([]byte("image:" + service + "@" + version))
	return "ghcr.io/" + CIRepository(service) + "@sha256:" + hex.EncodeToString(d[:])
}

var verifyResults = map[string]delivery.Result{
	string(delivery.Verified): delivery.Pass, string(delivery.Unverified): delivery.Fail, string(delivery.AcceptedUnknown): delivery.Unknown,
}

// operationRecord builds the record of a concluded operation with the
// promoter's own builder. It took six minutes plus the time it was held.
func operationRecord(now time.Time, s StatsService, ev StatsEvent, from, to StatsRevision) (runrecord.Record, error) {
	st, ok := s.stage(ev.Stage)
	if !ok {
		return runrecord.Record{}, fmt.Errorf("%s has no Stage in %s", s.Name, ev.Stage)
	}
	typ, ok := delivery.TypeByID(ev.Type)
	if !ok {
		return runrecord.Record{}, fmt.Errorf("unknown operation type %q", ev.Type)
	}
	finished := now.Add(-ev.At).UTC()
	admitted := finished.Add(-6*time.Minute - ev.Held)
	times := delivery.Times{Admitted: admitted.Format(time.RFC3339), Finished: finished.Format(time.RFC3339)}
	if ev.Held > 0 {
		times.Held, times.Applied = admitted.Add(time.Minute).Format(time.RFC3339), admitted.Add(time.Minute+ev.Held).Format(time.RFC3339)
	}
	var verdicts []delivery.Verdict
	if to.Digest != "" {
		verdicts = append(verdicts, delivery.Verdict{Gate: delivery.GateImpact, Phase: "pre", Result: delivery.Pass,
			Citation: map[string]string{"contract": "oci://" + Domain + "/" + s.Name + "@" + to.Digest}})
		if res, ok := verifyResults[ev.Verification]; ok {
			verdicts = append(verdicts, delivery.Verdict{Gate: delivery.GateContract, Phase: "verify", Result: res})
		}
	}
	r, ok := runrecord.FromOperation(runrecord.OperationInput{
		UID: operationUID(s.Name, st.Namespace+"/"+st.Name, int(ev.At/time.Minute)), Namespace: st.Namespace,
		Spec: delivery.OperationSpec{Type: ev.Type, Stage: st.Name, Facet: typ.Facet, Params: delivery.Params{From: from.Artifact, To: to.Artifact}},
		Status: delivery.OperationStatus{Outcome: delivery.Outcome(ev.Outcome), Verification: delivery.Verification(ev.Verification),
			Reason: ev.Reason, ActorClass: ev.Actor.Class(), Verdicts: verdicts, Times: times,
			Policy: &delivery.StageSpec{Service: delivery.ServiceRef{Name: s.Name}, Environment: st.Environment}},
		ClusterID: "demo", PactoVersion: "dev", RecordedAt: finished,
	})
	if !ok {
		return runrecord.Record{}, fmt.Errorf("the operation on %s/%s builds no record", st.Namespace, st.Name)
	}
	return r, nil
}

// RunRecords is the browser demo's records: the story, then the history.
func RunRecords(now time.Time, services []StatsService) ([]runrecord.Record, error) {
	return Records(now, services, append(storyEvents(), historyEvents()...))
}

// HistoryRecords is only the history older than the story, over synthetic
// revisions, for a demo that records the story's runs for real.
func HistoryRecords(now time.Time, services []StatsService) ([]runrecord.Record, error) {
	return Records(now, services, historyEvents())
}

// coverageGrowth is each weekly coverage point's share of the newest
// snapshot's known counters, in percent, oldest first: the fleet grew into
// what it knows today.
var coverageGrowth = [13]int{40, 45, 50, 55, 60, 65, 70, 75, 80, 85, 90, 95, 100}

// CoverageRecords is the browser demo's coverage trend: one record a week for
// 13 weeks, oldest first, the newest newest unchanged. Every older point
// scales newest's known counters down along coverageGrowth, keeps the
// knowledge tally adding up and is partial; a nil tally stays nil (unknown).
// A newest snapshot outside the last week (zero, stale or after now) is
// stamped now, so the newest point stays the newest by snapshot time, keeps
// its own id and never follows its recordedAt.
func CoverageRecords(now time.Time, newest runrecord.Coverage) []runrecord.Record {
	out := make([]runrecord.Record, 0, len(coverageGrowth))
	last := len(coverageGrowth) - 1
	for i, pct := range coverageGrowth[:last] {
		at := now.Add(-time.Duration(last-i) * 7 * day).UTC().Truncate(time.Second)
		out = append(out, runrecord.CoverageRecord(scaleCoverage(newest, pct, at), "dev", at))
	}
	now = now.UTC().Truncate(time.Second)
	if a := newest.SnapshotAsOf; !a.After(now.Add(-7*day)) || a.After(now) {
		newest.SnapshotAsOf = now
	}
	return append(out, runrecord.CoverageRecord(newest, "dev", now))
}

// scaleCoverage is c's known counters at pct percent, snapshotted at at.
// Unknown takes what the scaled counters leave of the tally's services, so
// Described + WithGaps + Unknown == Services, and NotDeployed never exceeds
// the services it is a part of.
func scaleCoverage(c runrecord.Coverage, pct int, at time.Time) runrecord.Coverage {
	scale := func(n int) int { return n * pct / 100 }
	out := runrecord.Coverage{
		Services: scale(c.Services), Uncontracted: c.Uncontracted,
		Links: runrecord.CoverageLinks{Exact: scale(c.Links.Exact), Inferred: scale(c.Links.Inferred),
			Ambiguous: scale(c.Links.Ambiguous), Unresolved: scale(c.Links.Unresolved)},
		SnapshotAsOf: at, Completeness: "partial",
	}
	if k := c.Knowledge; k != nil {
		s := runrecord.CoverageKnowledge{Services: scale(k.Services), Described: scale(k.Described), WithGaps: scale(k.WithGaps)}
		s.Unknown = s.Services - s.Described - s.WithGaps
		s.NotDeployed = min(scale(k.NotDeployed), s.Described+s.WithGaps)
		out.Knowledge = &s
	}
	return out
}

const day = 24 * time.Hour

func ago(days, hours int) time.Duration {
	return time.Duration(days)*day + time.Duration(hours)*time.Hour
}

// feedbackRecord is a pacto_feedback report as pacto mcp --feedback-registry
// publishes it: the message as its length and digest only.
func feedbackRecord(now time.Time, ev StatsEvent) runrecord.Record {
	r := runrecord.Record{Version: runrecord.Version, Kind: runrecord.KindFeedback, Service: ev.Service, Outcome: ev.Outcome, Reason: ev.Reason,
		ActorClass: string(PayAgent.Class()), MessageBytes: 41, MessageDigest: "hmac-sha256:" + strings.Repeat("5e", 32),
		PactoVersion: "dev", RecordedAt: now.Add(-ev.At).UTC().Truncate(time.Second)}
	r.ID = runrecord.ExpectedID(r)
	return r
}

// byAgent is ev run by pay-agent, an agent.
func byAgent(ev StatsEvent) StatsEvent {
	ev.Actor = PayAgent
	return ev
}

func diffRun(at time.Duration, service string, from, to int, classification string) StatsEvent {
	return StatsEvent{At: at, Kind: runrecord.KindDiff, Service: service, From: from, To: to, Classification: classification}
}

func impactRun(at time.Duration, service string, from, to int, classification, verdict, reason string, blocking, compatible int) StatsEvent {
	return StatsEvent{At: at, Kind: runrecord.KindImpact, Service: service, From: from, To: to, Classification: classification,
		Verdict: verdict, Reason: reason, Blocking: blocking, Compatible: compatible}
}

func clearImpact(at time.Duration, service string, from, to, compatible int) StatsEvent {
	return impactRun(at, service, from, to, "NON_BREAKING", runrecord.VerdictClear, "NOT_BREAKING", 0, compatible)
}

func blockedImpact(at time.Duration, service string, from, to, blocking, compatible int) StatsEvent {
	return impactRun(at, service, from, to, "BREAKING", runrecord.VerdictBlocked, "CONSUMERS_INCOMPATIBLE", blocking, compatible)
}

func publishRun(at time.Duration, service string, from, to int) StatsEvent {
	return StatsEvent{At: at, Kind: runrecord.KindPublish, Service: service, From: from, To: to, Classification: "NON_BREAKING"}
}

func operation(at time.Duration, typ, service, stage string, from, to int, outcome delivery.Outcome, v delivery.Verification, actor Persona) StatsEvent {
	return StatsEvent{At: at, Kind: runrecord.KindOperation, Type: typ, Service: service, Stage: stage, From: from, To: to,
		Outcome: string(outcome), Verification: string(v), Actor: actor}
}

func promote(at time.Duration, service, stage string, from, to int) StatsEvent {
	return operation(at, delivery.TypePromote, service, stage, from, to, delivery.Succeeded, delivery.Verified, Promoter)
}

func failedPromote(at time.Duration, service, stage string, from, to int, actor Persona) StatsEvent {
	e := operation(at, delivery.TypePromote, service, stage, from, to, delivery.Failed, delivery.Unverified, actor)
	e.Reason = "VerifyFailed"
	return e
}

func rollback(at time.Duration, service, stage string, from, to int) StatsEvent {
	return operation(at, delivery.TypeRollback, service, stage, from, to, delivery.Succeeded, delivery.Verified, Promoter)
}

// versioned is e moving its service to the history revision it names (HistoryRevision) for a service the story keeps
// no contracts of: a promote a person approved always names the version it moved to, so its approval does too.
func versioned(e StatsEvent) StatsEvent {
	e.History = true
	return e
}

func held(e StatsEvent, d time.Duration, by Persona) StatsEvent {
	e.Held, e.Actor = d, by
	return e
}

// storyEvents are the newest 30 days: the payments story. Revision indexes
// are the story versions in order (payments 2.3.0, 2.4.0, 2.4.1, 2.4.2, 2.4.3,
// 3.0.0; 2.4.4 is in promoteRefused). orders' promotes have no publish record, so their lead time is
// unknown; prod-us promotes once, so its other weeks have no rate; pay-agent's
// gate is unverified; test's newest week holds a rollback and no succeeded
// promote, so its rollback rate has nothing to count; and the oldest two days
// hold no record at all.
func storyEvents() []StatsEvent {
	refused := StatsEvent{At: ago(15, 10), Kind: runrecord.KindPublish, Service: "payments", From: 3, To: 4,
		Classification: "BREAKING", Verdict: runrecord.VerdictRefused, Reason: "version"}
	rejected := operation(ago(21, 10), delivery.TypePromote, "pay-agent", Prod, -1, 0, delivery.Rejected, "", Promoter)
	rejected.Reason = "NotOffered"
	return []StatsEvent{
		// orders 1.4.0 runs in test and prod; it was published before records were kept.
		promote(ago(25, 10), "orders", Test, -1, 0),
		promote(ago(25, 8), "orders", Prod, -1, 0),
		// payments 2.4.0 is safe, ships to test, fails verification in prod and is rolled back.
		diffRun(ago(27, 6), "payments", 0, 1, "NON_BREAKING"),
		diffRun(ago(27, 5), "payments", 0, 1, "NON_BREAKING"),
		clearImpact(ago(27, 5), "payments", 0, 1, 2),
		publishRun(ago(27, 4), "payments", 0, 1),
		promote(ago(27, 2), "payments", Test, 0, 1),
		failedPromote(ago(26, 20), "payments", Prod, 0, 1, Promoter),
		rollback(ago(26, 19), "payments", Prod, 1, 0),
		// payments 2.4.1 fails in test and never reaches prod.
		diffRun(ago(24, 8), "payments", 1, 2, "NON_BREAKING"),
		publishRun(ago(24, 7), "payments", 1, 2),
		failedPromote(ago(24, 5), "payments", Test, 1, 2, Promoter),
		// pay-agent 1.0.0 ships to test once alice accepts the unknown its model leaves; prod is never offered it.
		publishRun(ago(22, 10), "pay-agent", -1, 0),
		held(operation(ago(22, 6), delivery.TypePromote, "pay-agent", Test, -1, 0, delivery.Succeeded, delivery.AcceptedUnknown, Promoter), 2*time.Hour, Alice),
		rejected,
		// payments 2.4.2 ships to test and prod.
		diffRun(ago(20, 9), "payments", 2, 3, "NON_BREAKING"),
		clearImpact(ago(20, 9), "payments", 2, 3, 2),
		publishRun(ago(20, 8), "payments", 2, 3),
		promote(ago(20, 6), "payments", Test, 1, 3),
		promote(ago(19, 22), "payments", Prod, 0, 3),
		// checkout 1.9.0 ships to test.
		diffRun(ago(18, 10), "checkout", 0, 1, "NON_BREAKING"),
		clearImpact(ago(18, 10), "checkout", 0, 1, 0),
		publishRun(ago(18, 9), "checkout", 0, 1),
		promote(ago(18, 7), "checkout", Test, 0, 1),
		// payments 2.4.3 is refused: it is not the version its change needs.
		refused,
		// payments 3.0.0 is BREAKING: checkout 1.8, still in prod, and orders block it, run after run.
		// pay-agent runs the first diff with PACTO_AGENT set, so its record says an agent ran it.
		byAgent(diffRun(ago(12, 9), "payments", 3, 5, "BREAKING")),
		// pay-agent reports the cursor refusal that confused it with pacto_feedback.
		{At: ago(12, 6), Kind: runrecord.KindFeedback, Service: "pacto_fleet_entities", Outcome: "confusing", Reason: "CursorExpired"},
		diffRun(ago(12, 7), "payments", 3, 5, "BREAKING"),
		diffRun(ago(11, 10), "payments", 3, 5, "BREAKING"),
		blockedImpact(ago(12, 8), "payments", 3, 5, 2, 0),
		blockedImpact(ago(11, 10), "payments", 3, 5, 2, 0),
		// checkout 1.9.0 waits three hours for dana in prod, then ships to both regions.
		held(promote(ago(11, 3), "checkout", Prod, 0, 1), 3*time.Hour, Dana),
		promote(ago(10, 21), "checkout", "prod-eu", -1, 1),
		promote(ago(10, 20), "checkout", "prod-us", -1, 1),
		// checkout 1.9 accepts payments ^2 || ^3, so only orders blocks 3.0.0 now.
		diffRun(ago(10, 9), "payments", 0, 5, "BREAKING"),
		blockedImpact(ago(10, 9), "payments", 0, 5, 1, 1),
		// audit-log's Stage is frozen while its candidates verify no publisher.
		operation(ago(9, 10), delivery.TypeFreeze, "audit-log", Prod, -1, -1, delivery.Succeeded, "", Alice),
		// receipts' Stages, which Pacto created, hold every promote for a person
		// until its service-wide raise: alice approves one in test, then in prod.
		held(versioned(promote(ago(9, 8), "receipts", Test, -1, 0)), 20*time.Minute, Alice),
		held(versioned(promote(ago(9, 6), "receipts", Prod, -1, 0)), 20*time.Minute, Alice),
		// search-indexer climbs its regions with no person on any step.
		promote(ago(9, 5), "search-indexer", Test, -1, -1),
		promote(ago(9, 4), "search-indexer", "prod-eu", -1, -1),
		promote(ago(9, 3), "search-indexer", "prod-us", -1, -1),
		// shipping-rates verifies in test, then moves through its two production Stages in waves, and
		// carrier-gateway's production Stage, which reads its error budget, asks alice once.
		promote(ago(9, 2)+30*time.Minute, "shipping-rates", Test, -1, -1),
		promote(ago(9, 2), "shipping-rates", "shipping-eu", -1, -1),
		promote(ago(9, 1), "shipping-rates", "shipping-us", -1, -1),
		promote(ago(8, 21), "carrier-gateway", Test, -1, -1),
		held(versioned(promote(ago(8, 20), "carrier-gateway", Prod, -1, 0)), 30*time.Minute, Alice),
		// fraud publishes for the first time.
		publishRun(ago(8, 10), "fraud", -1, 0),
		promote(ago(8, 8), "fraud", Test, -1, 0),
		promote(ago(7, 9), "fraud", Prod, -1, 0),
		// pay-agent 1.1.0 swaps its model, fails its evals in test and is rolled back. A model
		// swap may break its consumers, and none of them can be checked, so its gate is unverified
		// and its promote waits for alice to accept the unknown.
		diffRun(ago(6, 10), "pay-agent", 0, 1, "POTENTIAL_BREAKING"),
		impactRun(ago(6, 10), "pay-agent", 0, 1, "POTENTIAL_BREAKING", runrecord.VerdictUnverified, "CONSUMERS_UNCHECKED", 0, 0),
		StatsEvent{At: ago(6, 9), Kind: runrecord.KindPublish, Service: "pay-agent", From: 0, To: 1, Classification: "POTENTIAL_BREAKING"},
		held(failedPromote(ago(6, 7), "pay-agent", Test, 0, 1, PayAgent), time.Hour, Alice),
		rollback(ago(6, 6), "pay-agent", Test, 1, 0),
		// alice sets pay-agent's new region Stages to advise, so every promote there waits for team payments.
		operation(ago(5, 12), delivery.TypeAutonomy, "pay-agent", "prod-eu", -1, -1, delivery.Succeeded, "", Alice),
		operation(ago(5, 11), delivery.TypeAutonomy, "pay-agent", "prod-us", -1, -1, delivery.Succeeded, "", Alice),
		// notification-worker accepts a record from another cluster.
		operation(ago(5, 10), delivery.TypeAcknowledge, "notification-worker", Prod, -1, -1, delivery.Succeeded, "", Alice),
	}
}

// historyEvents are days 31 to 90: eight weeks of the same pattern, oldest
// first, so every version, publish baseline and promote chains forward in
// time from where the older weeks left it. They use only Stages the
// Kubernetes demo also has (payments, checkout and pay-agent test and prod,
// orders prod), so HistoryRecords runs over its topology too.
func historyEvents() []StatsEvent {
	h := historyChain{published: map[string]int{}, next: map[string]int{}, running: map[string]int{}}
	var out []StatsEvent
	for w := 7; w >= 0; w-- {
		for _, e := range h.week(w) {
			e.History = true
			out = append(out, e)
		}
	}
	return out
}

// historyChain is where the older history weeks left each service: its newest
// published synthetic revision, the next unused one, and the revision each
// "service/stage" runs. Every service starts at revision 0, published and
// running before records were kept.
type historyChain struct {
	published, next, running map[string]int
}

// candidate is service's next change: from its newest published revision to
// a new one.
func (h historyChain) candidate(service string) (from, to int) {
	h.next[service] = max(h.next[service], 1)
	to = h.next[service]
	h.next[service]++
	return h.published[service], to
}

func (h historyChain) publish(at time.Duration, service string, from, to int) StatsEvent {
	h.published[service] = to
	return publishRun(at, service, from, to)
}

func (h historyChain) promote(at time.Duration, service, stage string, to int) StatsEvent {
	from := h.running[service+"/"+stage]
	h.running[service+"/"+stage] = to
	return promote(at, service, stage, from, to)
}

// week is week w of the history, w = 0 the newest. Every third week payments'
// change is BREAKING and blocked by one of its two consumers, so nothing of it
// ships; in week 5 its promote fails in prod and is rolled back.
func (h historyChain) week(w int) []StatsEvent {
	start := ago(31+7*w+5, 0)
	at := func(days, hours int) time.Duration { return start - ago(days, hours) }
	from, to := h.candidate("payments")
	out := []StatsEvent{diffRun(at(0, 9), "payments", from, to, "NON_BREAKING"), diffRun(at(0, 11), "payments", from, to, "NON_BREAKING")}
	switch {
	case w%3 == 1:
		out[0].Classification, out[1].Classification = "BREAKING", "BREAKING"
		out = append(out, blockedImpact(at(0, 11), "payments", from, to, 1, 1))
	case w == 5:
		prod := h.running["payments/"+Prod]
		out = append(out, clearImpact(at(0, 11), "payments", from, to, 2), h.publish(at(0, 13), "payments", from, to), h.promote(at(0, 15), "payments", Test, to),
			failedPromote(at(1, 10), "payments", Prod, prod, to, Promoter), rollback(at(1, 12), "payments", Prod, to, prod))
	default:
		out = append(out, clearImpact(at(0, 11), "payments", from, to, 2), h.publish(at(0, 13), "payments", from, to), h.promote(at(0, 15), "payments", Test, to))
		prod := h.promote(at(1, 10), "payments", Prod, to)
		if w%2 == 0 {
			prod = held(prod, 30*time.Minute, Alice)
		}
		out = append(out, prod)
	}
	from, to = h.candidate("checkout")
	out = append(out, diffRun(at(2, 9), "checkout", from, to, "NON_BREAKING"), diffRun(at(2, 10), "checkout", from, to, "NON_BREAKING"),
		clearImpact(at(2, 10), "checkout", from, to, 0), h.publish(at(2, 11), "checkout", from, to),
		h.promote(at(2, 13), "checkout", Test, to), h.promote(at(3, 9), "checkout", Prod, to))
	if w%2 == 0 {
		from, to = h.candidate("orders")
		out = append(out, diffRun(at(3, 10), "orders", from, to, "NON_BREAKING"), h.publish(at(3, 11), "orders", from, to), h.promote(at(3, 14), "orders", Prod, to))
	}
	if w%3 == 0 {
		from, to = h.candidate("pay-agent")
		out = append(out, diffRun(at(4, 9), "pay-agent", from, to, "NON_BREAKING"), h.publish(at(4, 10), "pay-agent", from, to),
			h.promote(at(4, 12), "pay-agent", Test, to), h.promote(at(4, 16), "pay-agent", Prod, to))
	}
	return out
}
