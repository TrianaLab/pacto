package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
)

// runReg is the registry domain the running fixtures publish under.
const runReg = "reg.example/acme"

// payBundle is payments at version; a 1.x revision has an interface the
// local folders run() writes have not, so judging a running 1.x is BREAKING.
func payBundle(version string) *contract.Bundle {
	c := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "payments", Version: version}}
	if !strings.HasPrefix(version, "1.") {
		return &contract.Bundle{Contract: c, FS: fstest.MapFS{}}
	}
	c.Interfaces = []contract.Interface{{Name: "api", Type: "openapi", Ref: "openapi.yaml"}}
	return &contract.Bundle{Contract: c, FS: fstest.MapFS{"openapi.yaml": {Data: []byte("openapi: 3.0.0\ninfo: {title: p, version: \"1\"}\npaths: {}\n")}}}
}

// payRev is a published payments revision at version with digest.
func payRev(version, digest string) fleet.RawRevision {
	return fleet.RawRevision{Bundle: payBundle(version), Domain: runReg, ResolvedRef: runReg + "/payments:" + version, Digest: digest}
}

// payTarget runs the payments revision with digest on name.
func payTarget(name, digest string) fleet.RawTarget {
	return fleet.RawTarget{Scope: "prod", Kind: "deployment", Name: name, Service: "payments", Domain: runReg, Digest: digest, Compliance: fleet.StatusCompliant, EvidenceAt: freshNow()}
}

// ledgerRevs is ledger depending on payments with rng, running on a target.
func ledgerRevs(rng string) ([]fleet.RawRevision, []fleet.RawTarget) {
	c := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "ledger", Version: "1.0.0"},
		Dependencies: []contract.Dependency{{Name: "payments", Ref: "oci://" + runReg + "/payments", Required: true, Compatibility: rng}}}
	return []fleet.RawRevision{{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: runReg, Digest: "sha256:l1"}},
		[]fleet.RawTarget{{Scope: "prod", Kind: "deployment", Name: "ledger", Service: "ledger", Domain: runReg, Digest: "sha256:l1", Compliance: fleet.StatusCompliant, EvidenceAt: freshNow()}}
}

// refVersion is the tag of a pulled ref, any digest dropped.
func refVersion(ref string) string {
	ref, _ = contract.SplitOCIDigest(ref)
	return ref[strings.LastIndex(ref, ":")+1:]
}

// runEnv is a --running fixture: the fleet sources and the store pulls.
type runEnv struct {
	col    fleet.Collection
	extra  []fleet.Source
	pulled []string
	fail   bool
}

// withLedger adds ledger depending on payments with rng.
func (e *runEnv) withLedger(rng string) *runEnv {
	revs, targets := ledgerRevs(rng)
	e.col.Revisions = append(e.col.Revisions, revs...)
	e.col.Targets = append(e.col.Targets, targets...)
	return e
}

// run judges payments at version (a local folder) with --running.
func (e *runEnv) run(t *testing.T, version string, mutate ...func(*ImpactOptions)) (*impact.Result, error) {
	t.Helper()
	dir := t.TempDir()
	writeImpactService(t, dir, "payments", version)
	store := &mockBundleStore{PullFn: func(_ context.Context, ref string) (*contract.Bundle, error) {
		e.pulled = append(e.pulled, ref)
		if e.fail {
			return nil, errors.New("401 unauthorized for token s3cr3t")
		}
		return payBundle(refVersion(ref)), nil
	}}
	col := e.col
	opts := ImpactOptions{NewPath: dir, RunningRegistries: []string{"reg.example"},
		Fleet: FleetOptions{Index: IndexNone, extraSources: append([]fleet.Source{fleet.NewMemorySource("mem", "memory", &col)}, e.extra...)}}
	for _, m := range mutate {
		m(&opts)
	}
	return NewService(store, nil).ImpactRunning(context.Background(), opts, nil)
}

