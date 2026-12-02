package dashboard

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// registerRelatedOperation registers the related entities of one entity,
// beside the neighborhood: the model the linked selection draws and the one
// pacto_fleet_explain and pacto fleet explain answer.
func (s *Server) registerRelatedOperation(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "fleet-related", Method: http.MethodGet, Path: "/api/fleet/related",
		Summary: "Related entities", Tags: []string{"Fleet"},
		Description: "Returns one entity with everything related to it, in your view: a service's owner, domain, consumers, dependencies, offerings, environments, pending changes, evidence sources and attention; " +
			"an owner's, a domain's or an offering's services; an offering's and an external system's users; a target's service and environment. " +
			"Each list says its total, the items your permissions hide (counted, never named) and its completeness; each attention item and pending change carries its drill in (where it came from) and drill out (who it reaches and the revisions an impact analysis compares). " +
			"A summary carries 5 items per list; detail full a page per list; list pages one list, continued with nextCursor.",
	}, s.fleetRelated)
}

type fleetRelatedInput struct {
	Kind     string `query:"kind" required:"true" enum:"service,target,owner,domain,offering,external,environment" doc:"Entity kind"`
	Key      string `query:"key" required:"true" doc:"Canonical entity key"`
	List     string `query:"list" enum:"consumers,dependencies,offerings,environments,pendingChanges,sources,attention,services,users" doc:"Page this one related list alone"`
	Cursor   string `query:"cursor" doc:"nextCursor of an earlier page of the same list; it answers while the snapshot holds the same content"`
	PageSize int    `query:"pageSize" minimum:"0" doc:"Items per page with list or detail full (0 = 50, at most 500)"`
	Detail   string `query:"detail" enum:"summary,full" doc:"summary (the default) carries 5 items per list; full carries a page per list"`
}

// ProductRelated is an entity's related entities, with the cursor of the
// next page of the list asked for.
type ProductRelated struct {
	fleet.Related
	NextCursor string `json:"nextCursor,omitempty" doc:"The cursor of the next page of the list asked for; absent on its last page"`
}

type fleetRelatedOutput struct{ Body *ProductRelated }

func (s *Server) fleetRelated(ctx context.Context, in *fleetRelatedInput) (*fleetRelatedOutput, error) {
	whole, err := s.opts.Fleet(ctx)
	q := whole
	if err == nil {
		q, err = s.view(ctx, whole)
	}
	if err != nil {
		return nil, huma.Error503ServiceUnavailable("fleet snapshot unavailable", err)
	}
	// The cursor pins the content of the whole snapshot, never the view's.
	base, digest := whole.ContentID(), fleet.QueryDigest(map[string]string{"kind": in.Kind, "key": in.Key, "list": in.List})
	rq := fleet.RelatedQuery{Kind: fleet.EntityKind(in.Kind), Key: in.Key, List: in.List, Full: in.Detail == "full"}
	if rq.Limit, err = fleet.PageSize(in.PageSize); err == nil && in.Cursor != "" {
		rq.Offset, err = fleet.DecodeCursor(in.Cursor, base, digest)
	}
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error(), err)
	}
	res, err := q.Related(rq)
	if err != nil {
		return nil, productQueryError(err)
	}
	out := &ProductRelated{Related: *res}
	if next := res.Lists[in.List].NextOffset; in.List != "" && next > 0 {
		out.NextCursor = fleet.EncodeCursor(base, next, digest)
	}
	return &fleetRelatedOutput{Body: out}, nil
}
