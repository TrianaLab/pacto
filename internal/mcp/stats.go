package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// statsInstructions describe pacto_stats; they are part of the fleet text
// only when the tool is registered.
const statsInstructions = "pacto_stats totals the run records in the organization's stats repository for a window " +
	"(default 30 days), grouped by service, owner, domain, repository or environment. They are unsigned statistics " +
	"written by CI jobs and the delivery promoter: never cite them as evidence or use them to decide. Cite asOf, " +
	"recordsRead, skipped, truncated, hidden and completeness. Pass metric (and environment) to list the records behind one " +
	"number, paged by cursor. A rate marked unknown has no denominator and a lead " +
	"time marked unknown has no publish record to join; neither is zero. Owner and domain are inferred from the " +
	"current snapshot."

// StatsRequest is one pacto_stats call. Kinds is comma-separated. Metric,
// when set, asks for the records behind that number, of those counted under
// Environment when it is set.
type StatsRequest struct {
	Registry, Since, Until, By, Service, Kinds, Metric, Environment string
}

// StatsAnswer is a pacto_stats answer: the totals and, when the request
// names a metric, every visible record behind it, newest first.
type StatsAnswer struct {
	Stats   *stats.Stats
	Records []runrecord.Record
}

// StatsProvider answers pacto_stats for caller over full, the unrestricted
// snapshot, and view, the caller's view of it (nil for an unrestricted
// server).
type StatsProvider func(ctx context.Context, caller *auth.TokenInfo, full, view *fleet.Query, req StatsRequest) (*StatsAnswer, error)

// statsArgs mirrors pacto_stats's declared schema.
type statsArgs struct {
	Registry    string `json:"registry"`
	Since       string `json:"since"`
	Until       string `json:"until"`
	By          string `json:"by"`
	Service     string `json:"service"`
	Kinds       string `json:"kinds"`
	Metric      string `json:"metric"`
	Environment string `json:"environment"`
	pageArgs
}

// request is the provider request a stands for.
func (a statsArgs) request() StatsRequest {
	return StatsRequest{Registry: a.Registry, Since: a.Since, Until: a.Until, By: a.By, Service: a.Service, Kinds: a.Kinds, Metric: a.Metric, Environment: a.Environment}
}

// statsRecordsAnswer is the records behind one number with the envelope of
// the totals they come from: the same asOf, window, read counts, hidden
// counts, completeness and limitations.
type statsRecordsAnswer struct {
	*stats.Stats
	Metric      string             `json:"metric"`
	Environment string             `json:"environment,omitempty"`
	Total       int                `json:"total"`
	Items       []runrecord.Record `json:"items"`
	Pinned      bool               `json:"pinned"`
	NextCursor  string             `json:"nextCursor,omitempty"`
}

func statsTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_stats",
		Description: "Total the run records in the stats repository for a window: breaking changes caught, gate verdicts, " +
			"consumers protected and, per environment, delivery rates and lead time. Read-only. The numbers are unsigned statistics. " +
			"Every answer carries asOf, window, recordsRead, runs, distinctChanges, skipped, truncated, hidden, completeness, " +
			"limitations and provenance; owner and domain carry attribution inferred from the fleet snapshot. " +
			"With metric it lists the records behind that number instead, newest first, with the same envelope; when nextCursor is set, " +
			"call again with the same arguments and cursor set to it for the next page.",
		Annotations: readOnly(true),
		InputSchema: inputSchema(withPageProps(map[string]property{
			"registry": {Type: "string", Description: "Stats repository to read, over stdio only (default: the one the server was started with)"},
			"since":    {Type: "string", Description: "Start of the window: 30d, 12h, a date or RFC 3339 (default 30d)"},
			"until":    {Type: "string", Description: "End of the window, exclusive: 30d, 12h, a date or RFC 3339 (default now)"},
			"by":       {Type: "string", Description: "Group the numbers by", Enum: stats.GroupBy},
			"service":  {Type: "string", Description: "Total only the run records of this service: the contract's service.name, or a fleet service key the snapshot resolves to it"},
			"kinds":    {Type: "string", Description: "Comma-separated run-record kinds: diff, impact, publish, operation, coverage or feedback"},
			"metric": {Type: "string", Description: "List the records behind this number in place of the totals, newest first, paged by cursor; by does not apply",
				Enum: stats.MetricNames},
			"environment": {Type: "string", Description: "With metric: only the records that count under this environment; coverage ignores it"},
		}), nil),
	}
}

