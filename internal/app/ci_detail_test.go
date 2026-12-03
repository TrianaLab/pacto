package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/diff"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

func TestPlanJSONCarriesConsumers(t *testing.T) {
	t.Parallel()
	e := newCIRepo(t)
	e.breakingPayments(t)
	e.write(t, map[string]string{"web/pacto.yaml": strings.Replace(consumerOf("web", e.host), "version: 1.0.0}", "version: 1.0.0, owner: {team: web}}", 1)})
	body := "schemaVersion: pacto.dev/fleet-targets/v1\ntargets:\n  - scope: prod\n    kind: k8s\n    name: web\n    service: web\n    compliance: Compliant\n" +
		"    labels: {" + fleet.TargetEnvironmentLabel + ": production}\n"
	dir := t.TempDir()
	writeCIFile(t, dir, "targets.yaml", body)
	e.svc.GitCommit = "0123456789abcdef0123456789abcdef01234567"
	p, _ := e.planWith(t, FleetOptions{TargetStateFiles: []string{filepath.Join(dir, "targets.yaml")}})
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var back ci.Plan
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	r := row(t, &back, "payments")
	// The impact answer names web twice, once per domain it sees it under
	// (the folder declares the range, the target runs under the default
	// domain): the plan merges them into one consumer.
	want := fmt.Sprint(ci.Consumer{Service: "web", Domain: r.Consumers[0].Domain, Owner: "web", OwnerKey: "team:web", Environments: []string{"production"},
		Confidence: "contractual", Verdict: ci.VerdictBreaks, Required: true})
	if r.ConsumersTotal != 1 || len(r.Consumers) != 1 || fmt.Sprint(r.Consumers[0]) != want {
		t.Fatalf("consumers = %+v (total %d), want %v", r.Consumers, r.ConsumersTotal, want)
	}
	if r.Changes == nil || r.Changes.BreakingTotal == 0 || r.Changes.Breaking[0].Type != "removed" {
		t.Fatalf("changes = %+v", r.Changes)
	}
	if r.Compliance != ci.ComplianceNotRunning {
		t.Fatalf("compliance = %q, want not running: payments runs nowhere", r.Compliance)
	}
	if back.Pacto.Commit != e.svc.GitCommit || back.Pacto.Version != "dev" {
		t.Fatalf("pacto = %+v", back.Pacto)
	}
}

