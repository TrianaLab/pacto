package testutil

import (
	"io/fs"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// CanonicalBackupsConfigs are the configurations of orders in
// CanonicalBackups: db, the data box, names nightly in its backup input;
// nightly claims the backup offering; plain claims the postgresql interface
// directly; queue an offering that implements no interface; lost an offering
// no revision holds. $PG, $BK, $IF and $QU stand for the refs.
const CanonicalBackupsConfigs = "  - {name: db, required: true, ref: \"$PG\", values: {class: medium, backup: nightly, tags: [a, b]}}\n" +
	"  - {name: nightly, required: true, ref: \"$BK\", values: {schedule: \"0 2 * * *\", retentionDays: 7, method: databaseNative, storageLocation: default}}\n" +
	"  - {name: plain, required: false, ref: \"$IF\", values: {class: small}}\n" +
	"  - {name: queue, required: false, ref: \"$QU\"}\n" +
	"  - {name: lost, required: false, ref: \"oci://registry.acme.io/gone@sha256:" + "6666666666666666666666666666666666666666666666666666666666666666" + "\"}\n"

// CanonicalBackups is CanonicalCollection whose postgresql offering restores
// points in time and snapshots, beside a backup interface (family backup)
// and its offering, which restore snapshots into another namespace, and the
// plain offering queue; orders declares configs (CanonicalBackupsConfigs
// when empty) and runs in namespace shop.
func CanonicalBackups(t testing.TB, configs string) *fleet.Collection {
	t.Helper()
	col := CanonicalCollection(t)
	off := col.Revisions[CanonicalOfferingRev].Bundle
	off.FS = Overlay(off.FS, map[string]string{"configuration/provisioning.schema.json": `{"type":"object","x-pacto-restore":["pointInTime","snapshot"]}`})
	ifaceRef := "oci://registry.acme.io/catalog/interfaces/backup@" + canonicalDigest("7", "7")
	offRef := "oci://registry.acme.io/catalog/backup@" + canonicalDigest("8", "8")
	queueRef := "oci://registry.acme.io/catalog/queue@" + canonicalDigest("9", "9")
	at := col.Revisions[0].FetchedAt
	rev := func(b *contract.Bundle, ref string) fleet.RawRevision {
		repo, dgst, _ := strings.Cut(contract.TrimOCIScheme(ref), "@")
		return fleet.RawRevision{Bundle: b, Domain: path.Dir(repo), RequestedRef: ref, ResolvedRef: ref, Digest: dgst, FetchedAt: at}
	}
	schema := func(doc string) fstest.MapFS { return fstest.MapFS{"core.json": {Data: []byte(doc)}} }
	backup := `{"type":"object","x-pacto-restore":["namespace","snapshot"]}`
	provisioning := "configurations:\n  - {name: provisioning, schema: core.json, required: true}\n"
	iface := mapBundle(t, "pactoVersion: \"2.6\"\nservice: {name: backup, version: 1.0.0, owner: {team: platform}}\ninterface:\n  apiVersion: catalog.pacto.trianalab.io/v1\n"+
		"  kind: Backup\n  xrd: crossplane/xrd.yaml\n  category: storage\n  family: backup\n  outputs: {status: [{path: phase, required: true}]}\n  conditions: [Ready]\n  creates: [{group: velero.io}]\n"+
		provisioning, schema(backup))
	offering := mapBundle(t, "pactoVersion: \"2.6\"\nservice: {name: backup, version: 1.0.0, offering: backup, owner: {team: platform}, implements: {ref: '"+ifaceRef+"'}}\n"+provisioning, schema(backup))
	queue := mapBundle(t, "pactoVersion: \"2.6\"\nservice: {name: queue, version: 1.0.0, offering: queue, owner: {team: platform}}\n"+provisioning, schema(`{"type":"object"}`))
	if configs == "" {
		configs = CanonicalBackupsConfigs
	}
	yml := "pactoVersion: \"2.6\"\nservice: {name: orders, version: 1.0.0, owner: {team: shop}}\nconfigurations:\n" +
		strings.NewReplacer("$PG", CanonicalOfferingRef, "$BK", offRef, "$IF", CanonicalInterfaceRef, "$QU", queueRef).Replace(configs)
	col.Revisions[5].Bundle = mapBundle(t, yml, fstest.MapFS{})
	col.Revisions = append(col.Revisions, rev(iface, ifaceRef), rev(offering, offRef), rev(queue, queueRef))
	return col
}

// CanonicalBackupsUndelivered is CanonicalBackups where orders 1.1.0, the
// newest revision, adds the configurations, while orders' one target,
// labelled environment staging, runs 1.0.0, which declares only queue and lost: the data
// box is published and not delivered yet.
func CanonicalBackupsUndelivered(t testing.TB) *fleet.Collection {
	t.Helper()
	col := CanonicalBackups(t, "")
	next := col.Revisions[5]
	raw, err := fs.ReadFile(next.Bundle.FS, "pacto.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dgst := canonicalDigest("e", "e")
	next.Bundle = mapBundle(t, strings.Replace(string(raw), "version: 1.0.0", "version: 1.1.0", 1), fstest.MapFS{})
	next.Digest, next.RequestedRef, next.ResolvedRef = dgst, "oci://registry.acme.io/orders@"+dgst, "oci://registry.acme.io/orders@"+dgst
	col.Revisions[5].Bundle = mapBundle(t, "pactoVersion: \"2.6\"\nservice: {name: orders, version: 1.0.0, owner: {team: shop}}\nconfigurations:\n"+
		strings.Replace(CanonicalBackupsConfigs[strings.Index(CanonicalBackupsConfigs, "  - {name: queue"):], "$QU", "oci://registry.acme.io/catalog/queue@"+canonicalDigest("9", "9"), 1), fstest.MapFS{})
	col.Revisions = append(col.Revisions, next)
	for i, tg := range col.Targets {
		if tg.Service == "orders" {
			col.Targets[i].Labels = map[string]string{fleet.TargetEnvironmentLabel: "staging"}
		}
	}
	return col
}

// CanonicalBackupsUndeliveredTwice is CanonicalBackupsUndelivered with orders
// 1.2.0 published after 1.1.0, both with the db box while staging runs 1.0.0:
// the box was added in 1.1.0 and arrives with 1.2.0, which replaced it.
func CanonicalBackupsUndeliveredTwice(t testing.TB) *fleet.Collection {
	t.Helper()
	col := CanonicalBackupsUndelivered(t)
	next := col.Revisions[len(col.Revisions)-1]
	raw, err := fs.ReadFile(next.Bundle.FS, "pacto.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dgst := canonicalDigest("f", "f")
	next.Bundle = mapBundle(t, strings.Replace(string(raw), "version: 1.1.0", "version: 1.2.0", 1), fstest.MapFS{})
	next.Digest, next.RequestedRef, next.ResolvedRef = dgst, "oci://registry.acme.io/orders@"+dgst, "oci://registry.acme.io/orders@"+dgst
	col.Revisions = append(col.Revisions, next)
	return col
}

// CanonicalBucketRef is the ref of the bucket offering CanonicalBackupsBucket
// adds: an offering of family object, the kind a database records its
// changes in for a point-in-time restore.
const CanonicalBucketRef = "oci://registry.acme.io/catalog/bucket@sha256:abababababababababababababababababababababababababababababababab"

// CanonicalBackupsBucket is CanonicalBackups with a bucket offering
// (CanonicalBucketRef, family object); $BU in configs stands for its ref.
func CanonicalBackupsBucket(t testing.TB, configs string) *fleet.Collection {
	t.Helper()
	col := CanonicalBackups(t, strings.ReplaceAll(configs, "$BU", CanonicalBucketRef))
	repo, dgst, _ := strings.Cut(contract.TrimOCIScheme(CanonicalBucketRef), "@")
	b := mapBundle(t, "pactoVersion: \"2.6\"\nservice: {name: bucket, version: 1.0.0, offering: bucket, owner: {team: platform}}\ninterface:\n  apiVersion: catalog.pacto.trianalab.io/v1\n"+
		"  kind: Bucket\n  xrd: crossplane/xrd.yaml\n  category: storage\n  family: object\n  outputs: {status: [{path: phase, required: true}]}\n  conditions: [Ready]\n  creates: [{group: s3.aws.upbound.io}]\n"+
		"configurations:\n  - {name: provisioning, schema: core.json, required: true}\n", fstest.MapFS{"core.json": {Data: []byte(`{"type":"object"}`)}})
	col.Revisions = append(col.Revisions, fleet.RawRevision{Bundle: b, Domain: path.Dir(repo), RequestedRef: CanonicalBucketRef, ResolvedRef: CanonicalBucketRef, Digest: dgst, FetchedAt: col.Revisions[0].FetchedAt})
	return col
}
