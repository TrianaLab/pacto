package validation

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// coreSchema is a canonical postgresql core: closed, tiered, every field
// required or defaulted, with the reserved extensions property.
func coreSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false, "required": []any{"class"},
		"properties": map[string]any{
			"class":      map[string]any{"type": "string", "enum": []any{"small", "large"}, "x-pacto-tier": "contract"},
			"storageGi":  map[string]any{"type": "integer", "default": 10, "x-pacto-tier": "tunable"},
			"extensions": map[string]any{"type": "object"},
		},
	}
}

// interfaceXRD is the embedded XRD of coreSchema: storageGi in its v1 spec,
// secretName in its status.
const interfaceXRD = `apiVersion: apiextensions.crossplane.io/v2
kind: CompositeResourceDefinition
metadata: {name: postgresqls.catalog.pacto.trianalab.io}
spec:
  group: catalog.pacto.trianalab.io
  names: {kind: PostgreSQL, plural: postgresqls}
  versions:
    - name: v1
      schema:
        openAPIV3Schema:
          type: object
          properties:
            spec:
              type: object
              properties:
                storageGi: {type: integer}
                tls: {type: object}
                extensions: {type: object, x-kubernetes-preserve-unknown-fields: true}
            status:
              type: object
              properties:
                secretName: {type: string}
`

// interfaceWith is a 2.6 interface contract whose core is core, with its
// bundle.
func interfaceWith(t *testing.T, core map[string]any) (*contract.Contract, fstest.MapFS) {
	t.Helper()
	data, err := json.Marshal(core)
	if err != nil {
		t.Fatal(err)
	}
	c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "postgresql", Version: "1.0.0"},
		Interface: &contract.CanonicalInterface{APIVersion: "catalog.pacto.trianalab.io/v1", Kind: "PostgreSQL", XRD: "crossplane/xrd.yaml",
			Outputs:    contract.InterfaceOutputs{Keys: []string{"uri"}, Status: []contract.InterfaceStatus{{Path: "secretName", Required: true}}},
			Conditions: []string{"Ready"}, Creates: []contract.InterfaceResource{{Group: "postgresql.cnpg.io"}}},
		Configurations: []contract.Configuration{{Name: contract.CoreConfiguration, Schema: "core.json", Required: true}}}
	return c, fstest.MapFS{"core.json": {Data: data}, "crossplane/xrd.yaml": {Data: []byte(interfaceXRD)}}
}

// errorsWith is the messages of r's errors with code.
func errorsWith(r ValidationResult, code string) []string {
	var out []string
	for _, e := range r.Errors {
		if e.Code == code {
			out = append(out, e.Message)
		}
	}
	return out
}

