package dashboard

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/prereq"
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
	huma.Register(api, huma.Operation{
		OperationID: "block-host-suggestion", Method: http.MethodGet, Path: "/api/block/host-suggestion", Tags: []string{"Blocks"},
		Summary:     "Suggest a certificate's host",
		Description: "The host a certificate on a block suggests (pkg/prereq CertHost): for an issuer trusted only inside the platform, the name the app reaches the block by inside the cluster; else the block under the first allowed domain named outright, under the service by the host rule, or alone when the certificate is on the service itself. Empty when neither holds. The plan judges the host it is given by the one host rule. Writes nothing.",
	}, func(_ context.Context, in *hostSuggestionInput) (*hostSuggestionOutput, error) {
		return &hostSuggestionOutput{Body: HostSuggestion{Host: prereq.CertHost(in.Target, in.Service, in.OnService, in.Issuer, in.Domains)}}, nil
	})
}

type hostSuggestionInput struct {
	Target    string   `query:"target" required:"true" minLength:"1" maxLength:"253" doc:"The block the certificate goes on, by name: the service itself with onService"`
	Service   string   `query:"service" maxLength:"253" doc:"The service the block belongs to"`
	OnService bool     `query:"onService" doc:"The certificate goes on the service itself"`
	Issuer    string   `query:"issuer" maxLength:"253" doc:"The issuer that signs the certificate"`
	Domains   []string `query:"domains" maxItems:"100" doc:"The domains the installation allows hosts under, as the certificate offering's input schema lists them (comma-separated)"`
}

// HostSuggestion is the host a certificate suggests, "" when none.
type HostSuggestion struct {
	Host string `json:"host" doc:"The suggested host; empty when Pacto suggests none"`
}

type hostSuggestionOutput struct{ Body HostSuggestion }
