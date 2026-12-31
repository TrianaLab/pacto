package block

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// countingSpec is a kind whose schema answers the target's version and
// counts the reads.
func countingSpec(reads *int) KindSpec {
	return KindSpec{Kind: "fixture", Schema: func(_ context.Context, _ *Kernel, t Target) ([]byte, string, error) {
		*reads++
		return []byte(t.Ref.Version), t.Ref.Version, nil
	}}
}

func TestSchemaCacheKeyedByVersion(t *testing.T) {
	var reads int
	k, spec := NewKernel(Options{}), countingSpec(&reads)
	for _, v := range []string{"1", "2", "1", "2"} {
		doc, ver, err := k.schemaOf(context.Background(), spec, Target{Ref: Ref{Repo: "r", Version: v}})
		if err != nil || string(doc) != v || ver != v {
			t.Fatalf("%s: %q %q %v", v, doc, ver, err)
		}
	}
	if reads != 2 {
		t.Fatalf("reads = %d, want one per version", reads)
	}
}

func TestSchemaCacheBounded(t *testing.T) {
	var reads int
	k, spec := NewKernel(Options{}), countingSpec(&reads)
	at := func(i int) Target { return Target{Ref: Ref{Repo: "r", Version: strconv.Itoa(i)}} }
	for i := range maxSchemas + 1 {
		_, _, _ = k.schemaOf(context.Background(), spec, at(i))
	}
	if len(k.schemas) != maxSchemas || len(k.order) != maxSchemas {
		t.Fatalf("cache holds %d (%d in order), want %d", len(k.schemas), len(k.order), maxSchemas)
	}
	_, _, _ = k.schemaOf(context.Background(), spec, at(maxSchemas))
	_, _, _ = k.schemaOf(context.Background(), spec, at(0))
	if reads != maxSchemas+2 {
		t.Fatalf("reads = %d: the newest stays, the oldest was evicted", reads)
	}
}

func TestSchemaErrorIsNotCached(t *testing.T) {
	reads := 0
	spec := KindSpec{Kind: "fixture", SchemaSource: SchemaProducerCRD, Schema: func(context.Context, *Kernel, Target) ([]byte, string, error) {
		reads++
		return nil, "", errors.New("no CRD")
	}}
	k := NewKernel(Options{})
	for range 2 {
		got := k.schemaRead(context.Background(), spec, Change{Kind: "fixture"})
		if len(got) != 1 || got[0].Code != refusal.ClusterUnreachable {
			t.Fatalf("%+v", got)
		}
	}
	spec.SchemaSource = SchemaChartValues
	if got := k.schemaRead(context.Background(), spec, Change{Kind: "fixture"}); got[0].Code != refusal.RegistryUnreadable || reads != 3 {
		t.Fatalf("%+v after %d reads", got, reads)
	}
	if got := k.schemaRead(context.Background(), KindSpec{}, Change{}); got != nil {
		t.Fatalf("a kind with no schema refused %+v", got)
	}
}

func TestContractSchemaIsTheNewest(t *testing.T) {
	doc, v, err := contractSchema(context.Background(), nil, Target{})
	if err != nil || v != contract.Current() || string(doc) != string(validation.SchemaBytes()) {
		t.Fatalf("%q %v", v, err)
	}
}

// TestContractSchemaAtTheBlockVersion: a block declaring an older
// pactoVersion is explained from that version's schema, which names its
// version; a version this Pacto holds no schema for is unreadable.
func TestContractSchemaAtTheBlockVersion(t *testing.T) {
	svc := Block{Ref: pinned("reg.io/acme/api"), Kind: KindService, Name: "api", Contract: "2.2"}
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(svc)})
	page, err := k.Schema(t.Context(), svc.Ref, "", Page{Limit: MaxListPage})
	if err != nil || page.Version != "2.2" {
		t.Fatalf("%+v %v", page, err)
	}
	if _, err := k.Schema(t.Context(), svc.Ref, "breaks", Page{}); !isCode(err, refusal.ParameterNotDeclared) {
		t.Fatalf("a field only a newer schema holds is no field of a 2.2 block: %v", err)
	}
	if _, _, err := contractSchema(context.Background(), nil, Target{Contract: "9.9"}); err == nil {
		t.Fatal("a version with no schema is unreadable")
	}
}

