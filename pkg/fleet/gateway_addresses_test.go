package fleet_test

import (
	"maps"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestGatewayAddresses (root review 18, item 3): the one change that creates
// a combined service carries what the builder writes for one service: a
// block that sends through a gateway and names no host answers at the new
// service's address there in each environment the change declares, its
// first environment's once and each environment's in its values file; a host
// the change sets, once or for an environment, is kept, and an edit that
// declares no environment is answered as it is.
func TestGatewayAddresses(t *testing.T) {
	q := fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalPrerequisites(t)))
	prod := q.GatewayFit("pay", "edge", []string{"prod"}, nil).Addresses[0].Host
	if prod == "" {
		t.Fatal("edge answers pay at no address in prod")
	}
	route := func(name string, values map[string]any) any {
		return map[string]any{"name": name, "ref": "http-route", "values": values}
	}
	set := map[string]any{
		"add_environments":       []any{map[string]any{"name": "prod", "file": "environments/prod.yaml"}, map[string]any{"name": "dev", "file": "environments/dev.yaml"}},
		"set_environment_values": []any{map[string]any{"environment": "dev", "configuration": "web", "values": map[string]any{"host": "typed.dev.io"}}},
		"add_configuration_refs": []any{route("web", map[string]any{"gateway": "edge"}), route("own", map[string]any{"gateway": "edge", "host": "mine.io"}), map[string]any{"name": "db", "ref": "postgresql"}},
	}
	got, r := q.GatewayAddresses("pay", set)
	if r != nil {
		t.Fatal(r)
	}
	cfgs := got["add_configuration_refs"].([]any)
	if h := cfgs[0].(map[string]any)["values"].(map[string]any)["host"]; h != prod {
		t.Errorf("web host %v, want %s", h, prod)
	}
	if !reflect.DeepEqual(cfgs[1:], set["add_configuration_refs"].([]any)[1:]) {
		t.Errorf("a typed host or a block with no gateway changed: %+v", cfgs[1:])
	}
	want := []any{set["set_environment_values"].([]any)[0], map[string]any{"environment": "prod", "configuration": "web", "values": map[string]any{"host": prod}}}
	if !reflect.DeepEqual(got["set_environment_values"], want) {
		t.Errorf("environment values %+v", got["set_environment_values"])
	}
	if _, has := set["add_configuration_refs"].([]any)[0].(map[string]any)["values"].(map[string]any)["host"]; has {
		t.Error("the edit given was changed")
	}
	none := map[string]any{"add_configuration_refs": []any{route("web", map[string]any{"gateway": "edge"})}}
	if got, _ := q.GatewayAddresses("pay", none); !reflect.DeepEqual(got, none) {
		t.Error("an edit that declares no environment changed")
	}
	unread := map[string]any{"add_environments": []any{map[string]any{"name": "prod"}}, "add_configuration_refs": []any{route("web", map[string]any{"gateway": "gone"})}}
	if got, r := q.GatewayAddresses("pay", unread); got["set_environment_values"] != nil || r != nil {
		t.Errorf("an unread gateway gave an address or a refusal: %+v %v", got, r)
	}
}

// TestGatewayAddressesRefuseNoAddress (decision 2.4): a gateway Pacto read
// that serves no domain where the change routes a block gives it no address
// there, a field refusal at the block's host; a host typed for that
// environment is the address, and nothing is refused.
func TestGatewayAddressesRefuseNoAddress(t *testing.T) {
	col := testutil.CanonicalPrerequisites(t)
	// bare: a gateway whose certificate names one host, so it serves no base domain anywhere
	yml := "pactoVersion: \"2.6\"\nservice: {name: bare, version: 1.0.0, owner: {team: edge}}\nconfigurations:\n" +
		"  - {name: bare-tls, required: true, ref: \"oci://registry.acme.io/certificate@sha256:" + strings.Repeat("c", 64) + "\", values: {host: bare.acme.io, issuer: letsencrypt}}\n"
	c, err := contract.Parse(strings.NewReader(yml))
	if err != nil {
		t.Fatal(err)
	}
	at, digest := time.Now(), "sha256:"+strings.Repeat("d", 64)
	ref := "oci://registry.acme.io/bare@" + digest
	col.Revisions = append(col.Revisions, fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, RawYAML: []byte(yml), FS: fstest.MapFS{"pacto.yaml": {Data: []byte(yml)}}},
		Domain: "registry.acme.io", RequestedRef: ref, ResolvedRef: ref, Digest: digest, FetchedAt: &at})
	q := fleet.NewQuery(testutil.BuildCanonical(t, col))
	set := map[string]any{"add_environments": []any{map[string]any{"name": "prod"}},
		"add_configuration_refs": []any{map[string]any{"name": "web", "ref": "http-route", "values": map[string]any{"gateway": "bare"}}}}
	_, r := q.GatewayAddresses("pay", set)
	if r == nil || r.Code != refusal.ParameterRequired || r.Path != "configurations.web.values.host" || !strings.Contains(r.Message, "bare serves no domain in prod") {
		t.Fatalf("a route through bare, which serves no domain in prod: %+v", r)
	}
	typed := maps.Clone(set)
	typed["set_environment_values"] = []any{map[string]any{"environment": "prod", "configuration": "web", "values": map[string]any{"host": "web.acme.io"}}}
	if _, r := q.GatewayAddresses("pay", typed); r != nil {
		t.Errorf("a host typed for prod is refused: %v", r)
	}
}
