package schemax

import (
	"reflect"
	"testing"
)

func TestSlotsReadsNeedsAtAnyDepth(t *testing.T) {
	got := Slots(decode(t, `{"properties":{"storage":{"type":"string","x-pacto-dependency":"bucket"},
"ui":{"properties":{"route":{"type":"string","x-pacto-dependency":"http-route","description":"The route."}}}}}`))
	want := []Slot{{Path: "storage", Kind: SlotNeed, Offering: "bucket"}, {Path: "ui.route", Kind: SlotNeed, Offering: "http-route", Description: "The route."}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestSlotsReadsUsesWithFills(t *testing.T) {
	got := Slots(decode(t, `{"properties":{"backend":{"type":"string","x-pacto-service":"otlp","x-pacto-fills":{"endpoint":"endpoints.otlp"}},
"other":{"type":"string","x-pacto-service":"gateway","x-pacto-fills":{"target":3}},
"plain":{"type":"string","x-pacto-service":"gateway"}}}`))
	want := []Slot{{Path: "backend", Kind: SlotUse, Serves: "otlp", Fills: map[string]string{"endpoint": "endpoints.otlp"}},
		{Path: "other", Kind: SlotUse, Serves: "gateway"}, {Path: "plain", Kind: SlotUse, Serves: "gateway"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestSlotsMarksRequired(t *testing.T) {
	got := Slots(decode(t, `{"required":["database"],"properties":{"database":{"x-pacto-dependency":"postgresql"},"storage":{"x-pacto-dependency":"bucket"}}}`))
	if len(got) != 2 || !got[0].Required || got[1].Required {
		t.Fatalf("got %+v", got)
	}
}

func TestExtensionSlotsCarryTheAdapter(t *testing.T) {
	got := ExtensionSlots("openbao", decode(t, `{"properties":{"ui":{"properties":{"route":{"x-pacto-dependency":"http-route"}}}}}`))
	if len(got) != 1 || got[0].Adapter != "openbao" || got[0].Path != "ui.route" {
		t.Fatalf("got %+v", got)
	}
}

func TestSlotsIgnoresNonStringKeywords(t *testing.T) {
	if got := Slots(decode(t, `{"properties":{"a":{"x-pacto-dependency":3},"b":{"x-pacto-service":true},"c":{"x-pacto-dependency":"Not A Label"}}}`)); got != nil {
		t.Fatalf("got %+v", got)
	}
}

func TestSlotsNilForNoSlots(t *testing.T) {
	if got := Slots(decode(t, `{"properties":{"size":{"type":"integer"}}}`)); got != nil {
		t.Fatalf("got %+v", got)
	}
	if got := Slots(Doc{"properties": map[string]any{"a": map[string]any{"x-pacto-dependency": "bucket"}}}); len(got) != 1 {
		t.Fatalf("a Doc read %+v", got)
	}
	if Slots(nil) != nil || ExtensionSlots("x", nil) != nil {
		t.Fatal("nil doc read slots")
	}
}

func TestSlotValue(t *testing.T) {
	values := map[string]any{"backend": "obs", "ui": map[string]any{"route": "web"}, "flat": "x"}
	for path, want := range map[string]any{"backend": "obs", "ui.route": "web", "flat.deeper": nil, "missing": nil} {
		if got := (Slot{Path: path}).Value(values); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}