// TestSchemaWalksArrayItems: an array's item fields read as name[].field
// and a path without the brackets names them too.
func TestSchemaWalksArrayItems(t *testing.T) {
	svc := Block{Ref: pinned("reg.io/acme/api"), Kind: KindService, Name: "api"}
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(svc)})
	for _, path := range []string{"interfaces.port", "interfaces[].port"} {
		page, err := k.Schema(t.Context(), svc.Ref, path, Page{})
		if err != nil || len(page.Fields) != 1 || page.Fields[0].Path != "interfaces[].port" {
			t.Fatalf("%s: %+v %v", path, page, err)
		}
	}
}

// TestSchemaBranchesLeaveThePagePartial: a oneOf, anyOf or allOf that was
// not walked leaves the page partial, and a path under it answers an empty
// partial page, never ParameterNotDeclared.
func TestSchemaBranchesLeaveThePagePartial(t *testing.T) {
	b := detailBlock(t)
	props := b.Params["properties"].(map[string]any)
	props["auth"] = map[string]any{"oneOf": []any{map[string]any{"properties": map[string]any{"token": map[string]any{"type": "string"}}}}}
	props["net"].(map[string]any)["anyOf"] = []any{}
	k, spec := NewKernel(Options{}), detailSpec(detailSchema, nil)
	page, err := k.schemaPage(t.Context(), spec, b, "auth.token", Page{})
	if err != nil || len(page.Fields) != 0 || page.Partial != "the oneOf, anyOf or allOf branches at auth were not read" {
		t.Fatalf("%+v %v", page, err)
	}
	if page, _ := k.schemaPage(t.Context(), spec, b, "", Page{}); page.Partial != "the oneOf, anyOf or allOf branches at auth, net were not read" {
		t.Fatalf("%+v", page)
	}
	// A path no skipped node can hold is still a definite answer.
	if _, err := k.schemaPage(t.Context(), spec, b, "storageG", Page{}); !isCode(err, refusal.ParameterNotDeclared) {
		t.Fatal(err)
	}
	b.Params["allOf"] = []any{}
	if page, _ := k.schemaPage(t.Context(), spec, b, "storageG", Page{}); page.Partial != "the oneOf, anyOf or allOf branches at the root were not read" {
		t.Fatalf("%+v", page)
	}
}

// TestOfferingWithoutReadParamsIsUnknown: an offering whose parameters
// were not read is never explained by the contract schema and a path is
// unknown, never ParameterNotDeclared; one with no parameters holds no
// field.
func TestOfferingWithoutReadParamsIsUnknown(t *testing.T) {
	k := NewKernel(Options{})
	b := Block{Ref: pinned("reg.io/acme/pg"), Kind: KindOffering, Name: "pg", ParamsUnread: "a ref"}
	page, err := k.schemaPage(t.Context(), specOf(KindOffering), b, "storageGi", Page{})
	if err != nil || len(page.Fields) != 0 || page.Partial != "a ref" {
		t.Fatalf("%+v %v", page, err)
	}
	b.ParamsUnread = ""
	if page, err := k.schemaPage(t.Context(), specOf(KindOffering), b, "", Page{}); err != nil || len(page.Fields) != 0 || page.Partial != "" {
		t.Fatalf("an offering with no parameters holds no field: %+v %v", page, err)
	}
	if _, err := k.schemaPage(t.Context(), specOf(KindOffering), b, "storageGi", Page{}); !isCode(err, refusal.ParameterNotDeclared) {
		t.Fatalf("a read parameter space that names no such field: %v", err)
	}
}

// detailSchema is a producer schema whose bound field carries the
// description and deprecation a parameter that states none inherits.
const detailSchema = `{"properties":{"spec":{"properties":{"size":{"type":"integer","description":"Disk in GiB.","deprecated":true}}}}}`

// detailBlock is an offering whose storageGi binds to spec.size and whose
// tier binds to nothing.
func detailBlock(t *testing.T) Block {
	t.Helper()
	return boundBlock(t, `{"storageGi":{"type":"integer","minimum":10,"maximum":100,"default":20},
		"tier":{"type":"string","enum":["gold","silver"],"description":"The tier."},
		"net":{"properties":{"cidr":{"type":"string"}},"required":["cidr"]}}`,
		"{fromFieldPath: spec.storageGi, toFieldPath: spec.size}")
}

// detailSpec is the offering row reading doc.
func detailSpec(doc string, err error) KindSpec {
	s := specOf(KindOffering)
	s.Schema = func(context.Context, *Kernel, Target) ([]byte, string, error) { return []byte(doc), "v1", err }
	return s
}

