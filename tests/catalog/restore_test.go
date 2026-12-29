package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// named is every composed object of kind, by name.
func (r rendered) named(kind string) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, m := range r.all {
		if m["kind"] == kind {
			out[m["metadata"].(map[string]any)["name"].(string)] = m
		}
	}
	return out
}

// TestRestoreComposesBesideTheRunningResource (27k, A7): spec.restore, as
// the adapter writes it from a signed restore intent, makes the backup
// composition compose a Velero Restore mapped into the target namespace,
// and the postgresql compositions a new database beside the running one: a
// CloudNativePG recovery to the point in time, or an RDS restore.
func TestRestoreComposesBesideTheRunningResource(t *testing.T) {
	t.Parallel()
	backup := backupXR("team-a-orders-backups-prod-1a2b3c4d", "team-a", "velero", "method: csiSnapshot, schedule: \"0 2 * * *\", retentionDays: 30, storageLocation: backups, "+
		"restore: {snapshot: nightly, targetNamespace: team-a-restore}")
	r := render(t, renderCase{pkg: "backup", composition: "velero", xr: backup, required: []string{acmeLists}})
	restore := r.composed["Restore"]
	spec, _ := restore["spec"].(map[string]any)
	meta, _ := restore["metadata"].(map[string]any)
	if spec["backupName"] != "nightly" || spec["namespaceMapping"].(map[string]any)["team-a"] != "team-a-restore" ||
		spec["existingResourcePolicy"] != "update" || fmt.Sprint(spec["includedNamespaces"]) != "[team-a]" || meta["namespace"] != "velero" ||
		!strings.HasPrefix(meta["name"].(string), "team-a-orders-backups-prod-1a2b3c4d-restore-") {
		t.Fatalf("velero Restore %v", restore)
	}
	if st, _ := r.xr["status"].(map[string]any); st["restore"] != "velero/"+meta["name"].(string) {
		t.Fatalf("status.restore %v, want velero/%v", st["restore"], meta["name"])
	}

	withRestore := func(comp, ext string) string {
		return strings.Replace(postgresXR(comp, ext), "backupRetentionDays: 14", "backupRetentionDays: 14, backupBucket: backups, "+
			"restore: {pointInTime: \"2026-11-30T10:00:00Z\", targetNamespace: team-a}", 1)
	}
	clusters := render(t, renderCase{pkg: cnpgPkg, composition: "postgresql-cloudnativepg-small", xr: withRestore("postgresql-cloudnativepg-small", "")}).named("Cluster")
	var restored map[string]any
	for name, c := range clusters {
		if strings.HasPrefix(name, "orders-db-prod-restore-") {
			restored = c
		}
	}
	if len(clusters) != 2 || clusters["orders-db-prod"] == nil || restored == nil {
		t.Fatalf("clusters %v", clusters)
	}
	rec := restored["spec"].(map[string]any)["bootstrap"].(map[string]any)["recovery"].(map[string]any)
	if rec["recoveryTarget"].(map[string]any)["targetTime"] != "2026-11-30 10:00:00.000000+00" {
		t.Fatalf("recovery %v", rec)
	}

	instances := render(t, renderCase{pkg: rdsPkg, composition: "postgresql-aws-rds-small", xr: withRestore("postgresql-aws-rds-small", "{awsRds: "+rdsNetwork+"}")}).named("Instance")
	if len(instances) != 2 || instances["orders-db-prod"] == nil {
		t.Fatalf("rds instances %v", instances)
	}
	// Cloud SQL clones the instance at the point in time; Azure restores the
	// flexible server to it.
	restoresBeside(t, render(t, renderCase{pkg: cloudSQLPkg, composition: "postgresql-gcp-cloud-sql-small",
		xr: withRestore("postgresql-gcp-cloud-sql-small", "{gcpCloudSql: "+cloudSQLNetwork+"}")}), "DatabaseInstance", "clone")
	restoresBeside(t, render(t, renderCase{pkg: flexPkg, composition: "postgresql-azure-flexible-server-small",
		xr: withRestore("postgresql-azure-flexible-server-small", "{azureFlexibleServer: "+flexNetwork+"}")}), "FlexibleServer", "pointInTimeRestoreTimeInUtc")
}

