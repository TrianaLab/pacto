package catalog

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/override"
)

// TestFullStackServiceFromHTTPPostgres is the package leg of the kind
// full-stack scenario (tests/acceptance/kind/starter-catalog-fullstack.sh):
// a service started from http-postgres with the Go skeleton and extended to
// also request a cache, a queue, an HTTPS route with its certificate,
// telemetry and backups validates against the catalog's own interfaces, and
// the skeleton with the scenario's extension (orders/ and wire.go, from
// tests/acceptance/kind/fullstack) passes go vet with the skeleton's own
// go.mod and go.sum, as fs_image builds it.
func TestFullStackServiceFromHTTPPostgres(t *testing.T) {
	s := source(t)
	dir := filepath.Join(t.TempDir(), "orders")
	versions := map[string]string{}
	for _, e := range entries(s, catalogpack.KindInterface) {
		versions[e.Name] = e.Version
	}
	iface := func(name string) string {
		return catalogsrc.SourceBase + "/catalog/interfaces/" + name + ":" + versions[name]
	}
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
	from := filepath.Join(tree, "golden-paths", "http-postgres")
	if _, err := s.Service().InitFrom(t.Context(), app.InitOptions{Dir: dir, Name: "orders", Owner: "team-a"},
		// A person approves the skeleton's Dockerfile.
		app.InitFrom{From: from, Skeleton: "go", Overrides: override.Overrides{Values: []map[string]any{values}}, ConfirmSensitive: func([]string) bool { return true }}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"main.go", "go.mod", "go.sum", "environments/staging.yaml", "environments/production.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("the created service has no %s: %v", f, err)
		}
	}
	extended := filepath.Join(t.TempDir(), "service")
	if err := os.CopyFS(extended, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	ext := filepath.Join("..", "acceptance", "kind", "fullstack")
	for from, to := range map[string]string{"orders/orders.go": "orders/orders.go", "wire.go.txt": "wire.go"} {
		raw, err := os.ReadFile(filepath.Join(ext, from))
		if err == nil {
			err = os.MkdirAll(filepath.Dir(filepath.Join(extended, to)), 0o755)
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(extended, to), raw, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	vet := exec.CommandContext(t.Context(), "go", "vet", "./...")
	vet.Dir, vet.Env = extended, append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=readonly", "CGO_ENABLED=0")
	if out, err := vet.CombinedOutput(); err != nil {
		t.Fatalf("the skeleton with the full-stack extension does not vet: %v\n%s", err, out)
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
