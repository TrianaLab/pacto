package app

import (
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// TestClaimShapeIsOne: what the create path writes is configurations[]
// {name, ref} plus each environment file's values, and nothing else: the
// created draft's picks and the provision plan read it through
// contract.ClaimsOf, to the same claim, and no other claim key
// (environmentValues, an offering on a dependency) is written (DM-13).
func TestClaimShapeIsOne(t *testing.T) {
	e := newCreateEnv(t, nil)
	_, d := e.plan(t, e.createReq(t, OfferingPick{Offering: "postgresql", Values: map[string]any{"storageGi": 100},
		Environments: map[string]map[string]any{"prod": {"storageGi": 200}}}))
	claims, err := contract.ClaimsOf(d.bundle.Contract, d.bundle.FS)
	ref := "oci://" + e.host + "/acme/postgresql:17.0.0"
	if err != nil || len(claims) != 1 || claims[0].Configuration != "database" || claims[0].Ref != ref ||
		fmt.Sprint(claims[0].Environments) != "map[prod:map[storageGi:200]]" || fmt.Sprint(claims[0].Values["storageGi"]) != "100" {
		t.Fatalf("%+v %v", claims, err)
	}
	picks, err := draftPicks(d.bundle, e.consumable(t))
	if err != nil || len(picks) != 1 || !reflect.DeepEqual(picks[0].Environments, claims[0].Environments) || fmt.Sprint(picks[0].Values["storageGi"]) != "100" {
		t.Fatalf("%+v %v", picks, err)
	}
	for _, f := range []string{"pacto.yaml", "environments/prod.yaml"} {
		raw, _ := fs.ReadFile(d.bundle.FS, f)
		if strings.Contains(string(raw), "environmentValues") || strings.Contains(string(raw), "offering:") {
			t.Fatalf("%s writes another claim shape:\n%s", f, raw)
		}
	}
	provisionReadsClaim(t, e, d.bundle)
}

// provisionReadsClaim: the provision plan reads the claim b holds: the
// prod values it sets move storageGi against a revision that set another
// value.
func provisionReadsClaim(t *testing.T, e *createEnv, b *contract.Bundle) {
	t.Helper()
	pg := validation.ResolvedConfigRef{Name: "database", Ref: e.host + "/acme/postgresql:17.0.0@sha256:" + strings.Repeat("a", 64),
		Offering:   &contract.Contract{Service: contract.Service{Name: "postgresql", Offering: "postgresql"}},
		ProviderFS: fstest.MapFS{"s.json": {Data: []byte(pgSchema)}}, SchemaPath: "s.json"}
	before := *b
	before.FS = fstest.MapFS{"environments/prod.yaml": {Data: []byte("database: {storageGi: 300}\n")}}
	rev := func(b *contract.Bundle, digest string) delivery.Revision {
		return delivery.Revision{Digest: digest, ContractRef: "r@" + digest, Bundle: b, ConfigRefs: validation.ConfigRefs{"database": pg}}
	}
	p := delivery.PlanProvision(delivery.ProvisionInput{Environment: "prod", Namespace: "team-billing", Service: delivery.ServiceRef{Name: "invoices"},
		From: rev(&before, "sha256:1"), To: rev(b, "sha256:2")})
	if len(p.Changes) != 1 || p.Changes[0].Configuration != "database" || !reflect.DeepEqual(p.Changes[0].Fields, []string{"storageGi"}) {
		t.Fatalf("%+v", p)
	}
}
