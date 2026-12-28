package validation

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const modulePrefix = "github.com/trianalab/pacto/v5/"

// allowedInternal is the engine's internal-import ALLOWLIST. Any import under the
// module prefix that is not listed here fails the test. pkg/graph is allowed
// because crossfield.go uses the pure graph.ParseDependencyRef and pkg/graph is
// itself dependency-pure (verified). pkg/externalid is allowed because
// crossfield.go checks dependencies[].identity with the pure externalid.Parse.
// pkg/schemax is allowed because offering.go reads an offering schema's tiers
// with its pure schemax.TierAt; schemax imports only the standard library,
// yaml and pkg/refusal. pkg/refusal is allowed because the offering keyword
// rules answer catalog codes; it imports only the standard library.
// pkg/envoffering is allowed because offering_schema.go and environments.go
// read the cluster-producing interface; it imports only the standard library,
// pkg/contract and pkg/adapterkit.
// pkg/semver is allowed because crossfield.go parses versions with semver.Parse;
// it imports only the standard library and Masterminds semver.
// pkg/adapterkit is allowed because offering_interface.go reads an
// interface's embedded XRD and judges an adapter's extensions with the kit's
// own rules; it imports only the standard library, yaml, semver,
// pkg/contract, pkg/producer, pkg/refusal and pkg/schemax.
// pkg/producer is allowed because configref.go reads what an offering's
// producers file declares it gives the workload (one Outputs structure for
// check, plan and wiring) and offering_adapters.go reads an implementing
// offering's adapter bindings; it imports only the standard library, yaml,
// jsonschema, semver and pkg/refusal.
// pkg/decodememo is allowed because crossfield.go remembers whether each
// distinct interface spec decodes; it imports only the standard library.
// pkg/words is allowed because a refusal counts a noun through words.Count;
// it imports only the standard library.
// pkg/k8sname is allowed because fields.go judges a name by the RFC 1123
// label rule (the field rules every surface serves); it imports only regexp.
var allowedInternal = map[string]bool{
	modulePrefix + "pkg/contract":    true,
	modulePrefix + "pkg/evidence":    true,
	modulePrefix + "pkg/externalid":  true,
	modulePrefix + "pkg/finding":     true,
	modulePrefix + "pkg/graph":       true,
	modulePrefix + "pkg/schemax":     true,
	modulePrefix + "pkg/refusal":     true,
	modulePrefix + "pkg/envoffering": true,
	modulePrefix + "pkg/semver":      true,
	modulePrefix + "pkg/words":       true,
	modulePrefix + "pkg/adapterkit":  true,
	modulePrefix + "pkg/producer":    true,
	modulePrefix + "pkg/decodememo":  true,
	modulePrefix + "pkg/k8sname":     true,
}

// Impure imports the pure engine must never pull in, even from stdlib or outside
// the module. (The test file itself uses os, but _test.go files are skipped.)
var forbiddenExact = map[string]bool{"net": true, "net/http": true, "os": true}
var forbiddenPrefix = []string{"k8s.io/", "sigs.k8s.io/"}

// disallowedImport returns a non-empty reason when the import is disallowed, "" when allowed.
func disallowedImport(path string) string {
	if strings.HasPrefix(path, modulePrefix) {
		if !allowedInternal[path] {
			return "internal import not on allowlist (contract, evidence, externalid, finding, graph, schemax, refusal, envoffering, semver, adapterkit, producer, decodememo, k8sname)"
		}
		return ""
	}
	if forbiddenExact[path] {
		return "forbidden exact import (engine must stay pure)"
	}
	for _, bad := range forbiddenPrefix {
		if strings.HasPrefix(path, bad) {
			return "forbidden prefix import (engine must stay pure)"
		}
	}
	return ""
}

func TestEngineImportBoundary(t *testing.T) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(".", e.Name()), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if reason := disallowedImport(p); reason != "" {
				t.Errorf("%s imports disallowed %q: %s", e.Name(), p, reason)
			}
		}
	}
}

func TestDisallowedImport(t *testing.T) {
	cases := []struct {
		path string
		want string // "" = allowed, non-empty = reason
	}{
		// allowed: module-internal on allowlist
		{modulePrefix + "pkg/contract", ""},
		{modulePrefix + "pkg/evidence", ""},
		{modulePrefix + "pkg/finding", ""},
		{modulePrefix + "pkg/graph", ""},
		// allowed: stdlib (not forbidden)
		{"fmt", ""},
		{"strings", ""},
		// disallowed: module-internal not on allowlist
		{modulePrefix + "pkg/oci", "internal import not on allowlist (contract, evidence, externalid, finding, graph, schemax, refusal, envoffering, semver, adapterkit, producer, decodememo, k8sname)"},
		// disallowed: forbidden exact
		{"os", "forbidden exact import (engine must stay pure)"},
		{"net", "forbidden exact import (engine must stay pure)"},
		{"net/http", "forbidden exact import (engine must stay pure)"},
		// disallowed: forbidden prefix
		{"k8s.io/client-go", "forbidden prefix import (engine must stay pure)"},
		{"sigs.k8s.io/controller-runtime", "forbidden prefix import (engine must stay pure)"},
	}
	for _, tc := range cases {
		got := disallowedImport(tc.path)
		if tc.want == "" && got != "" {
			t.Errorf("disallowedImport(%q) = %q, want allowed (empty)", tc.path, got)
		}
		if tc.want != "" && got == "" {
			t.Errorf("disallowedImport(%q) = allowed, want %q", tc.path, tc.want)
		}
	}
}
