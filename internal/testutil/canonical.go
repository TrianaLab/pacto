package testutil

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// The canonical fleet's digests and refs: the postgresql interface the
// adapter kit's fixtures implement, its two adapters and the organization's
// postgresql offering, each pinned.
var (
	CanonicalInterfaceRef = "oci://ghcr.io/trianalab/pacto/catalog/interfaces/postgresql@" + canonicalDigest("5e1c", "0")
	CanonicalAwsRdsRef    = "oci://ghcr.io/trianalab/pacto/catalog/adapters/postgresql/aws-rds@" + canonicalDigest("a", "a")
	CanonicalAcmeRef      = "oci://registry.acme.io/catalog/adapters/postgresql/acme-xpostgres@" + canonicalDigest("b", "b")
	CanonicalOfferingRef  = "oci://registry.acme.io/catalog/postgresql@" + canonicalDigest("c", "c")
)

// canonicalNow is the as-of time of CanonicalFleet.
var canonicalNow = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

// canonicalDigest is a sha256 digest of head padded with pad.
func canonicalDigest(head, pad string) string {
	return "sha256:" + head + strings.Repeat(pad, 64-len(head))
}

// CanonicalFleet is CanonicalCollection built into a snapshot.
func CanonicalFleet(t testing.TB) *fleet.FleetSnapshot {
	t.Helper()
	return BuildCanonical(t, CanonicalCollection(t))
}