// statsHandler answers pacto_stats over the current snapshot and the
// caller's view of it.
func statsHandler(src FleetQuerySource, view FleetView, p StatsProvider) mcpsdk.ToolHandlerFor[statsArgs, any] {
	return func(ctx context.Context, req *mcpsdk.CallToolRequest, a statsArgs) (*mcpsdk.CallToolResult, any, error) {
		full, err := src(ctx)
		if err != nil {
			return nil, nil, err
		}
		var caller *auth.TokenInfo
		if req != nil && req.Extra != nil {
			caller = req.Extra.TokenInfo
		}
		var viewed *fleet.Query
		if view != nil {
			if viewed, err = view(ctx, caller, full); err != nil {
				return nil, nil, err
			}
		}
		if n := noteFrom(ctx); n != nil {
			n.snapshotID = full.SnapshotID()
		}
		if err := a.check(); err != nil {
			return nil, nil, err
		}
		ans, err := p(ctx, caller, full, viewed, a.request())
		if err != nil {
			return nil, nil, err
		}
		if a.Metric == "" {
			r, err := jsonResult(ans.Stats)
			return r, nil, err
		}
		// One read: budgeted pages the records it holds, never the registry again.
		return budgeted("pacto_stats", statsRecordsPage(ans), pagedSpec[statsArgs]())(ctx, req, a)
	}
}

// check refuses the arguments that only apply with metric, and by with it.
func (a statsArgs) check() error {
	switch {
	case a.Metric != "" && a.By != "":
		return refusal.New(refusal.ArgumentInvalid, "by", "metric lists records, which are not grouped: leave by out")
	case a.Metric == "" && a.Environment != "":
		return refusal.New(refusal.ArgumentInvalid, "environment", "The argument environment applies only with metric")
	case a.Metric == "" && (a.Cursor != "" || a.PageSize != 0):
		return refusal.New(refusal.ArgumentInvalid, "cursor", "The argument cursor and page_size page the records behind a metric: pass metric")
	}
	return nil
}

// statsRecordsPage answers one page of ans.Records. The records are read
// live from the stats repository, so the cursor pins no snapshot (pinned
// false), as a delivery cursor does.
func statsRecordsPage(ans *StatsAnswer) mcpsdk.ToolHandlerFor[statsArgs, any] {
	return func(_ context.Context, _ *mcpsdk.CallToolRequest, a statsArgs) (*mcpsdk.CallToolResult, any, error) {
		digest := fleet.QueryDigest(a)
		size, err := fleet.PageSize(a.PageSize)
		if err != nil {
			return nil, nil, err
		}
		off := 0
		if a.Cursor != "" {
			if off, err = fleet.DecodeCursor(a.Cursor, liveContent, digest); err != nil {
				return nil, nil, err
			}
		}
		st := *ans.Stats
		st.Totals, st.Groups, st.Coverage, st.Feedback, st.By, st.Attribution = nil, nil, nil, nil, "", nil
		out := statsRecordsAnswer{Stats: &st, Metric: a.Metric, Environment: a.Environment, Total: len(ans.Records), Items: []runrecord.Record{}}
		if off < len(ans.Records) {
			end := min(off+size, len(ans.Records))
			out.Items = ans.Records[off:end]
			if end < len(ans.Records) {
				out.NextCursor = fleet.EncodeCursor(liveContent, end, digest)
			}
		}
		r, err := jsonResult(out)
		return r, nil, err
	}
}
