package validation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/finding"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const (
	cnpgRef = "reg.io/catalog/adapters/postgresql/cloudnativepg@sha256:1111111111111111111111111111111111111111111111111111111111111111"
	rdsRef  = "reg.io/catalog/adapters/postgresql/aws-rds@sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

func extSchema(props map[string]any) map[string]any {
	return map[string]any{"type": "object", "additionalProperties": false, "properties": props}
}

// pgAdapters is the postgresql offering of the spec: cloudnativepg by
// default, aws-rds in production with its platform values, and aws-rds
// serving only small and large.
func pgAdapters(prodValues map[string]any) OfferingAdapters {
	return OfferingAdapters{
		Binding: producer.Binding{Adapter: cnpgRef, Adapters: map[string]producer.AdapterBinding{"production": {Ref: rdsRef, Values: prodValues}}},
		ByRef: map[string]OfferingAdapter{
			cnpgRef: {Key: "cloudnativepg", Classes: []string{"large", "medium", "small"}, Ext: extSchema(map[string]any{
				"instances": map[string]any{"type": "integer", "minimum": 1, "maximum": 5, "x-pacto-tier": "tunable"}})},
			rdsRef: {Key: "awsRds", Classes: []string{"large", "small"}, Ext: extSchema(map[string]any{
				"instanceClass": map[string]any{"type": "string", "x-pacto-tier": "tunable"},
				"region":        map[string]any{"type": "string", "x-pacto-tier": "contract", "x-pacto-owner": "platform"},
				"tier":          map[string]any{"type": "string", "x-pacto-tier": "contract", "x-pacto-owner": "platform", "default": "bronze"}})},
		},
	}
}

type fieldCode struct {
	field string
	code  finding.Code
}

func fieldCodes(fs []OfferingValueRefusal) []fieldCode {
	out := make([]fieldCode, len(fs))
	for i, f := range fs {
		out[i] = fieldCode{f.Field, f.Code}
	}
	return out
}