func TestInterfaceCoreRules(t *testing.T) {
	props := func(core map[string]any) map[string]any { return core["properties"].(map[string]any) }
	for name, tc := range map[string]struct {
		edit func(core map[string]any, c *contract.Contract, fsys fstest.MapFS)
		want string // a part of the InterfaceInvalid message; "" for none
	}{
		"valid": {func(map[string]any, *contract.Contract, fstest.MapFS) {}, ""},
		"attaches a hint outside to": {func(_ map[string]any, c *contract.Contract, _ fstest.MapFS) {
			c.Interface.Attaches = &contract.InterfaceAttaches{To: []string{"gateway"}, Hint: "service"}
		}, "attaches.hint service is none of attaches.to"},
		"attaches a hint in to": {func(_ map[string]any, c *contract.Contract, _ fstest.MapFS) {
			c.Interface.Attaches = &contract.InterfaceAttaches{To: []string{"gateway"}, Hint: "gateway"}
		}, ""},
		"open core": {func(core map[string]any, _ *contract.Contract, _ fstest.MapFS) {
			delete(core, "additionalProperties")
		}, "is open"},
		"missing extensions": {func(core map[string]any, _ *contract.Contract, _ fstest.MapFS) {
			delete(props(core), "extensions")
		}, "lacks the reserved property extensions"},
		"extensions that describe content": {func(core map[string]any, _ *contract.Contract, _ fstest.MapFS) {
			props(core)["extensions"] = map[string]any{"type": "object", "properties": map[string]any{"awsRds": map[string]any{"type": "object"}}}
		}, "lacks the reserved property extensions"},
		"x-pacto-owner in a core": {func(core map[string]any, _ *contract.Contract, _ fstest.MapFS) {
			props(core)["storageGi"].(map[string]any)["x-pacto-owner"] = "platform"
		}, "marks a field x-pacto-owner"},
		"neither required nor default": {func(core map[string]any, _ *contract.Contract, _ fstest.MapFS) {
			delete(props(core)["storageGi"].(map[string]any), "default")
		}, "neither a required entry nor a default, so an omitted value means different things across adapters: storageGi"},
		"a dependency with neither required nor default": {func(core map[string]any, _ *contract.Contract, _ fstest.MapFS) {
			delete(props(core)["storageGi"].(map[string]any), "default")
			props(core)["storageGi"].(map[string]any)["x-pacto-dependency"] = "bucket"
		}, ""},
		"an interface with neither required nor default": {func(core map[string]any, _ *contract.Contract, _ fstest.MapFS) {
			delete(props(core)["storageGi"].(map[string]any), "default")
			props(core)["storageGi"].(map[string]any)["x-pacto-interface"] = "port"
		}, ""},
		"an object of dependencies and defaults with neither required nor default": {func(core map[string]any, _ *contract.Contract, _ fstest.MapFS) {
			props(core)["tls"] = map[string]any{"type": "object", "additionalProperties": false, "x-pacto-tier": "contract", "required": []any{"certificate"}, "properties": map[string]any{
				"certificate": map[string]any{"type": "string", "x-pacto-dependency": "certificate"},
				"expose":      map[string]any{"type": "boolean", "default": false}}}
		}, ""},
		"an object with a field that has neither": {func(core map[string]any, _ *contract.Contract, _ fstest.MapFS) {
			props(core)["tls"] = map[string]any{"type": "object", "additionalProperties": false, "x-pacto-tier": "contract", "properties": map[string]any{
				"certificate": map[string]any{"type": "string", "x-pacto-dependency": "certificate"},
				"host":        map[string]any{"type": "string"}}}
		}, "neither a required entry nor a default, so an omitted value means different things across adapters: tls"},
		"no tier": {func(core map[string]any, _ *contract.Contract, _ fstest.MapFS) {
			delete(props(core)["storageGi"].(map[string]any), "x-pacto-tier")
		}, "no x-pacto-tier (contract or tunable): storageGi"},
		"core not in the XRD": {func(core map[string]any, _ *contract.Contract, _ fstest.MapFS) {
			props(core)["version"] = map[string]any{"type": "string", "default": "17", "x-pacto-tier": "contract"}
		}, "The core field version is not declared with the same type in the v1 spec"},
		"core of another type than the XRD": {func(core map[string]any, _ *contract.Contract, _ fstest.MapFS) {
			props(core)["storageGi"].(map[string]any)["type"] = "string"
		}, "The core field storageGi is not declared with the same type"},
		"status the XRD cannot report": {func(_ map[string]any, c *contract.Contract, _ fstest.MapFS) {
			c.Interface.Outputs.Status = append(c.Interface.Outputs.Status, contract.InterfaceStatus{Path: "restored"})
		}, "The output status path restored is not in the v1 status"},
		"echo of no core field": {func(_ map[string]any, c *contract.Contract, _ fstest.MapFS) {
			c.Interface.Outputs.Status[0].Echoes = "restore"
		}, "echoes restore, which is no core field"},
		"echo of the restore a core offers": {func(core map[string]any, c *contract.Contract, _ fstest.MapFS) {
			core["x-pacto-restore"] = []any{"snapshot"}
			c.Interface.Outputs.Status[0].Echoes = "restore"
		}, ""},
		"another kind than the XRD": {func(_ map[string]any, c *contract.Contract, _ fstest.MapFS) {
			c.Interface.Kind = "Postgres"
		}, "defines PostgreSQL in group catalog.pacto.trianalab.io, not Postgres"},
		"a major the XRD does not serve": {func(_ map[string]any, c *contract.Contract, _ fstest.MapFS) {
			c.Interface.APIVersion = "catalog.pacto.trianalab.io/v2"
		}, "serves no version v2"},
		"no XRD": {func(_ map[string]any, _ *contract.Contract, fsys fstest.MapFS) {
			delete(fsys, "crossplane/xrd.yaml")
		}, "The embedded XRD crossplane/xrd.yaml does not read"},
		"no core": {func(_ map[string]any, c *contract.Contract, _ fstest.MapFS) {
			c.Configurations[0].Name = "settings"
		}, "has no provisioning configuration"},
	} {
		t.Run(name, func(t *testing.T) {
			core := coreSchema()
			c, _ := interfaceWith(t, core)
			_, fsys := interfaceWith(t, core)
			tc.edit(core, c, fsys)
			data, _ := json.Marshal(core)
			fsys["core.json"] = &fstest.MapFile{Data: data}
			got := errorsWith(OfferingSchemaRules(c, fsys), string(refusal.InterfaceInvalid))
			if tc.want == "" {
				if len(got) > 0 {
					t.Fatalf("want valid, got %v", got)
				}
				return
			}
			if !slices.ContainsFunc(got, func(m string) bool { return strings.Contains(m, tc.want) }) {
				t.Fatalf("want %q in %v", tc.want, got)
			}
		})
	}
}