func mustRun(t *testing.T, e *runEnv, version string, mutate ...func(*ImpactOptions)) *impact.Result {
	t.Helper()
	res, err := e.run(t, version, mutate...)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func onePayments() *runEnv {
	return &runEnv{col: fleet.Collection{Revisions: []fleet.RawRevision{payRev("1.0.0", "sha256:p1")}, Targets: []fleet.RawTarget{payTarget("pay", "sha256:p1")}}}
}

func TestImpactRunningJudgesRunningRevision(t *testing.T) {
	t.Parallel()
	res := mustRun(t, onePayments().withLedger("^1"), "2.0.0")
	if res.Gate != impact.GateBlocked || res.Running == nil || res.Running.Judged != "oci://"+runReg+"/payments:1.0.0@sha256:p1" || res.OldVersion != "1.0.0" || res.Running.FirstVersion {
		t.Fatalf("gate %s %q running %+v old %s", res.Gate, res.GateReason, res.Running, res.OldVersion)
	}
}

func TestImpactRunningWorstGateWins(t *testing.T) {
	t.Parallel()
	e := onePayments().withLedger("^1")
	e.col.Revisions = append(e.col.Revisions, payRev("2.0.0", "sha256:p2"))
	e.col.Targets = append(e.col.Targets, payTarget("pay-canary", "sha256:p2"))
	res := mustRun(t, e, "2.0.0")
	if res.Gate != impact.GateBlocked || res.Running.Judged != "oci://"+runReg+"/payments:1.0.0@sha256:p1" || len(res.Running.Refs) != 2 {
		t.Fatalf("gate %s running %+v", res.Gate, res.Running)
	}
}

func TestImpactRunningNoTargetIsFirstVersion(t *testing.T) {
	t.Parallel()
	e := &runEnv{col: fleet.Collection{Revisions: []fleet.RawRevision{payRev("1.0.0", "sha256:p1")}}}
	res := mustRun(t, e.withLedger("^2"), "2.0.0")
	if res.Gate != impact.GateClear || res.Running.Refs == nil || len(res.Running.Refs) != 0 || !res.Running.FirstVersion || res.Running.Judged != "" {
		t.Fatalf("gate %s %q running %+v", res.Gate, res.GateReason, res.Running)
	}
}

// unread runs e and checks the answer is unverified and names want.
func unread(t *testing.T, e *runEnv, want string) *impact.Result {
	t.Helper()
	res := mustRun(t, e, "1.1.0")
	if res.Gate != impact.GateUnverified || res.GateCode() != impact.GateCodeRunningUnread ||
		!slices.ContainsFunc(res.Running.Unread, func(s string) bool { return strings.Contains(s, want) }) {
		t.Fatalf("gate %s %s %q running %+v", res.Gate, res.GateCode(), res.GateReason, res.Running)
	}
	return res
}

func TestImpactRunningInlineContractIsUnread(t *testing.T) {
	t.Parallel()
	e := onePayments()
	e.col.Revisions[0].ResolvedRef = ""
	unread(t, e, "runs a revision with no registry ref")
}

func TestImpactRunningUnlinkedTargetIsUnread(t *testing.T) {
	t.Parallel()
	e := onePayments()
	e.col.Targets[0].Digest = "sha256:other"
	unread(t, e, "runs a revision Pacto could not link")
	// A link to a revision the snapshot does not hold reads the same.
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("mem", "memory", &onePayments().col))
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range snap.Targets {
		tr.ContractRevision = "missing"
	}
	if _, _, lines := runningRefs(snap, fleet.NewServiceKeyDomain(runReg, "payments"), "payments", "", func(string) bool { return true }); len(lines) != 1 ||
		!strings.Contains(lines[0], "could not link") {
		t.Fatalf("unread %v", lines)
	}
}

// A live cluster read runs a digest-pinned revision the registry no longer
// lists by tag: the target's own pinned ref is judged rather than left unread.
func TestImpactRunningJudgesTargetPinnedRefWithoutRevision(t *testing.T) {
	t.Parallel()
	e := &runEnv{col: fleet.Collection{Targets: []fleet.RawTarget{payTarget("pay", "sha256:p1")}}}
	e.col.Targets[0].ResolvedRef = runReg + "/payments:1.0.0@sha256:p1"
	res := mustRun(t, e.withLedger("^1"), "2.0.0")
	if res.Gate != impact.GateBlocked || res.Running.Judged != "oci://"+runReg+"/payments:1.0.0@sha256:p1" || len(res.Running.Unread) != 0 {
		t.Fatalf("gate %s %q running %+v", res.Gate, res.GateReason, res.Running)
	}
	// A pinned ref whose digest contradicts the target's proves nothing.
	e = &runEnv{col: fleet.Collection{Targets: []fleet.RawTarget{payTarget("pay", "sha256:p1")}}}
	e.col.Targets[0].ResolvedRef = runReg + "/payments:1.0.0@sha256:other"
	unread(t, e, "could not link")
}