// TestExtensionValueFindings is the D11 table: values judged per
// environment against core plus the adapter bound there.
func TestExtensionValueFindings(t *testing.T) {
	a := pgAdapters(map[string]any{"region": "eu-west-1"})
	ext := func(key string, v map[string]any) map[string]any {
		return map[string]any{"extensions": map[string]any{key: v}}
	}
	for name, tc := range map[string]struct {
		env    string
		values map[string]any
		want   []fieldCode
	}{
		"core only is valid everywhere":         {"staging", map[string]any{"class": "medium", "storageGi": 50}, nil},
		"core only in production":               {"production", map[string]any{"class": "small"}, nil},
		"unknown key":                           {"staging", ext("azure", map[string]any{"x": 1}), []fieldCode{{"values.extensions.azure", finding.CodeParameterNotDeclared}}},
		"bound key":                             {"staging", ext("cloudnativepg", map[string]any{"instances": 3}), nil},
		"bound key out of range":                {"staging", ext("cloudnativepg", map[string]any{"instances": 9}), []fieldCode{{"values.extensions.cloudnativepg.instances", finding.CodeParameterOutOfRange}}},
		"key bound elsewhere is dropped":        {"staging", ext("awsRds", map[string]any{"instanceClass": "db.r7g.2xlarge"}), []fieldCode{{"values.extensions.awsRds", finding.CodeExtensionNotApplied}}},
		"consumer sets a platform field":        {"production", ext("awsRds", map[string]any{"region": "us-east-1"}), []fieldCode{{"values.extensions.awsRds.region", finding.Code("ExtensionOwnerMismatch")}}},
		"undeclared extension field":            {"production", ext("awsRds", map[string]any{"color": "x"}), []fieldCode{{"values.extensions.awsRds.color", finding.CodeParameterNotDeclared}}},
		"class outside the adapter's classes":   {"production", map[string]any{"class": "medium"}, []fieldCode{{"values.class", finding.CodeClassNotOffered}}},
		"no environment checks every bound key": {"", ext("awsRds", map[string]any{"instanceClass": "db.r7g.2xlarge"}), nil},
		"no environment refuses an unknown key": {"", ext("azure", map[string]any{}), []fieldCode{{"values.extensions.azure", finding.CodeParameterNotDeclared}}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := fieldCodes(ExtensionValueFindings(a, tc.env, "values", tc.values)); !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// TestClassMovedOutOfTheCore: a consumer of a 2.0.0 core that no longer
// declares class gets ParameterNotDeclared, whose Next names the move.
func TestClassMovedOutOfTheCore(t *testing.T) {
	core := map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"quotaGi":    map[string]any{"type": "integer", "x-pacto-tier": "tunable", "default": 10},
		"extensions": map[string]any{"type": "object"}}}
	got := BlockFindings(core, map[string]any{"class": "seaweedfs"}, nil, nil, nil)
	if len(got) != 1 || got[0].Code != finding.CodeParameterNotDeclared || got[0].Field != "values.class" {
		t.Fatalf("%+v", got)
	}
	if e, _ := refusal.Lookup(refusal.ParameterNotDeclared); !strings.Contains(e.Next, "selects the adapter per environment") {
		t.Fatal(e.Next)
	}
}

// TestBindingValueFindings: the offering's platform values (D8).
func TestBindingValueFindings(t *testing.T) {
	codes := func(a OfferingAdapters, envs []string) []string {
		var out []string
		for _, r := range BindingValueFindings(a, envs) {
			out = append(out, string(r.Code)+"@"+r.Path)
		}
		return out
	}
	if got := codes(pgAdapters(map[string]any{"region": "eu-west-1"}), []string{"staging", "production"}); len(got) != 0 {
		t.Fatal(got)
	}
	if got := codes(pgAdapters(nil), []string{"staging", "production"}); !slices.Equal(got, []string{"ParameterRequired@adapters.production.values.region"}) {
		t.Fatal(got)
	}
	got := codes(pgAdapters(map[string]any{"region": "eu-west-1", "instanceClass": "db.x", "zone": "a"}), nil)
	if !slices.Equal(got, []string{"ExtensionOwnerMismatch@adapters.production.values.instanceClass", "ParameterNotDeclared@adapters.production.values.zone"}) {
		t.Fatal(got)
	}
	// The default adapter with a platform field: required at adapterValues.
	a := pgAdapters(nil)
	a.Binding = producer.Binding{Adapter: rdsRef}
	if got := codes(a, []string{"staging"}); !slices.Equal(got, []string{"ParameterRequired@adapterValues.region"}) {
		t.Fatal(got)
	}
	a.Binding.AdapterValues = map[string]any{"region": "eu-west-1"}
	if got := codes(a, []string{"staging"}); len(got) != 0 {
		t.Fatal(got)
	}
}

// TestCoreOnlyValuesValidEverywhere is the property: core-only values (each
// interface fixture, then every class at the bounds of every numeric core
// field) are valid in every environment of an offering whose adapters
// serve the whole core.
func TestCoreOnlyValuesValidEverywhere(t *testing.T) {
	dir := "../adapterkit/testdata/interface"
	var core map[string]any
	data, err := os.ReadFile(filepath.Join(dir, "configuration/provisioning.schema.json"))
	if err != nil || json.Unmarshal(data, &core) != nil {
		t.Fatal(err)
	}
	var sets []map[string]any
	fixtures, _ := filepath.Glob(filepath.Join(dir, "conformance/*.yaml"))
	for _, f := range fixtures {
		var v map[string]any
		raw, _ := os.ReadFile(f)
		if err := yaml.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		sets = append(sets, v)
	}
	props := core["properties"].(map[string]any)
	for _, class := range props["class"].(map[string]any)["enum"].([]any) {
		for name, n := range props {
			node := n.(map[string]any)
			for _, bound := range []string{"minimum", "maximum", "default"} {
				if v, ok := node[bound]; ok && node["type"] == "integer" {
					sets = append(sets, map[string]any{"class": class, name: v})
				}
			}
		}
	}
	a := pgAdapters(map[string]any{"region": "eu-west-1"})
	full := a.ByRef[rdsRef]
	full.Classes = []string{"large", "medium", "small"}
	a.ByRef[rdsRef] = full
	for _, values := range sets {
		if got := BlockFindings(core, values, nil, nil, nil); len(got) != 0 {
			t.Fatalf("%v: %v", values, fieldCodes(got))
		}
		for _, env := range []string{"", "staging", "production"} {
			if got := ExtensionValueFindings(a, env, "values", values); len(got) != 0 {
				t.Fatalf("%v in %q: %v", values, env, fieldCodes(got))
			}
		}
	}
	if len(sets) < 4 {
		t.Fatalf("only %d value sets", len(sets))
	}
}

const (
	ifaceRef        = "oci://r/catalog/interfaces/postgresql@sha256:4444444444444444444444444444444444444444444444444444444444444444"
	implOfferingRef = "oci://r/catalog/postgresql:1.1.0"
	coreJSON        = `{"type":"object","additionalProperties":false,"required":["class"],"properties":{` +
		`"class":{"type":"string","enum":["small","medium","large"],"x-pacto-tier":"contract"},` +
		`"storageGi":{"type":"integer","minimum":1,"maximum":1000,"default":10,"x-pacto-tier":"tunable"},` +
		`"extensions":{"type":"object"}}}`
)

func adapterBundle(name, key, classes, ext string) *contract.Bundle {
	return &contract.Bundle{
		Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: name, Version: "1.0.0", Implements: &contract.Implements{Ref: ifaceRef, Adapter: key}},
			Configurations: []contract.Configuration{{Name: contract.ExtensionsConfiguration, Schema: "ext.json"}}},
		FS: fstest.MapFS{"ext.json": {Data: []byte(ext)}, producer.OfferingFile: {Data: []byte("target: {apiVersion: catalog.pacto.trianalab.io/v1, kind: PostgreSQL}\nclasses: " + classes + "\n")}},
	}
}