// BuildCanonical is col, a canonical collection a test may have changed,
// built into a snapshot as of the canonical fleet's time.
func BuildCanonical(t testing.TB, col *fleet.Collection) *fleet.FleetSnapshot {
	t.Helper()
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return canonicalNow }},
		fleet.NewMemorySource("registry", fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// The indexes of CanonicalCollection's revisions, for a test that changes one.
const (
	CanonicalInterfaceRev = iota
	CanonicalAwsRdsRev
	CanonicalAcmeRev
	CanonicalOfferingRev
)

// CanonicalMissingRef is an adapter the canonical offering binds in dev
// that no revision of the fleet holds.
var CanonicalMissingRef = "oci://registry.acme.io/catalog/adapters/postgresql/gone@" + canonicalDigest("f", "f")

// CanonicalCollection is one source's view of a platform of canonical
// interfaces: the postgresql interface (database/relational); its adapters
// awsRds, with a current proof an attester signed that verifies its first
// guarantee, and the brownfield acmeXpostgres, with no proof read (it serves
// small and large); the organization's offering postgresql, binding awsRds
// by default and for class large, acmeXpostgres in staging, awsRds for
// class small in production and, in dev, an adapter no revision holds; the
// plain offering cache, which implements no interface; the consumer orders,
// which references the offering, sets awsRds extensions, asks for class
// medium, runs a workload that reads awsRds.readerHost and holds a Ready
// resource in staging; billing, which
// references the interface with class small in staging and one more
// configuration this fleet does not hold; payments, which references the
// interface with class large and declares no environment; xpostgres, an
// offering a person accepted from the platform's inferred XPostgres, which
// acmeXpostgres was accepted from too, and legacy, which depends on it; a
// target of a service no revision describes; the platform map, whose staging and
// production serve postgresql by the offering, dev serves no interface and
// qa names an offering no provider publishes; and one existing XPostgres
// composite of the platform.
func CanonicalCollection(t testing.TB) *fleet.Collection {
	t.Helper()
	iface, aws, acme := kitDir(t, "interface"), kitDir(t, "aws-rds"), kitDir(t, "acme-xpostgres")
	core, err := fs.ReadFile(iface.FS, "configuration/provisioning.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	offering := mapBundle(t, "pactoVersion: \"2.6\"\nservice:\n  name: postgresql\n  version: 1.1.0\n  offering: postgresql\n  owner: {team: platform}\n"+
		"  implements: {ref: "+CanonicalInterfaceRef+"}\nconfigurations:\n  - {name: provisioning, schema: configuration/provisioning.schema.json, required: true}\n",
		fstest.MapFS{"configuration/provisioning.schema.json": {Data: core}, "producers.yaml": {Data: []byte("adapter: " + CanonicalAwsRdsRef +
			"\nadapterByClass: {large: " + CanonicalAwsRdsRef + "}\nadapters:\n  staging: {ref: " + CanonicalAcmeRef + "}\n" +
			"  production: {classes: {small: " + CanonicalAwsRdsRef + "}}\n  dev: {ref: " + CanonicalMissingRef + "}\n")}})
	cache := mapBundle(t, "pactoVersion: \"2.6\"\nservice: {name: cache, version: 1.0.0, offering: cache, owner: {team: platform}}\n", fstest.MapFS{})
	consumer := func(name, team, configs string) *contract.Bundle {
		return mapBundle(t, "pactoVersion: \"2.6\"\nservice: {name: "+name+", version: 1.0.0, owner: {team: "+team+"}}\nconfigurations:\n"+configs, fstest.MapFS{})
	}
	orders := consumer("orders", "shop", "  - {name: db, required: true, ref: \""+CanonicalOfferingRef+"\", values: {class: medium, extensions: {awsRds: {instanceClass: db.r7g.large}}}}\n")
	billing := consumer("billing", "finance", "  - {name: db, required: true, ref: \""+CanonicalInterfaceRef+"\", values: {class: small}}\n"+
		"  - {name: other, required: false, ref: \"oci://registry.acme.io/other@"+canonicalDigest("1", "1")+"\"}\nenvironments:\n  - {name: staging}\n")
	payments := consumer("payments", "finance", "  - {name: db, required: true, ref: \""+CanonicalInterfaceRef+"\", values: {class: large}}\n")
	// xpostgres was accepted from the platform's inferred XPostgres offering,
	// and acmeXpostgres too, once a person mapped it to the interface.
	accepted := acceptedFromXPostgres()
	xpostgres := mapBundle(t, "pactoVersion: \"2.6\"\nservice: {name: xpostgres, version: 1.0.0, offering: xpostgres, owner: {team: platform}}\n",
		fstest.MapFS{contract.InferredRecordFile: {Data: accepted}})
	acme.FS = Overlay(acme.FS, map[string]string{contract.InferredRecordFile: string(accepted)})
	legacy := mapBundle(t, "pactoVersion: \"2.6\"\nservice: {name: legacy, version: 1.0.0, owner: {team: finance}}\ndependencies:\n"+
		"  - {name: xpostgres, ref: \"oci://registry.acme.io/catalog/xpostgres@"+canonicalDigest("4", "4")+"\", required: true, compatibility: ^1.0.0}\n", fstest.MapFS{})
	at := canonicalNow
	rev := func(b *contract.Bundle, ref string, prov *fleet.BundleProvenance) fleet.RawRevision {
		repo, dgst, _ := strings.Cut(contract.TrimOCIScheme(ref), "@")
		return fleet.RawRevision{Bundle: b, Domain: path.Dir(repo), RequestedRef: ref, ResolvedRef: ref, Digest: dgst, FetchedAt: &at, Provenance: prov}
	}
	return &fleet.Collection{
		Revisions: []fleet.RawRevision{
			rev(iface, CanonicalInterfaceRef, nil),
			rev(aws, CanonicalAwsRdsRef, &fleet.BundleProvenance{Conformance: awsRdsProofs(iface, aws)}),
			rev(acme, CanonicalAcmeRef, nil),
			rev(offering, CanonicalOfferingRef, nil),
			rev(cache, "oci://registry.acme.io/catalog/cache@"+canonicalDigest("2", "2"), nil),
			rev(orders, "oci://registry.acme.io/orders@"+canonicalDigest("d", "d"), nil),
			rev(billing, "oci://registry.acme.io/billing@"+canonicalDigest("e", "e"), nil),
			rev(payments, "oci://registry.acme.io/payments@"+canonicalDigest("3", "3"), nil),
			rev(xpostgres, "oci://registry.acme.io/catalog/xpostgres@"+canonicalDigest("4", "4"), nil),
			rev(legacy, "oci://registry.acme.io/catalog/legacy@"+canonicalDigest("5", "5"), nil),
		},
		Targets: []fleet.RawTarget{
			{Scope: "shop", Kind: fleet.SourceKindKubernetes, Name: "orders", Service: "orders", Domain: "registry.acme.io", Digest: canonicalDigest("d", "d"),
				Compliance: fleet.StatusCompliant, Workload: &fleet.WorkloadRef{Kind: "Deployment", Name: "orders"}},
			{Scope: "shop", Kind: fleet.SourceKindKubernetes, Name: "ghost", Service: "ghost", Domain: "registry.acme.io", Compliance: fleet.StatusUnknown},
		},
		Provisioning: []fleet.RawProvisioning{{Service: "orders", Domain: "registry.acme.io", Digest: canonicalDigest("d", "d"), Kind: "configuration", Name: "db",
			Environment: "staging", Provider: "crossplane", Phase: "Ready", Outcome: "Observed", Verified: true, ObservedAt: at}},
		SecretRefs: []fleet.RawSecretRef{{Namespace: "shop", Kind: "Deployment", Name: "orders", Secret: "orders-db", Key: "awsRds.readerHost"}},
		ManagedResources: []fleet.RawManagedResource{{Source: "crossplane", Identity: "acme/xpostgres/platform/eu-west-1/ledger-db",
			Type: "platform.acme.io/XPostgres", Namespace: "finance", Name: "ledger-db", ObservedAt: &at}},
		PlatformMap: &block.PlatformMap{Environments: []block.MapEnvironment{
			{Name: "staging", Offerings: []string{"postgresql"}, Interfaces: map[string]string{"postgresql": "postgresql"}},
			{Name: "production", Offerings: []string{"postgresql"}, Interfaces: map[string]string{"postgresql": "postgresql"}},
			{Name: "dev", Offerings: []string{"postgresql"}},
			{Name: "qa", Offerings: []string{"ghost"}, Interfaces: map[string]string{"postgresql": "ghost"}},
		}},
	}
}

// acceptedFromXPostgres is the inferred record of a declaration a person
// accepted from the platform's inferred XPostgres offering.
func acceptedFromXPostgres() []byte {
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: "4.6.0", Discovery: "1"},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared,
			Asker:        contract.InferredSigner{Subject: "ana@acme.com", Issuer: "https://accounts.google.com", Class: contract.SignerClassHuman},
			InferredFrom: "offering:acme-platform/xpostgres@" + canonicalDigest("9", "9")}}
	return rec.Marshal()
}

