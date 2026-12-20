package catalog

import (
	"fmt"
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
	if rec["recoveryTarget"].(map[string]any)["targetTime"] != "2026-11-30T10:00:00Z" {
		t.Fatalf("recovery %v", rec)
	}

	instances := render(t, renderCase{pkg: rdsPkg, composition: "postgresql-aws-rds-small", xr: withRestore("postgresql-aws-rds-small", "{awsRds: "+rdsNetwork+"}")}).named("Instance")
	if len(instances) != 2 || instances["orders-db-prod"] == nil {
		t.Fatalf("rds instances %v", instances)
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
