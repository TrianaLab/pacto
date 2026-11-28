package block

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/schemax"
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

func TestKindsRows(t *testing.T) {
	var kinds []Kind
	for _, k := range Kinds() {
		if len(k.Document) == 0 || k.Adapter == "" {
			t.Errorf("%s: %+v", k.Kind, k)
		}
		kinds = append(kinds, k.Kind)
	}
	if !reflect.DeepEqual(kinds, []Kind{KindService, KindOffering, KindGoldenPath}) {
		t.Fatalf("kinds %v", kinds)
	}
}