func TestImpactRunningInferredLinkNeverClears(t *testing.T) {
	t.Parallel()
	e := onePayments()
	// The target names the tag only: a mutable correlation, never proof.
	e.col.Targets[0].Digest, e.col.Targets[0].ResolvedRef = "", runReg+"/payments:1.0.0"
	res := unread(t, e, "by tag, not digest")
	if res.Running.Judged == "" {
		t.Fatalf("a tag link is still judged: %+v", res.Running)
	}
	if res := mustRun(t, e.withLedger("^1"), "2.0.0"); res.Gate != impact.GateBlocked {
		t.Fatalf("incompatible: %s", res.Gate)
	}
}

func TestImpactRunningOnlyUnreadStillBlocksIncompatible(t *testing.T) {
	t.Parallel()
	e := onePayments().withLedger("^1")
	e.col.Revisions[0].ResolvedRef = ""
	res := mustRun(t, e, "2.0.0")
	if res.Gate != impact.GateBlocked || !res.Running.FirstVersion {
		t.Fatalf("gate %s running %+v", res.Gate, res.Running)
	}
}

// inferredPayments is a workload source that runs payments with no contract.
func inferredPayments() fleet.Source {
	return fleet.NewMemorySource("k"+workloadsSuffix, fleet.SourceKindKubernetesWorkloads, &fleet.Collection{
		InferredServices: []fleet.RawInferredService{{Namespace: "pay", Kind: "Deployment", Name: "payments"}}})
}

func TestImpactRunningInferredWorkloadIsUnread(t *testing.T) {
	t.Parallel()
	e := onePayments()
	e.extra = []fleet.Source{inferredPayments()}
	unread(t, e, "pay/payments runs an undeclared revision of payments")
}

func TestFirstVersionNotSetWhenInferredRuns(t *testing.T) {
	t.Parallel()
	e := &runEnv{col: fleet.Collection{Revisions: []fleet.RawRevision{payRev("1.0.0", "sha256:p1")}}, extra: []fleet.Source{inferredPayments()}}
	res := mustRun(t, e, "2.0.0")
	if res.Gate != impact.GateUnverified || res.GateCode() != impact.GateCodeRunningUnread {
		t.Fatalf("gate %s %s %q", res.Gate, res.GateCode(), res.GateReason)
	}
}

func TestImpactRunningPullFailureIsUnread(t *testing.T) {
	t.Parallel()
	e := onePayments()
	e.fail = true
	res := unread(t, e, "payments:1.0.0@sha256:p1: could not be pulled")
	if strings.Contains(strings.Join(res.Running.Unread, " ")+res.GateReason, "s3cr3t") {
		t.Fatalf("error text leaked: %+v", res.Running)
	}
}

func TestImpactRunningForeignHostIsUnread(t *testing.T) {
	t.Parallel()
	e := onePayments()
	e.col.Revisions[0].ResolvedRef = "evil.example/acme/payments:1.0.0"
	unread(t, e, "oci://evil.example/acme/payments:1.0.0@sha256:p1: registry not allowed")
	if len(e.pulled) != 0 {
		t.Fatalf("pulled %v", e.pulled)
	}
}

func TestImpactRunningBound(t *testing.T) {
	t.Parallel()
	e := &runEnv{}
	for i := range MaxRunningRevisions + 1 {
		v, d := "1.0."+strconv.Itoa(i), "sha256:p"+strconv.Itoa(i)
		e.col.Revisions = append(e.col.Revisions, payRev(v, d))
		e.col.Targets = append(e.col.Targets, payTarget("pay"+strconv.Itoa(i), d))
	}
	res := unread(t, e, "1 more running revisions were not judged")
	if len(res.Running.Refs) != MaxRunningRevisions || len(e.pulled) != MaxRunningRevisions {
		t.Fatalf("refs %d pulled %d", len(res.Running.Refs), len(e.pulled))
	}
}

// TestRunningExcludedNewTakesNoBoundSlot: the new revision is left out
// before the MaxRunningRevisions cut, so it never takes a baseline's slot.
func TestRunningExcludedNewTakesNoBoundSlot(t *testing.T) {
	t.Parallel()
	e := &runEnv{}
	for i := range MaxRunningRevisions + 1 {
		v, d := "1.0."+strconv.Itoa(i), "sha256:p"+strconv.Itoa(i)
		e.col.Revisions = append(e.col.Revisions, payRev(v, d))
		e.col.Targets = append(e.col.Targets, payTarget("pay"+strconv.Itoa(i), d))
	}
	res := mustRun(t, e, "1.0.0", ociNew("oci://"+runReg+"/payments:1.0.0@sha256:p0"))
	r := res.Running
	if len(r.Refs) != MaxRunningRevisions || len(r.Excluded) != 1 || len(r.Unread) != 0 {
		t.Fatalf("running %+v", r)
	}
}

