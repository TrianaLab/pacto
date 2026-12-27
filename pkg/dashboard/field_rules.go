package dashboard

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// FieldRules are the bounds the field rules state (pkg/validation,
// pkg/k8sname, pkg/delivery) and what each source type's schema says of its
// fields: a form states them as native hints (a schema pattern, a maxlength,
// a date picker's last day, a field's label) from this answer, never from
// numbers or words of its own; the verdict on a value is always the
// server's (POST /api/field-check, the plan checks) (R15-forms).
type FieldRules struct {
	NamePattern   string                                  `json:"namePattern" doc:"The shape of a Kubernetes name, as a regular expression"`
	NameMax       int                                     `json:"nameMax" doc:"The most characters a Kubernetes name has"`
	ReasonMax     int                                     `json:"reasonMax" doc:"The most characters a reason a record keeps has"`
	ExceptionDays int                                     `json:"exceptionDays" doc:"The most days ahead a vulnerability exception expires"`
	Rules         []validation.FieldRule                  `json:"rules" doc:"Every field rule POST /api/field-check judges by, in order"`
	SourceFields  map[string]map[string]block.SourceField `json:"sourceFields" doc:"For every source type, the label and shape its schema gives each of its fields: the words every refusal about the field names it by"`
}

type fieldRulesOutput struct{ Body FieldRules }

// registerFieldRules serves the field rules' bounds and the source types'
// field labels, so no client keeps a copy of either.
func (s *Server) registerFieldRules(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "field-rules", Method: http.MethodGet, Path: "/api/field-rules", Tags: []string{"Blocks"},
		Summary:     "Read the field rules' bounds",
		Description: "The bounds every field rule states (a name's shape and length, a reason's length, how far ahead an exception expires) and the label each source type's schema gives its fields. Writes nothing.",
	}, func(context.Context, *struct{}) (*fieldRulesOutput, error) {
		return &fieldRulesOutput{Body: FieldRules{
			NamePattern: k8sname.LabelPattern, NameMax: k8sname.MaxLabel, ReasonMax: validation.MaxReason,
			ExceptionDays: delivery.MaxExceptionDays, Rules: validation.FieldRules, SourceFields: block.SourceFields(),
		}}, nil
	})
}
