package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// TestFleetFactsOver: `pacto fleet facts` over a generated fleet prints each
// key's own answer (what facts.Compute answers for it), in JSON and in text
// with its rows and how many more there are; a metric reads the run records it
// is given; a fleet or a record read that fails, and an unknown key, are
// errors.
func TestFleetFactsOver(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(20, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	raw, err := FleetFactsOver(q, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var a facts.Answer
	if err := json.Unmarshal(raw, &a); err != nil || len(a.Facts) != len(facts.Summary) {
		t.Fatalf("summary = %s %v", raw, err)
	}
	for _, f := range a.Facts {
		want, _ := facts.Compute(facts.Input{Q: q}, f.Key, facts.Scope{})
		if f.Total != want.Total {
			t.Errorf("%s: the CLI says %d, the registry %d", f.Key, f.Total, want.Total)
		}
	}
	rec := &facts.Records{Scope: stats.Scope{Place: stats.FleetPlacement(q, nil)}, Now: now}
	if raw, err = FleetFactsOver(q, rec, nil, "--key", "metric.promotions", "--window", "7d"); err != nil || !strings.Contains(string(raw), `"known": true`) {
		t.Errorf("metric over records = %s %v", raw, err)
	}
	if _, err := FleetFactsOver(q, nil, nil, "--key", "nope"); err == nil {
		t.Error("an unknown key printed an answer")
	}
	// a live fact reads the readers it is given, as the dashboard's: none answers unknown, a draft counts
	live := &facts.Live{Drafts: func() ([]facts.Draft, error) { return []facts.Draft{{ID: "d1", Kind: "offering", Name: "pg"}}, nil }}
	if raw, err = FleetFactsOver(q, nil, live, "--key", "drafts.pending"); err != nil || !strings.Contains(string(raw), `"total": 1`) || !strings.Contains(string(raw), `"known": true`) {
		t.Errorf("a live fact over its readers = %s %v", raw, err)
	}
	if raw, err = FleetFactsOver(q, nil, nil, "--key", "drafts.pending"); err != nil || !strings.Contains(string(raw), `"known": false`) {
		t.Errorf("a live fact with no reader = %s %v", raw, err)
	}
	run := func(query func(*cobra.Command) (*fleet.Query, error), records func(*cobra.Command, *fleet.Query) (*facts.Records, error), args ...string) (string, error) {
		v := viper.New()
		v.Set(outputFormatKey, "text")
		cmd := factsCommand(query, records, func(*cobra.Command, *fleet.Query) (*facts.Live, error) { return nil, errors.New("cluster down") }, v)
		var out strings.Builder
		cmd.SetOut(&out)
		cmd.SetArgs(args)
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		err := cmd.Execute()
		return out.String(), err
	}
	fleetOf := func(*cobra.Command) (*fleet.Query, error) { return q, nil }
	text, err := run(fleetOf, nil, "--key", "services,metric.promotions", "--rows", "1")
	if err != nil || !strings.Contains(text, "services") || !strings.Contains(text, "unknown") || !strings.Contains(text, "more") {
		t.Errorf("text = %q %v", text, err)
	}
	if _, err := run(func(*cobra.Command) (*fleet.Query, error) { return nil, errors.New("fleet down") }, nil); err == nil {
		t.Error("an unread fleet printed an answer")
	}
	if _, err := run(fleetOf, func(*cobra.Command, *fleet.Query) (*facts.Records, error) { return nil, errors.New("records down") }, "--key", "metric.promotions"); err == nil {
		t.Error("a failed record read printed an answer")
	}
	if _, err := run(fleetOf, nil, "--key", "todo.decide"); err == nil {
		t.Error("a failed live read printed an answer")
	}
}

// TestMCPRecordsReader: pacto_fleet_facts reads the stats repository
// --stats-read-registry names, else over stdio only $PACTO_STATS_REGISTRY;
// none reads nothing.
func TestMCPRecordsReader(t *testing.T) {
	svc := app.NewService(nil, nil)
	t.Setenv("PACTO_STATS_REGISTRY", "")
	if mcpRecordsReader(newMCPCommand(svc, "v", defaultDeps()), svc, true) != nil {
		t.Error("no registry reads records")
	}
	path := statsRegistryOf(t, true, paymentsRun())
	t.Setenv("PACTO_STATS_REGISTRY", path)
	read := mcpRecordsReader(newMCPCommand(svc, "v", defaultDeps()), svc, true)
	if read == nil {
		t.Fatal("the environment's registry is not read over stdio")
	}
	if set, err := read(t.Context(), []string{"payments"}); err != nil || len(set.Entries) == 0 {
		t.Errorf("records = %d %v", len(set.Entries), err)
	}
}

// TestFactsRecordReaders: the CLI reads the repository --registry (else
// $PACTO_STATS_REGISTRY) names and none without one; /mcp's reader answers
// the caller's records, and a failed read says the repository is unread.
func TestFactsRecordReaders(t *testing.T) {
	q := fleet.NewQuery(&fleet.FleetSnapshot{})
	svc := app.NewService(nil, nil)
	read := registryRecords(svc)
	cmd := &cobra.Command{}
	cmd.Flags().String("registry", "", "")
	cmd.SetContext(t.Context())
	t.Setenv("PACTO_STATS_REGISTRY", "")
	if r, err := read(cmd, q); r != nil || err != nil {
		t.Errorf("no registry read %v %v", r, err)
	}
	_ = cmd.Flags().Set("registry", "localhost:1/nothing/here")
	if _, err := read(cmd, q); err == nil {
		t.Error("an unreadable registry answered")
	}
	_ = cmd.Flags().Set("registry", statsRegistryOf(t, true, paymentsRun()))
	if r, err := read(cmd, q); r == nil || err != nil {
		t.Errorf("a readable registry: %v %v", r, err)
	}
	if factsRecords(nil) != nil {
		t.Error("no reader made a records reader")
	}
	failing := factsRecords(func(context.Context, []string) (stats.RecordSet, error) { return stats.RecordSet{}, errors.New("down") })
	if _, err := failing(t.Context(), q); !errors.Is(err, errRunRecordsRead) {
		t.Errorf("a failed read: %v", err)
	}
	ok := factsRecords(func(context.Context, []string) (stats.RecordSet, error) { return stats.RecordSet{}, nil })
	if r, err := ok(t.Context(), q); r == nil || err != nil {
		t.Errorf("a read: %v %v", r, err)
	}
}
