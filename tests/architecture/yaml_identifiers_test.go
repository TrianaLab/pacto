package architecture

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"gopkg.in/yaml.v3"
)

// identifier is the shape of a value Pacto owns: lowerCamelCase, no space.
var identifier = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)

// versionLike is a version or a number written as a string ("16", "1.35"),
// which names an upstream release and has no camel shape.
var versionLike = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)

// upstreamValues mirror an upstream API's spelling, kept as that API writes
// them.
var upstreamValues = []string{
	"", // an unset value a schema enumerates
	// Kubernetes core: imagePullPolicy and Service type.
	"Always", "IfNotPresent", "Never", "ClusterIP", "NodePort", "LoadBalancer",
	// Kubernetes core enums the block settings and the chart's pod fields
	// mirror: LimitRange types, label-selector and toleration operators,
	// taint effects, seccomp/AppArmor profile types, fsGroupChangePolicy,
	// supplementalGroupsPolicy, procMount and Ingress pathType.
	"Container", "Pod", "PersistentVolumeClaim",
	"In", "NotIn", "Exists", "DoesNotExist", "Gt", "Lt", "Equal",
	"NoSchedule", "PreferNoSchedule", "NoExecute",
	"RuntimeDefault", "Unconfined", "Localhost", "OnRootMismatch",
	"Merge", "Strict", "Default", "Unmasked",
	"Prefix", "Exact", "ImplementationSpecific",
	// NetworkPolicy port protocols (an interface's network.protocol).
	"TCP", "UDP", "SCTP",
	// DNS record types.
	"A", "AAAA", "CNAME", "TXT",
	// Composition names a class selects: Kubernetes object names (DNS-1123).
	"vcluster-small", "vcluster-standard", "claude-sonnet-4-5", "gpt-oss-20b", "granite-3-1-8b", "otel-collector", "pacto-installation",
	"aws-secrets-manager", "azure-key-vault", "gcp-secret-manager",
	// Valkey's maxmemory-policy values.
	"allkeys-lru", "allkeys-lfu", "volatile-lru", "volatile-ttl",
	// A cron schedule, in cron's own syntax (the backup offering's default).
	"0 2 * * *",
	// The upstream project a starter offering names as its producer.
	"external-dns",
	// Crossplane provider API groups the chart refuses as a member grant.
	"secrets.crossplane.io", "kubernetes.crossplane.io", "kubernetes.m.crossplane.io",
	"OCIRepository", "Application", "HelmRelease", // the applier kinds a Stage block's applyRef names
	// Envoy Gateway's rate limit backend type (platform.gateway.rateLimit).
	"Redis",
}

// releasedValues shipped in a released pactoVersion (2.4 or older) before
// the identifier rule; renaming one breaks every contract that sets it.
// ponytail: kept until a contract major renames them with a migration.
var releasedValues = []string{
	"backup-recovery", "ci-cd", "code-quality", "incident-response", "not-done",
	"at-least-once", "at-most-once", "per-key",
	"auto-nonbreaking", // the Stage autonomy level the delivery CRD released, which a Stage block's startLevel names
}

// identifierRoots are the files that hold values a user writes in YAML or
// JSON: every block kind's contract schema, the chart's values schema and
// the starter catalog (offering parameter spaces, XRDs, catalog.yaml) and
// the kernel's own block kind schemas.
// ponytail: pkg/block/schema lands with 511-S9; a root not yet in the tree is skipped.
var identifierRoots = []string{"pkg/validation/schema", "pkg/block/schema", "catalog/starter", "integrations/kubernetes/charts/pacto-operator/values.schema.json"}

// TestYAMLValuesAreIdentifiers: every property key and enum value a user
// writes is an identifier (lowerCamelCase, no space) unless it mirrors an upstream API or
// shipped in a released contract, and no default string holds a space:
// human wording lives in a display label, never in the value.
func TestYAMLValuesAreIdentifiers(t *testing.T) {
	root := repoRoot(t)
	allowed := slices.Concat(upstreamValues, releasedValues)
	// Block kind names are the CLI's own tokens (pacto block plan golden-path).
	for _, k := range block.Kinds() {
		allowed = append(allowed, string(k.Kind))
	}
	checked := 0
	for _, r := range identifierRoots {
		err := filepath.WalkDir(filepath.Join(root, r), func(p string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) && p == filepath.Join(root, r) {
				return nil
			}
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".json") && !strings.HasSuffix(p, ".yaml") && !strings.HasSuffix(p, ".yml") {
				return err
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			for _, doc := range decodeAll(t, rel, data) {
				checked++
				for _, bad := range nonIdentifiers(doc, allowed) {
					t.Errorf("%s: %s", rel, bad)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if checked == 0 {
		t.Fatal("no file was read")
	}
}

// decodeAll is every document of a JSON or YAML file.
func decodeAll(t *testing.T, name string, data []byte) []any {
	t.Helper()
	if strings.HasSuffix(name, ".json") {
		var doc any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return []any{doc}
	}
	var out []any
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	for {
		var doc any
		if dec.Decode(&doc) != nil {
			return out
		}
		out = append(out, doc)
	}
}

// nonIdentifiers names each property key and enum value of node that is no
// identifier and is not allowed, and each default string that holds a space.
func nonIdentifiers(node any, allowed []string) []string {
	var out []string
	switch n := node.(type) {
	case map[string]any:
		if enum, ok := n["enum"].([]any); ok {
			for _, v := range enum {
				if s, ok := v.(string); ok && !identifier.MatchString(s) && !versionLike.MatchString(s) && !slices.Contains(allowed, s) {
					out = append(out, "enum value "+strconvQuote(s)+" is no lowerCamelCase identifier")
				}
			}
		}
		if props, ok := n["properties"].(map[string]any); ok {
			for k := range props {
				if !identifier.MatchString(k) && !slices.Contains(allowed, k) {
					out = append(out, "key "+strconvQuote(k)+" is no lowerCamelCase identifier")
				}
			}
		}
		if s, ok := n["default"].(string); ok && strings.ContainsAny(s, " \t\n") && !slices.Contains(allowed, s) {
			out = append(out, "default "+strconvQuote(s)+" holds a space: put the wording in a label")
		}
		for _, v := range n {
			out = append(out, nonIdentifiers(v, allowed)...)
		}
	case []any:
		for _, v := range n {
			out = append(out, nonIdentifiers(v, allowed)...)
		}
	}
	return out
}

func strconvQuote(s string) string { data, _ := json.Marshal(s); return string(data) }

// TestNonIdentifiersFlagsProse: the walker flags a property key or an enum
// value with a space or another shape and a default with a space, and passes
// identifiers, versions and allowed upstream values.
func TestNonIdentifiersFlagsProse(t *testing.T) {
	doc := map[string]any{"properties": map[string]any{
		"scope":     map[string]any{"enum": []any{"wholeCluster", "one namespace", "One", "16", "IfNotPresent", 3}, "default": "whole cluster"},
		"on-change": map[string]any{"enum": []any{"hold", "hold-and-notify"}},
	}}
	got := nonIdentifiers(doc, upstreamValues)
	if len(got) != 5 {
		t.Fatalf("%q", got)
	}
}