func TestImpactRunningDomainFromRunningRef(t *testing.T) {
	t.Parallel()
	res := mustRun(t, onePayments().withLedger("^1"), "1.1.0")
	if res.Classification != "BREAKING" || res.Gate != impact.GateUnverified || len(res.Consumers) != 1 || res.Consumers[0].Service != "ledger" {
		t.Fatalf("gate %s %q consumers %+v", res.Gate, res.GateReason, res.Consumers)
	}
}

func TestImpactRunningFirstVersionLocalPathFindsRegistryConsumers(t *testing.T) {
	t.Parallel()
	e := &runEnv{col: fleet.Collection{Revisions: []fleet.RawRevision{payRev("1.0.0", "sha256:p1")}}}
	res := mustRun(t, e.withLedger("^1"), "2.0.0")
	if res.Gate != impact.GateBlocked || !strings.Contains(res.GateReason, "ledger") || !res.Running.FirstVersion {
		t.Fatalf("gate %s %q", res.Gate, res.GateReason)
	}
}

func TestImpactRunningAmbiguousDomainRefused(t *testing.T) {
	t.Parallel()
	other := payRev("1.0.0", "sha256:o1")
	other.Domain, other.ResolvedRef = "other.example/team", "other.example/team/payments:1.0.0"
	e := &runEnv{col: fleet.Collection{Revisions: []fleet.RawRevision{payRev("1.0.0", "sha256:p1"), other}}}
	_, err := e.run(t, "2.0.0")
	if amb := (*fleet.AmbiguousError)(nil); !errors.As(err, &amb) || !strings.Contains(err.Error(), "judge its oci:// reference") {
		t.Fatalf("err %v", err)
	}
}

func TestImpactRunningNoDomainIsUnverified(t *testing.T) {
	t.Parallel()
	res := mustRun(t, &runEnv{}, "2.0.0")
	if res.Gate != impact.GateUnverified || res.GateCode() != impact.GateCodeServiceNotInFleet || !res.Running.FirstVersion ||
		!strings.Contains(res.GateReason, "payments is in no fleet domain") || !strings.Contains(res.GateReason, "oci:// reference") ||
		len(res.Running.Unread) != 0 {
		t.Fatalf("gate %s %s %q running %+v", res.Gate, res.GateCode(), res.GateReason, res.Running)
	}
}

// threePayments runs payments 3.0.0, whose surface the local folders share,
// with ledger depending on it with rng.
func threePayments(rng string) *runEnv {
	e := &runEnv{col: fleet.Collection{Revisions: []fleet.RawRevision{payRev("3.0.0", "sha256:p3")}, Targets: []fleet.RawTarget{payTarget("pay", "sha256:p3")}}}
	return e.withLedger(rng)
}

func TestImpactRunningRangeBlocksAnUnchangedSurface(t *testing.T) {
	t.Parallel()
	res := mustRun(t, threePayments("^3"), "4.0.0")
	if res.Classification == "BREAKING" || res.Gate != impact.GateBlocked || res.Running.Judged == "" || res.Running.FirstVersion {
		t.Fatalf("%s gate %s %q running %+v", res.Classification, res.Gate, res.GateReason, res.Running)
	}
}

func TestImpactRunningPartialNeverClears(t *testing.T) {
	t.Parallel()
	e := threePayments("^3")
	e.extra = []fleet.Source{fleet.NewFailingSource("cluster-b", "memory", context.DeadlineExceeded)}
	res := mustRun(t, e, "3.1.0")
	if res.Gate != impact.GateUnverified || res.GateCode() != impact.GateCodeAnswerPartial || res.Running.Judged == "" {
		t.Fatalf("gate %s %s %q running %+v", res.Gate, res.GateCode(), res.GateReason, res.Running)
	}
	if res := mustRun(t, threePayments("^3"), "3.1.0"); res.Gate != impact.GateClear {
		t.Fatalf("complete: %s %q", res.Gate, res.GateReason)
	}
}

func TestImpactRunningUnreadWorkloadsNeverClear(t *testing.T) {
	t.Parallel()
	e := &runEnv{col: fleet.Collection{Revisions: []fleet.RawRevision{payRev("1.0.0", "sha256:p1")}},
		extra: []fleet.Source{fleet.NewFailingSource("k"+workloadsSuffix, fleet.SourceKindKubernetesWorkloads, context.DeadlineExceeded)}}
	res := mustRun(t, e, "2.0.0")
	if res.Gate != impact.GateUnverified || res.GateCode() != impact.GateCodeRunningUnread ||
		!slices.ContainsFunc(res.Running.Unread, func(s string) bool { return strings.Contains(s, "k-workloads reads could not all be read") }) {
		t.Fatalf("gate %s %s %q running %+v", res.Gate, res.GateCode(), res.GateReason, res.Running)
	}
}

