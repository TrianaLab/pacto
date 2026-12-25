package validation

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestCheckConnectionEnv: a configuration's env may map only a key its
// offering gives the workload, each to a name no other key is read as: the
// interface's keys for a claim of an interface or of an implementing
// offering, the producers file's for another offering (keyMap keys too),
// none for a contract that is no offering. A ref whose keys Pacto cannot
// read reports nothing.
func TestCheckConnectionEnv(t *testing.T) {
	iface := &contract.Contract{Interface: &contract.CanonicalInterface{Outputs: contract.InterfaceOutputs{Keys: []string{"uri", "password"}}}}
	plain := &contract.Contract{}
	offering := func(file string) ResolvedConfigRef {
		fsys := fstest.MapFS{}
		if file != "" {
			fsys["producers.yaml"] = &fstest.MapFile{Data: []byte(file)}
		}
		return ResolvedConfigRef{Provider: plain, Offering: plain, OfferingFS: fsys}
	}
	for _, tc := range []struct {
		name string
		env  map[string]string
		r    ResolvedConfigRef
		want string
	}{
		{"no env", nil, ResolvedConfigRef{Provider: iface}, ""},
		{"interface", map[string]string{"uri": "DB_URL", "password": "password"}, ResolvedConfigRef{Provider: iface}, ""},
		{"unknown key", map[string]string{"host": "DB_HOST"}, ResolvedConfigRef{Provider: iface}, "E:ConnectionEnvInvalid@configurations[0].env.host"},
		{"taken name", map[string]string{"uri": "password"}, ResolvedConfigRef{Provider: iface}, "E:ConnectionEnvInvalid@configurations[0].env.uri"},
		{"implementing", map[string]string{"uri": "DB_URL"}, ResolvedConfigRef{Provider: plain, Interface: &adapterkit.Bundle{Contract: iface}}, ""},
		{"interface unread", map[string]string{"x": "X"}, ResolvedConfigRef{Provider: plain, Adapters: &OfferingAdapters{}}, ""},
		{"unresolved", map[string]string{"x": "X"}, ResolvedConfigRef{}, ""},
		{"no offering", map[string]string{"x": "X"}, ResolvedConfigRef{Provider: plain}, "E:ConnectionEnvInvalid@configurations[0].env.x"},
		{"keyMap key", map[string]string{"user": "DB_USER"}, offering("outputs: {keys: [host], keyMap: {user: username}}\n"), ""},
		{"no producers", map[string]string{"x": "X"}, offering(""), "E:ConnectionEnvInvalid@configurations[0].env.x"},
		{"bad producers", map[string]string{"x": "X"}, offering("outputs: [\n"), ""},
	} {
		var res ValidationResult
		checkConnectionEnv(&res, "configurations[0].env", contract.Configuration{Name: "db", Env: tc.env}, tc.r)
		if got := findingCodes(res); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestConnectionEnvNeeds26: a 2.5 contract whose configuration declares env
// reads NEEDS_PACTO_2_6 at the key; in 2.6 the schema takes valid names
// beside a ref and refuses an invalid name or env beside a schema.
func TestConnectionEnvNeeds26(t *testing.T) {
	data := func(version string, cfg map[string]any) map[string]any {
		return map[string]any{"pactoVersion": version, "service": map[string]any{"name": "svc", "version": "1.0.0"}, "configurations": []any{cfg}}
	}
	ref := func(env map[string]any) map[string]any {
		return map[string]any{"name": "db", "ref": "oci://r/pg:1.0.0", "required": true, "env": env}
	}
	codes := func(d map[string]any) string {
		var out []string
		for _, e := range ValidateStructural(d).Errors {
			out = append(out, e.Code+" "+e.Path)
		}
		return strings.Join(out, ",")
	}
	if got := codes(data("2.5", ref(map[string]any{"uri": "DB_URL"}))); got != "NEEDS_PACTO_2_6 configurations.0.env" {
		t.Fatalf("2.5: %s", got)
	}
	if got := codes(data("2.6", ref(map[string]any{"uri": "DB_URL"}))); got != "" {
		t.Fatalf("2.6: %s", got)
	}
	if got := codes(data("2.6", ref(map[string]any{"uri": "1-bad"}))); got == "" {
		t.Fatal("an invalid name passed")
	}
	if got := codes(data("2.6", map[string]any{"name": "db", "schema": "s.json", "required": true, "env": map[string]any{"uri": "DB_URL"}})); got == "" {
		t.Fatal("env beside a schema passed")
	}
}
