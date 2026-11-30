package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/runrecord"
	"github.com/trianalab/pacto/v4/pkg/runrecord/stats"
)

// recordsStats is a provider that answers n records behind any metric, with
// one hidden service, and records each call.
func recordsStats(n int) (StatsProvider, *[]StatsRequest) {
	var calls []StatsRequest
	recs := make([]runrecord.Record, n)
	for i := range recs {
		recs[i] = runrecord.Record{Version: runrecord.Version, ID: fmt.Sprintf("r-%05d", i), Kind: runrecord.KindDiff,
			Service: fmt.Sprintf("svc-%05d", i), Classification: "BREAKING", RecordedAt: time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC)}
	}
	st := &stats.Stats{Provenance: stats.Provenance, Hidden: stats.Hidden{Present: true}, Completeness: fleet.CompletenessPartial,
		Totals: &stats.Metrics{}, Runs: n}
	return func(_ context.Context, _ *auth.TokenInfo, _, _ *fleet.Query, req StatsRequest) (*StatsAnswer, error) {
		calls = append(calls, req)
		if req.Metric == "" {
			return &StatsAnswer{Stats: st}, nil
		}
		return &StatsAnswer{Stats: st, Records: recs}, nil
	}, &calls
}

type recordsPage struct {
	Metric       string             `json:"metric"`
	Environment  string             `json:"environment"`
	Total        int                `json:"total"`
	Items        []runrecord.Record `json:"items"`
	Pinned       *bool              `json:"pinned"`
	NextCursor   string             `json:"nextCursor"`
	Hidden       stats.Hidden       `json:"hidden"`
	Completeness string             `json:"completeness"`
	Totals       json.RawMessage    `json:"totals"`
	Capped       json.RawMessage    `json:"capped"`
}

// envelopeOK: a page of the provider's 7 breaking records under prod,
// unpinned, with the number's hidden counts and completeness and no totals.
func (pg recordsPage) envelopeOK() bool {
	return pg.Metric == "breaking" && pg.Environment == "prod" && pg.Total == 7 && pg.Pinned != nil && !*pg.Pinned &&
		pg.Hidden.Present && pg.Completeness == "partial" && pg.Totals == nil
}

// TestStatsRecordsPagesByCursor: metric lists the records behind a number,
// paged by an unpinned cursor that walks the whole list once, with the
// number's hidden counts and completeness and no totals.
func TestStatsRecordsPagesByCursor(t *testing.T) {
	p, calls := recordsStats(7)
	srv := mustNew("test", Authoring{}, statsModes(t, p, nil))
	args := map[string]any{"metric": "breaking", "environment": "prod", "page_size": 3}
	var seen []string
	for range 5 {
		var pg recordsPage
		decode(t, callToolOn(t, srv, "pacto_stats", args), &pg)
		if !pg.envelopeOK() {
			t.Fatalf("page = %+v", pg)
		}
		for _, r := range pg.Items {
			seen = append(seen, r.ID)
		}
		if pg.NextCursor == "" {
			break
		}
		args["cursor"] = pg.NextCursor
	}
	if len(seen) != 7 || seen[0] != "r-00000" || seen[6] != "r-00006" {
		t.Fatalf("walked %v", seen)
	}
	if c := (*calls)[0]; c.Metric != "breaking" || c.Environment != "prod" {
		t.Fatalf("provider got %+v", c)
	}
	// A cursor carries its arguments: another metric refuses it.
	args["metric"] = "blocked"
	if res := callToolOn(t, srv, "pacto_stats", args); !res.IsError || !strings.Contains(resultText(t, res), "CursorInvalid") {
		t.Fatalf("a cursor of other arguments: %s", resultText(t, res))
	}
}

// TestStatsRecordsRefusals: the paging and environment arguments apply only
// with metric, and by never does.
func TestStatsRecordsRefusals(t *testing.T) {
	p, calls := recordsStats(1)
	srv := mustNew("test", Authoring{}, statsModes(t, p, nil))
	for _, args := range []map[string]any{
		{"metric": "breaking", "by": "owner"},
		{"environment": "prod"},
		{"page_size": 5},
		{"cursor": "x"},
		{"metric": "breaking", "page_size": 100000},
	} {
		if res := callToolOn(t, srv, "pacto_stats", args); !res.IsError || !strings.Contains(resultText(t, res), "Invalid") {
			t.Errorf("%v answered: %s", args, resultText(t, res))
		}
	}
	if len(*calls) != 1 { // only the oversized page reached the provider
		t.Errorf("the refused calls read the registry %d times", len(*calls))
	}
}

// TestStatsRecordsBudgetReadsOnce: a page over the answer cap is fitted and
// names the call that continues it, from one provider read.
func TestStatsRecordsBudgetReadsOnce(t *testing.T) {
	p, calls := recordsStats(3000)
	var pg recordsPage
	decode(t, callToolOn(t, mustNew("test", Authoring{}, statsModes(t, p, nil)), "pacto_stats", map[string]any{"metric": "breaking", "page_size": 500}), &pg)
	if pg.Capped == nil || len(pg.Items) == 0 || len(pg.Items) >= 500 || !strings.Contains(string(pg.Capped), `"cursor"`) || len(*calls) != 1 {
		t.Fatalf("capped %s, %d items, %d reads", pg.Capped, len(pg.Items), len(*calls))
	}
}
