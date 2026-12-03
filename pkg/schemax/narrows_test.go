package schemax_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// publisherDoc is the publisher's parameter schema the narrowing tests
// overlay: storageGi tunable up to 500, engine untiered (contract),
// region required, an object of labels and a list of zones.
const publisherDoc = `{"type":"object","additionalProperties":false,"required":["region"],"properties":{
	"storageGi":{"type":"integer","minimum":1,"maximum":500,"x-pacto-tier":"tunable"},
	"engine":{"type":"string","enum":["postgres","mysql"]},
	"region":{"type":"string","enum":["eu","us"]},
	"labels":{"type":"object","additionalProperties":{"type":"string"}},
	"zones":{"type":"array","items":{"type":"object","additionalProperties":false,"properties":{"name":{"type":"string"}}}}
}}`

// TestNarrowsRefusesWidening: each way an overlay would widen the
// publisher's parameter space, or mislead a reader about it, returns its
// path.
func TestNarrowsRefusesWidening(t *testing.T) {
	for _, tc := range []struct{ name, overlay, want string }{
		{"added property", `{"properties":{"backups":{"type":"boolean"}}}`, "schema.properties.backups"},
		{"added nested property", `{"properties":{"zones":{"items":{"properties":{"rack":{"type":"string"}}}}}}`, "schema.properties.zones.items.properties.rack"},
		{"added patternProperties", `{"patternProperties":{"^x-":{"type":"string"}}}`, "schema.patternProperties.^x-"},
		{"additionalProperties true", `{"additionalProperties":true}`, "schema.additionalProperties"},
		{"additionalProperties schema", `{"additionalProperties":{"type":"string"}}`, "schema.additionalProperties"},
		{"tier tunable over contract", `{"properties":{"engine":{"x-pacto-tier":"tunable"}}}`, "schema.properties.engine.x-pacto-tier"},
		{"tier tunable over untiered", `{"properties":{"region":{"x-pacto-tier":"tunable"}}}`, "schema.properties.region.x-pacto-tier"},
		{"dropped required", `{"required":["engine"]}`, "schema.required.region"},
		{"default outside publisher range", `{"properties":{"storageGi":{"maximum":900,"default":800}}}`, "schema.properties.storageGi.default"},
		{"default outside overlay enum", `{"properties":{"engine":{"enum":["postgres"],"default":"mysql"}}}`, "schema.properties.engine.default"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := schemax.Narrows(defaultsDoc(t, publisherDoc), defaultsDoc(t, tc.overlay), validation.ValueAccepted)
			if !slices.Equal(got, []string{tc.want}) {
				t.Fatalf("got %v, want [%s]", got, tc.want)
			}
		})
	}
}

// TestNarrowsAcceptsNarrowing: an overlay that only refuses more returns
// no path.
func TestNarrowsAcceptsNarrowing(t *testing.T) {
	for name, overlay := range map[string]string{
		"smaller max":                     `{"properties":{"storageGi":{"maximum":100,"default":20}}}`,
		"smaller enum":                    `{"properties":{"engine":{"enum":["postgres"]}}}`,
		"tier contract over tunable":      `{"properties":{"storageGi":{"x-pacto-tier":"contract"}}}`,
		"extra required":                  `{"required":["region","engine"]}`,
		"no-op overlay":                   `{}`,
		"closed where publisher is":       `{"additionalProperties":false,"properties":{"labels":{"additionalProperties":{"maxLength":8}}}}`,
		"narrower item":                   `{"properties":{"zones":{"items":{"properties":{"name":{"pattern":"^z"}}}}}}`,
		"items closed where publisher is": `{"properties":{"zones":{"items":{"additionalProperties":false}}}}`,
	} {
		if got := schemax.Narrows(defaultsDoc(t, publisherDoc), defaultsDoc(t, overlay), validation.ValueAccepted); len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
	open := defaultsDoc(t, `{"type":"object","properties":{"a":{"type":"string"}}}`)
	if got := schemax.Narrows(open, defaultsDoc(t, `{"additionalProperties":true}`), validation.ValueAccepted); len(got) != 0 {
		t.Errorf("an open publisher stays open: %v", got)
	}
}

// TestNarrowsChargesBoundsFirst: an overlay past the size bounds returns
// the breach alone, before any walk compares it with the publisher.
func TestNarrowsChargesBoundsFirst(t *testing.T) {
	deep := strings.Repeat(`{"properties":{"a":`, 33) + `{}` + strings.Repeat(`}}`, 33)
	got := schemax.Narrows(defaultsDoc(t, publisherDoc), defaultsDoc(t, deep), func(map[string]any, any) bool {
		t.Fatal("a value was judged before the bounds")
		return false
	})
	if len(got) != 1 || !strings.Contains(got[0], "nests deeper than 32") {
		t.Fatalf("got %v", got)
	}
}
