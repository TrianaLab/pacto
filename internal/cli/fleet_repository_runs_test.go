package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/runrecord"
)

// repositoryEntities runs fleet entities --kind repository over the demo
// bundles and decodes its answer's limitation codes.
func repositoryEntities(t *testing.T, args ...string) ([]string, error) {
	t.Helper()
	out, _, err := runRoot(t, defaultDeps(), nil, append([]string{"fleet", "entities", "--kind", "repository", "--local", "../../examples/demo/bundles", "--output-format", "json"}, args...)...)
	if err != nil {
		return nil, err
	}
	var l fleet.EntityList
	if err := json.Unmarshal([]byte(out), &l); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var codes []string
	for _, lim := range l.Meta.Limitations {
		codes = append(codes, lim.Code)
	}
	return codes, nil
}

// unplacedImpact is an impact run of a demo service that names no
// repository the demo bundles know.
func unplacedImpact() runrecord.Record {
	return runrecord.Record{
		Version: runrecord.Version, ID: runrecord.ID(runrecord.KindImpact, "payments-service", "a", "b"),
		Kind: runrecord.KindImpact, Service: "payments-service", OldRevision: "a", NewRevision: "b",
		Gate: &runrecord.Gate{Verdict: runrecord.VerdictClear}, Outcome: runrecord.OutcomePassed, PactoVersion: "dev",
		RecordedAt: statsTestClock.Add(-1), Repository: "acme/payments", Ref: "refs/heads/main",
	}
}

// The repository listing reads the run records of --stats-read-registry and
// joins them: a run no repository takes is counted, and the plans are no
// longer unknown for want of a stats repository.
func TestFleetEntitiesRepositoryReadsRuns(t *testing.T) {
	path := statsRegistryOf(t, true, unplacedImpact())
	codes, err := repositoryEntities(t)
	if err != nil || !strings.Contains(strings.Join(codes, ","), fleet.LimitationRunRecordsNotConfigured) {
		t.Fatalf("without a registry: %v %v", codes, err)
	}
	codes, err = repositoryEntities(t, "--stats-read-registry", path)
	joined := strings.Join(codes, ",")
	if err != nil || !strings.Contains(joined, fleet.LimitationRunRecordsUnmatched) || strings.Contains(joined, fleet.LimitationRunRecordsNotConfigured) {
		t.Fatalf("with a registry: %v %v", codes, err)
	}
}

// The read flag is --stats-read-registry, defaulting to
// $PACTO_STATS_REGISTRY; --stats-registry, which writes elsewhere in the
// group, is no flag of this command.
func TestFleetEntitiesReadFlagName(t *testing.T) {
	path := statsRegistryOf(t, true, unplacedImpact())
	if _, err := repositoryEntities(t, "--stats-registry", path); err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Fatalf("--stats-registry: %v", err)
	}
	t.Setenv("PACTO_STATS_REGISTRY", path)
	if codes, err := repositoryEntities(t); err != nil || !strings.Contains(strings.Join(codes, ","), fleet.LimitationRunRecordsUnmatched) {
		t.Fatalf("env: %v %v", codes, err)
	}
	t.Setenv("PACTO_STATS_REGISTRY", "127.0.0.1:1/nowhere")
	if _, err := repositoryEntities(t); err == nil || !strings.Contains(err.Error(), "reading run records") {
		t.Fatalf("unreachable registry: %v", err)
	}
}
