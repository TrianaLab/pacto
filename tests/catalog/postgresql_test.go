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

// The cloud adapter packages of the postgresql interface, as render takes
// them, and the platform values an offering's binding sets for each.
const (
	cloudSQLPkg     = "adapters/postgresql/gcp-cloud-sql/crossplane"
	cloudSQLNetwork = "{region: europe-west1, network: projects/acme-data/global/networks/data}"
	flexPkg         = "adapters/postgresql/azure-flexible-server/crossplane"
	flexNetwork     = "{location: westeurope, resourceGroup: data, delegatedSubnetId: /subscriptions/s/resourceGroups/data/providers/Microsoft.Network/virtualNetworks/v/subnets/pg, " +
		"privateDnsZoneId: /subscriptions/s/resourceGroups/data/providers/Microsoft.Network/privateDnsZones/acme.postgres.database.azure.com}"
)

// TestPostgreSQLCloudAdapters: each class of gcpCloudSql composes a Cloud
// SQL instance on a private address of the binding's network, sized and
// made highly available by the class unless the consumer's tier says
// otherwise, with its database, its user and the <name>-app Secret; each
// class of azureFlexibleServer composes a flexible server in the binding's
// subnet and DNS zone with its database, its storage rounded up to a size
// Azure offers and at least 7 days of backups.
func TestPostgreSQLCloudAdapters(t *testing.T) {
	size := map[string][]any{"small": {"db-f1-micro", "ZONAL", "B_Standard_B1ms", false}, "medium": {"db-custom-2-7680", "REGIONAL", "GP_Standard_D2ds_v5", true},
		"large": {"db-custom-4-15360", "REGIONAL", "GP_Standard_D4ds_v5", true}}
	for class, w := range size {
		t.Run(class, func(t *testing.T) {
			t.Parallel()
			comp := "postgresql-gcp-cloud-sql-" + class
			r := render(t, renderCase{pkg: cloudSQLPkg, composition: comp, xr: postgresXR(comp, "{gcpCloudSql: "+cloudSQLNetwork+"}")})
			fields(t, "gcpCloudSql", r, map[string]any{"DatabaseInstance/region": "europe-west1", "DatabaseInstance/databaseVersion": "POSTGRES_17",
				"DatabaseInstance/settings.tier": w[0], "DatabaseInstance/settings.availabilityType": w[1], "DatabaseInstance/settings.edition": "ENTERPRISE",
				"DatabaseInstance/settings.diskSize": 20, "DatabaseInstance/settings.ipConfiguration.ipv4Enabled": false,
				"DatabaseInstance/settings.ipConfiguration.privateNetwork":                 "projects/acme-data/global/networks/data",
				"DatabaseInstance/settings.backupConfiguration.pointInTimeRecoveryEnabled": true, "DatabaseInstance/settings.backupConfiguration.transactionLogRetentionDays": 7,
				"DatabaseInstance/settings.backupConfiguration.backupRetentionSettings.retainedBackups": 14, "DatabaseInstance/settings.deletionProtectionEnabled": true,
				"Database/instanceRef.name": "orders-db-prod", "User/passwordSecretRef.name": "orders-db-prod-app"})
			r = render(t, renderCase{pkg: cloudSQLPkg, composition: comp, xr: postgresXR(comp, "{gcpCloudSql: {region: europe-west1, network: projects/acme-data/global/networks/data, tier: db-custom-8-30720}}")})
			fields(t, "gcpCloudSql consumer tier", r, map[string]any{"DatabaseInstance/settings.tier": "db-custom-8-30720"})

			comp = "postgresql-azure-flexible-server-" + class
			xr := strings.NewReplacer("storageGi: 20", "storageGi: 100", "backupRetentionDays: 14", "backupRetentionDays: 3").Replace(postgresXR(comp, "{azureFlexibleServer: "+flexNetwork+"}"))
			r = render(t, renderCase{pkg: flexPkg, composition: comp, xr: xr})
			ha := map[bool]any{true: "ZoneRedundant", false: nil}[w[3].(bool)]
			fields(t, "azureFlexibleServer", r, map[string]any{"FlexibleServer/location": "westeurope", "FlexibleServer/resourceGroupName": "data", "FlexibleServer/version": "17",
				"FlexibleServer/skuName": w[2], "FlexibleServer/highAvailability.mode": ha, "FlexibleServer/storageMb": 131072, "FlexibleServer/backupRetentionDays": 7,
				"FlexibleServer/publicNetworkAccessEnabled": false, "FlexibleServer/administratorLogin": "app", "FlexibleServerDatabase/serverIdRef.name": "orders-db-prod"})
			if name := r.composed["FlexibleServer"]["metadata"].(map[string]any)["annotations"].(map[string]any)["crossplane.io/external-name"]; name != "team-a-orders-db-prod" {
				t.Errorf("azureFlexibleServer Azure name %v", name)
			}
		})
	}
}

// fields checks each "<Kind>/<path under spec.forProvider>" of want
// against the render r of the adapter named what, and that r composes the
// <name>-app Secret.
func fields(t *testing.T, what string, r rendered, want map[string]any) {
	t.Helper()
	if r.composed["Secret"] == nil || r.composed["Secret"]["metadata"].(map[string]any)["name"] != "orders-db-prod-app" {
		t.Errorf("%s composes no Secret orders-db-prod-app: %v", what, r.composed)
	}
	for at, v := range want {
		kind, path, _ := strings.Cut(at, "/")
		var got any = r.composed[kind]
		for _, seg := range append([]string{"spec", "forProvider"}, strings.Split(path, ".")...) {
			m, _ := got.(map[string]any)
			got = m[seg]
		}
		if got != v {
			t.Errorf("%s %s is %v, want %v", what, at, got, v)
		}
	}
}