// restoresBeside checks that r composes two objects of kind, the running
// one and a restored one whose forProvider field names the point in time,
// and names the restored one in status.restored.
func restoresBeside(t *testing.T, r rendered, kind, field string) {
	t.Helper()
	var restored map[string]any
	for name, o := range r.named(kind) {
		if strings.HasPrefix(name, "orders-db-prod-restore-") {
			restored = o["spec"].(map[string]any)["forProvider"].(map[string]any)
		}
	}
	if len(r.named(kind)) != 2 || !strings.Contains(fmt.Sprint(restored[field]), "2026-11-30T10:00:00Z") {
		t.Errorf("%s restore: %v", kind, r.named(kind))
	}
	if st, _ := r.xr["status"].(map[string]any); !strings.HasPrefix(fmt.Sprint(st["restored"]), "orders-db-prod-restore-") {
		t.Errorf("%s status.restored %v", kind, st["restored"])
	}
}

// TestBackupMethodsAndSnapshotClass (27k): each of the backup offering's
// three methods composes its own Velero Schedule, and a csiSnapshot claim
// naming a VolumeSnapshotClass annotates the Schedule so Velero snapshots
// that driver's volumes with it.
func TestBackupMethodsAndSnapshotClass(t *testing.T) {
	t.Parallel()
	xr := func(extra string) string {
		return backupXR("team-a-b-1a2b3c4d", "team-a", "velero", "schedule: \"0 2 * * *\", retentionDays: 30, storageLocation: backups, "+extra)
	}
	for method, want := range map[string]string{"csiSnapshot": "snapshotVolumes", "fileCopy": "defaultVolumesToFsBackup", "databaseNative": "excludedResources"} {
		r := render(t, renderCase{pkg: "backup", composition: "velero", xr: xr("method: " + method), required: []string{acmeLists}})
		s := r.composed["Schedule"]
		if _, ok := s["spec"].(map[string]any)["template"].(map[string]any)[want]; !ok {
			t.Fatalf("%s: schedule %v has no %s", method, s, want)
		}
		// Velero reads its objects in its own namespace only: the namespace
		// the Backup labels is what the Schedule backs up, never where it sits.
		meta := s["metadata"].(map[string]any)
		if meta["namespace"] != "velero" || meta["name"] != "team-a-b-1a2b3c4d" || fmt.Sprint(s["spec"].(map[string]any)["template"].(map[string]any)["includedNamespaces"]) != "[team-a]" ||
			r.xr["status"].(map[string]any)["schedule"] != "velero/team-a-b-1a2b3c4d" {
			t.Fatalf("%s: schedule %v, status %v", method, s, r.xr["status"])
		}
	}
	s := render(t, renderCase{pkg: "backup", composition: "velero", required: []string{acmeLists},
		xr: xr("method: csiSnapshot, volumeSnapshotClass: {name: fast-snaps, driver: ebs.csi.aws.com}")}).composed["Schedule"]
	ann, _ := s["metadata"].(map[string]any)["annotations"].(map[string]any)
	if ann["velero.io/csi-volumesnapshot-class_ebs.csi.aws.com"] != "fast-snaps" {
		t.Fatalf("schedule annotations %v", ann)
	}
}

// backupXR is the cluster-scoped Backup name the Pacto adapter writes for a
// service in namespace ns, labelled with it: spec (YAML flow, without
// braces) and the Composition comp.
func backupXR(name, ns, comp, spec string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: Backup\nmetadata: {name: " + name + ", labels: {pacto.trianalab.io/service: orders, pacto.trianalab.io/namespace: " + ns + "}}\n" +
		"spec: {" + spec + ", crossplane: {compositionRef: {name: " + comp + "}}}"
}

// cnpgClusterName is the CloudNativePG Cluster name of an XR named name:
// the name itself up to 50 characters (CloudNativePG refuses longer), else
// its first 41 characters and 8 hex of the sha256 of the whole name.
func cnpgClusterName(name string) string {
	if len(name) <= 50 {
		return name
	}
	sum := sha256.Sum256([]byte(name))
	return strings.TrimSuffix(name[:41], "-") + "-" + hex.EncodeToString(sum[:])[:8]
}

// cnpgCompositions is every Composition that composes a CloudNativePG
// Cluster: the adapter's classes and the multi-producer copies.
func cnpgCompositions(t *testing.T) []string {
	t.Helper()
	a, _ := filepath.Glob(filepath.Join(tree, cnpgPkg, "composition-*.yaml"))
	b, _ := filepath.Glob(filepath.Join(tree, "crossplane/postgresql/composition-*.yaml"))
	if len(a) != 3 || len(b) != 3 {
		t.Fatalf("cloudnativepg compositions %v %v", a, b)
	}
	return append(a, b...)
}

