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

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
			if got := fieldCodes(ExtensionValueFindings(a, tc.env, "values", tc.values, nil)); !slices.Equal(got, tc.want) {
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

// TestUndeclaredBindingValues: an adapter switch drops the values no
// adapter bound where they apply declares (builder round 10 B6).
func TestUndeclaredBindingValues(t *testing.T) {
	// production moved from aws-rds back to cloudnativepg: region stays behind
	a := pgAdapters(map[string]any{"region": "eu-west-1"})
	a.Binding.Adapters["production"] = producer.AdapterBinding{Ref: cnpgRef, Values: map[string]any{"region": "eu-west-1", "instances": 2}}
	if got := UndeclaredBindingValues(a); !slices.Equal(got, []string{"adapters.production.values.region"}) {
		t.Fatal(got)
	}
	// production dropped its override: its values now merge over the default adapter's
	a.Binding.Adapters["production"] = producer.AdapterBinding{Values: map[string]any{"region": "eu-west-1"}}
	a.Binding.AdapterValues = map[string]any{"tier": "gold", "instances": 2}
	if got := UndeclaredBindingValues(a); !slices.Equal(got, []string{"adapterValues.tier", "adapters.production.values.region"}) {
		t.Fatal(got)
	}
	// an adapter not read: what it declares is unknown, so nothing is dropped there
	b := pgAdapters(map[string]any{"color": "x"})
	delete(b.ByRef, rdsRef)
	if got := UndeclaredBindingValues(b); len(got) != 0 {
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
			if got := ExtensionValueFindings(a, env, "values", values, nil); len(got) != 0 {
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
		FS: fstest.MapFS{"ext.json": {Data: []byte(ext)}, producer.OfferingFile: {Data: []byte("target: {apiVersion: catalog.pacto.trianalab.io/v1, kind: PostgreSQL}\nclasses: " + classes +
			"\noutputs: {keys: [uri], secret: '{name}-app'}\n")}},
	}
}

// implementingWorld is, by ref, the postgresql offering implementing the
// interface (cloudnativepg by default, aws-rds in production with its
// platform values), the interface and both adapters.
func implementingWorld() map[string]*contract.Bundle {
	offering := &contract.Bundle{
		Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "postgresql", Version: "1.1.0", Offering: "postgresql", Implements: &contract.Implements{Ref: ifaceRef}},
			Configurations: []contract.Configuration{{Name: "provisioning", Schema: "provisioning.json"}}},
		FS: fstest.MapFS{"provisioning.json": {Data: []byte(coreJSON)},
			producer.OfferingFile: {Data: []byte("adapter: " + cnpgRef + "\nadapters:\n  production: {ref: " + rdsRef + ", values: {region: eu-west-1}}\n")}},
	}
	return map[string]*contract.Bundle{
		implOfferingRef:    offering,
		ifaceRef:           {Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "postgresql", Version: "1.0.0"}, Interface: &contract.CanonicalInterface{Kind: "PostgreSQL"}}, FS: fstest.MapFS{}},
		"oci://" + cnpgRef: adapterBundle("postgresql-cloudnativepg", "cloudnativepg", "{small: a, medium: b, large: c}", `{"type":"object","additionalProperties":false,"properties":{"instances":{"type":"integer","x-pacto-tier":"tunable"}}}`),
		"oci://" + rdsRef:  adapterBundle("postgresql-aws-rds", "awsRds", "{small: a, large: c}", `{"type":"object","additionalProperties":false,"properties":{"instanceClass":{"type":"string","x-pacto-tier":"tunable"},"region":{"type":"string","x-pacto-tier":"contract","x-pacto-owner":"platform"}}}`),
	}
}