func TestImpactRunningRebuiltSnapshotDriftNeverClears(t *testing.T) {
	t.Parallel()
	// The served snapshot predates the payments target; the rebuild the
	// index forces finds it.
	served := threePayments("^4")
	served.col.Targets = served.col.Targets[1:]
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("mem", "memory", &served.col))
	if err != nil {
		t.Fatal(err)
	}
	now := threePayments("^4")
	store := &mockBundleStore{PullFn: func(_ context.Context, ref string) (*contract.Bundle, error) {
		return payBundle(refVersion(ref)), nil
	}}
	res, err := NewService(store, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: "oci://" + runReg + "/payments:4.0.0",
		Fleet: FleetOptions{extraSources: []fleet.Source{fleet.NewMemorySource("mem", "memory", &now.col)}}}, snap)
	if err != nil || res.Gate != impact.GateUnverified ||
		!slices.ContainsFunc(res.Running.Unread, func(s string) bool { return strings.Contains(s, "changed while Pacto read them") }) {
		t.Fatalf("res %+v err %v", res, err)
	}
}

func TestImpactRunningOCINewKeepsItsDomain(t *testing.T) {
	t.Parallel()
	e := onePayments().withLedger("^1")
	store := &mockBundleStore{PullFn: func(_ context.Context, ref string) (*contract.Bundle, error) {
		if strings.HasSuffix(ref, "@sha256:abc123") { // the new tag, pinned to what it resolved to
			return payBundle("2.0.0"), nil
		}
		return payBundle(refVersion(ref)), nil
	}}
	var resolved bool
	res, err := NewService(store, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: "oci://" + runReg + "/payments:2.0.0",
		OnResolved: func(old, _ *contract.Bundle) { resolved = old.Contract.Service.Version == "1.0.0" },
		Fleet:      FleetOptions{Index: IndexNone, extraSources: []fleet.Source{fleet.NewMemorySource("mem", "memory", &e.col)}}}, nil)
	if err != nil || res.Gate != impact.GateBlocked || !resolved {
		t.Fatalf("gate %v resolved %v err %v", res, resolved, err)
	}
}

func TestImpactRunningErrors(t *testing.T) {
	t.Parallel()
	if _, err := NewService(nil, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: "/nonexistent"}, nil); err == nil {
		t.Fatal("bad new path")
	}
	dir := t.TempDir()
	writeImpactService(t, dir, "payments", "1.0.0")
	dup := []ObservationSourceSpec{{ID: "x"}, {ID: "x"}}
	if _, err := NewService(nil, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: dir, Fleet: FleetOptions{ObservationSources: dup}}, nil); err == nil {
		t.Fatal("bad fleet")
	}
	if _, err := onePayments().run(t, "2.0.0", func(o *ImpactOptions) { o.Traces = []byte("{") }); err == nil {
		t.Fatal("bad traces")
	}
	// An oci:// new ref: no store, a tag Pacto cannot list, a failed pull.
	newRef := "oci://" + runReg + "/payments"
	if _, err := NewService(nil, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: newRef + ":1.0.0"}, nil); err == nil {
		t.Fatal("no store")
	}
	store := &mockBundleStore{ListTagsFn: func(context.Context, string) ([]string, error) { return nil, errors.New("no tags") }}
	if _, err := NewService(store, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: newRef}, nil); err == nil || !strings.Contains(err.Error(), "new revision") {
		t.Fatalf("no tags: %v", err)
	}
	store = &mockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return nil, errors.New("pull failed") }}
	if _, err := NewService(store, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: newRef + ":1.0.0"}, nil); err == nil || !strings.Contains(err.Error(), "new revision") {
		t.Fatalf("pull: %v", err)
	}
}

// freshNow is an evidence time a snapshot built now reads as fresh.
func freshNow() *time.Time {
	now := time.Now()
	return &now
}

func TestImpactRunningUnreadIsBounded(t *testing.T) {
	t.Parallel()
	e := &runEnv{col: fleet.Collection{Revisions: []fleet.RawRevision{payRev("1.0.0", "sha256:p1")}}}
	for i := range maxUnreadLines + 5 {
		e.col.Targets = append(e.col.Targets, payTarget("pay"+strconv.Itoa(i), "sha256:none"))
	}
	res := mustRun(t, e, "2.0.0")
	if u := res.Running.Unread; len(u) != maxUnreadLines || u[len(u)-1] != "6 more running revisions Pacto could not read" {
		t.Fatalf("unread %d %q", len(u), u[len(u)-1])
	}
}