// TestNamesOnlyGatewayService: a core field that names a gateway service
// needs neither a required entry nor a default.
func TestNamesOnlyGatewayService(t *testing.T) {
	if !namesOnly(map[string]any{"type": "string", "x-pacto-service": "gateway"}) || namesOnly(map[string]any{"type": "string"}) {
		t.Fatal("namesOnly")
	}
}

// TestCoreBackendNeedsNoDefault: the backend Pacto renders on a part route
// needs neither a required entry nor a default.
func TestCoreBackendNeedsNoDefault(t *testing.T) {
	core := map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"extensions": map[string]any{"type": "object"},
		"backend":    map[string]any{"type": "object", "additionalProperties": false, "x-pacto-tier": "contract", "properties": map[string]any{"claim": map[string]any{"type": "string"}}}}}
	if got := coreFindings(core); got != nil {
		t.Fatalf("got %v", got)
	}
}

// TestCoreFilledFieldNeedsNoDefault: a field a use fills needs neither a
// required entry nor a default; a field no use fills still does.
func TestCoreFilledFieldNeedsNoDefault(t *testing.T) {
	core := map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"extensions": map[string]any{"type": "object"},
		"endpoint":   map[string]any{"type": "string", "x-pacto-tier": "contract"},
		"backend":    map[string]any{"type": "string", "x-pacto-tier": "contract", "x-pacto-service": "otlp", "x-pacto-fills": map[string]any{"endpoint": "endpoints.otlp"}}}}
	if got := coreFindings(core); got != nil {
		t.Fatalf("got %v", got)
	}
	delete(core["properties"].(map[string]any)["backend"].(map[string]any), "x-pacto-fills")
	if got := coreFindings(core); len(got) != 1 || !strings.HasSuffix(got[0].msg, ": endpoint") {
		t.Fatalf("got %v", got)
	}
}

