package cli_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// overviewAnswer is `pacto fleet overview -o json`: the overview and the fleet summary facts.
type overviewAnswer struct {
	fleet.Overview
	Facts []facts.Fact `json:"facts"`
}

func overviewJSON(t *testing.T, args ...string) overviewAnswer {
	t.Helper()
	out, _, err := execFleet(t, append(append([]string{"fleet", "overview"}, args...), "--output-format", "json")...)
	if err != nil {
		t.Fatalf("overview json: %v", err)
	}
	var ov overviewAnswer
	if err := json.Unmarshal([]byte(out), &ov); err != nil || len(ov.Facts) == 0 {
		t.Fatalf("overview json: %v\n%s", err, out)
	}
	return ov
}

// total is the fact key's total in the overview answer, -1 when absent or unknown.
func (a overviewAnswer) total(key string) int {
	for _, f := range a.Facts {
		if f.Key == key && f.Known {
			return f.Total
		}
	}
	return -1
}

// TestFleetOverviewText: every line of the text answer prints the counts of
// the overview the JSON answer carries.
func TestFleetOverviewText(t *testing.T) {
	root, ev := writeFleetFixture(t)
	args := []string{"--local", root, "--target-state", ev}
	ov := overviewJSON(t, args...)
	out, _, err := execFleet(t, append([]string{"fleet", "overview"}, args...)...)
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	s, h, k, o, c := ov.Summary, ov.Summary.OperationalHealth, ov.Summary.Knowledge, ov.Summary.Ownership, ov.Summary.Coverage
	for _, want := range []string{
		"completeness " + string(ov.Meta.Completeness),
		fmt.Sprintf("Targets %d: compliant %d (%d stale) · not compliant %d · unknown %d", s.Targets, s.CompliantTargets, s.StaleCompliantTargets, s.NonCompliantTargets, s.UnknownTargets),
		fmt.Sprintf("Evidence: %d targets with evidence (%d stale) · %d never observed", s.Evidence.WithEvidence, s.Evidence.Stale, s.Evidence.WithoutEvidence),
		fmt.Sprintf("Health: healthy %d · failing %d · unknown %d · not observed %d", h.Available, h.Unavailable, h.Unknown, h.NotObserved),
		fmt.Sprintf("Knowledge: %d services · %d fully described · %d with gaps · %d no summary · %d no domain · ", k.Services, k.Described, k.WithGaps, k.Gaps.NoSummary, k.Gaps.NoDomain),
		fmt.Sprintf("%d run nowhere · %d unverified capability · %d unknown", k.Gaps.NotDeployed, k.Gaps.UnverifiedCapability, k.Unknown),
		fmt.Sprintf("Owners: %d declared · %d disputed · %d none declared · %d unknown", o.Consistent, o.Conflicting, o.Unowned, o.Unknown),
		fmt.Sprintf("Coverage: %d of %d required assertions evaluated on %s; %d report none", c.Evaluated, c.Required, words.Count(c.Reporting, "target", "targets"), c.NotReporting),
		fleet.NoBusinessDomain + "  ",
		"Next: pacto fleet attention --local=" + root + " --target-state=" + ev + "  (Services needing attention: ",
		"Next: pacto fleet attention --category non-compliant --local=" + root + " --target-state=" + ev + "  (Operational targets not compliant: 1)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("overview text lacks %q:\n%s", want, out)
		}
	}
	if !regexp.MustCompile(`(?m)^DOMAIN +TARGETS +NC-TARGETS +UNKNOWN-TARGETS +STALE-TARGETS +FAILING-TARGETS +SERVICES +GAPS +NO-OWNER +OWNER-UNKNOWN +RUN-NOWHERE$`).MatchString(out) {
		t.Errorf("overview text lacks the domain table:\n%s", out)
	}
	if k.Services != ov.total("services.declared") || s.Targets == 0 {
		t.Errorf("the fixture should count every service and hold targets: %+v", s)
	}
}