// countingSource counts how often a snapshot build collects it.
type countingSource struct {
	fleet.Source
	collects int
}

func (c *countingSource) Collect(ctx context.Context) (*fleet.Collection, error) {
	c.collects++
	return c.Source.Collect(ctx)
}

func TestImpactRunningBuildsTheIndexOncePerRepository(t *testing.T) {
	t.Parallel()
	e := &runEnv{}
	for i := range 3 {
		v, d := "1.0."+strconv.Itoa(i), "sha256:p"+strconv.Itoa(i)
		e.col.Revisions = append(e.col.Revisions, payRev(v, d))
		e.col.Targets = append(e.col.Targets, payTarget("pay"+strconv.Itoa(i), d))
	}
	counter := &countingSource{Source: fleet.NewMemorySource("count", "memory", &fleet.Collection{})}
	e.extra = []fleet.Source{counter}
	res := mustRun(t, e, "2.0.0", func(o *ImpactOptions) { o.Fleet.Index = "" })
	// One build reads the fleet, one more carries the index for the three
	// revisions of reg.example/acme/payments.
	if len(res.Running.Refs) != 3 || counter.collects != 2 {
		t.Fatalf("refs %v collects %d", res.Running.Refs, counter.collects)
	}
}

func TestImpactRunningIndexRebuildError(t *testing.T) {
	t.Parallel()
	e := onePayments()
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("mem", "memory", &e.col))
	if err != nil {
		t.Fatal(err)
	}
	store := &mockBundleStore{PullFn: func(_ context.Context, ref string) (*contract.Bundle, error) { return payBundle("1.0.0"), nil }}
	dir := t.TempDir()
	writeImpactService(t, dir, "payments", "2.0.0")
	dup := []ObservationSourceSpec{{ID: "x"}, {ID: "x"}}
	_, err = NewService(store, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: dir, RunningRegistries: []string{"reg.example"},
		Fleet: FleetOptions{ObservationSources: dup}}, snap)
	if err == nil || !strings.Contains(err.Error(), "build fleet snapshot") {
		t.Fatalf("err %v", err)
	}
}

// ociNew judges the published payments ref instead of a local folder.
func ociNew(ref string) func(*ImpactOptions) {
	return func(o *ImpactOptions) { o.NewPath = ref }
}

func TestRunningExcludesNewDigest(t *testing.T) {
	t.Parallel()
	e := onePayments().withLedger("^1")
	e.col.Revisions = append(e.col.Revisions, payRev("1.1.0", "sha256:p11"))
	e.col.Targets = append(e.col.Targets, payTarget("pay-canary", "sha256:p11"))
	res := mustRun(t, e, "1.1.0", ociNew("oci://"+runReg+"/payments:1.1.0@sha256:p11"))
	r := res.Running
	if res.Gate != impact.GateClear || r.Judged != "oci://"+runReg+"/payments:1.0.0@sha256:p1" || len(r.Refs) != 1 ||
		!slices.Equal(r.Excluded, []string{"oci://" + runReg + "/payments:1.1.0@sha256:p11"}) ||
		countPulls(e.pulled, "p11") != 1 {
		t.Fatalf("gate %s %q running %+v", res.Gate, res.GateReason, r)
	}
}

// countPulls counts the pulls whose ref holds part; the new revision itself
// is pulled once and never again as a baseline.
func countPulls(pulled []string, part string) int {
	n := 0
	for _, p := range pulled {
		if strings.Contains(p, part) {
			n++
		}
	}
	return n
}

func TestRunningOnlyNewRunsStillBlocks(t *testing.T) {
	t.Parallel()
	e := &runEnv{col: fleet.Collection{Revisions: []fleet.RawRevision{payRev("2.0.0", "sha256:p2")}, Targets: []fleet.RawTarget{payTarget("pay", "sha256:p2")}}}
	res := mustRun(t, e.withLedger("^1"), "2.0.0", ociNew("oci://"+runReg+"/payments:2.0.0@sha256:p2"))
	r := res.Running
	if res.Gate != impact.GateBlocked || !r.FirstVersion || len(r.Refs) != 0 || len(r.Excluded) != 1 || !strings.Contains(res.GateReason, "ledger") {
		t.Fatalf("gate %s %q running %+v", res.Gate, res.GateReason, r)
	}
}