// TestResolveImplementingOffering: a consumer reference to an implementing
// offering resolves the interface and every bound adapter, is not
// portable, and its values are judged per environment against the adapter
// bound there.
func TestResolveImplementingOffering(t *testing.T) {
	r := pgResolver(implementingWorld())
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
	r := pgResolver(implementingWorld())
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

// TestEnvironmentFileDoesNotRepeatInline: what the inline values already
// answer (an extension of an adapter bound only elsewhere) is not said again
// at the environment file that keeps it.
func TestEnvironmentFileDoesNotRepeatInline(t *testing.T) {
	c := refConsumer("2.6", implOfferingRef, map[string]any{"class": "small", "extensions": map[string]any{"awsRds": map[string]any{"instanceClass": "db.r7g.2xlarge"}}})
	c.Environments = []contract.Environment{{Name: "staging", File: "staging.yaml"}}
	fsys := fstest.MapFS{"staging.yaml": {Data: []byte("db:\n  storageGi: 20\n")}}
	refs, _ := ResolveConfigRefs(t.Context(), c, nil, ConfigRefOptions{Resolver: pgResolver(implementingWorld()), Strict: true})
	st := EnvironmentStageWith(c, fsys, refs)
	if got := findingCodes(ValidationResult{Errors: st.Errors, Warnings: st.Warnings}); strings.Contains(got, "EXTENSION_NOT_APPLIED") {
		t.Fatalf("said twice: %s", got)
	}
}

// TestResolveImplementingOfferingPartly: an interface that does not read
// leaves Interface unset; an adapter that does not read, or a bundle that
// is no adapter, leaves the adapters partial, so their keys are unknown,
// never refused; a producers file that binds no adapter binds none.
func TestResolveImplementingOfferingPartly(t *testing.T) {
	resolve := func(edit func(map[string]*contract.Bundle)) ResolvedConfigRef {
		w := implementingWorld()
		edit(w)
		c := refConsumer("2.6", implOfferingRef, map[string]any{"class": "small"})
		refs, _ := ResolveConfigRefs(t.Context(), c, nil, ConfigRefOptions{Resolver: pgResolver(w)})
		return refs["db"]
	}
	if got := resolve(func(w map[string]*contract.Bundle) { delete(w, ifaceRef) }); got.Interface != nil || got.Adapters == nil {
		t.Fatalf("interface unread: %+v", got)
	}
	for name, edit := range map[string]func(map[string]*contract.Bundle){
		"adapter unread": func(w map[string]*contract.Bundle) { delete(w, "oci://"+rdsRef) },
		"no adapter":     func(w map[string]*contract.Bundle) { w["oci://"+rdsRef] = w[ifaceRef] },
	} {
		got := resolve(edit)
		if got.Adapters == nil || !got.Adapters.Partial || len(got.Adapters.ByRef) != 1 {
			t.Fatalf("%s: %+v", name, got.Adapters)
		}
		if f := ExtensionValueFindings(*got.Adapters, "", "values", map[string]any{"extensions": map[string]any{"awsRds": map[string]any{}}}, nil); f != nil {
			t.Fatalf("%s: a key the unread adapter may declare is refused: %+v", name, f)
		}
	}
	got := resolve(func(w map[string]*contract.Bundle) {
		w[implOfferingRef].FS.(fstest.MapFS)[producer.OfferingFile] = &fstest.MapFile{Data: []byte("unknown: x\n")}
	})
	if got.Interface == nil || got.Adapters != nil {
		t.Fatalf("no binding: %+v", got)
	}
}

// TestReadOfferingAdapterRefuses: a bundle that is no adapter, or whose
// producers file does not read, is no bound adapter.
func TestReadOfferingAdapterRefuses(t *testing.T) {
	if _, _, err := ReadOfferingAdapter(&contract.Contract{Service: contract.Service{Name: "postgresql", Implements: &contract.Implements{Ref: ifaceRef}}}, fstest.MapFS{}); err == nil ||
		!strings.Contains(err.Error(), "no service.implements.adapter") {
		t.Fatalf("an offering read as an adapter: %v", err)
	}
	b := adapterBundle("postgresql-aws-rds", "awsRds", "{small: a}", `{}`)
	b.FS.(fstest.MapFS)[producer.OfferingFile] = &fstest.MapFile{Data: []byte("unknown: x\n")}
	if _, _, err := ReadOfferingAdapter(b.Contract, b.FS); err == nil {
		t.Fatal("an unreadable producers file read")
	}
}

// TestInterfaceReferenceTakesCoreOnly: extensions set on a reference to
// the interface itself are refused: an interface takes core fields only.
func TestInterfaceReferenceTakesCoreOnly(t *testing.T) {
	c := refConsumer("2.6", ifaceRef, map[string]any{"extensions": map[string]any{"awsRds": map[string]any{"instanceClass": "x"}}})
	refs, res := ResolveConfigRefs(t.Context(), c, nil, ConfigRefOptions{Resolver: pgResolver(implementingWorld()), Strict: true})
	st := ConfigRefStage(c, refs, res, ConfigRefOptions{})
	if got := findingCodes(ValidationResult{Errors: st.Errors, Warnings: st.Warnings}); !strings.Contains(got, "E:ParameterNotDeclared@configurations[0].values.extensions") {
		t.Fatalf("got %s", got)
	}
}

// TestBindingValueFindingsOncePerField: platform fields missing from a
// binding are each required once, in field order, however many
// environments read the same default values.
func TestBindingValueFindingsOncePerField(t *testing.T) {
	a := pgAdapters(nil)
	rds := a.ByRef[rdsRef]
	rds.Ext = extSchema(map[string]any{
		"zone":   map[string]any{"type": "string", "x-pacto-owner": "platform"},
		"region": map[string]any{"type": "string", "x-pacto-owner": "platform"}})
	a.ByRef[rdsRef] = rds
	a.Binding = producer.Binding{Adapter: rdsRef, Adapters: map[string]producer.AdapterBinding{"production": {Values: map[string]any{}}}}
	var got []string
	for _, r := range BindingValueFindings(a, nil) {
		got = append(got, string(r.Code)+"@"+r.Path)
	}
	if !slices.Equal(got, []string{"ParameterRequired@adapterValues.region", "ParameterRequired@adapterValues.zone"}) {
		t.Fatal(got)
	}
}

// TestUnknownKeyNamesTheBoundKeys: an extension key an offering that binds
// no adapter does not know names none as bound.
func TestUnknownKeyNamesTheBoundKeys(t *testing.T) {
	f := ExtensionValueFindings(OfferingAdapters{ByRef: map[string]OfferingAdapter{}}, "staging", "values", map[string]any{"extensions": map[string]any{"azure": map[string]any{}}}, nil)
	if len(f) != 1 || f[0].Code != finding.CodeParameterNotDeclared || !strings.HasSuffix(f[0].Message, "bound keys are none.") {
		t.Fatalf("%+v", f)
	}
}

// TestExtensionDependencySlots: a slot of an adapter's extensions that
// names another configuration of the consumer (an openbao ui route) is
// judged against the consumer's configurations as a core slot is: one that
// provides the slot's offering passes, another is out of range, and with
// no configurations read the slot is unchecked.
func TestExtensionDependencySlots(t *testing.T) {
	const baoRef = "reg.io/catalog/adapters/secrets-store/openbao@sha256:3333333333333333333333333333333333333333333333333333333333333333"
	a := OfferingAdapters{Binding: producer.Binding{Adapter: baoRef}, ByRef: map[string]OfferingAdapter{baoRef: {Key: "openbao", Ext: extSchema(map[string]any{
		"ui": map[string]any{"type": "object", "additionalProperties": false, "x-pacto-tier": "contract", "properties": map[string]any{
			"expose": map[string]any{"type": "boolean"},
			"route":  map[string]any{"type": "string", "x-pacto-dependency": "http-route"}}}})}}}
	offering := func(slug string) ResolvedConfigRef {
		return ResolvedConfigRef{Offering: &contract.Contract{Service: contract.Service{Offering: slug}}}
	}
	refs := ConfigRefs{"web": offering("http-route"), "db": offering("postgresql")}
	values := func(route string) map[string]any {
		return map[string]any{"extensions": map[string]any{"openbao": map[string]any{"ui": map[string]any{"expose": true, "route": route}}}}
	}
	at := "values.extensions.openbao.ui.route"
	if got := fieldCodes(ExtensionValueFindings(a, "staging", "values", values("web"), refs)); len(got) != 0 {
		t.Errorf("a route slot naming the http-route configuration: %v", got)
	}
	if got := fieldCodes(ExtensionValueFindings(a, "staging", "values", values("db"), refs)); !slices.Equal(got, []fieldCode{{at, finding.Code(refusal.ParameterOutOfRange)}}) {
		t.Errorf("a route slot naming the postgresql configuration: %v", got)
	}
	if got := fieldCodes(ExtensionValueFindings(a, "staging", "values", values("web"), nil)); !slices.Equal(got, []fieldCode{{at, finding.Code(refusal.DependencyOfferingUnchecked)}}) {
		t.Errorf("a route slot with no configurations read: %v", got)
	}
}

// TestImplementingOfferingNotesAdapterWithoutSecret: a configuration that
// names an implementing offering is noted ConnectionOutputsUndeclared for
// each bound adapter whose outputs declare no Secret, naming the adapter:
// Pacto wires no connection where that adapter renders.
func TestImplementingOfferingNotesAdapterWithoutSecret(t *testing.T) {
	world := implementingWorld()
	world["oci://"+rdsRef].FS.(fstest.MapFS)[producer.OfferingFile] = &fstest.MapFile{Data: []byte("target: {apiVersion: catalog.pacto.trianalab.io/v1, kind: PostgreSQL}\nclasses: {small: a, large: c}\n")}
	c := refConsumer("2.6", implOfferingRef, map[string]any{"class": "small"})
	c.Environments = []contract.Environment{{Name: "staging"}, {Name: "production"}}
	refs, res := ResolveConfigRefs(t.Context(), c, nil, ConfigRefOptions{Resolver: pgResolver(world), Strict: true})
	st := ConfigRefStage(c, refs, res, ConfigRefOptions{})
	var notes []string
	for _, w := range st.Warnings {
		if w.Code == string(refusal.ConnectionOutputsUndeclared) {
			notes = append(notes, w.Message)
		}
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "names offering postgresql (adapter awsRds), which gives the workload no keys") {
		t.Fatalf("got %q", notes)
	}
}

// TestPlatformFieldsSaid (unified audit R12-35, RC80): a refused platform
// value names the fields the offering does set there, or says the bound
// adapter has none.
func TestPlatformFieldsSaid(t *testing.T) {
	ext := map[string]any{"properties": map[string]any{
		"region":    map[string]any{"type": "string", "x-pacto-owner": "platform"},
		"instances": map[string]any{"type": "integer"},
	}}
	if got := platformFieldsSaid([]OfferingAdapter{{Ext: ext}}); got != "the platform-owned fields the offering sets there are region" {
		t.Fatal(got)
	}
	if got := platformFieldsSaid([]OfferingAdapter{{Ext: map[string]any{"properties": map[string]any{"instances": map[string]any{}}}}}); !strings.Contains(got, "no platform-owned field") {
		t.Fatal(got)
	}
}
