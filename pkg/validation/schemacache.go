package validation

import (
	"fmt"
	"io/fs"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// schemaCacheSize bounds the compiled bundle-schema cache.
const schemaCacheSize = 256

// schemaCache holds compiled bundle schemas keyed by (bundle digest, schema
// path). A digest names immutable content, so an entry never goes stale; a
// bundle without a digest is never cached.
// ponytail: the whole map is dropped when full, an LRU if a fleet ever holds more live schemas than the cap.
var schemaCache = struct {
	sync.Mutex
	m map[string]*jsonschema.Schema
}{m: map[string]*jsonschema.Schema{}}

// CompileBundleSchema reads the JSON Schema at path in bundleFS and compiles
// it the way validate does, or returns the compilation cached for the
// bundle digest. The observer judges running configurations with it.
func CompileBundleSchema(bundleFS fs.FS, digest, path string) (*jsonschema.Schema, error) {
	key := digest + "\x00" + path
	if digest != "" {
		schemaCache.Lock()
		cached, ok := schemaCache.m[key]
		schemaCache.Unlock()
		if ok {
			return cached, nil
		}
	}
	data, err := fs.ReadFile(bundleFS, path)
	if err != nil {
		return nil, fmt.Errorf("failed to read schema %q: %w", path, err)
	}
	compiled, err := compileConfigSchema(data)
	if err != nil {
		return nil, fmt.Errorf("failed to compile schema %q: %w", path, err)
	}
	if digest != "" {
		schemaCache.Lock()
		if len(schemaCache.m) >= schemaCacheSize {
			clear(schemaCache.m)
		}
		schemaCache.m[key] = compiled
		schemaCache.Unlock()
	}
	return compiled, nil
}