func TestRunningSkippedFailedRegistryNeighbour(t *testing.T) {
	t.Parallel()
	// 1.1.0 runs; 1.2.0 removed the api and was held; 1.2.1 keeps the
	// removal, so it diffs clean against 1.2.0 but breaks against 1.1.0.
	cut := func(v string) *contract.Bundle {
		b := payBundle("2.0.0")
		b.Contract.Service.Version = v
		return b
	}
	e := onePayments().withLedger("^1")
	e.col.Revisions[0] = payRev("1.1.0", "sha256:p1")
	e.col.Revisions = append(e.col.Revisions,
		fleet.RawRevision{Bundle: cut("1.2.0"), Domain: runReg, ResolvedRef: runReg + "/payments:1.2.0", Digest: "sha256:p120"},
		fleet.RawRevision{Bundle: cut("1.2.1"), Domain: runReg, ResolvedRef: runReg + "/payments:1.2.1", Digest: "sha256:p121"})
	store := &mockBundleStore{PullFn: func(_ context.Context, ref string) (*contract.Bundle, error) {
		if v := refVersion(ref); v != "1.1.0" {
			return cut(v), nil
		}
		return payBundle("1.1.0"), nil
	}}
	col := e.col
	res, err := NewService(store, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: "oci://" + runReg + "/payments:1.2.1@sha256:p121",
		Fleet: FleetOptions{Index: IndexNone, extraSources: []fleet.Source{fleet.NewMemorySource("mem", "memory", &col)}}}, nil)
	if err != nil || res.Gate == impact.GateClear || res.OldVersion != "1.1.0" || res.Classification != "BREAKING" || len(res.Running.Excluded) != 0 {
		t.Fatalf("res %+v err %v", res, err)
	}
}

func TestRunningLocalNewExcludesNothing(t *testing.T) {
	t.Parallel()
	res := mustRun(t, onePayments(), "1.0.0")
	if res.Running.Excluded != nil || len(res.Running.Refs) != 1 {
		t.Fatalf("running %+v", res.Running)
	}
}

func TestRunningNewDigestResolvedFromTag(t *testing.T) {
	t.Parallel()
	e := onePayments()
	store := &mockBundleStore{
		PullFn:    func(_ context.Context, ref string) (*contract.Bundle, error) { return payBundle(refVersion(ref)), nil },
		ResolveFn: func(context.Context, string) (string, error) { return "sha256:p1", nil },
	}
	res, err := NewService(store, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: "oci://" + runReg + "/payments:1.0.0",
		Fleet: FleetOptions{Index: IndexNone, extraSources: []fleet.Source{fleet.NewMemorySource("mem", "memory", &e.col)}}}, nil)
	if err != nil || len(res.Running.Excluded) != 1 || !res.Running.FirstVersion {
		t.Fatalf("res %+v err %v", res, err)
	}
	// The registry will not say: nothing can be excluded, so never clear.
	store.ResolveFn = func(context.Context, string) (string, error) { return "", errors.New("head failed") }
	res, err = NewService(store, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: "oci://" + runReg + "/payments:1.0.0",
		Fleet: FleetOptions{Index: IndexNone, extraSources: []fleet.Source{fleet.NewMemorySource("mem", "memory", &e.col)}}}, nil)
	if err != nil || res.Gate == impact.GateClear || len(res.Running.Excluded) != 0 || !slices.ContainsFunc(res.Running.Unread, func(l string) bool {
		return strings.Contains(l, "did not say which digest")
	}) {
		t.Fatalf("res %+v err %v", res, err)
	}
}

// pinnedRunStore answers PullPinned from its own observation, the way
// CachedStore serves a cached generation, while Resolve says where the tag
// points now.
type pinnedRunStore struct {
	*mockBundleStore
	digest string
}

func (p *pinnedRunStore) PullPinned(ctx context.Context, ref string) (*contract.Bundle, string, error) {
	b, err := p.Pull(ctx, ref)
	return b, p.digest, err
}

