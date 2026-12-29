package fleet_test

import (
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/fleet"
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
	got := q.GatewayAddresses("pay", set)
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
	if !reflect.DeepEqual(q.GatewayAddresses("pay", none), none) {
		t.Error("an edit that declares no environment changed")
	}
	unread := map[string]any{"add_environments": []any{map[string]any{"name": "prod"}}, "add_configuration_refs": []any{route("web", map[string]any{"gateway": "gone"})}}
	if got := q.GatewayAddresses("pay", unread); got["set_environment_values"] != nil {
		t.Errorf("an unread gateway gave an address: %+v", got)
	}
}