// TestSchemaDetailFields: each parameter reads with its type, enum,
// bounds, default, description, deprecation and required, and the field
// it binds to, whose description and deprecation it inherits.
func TestSchemaDetailFields(t *testing.T) {
	b := detailBlock(t)
	b.Params["required"] = []any{"storageGi"}
	page, err := NewKernel(Options{}).schemaPage(t.Context(), detailSpec(detailSchema, nil), b, "", Page{})
	if err != nil || len(page.Fields) != 3 || page.Next != "" {
		t.Fatalf("%+v %v", page, err)
	}
	for i, ok := range []func(FieldDetail) bool{wantCidr, wantStorage, wantTier} {
		if !ok(page.Fields[i]) {
			t.Errorf("field %d %+v", i, page.Fields[i])
		}
	}
	page, err = NewKernel(Options{}).schemaPage(t.Context(), KindSpec{Kind: KindOffering}, b, "", Page{})
	if err != nil || page.Fields[1].Binding != "" {
		t.Errorf("a kind with no schema or bindings binds nothing: %+v %v", page, err)
	}
	b.ParamsUnread = "a ref"
	if page, _ := NewKernel(Options{}).schemaPage(t.Context(), detailSpec("[]", nil), b, "", Page{}); page.Partial != "a ref" || page.Fields[1].Description != "" {
		t.Errorf("unread parameters keep the page partial: %+v", page)
	}
	if _, err := NewKernel(Options{}).schemaPage(t.Context(), detailSpec("", errors.New("no CRD")), b, "", Page{}); !isCode(err, refusal.ClusterUnreachable) {
		t.Errorf("an unread schema is refused: %v", err)
	}
}

// wantCidr, wantStorage and wantTier are whether each field of
// detailSchema reads as TestSchemaDetailFields expects.
func wantCidr(f FieldDetail) bool {
	return f.Path == "net.cidr" && f.Required && f.Type == "string" && f.Binding == ""
}

func wantStorage(f FieldDetail) bool {
	return f.Path == "storageGi" && *f.Minimum == 10 && *f.Maximum == 100 && f.Default == 20.0 && f.Required &&
		f.Binding == "spec.size" && f.Description == "Disk in GiB." && f.Deprecated && f.Reference == "none"
}

func wantTier(f FieldDetail) bool {
	return f.Description == "The tier." && len(f.Enum) == 2 && !f.Required && !f.Deprecated && f.Minimum == nil
}

// TestSchemaReferenceNoneWhenUndeclared: a block with no parameters
// explains its kind's schema, with the page the contract source declares;
// a source that declares none reads none.
func TestSchemaReferenceNoneWhenUndeclared(t *testing.T) {
	svc := Block{Ref: pinned("reg.io/acme/api"), Kind: KindService, Name: "api"}
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(svc).add(detailBlock(t))})
	page, err := k.Schema(t.Context(), svc.Ref, "service.name", Page{})
	if err != nil || len(page.Fields) != 1 || page.Fields[0].Reference != "https://pacto.run/latest/contract-reference/" || page.Fields[0].Type != "string" {
		t.Fatalf("%+v %v", page, err)
	}
	page, err = k.Schema(t.Context(), pinned("reg.io/acme/pg"), "storageGi", Page{})
	if err != nil || page.Fields[0].Reference != "none" {
		t.Fatalf("%+v %v", page, err)
	}
	if _, err := k.Schema(t.Context(), Ref{Repo: "reg.io/acme/api"}, "", Page{}); !isCode(err, refusal.BlockRefNotPinned) {
		t.Fatal(err)
	}
}

// TestSchemaPathUnknownIsParameterNotDeclared: a path naming no field is
// ParameterNotDeclared with the closest path; a path naming an object
// answers the fields under it.
func TestSchemaPathUnknownIsParameterNotDeclared(t *testing.T) {
	k, b := NewKernel(Options{}), detailBlock(t)
	_, err := k.schemaPage(t.Context(), detailSpec(detailSchema, nil), b, "storageG", Page{})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ParameterNotDeclared || r.Path != "storageG" || r.Closest != "storageGi" {
		t.Fatalf("%+v", err)
	}
	b.Params["properties"].(map[string]any)["bad"] = true // a property that is no schema node is no field
	if page, err := k.schemaPage(t.Context(), detailSpec(detailSchema, nil), b, "net", Page{}); err != nil || len(page.Fields) != 1 || page.Fields[0].Path != "net.cidr" {
		t.Fatalf("%+v %v", page, err)
	}
}

