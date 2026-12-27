package dashboard

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// fieldCheckInput is one value and the field rule that judges it.
type fieldCheckInput struct {
	Body struct {
		Rule  validation.FieldRule `json:"rule" enum:"name,reason,selector" doc:"The field rule: name (a Kubernetes name), reason (the reason a record keeps) or selector (a cluster label selector, label=value)"`
		What  string               `json:"what" maxLength:"200" doc:"What the value names (a cluster, an environment) or what the reason answers (why you reject it)"`
		Value string               `json:"value" maxLength:"4096" doc:"The value as typed"`
		Path  string               `json:"path,omitempty" maxLength:"200" doc:"The field the refusal names; value when empty"`
	}
}

// FieldCheck is a field rule's verdict: none when the value holds.
type FieldCheck struct {
	Refusals []refusal.Refusal `json:"refusals" doc:"The rule's refusal of the value, at the path the request names; empty when it holds"`
}

type fieldCheckOutput struct{ Body FieldCheck }

// registerFieldCheck serves the field rules (pkg/validation CheckField), the
// same rules every write applies, so a form says a refusal as the value is
// typed and never keeps a copy of the rule (R15-forms).
func (s *Server) registerFieldCheck(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "field-check", Method: http.MethodPost, Path: "/api/field-check", Tags: []string{"Blocks"},
		Summary:     "Check one value by a field rule",
		Description: "Judges one value by the field rule every write applies to it (a name, a reason): its refusal with its code, or none. Writes nothing.",
	}, func(_ context.Context, in *fieldCheckInput) (*fieldCheckOutput, error) {
		path := in.Body.Path
		if path == "" {
			path = "value"
		}
		return &fieldCheckOutput{Body: FieldCheck{Refusals: append([]refusal.Refusal{}, validation.CheckField(in.Body.Rule, path, in.Body.What, in.Body.Value)...)}}, nil
	})
}