func TestCanonicalBlocksInTheContractSchema(t *testing.T) {
	const iface = "interface: {apiVersion: catalog.pacto.trianalab.io/v1, kind: PostgreSQL, xrd: crossplane/xrd.yaml, category: database, family: relational, outputs: {keys: [uri]}, conditions: [Ready], creates: [{group: postgresql.cnpg.io}]}\n"
	for name, tc := range map[string]struct {
		doc, code string
	}{
		"interface":                    {"pactoVersion: \"2.6\"\nservice: {name: postgresql}\n" + iface, ""},
		"adapter":                      {"pactoVersion: \"2.6\"\nservice: {name: postgresql-aws-rds, implements: {ref: oci://r/interfaces/postgresql, adapter: awsRds}}\n", ""},
		"implementing offering":        {"pactoVersion: \"2.6\"\nservice: {name: postgresql, offering: postgresql, implements: {ref: oci://r/interfaces/postgresql}}\n", ""},
		"both blocks":                  {"pactoVersion: \"2.6\"\nservice: {name: postgresql, implements: {ref: oci://r/i}}\n" + iface, "SCHEMA_VIOLATION"},
		"offering on an interface":     {"pactoVersion: \"2.6\"\nservice: {name: postgresql, offering: postgresql}\n" + iface, "SCHEMA_VIOLATION"},
		"offering on an adapter":       {"pactoVersion: \"2.6\"\nservice: {name: pg-rds, offering: postgresql, implements: {ref: oci://r/i, adapter: awsRds}}\n", "SCHEMA_VIOLATION"},
		"interface without Ready":      {"pactoVersion: \"2.6\"\nservice: {name: postgresql}\n" + strings.Replace(iface, "[Ready]", "[Synced]", 1), "SCHEMA_VIOLATION"},
		"adapter key not camel case":   {"pactoVersion: \"2.6\"\nservice: {name: pg-rds, implements: {ref: oci://r/i, adapter: aws-rds}}\n", "SCHEMA_VIOLATION"},
		"implements in a 2.5 contract": {"pactoVersion: \"2.5\"\nservice: {name: pg-rds, implements: {ref: oci://r/i, adapter: awsRds}}\n", string(finding.CodeNeedsPacto26)},
		"interface in a 2.5 contract":  {"pactoVersion: \"2.5\"\nservice: {name: postgresql}\n" + iface, string(finding.CodeNeedsPacto26)},
		"unknown category":             {"pactoVersion: \"2.6\"\nservice: {name: postgresql}\n" + strings.Replace(iface, "category: database", "category: datastore", 1), string(refusal.InterfaceTaxonomyUnknown)},
		"family of another category":   {"pactoVersion: \"2.6\"\nservice: {name: postgresql}\n" + strings.Replace(iface, "family: relational", "family: queue", 1), string(refusal.InterfaceTaxonomyUnknown)},
		"interface without a family":   {"pactoVersion: \"2.6\"\nservice: {name: postgresql}\n" + strings.Replace(iface, " family: relational,", "", 1), "SCHEMA_VIOLATION"},
	} {
		t.Run(name, func(t *testing.T) {
			r := ValidateStructuralRaw([]byte(tc.doc))
			got := codesOf(r)
			switch {
			case tc.code == "" && len(got) > 0:
				t.Fatalf("want valid, got %+v", r.Errors)
			case tc.code != "" && (len(got) != 1 || got[0] != tc.code):
				t.Fatalf("want only %s, got %+v", tc.code, r.Errors)
			}
		})
	}
}

// TestInterfaceTaxonomy: the schema's closed table judges an interface's
// category and family, and an unknown one is the one code
// InterfaceTaxonomyUnknown at the field, never a generic schema violation.
func TestInterfaceTaxonomy(t *testing.T) {
	doc := func(category, family string) []byte {
		return []byte("pactoVersion: \"2.6\"\nservice: {name: queue}\ninterface: {apiVersion: catalog.pacto.trianalab.io/v1, kind: Queue, category: " + category +
			", family: " + family + ", xrd: crossplane/xrd.yaml, outputs: {keys: [url]}, conditions: [Ready], creates: [{group: jetstream.nats.io}]}\n")
	}
	for name, tc := range map[string]struct{ category, family, path string }{
		"known":                      {"messaging", "stream", ""},
		"unknown category":           {"queues", "queue", "interface.category"},
		"family of another category": {"database", "queue", "interface.family"},
	} {
		t.Run(name, func(t *testing.T) {
			r := ValidateStructuralRaw(doc(tc.category, tc.family))
			if tc.path == "" {
				if len(r.Errors) > 0 {
					t.Fatalf("want valid, got %+v", r.Errors)
				}
				return
			}
			if len(r.Errors) != 1 || r.Errors[0].Code != string(refusal.InterfaceTaxonomyUnknown) || r.Errors[0].Path != tc.path {
				t.Fatalf("want one InterfaceTaxonomyUnknown at %s, got %+v", tc.path, r.Errors)
			}
		})
	}
}

func TestOwnerKeywordNeeds26(t *testing.T) {
	ext := map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"region": map[string]any{"type": "string", "x-pacto-owner": "platform"}}}
	c, fsys := offeringWith(t, ext)
	c.PactoVersion = "2.5"
	if got := errorsWith(OfferingSchemaRules(c, fsys), string(finding.CodeNeedsPacto26)); len(got) != 1 || !strings.Contains(got[0], "marks a field x-pacto-owner") {
		t.Fatalf("2.5: %v", got)
	}
	c.PactoVersion = "2.6"
	if got := errorsWith(OfferingSchemaRules(c, fsys), string(finding.CodeNeedsPacto26)); len(got) > 0 {
		t.Fatalf("2.6: %v", got)
	}
}