// TestSchemaDetailPaged: a page holds at most its limit and answers the
// next cursor; a cursor that is no position is ArgumentInvalid.
func TestSchemaDetailPaged(t *testing.T) {
	k, b, spec := NewKernel(Options{}), detailBlock(t), detailSpec(detailSchema, nil)
	var paths []string
	for cursor := ""; ; {
		page, err := k.schemaPage(t.Context(), spec, b, "", Page{Cursor: cursor, Limit: 2})
		if err != nil || len(page.Fields) > 2 {
			t.Fatalf("%+v %v", page, err)
		}
		for _, f := range page.Fields {
			paths = append(paths, f.Path)
		}
		if cursor = page.Next; cursor == "" {
			break
		}
	}
	if strings.Join(paths, " ") != "net.cidr storageGi tier" {
		t.Fatal(paths)
	}
	for _, c := range []string{"x", "-1", "4"} {
		if _, err := k.schemaPage(t.Context(), spec, b, "", Page{Cursor: c}); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%s: %v", c, err)
		}
	}
}

// TestSchemaReadTargetsTheEditedBlock: an edit reads the kind's schema at
// the exact ref it pins; any other change at its repository and version.
func TestSchemaReadTargetsTheEditedBlock(t *testing.T) {
	var got []Target
	spec := KindSpec{Kind: "fixture", Schema: func(_ context.Context, _ *Kernel, tg Target) ([]byte, string, error) {
		got = append(got, tg)
		return []byte("{}"), "1", nil
	}}
	k, edited := NewKernel(Options{}), pinned("reg.io/acme/pg")
	k.schemaRead(context.Background(), spec, Change{Name: "pg", Registry: "reg.io/acme", Version: "2.0.0"})
	k.schemaRead(context.Background(), spec, Change{Name: "reg.io/acme/pg:1.0.0", Edit: &Edit{Block: &edited}})
	if len(got) != 2 || got[0].Ref != (Ref{Repo: "reg.io/acme/pg", Version: "2.0.0"}) || got[1].Ref != edited {
		t.Fatalf("%+v", got)
	}
}

// isCode is whether err is a refusal with code.
func isCode(err error, code refusal.Code) bool {
	r, ok := refusal.As(err)
	return ok && r.Code == code
}

// TestAKindsBareNameReadsItsDocument (R14-31, RC80): a kind's bare name
// explains the kind's own document on every surface, producer included,
// and a block with no consumer parameters answers its kind's document as
// its input schema, never null; a refusal about a value names the command
// that reads it.
func TestAKindsBareNameReadsItsDocument(t *testing.T) {
	r := Ref{Repo: string(KindProducer)}
	if KindSchemaRef(r) == nil || KindSchemaRef(Ref{Repo: "acme/x"}) != nil {
		t.Fatal("a kind's bare name and only it reads its document")
	}
	page, err := NewKernel(Options{}).schemaPage(t.Context(), specOf(KindProducer), Block{Ref: r, Kind: KindProducer}, "", Page{})
	if err != nil {
		t.Fatalf("%+v %v", page, err)
	}
	if got := string(InputSchema(Block{Kind: KindProducer})); got == "null" || got == "" {
		t.Fatalf("a producer's input schema: %s", got)
	}
	if got := refusal.InputSchemaCommand("oci://reg.io/a b"); got != "pacto block get 'oci://reg.io/a b' --detail input_schema" {
		t.Fatal(got)
	}
}

// TestSchemaShowsEveryEnforcedConstraint (unified audit R11-33, RC19): a
// list field's explanation carries every constraint its schema node holds,
// on the list and on each item, from the same node the validator reads.
func TestSchemaShowsEveryEnforcedConstraint(t *testing.T) {
	doc := map[string]any{"type": "object", "properties": map[string]any{"securityGroups": map[string]any{
		"type": "array", "minItems": 1, "maxItems": 5, "uniqueItems": true,
		"items": map[string]any{"type": "string", "pattern": "^sg-[0-9a-f]+$", "maxLength": 20},
	}}}
	fs, _ := walkFields(doc, "none")
	var list, item *FieldDetail
	for i := range fs {
		switch fs[i].Path {
		case "securityGroups":
			list = &fs[i]
		case "securityGroups[]":
			item = &fs[i]
		}
	}
	if list == nil || list.Constraints["minItems"] != 1 || list.Constraints["maxItems"] != 5 || list.Constraints["uniqueItems"] != true {
		t.Fatalf("the list: %+v", list)
	}
	if item == nil || item.Constraints["pattern"] != "^sg-[0-9a-f]+$" || item.Constraints["maxLength"] != 20 || !under(item.Path, "securityGroups") {
		t.Fatalf("the items: %+v", item)
	}
}