// Overlay is base with files (path to content) in place of, or beside, its
// own: a bundle a test changes one file of.
func Overlay(base fs.FS, files map[string]string) fs.FS { return overlay{base, files} }

type overlay struct {
	base  fs.FS
	files map[string]string
}

func (o overlay) Open(name string) (fs.File, error) {
	if data, ok := o.files[name]; ok {
		return fstest.MapFS{name: {Data: []byte(data)}}.Open(name)
	}
	return o.base.Open(name)
}

// ReadDir lists base's directory with the root files overlay adds, so a
// walk finds them.
func (o overlay) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(o.base, name)
	if err != nil || name != "." {
		return entries, err
	}
	added := fstest.MapFS{}
	for path, data := range o.files {
		if _, err := fs.Stat(o.base, path); err != nil && !strings.Contains(path, "/") {
			added[path] = &fstest.MapFile{Data: []byte(data)}
		}
	}
	more, _ := fs.ReadDir(added, ".")
	return append(entries, more...), nil
}

// awsRdsProofs is the conformance proofs a source read for the awsRds
// adapter: one current proof an attester signed that verifies the first
// guarantee the static leg records.
func awsRdsProofs(iface, aws *contract.Bundle) *adapterkit.Proofs {
	rep := adapterkit.Static(kitBundle(iface, CanonicalInterfaceRef), kitBundle(aws, CanonicalAwsRdsRef))
	var gs []adapterkit.Guarantee
	for i, g := range rep.Guarantees {
		if i == 0 {
			g.Status = "verified"
		}
		gs = append(gs, g)
	}
	return &adapterkit.Proofs{Ref: CanonicalAwsRdsRef, Proofs: []adapterkit.SignedProof{{Signer: "pacto release", Attests: true,
		Proof: adapterkit.Proof{Interface: rep.Interface, Core: rep.Core, Adapter: rep.Adapter, Serves: rep.Serves, Guarantees: gs, Render: adapterkit.ResultPassed}}}}
}

// kitBundle is b as the conformance kit reads it at ref.
func kitBundle(b *contract.Bundle, ref string) adapterkit.Bundle {
	return adapterkit.Bundle{Ref: ref, Contract: b.Contract, Files: adapterkit.FilesOf(b.FS)}
}

// kitDir is the adapter kit's fixture bundle name.
func kitDir(t testing.TB, name string) *contract.Bundle {
	t.Helper()
	_, here, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(here), "..", "..", "pkg", "adapterkit", "testdata", name)
	raw, err := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return parsedBundle(t, raw, os.DirFS(dir))
}

// mapBundle is the bundle of the contract yml and the other files of fsys.
func mapBundle(t testing.TB, yml string, fsys fstest.MapFS) *contract.Bundle {
	t.Helper()
	fsys["pacto.yaml"] = &fstest.MapFile{Data: []byte(yml)}
	return parsedBundle(t, []byte(yml), fsys)
}

// parsedBundle is the bundle of raw, the contract fsys holds.
func parsedBundle(t testing.TB, raw []byte, fsys fs.FS) *contract.Bundle {
	t.Helper()
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return &contract.Bundle{Contract: c, RawYAML: raw, FS: fsys}
}
