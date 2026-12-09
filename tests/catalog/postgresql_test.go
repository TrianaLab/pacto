package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The adapter packages of the postgresql interface, as render takes them.
const (
	cnpgPkg = "adapters/postgresql/cloudnativepg/crossplane"
	rdsPkg  = "adapters/postgresql/aws-rds/crossplane"
)

// postgresXR is a PostgreSQL XR rendered through the Composition comp, with
// backups kept 14 days and the extensions ext (YAML flow, "" for none).
func postgresXR(comp, ext string) string {
	if ext != "" {
		ext = ", extensions: " + ext
	}
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: PostgreSQL\nmetadata: {name: orders-db-prod, namespace: team-a}\n" +
		"spec: {version: \"17\", storageGi: 20, backupRetentionDays: 14" + ext + ", crossplane: {compositionRef: {name: " + comp + "}}}"
}

// rdsNetwork is the awsRds platform values an offering's binding sets.
const rdsNetwork = "{region: eu-west-1, subnetGroup: data, securityGroups: [sg-1, sg-2]}"

// TestPostgreSQLAdapters: one interface, two adapters the offering binds
// per environment, and no ConfigMap: each class of cloudnativepg composes a
// CloudNativePG Cluster sized by the class unless the cloudnativepg
// extensions say otherwise; each class of awsRds composes an RDS instance
// in the network its platform-owned extensions name, with automated
// snapshots for backupRetentionDays and the <name>-app Secret, sized by the
// class unless the consumer's instanceClass and multiAz say otherwise.
func TestPostgreSQLAdapters(t *testing.T) {
	for _, f := range compositionFiles(t) {
		if b, _ := os.ReadFile(f); strings.Contains(f, "/adapters/postgresql/") && (strings.Contains(string(b), "pacto-producer-postgresql") || strings.Contains(string(b), "ProducerNotConfigured")) {
			t.Errorf("%s still reads the producer ConfigMap", filepath.Base(f))
		}
	}
	size := map[string][]any{"small": {1, "250m", "db.t4g.small", false}, "medium": {2, "1", "db.m7g.large", true}, "large": {3, "2", "db.m7g.xlarge", true}}
	for class, want := range size {
		t.Run(class, func(t *testing.T) {
			t.Parallel()
			comp := "postgresql-cloudnativepg-" + class
			r := render(t, renderCase{pkg: cnpgPkg, composition: comp, xr: postgresXR(comp, "")})
			cl, ok := r.composed["Cluster"]
			if !ok || r.composed["Instance"] != nil || cl["spec"].(map[string]any)["instances"] != want[0] {
				t.Fatalf("cloudnativepg: composed %v", r.composed)
			}
			if cpu := cl["spec"].(map[string]any)["resources"].(map[string]any)["requests"].(map[string]any)["cpu"]; cpu != want[1] {
				t.Errorf("cloudnativepg cpu %v", cpu)
			}
			r = render(t, renderCase{pkg: cnpgPkg, composition: comp, xr: postgresXR(comp, "{cloudnativepg: {instances: 5, cpu: 4, memory: 16Gi}}")})
			spec := r.composed["Cluster"]["spec"].(map[string]any)
			if res := spec["resources"].(map[string]any); spec["instances"] != 5 || res["requests"].(map[string]any)["cpu"] != "4" || res["limits"].(map[string]any)["memory"] != "16Gi" {
				t.Errorf("cloudnativepg extensions: %v", spec)
			}

			comp = "postgresql-aws-rds-" + class
			r = render(t, renderCase{pkg: rdsPkg, composition: comp, xr: postgresXR(comp, "{awsRds: "+rdsNetwork+"}")})
			in, ok := r.composed["Instance"]
			if !ok || r.composed["Cluster"] != nil || r.composed["Secret"] == nil {
				t.Fatalf("awsRds: composed %v", r.composed)
			}
			fp := in["spec"].(map[string]any)["forProvider"].(map[string]any)
			if fp["backupRetentionPeriod"] != 14 || fp["region"] != "eu-west-1" || fp["dbSubnetGroupName"] != "data" || fp["instanceClass"] != want[2] || fp["multiAz"] != want[3] || fp["deletionProtection"] != true {
				t.Errorf("awsRds forProvider %v", fp)
			}
			if sg, _ := fp["vpcSecurityGroupIds"].([]any); len(sg) != 2 || sg[1] != "sg-2" {
				t.Errorf("awsRds security groups %v", fp["vpcSecurityGroupIds"])
			}
			if name := r.composed["Secret"]["metadata"].(map[string]any)["name"]; name != "orders-db-prod-app" {
				t.Errorf("awsRds Secret %v", name)
			}
			r = render(t, renderCase{pkg: rdsPkg, composition: comp, xr: postgresXR(comp, "{awsRds: {region: eu-west-1, subnetGroup: data, securityGroups: [sg-1], instanceClass: db.r7g.2xlarge, multiAz: false}}")})
			fp = r.composed["Instance"]["spec"].(map[string]any)["forProvider"].(map[string]any)
			if fp["instanceClass"] != "db.r7g.2xlarge" || fp["multiAz"] != false {
				t.Errorf("awsRds consumer extensions: %v", fp)
			}
		})
	}
}
