package dashboard

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// registerAffectedOperation registers which revisions a vulnerability or a
// package range affects: the answer pacto fleet affected and
// pacto_fleet_affected give.
func (s *Server) registerAffectedOperation(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "fleet-affected", Method: http.MethodGet, Path: "/api/fleet/affected",
		Summary: "Revisions a vulnerability affects", Tags: []string{"Fleet"},
		Description: "Lists every revision, in your view, that a vulnerability (matched against signed scans) or a package range (matched against signed SBOMs) affects: where each runs, its owner and the services that depend on it. " +
			"A revision a trusted VEX statement clears reads notAffected; one with no SBOM, no scan, a stale scan or unsigned evidence reads unknown with its reason, never clear. " +
			"The summary counts every status before the status filter; a page continues with nextCursor.",
	}, s.fleetAffected)
}

type fleetAffectedInput struct {
	Query       string   `query:"query" required:"true" doc:"A vulnerability id such as CVE-2026-0001, or package@range such as openssl@<3.0.8 or a pkg: purl"`
	Status      []string `query:"status" enum:"affected,underInvestigation,unknown,notAffected,notFound" doc:"Only items with these statuses"`
	Running     bool     `query:"running" doc:"Only revisions a target runs"`
	Gate        bool     `query:"gate" doc:"Judge each item at a vulnerability gate: the promotion gate's verdict on it for the finding"`
	MinSeverity string   `query:"minSeverity" enum:"critical,high,medium,low" doc:"With gate: the gate's severity floor as its Stages declare it; absent is the installation's"`
	MaxScanAge  string   `query:"maxScanAge" doc:"How old a scan may be before it reads scanTooOld, a Go duration such as 72h (default the installation's vulnerabilities.scanMaxAge, else 168h)"`
	Cursor      string   `query:"cursor" doc:"nextCursor of an earlier page with the same parameters; it answers while the snapshot holds the same content"`
	PageSize    int      `query:"pageSize" minimum:"0" doc:"Items per page (0 = 50, at most 500)"`
}

// ProductAffected is the affected answer with the cursor of its next page.
type ProductAffected struct {
	fleet.AffectedAnswer
	NextCursor string `json:"nextCursor,omitempty" doc:"The cursor of the next page; absent on the last page"`
}

type fleetAffectedOutput struct{ Body *ProductAffected }

func (s *Server) fleetAffected(ctx context.Context, in *fleetAffectedInput) (*fleetAffectedOutput, error) {
	whole, err := s.opts.Fleet(ctx)
	q := whole
	if err == nil {
		q, err = s.view(ctx, whole)
	}
	if err != nil {
		return nil, huma.Error503ServiceUnavailable("fleet snapshot unavailable", err)
	}
	aq := fleet.AffectedQuery{Query: in.Query, Status: in.Status, Running: in.Running, Gate: in.Gate, GateSeverity: vuln.Severity(in.MinSeverity)}
	if in.MaxScanAge != "" {
		if aq.MaxScanAge, err = time.ParseDuration(in.MaxScanAge); err != nil {
			return nil, huma.Error422UnprocessableEntity("maxScanAge is not a duration such as 72h", err)
		}
	} else {
		aq.MaxScanAge = fleet.InstallationScanMaxAge(ctx, s.opts.InstallationConfig)
	}
	// The cursor pins the content of the whole snapshot, never the view's.
	base, digest := whole.ContentID(), fleet.QueryDigest(aq)
	if aq.Limit, err = fleet.PageSize(in.PageSize); err == nil && in.Cursor != "" {
		aq.Offset, err = fleet.DecodeCursor(in.Cursor, base, digest)
	}
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error(), err)
	}
	res, err := q.Affected(aq)
	if err != nil { // only an InvalidQueryError
		return nil, fleetRefusal(err)
	}
	out := &ProductAffected{AffectedAnswer: res}
	if res.NextOffset != nil {
		out.NextCursor = fleet.EncodeCursor(base, *res.NextOffset, digest)
	}
	return &fleetAffectedOutput{Body: out}, nil
}
