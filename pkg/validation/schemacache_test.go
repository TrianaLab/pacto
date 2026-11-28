package validation

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func TestCompileBundleSchemaCache(t *testing.T) {
	saved := schemaCache.m
	t.Cleanup(func() { schemaCache.m = saved })
	schemaCache.m = map[string]*jsonschema.Schema{}

	bundle := fstest.MapFS{"schema.json": {Data: []byte(`{"type":"object"}`)}}
	first, err := CompileBundleSchema(bundle, "sha256:a", "schema.json")
	if err != nil {
		t.Fatal(err)
	}
	// The digest names the content, so the second read never touches the bundle.
	again, err := CompileBundleSchema(fstest.MapFS{}, "sha256:a", "schema.json")
	if err != nil || again != first {
		t.Fatalf("got (%p, %v), want the cached %p", again, err, first)
	}
	// No digest, no caching: the empty bundle is read and fails.
	if _, err := CompileBundleSchema(fstest.MapFS{}, "", "schema.json"); err == nil {
		t.Fatal("an undigested bundle must be read every time")
	}
	// A schema that does not parse is an error, never cached.
	if _, err := CompileBundleSchema(fstest.MapFS{"bad.json": {Data: []byte(`{`)}}, "sha256:c", "bad.json"); err == nil {
		t.Fatal("an unparsable schema compiled")
	}

	// A full cache is dropped before the next entry goes in.
	for i := range schemaCacheSize {
		schemaCache.m[string(rune('a'+i%26))+strings.Repeat("x", i)] = first
	}
	if _, err := CompileBundleSchema(bundle, "sha256:b", "schema.json"); err != nil {
		t.Fatal(err)
	}
	if len(schemaCache.m) != 1 {
		t.Fatalf("cache holds %d entries after eviction, want 1", len(schemaCache.m))
	}
}
