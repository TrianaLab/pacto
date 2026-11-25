package dashboard

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

type fleetHistoryInput struct {
	Service   string    `query:"service" required:"true" doc:"The service key, or a name only one service has"`
	From      string    `query:"from" doc:"Keep the versions from this one, inclusive"`
	To        string    `query:"to" doc:"Keep the versions up to this one, inclusive"`
	Breaking  bool      `query:"breaking" doc:"Keep only the revisions that are not compatible: breaking, potential, unknown and held"`
	Signer    string    `query:"signer" doc:"Keep only the revisions a verified signature of this subject signed"`
	Since     time.Time `query:"since" doc:"Keep only the revisions a source read at or after this time (RFC 3339)"`
	Until     time.Time `query:"until" doc:"Keep only the revisions a source read at or before this time (RFC 3339)"`
	LastVisit time.Time `query:"lastVisit" doc:"When you last looked (RFC 3339); sets the sinceVisit anchor"`
	Jump      string    `query:"jump" doc:"Move to the page of a version, a digest prefix of at least 7 characters, the newest revision a signer signed or the first revision read on a date (YYYY-MM-DD)"`
	Cursor    string    `query:"cursor" doc:"The nextCursor of the previous page"`
}

type fleetHistoryOutput struct{ Body *fleet.HistoryWindow }

type fleetCompareInput struct {
	Service string `query:"service" required:"true" doc:"The service key, or a name only one service has"`
	A       string `query:"a" required:"true" doc:"From: running:<environment>, latest, last-breaking, first, a version, a revision key or a digest prefix"`
	B       string `query:"b" required:"true" doc:"To, named like a"`
}

type fleetCompareOutput struct{ Body *fleet.RevisionCompare }

func (s *Server) registerHistoryOperations(api huma.API) {
	if s.opts.Fleet == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "fleet-history", Method: http.MethodGet, Path: "/api/fleet/history", Tags: []string{"Fleet"},
		Summary: "Contract history",
		Description: "One service's revisions in one bounded answer: the span as at most 160 density bins, the first revision of each major, " +
			"breaking and held marks, the revisions running per environment, the anchors and one page of steps grouped by major and minor, " +
			"runs of compatible patches folded.",
	}, s.fleetHistory)
	huma.Register(api, huma.Operation{
		OperationID: "fleet-compare", Method: http.MethodGet, Path: "/api/fleet/compare", Tags: []string{"Fleet"},
		Summary: "Compare two revisions",
		Description: "The diff from revision A to revision B of one service, each change with the revision between them that introduced it. " +
			"A change made and undone between them is not a change.",
	}, s.fleetCompare)
}

func (s *Server) fleetHistory(ctx context.Context, in *fleetHistoryInput) (*fleetHistoryOutput, error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	w, err := q.History(fleet.HistoryQuery{Service: in.Service, From: in.From, To: in.To, Breaking: in.Breaking, Signer: in.Signer,
		Since: in.Since, Until: in.Until, Visit: in.LastVisit, Jump: in.Jump, Cursor: in.Cursor})
	if err != nil {
		return nil, productQueryError(err)
	}
	return &fleetHistoryOutput{Body: w}, nil
}

func (s *Server) fleetCompare(ctx context.Context, in *fleetCompareInput) (*fleetCompareOutput, error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	c, err := q.Compare(in.Service, in.A, in.B)
	if err != nil {
		return nil, productQueryError(err)
	}
	return &fleetCompareOutput{Body: c}, nil
}
