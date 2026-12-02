package producerpkg

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// CacheDir is where producer schemas are kept: producer-schema beside the
// OCI cache ($XDG_CACHE_HOME/pacto, else ~/.cache/pacto).
func CacheDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(filepath.Dir(oci.CacheDirFor(home)), "producer-schema")
}

// cached is the schema kept for digest, false when none is (or it does not
// read): an entry is keyed by digest, so it never serves another version.
func (r *Reader) cached(digest string) (producer.Schema, bool) {
	if r.CacheDir == "" || digest == "" {
		return producer.Schema{}, false
	}
	p := filepath.Join(r.CacheDir, digest+".json")
	if fi, err := os.Stat(p); err != nil || fi.Size() > MaxEntry {
		return producer.Schema{}, false
	}
	b, _ := os.ReadFile(p) // just statted; a race reads as a miss below
	var s producer.Schema
	return s, json.Unmarshal(b, &s) == nil
}

// keep writes s for digest, 0600; a cache that cannot be written keeps
// nothing, and an entry over MaxEntry is never read back.
func (r *Reader) keep(digest string, s producer.Schema) {
	if r.CacheDir == "" || digest == "" || os.MkdirAll(r.CacheDir, 0o700) != nil {
		return
	}
	b, _ := json.Marshal(s) // a schema decoded from JSON and YAML marshals
	_ = os.WriteFile(filepath.Join(r.CacheDir, digest+".json"), b, 0o600)
}
