package contract

import (
	"strings"
	"testing"
	"testing/fstest"
)

// TestBindingsReadAndCheck: bindings.yaml reads into the Pacto resource's
// target and is checked against the contract it ships beside.
func TestBindingsReadAndCheck(t *testing.T) {
	if b, err := ReadBindings(fstest.MapFS{}); b != nil || err != nil {
		t.Fatalf("a bundle with no bindings.yaml reads %v, %v; want nil, nil", b, err)
	}
	raw := "service: pay\nworkload: {name: pay, kind: StatefulSet}\ninterfaces: [{interface: api, servicePort: \"8080\"}]\n" +
		"configurations: [{configuration: app, kind: ConfigMap, name: pay-config, key: config.yaml, format: yaml}]\n"
	b, err := ReadBindings(fstest.MapFS{BindingsFile: {Data: []byte(raw)}})
	if err != nil || b.Service != "pay" || b.Workload.Kind != "StatefulSet" || b.Interfaces[0].ServicePort != "8080" || b.Configurations[0].Name != "pay-config" {
		t.Fatalf("ReadBindings = %+v, %v", b, err)
	}
	c := &Contract{Interfaces: []Interface{{Name: "api"}}, Configurations: []Configuration{{Name: "app"}}}
	if err := b.Check(c); err != nil {
		t.Fatalf("Check: %v", err)
	}
	for name, tc := range map[string]struct {
		b    Bindings
		want string
	}{
		"unknown interface":     {Bindings{Interfaces: []InterfaceBinding{{Interface: "grpc", ServicePort: "9"}}}, "no interface"},
		"twice":                 {Bindings{Interfaces: []InterfaceBinding{{Interface: "api", ServicePort: "1"}, {Interface: "api", ServicePort: "2"}}}, "twice"},
		"no port":               {Bindings{Interfaces: []InterfaceBinding{{Interface: "api"}}}, "no servicePort"},
		"port out of range":     {Bindings{Interfaces: []InterfaceBinding{{Interface: "api", ServicePort: "70000"}}}, "not a port"},
		"unknown configuration": {Bindings{Configurations: []ConfigurationBinding{{Configuration: "db", Kind: "Secret", Name: "x"}}}, "no configuration"},
		"bad kind":              {Bindings{Configurations: []ConfigurationBinding{{Configuration: "app", Kind: "Volume", Name: "x"}}}, "not ConfigMap"},
		"no name":               {Bindings{Configurations: []ConfigurationBinding{{Configuration: "app", Kind: "Secret"}}}, "names no Secret"},
		"bad format":            {Bindings{Configurations: []ConfigurationBinding{{Configuration: "app", Kind: "Secret", Name: "x", Format: "toml"}}}, "not yaml or json"},
		"bad workload":          {Bindings{Workload: &WorkloadBinding{Name: "w", Kind: "Pod"}}, "workload"},
	} {
		if err := tc.b.Check(c); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Check = %v, want %q", name, err, tc.want)
		}
	}
}

// TestReadBindingsAndConfigurationEdges: a bindings file that cannot be read
// or parsed fails, and a configuration bound twice is refused.
func TestReadBindingsAndConfigurationEdges(t *testing.T) {
	if _, err := ReadBindings(fstest.MapFS{BindingsFile + "/inside": {}}); err == nil {
		t.Fatal("a bindings path that is a folder reads")
	}
	if _, err := ReadBindings(fstest.MapFS{BindingsFile: {Data: []byte("interfaces: [")}}); err == nil || !strings.Contains(err.Error(), BindingsFile) {
		t.Fatalf("a bindings file that does not parse = %v, want an error naming %s", err, BindingsFile)
	}
	b := Bindings{Configurations: []ConfigurationBinding{{Configuration: "c", Kind: "ConfigMap", Name: "x"}, {Configuration: "c", Kind: "ConfigMap", Name: "y"}}}
	if err := b.checkConfigurations(&Contract{Configurations: []Configuration{{Name: "c"}}}); err == nil || !strings.Contains(err.Error(), "bound twice") {
		t.Fatalf("bound twice: %v", err)
	}
}
