package dashboard

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

type adoptionsInput struct {
	Namespace string `query:"namespace" maxLength:"63" doc:"Only the objects of this namespace; every namespace you may list when empty"`
	Offset    int    `query:"offset" minimum:"0" doc:"The first object of the page"`
	Limit     int    `query:"limit" minimum:"0" maximum:"200" doc:"Objects per page (0 = 50)"`
}

// AdoptionPage is one page of the declared objects you may list.
type AdoptionPage struct {
	delivery.AdoptionList
	Total      int `json:"total" doc:"How many objects you may list declare a step"`
	Offset     int `json:"offset"`
	NextOffset int `json:"nextOffset,omitempty" doc:"The offset of the next page; absent on the last"`
}

type adoptionsOutput struct{ Body AdoptionPage }

// registerAdoptionOperations registers GET /api/delivery/adoptions on every
// Fleet host, whatever the delivery capability: the gate step needs no
// delivery. A host that reads no cluster answers an unknown, empty list.
func (s *Server) registerAdoptionOperations(api huma.API) {
	if s.opts.Fleet == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "delivery-adoptions", Method: http.MethodGet, Path: "/api/delivery/adoptions", Tags: []string{"Delivery"},
		Errors:  []int{http.StatusUnauthorized, http.StatusForbidden},
		Summary: "Declared adoptions",
		Description: "The Applications, Kustomizations and HelmReleases that declare a step (the impact gate or delivery from the signed OCI bundle), " +
			"each with the Stage and open Operation the operator placed beside it, the approval it waits for and how to revert. " +
			"Only the kinds and namespaces you may list: the others are named in unlisted and the answer is partial. It only reads.",
	}, s.adoptions)
}

func (s *Server) adoptions(ctx context.Context, in *adoptionsInput) (*adoptionsOutput, error) {
	l := &delivery.AdoptionList{Adoptions: []delivery.AdoptionRow{}, AsOf: time.Now().UTC().Format(time.RFC3339),
		Completeness: "unknown", Reason: "this dashboard reads no cluster, so it cannot tell which objects declare a step"}
	if s.opts.Adoptions != nil {
		var err error
		ns := in.Namespace
		if s.opts.DeliveryNamespace != "" {
			ns = s.opts.DeliveryNamespace // a scoped dashboard reads only its namespace
		}
		if l, err = s.opts.Adoptions(requestFrom(ctx), ns); err != nil {
			return nil, err
		}
	}
	limit := in.Limit
	if limit == 0 {
		limit = 50
	}
	out := &adoptionsOutput{Body: AdoptionPage{AdoptionList: *l, Total: len(l.Adoptions), Offset: in.Offset}}
	from := min(in.Offset, len(l.Adoptions))
	to := min(from+limit, len(l.Adoptions))
	out.Body.Adoptions = l.Adoptions[from:to]
	if to < len(l.Adoptions) {
		out.Body.NextOffset = to
	}
	return out, nil
}
