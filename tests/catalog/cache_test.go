package catalog

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// cacheSchemas are the cache offering's and the cache interface's
// parameter schemas, which carry the same rule.
func cacheSchemas(t *testing.T) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{"offering": offeringSchema(t, offering(t, "cache"))}
	for _, e := range entries(source(t), catalogpack.KindInterface) {
		if e.Name == "cache" {
			out["interface"] = offeringSchema(t, e)
		}
	}
	if out["interface"] == nil {
		t.Fatal("no cache interface")
	}
	return out
}

// TestCacheRuleRefusesReplicasWithoutPersistence: more than one replica
// with no persistence is refused with ReplicasNeedPersistence, whether
// persistence is false or left at its default, and one replica, or
// several with persistence, pass.
func TestCacheRuleRefusesReplicasWithoutPersistence(t *testing.T) {
	for name, doc := range cacheSchemas(t) {
		codes := func(values map[string]any) []string {
			var out []string
			for _, f := range validation.BlockFindings(doc, values, nil, nil, nil) {
				out = append(out, string(f.Code))
			}
			return out
		}
		refused := []string{string(refusal.ReplicasNeedPersistence)}
		for _, values := range []map[string]any{{"replicas": 3}, {"replicas": 2, "persistence": false}} {
			if got := codes(values); !slices.Equal(got, refused) {
				t.Errorf("%s: %v: %v, want %v", name, values, got, refused)
			}
		}
		for _, values := range []map[string]any{{}, {"replicas": 1}, {"replicas": 3, "persistence": true}} {
			if got := codes(values); got != nil {
				t.Errorf("%s: %v: %v", name, values, got)
			}
		}
	}
}

// cacheDefaults is the spec the cache XRD defaults to, as YAML flow
// pairs.
func cacheDefaults(t *testing.T) string {
	t.Helper()
	props := xrdSpec(t, filepath.Join(tree, "crossplane", "cache", "xrd.yaml"))["properties"].(map[string]any)
	var pairs []string
	for _, k := range []string{"memoryMiB", "replicas", "persistence", "evictionPolicy"} {
		pairs = append(pairs, fmt.Sprintf("%s: %v", k, props[k].(map[string]any)["default"]))
	}
	return strings.Join(pairs, ", ")
}

// xrdSpec is the spec schema of the XRD at path.
func xrdSpec(t *testing.T, path string) map[string]any {
	t.Helper()
	v := yamlDoc(t, path)["spec"].(map[string]any)["versions"].([]any)[0].(map[string]any)
	return v["schema"].(map[string]any)["openAPIV3Schema"].(map[string]any)["properties"].(map[string]any)["spec"].(map[string]any)
}

