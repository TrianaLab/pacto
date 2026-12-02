package envoffering

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

func TestProducesReadsCapability(t *testing.T) {
	for _, tc := range []struct {
		caps []contract.Capability
		want bool
	}{
		{nil, false},
		{[]contract.Capability{{Type: contract.CapabilityExtension, Ref: "example.com/other"}}, false},
		{[]contract.Capability{{Type: contract.CapabilityHealth}, {Type: contract.CapabilityExtension, Ref: Capability}}, true},
	} {
		if got := Produces(&contract.Contract{Capabilities: tc.caps}); got != tc.want {
			t.Errorf("%+v: %v", tc.caps, got)
		}
	}
	if Produces(nil) {
		t.Error("a nil contract produces a cluster")
	}
}

// statusSchema is the status schema of a composite whose cluster fields
// are typed by types (uid, oidcIssuer, memberKeyID; "" leaves one out).
func statusSchema(types ...string) map[string]any {
	props := map[string]any{}
	for i, f := range []string{"uid", "oidcIssuer", "memberKeyID"} {
		if types[i] != "" {
			props[f] = map[string]any{"type": types[i]}
		}
	}
	return map[string]any{"type": "object", "properties": map[string]any{"cluster": map[string]any{"type": "object", "properties": props}}}
}

func TestCheckInterfaceListsMissingPaths(t *testing.T) {
	if got := CheckInterface(statusSchema("string", "string", "string"), []string{"kubeconfig"}); len(got) != 0 {
		t.Fatalf("complete interface lacks %v", got)
	}
	got := CheckInterface(statusSchema("string", "", "integer"), []string{"kubeconfig"})
	if !slices.Equal(got, []string{InterfaceV1.Issuer, InterfaceV1.MemberKey}) {
		t.Fatalf("%v", got)
	}
	if got := CheckInterface(nil, nil); len(got) != 4 {
		t.Fatalf("nothing declared lacks %v", got)
	}
}

func TestCheckInterfaceNeedsKubeconfigKey(t *testing.T) {
	got := CheckInterface(statusSchema("string", "string", "string"), []string{"server"})
	if !slices.Equal(got, []string{"connection secret key kubeconfig"}) {
		t.Fatalf("%v", got)
	}
}

func TestCheckBundleReadsInterfaceFiles(t *testing.T) {
	status, _ := json.Marshal(statusSchema("string", "string", "string"))
	if got := CheckBundle(fstest.MapFS{StatusSchemaFile: {Data: status}, ConnectionKeysFile: {Data: []byte(`["kubeconfig"]`)}}); len(got) != 0 {
		t.Fatalf("%v", got)
	}
	if got := CheckBundle(fstest.MapFS{StatusSchemaFile: {Data: []byte("{")}}); len(got) != 4 {
		t.Fatalf("%v", got)
	}
}

// targetSchema is a configuration schema whose target parameter is marked
// with mark and enum, beside an unmarked size.
func targetSchema(mark, enum any) map[string]any {
	target := map[string]any{"type": "string", KeywordProviderConfig: mark}
	if enum != nil {
		target["enum"] = enum
	}
	return map[string]any{"type": "object", "properties": map[string]any{
		"size":      map[string]any{"type": "integer"},
		"placement": map[string]any{"type": "object", "properties": map[string]any{"target": target}},
	}}
}

func TestTargetParametersReadEnum(t *testing.T) {
	mark := map[string]any{"apiVersion": "example.io/v1beta1", "kind": "ProviderConfig"}
	got, err := TargetParameters(targetSchema(mark, []any{"prod-eu", "staging"}))
	want := []Target{
		{Parameter: "placement.target", Name: "prod-eu", APIVersion: "example.io/v1beta1", Kind: "ProviderConfig"},
		{Parameter: "placement.target", Name: "staging", APIVersion: "example.io/v1beta1", Kind: "ProviderConfig"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := TargetParameters(map[string]any{"type": "object"}); err != nil || len(got) != 0 {
		t.Fatalf("an unmarked schema has targets %+v %v", got, err)
	}
}

func TestTargetParameterWithoutEnumIsOpen(t *testing.T) {
	mark := map[string]any{"apiVersion": "example.io/v1beta1", "kind": "ProviderConfig"}
	for name, schema := range map[string]map[string]any{
		"no enum":         targetSchema(mark, nil),
		"no kind":         targetSchema(map[string]any{"apiVersion": "example.io/v1beta1"}, []any{"a"}),
		"mark not object": targetSchema("ProviderConfig", []any{"a"}),
		"number value":    targetSchema(mark, []any{"a", 3}),
		"empty value":     targetSchema(mark, []any{""}),
	} {
		got, err := TargetParameters(schema)
		if err == nil || len(got) != 0 || !strings.HasPrefix(err.Error(), "placement.target: ") {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
}
