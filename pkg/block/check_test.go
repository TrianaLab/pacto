package block

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// pgParams is an offering's closed parameters: a class enum, a tunable
// bounded size, a contract-tier engine, a required region and a writeOnly
// password.
const pgParams = `{"type":"object","additionalProperties":false,"required":["region"],"properties":{
  "class":{"type":"string","enum":["small","large"],"x-pacto-tier":"tunable"},
  "storageGi":{"type":"integer","minimum":10,"maximum":500,"x-pacto-tier":"tunable"},
  "engine":{"type":"string","enum":["postgres"]},
  "region":{"type":"string","x-pacto-tier":"tunable"},
  "password":{"type":"string","writeOnly":true}}}`

func pg(t *testing.T) Block {
	t.Helper()
	var doc schemax.Doc
	if err := json.Unmarshal([]byte(pgParams), &doc); err != nil {
		t.Fatal(err)
	}
	return Block{Kind: KindOffering, Name: "postgresql", Params: doc}
}

type got struct {
	code    refusal.Code
	path    string
	closest string
}

func run(in Input) []got {
	var out []got
	for _, r := range Check(context.Background(), in) {
		out = append(out, got{r.Code, r.Path, r.Closest})
	}
	return out
}

func TestCheckOneCodePerMistake(t *testing.T) {
	b := pg(t)
	region := map[string]any{"region": "eu"}
	with := func(kv ...any) map[string]any {
		m := map[string]any{"region": "eu"}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	all := Facts{Consumable: []string{"postgresql"}, Read: true}
	for _, tc := range []struct {
		name string
		in   Input
		want got
	}{
		{"out of range inline", Input{Values: with("storageGi", 501)}, got{refusal.ParameterOutOfRange, "values.storageGi", "500"}},
		{"out of range per environment", Input{Values: region, Environments: map[string]map[string]any{"production": {"storageGi": 501}}},
			got{refusal.ParameterOutOfRange, "environments[production].values.storageGi", "500"}},
		{"unknown key", Input{Values: with("storegeGi", 20)}, got{refusal.ParameterNotDeclared, "values.storegeGi", "storageGi"}},
		{"class not offered", Input{Values: with("class", "xl")}, got{refusal.ClassNotOffered, "values.class", "small"}},
		{"contract field per environment", Input{Values: region, Environments: map[string]map[string]any{"production": {"engine": "postgres"}}},
			got{refusal.TierNotTunable, "environments[production].values.engine", ""}},
		{"missing required", Input{Values: map[string]any{}}, got{refusal.ParameterRequired, "values.region", ""}},
		{"inline writeOnly", Input{Values: with("password", "hunter2")}, got{refusal.ParameterSensitive, "values.password", ""}},
		{"not accepted", Input{Values: region, Facts: Facts{Consumable: []string{"redis"}, Read: true}}, got{refusal.OfferingNotAccepted, "offerings[postgresql]", ""}},
		{"partial list", Input{Values: region, Facts: Facts{Consumable: []string{"redis"}}}, got{refusal.OfferingAcceptanceUnknown, "offerings[postgresql]", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.in.Block = b
			if tc.in.Facts.Consumable == nil {
				tc.in.Facts = all
			}
			if g := run(tc.in); len(g) != 1 || g[0] != tc.want {
				t.Fatalf("got %+v, want %+v", g, tc.want)
			}
		})
	}
	if g := run(Input{Block: b, Values: with("class", "large", "storageGi", 100), Facts: all}); g != nil {
		t.Fatalf("valid values refused: %+v", g)
	}
}

// TestInlineAndEnvironmentSameCode: a value outside the parameters gets the
// same code whether it is set once or per environment.
func TestInlineAndEnvironmentSameCode(t *testing.T) {
	b := pg(t)
	inline := run(Input{Block: b, Values: map[string]any{"region": "eu", "class": "xl"}})
	env := run(Input{Block: b, Values: map[string]any{"region": "eu"}, Environments: map[string]map[string]any{"prod": {"class": "xl"}}})
	if len(inline) != 1 || len(env) != 1 || inline[0].code != env[0].code || inline[0].code != refusal.ClassNotOffered {
		t.Fatalf("inline %+v, environment %+v", inline, env)
	}
}

// TestFactsUnreadAreUnknown: a rule that needs a fact the read missed
// answers its Unknown code, never a pass; one the facts name passes.
func TestFactsUnreadAreUnknown(t *testing.T) {
	b := pg(t)
	values := map[string]any{"region": "eu"}
	if g := run(Input{Block: b, Values: values, Facts: Facts{Consumable: []string{}}}); len(g) != 1 || g[0].code != refusal.OfferingAcceptanceUnknown {
		t.Fatalf("got %+v", g)
	}
	if g := run(Input{Block: b, Values: values, Facts: Facts{Consumable: []string{"postgresql"}}}); g != nil {
		t.Fatalf("a listed offering refused on a partial read: %+v", g)
	}
}

// TestCheckOpenSchema: a block whose parameters are not closed refuses
// every value with OfferingSchemaOpen.
func TestCheckOpenSchema(t *testing.T) {
	b := Block{Name: "x", Params: schemax.Doc{"type": "object"}}
	if g := run(Input{Block: b, Values: map[string]any{"a": 1}}); len(g) != 1 || g[0].code != refusal.OfferingSchemaOpen || g[0].path != "values" {
		t.Fatalf("got %+v", g)
	}
}

// TestCheckOfferingValuesAppliesRules: Check applies the keyword rules
// with the facts' allowed lists and the input's refs; a rule it cannot
// judge is a note Checked returns beside the refusals, never a refusal.
func TestCheckOfferingValuesAppliesRules(t *testing.T) {
	var doc schemax.Doc
	if err := json.Unmarshal([]byte(`{"type":"object","additionalProperties":false,"properties":{
"host":{"type":"string","x-pacto-allowed":"domains"},"certificate":{"type":"string","x-pacto-dependency":"certificate"}}}`), &doc); err != nil {
		t.Fatal(err)
	}
	b := Block{Kind: KindOffering, Name: "http-route", Params: doc}
	values := map[string]any{"host": "x.example.com", "certificate": "cert"}
	in := Input{Block: b, Values: values, Facts: Facts{Allowed: &validation.AllowedLists{Domains: []string{"apps.acme.io"}}}}
	refused, notes := Checked(context.Background(), in)
	if len(refused) != 1 || refused[0].Code != refusal.HostNotAllowed || refused[0].Path != "values.host" ||
		len(notes) != 1 || notes[0].Code != refusal.DependencyOfferingUnchecked || notes[0].Path != "values.certificate" || notes[0].Next == "" {
		t.Fatalf("%+v %+v", refused, notes)
	}
	in.Facts.Allowed = nil
	in.Refs = validation.ConfigRefs{"cert": {Offering: &contract.Contract{Service: contract.Service{Offering: "certificate"}}}}
	refused, notes = Checked(context.Background(), in)
	if len(refused) != 0 || len(notes) != 1 || notes[0].Code != refusal.AllowedListUnchecked {
		t.Fatalf("%+v %+v", refused, notes)
	}
	if got := Check(context.Background(), in); got != nil {
		t.Fatalf("Check returned a note: %+v", got)
	}
}

// TestCheckTwoCodedRules: a schema carries two coded rules under an allOf
// of if/then members; each violation gets its rule's code and an
// environment may still set a tunable field.
func TestCheckTwoCodedRules(t *testing.T) {
	var doc schemax.Doc
	if err := json.Unmarshal([]byte(`{"type":"object","additionalProperties":false,"properties":{
"visibility":{"enum":["public","internal"]},"tls":{"type":"string"},"issuer":{"type":"string"},
"path":{"type":"string","maxLength":64,"x-pacto-tier":"tunable"}},
"allOf":[{"if":{"properties":{"visibility":{"const":"public"}},"required":["visibility"]},"then":{"required":["tls"],"x-pacto-refusal":"PublicRouteWithoutTLS"}},
{"if":{"required":["tls"]},"then":{"required":["issuer"],"x-pacto-refusal":"IssuerNotAllowed"}}]}`), &doc); err != nil {
		t.Fatal(err)
	}
	b := Block{Kind: KindOffering, Name: "http-route", Params: doc}
	g := run(Input{Block: b, Values: map[string]any{"visibility": "public"}, Environments: map[string]map[string]any{"prod": {"path": "/x"}}})
	if len(g) != 1 || g[0].code != refusal.PublicRouteWithoutTLS {
		t.Fatalf("got %+v", g)
	}
	if g := run(Input{Block: b, Values: map[string]any{"visibility": "public", "tls": "cert"}}); len(g) != 1 || g[0].code != refusal.IssuerNotAllowed {
		t.Fatalf("got %+v", g)
	}
}
