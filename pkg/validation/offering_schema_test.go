package validation

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// deepSchema is a closed schema whose subschemas nest depth deep, its leaf
// leaf.
func deepSchema(depth int, leaf map[string]any) map[string]any {
	node := leaf
	for range depth - 1 {
		node = map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"n": node}}
	}
	return node
}

// offeringWith is an offering contract whose one configuration's schema is
// doc, with its bundle.
func offeringWith(t *testing.T, doc map[string]any) (*contract.Contract, fstest.MapFS) {
	t.Helper()
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	c := validV20Contract()
	c.Service.Offering = "cache"
	c.Configurations = []contract.Configuration{{Name: "default", Schema: "schema.json"}}
	return c, fstest.MapFS{"schema.json": {Data: data}}
}

// codesOf is the codes of r's errors.
func codesOf(r ValidationResult) []string {
	var out []string
	for _, e := range r.Errors {
		out = append(out, e.Code)
	}
	return out
}

// TestBoundsChargedBeforeCompile: an offering schema past the depth bound
// is refused SchemaTooLarge before anything compiles it, so a schema that
// would not compile either reads that one code, at check and at the plan.
func TestBoundsChargedBeforeCompile(t *testing.T) {
	doc := deepSchema(schemax.MaxDepth+1, map[string]any{"type": "string", "pattern": "("})
	c, fsys := offeringWith(t, doc)
	var r ValidationResult
	validateConfigSchemaContent(c, fsys, &r)
	if got := codesOf(r); len(got) != 1 || got[0] != string(refusal.SchemaTooLarge) || !strings.Contains(r.Errors[0].Message, "nests deeper than 32 schemas. Next: ") {
		t.Fatalf("check: %+v", r.Errors)
	}
	if got := BlockFindings(doc, nil, nil, nil, nil); len(got) != 1 || got[0].Code != "SchemaTooLarge" || got[0].Field != "values" {
		t.Fatalf("plan: %+v", got)
	}
	// Within the bounds, the same leaf is the schema's compile error.
	c, fsys = offeringWith(t, deepSchema(schemax.MaxDepth, map[string]any{"type": "string", "pattern": "("}))
	r = ValidationResult{}
	validateConfigSchemaContent(c, fsys, &r)
	if got := codesOf(r); len(got) != 1 || got[0] != "INVALID_CONFIG_SCHEMA" {
		t.Fatalf("within bounds: %+v", r.Errors)
	}
}

// TestOfferingSchemaRules: an offering's own schema is judged with the
// plan's codes, one error per open schema and per bad default, and a
// configuration with a ref is OfferingClaimsDirectly; a service that
// offers nothing, a file that is no JSON and a schema past the bounds (the
// cross-field stage's) are not judged here.
func TestOfferingSchemaRules(t *testing.T) {
	c, fsys := offeringWith(t, map[string]any{"type": "object", "properties": map[string]any{
		"a": map[string]any{"type": "integer", "maximum": 1, "default": 2},
		"b": map[string]any{"type": "string", "enum": []any{"x"}, "default": "y"},
	}})
	c.Configurations = append(c.Configurations, contract.Configuration{Name: "refd", Ref: "oci://reg.example/x:1.0.0"})
	r := OfferingSchemaRules(c, fsys)
	want := []string{"OfferingSchemaOpen", "DefaultOutOfRange", "DefaultOutOfRange", "OfferingClaimsDirectly"}
	if got := codesOf(r); strings.Join(got, ",") != strings.Join(want, ",") || r.Errors[1].Path != "configurations[0].schema" ||
		!strings.HasPrefix(r.Errors[1].Message, "the default at schema.properties.a of the parameter schema schema.json is outside its own field. Next: ") {
		t.Fatalf("got %+v", r.Errors)
	}
	// Cross-field leaves these to pacto check: a published revision stays valid.
	var cross ValidationResult
	validateConfigSchemaContent(c, fsys, &cross)
	if len(cross.Errors) != 0 {
		t.Fatalf("cross-field: %+v", cross.Errors)
	}
	if got := BlockFindings(map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"a": map[string]any{"type": "integer", "maximum": 1, "default": 2},
	}}, nil, nil, nil, nil); len(got) != 1 || got[0].Code != "DefaultOutOfRange" {
		t.Fatalf("plan: %+v", got)
	}
	svc := *c
	svc.Service.Offering = ""
	if r := OfferingSchemaRules(&svc, fsys); len(r.Errors) != 0 {
		t.Fatalf("a service: %+v", r.Errors)
	}
	if r := OfferingSchemaRules(c, nil); len(r.Errors) != 0 {
		t.Fatalf("no bundle: %+v", r.Errors)
	}
	big, bigFS := offeringWith(t, deepSchema(schemax.MaxDepth+1, map[string]any{"type": "string"}))
	if r := OfferingSchemaRules(big, bigFS); len(r.Errors) != 0 {
		t.Fatalf("past the bounds: %+v", r.Errors)
	}
	fsys["schema.json"] = &fstest.MapFile{Data: []byte("{not json")}
	if r := OfferingSchemaRules(c, fsys); len(r.Errors) != 1 || r.Errors[0].Code != "OfferingClaimsDirectly" {
		t.Fatalf("not JSON: %+v", r.Errors)
	}
	cross = ValidationResult{}
	validateConfigSchemaContent(c, fsys, &cross)
	if got := codesOf(cross); len(got) != 1 || got[0] != "INVALID_CONFIG_JSON" {
		t.Fatalf("not JSON: %+v", cross.Errors)
	}
}

