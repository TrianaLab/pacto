package schemax_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

func defaultsDoc(t *testing.T, s string) any {
	t.Helper()
	var doc any
	if err := json.Unmarshal([]byte(s), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestDefaultOutOfRange(t *testing.T) {
	doc := defaultsDoc(t, `{"type":"object","properties":{
		"sizeGi":{"type":"integer","minimum":1,"maximum":64,"default":900},
		"replicas":{"type":"integer","minimum":1,"default":3},
		"name":{"type":"string","pattern":"^[a-z]+$","default":"Bad Name"},
		"opts":{"type":"object","properties":{"ttl":{"type":"integer","maximum":10,"default":"ten"}}},
		"tags":{"type":"array","items":{"type":"string","default":7},"default":["a"]},
		"sample":{"type":"string","enum":["a"],"examples":[{"default":1}]}
	}}`)
	want := []string{"schema.properties.name", "schema.properties.opts.properties.ttl", "schema.properties.sizeGi", "schema.properties.tags.items"}
	if got := schemax.DefaultsOutOfRange(doc, validation.ValueAccepted); !slices.Equal(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestDefaultOutsideEnum(t *testing.T) {
	doc := defaultsDoc(t, `{"type":"object","properties":{
		"class":{"type":"string","enum":["small","large"],"default":"xl"},
		"tier":{"type":"string","enum":["gold"],"default":"gold"}
	}}`)
	if got := schemax.DefaultsOutOfRange(doc, validation.ValueAccepted); !slices.Equal(got, []string{"schema.properties.class"}) {
		t.Fatalf("got %v", got)
	}
}