// TestCacheNeverReplicatesWithoutPersistence: the pinned valkey chart
// (1.0.0) fails to render when replica.enabled is on and persistence is
// off or has no size, and when persistence is off and has a size. Each
// starter composition, rendered with the XRD's defaults and with
// persistence on, never composes either: a cache without
// persistence runs one standalone server, a persistent one replicates
// onto a sized volume. Both XRDs refuse more than one replica without
// persistence.
func TestCacheNeverReplicatesWithoutPersistence(t *testing.T) {
	t.Parallel()
	specs := map[string]string{"defaults": cacheDefaults(t), "persistent": "memoryMiB: 256, replicas: 3, persistence: true, evictionPolicy: allkeys-lru"}
	for _, c := range []struct{ pkg, composition string }{{"cache", "valkey"}, {"adapters/cache/valkey/crossplane", "cache-valkey"}} {
		for name, spec := range specs {
			xr := "apiVersion: catalog.pacto.trianalab.io/v1\nkind: Cache\nmetadata: {name: orders-cache-staging, namespace: team-a}\n" +
				"spec: {" + spec + ", crossplane: {compositionRef: {name: " + c.composition + "}}}"
			values := render(t, renderCase{pkg: c.pkg, composition: c.composition, xr: xr}).composed["HelmRelease"]["spec"].(map[string]any)["values"].(map[string]any)
			replica := values["replica"].(map[string]any)
			persistence := values["persistence"].(map[string]any)
			if replica["enabled"] == true && (persistence["enabled"] != true || persistence["size"] == "") {
				t.Errorf("%s %s: replica %v with persistence %v fails the chart", c.pkg, name, replica, persistence)
			}
			// The chart refuses a size without persistence too.
			if size, sized := persistence["size"]; sized != (persistence["enabled"] == true) || (sized && size == "") {
				t.Errorf("%s %s: persistence %v: a size only with persistence on, and then always", c.pkg, name, persistence)
			}
			if want := name == "persistent"; replica["enabled"] != want {
				t.Errorf("%s %s: replica.enabled %v, want %v", c.pkg, name, replica["enabled"], want)
			}
		}
	}
	const rule = "self.replicas <= 1 || self.persistence"
	for _, xrd := range []string{"crossplane/cache/xrd.yaml", "interfaces/cache/crossplane/xrd.yaml"} {
		rules, _ := xrdSpec(t, filepath.Join(tree, xrd))["x-kubernetes-validations"].([]any)
		if !slices.ContainsFunc(rules, func(r any) bool {
			m, _ := r.(map[string]any)
			return m["rule"] == rule && strings.Contains(fmt.Sprint(m["message"]), string(refusal.ReplicasNeedPersistence))
		}) {
			t.Errorf("%s: no spec rule %q naming %s", xrd, rule, refusal.ReplicasNeedPersistence)
		}
	}
}

// TestUpstashCache: the upstash adapter composes one Terraform workspace
// that creates the database in the binding's primary region, with eviction
// on unless evictionPolicy is noeviction, writes the <name>-valkey-auth Secret
// and carries the host and port the workspace reports in the status.
func TestUpstashCache(t *testing.T) {
	t.Parallel()
	const pkg, comp = "adapters/cache/upstash/crossplane", "cache-upstash"
	xr := func(policy string) string {
		return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: Cache\nmetadata: {name: orders-cache-prod, namespace: team-a}\n" +
			"spec: {memoryMiB: 256, evictionPolicy: " + policy + ", extensions: {upstash: {primaryRegion: eu-west-1}}, crossplane: {compositionRef: {name: " + comp + "}}}"
	}
	observed := "apiVersion: tf.m.upbound.io/v1beta1\nkind: Workspace\nmetadata: {name: orders-cache-prod, namespace: team-a, annotations: {crossplane.io/composition-resource-name: workspace}}\n" +
		"status: {atProvider: {outputs: {host: eu1-fine-cat-1.upstash.io, port: \"6379\"}}}"
	for policy, eviction := range map[string]string{"allkeys-lru": "true", "noeviction": "false"} {
		r := render(t, renderCase{pkg: pkg, composition: comp, xr: xr(policy), observed: observed})
		ws := r.composed["Workspace"]["spec"].(map[string]any)
		vars := map[string]any{}
		for _, v := range ws["forProvider"].(map[string]any)["vars"].([]any) {
			vars[v.(map[string]any)["key"].(string)] = v.(map[string]any)["value"]
		}
		if vars["database"] != "team-a-orders-cache-prod" || vars["primary_region"] != "eu-west-1" || vars["eviction"] != eviction ||
			ws["writeConnectionSecretToRef"].(map[string]any)["name"] != "orders-cache-prod-valkey-auth" {
			t.Errorf("%s: workspace %v", policy, ws)
		}
		if st, _ := r.xr["status"].(map[string]any); st["host"] != "eu1-fine-cat-1.upstash.io" || st["port"] != 6379 || st["passwordSecretName"] != "orders-cache-prod-valkey-auth" {
			t.Errorf("%s: status %v", policy, st)
		}
	}
}
