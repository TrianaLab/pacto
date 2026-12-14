package main

import (
	"fmt"
	"strings"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The data box with a backup policy (#452 Lane M): subscriptions claims
// PostgreSQL 17.2.0, which restores snapshots and points in time, twice.
// Its database names nightly, a configuration of the starter backup
// offering, so the database's page shows a Backups section; reports has no
// policy, so its page offers one quiet "Add a backup". It runs in namespace
// subscriptions in production, where the simulated cluster keeps the runs:
// two succeeded and one failed. Built in memory and never published.
const (
	backupsService   = "subscriptions"
	backupsNamespace = "subscriptions"
)

// backupsPacto is subscriptions 1.0.0 with its two offerings pinned by
// digest: postgresql and backup.
const backupsPacto = `pactoVersion: "%[1]s"
service:
  name: subscriptions
  version: 1.0.0
  owner:
    team: team-billing
workload: service
configurations:
  - name: database
    ref: %[2]s
    configuration: provisioning
    required: true
    values: {class: small, version: "17", backup: nightly}
  - name: reports
    ref: %[2]s
    configuration: provisioning
    required: true
    values: {class: small, version: "17"}
  - name: nightly
    ref: %[3]s
    configuration: provisioning
    required: true
    values: {method: databaseNative, schedule: "0 2 * * *", retentionDays: 14, storageLocation: default}
`

// demoBackupsRevision is subscriptions 1.0.0, and the target that runs it:
// its postgresql pinned to src's 17.2.0 and its backup to the starter
// offering byRef holds.
func demoBackupsRevision(src *EmbedSource, byRef map[string]*contract.Bundle) (fleet.RawRevision, fleet.RawTarget) {
	backup := ""
	for ref := range byRef {
		if strings.HasPrefix(ref, catalogRegistry+"offerings/backup@") {
			backup = ref
		}
	}
	pg := "oci://ghcr.io/trianalab/pacto/postgresql:17.2.0@" + demoDigest(src, "postgresql", "17.2.0")
	text := fmt.Sprintf(backupsPacto, contract.Current(), pg, backup)
	b, doc, h := offeringBundle(fstest.MapFS{"pacto.yaml": {Data: []byte(text)}})
	at := demoNow().Add(-time.Hour)
	return fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, backupsService, "1.0.0"),
			ResolvedRef: demoRegistry + backupsService + "@" + h, Digest: h},
		fleet.RawTarget{Scope: backupsNamespace, Kind: "Deployment", Name: backupsService, Service: backupsService, Digest: h,
			ResolvedRef: demoRegistry + backupsService + "@" + h, Compliance: fleet.StatusCompliant, EvidenceAt: &at, ReconciledAt: &at,
			Labels: map[string]string{"env": "production", fleet.TargetEnvironmentLabel: "production"}}
}

// demoBackupRuns are the backups the simulated cluster keeps in
// subscriptions, newest first: the database's own base backups, the newest
// of which failed, and a Velero backup of its objects.
func demoBackupRuns(day time.Time) []delivery.Backup {
	return []delivery.Backup{
		{Name: "subscriptions-database-production-base-0200", Kind: "Backup.postgresql.cnpg.io", Taken: day.Format(time.RFC3339),
			Failed: "the WAL archive did not answer"},
		{Name: "subscriptions-nightly-production-velero-0200", Kind: "Backup.velero.io", Taken: day.Add(-time.Minute).Format(time.RFC3339)},
		{Name: "subscriptions-database-production-base-0200-1", Kind: "Backup.postgresql.cnpg.io", Taken: day.Add(-24 * time.Hour).Format(time.RFC3339)},
	}
}
