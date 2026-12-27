package mcp

import (
	"context"
	"fmt"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

func fleetAffectedTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_affected",
		Description: "List every revision a vulnerability (a CVE or GHSA id, matched against signed scans) or a package range " +
			"(name@range or a pkg: purl, matched against signed SBOMs) affects: where each runs, its owner and the services that " +
			"depend on it. status is affected, underInvestigation (still affected for a gate), notAffected " +
			"(a trusted VEX clears it), notFound (trusted evidence holds no match) or unknown with a reason (noSbom, notScanned, " +
			"scanTooOld, evidenceUnsigned, evidenceUnreadable, sbomTooLarge, versionUnreadable). Unknown is never clear: never say " +
			"the fleet is safe while summary.unknown is above zero. summary counts every status before the status filter. " +
			"Ordered affected, underInvestigation, unknown, notAffected, notFound, running first, then severity; page with cursor " +
			"and page_size (pass nextCursor, same arguments). gates: Stage gate verdicts. Read-only.",
		InputSchema: inputSchema(withPageProps(map[string]property{
			"query":        {Type: "string", Description: "A vulnerability id such as CVE-2026-0001, or package@range such as openssl@<3.0.8 or pkg:npm/lodash@<4.17.21"},
			"status":       {Type: "array", Items: "string", Description: "Only items with these statuses: affected, underInvestigation, unknown, notAffected, notFound"},
			"running":      {Type: "boolean", Description: "Only revisions a target runs"},
			"max_scan_age": {Type: "string", Description: fmt.Sprintf("How old a scan may be before it reads scanTooOld, a Go duration such as 72h (default the installation's vulnerabilities.scanMaxAge, else %s)", vuln.DurationText(vuln.DefaultMaxScanAge))},
		}), []string{"query"}),
	}
}

type fleetAffectedArgs struct {
	Query      string   `json:"query"`
	Status     []string `json:"status"`
	Running    bool     `json:"running"`
	MaxScanAge string   `json:"max_scan_age"`
	pageArgs
}

// fleetAffectedHandler answers pacto_fleet_affected; a call that names no
// scan age gets the installation's (cfg, nil reads none). gates reads what
// each revision's vulnerability gates judge it by (nil reads none).
func fleetAffectedHandler(q *fleet.Query, cfg func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState), gates AffectedGatesReader) mcpsdk.ToolHandlerFor[fleetAffectedArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a fleetAffectedArgs) (*mcpsdk.CallToolResult, any, error) {
		aq := fleet.AffectedQuery{Query: a.Query, Status: a.Status, Running: a.Running}
		if a.MaxScanAge != "" {
			d, err := time.ParseDuration(a.MaxScanAge)
			if err != nil {
				return nil, nil, &fleet.InvalidQueryError{Field: "max_scan_age", Value: a.MaxScanAge, Reason: "not a duration such as 72h"}
			}
			aq.MaxScanAge = d
		} else {
			aq.MaxScanAge = fleet.InstallationScanMaxAge(ctx, cfg)
		}
		pg, err := a.resolve(ctx, aq, 0, fleet.Budgets().Defaults.PageSize)
		if err != nil {
			return nil, nil, err
		}
		aq.Offset, aq.Limit = pg.offset, pg.limit
		res, err := q.Affected(aq)
		if err != nil {
			return nil, nil, err
		}
		g := delivery.AffectedGates{Unread: delivery.GatesUnread}
		if gates != nil {
			g = gates(ctx)
		}
		g.Judge(&res)
		r, err := jsonResult(withNextCursor(res, pg, pg.offset+len(res.Items), res.NextOffset != nil))
		return r, nil, err
	}
}
