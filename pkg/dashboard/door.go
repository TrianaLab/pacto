package dashboard

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/door"
)

type doorInput struct {
	Where  string  `query:"where" maxLength:"32" doc:"Where you want to run: laptop, free-cloud or credits; empty answers every one"`
	Budget float64 `query:"budget" doc:"The monthly budget in USD, 0 or more; 0 when left out"`
}

type doorOutput struct{ Body []door.Answer }

// registerDoorOperation registers GET /api/door, the answer to "I have
// nothing yet" that pacto bootstrap and pacto_capabilities give too.
func (s *Server) registerDoorOperation(api huma.API) {
	recipes := s.opts.Recipes
	if recipes == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "door", Method: http.MethodGet, Path: "/api/door", Tags: []string{"Installation"},
		Summary:     "Start from nothing",
		Description: "Where you want to run and a monthly budget give the rung, the recipe, the monthly estimate, the risks and one primary action for each way in, the primary first. An unknown cost is a cost: a target whose estimate passes the budget, or is unknown, is left out.",
	}, func(ctx context.Context, in *doorInput) (*doorOutput, error) {
		out, err := door.Answers(door.Where(in.Where), in.Budget, door.Currency, func() ([]block.Block, error) { return recipes(ctx) }, time.Now())
		if err != nil {
			return nil, blockError(err)
		}
		return &doorOutput{Body: out}, nil
	})
}
