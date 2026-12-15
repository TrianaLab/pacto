package validation

import (
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// claiming is a contract of offering (a plain service when "") with a
// configuration db that refs a postgresql offering.
func claiming(offering string) *contract.Contract {
	return &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "app-db", Version: "1.0.0", Offering: offering},
		Configurations: []contract.Configuration{{Name: "local", Schema: "s.json"}, {Name: "db", Ref: "oci://reg.io/acme/postgresql:1.0.0"}}}
}

func TestOfferingWithRefConfigurationIsRefused(t *testing.T) {
	got := OfferingClaimRefusals(claiming("app-db"))
	if len(got) != 1 || got[0].Code != refusal.OfferingClaimsDirectly || got[0].Path != "configurations[1].ref" {
		t.Fatalf("%+v", got)
	}
	r := OfferingSchemaRules(claiming("app-db"), fstest.MapFS{"s.json": {Data: []byte(`{"type":"object","additionalProperties":false}`)}})
	if len(errorsWith(r, string(refusal.OfferingClaimsDirectly))) != 1 {
		t.Fatalf("%+v", r.Errors)
	}
}

func TestServiceWithRefConfigurationIsNotRefused(t *testing.T) {
	if got := OfferingClaimRefusals(claiming("")); got != nil {
		t.Fatalf("%+v", got)
	}
}
