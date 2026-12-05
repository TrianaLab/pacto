package catalog

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// renamed is one Composition the migration to interfaces renamed (D20): the
// legacy one (in the interface package) and the adapter's that replaces it,
// each with the XR spec, required and observed resources it renders with.
type renamed struct {
	oldPkg, oldComp, newPkg, newComp string
	oldSpec, newSpec                 string // the XR spec fields, YAML flow, the compositionRef aside
	required, observed               []string
}

// rdsSecret is the connection Secret an RDS composite already composed,
// so both renders keep its master password instead of drawing one.
const rdsSecret = "apiVersion: v1\nkind: Secret\nmetadata: {name: orders-db-prod-app, namespace: team-a, annotations: {crossplane.io/composition-resource-name: secret}}\ndata: {password: c2VjcmV0}"

// legacyPick is the ConfigMap the legacy postgresql Compositions read the
// platform team's producer pick from, with data as its keys.
func legacyPick(data string) string {
	return "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: pacto-producer-postgresql, namespace: crossplane-system}\ndata: {" + data + "}"
}

// renames are every renamed Composition of the migrated interfaces, the
// postgresql split per adapter included, with and without a restore.
func renames() []renamed {
	const restore = ", backupBucket: backups, restore: {pointInTime: \"2026-11-30T10:00:00Z\", targetNamespace: team-a}"
	pick := legacyPick(`producer: rds, region: eu-west-1, subnetGroup: data, securityGroups: "sg-1,sg-2"`)
	var out []renamed
	for _, class := range []string{"small", "medium", "large"} {
		for _, extra := range []string{"", restore} {
			spec := "version: \"17\", storageGi: 20, backupRetentionDays: 14" + extra
			out = append(out,
				renamed{"postgresql", class, cnpgPkg, "postgresql-cloudnativepg-" + class, spec, spec, nil, nil},
				renamed{"postgresql", class, rdsPkg, "postgresql-aws-rds-" + class, spec, spec + ", extensions: {awsRds: " + rdsNetwork + "}", []string{pick}, []string{rdsSecret}})
		}
	}
	for _, class := range []string{"vcluster-small", "vcluster-standard"} {
		spec := "kubernetesVersion: '1.36', ttlHours: 48"
		out = append(out, renamed{"vcluster", class, "adapters/vcluster/vcluster/crossplane", "vcluster-vcluster-" + class, spec, spec, []string{member("")}, nil})
	}
	lists := listsWithModels(nil, nil, nil, []string{"gpt-oss-20b", "granite-3-1-8b", "claude-sonnet-4-5"})
	spec := "requestsPerMinute: 60, maxContextTokens: 8192, providerAuthRef: anthropic"
	for adapter, classes := range map[string][]string{"kserve": {"gpt-oss-20b", "granite-3-1-8b"}, "envoy-ai-gateway": {"claude-sonnet-4-5"}} {
		for _, class := range classes {
			out = append(out, renamed{"model", class, "adapters/model/" + adapter + "/crossplane", "model-" + adapter + "-" + class, spec, spec, []string{lists}, nil})
		}
	}
	return out
}

// TestRenamedCompositionsComposeTheSame (D20): each adapter Composition
// composes exactly what the legacy Composition (or its producer branch) it
// replaces composed for the same composite, names and composition
// resource names included, and reports the same status, so moving a
// composite to its adapter on its next provision changes nothing it runs.
func TestRenamedCompositionsComposeTheSame(t *testing.T) {
	for _, c := range renames() {
		name := c.newComp
		if strings.Contains(c.oldSpec, "restore") {
			name += "/restore"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			kind := map[string]string{"postgresql": "PostgreSQL", "vcluster": "VCluster", "model": "Model"}[c.oldPkg]
			xr := func(comp, spec string) string {
				return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: " + kind + "\nmetadata: {name: orders-db-prod, namespace: team-a, creationTimestamp: '2026-12-01T10:00:00Z'}\n" +
					"spec: {" + spec + ", crossplane: {compositionRef: {name: " + comp + "}}}"
			}
			observed := strings.Join(c.observed, "\n---\n")
			old := render(t, renderCase{pkg: c.oldPkg, composition: c.oldComp, xr: xr(c.oldComp, c.oldSpec), required: c.required, observed: observed})
			next := render(t, renderCase{pkg: c.newPkg, composition: c.newComp, xr: xr(c.newComp, c.newSpec), required: c.required, observed: observed})
			if len(old.all) == 0 {
				t.Fatalf("%s composes nothing", c.oldComp)
			}
			if o, n := canonical(old.all), canonical(next.all); o != n {
				t.Errorf("%s composes\n%s\n%s composed\n%s", c.newComp, n, c.oldComp, o)
			}
			if o, n := canonical([]map[string]any{statusOf(old.xr)}), canonical([]map[string]any{statusOf(next.xr)}); o != n {
				t.Errorf("%s reports %s, %s reported %s", c.newComp, n, c.oldComp, o)
			}
		})
	}
}

// statusOf is the composite's status without its conditions, which name
// the composition's own reasons.
func statusOf(xr map[string]any) map[string]any {
	st, _ := xr["status"].(map[string]any)
	out := map[string]any{}
	for k, v := range st {
		if k != "conditions" {
			out[k] = v
		}
	}
	return out
}

// canonical is docs as one YAML stream, sorted by kind and name.
func canonical(docs []map[string]any) string {
	docs = slices.Clone(docs)
	key := func(d map[string]any) string {
		meta, _ := d["metadata"].(map[string]any)
		return fmt.Sprint(d["kind"], "/", meta["name"])
	}
	slices.SortFunc(docs, func(a, b map[string]any) int { return cmp.Compare(key(a), key(b)) })
	var b strings.Builder
	for _, d := range docs {
		y, _ := yaml.Marshal(d)
		b.WriteString("---\n")
		b.Write(y)
	}
	return b.String()
}