// TestCNPGClusterNameFitsCloudNativePG: Pacto's resource names reach 63
// characters and CloudNativePG refuses a Cluster name over 50, so every
// Composition names the Cluster by the rule cnpgClusterName mirrors and
// uses that name wherever it means the Cluster: the ScheduledBackup, the
// archive path, the restore's origin server and the connection Secret.
func TestCNPGClusterNameFitsCloudNativePG(t *testing.T) {
	for _, p := range cnpgCompositions(t) {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		containsAll(t, text,
			`{{- $cluster := $name }}`,
			`{{- if gt (len $name) 50 }}{{ $cluster = printf "%s-%s" (trimSuffix "-" (trunc 41 $name)) (sha256sum $name | trunc 8) }}{{ end }}`,
			"kind: Cluster\n            metadata:\n              name: {{ $cluster }}\n",
			`name: {{ $cluster }}-daily`,
			`cluster: {name: {{ $cluster }}}`,
			`destinationPath: s3://{{ . }}/{{ $cluster }}`,
			`serverName: {{ $cluster }}`,
			`destinationPath: s3://{{ $spec.backupBucket }}/{{ $cluster }}`)
		if !regexp.MustCompile(`secretName: \{\{ (\$cluster|ternary \$name \$cluster \(eq \$producer "rds"\)) \}\}-app`).MatchString(text) {
			t.Errorf("%s: status.secretName is not the Cluster's <cluster>-app", filepath.Base(p))
		}
	}
	for name, want := range map[string]string{
		"orders-db-prod":        "orders-db-prod",
		strings.Repeat("a", 50): strings.Repeat("a", 50),
	} {
		if got := cnpgClusterName(name); got != want {
			t.Errorf("cnpgClusterName(%s) = %s", name, got)
		}
	}
	long := "platform-obs-platform-staging-grafana-db-0123456789abcdef-xyz"
	if got := cnpgClusterName(long); len(got) > 50 || !strings.HasPrefix(got, long[:41]) {
		t.Errorf("cnpgClusterName(%s) = %s", long, got)
	}
}

// TestCNPGLongNameRenders: an XR named with more than 50 characters
// composes its Cluster, ScheduledBackup, archive and restore origin under
// the shortened name, and reports the Secret that Cluster writes.
func TestCNPGLongNameRenders(t *testing.T) {
	t.Parallel()
	const name = "platform-obs-platform-staging-grafana-db-0123456789abcdef-xyz"
	cluster := cnpgClusterName(name)
	xr := strings.Replace(postgresXR("postgresql-cloudnativepg-small", ""), "orders-db-prod", name, 1)
	xr = strings.Replace(xr, "backupRetentionDays: 14", "backupRetentionDays: 14, backupBucket: backups, restore: {pointInTime: \"2026-11-30T10:00:00Z\", targetNamespace: team-a}", 1)
	r := render(t, renderCase{pkg: cnpgPkg, composition: "postgresql-cloudnativepg-small", xr: xr})
	clusters := r.named("Cluster")
	origin := clusters[cluster]
	if len(clusters) != 2 || origin == nil {
		t.Fatalf("clusters %v, want %s and its restore", clusters, cluster)
	}
	if got := origin["spec"].(map[string]any)["backup"].(map[string]any)["barmanObjectStore"].(map[string]any)["destinationPath"]; got != "s3://backups/"+cluster {
		t.Errorf("archive path %v", got)
	}
	for n, c := range clusters {
		if n == cluster {
			continue
		}
		if len(n) > 50 {
			t.Errorf("restore Cluster %s is over 50 characters", n)
		}
		store := c["spec"].(map[string]any)["externalClusters"].([]any)[0].(map[string]any)["barmanObjectStore"].(map[string]any)
		if store["serverName"] != cluster || store["destinationPath"] != "s3://backups/"+cluster {
			t.Errorf("restore origin %v, want the archive of %s", store, cluster)
		}
	}
	if sb := r.named("ScheduledBackup")[cluster+"-daily"]; sb == nil || sb["spec"].(map[string]any)["cluster"].(map[string]any)["name"] != cluster {
		t.Errorf("ScheduledBackup %v", r.named("ScheduledBackup"))
	}
	if got := r.xr["status"].(map[string]any)["secretName"]; got != cluster+"-app" {
		t.Errorf("status.secretName %v, want %s-app", got, cluster)
	}
}