// TestRunningExcludesThePulledDigest: the excluded digest is the one of the
// bytes judged, never a second lookup of the tag.
func TestRunningExcludesThePulledDigest(t *testing.T) {
	t.Parallel()
	e := onePayments()
	e.col.Revisions = append(e.col.Revisions, payRev("2.0.0", "sha256:p2"))
	e.col.Targets = append(e.col.Targets, payTarget("pay-canary", "sha256:p2"))
	store := &pinnedRunStore{digest: "sha256:p2", mockBundleStore: &mockBundleStore{
		PullFn: func(_ context.Context, ref string) (*contract.Bundle, error) {
			if strings.Contains(ref, "sha256:p1") {
				return payBundle("1.0.0"), nil
			}
			return payBundle("2.0.0"), nil
		},
		// The tag moved back to the revision that runs everywhere.
		ResolveFn: func(context.Context, string) (string, error) { return "sha256:p1", nil },
	}}
	res, err := NewService(store, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: "oci://" + runReg + "/payments:rc",
		Fleet: FleetOptions{Index: IndexNone, extraSources: []fleet.Source{fleet.NewMemorySource("mem", "memory", &e.col)}}}, nil)
	if err != nil || res.Running.Judged != "oci://"+runReg+"/payments:1.0.0@sha256:p1" ||
		!slices.Equal(res.Running.Excluded, []string{"oci://" + runReg + "/payments:2.0.0@sha256:p2"}) || res.Classification != "BREAKING" {
		t.Fatalf("res %+v err %v", res, err)
	}
}

// TestRunningInferredLinkPinsTheObservedDigest: a tag link whose indexed
// revision digest is the new one, while the target reports other content,
// is pinned to what the target runs and never excluded.
func TestRunningInferredLinkPinsTheObservedDigest(t *testing.T) {
	t.Parallel()
	e := &runEnv{col: fleet.Collection{Revisions: []fleet.RawRevision{payRev("1.1.0", "sha256:p11")}, Targets: []fleet.RawTarget{payTarget("pay", "sha256:old")}}}
	e.col.Targets[0].ResolvedRef = runReg + "/payments:1.1.0"
	res := mustRun(t, e, "1.1.0", ociNew("oci://"+runReg+"/payments:1.1.0@sha256:p11"))
	r := res.Running
	if len(r.Excluded) != 0 || !slices.Equal(r.Refs, []string{"oci://" + runReg + "/payments:1.1.0@sha256:old"}) || res.Gate == impact.GateClear {
		t.Fatalf("gate %s running %+v", res.Gate, r)
	}
}

// TestRunningOnlyNewRunsSaysSo: with only the new revision running, the
// reason never calls it a first version.
func TestRunningOnlyNewRunsSaysSo(t *testing.T) {
	t.Parallel()
	e := &runEnv{col: fleet.Collection{Revisions: []fleet.RawRevision{payRev("2.0.0", "sha256:p2")}, Targets: []fleet.RawTarget{payTarget("pay", "sha256:p2")}}}
	res := mustRun(t, e.withLedger("^2"), "2.0.0", ociNew("oci://"+runReg+"/payments:2.0.0@sha256:p2"))
	if !res.Running.FirstVersion || strings.Contains(res.GateReason, "first version") ||
		!strings.Contains(res.GateReason, "only the new revision of payments runs on a known target") {
		t.Fatalf("gate %s %q", res.Gate, res.GateReason)
	}
}

// TestImpactRunningGuessedLinkIsUnread: a linked target whose digest other
// versions record runs a guessed revision: the answer never clears, and its
// ref is never taken as proof the new revision runs.
func TestImpactRunningGuessedLinkIsUnread(t *testing.T) {
	t.Parallel()
	e := onePayments()
	e.col.Targets[0].Link = &fleet.ObservedLink{Signal: fleet.LinkSignalImageDigest, Value: "sha256:img", OtherVersions: []string{"0.9.0"}}
	unread(t, e, "its running revision is a guess")
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("mem", "memory", &e.col))
	if err != nil {
		t.Fatal(err)
	}
	refs, excluded, lines := runningRefs(snap, fleet.NewServiceKeyDomain(runReg, "payments"), "payments", "sha256:p1", func(string) bool { return true })
	if len(excluded) != 0 || len(refs) != 0 || len(lines) != 1 {
		t.Fatalf("refs %v excluded %v unread %v", refs, excluded, lines)
	}
}

// TestImpactRunningNoSourceIsUnread (product review #706, W6b.7): with no
// source of what runs configured, nothing was read, so the answer is
// RUNNING_UNREAD and names the flags that add one, never a first version.
func TestImpactRunningNoSourceIsUnread(t *testing.T) {
	t.Parallel()
	dir := writeTestBundle(t)
	res, err := NewService(nil, nil).ImpactRunning(context.Background(), ImpactOptions{NewPath: dir, Fleet: FleetOptions{Index: IndexNone, LocalRoots: []string{dir}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Gate != impact.GateUnverified || res.GateCode() != impact.GateCodeRunningUnread || !slices.Contains(res.Running.Unread, NoTargetSourceLine) {
		t.Fatalf("gate %s %s %q running %+v", res.Gate, res.GateCode(), res.GateReason, res.Running)
	}
}