// awsRdsExtensions is the awsRds adapter's extensions schema: two
// consumer-owned fields and two platform-owned ones, none required.
func awsRdsExtensions() map[string]any {
	return map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"instanceClass": map[string]any{"type": "string", "x-pacto-tier": "tunable"},
		"multiAz":       map[string]any{"type": "boolean", "x-pacto-owner": "consumer"},
		"region":        map[string]any{"type": "string", "x-pacto-owner": "platform"},
		"subnetGroup":   map[string]any{"type": "string", "x-pacto-owner": "platform"},
	}}
}

func TestExtensionSchemaRules(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(ext map[string]any)
		want refusal.Code // "" for none
		at   string
	}{
		"optional extensions with no default": {func(map[string]any) {}, "", ""},
		"required platform-owned field":       {func(ext map[string]any) { ext["required"] = []any{"region"} }, "", ""},
		"required consumer-owned field": {func(ext map[string]any) { ext["required"] = []any{"instanceClass"} },
			refusal.ExtensionRequired, "extensions.instanceClass"},
		"field named like a core field": {func(ext map[string]any) {
			ext["properties"].(map[string]any)["storageGi"] = map[string]any{"type": "integer"}
		}, refusal.ExtensionShadowsCore, "extensions.storageGi"},
		"open schema": {func(ext map[string]any) { delete(ext, "additionalProperties") }, refusal.OfferingSchemaOpen, "extensions"},
		"unknown owner": {func(ext map[string]any) {
			ext["properties"].(map[string]any)["region"].(map[string]any)["x-pacto-owner"] = "team"
		}, refusal.OfferingSchemaOpen, "extensions.region"},
	} {
		t.Run(name, func(t *testing.T) {
			ext := awsRdsExtensions()
			tc.edit(ext)
			got := adapterkit.ExtensionSchemaFindings(ext, coreSchema())
			if tc.want == "" {
				if len(got) > 0 {
					t.Fatalf("want none, got %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Code != tc.want || got[0].Path != tc.at {
				t.Fatalf("want %s at %s, got %+v", tc.want, tc.at, got)
			}
		})
	}
}

// TestAdapterExtensionsChecked: pacto check judges an adapter's extensions
// schema in its own bundle, where no core is (shadowing is the kit's).
func TestAdapterExtensionsChecked(t *testing.T) {
	ext := awsRdsExtensions()
	ext["required"] = []any{"multiAz"}
	c, fsys := offeringWith(t, ext)
	c.PactoVersion, c.Service.Offering = "2.6", ""
	c.Service.Implements = &contract.Implements{Ref: "oci://r/interfaces/postgresql@sha256:" + strings.Repeat("a", 64), Adapter: "awsRds"}
	c.Configurations[0].Name = contract.ExtensionsConfiguration
	if got := codesOf(OfferingSchemaRules(c, fsys)); !slices.Equal(got, []string{string(refusal.ExtensionRequired)}) {
		t.Fatalf("got %v", got)
	}
}

func TestExtensionOwnerMismatch(t *testing.T) {
	ext := awsRdsExtensions()
	consumer := ExtensionOwnerFindings(ext, map[string]any{"instanceClass": "db.r7g.large", "region": "eu-west-1"}, "consumer", "values.extensions.awsRds", "")
	if len(consumer) != 1 || consumer[0].Code != refusal.ExtensionOwnerMismatch || consumer[0].Path != "values.extensions.awsRds.region" || strings.Contains(consumer[0].Message, "eu-west-1") {
		t.Fatalf("a consumer sets a platform-owned field: %+v", consumer)
	}
	binding := ExtensionOwnerFindings(ext, map[string]any{"multiAz": true, "subnetGroup": "db"}, "platform", "adapterValues", "awsRds")
	// R11-34: the next step names where each service sets it, the adapter's own key
	if len(binding) != 1 || binding[0].Path != "adapterValues.multiAz" || !strings.Contains(binding[0].CLI, "values.extensions.awsRds.multiAz") {
		t.Fatalf("a binding sets a consumer-owned field: %+v", binding)
	}
}

func TestConsumerExtensionIsNotPortable(t *testing.T) {
	values := map[string]any{"class": "small", "extensions": map[string]any{"awsRds": map[string]any{"instanceClass": "db.r7g.large"}}}
	got := BlockFindings(coreSchema(), values, nil, nil, nil)
	if len(got) != 1 || got[0].Code != finding.CodeExtensionNotPortable || got[0].Field != "values.extensions.awsRds" || strings.Contains(got[0].Message, "db.r7g") {
		t.Fatalf("got %+v", got)
	}
	delete(values, "extensions")
	if got := BlockFindings(coreSchema(), values, nil, nil, nil); len(got) > 0 {
		t.Fatalf("a portable consumer: %+v", got)
	}
}

// TestSensitiveExtensionMasked: an extension field of format password is a
// sensitive path: a literal is refused without its value.
func TestSensitiveExtensionMasked(t *testing.T) {
	ext := awsRdsExtensions()
	ext["properties"].(map[string]any)["masterPassword"] = map[string]any{"type": "string", "format": "password"}
	got := BlockFindings(ext, map[string]any{"masterPassword": "hunter22"}, nil, nil, nil)
	if len(got) != 1 || got[0].Code != finding.CodeParameterSensitive || strings.Contains(got[0].Message, "hunter22") {
		t.Fatalf("got %+v", got)
	}
}

func TestVendoredCore(t *testing.T) {
	core, _ := json.Marshal(coreSchema())
	if r := CheckVendoredCore(core, core, "configuration/provisioning.schema.json"); r != nil {
		t.Fatalf("identical: %+v", r)
	}
	off := append([]byte(nil), core...)
	off[len(off)-1] = ' '
	if r := CheckVendoredCore(off, core, "configuration/provisioning.schema.json"); r == nil || r.Code != refusal.AdapterInterfaceMismatch {
		t.Fatalf("one byte off: %+v", r)
	}
}

// TestUnreadableCanonicalFilesAreLeftToTheFileChecks: a core or an
// extensions schema that does not read is the file checks' to report,
// and an adapter's other configurations are no extensions schema.
func TestUnreadableCanonicalFilesAreLeftToTheFileChecks(t *testing.T) {
	c, fsys := interfaceWith(t, coreSchema())
	fsys["core.json"] = &fstest.MapFile{Data: []byte("{")}
	if got := InterfaceRefusals(c, fsys); got != nil {
		t.Fatalf("an unreadable core: %v", got)
	}
	a := &contract.Contract{Service: contract.Service{Implements: &contract.Implements{Ref: "oci://r/x@sha256:" + strings.Repeat("a", 64), Adapter: "awsRds"}},
		Configurations: []contract.Configuration{{Name: "other", Schema: "o.json"}, {Name: contract.ExtensionsConfiguration, Schema: "e.json"}}}
	var r ValidationResult
	adapterFindings(a, fstest.MapFS{"e.json": {Data: []byte("{")}}, &r)
	if len(r.Errors) != 0 {
		t.Fatalf("%v", r.Errors)
	}
}

// TestInterfaceCreatesRefusesTheCoreSecret: a core Secret in an
// interface's creates, where it has no effect, is ProducerResourceNotAllowed
// at its entry, naming outputs.keys as the way a Secret comes; a Secret of
// another group is no core Secret.
func TestInterfaceCreatesRefusesTheCoreSecret(t *testing.T) {
	c, fsys := interfaceWith(t, coreSchema())
	c.Interface.Creates = append(c.Interface.Creates, contract.InterfaceResource{Group: "", Kind: "Secret"},
		contract.InterfaceResource{Group: "secrets.example.io", Kind: "Secret"})
	var r ValidationResult
	interfaceFindings(c, fsys, &r)
	if len(r.Errors) != 1 || r.Errors[0].Code != string(refusal.ProducerResourceNotAllowed) ||
		r.Errors[0].Path != "interface.creates[1]" ||
		!strings.Contains(r.Errors[0].Message, "Next: remove it from interface.creates: a Secret comes through "+
			"outputs.keys") {
		t.Fatalf("%+v", r.Errors)
	}
}

func TestServesSchemaRefusesBadEntries(t *testing.T) {
	const doc = "pactoVersion: \"2.6\"\nservice: {name: lgtm}\ninterface: {apiVersion: catalog.pacto.trianalab.io/v1, kind: LGTM, xrd: crossplane/xrd.yaml, category: observability, family: telemetry, outputs: {keys: [uri]}, conditions: [Ready], creates: [{group: helm.crossplane.io}], serves: [%s]}\n"
	if r := ValidateStructuralRaw([]byte(strings.Replace(doc, "%s", "{name: otlp, protocol: grpc, port: 4317}", 1))); len(r.Errors) > 0 {
		t.Fatalf("a good entry refused: %+v", r.Errors)
	}
	for _, bad := range []string{"{name: otlp, protocol: tcp, port: 4317}", "{name: otlp, protocol: grpc, port: 0}", "{name: Otlp, protocol: grpc, port: 4317}"} {
		if got := codesOf(ValidateStructuralRaw([]byte(strings.Replace(doc, "%s", bad, 1)))); !slices.Contains(got, "SCHEMA_VIOLATION") {
			t.Errorf("%s: got %v", bad, got)
		}
	}
}

// servesCore is coreSchema with an ingest block: a route need and an allow
// list whose items refuse "*".
func servesCore(allowItems map[string]any) map[string]any {
	core := coreSchema()
	core["properties"].(map[string]any)["ingest"] = map[string]any{"type": "object", "x-pacto-tier": "contract", "properties": map[string]any{
		"route": map[string]any{"type": "string", "x-pacto-dependency": "grpc-route"},
		"allow": map[string]any{"type": "array", "items": allowItems}}}
	return core
}

// servesFindingsOf is the serves findings of an interface whose core is
// core and whose serves are serves.
func servesFindingsOf(core map[string]any, serves ...contract.InterfaceServe) []string {
	return servesFindings(&contract.CanonicalInterface{Serves: serves}, core)
}

func TestServesRouteMustNameANeed(t *testing.T) {
	core := servesCore(nil)
	if got := servesFindingsOf(core, contract.InterfaceServe{Name: "otlp", Route: "ingest.route"}); got != nil {
		t.Fatal(got)
	}
	got := servesFindingsOf(core, contract.InterfaceServe{Name: "otlp", Route: "storageGi"})
	if len(got) != 1 || got[0] != "The route storageGi of serves[0] is not a need of the core" {
		t.Fatal(got)
	}
	c, fsys := interfaceWith(t, core)
	c.Interface.Serves = []contract.InterfaceServe{{Name: "otlp", Protocol: "grpc", Port: 4317, Route: "size"}}
	rs := InterfaceRefusals(c, fsys)
	if !slices.ContainsFunc(rs, func(r refusal.Refusal) bool {
		return r.Code == refusal.InterfaceInvalid && r.Message == "The route size of serves[0] is not a need of the core."
	}) {
		t.Fatalf("got %+v", rs)
	}
}

func TestServesAllowIsAnyOrAStringListPath(t *testing.T) {
	good := map[string]any{"type": "string", "pattern": "^[a-z0-9-]+/[a-z0-9-]+$"}
	for name, tc := range map[string]struct {
		items map[string]any
		allow string
		ok    bool
	}{
		"any":                {nil, "any", true},
		"a list":             {good, "ingest.allow", true},
		"a pattern admits *": {map[string]any{"type": "string", "pattern": ".*"}, "ingest.allow", false},
		"no pattern":         {map[string]any{"type": "string"}, "ingest.allow", false},
		"a bad pattern":      {map[string]any{"type": "string", "pattern": "("}, "ingest.allow", false},
		"items not strings":  {map[string]any{"type": "integer", "pattern": "^a$"}, "ingest.allow", false},
		"not a list":         {good, "ingest.route", false},
		"no such path":       {good, "nowhere", false},
	} {
		got := servesFindingsOf(servesCore(tc.items), contract.InterfaceServe{Name: "otlp", Allow: tc.allow})
		if (got == nil) != tc.ok {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestServesNamesAreUnique(t *testing.T) {
	got := servesFindingsOf(coreSchema(), contract.InterfaceServe{Name: "otlp"}, contract.InterfaceServe{Name: "ui"}, contract.InterfaceServe{Name: "otlp"})
	if len(got) != 1 || got[0] != "serves names otlp twice" {
		t.Fatal(got)
	}
}
