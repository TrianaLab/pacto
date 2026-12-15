package block

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/predicate"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// TestInputSchemaMirrorsParams: the input schema stays closed with its
// tiers, enums and bounds, a writeOnly parameter becomes a Secret
// reference and a default outside its node's bounds is dropped.
func TestInputSchemaMirrorsParams(t *testing.T) {
	var params schemax.Doc
	_ = json.Unmarshal([]byte(`{"type":"object","additionalProperties":false,"properties":{
	  "class":{"type":"string","enum":["small","large"],"default":"small","x-pacto-tier":"tunable"},
	  "storageGi":{"type":"integer","minimum":10,"maximum":500,"default":900},
	  "zones":{"type":"array","items":[{"type":"string","default":"a"}]},
	  "password":{"type":"string","writeOnly":true,"default":"hunter2"}}}`), &params)
	var got map[string]any
	if err := json.Unmarshal(InputSchema(Block{Params: params}), &got); err != nil {
		t.Fatal(err)
	}
	props := got["properties"].(map[string]any)
	class, storage := props["class"].(map[string]any), props["storageGi"].(map[string]any)
	for name, ok := range map[string]bool{
		"closed":          got["additionalProperties"] == false,
		"enum and tier":   reflect.DeepEqual(class["enum"], []any{"small", "large"}) && class["x-pacto-tier"] == "tunable",
		"valid default":   class["default"] == "small",
		"bounds":          storage["minimum"] == float64(10) && storage["maximum"] == float64(500),
		"default dropped": storage["default"] == nil,
		"items kept":      props["zones"].(map[string]any)["items"].([]any)[0].(map[string]any)["default"] == "a",
		"secret ref":      jsonEqual(props["password"], secretRef()),
	} {
		if !ok {
			t.Errorf("%s: %v", name, got)
		}
	}
	if params["properties"].(map[string]any)["password"].(map[string]any)["writeOnly"] != true {
		t.Error("InputSchema changed the block's parameters")
	}
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// TestKindsRegisterSeventeen: every kind the domain model names is a row,
// in the order stories added them; a planned row carries its document and
// adapter, a pending one names the story that fills it.
func TestKindsRegisterSeventeen(t *testing.T) {
	var kinds []Kind
	for _, k := range Kinds() {
		if k.Pending == "" && (len(k.Document) == 0 || k.Adapter == "") || k.Person == nil || k.SchemaSource == "" {
			t.Errorf("%s: %+v", k.Kind, k)
		}
		kinds = append(kinds, k.Kind)
	}
	want := []Kind{KindService, KindOffering, KindGoldenPath, KindEnvironmentOffering, KindLadder, KindPolicy, KindAgentAccess,
		KindSettings, KindAdoption, KindSource, KindProducer, KindClusterMember, KindCatalog, KindPlacement, KindInterface, KindAdapter, KindStage}
	if !reflect.DeepEqual(kinds, want) {
		t.Fatalf("kinds %v", kinds)
	}
}

// TestEnvironmentKindSpecRow: the environment-offering row is filled: its
// document is the contract schema, Crossplane applies it, a delete or
// retire needs a person with EnvironmentDeleteNeedsPerson and an edit
// none (its plan decides), and its publish records the provision intent.
func TestEnvironmentKindSpecRow(t *testing.T) {
	i := slices.IndexFunc(Kinds(), func(s KindSpec) bool { return s.Kind == KindEnvironmentOffering })
	s := Kinds()[i]
	if s.Pending != "" || s.Adapter != "crossplane" || !s.Consumed || len(s.Document) == 0 || s.AuditPredicate != predicate.ProvisionIntent || s.InUseCode != refusal.EnvironmentInUse {
		t.Fatalf("%+v", s)
	}
	for action, want := range map[Action][]refusal.Code{ActionDelete: {refusal.EnvironmentDeleteNeedsPerson}, ActionRetire: {refusal.EnvironmentDeleteNeedsPerson}, ActionEdit: nil} {
		if got := s.Person(Change{Action: action}); !slices.Equal(got, want) {
			t.Errorf("%s: %v", action, got)
		}
	}
}

// TestClusterMemberKindSchemaIsItsDocument: the cluster-member row's schema
// is its own document at revision 1.
func TestClusterMemberKindSchemaIsItsDocument(t *testing.T) {
	i := slices.IndexFunc(Kinds(), func(s KindSpec) bool { return s.Kind == KindClusterMember })
	doc, rev, err := Kinds()[i].Schema(t.Context(), nil, Target{})
	if err != nil || rev != "1" || string(doc) != string(memberDocument) {
		t.Fatalf("%q %v", rev, err)
	}
}
