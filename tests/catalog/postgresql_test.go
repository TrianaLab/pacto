package catalog

import "testing"

// postgresXR is a PostgreSQL XR of class, with backups kept 14 days.
func postgresXR(class string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: PostgreSQL\nmetadata: {name: orders-db-prod, namespace: team-a}\n" +
		"spec: {version: \"17\", storageGi: 20, backupRetentionDays: 14, crossplane: {compositionRef: {name: " + class + "}}}"
}

// producer is the platform team's producer pick for postgresql in the
// environment's cluster, with data as its keys.
func producer(data string) string {
	return "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: pacto-producer-postgresql, namespace: crossplane-system}\ndata: {" + data + "}"
}

// TestPostgreSQLProducerPerEnvironment (27k): one claim shape, two
// producers. With no pick the class composes a CloudNativePG Cluster; with
// producer rds it composes an RDS instance with automated snapshots for
// backupRetentionDays and the same <name>-app Secret, and no Cluster; an
// rds pick without its network settings, or an unknown producer, composes
// nothing and says why.
func TestPostgreSQLProducerPerEnvironment(t *testing.T) {
	for _, class := range []string{"small", "medium", "large"} {
		t.Run(class, func(t *testing.T) {
			t.Parallel()
			r := render(t, renderCase{pkg: "postgresql", composition: class, xr: postgresXR(class)})
			if _, ok := r.composed["Cluster"]; !ok || r.composed["Instance"] != nil {
				t.Errorf("no pick: composed %v", r.composed)
			}

			rds := producer(`producer: rds, region: eu-west-1, subnetGroup: data, securityGroups: "sg-1,sg-2"`)
			r = render(t, renderCase{pkg: "postgresql", composition: class, xr: postgresXR(class), required: []string{rds}})
			in, ok := r.composed["Instance"]
			if !ok || r.composed["Cluster"] != nil || r.composed["Secret"] == nil {
				t.Fatalf("rds: composed %v", r.composed)
			}
			fp := in["spec"].(map[string]any)["forProvider"].(map[string]any)
			if fp["backupRetentionPeriod"] != 14 || fp["region"] != "eu-west-1" || fp["engine"] != "postgres" || fp["deletionProtection"] != true {
				t.Errorf("rds forProvider %v", fp)
			}
			if name := r.composed["Secret"]["metadata"].(map[string]any)["name"]; name != "orders-db-prod-app" {
				t.Errorf("rds Secret %v", name)
			}

			for name, data := range map[string]string{"rds without its network": "producer: rds", "unknown producer": "producer: aurora"} {
				t.Run(name, func(t *testing.T) {
					render(t, renderCase{pkg: "postgresql", composition: class, xr: postgresXR(class), required: []string{producer(data)}}).
						refused(t, "ProducerNotConfigured")
				})
			}
		})
	}
}