// inferredOfferingRecord is the record of an offering Pacto inferred, as
// the XRD mapper writes it.
var inferredOfferingRecord = (&contract.InferredRecord{Format: contract.InferredRecordFormat,
	Fields: []contract.Inferred{{Field: "service.offering", Value: "cache", Source: "object.yaml", Confidence: contract.ConfidenceLikely}}}).Marshal()

// TestInferredOfferingSchemaWarns: an inferred offering describes what
// runs, so its open or oversized schema is a warning naming the same code,
// never an error; acceptance refuses it.
func TestInferredOfferingSchemaWarns(t *testing.T) {
	c, fsys := offeringWith(t, map[string]any{"type": "object"})
	fsys[contract.InferredRecordFile] = &fstest.MapFile{Data: inferredOfferingRecord}
	if r := OfferingSchemaRules(c, fsys); len(r.Errors) != 0 || len(r.Warnings) != 1 || r.Warnings[0].Code != string(refusal.OfferingSchemaOpen) {
		t.Fatalf("errors %+v warnings %+v", r.Errors, r.Warnings)
	}
	c, fsys = offeringWith(t, deepSchema(schemax.MaxDepth+1, map[string]any{"type": "string"}))
	fsys[contract.InferredRecordFile] = &fstest.MapFile{Data: inferredOfferingRecord}
	var r ValidationResult
	validateConfigSchemaContent(c, fsys, &r)
	if len(r.Errors) != 0 || len(r.Warnings) != 1 || r.Warnings[0].Code != string(refusal.SchemaTooLarge) {
		t.Fatalf("errors %+v warnings %+v", r.Errors, r.Warnings)
	}
}

// TestDeclaredOfferingWithRecordRefuses: every local contract at 2.5 or
// later carries a record of what its folder completed, so a record that
// infers no offering, a declared one and an unreadable one leave an open
// schema an error.
func TestDeclaredOfferingWithRecordRefuses(t *testing.T) {
	declared := &contract.InferredRecord{Format: contract.InferredRecordFormat,
		Fields:      []contract.Inferred{{Field: "service.offering", Value: "cache", Source: "object.yaml", Confidence: contract.ConfidenceLikely}},
		Declaration: &contract.InferredDeclaration{}}
	for name, rec := range map[string][]byte{
		"folder completion": (&contract.InferredRecord{Format: contract.InferredRecordFormat}).Marshal(),
		"declared":          declared.Marshal(),
		"unreadable":        []byte("{}"),
	} {
		c, fsys := offeringWith(t, map[string]any{"type": "object"})
		fsys[contract.InferredRecordFile] = &fstest.MapFile{Data: rec}
		if r := OfferingSchemaRules(c, fsys); len(r.Warnings) != 0 || strings.Join(codesOf(r), ",") != string(refusal.OfferingSchemaOpen) {
			t.Fatalf("%s: errors %+v warnings %+v", name, r.Errors, r.Warnings)
		}
	}
}

// TestOfferingSchemaRulesClusterInterface: an offering that declares it
// produces a cluster is refused with ClusterInterfaceMissing until its
// bundle holds the interface files, and its target list must be a closed
// enum (OfferingSchemaOpen); an offering that produces none is not judged.
func TestOfferingSchemaRulesClusterInterface(t *testing.T) {
	mark := map[string]any{"apiVersion": "example.io/v1", "kind": "ProviderConfig"}
	c, fsys := offeringWith(t, map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"target": map[string]any{"type": "string", envoffering.KeywordProviderConfig: mark},
	}})
	if r := OfferingSchemaRules(c, fsys); len(r.Errors) != 0 {
		t.Fatalf("no cluster: %+v", r.Errors)
	}
	c.Capabilities = []contract.Capability{{Type: contract.CapabilityExtension, Ref: envoffering.Capability}}
	r := OfferingSchemaRules(c, fsys)
	if got := codesOf(r); strings.Join(got, ",") != "OfferingSchemaOpen,ClusterInterfaceMissing" || r.Errors[1].Path != "capabilities" ||
		!strings.Contains(r.Errors[0].Message, "target list of the parameter schema schema.json is open: target: ") ||
		!strings.Contains(r.Errors[1].Message, "lacks status.cluster.uid, status.cluster.oidcIssuer, status.cluster.memberKeyID, connection secret key kubeconfig") {
		t.Fatalf("got %+v", r.Errors)
	}
	str := map[string]any{"type": "string"}
	status, _ := json.Marshal(map[string]any{"properties": map[string]any{"cluster": map[string]any{"properties": map[string]any{"uid": str, "oidcIssuer": str, "memberKeyID": str}}}})
	fsys[envoffering.StatusSchemaFile] = &fstest.MapFile{Data: status}
	fsys[envoffering.ConnectionKeysFile] = &fstest.MapFile{Data: []byte(`["kubeconfig"]`)}
	closed, _ := json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"target": map[string]any{"type": "string", "enum": []any{"in-cluster"}, envoffering.KeywordProviderConfig: mark},
	}})
	fsys["schema.json"] = &fstest.MapFile{Data: closed}
	if r := OfferingSchemaRules(c, fsys); len(r.Errors) != 0 {
		t.Fatalf("complete: %+v", r.Errors)
	}
}