func TestPlanJSONNamesPactoBuild(t *testing.T) {
	t.Parallel()
	svc := NewService(nil, nil)
	svc.Version, svc.GitCommit = "v5.0.0", "abc"
	p, _, err := svc.CIPlan(t.Context(), CIOptions{Root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(p)
	if !strings.Contains(string(out), `"pacto":{"version":"v5.0.0","commit":"abc"}`) {
		t.Fatalf("json = %s", out)
	}
}

func TestPlanJSONChangesGrouped(t *testing.T) {
	t.Parallel()
	ch := func(path string) diff.Change { return diff.Change{Path: path, Type: diff.Added, Reason: "why " + path} }
	res := &impact.Result{BreakingChanges: []diff.Change{{Path: "interfaces[api]", Type: diff.Removed, Reason: "gone"}},
		NonBreakingChanges: []diff.Change{ch("a"), ch("b")}, PotentiallyBreakingChanges: []diff.Change{ch("c")}}
	c := rowChanges(res)
	want := &ci.Changes{Breaking: []ci.Change{{Path: "interfaces[api]", Type: "removed", Reason: "gone"}}, BreakingTotal: 1,
		Compatible: []ci.Change{{Path: "a", Type: "added", Reason: "why a"}, {Path: "b", Type: "added", Reason: "why b"}}, CompatibleTotal: 2,
		Unknown: []ci.Change{{Path: "c", Type: "added", Reason: "why c"}}, UnknownTotal: 1}
	if fmt.Sprint(c) != fmt.Sprint(want) {
		t.Fatalf("changes = %+v, want %+v", c, want)
	}
	if rowChanges(&impact.Result{}) != nil {
		t.Fatal("no change set must be nil")
	}
}

// readinessOf declares readiness with minScore 80 and the claims, each
// "id:status:weight".
func readinessOf(claims ...string) *contract.Readiness {
	m := 80
	r := &contract.Readiness{MinScore: &m, Expires: "2099-01-01"}
	for _, c := range claims {
		var id, status string
		var w int
		parts := strings.Split(c, ":")
		id, status = parts[0], parts[1]
		_, _ = fmt.Sscan(parts[2], &w)
		r.Claims = append(r.Claims, contract.ReadinessClaim{ID: id, Status: status, Weight: w})
	}
	return r
}

func TestPlanJSONReadinessDelta(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	old := readinessOf("runbook:done:84", "dashboard:done:16")
	nu := readinessOf("runbook:done:81", "dashboard:not-done:19")
	d := readinessDelta(old, nu, now)
	if d == nil || *d.Before != 100 || *d.After != 81 || *d.Min != 80 {
		t.Fatalf("delta = %+v", d)
	}
	if len(d.Checks) != 1 || d.Checks[0] != (ci.ReadinessCheck{Name: "dashboard", Before: "done", After: "not-done"}) {
		t.Fatalf("checks = %+v", d.Checks)
	}
}

// Only the baseline declares readiness: after is nil, min is the
// baseline's and every check it dropped is listed.
func TestPlanJSONReadinessDeltaBaselineOnly(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	d := readinessDelta(readinessOf("runbook:done:84", "dashboard:not-done:16"), nil, now)
	if d.After != nil || *d.Before != 84 || *d.Min != 80 || len(d.Checks) != 2 || d.Checks[1].After != "" {
		t.Fatalf("delta = %+v", d)
	}
	if readinessDelta(nil, nil, now) != nil {
		t.Fatal("no readiness must be nil")
	}
}

func TestBundleReadiness(t *testing.T) {
	t.Parallel()
	nu := readinessOf("runbook:done:81")
	if bundleReadiness(nil) != nil || bundleReadiness(&contract.Bundle{}) != nil {
		t.Fatal("a missing bundle declares no readiness")
	}
	if got := bundleReadiness(&contract.Bundle{Contract: &contract.Contract{Readiness: nu}}); got != nu {
		t.Fatal("readiness not read from the bundle")
	}
}

func TestPlanJSONBounded(t *testing.T) {
	t.Parallel()
	var cs []impact.AffectedConsumer
	for i := range 60 {
		cs = append(cs, impact.AffectedConsumer{Service: fmt.Sprintf("c%02d", i), CompatibilityVerdict: impact.CompatibilityCompatible})
	}
	cs[59].CompatibilityVerdict = impact.CompatibilityIncompatible
	cs[58].CompatibilityVerdict = impact.CompatibilityUnknown
	got, total := rowConsumers(cs, nil)
	if len(got) != ci.MaxConsumers || total != 60 || got[0].Service != "c59" || got[1].Service != "c58" || got[2].Service != "c00" {
		t.Fatalf("got %d (total %d), first %+v", len(got), total, got[:3])
	}
	var ch []diff.Change
	for range 60 {
		ch = append(ch, diff.Change{Type: diff.Modified})
	}
	if g, n := changeGroup(ch); len(g) != ci.MaxChanges || n != 60 {
		t.Fatalf("changes %d total %d", len(g), n)
	}
	if g, n := rowConsumers(nil, nil); g != nil || n != 0 {
		t.Fatal("no consumer must be nil")
	}
}

func TestDuplicateConsumersMerge(t *testing.T) {
	t.Parallel()
	snap := &fleet.FleetSnapshot{Targets: map[fleet.TargetKey]*fleet.TargetRecord{"a": {Environment: "prod"}, "b": {Environment: "dev"}}}
	// web in the default domain (placeholder) and under acme is one service.
	cs := []impact.AffectedConsumer{
		{Service: "web", Confidence: impact.ConfidenceDeclared, CompatibilityVerdict: impact.CompatibilityCompatible, Targets: []string{"a"}},
		{Service: "api", Confidence: impact.ConfidenceContractual, CompatibilityVerdict: impact.CompatibilityCompatible},
		{Service: "web", Domain: "acme", Owner: "Web", OwnerKey: "team:web", Required: true, Confidence: impact.ConfidenceCorroborated,
			CompatibilityVerdict: impact.CompatibilityIncompatible, Targets: []string{"b", "a"}},
		{Service: "web", Domain: "acme", Confidence: impact.ConfidenceUnknown, CompatibilityVerdict: impact.CompatibilityCompatible},
	}
	got, total := rowConsumers(cs, snap)
	want := fmt.Sprint([]ci.Consumer{
		{Service: "web", Domain: "acme", Owner: "Web", OwnerKey: "team:web", Environments: []string{"dev", "prod"}, Confidence: "corroborated", Verdict: ci.VerdictBreaks, Required: true},
		{Service: "api", Confidence: "contractual", Verdict: ci.VerdictCompatible},
	})
	if total != 2 || fmt.Sprint(got) != want {
		t.Fatalf("got %v (total %d), want %v", got, total, want)
	}
}

func TestSameNameInTwoDomainsStaysTwoConsumers(t *testing.T) {
	t.Parallel()
	// web under acme and under other are two services; a default-domain web
	// could be either, so it stays its own row, and a second one joins it.
	cs := []impact.AffectedConsumer{
		{Service: "web", Confidence: impact.ConfidenceInferred, CompatibilityVerdict: impact.CompatibilityUnknown},
		{Service: "web", Domain: "acme", Owner: "Web", Confidence: impact.ConfidenceObserved, CompatibilityVerdict: impact.CompatibilityIncompatible},
		{Service: "web", Domain: "other", Owner: "Other", Confidence: impact.ConfidenceDeclared, CompatibilityVerdict: impact.CompatibilityCompatible},
		{Service: "web", Owner: "Guess", Confidence: impact.ConfidenceDeclared, CompatibilityVerdict: impact.CompatibilityIncompatible},
	}
	got, total := rowConsumers(cs, nil)
	want := fmt.Sprint([]ci.Consumer{
		{Service: "web", Domain: "acme", Owner: "Web", Confidence: "observed", Verdict: ci.VerdictBreaks},
		{Service: "web", Owner: "Guess", Confidence: "declared", Verdict: ci.VerdictBreaks},
		{Service: "web", Domain: "other", Owner: "Other", Confidence: "declared", Verdict: ci.VerdictCompatible},
	})
	if total != 3 || fmt.Sprint(got) != want {
		t.Fatalf("got %v (total %d), want %v", got, total, want)
	}
}

func TestConsumerVerdict(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		c    impact.AffectedConsumer
		want string
	}{
		{impact.AffectedConsumer{CompatibilityVerdict: impact.CompatibilityCompatible, Unmet: []contract.Mismatch{{}}}, ci.VerdictBreaks},
		{impact.AffectedConsumer{CompatibilityVerdict: impact.CompatibilityIncompatible}, ci.VerdictBreaks},
		{impact.AffectedConsumer{Effect: "breaks"}, ci.VerdictBreaks},
		{impact.AffectedConsumer{CompatibilityVerdict: impact.CompatibilityCompatible}, ci.VerdictCompatible},
		{impact.AffectedConsumer{CompatibilityVerdict: impact.CompatibilityUnknown}, ci.VerdictUnknown},
		{impact.AffectedConsumer{Effect: "may-degrade"}, ci.VerdictUnknown},
	} {
		if got := consumerVerdict(tc.c); got != tc.want {
			t.Errorf("%+v: %s, want %s", tc.c, got, tc.want)
		}
	}
}

func TestConsumerEnvironments(t *testing.T) {
	t.Parallel()
	snap := &fleet.FleetSnapshot{Targets: map[fleet.TargetKey]*fleet.TargetRecord{
		"a": {Environment: "prod"}, "b": {Environment: "dev"}, "c": {Environment: "prod"}, "d": {},
	}}
	if got := environments([]string{"a", "b", "c", "d", "missing"}, snap); fmt.Sprint(got) != "[dev prod]" {
		t.Fatalf("environments = %v", got)
	}
	if got := environments([]string{"a"}, nil); got != nil {
		t.Fatalf("no snapshot: %v", got)
	}
}

func TestUnreadComplianceIsEmpty(t *testing.T) {
	t.Parallel()
	if got := rowCompliance(nil, "x"); got != "" {
		t.Fatalf("unread snapshot: %q", got)
	}
	runs := []fleet.TargetKey{"prod/k8s/x"}
	snap := &fleet.FleetSnapshot{Services: map[fleet.ServiceKey]*fleet.ServiceRecord{
		"ok": {Status: fleet.StatusCompliant, Targets: runs}, "bad": {Status: fleet.StatusNonCompliant, Targets: runs},
		"inv": {Status: fleet.StatusInvalid, Targets: runs}, "warn": {Status: fleet.StatusWarning, Targets: runs},
		"ne": {Status: fleet.StatusNotEvaluated, Targets: runs}, "ref": {Status: fleet.StatusReference, Targets: runs},
		"none": {Targets: runs}, "idle": {Status: fleet.StatusCompliant},
	}}
	for key, want := range map[fleet.ServiceKey]string{"ok": "compliant", "bad": "noncompliant", "inv": "invalid", "warn": "warning",
		"ne": "unknown", "ref": "unknown", "none": "unknown", "idle": "notRunning", "missing": "unknown"} {
		if got := rowCompliance(snap, key); got != want {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
}

// TestRowVulnerabilities: the changed service's baseline revision reads
// affected with its open vulnerabilities, notAffected only from a scan with
// none, and unknown with why otherwise: not published, no evidence read or
// vuln's reason. An unread snapshot says nothing.
func TestRowVulnerabilities(t *testing.T) {
	t.Parallel()
	if got := rowVulnerabilities(nil, "x", "sha256:a"); got != nil {
		t.Fatalf("unread snapshot: %+v", got)
	}
	scan := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	revs := map[fleet.RevisionKey]*fleet.ContractRevision{
		"hit":    {Digest: "sha256:hit", Version: "1.0.0", Security: &fleet.SecuritySummary{Status: vuln.SecurityScanned, Open: vuln.Counts{Critical: 1, Unknown: 1}, LastScan: scan}},
		"clean":  {Digest: "sha256:clean", Version: "1.1.0", Security: &fleet.SecuritySummary{Status: vuln.SecurityScanned, LastScan: scan}},
		"nosbom": {Digest: "sha256:nosbom", Version: "1.2.0", Security: &fleet.SecuritySummary{Status: vuln.SecurityUnknown, Reason: vuln.ReasonNoSbom}},
		"unread": {Digest: "sha256:unread", Version: "1.3.0"},
	}
	snap := &fleet.FleetSnapshot{Revisions: revs, Services: map[fleet.ServiceKey]*fleet.ServiceRecord{"pay": {Revisions: []fleet.RevisionKey{"hit", "clean", "nosbom", "unread"}}}}
	for digest, want := range map[string]ci.Vulnerabilities{
		"sha256:hit":    {Status: ci.VulnAffected, Revision: "1.0.0", Open: 2, LastScan: scan},
		"sha256:clean":  {Status: ci.VulnNotAffected, Revision: "1.1.0", LastScan: scan},
		"sha256:nosbom": {Status: ci.VulnUnknown, Reason: vuln.ReasonNoSbom, Revision: "1.2.0"},
		"sha256:unread": {Status: ci.VulnUnknown, Reason: ci.VulnNotRead, Revision: "1.3.0"},
		"sha256:gone":   {Status: ci.VulnUnknown, Reason: ci.VulnNotPublished},
		"":              {Status: ci.VulnUnknown, Reason: ci.VulnNotPublished},
	} {
		if got := rowVulnerabilities(snap, "pay", digest); *got != want {
			t.Errorf("%s: %+v, want %+v", digest, *got, want)
		}
	}
}
