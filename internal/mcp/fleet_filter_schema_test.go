package mcp

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The declared input schemas of pacto_fleet_search and pacto_fleet_status keep
// their names and types, and every property decodes into the handler's
// arguments: a name the arguments lose would read as "filter not requested".
func TestFleetFilterSchemaGolden(t *testing.T) {
	for _, tc := range []struct {
		schema any
		args   func() any
		golden string
	}{
		{fleetSearchTool().InputSchema, func() any { return new(fleetSearchArgs) },
			"business_domain:string compliance:string cursor:string declaration:string has_capability:boolean has_dependency:boolean installation:string " +
				"label:array limit:integer not_ready:boolean offering:string offset:integer owner:string page_size:integer ready:boolean scope:string " +
				"source:string status:string template:string text:string workload:string"},
		{fleetStatusTool().InputSchema, func() any { return new(fleetStatusArgs) },
			"cursor:string golden_path_deployed:boolean installation:string invalid:boolean lifecycle:boolean limit:integer missing_readiness:boolean " +
				"needs_attention:boolean non_compliant:boolean page_size:integer stale:boolean undeclared:boolean unknown:boolean unowned:boolean " +
				"unresolved_deps:boolean unsatisfied_ranges:boolean"},
	} {
		props := tc.schema.(map[string]any)["properties"].(map[string]any)
		var got []string
		for _, name := range slices.Sorted(maps.Keys(props)) {
			typ := props[name].(map[string]any)["type"]
			if ts, ok := typ.([]string); ok { // nullable: ["string", "null"]
				typ = ts[0]
			}
			got = append(got, name+":"+typ.(string))
			sample := map[string]any{"string": "x", "boolean": true, "integer": 3, "array": []string{"a=b"}}[typ.(string)]
			raw, _ := json.Marshal(map[string]any{name: sample})
			a := tc.args()
			if err := json.Unmarshal(raw, a); err != nil || reflect.ValueOf(a).Elem().IsZero() {
				t.Errorf("%s does not decode into %T (%v)", name, a, err)
			}
		}
		if g := strings.Join(got, " "); g != tc.golden {
			t.Errorf("schema\n got %s\nwant %s", g, tc.golden)
		}
	}
}