// TestFleetOverviewPrintsFirstRisks: the overview opens with the fleet, its
// first risks and the next step; with no trace source the undeclared calls
// read unknown, never 0.
func TestFleetOverviewPrintsFirstRisks(t *testing.T) {
	root, ev := writeFleetFixture(t)
	args := []string{"--local", root, "--target-state", ev}
	ov := overviewJSON(t, args...)
	out, _, err := execFleet(t, append([]string{"fleet", "overview"}, args...)...)
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	fr := ov.FirstRisks
	if fr.UndeclaredCalls.Unknown != fleet.RiskNoTraceSource {
		t.Fatalf("the fixture has no trace source: %+v", fr.UndeclaredCalls)
	}
	unowned := fmt.Sprintf("%d services with no owner", fr.Unowned.Count)
	if fr.Unowned.Count == 1 {
		unowned = "1 service with no owner"
	}
	ranges := fmt.Sprintf("%d incompatible versions running", fr.OutOfRange.Count)
	if fr.OutOfRange.Count == 1 {
		ranges = "1 incompatible version running"
	}
	if fr.OutOfRange.Unknown != "" {
		ranges = "incompatible versions running unknown (" + fr.OutOfRange.Unknown + ")"
	}
	lines := strings.Split(out, "\n")
	want := []string{
		fmt.Sprintf("fleet     %d services, %d inferred, %d with an owner", ov.total("services.declared"), ov.total("services.inferred"), ov.Summary.Ownership.Consistent),
		"risks     undeclared calls unknown (no trace source), " + ranges + ", " + unowned,
		"next      open My work, or run pacto fleet attention",
	}
	if len(lines) < 4 || strings.Join(lines[1:4], "\n") != strings.Join(want, "\n") {
		t.Errorf("first-value lines:\n%s\nwant:\n%s", out, strings.Join(want, "\n"))
	}
}

// TestFleetOverviewJSONIsTheQueryOverview: the JSON answer is fleet.Overview,
// meta included.
func TestFleetOverviewJSONIsTheQueryOverview(t *testing.T) {
	root, ev := writeFleetFixture(t)
	ov := overviewJSON(t, "--local", root, "--target-state", ev)
	if ov.Meta.SnapshotID == "" || ov.Meta.AsOf.IsZero() || ov.total("services.declared") <= 0 || len(ov.EntryPoints) == 0 {
		t.Errorf("overview json = %+v", ov)
	}
}

// TestFleetOverviewNotesFreshnessOff: --freshness 0 says on stderr that
// evidence age was not checked.
func TestFleetOverviewNotesFreshnessOff(t *testing.T) {
	root, ev := writeFleetFixture(t)
	_, stderr, err := execFleet(t, "fleet", "overview", "--local", root, "--target-state", ev, "--freshness", "0")
	if err != nil || !strings.Contains(stderr, "note: ["+fleet.LimitationFreshnessNotEvaluated+"]") {
		t.Errorf("stderr lacks the freshness note (err %v):\n%s", err, stderr)
	}
}

// TestFleetOverviewPartialWarns: an unavailable source makes the answer
// partial, warned on stderr, and the overview names the incomplete source.
func TestFleetOverviewPartialWarns(t *testing.T) {
	root, _ := writeFleetFixture(t)
	out, stderr, err := execFleet(t, "fleet", "overview", "--local", root, "--target-state", filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	if !strings.Contains(stderr, "warning: answer is partial") || !strings.Contains(stderr, "SOURCE_UNAVAILABLE") {
		t.Errorf("stderr lacks the partial warning:\n%s", stderr)
	}
	for _, want := range []string{"(1 source incomplete)", "Incomplete source: ", " unavailable: "} {
		if !strings.Contains(out, want) {
			t.Errorf("overview text lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "Next: pacto fleet entities --kind source --source-health "+fleet.SourceHealthIncomplete+" --local=") {
		t.Errorf("the sources entry point lacks its entities command:\n%s", out)
	}
}

// TestFleetOverviewSourcesTruncated: past the meta cap the overview says the
// incomplete-source list is cut.
func TestFleetOverviewSourcesTruncated(t *testing.T) {
	root, _ := writeFleetFixture(t)
	args := []string{"fleet", "overview", "--local", root}
	dir := t.TempDir()
	for i := range fleet.MaxMetaSources + 1 {
		args = append(args, "--target-state", filepath.Join(dir, fmt.Sprintf("missing-%d.yaml", i)))
	}
	out, _, err := execFleet(t, args...)
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	if !strings.Contains(out, "... and more incomplete sources") {
		t.Errorf("overview text does not say the source list is cut:\n%s", out)
	}
}

// TestFleetOverviewNextQuotesSourceFlags: a source value with a space is
// shell-quoted in the Next lines.
func TestFleetOverviewNextQuotesSourceFlags(t *testing.T) {
	root, _ := writeFleetFixture(t)
	spaced := filepath.Join(t.TempDir(), "my bundles")
	if err := os.Rename(root, spaced); err != nil {
		t.Fatal(err)
	}
	out, _, err := execFleet(t, "fleet", "overview", "--local", spaced)
	if err != nil || !strings.Contains(out, "Next: pacto fleet attention '--local="+spaced+"'") {
		t.Errorf("Next lines lack the quoted source flag (err %v):\n%s", err, out)
	}
}