// TestResolveImplementingOffering: a consumer reference to an implementing
// offering resolves the interface and every bound adapter, is not
// portable, and its values are judged per environment against the adapter
// bound there.
func TestResolveImplementingOffering(t *testing.T) {
	offering := &contract.Bundle{
		Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "postgresql", Version: "1.1.0", Offering: "postgresql", Implements: &contract.Implements{Ref: ifaceRef}},
			Configurations: []contract.Configuration{{Name: "provisioning", Schema: "provisioning.json"}}},
		FS: fstest.MapFS{"provisioning.json": {Data: []byte(coreJSON)},
			producer.OfferingFile: {Data: []byte("adapter: " + cnpgRef + "\nadapters:\n  production: {ref: " + rdsRef + ", values: {region: eu-west-1}}\n")}},
	}
	r := pgResolver(map[string]*contract.Bundle{
		implOfferingRef:    offering,
		ifaceRef:           {Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "postgresql", Version: "1.0.0"}, Interface: &contract.CanonicalInterface{Kind: "PostgreSQL"}}, FS: fstest.MapFS{}},
		"oci://" + cnpgRef: adapterBundle("postgresql-cloudnativepg", "cloudnativepg", "{small: a, medium: b, large: c}", `{"type":"object","additionalProperties":false,"properties":{"instances":{"type":"integer","x-pacto-tier":"tunable"}}}`),
		"oci://" + rdsRef:  adapterBundle("postgresql-aws-rds", "awsRds", "{small: a, large: c}", `{"type":"object","additionalProperties":false,"properties":{"instanceClass":{"type":"string","x-pacto-tier":"tunable"},"region":{"type":"string","x-pacto-tier":"contract","x-pacto-owner":"platform"}}}`),
	})
	c := refConsumer("2.6", implOfferingRef, map[string]any{"class": "medium", "extensions": map[string]any{"awsRds": map[string]any{"instanceClass": "db.r7g.2xlarge"}}})
	c.Environments = []contract.Environment{{Name: "staging"}, {Name: "production"}}
	refs, res := ResolveConfigRefs(t.Context(), c, nil, ConfigRefOptions{Resolver: r, Strict: true})
	got := refs["db"]
	if got.Interface == nil || got.Adapters == nil || got.Adapters.Partial || len(got.Adapters.ByRef) != 2 {
		t.Fatalf("%+v", got)
	}
	st := ConfigRefStage(c, refs, res, ConfigRefOptions{})
	want := "E:ClassNotOffered@configurations[0].values.class,W:OFFERING_NOT_PORTABLE@configurations[0].ref,W:EXTENSION_NOT_PORTABLE@configurations[0].values.extensions.awsRds,W:EXTENSION_NOT_APPLIED@configurations[0].values.extensions.awsRds"
	if codes := findingCodes(ValidationResult{Errors: st.Errors, Warnings: st.Warnings}); codes != want {
		t.Fatalf("got  %s\nwant %s", codes, want)
	}
}

