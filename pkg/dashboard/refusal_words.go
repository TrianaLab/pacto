package dashboard

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// RefusalWords are the words a person reads for each refusal code that has
// its own (refusal.Persons): the dashboard draws every refusal's cause and
// next step from this answer, never from a table of its own; MCP serves the
// same words in pacto://refusals (R15-fields).
type RefusalWords struct {
	Codes []refusal.Person `json:"codes" doc:"Per refusal code with words of its own: the cause in plain words, the next step a person takes in the dashboard ({field} is the field the refusal's path names), where that step leads and whether it refuses the person's role. Any other code reads by its refusal's message"`
}

type refusalWordsOutput struct{ Body RefusalWords }

// registerRefusalWords serves the person's words of the refusal catalog.
func (s *Server) registerRefusalWords(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "refusal-words", Method: http.MethodGet, Path: "/api/refusal-words", Tags: []string{"Blocks"},
		Summary:     "Read the words a person reads for each refusal",
		Description: "Per refusal code with words of its own, the cause and the next step a person takes in the dashboard, as pacto://refusals serves them over MCP. Writes nothing.",
	}, func(context.Context, *struct{}) (*refusalWordsOutput, error) {
		return &refusalWordsOutput{Body: RefusalWords{Codes: refusal.Persons()}}, nil
	})
}
