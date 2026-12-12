package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/override"
)

// TestFullStackServiceFromHTTPPostgres is the package leg of the kind
// full-stack scenario (tests/acceptance/kind/starter-catalog-fullstack.sh):
// a service started from http-postgres with the Go skeleton and extended to
// also request a cache, a queue, an HTTPS route with its certificate,
// telemetry and backups validates against the catalog's own interfaces, and
// the skeleton's main.go the scenario replaces is there to replace.
func TestFullStackServiceFromHTTPPostgres(t *testing.T) {
	s := source(t)
	dir := filepath.Join(t.TempDir(), "orders")
	iface := func(name string) string { return catalogsrc.SourceBase + "/catalog/interfaces/" + name + ":1.0.0" }
	conf := func(name, ref string, values map[string]any) map[string]any {
		return map[string]any{"name": name, "ref": "oci://" + iface(ref), "configuration": "provisioning", "required": true, "values": values}
	}
	host := "orders.apps.e2e.test"
	values := map[string]any{"configurations": []any{
		conf("database", "postgresql", map[string]any{"class": "small", "version": "17", "backupBucket": "backups"}),
		conf("backups", "bucket", map[string]any{"quotaGi": 10}),
		conf("cache", "cache", map[string]any{"memoryMiB": 128}),
		conf("queue", "queue", map[string]any{}),
		conf("route", "http-route", map[string]any{"host": host, "visibility": "public", "tls": map[string]any{"certificate": "tls"}}),
		conf("tls", "certificate", map[string]any{"host": host, "issuer": "e2e-ca"}),
		conf("telemetry", "observability", map[string]any{"endpoint": "https://otlp.apps.e2e.test", "samplingRatio": 1}),
		conf("snapshots", "backup", map[string]any{"method": "databaseNative", "storageLocation": "default", "retentionDays": 1}),
	}}
	from := filepath.Join(tree, "templates", "http-postgres")
	if _, err := s.Service().InitFrom(t.Context(), app.InitOptions{Dir: dir, Name: "orders", Owner: "team-a"},
		app.InitFrom{From: from, Skeleton: "go", Overrides: override.Overrides{Values: []map[string]any{values}}}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"main.go", "go.mod", "environments/staging.yaml", "environments/production.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("the created service has no %s: %v", f, err)
		}
	}
	r, err := s.Service().Validate(t.Context(), app.ValidateOptions{Path: dir})
	if err != nil || !r.Valid {
		t.Fatalf("the extended service does not validate: %v %v", err, r.Errors)
	}
	// The added configurations are checked, not carried: a cache below the
	// interface's 64 MiB is refused at creation.
	values["configurations"].([]any)[2] = conf("cache", "cache", map[string]any{"memoryMiB": 32})
	if _, err := s.Service().InitFrom(t.Context(), app.InitOptions{Dir: filepath.Join(t.TempDir(), "orders"), Name: "orders", Owner: "team-a"},
		app.InitFrom{From: from, Skeleton: "go", Overrides: override.Overrides{Values: []map[string]any{values}}}); err == nil || !strings.Contains(err.Error(), "memoryMiB") {
		t.Fatalf("a 32 MiB cache was not refused: %v", err)
	}
}
