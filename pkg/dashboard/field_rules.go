package dashboard

import (
	"cmp"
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
		issuer := cmp.Or(in.Issuer, prereq.DefaultIssuer(in.Issuers, in.InCluster))
		return &hostSuggestionOutput{Body: HostSuggestion{Host: prereq.CertHost(in.Target, in.Service, in.OnService, issuer, in.Domains),
			Hosts:  prereq.CertHosts(in.Target, in.Service, in.OnService, issuer, in.Domains, in.Environments),
			Issuer: prereq.DefaultIssuer(in.Issuers, in.InCluster), Issuers: prereq.IssuersOf(in.Issuers)}}, nil
	})
}

type hostSuggestionInput struct {
	Target    string   `query:"target" maxLength:"253" doc:"The block the certificate goes on, by name: the service itself with onService; with none, no host is suggested"`
	Service   string   `query:"service" maxLength:"253" doc:"The service the block belongs to"`
	OnService bool     `query:"onService" doc:"The certificate goes on the service itself"`
	Issuer    string   `query:"issuer" maxLength:"253" doc:"The issuer that signs the certificate"`
	Domains   []string `query:"domains" maxItems:"100" doc:"The domains the installation allows hosts under, as the certificate offering's input schema lists them (comma-separated)"`
	Issuers   []string `query:"issuers" maxItems:"100" doc:"The issuers the installation allows, as the certificate offering's input schema lists them (comma-separated)"`
	InCluster bool     `query:"inCluster" doc:"The block is one the app reaches inside the cluster, so an internal issuer is picked"`
	// Environments: where the service runs, so each gets a host of its own (prereq.CertHosts)
	Environments []string `query:"environments" maxItems:"100" doc:"The environments the service runs in (comma-separated): each gets a host of its own, so two that share a cluster never ask for one host"`
}

// HostSuggestion is the host a certificate suggests, "" when none, the
// issuer it is given when none is picked and each allowed issuer in words.
type HostSuggestion struct {
	Host    string           `json:"host" doc:"The suggested host, signed by the issuer given or else the one picked; empty when Pacto suggests none"`
	Hosts   []prereq.Address `json:"hosts,omitempty" doc:"With two or more environments, the host suggested in each: distinct, so two that share a cluster never ask for one host"`
	Issuer  string           `json:"issuer" doc:"The issuer a certificate is given when none is picked (pkg/prereq DefaultIssuer); empty when none fits"`
	Issuers []prereq.Issuer  `json:"issuers" nullable:"false" doc:"Each allowed issuer: whether it signs certificates trusted only inside the platform, and what it is for"`
}

type hostSuggestionOutput struct{ Body HostSuggestion }