// TestEnvironmentFileJudgedAgainstBoundAdapter: an environment file's
// values are judged against the adapter bound in that environment (D11):
// a class the adapter there does not serve is ClassNotOffered at the file,
// an extension of an adapter bound only elsewhere is a warning, and what
// the inline values alone already answer is not said twice.
func TestEnvironmentFileJudgedAgainstBoundAdapter(t *testing.T) {
	offering := &contract.Bundle{
		Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "postgresql", Version: "1.1.0", Offering: "postgresql", Implements: &contract.Implements{Ref: ifaceRef}},
			Configurations: []contract.Configuration{{Name: "provisioning", Schema: "provisioning.json"}}},
		FS: fstest.MapFS{"provisioning.json": {Data: []byte(coreJSON)},
			producer.OfferingFile: {Data: []byte("adapter: " + cnpgRef + "\nadapters:\n  production: {ref: " + rdsRef + ", values: {region: eu-west-1}}\n")}},
	}
	r := pgResolver(map[string]*contract.Bundle{
		implOfferingRef:    offering,
		ifaceRef:           {Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "postgresql", Version: "1.0.0"}, Interface: &contract.CanonicalInterface{Kind: "PostgreSQL"}}, FS: fstest.MapFS{}},
		"oci://" + cnpgRef: adapterBundle("postgresql-cloudnativepg", "cloudnativepg", "{small: a, medium: b, large: c}", `{"type":"object","additionalProperties":false,"properties":{"instances":{"type":"integer","x-pacto-tier":"tunable"}}}`),
		"oci://" + rdsRef:  adapterBundle("postgresql-aws-rds", "awsRds", "{small: a, large: c}", `{"type":"object","additionalProperties":false,"properties":{"instanceClass":{"type":"string","x-pacto-tier":"tunable"},"region":{"type":"string","x-pacto-tier":"contract","x-pacto-owner":"platform"}}}`),
	})
	c := refConsumer("2.6", implOfferingRef, map[string]any{"class": "small"})
	c.Environments = []contract.Environment{{Name: "staging", File: "staging.yaml"}, {Name: "production", File: "production.yaml"}}
	fsys := fstest.MapFS{"staging.yaml": {Data: []byte("db:\n  storageGi: 20\n  extensions: {awsRds: {instanceClass: db.r7g.2xlarge}}\n")}, "production.yaml": {Data: []byte("db:\n  class: medium\n")}}
	refs, _ := ResolveConfigRefs(t.Context(), c, nil, ConfigRefOptions{Resolver: r, Strict: true})
	st := EnvironmentStageWith(c, fsys, refs)
	got := findingCodes(ValidationResult{Errors: st.Errors, Warnings: st.Warnings})
	for _, want := range []string{"W:EXTENSION_NOT_APPLIED@environments[0].file", "E:ClassNotOffered@environments[1].file"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%s lacks %s", got, want)
		}
	}
}
