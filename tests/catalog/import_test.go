package catalog

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/secure-systems-lab/go-securesystemslib/encrypted"
	"github.com/sigstore/sigstore/pkg/cryptoutils"
	"gopkg.in/yaml.v3"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// keyPassword encrypts the cosign keys the import test writes.
const keyPassword = "pw"

// starterImport is the starter pack built from the tree and pushed under
// host/upstream, every entry signed by the vendor key and every adapter
// carrying the conformance proof its static leg gives, and a service that
// copies catalogs into host/acme trusting that key and signing with the
// organization's.
type starterImport struct {
	host     string
	reg      publish.Registry
	built    *catalogsrc.Built
	pack     block.Ref
	svc      *app.Service
	vendor   publish.BundleVerifier
	trust    string // the vendor's public key file
	orgKey   string // the organization's cosign key file
	root     string // a private Sigstore's trusted root: no test reads the public one
	registry string // host/<test name>
}

// noRenderer is a crossplane render that cannot run: the proofs carry the
// static leg alone, as a checkout with no container runtime builds them.
func noRenderer(context.Context, ...string) ([]byte, error) {
	return nil, adapterkit.ErrRendererUnavailable
}

// cosignKey writes an encrypted cosign key to dir/name.key and its public
// key to dir/name.pub, returning both paths.
func cosignKey(t *testing.T, dir, name string) (priv, pub string) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := cryptoutils.MarshalPrivateKeyToDER(k)
	enc, err := encrypted.EncryptWithCustomKDFParameters(der, []byte(keyPassword), encrypted.Legacy)
	if err != nil {
		t.Fatal(err)
	}
	pubPEM, _ := cryptoutils.MarshalPublicKeyToPEM(k.Public())
	priv, pub = filepath.Join(dir, name+".key"), filepath.Join(dir, name+".pub")
	if err := errors.Join(os.WriteFile(priv, cryptoutils.PEMEncode(cryptoutils.EncryptedSigstorePrivateKeyPEMType, enc), 0o600),
		os.WriteFile(pub, pubPEM, 0o600)); err != nil {
		t.Fatal(err)
	}
	return priv, pub
}

// shared is the starter pack pushed once for every test of the package:
// building and proving the whole tree is the slow part.
var shared struct {
	once sync.Once
	si   *starterImport
	err  error
}

// newStarterImport is the shared starter pack with an organization
// registry of t's own.
func newStarterImport(t *testing.T) *starterImport {
	t.Helper()
	shared.once.Do(func() { shared.si, shared.err = pushStarter(t) })
	if shared.err != nil {
		t.Fatal(shared.err)
	}
	si := *shared.si
	si.registry = si.host + "/" + strings.ToLower(strings.TrimPrefix(t.Name(), "Test"))
	return &si
}

// pushStarter builds the starter pack and pushes it under host/upstream.
func pushStarter(t *testing.T) (*starterImport, error) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0)), registry.WithReferrersSupport(true)))
	host := strings.TrimPrefix(srv.URL, "http://") // ponytail: the server lives as long as the test binary
	_ = os.Setenv("PACTO_INSECURE_REGISTRIES", host)
	_ = os.Setenv("COSIGN_PASSWORD", keyPassword)
	dir, err := os.MkdirTemp("", "starter-import-")
	if err != nil {
		return nil, err
	}
	// No Docker credential helper runs per request: the registry is anonymous.
	_ = os.Setenv("DOCKER_CONFIG", dir)
	vendorKey, trust := cosignKey(t, dir, "vendor")
	orgKey, _ := cosignKey(t, dir, "org")
	root := filepath.Join(dir, "trusted_root.json")
	if err := os.WriteFile(root, testutil.New(t).RootJSON, 0o600); err != nil {
		return nil, err
	}
	kp, err := signing.LoadKey(vendorKey)
	if err != nil {
		return nil, err
	}
	s := source(t)
	b, err := s.Build(t.Context(), host+"/upstream", "1.0.0", dir, fakeXpkg)
	if err != nil {
		return nil, err
	}
	proofs, err := b.Proofs(t.Context(), s, noRenderer)
	if err != nil {
		return nil, err
	}
	kc := oci.NewKeychain(oci.EnvCredentialOptions())
	reg := publish.NewClient(kc, host)
	c := oci.NewClient(kc, oci.WithInsecureRegistries(host))
	signer := signing.Keyed(kp, "")
	for _, e := range b.Pack.Entries {
		if err := pushBuilt(t.Context(), c, reg, b, e); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Ref, err)
		}
		err := publish.SignDigest(t.Context(), reg, signer, e.Repo(), e.Digest())
		if p, ok := proofs[e.Name]; ok && e.Kind == catalogpack.KindAdapter && err == nil {
			err = publish.AttachConformance(t.Context(), reg, signer, e.Repo(), e.Digest(), p)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Ref, err)
		}
	}
	raw, _ := json.Marshal(b.Pack)
	art := ocireferrer.Build(catalogpack.ArtifactType, catalogpack.ArtifactType, raw, nil, nil)
	packRepo := host + "/upstream/" + b.Pack.Name
	r, _ := remote.NewRepository(packRepo)
	r.PlainHTTP = true
	digest := art.ManifestDesc.Digest.String()
	if err := errors.Join(ocireferrer.Push(t.Context(), r, art), reg.Tag(t.Context(), packRepo, digest, b.Pack.Version),
		publish.SignDigest(t.Context(), reg, signer, packRepo, digest)); err != nil {
		return nil, err
	}
	return &starterImport{host: host, reg: reg, built: b, pack: block.Ref{Repo: packRepo, Version: b.Pack.Version},
		svc: app.NewService(c, nil), vendor: publish.PolicyVerifier(signing.Policy{Key: kp.GetPublicKey()}), trust: trust, orgKey: orgKey, root: root}, nil
}

// pushBuilt pushes the built entry e by digest and tags its version.
func pushBuilt(ctx context.Context, c *oci.Client, reg publish.Registry, b *catalogsrc.Built, e catalogpack.Entry) error {
	if e.Kind != catalogpack.KindPackage {
		_, err := c.Push(ctx, e.Repo()+":"+e.Version, b.Bundles[e.Path()])
		return err
	}
	img, err := tarball.ImageFromPath(b.Packages[e.Path()], nil)
	if err == nil {
		_, err = reg.Write(ctx, e.Repo(), img)
	}
	if err == nil {
		err = reg.Tag(ctx, e.Repo(), e.Digest(), e.Version)
	}
	return err
}

// ctx is a caller trusting the vendor key and signing with the
// organization's.
func (si *starterImport) ctx(t *testing.T) context.Context {
	caller := app.BlockCaller{RunTrust: app.RunTrust{Key: si.trust}}
	caller.Declare.Signing.Key, caller.Declare.Signing.TrustedRoot = si.orgKey, si.root
	return app.WithBlockCaller(t.Context(), caller)
}

// catalogChange is the catalog start of the pack into host/acme, planned
// as kind.
func (si *starterImport) catalogChange(kind block.Kind) block.Change {
	pack := si.pack
	return block.Change{Kind: kind, Registry: si.registry, Start: &block.Start{Catalog: &pack}}
}

// planDocs are the documents a catalog plan declares: its rows, then its
// install objects.
func planDocs(t *testing.T, p block.Plan) []map[string]any {
	t.Helper()
	var out []map[string]any
	dec := yaml.NewDecoder(bytes.NewReader(p.Declarations))
	for {
		var doc map[string]any
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			return out
		} else if err != nil {
			t.Fatal(err)
		}
		out = append(out, doc)
	}
}

// TestStarterCatalogPlan: the catalog plan of the starter pack, started
// from the interface kind, copies its 90 entries (interfaces and packages
// byte for byte, the adapters, offerings and golden paths rewritten) and
// installs, after the ImageConfig that points the adapter packages'
// dependency on their interface package at its copy, every interface's
// package before any adapter's package. The rows and install objects,
// digests aside, are the golden file.
func TestStarterCatalogPlan(t *testing.T) {
	si := newStarterImport(t)
	p, err := si.svc.BlockKernel().PlanChange(si.ctx(t), si.catalogChange(block.KindInterface))
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Declarations)
	}
	docs := planDocs(t, p)
	var lines []string
	rows, _ := docs[0]["entries"].([]any)
	for _, r := range rows {
		row := r.(map[string]any)
		lines = append(lines, strings.Join([]string{row["action"].(string), row["kind"].(string), strings.TrimPrefix(row["target"].(string), si.registry+"/")}, " "))
	}
	if len(rows) != 107 {
		t.Errorf("the plan lists %d entries, want 107", len(rows))
	}
	pem, _ := os.ReadFile(si.trust)
	pubs, _ := docs[0]["publishers"].([]any)
	if pub, _ := firstMap(pubs); len(pubs) != 1 || pub["key"] != string(pem) || fmt.Sprint(pub["kinds"]) != "[interface]" || fmt.Sprint(pub["attests"]) != "[adapter]" {
		t.Errorf("the plan records no publisher trusted for interfaces that attests adapters: %v", pubs)
	}
	for _, d := range docs[1:] {
		meta, _ := d["metadata"].(map[string]any)
		spec, _ := d["spec"].(map[string]any)
		line := d["kind"].(string) + " " + meta["name"].(string)
		if pkg, ok := spec["package"].(string); ok {
			repo, _, _ := strings.Cut(pkg, "@")
			line += " " + strings.TrimPrefix(repo, si.registry+"/")
		}
		if rw, ok := spec["rewriteImage"].(map[string]any); ok {
			match := spec["matchImages"].([]any)[0].(map[string]any)
			line += " " + strings.Replace(match["prefix"].(string), si.host, "<host>", 1) + " -> " + strings.Replace(rw["prefix"].(string), si.host, "<host>", 1)
		}
		lines = append(lines, line)
	}
	golden(t, "testdata/catalog-plan.golden", strings.Join(lines, "\n")+"\n")
}

// firstMap is the first element of l as a mapping.
func firstMap(l []any) (map[string]any, bool) {
	if len(l) == 0 {
		return nil, false
	}
	m, ok := l[0].(map[string]any)
	return m, ok
}

// golden compares got with the file at path, written instead when
// UPDATE_GOLDEN is set.
func golden(t *testing.T, path, got string) {
	t.Helper()
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Errorf("%s differs (UPDATE_GOLDEN=1 rewrites it):\n%s", path, got)
	}
}

// TestStarterCatalogImport: publishing the starter catalog plan copies
// each interface byte for byte with the vendor's signature, rewrites every
// adapter and offering so each reference of its pacto.yaml and its
// producers.yaml names the organization's registry, and carries each
// adapter's conformance proof onto its rewritten copy, where it still
// names the adapter by its canonical digest.
func TestStarterCatalogImport(t *testing.T) {
	si := newStarterImport(t)
	ctx := si.ctx(t)
	k := si.svc.BlockKernel()
	p, err := k.PlanChange(ctx, si.catalogChange(block.KindAdapter))
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Declarations)
	}
	if _, err := k.Publish(ctx, p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	attesters := []publish.Attester{{Name: "vendor", Verify: si.vendor}}
	for _, e := range si.built.Pack.Entries {
		target := si.registry + "/" + e.Path()
		head, err := si.reg.Head(t.Context(), target+":"+e.Version)
		if err != nil || head == nil {
			t.Fatalf("%s: %v", target, err)
		}
		switch e.Kind {
		case catalogpack.KindInterface, catalogpack.KindPackage:
			if head.Digest != e.Digest() || publish.VerifyDigest(t.Context(), si.reg, si.vendor, target, head.Digest) != nil {
				t.Errorf("%s: copied as %s, want %s signed by the vendor", target, head.Digest, e.Digest())
			}
			continue
		case catalogpack.KindTemplate:
			// A golden path keeps referencing the canonical interfaces (MQ1).
			if head.Digest != e.Digest() {
				t.Errorf("%s: copied as %s, want the canonical %s", target, head.Digest, e.Digest())
			}
			continue
		}
		b, err := si.reg.Pull(t.Context(), target+"@"+head.Digest)
		if err != nil {
			t.Fatal(err)
		}
		producers, _ := fs.ReadFile(b.FS, producer.OfferingFile)
		for _, ref := range catalogpack.BundleRefs(b.Contract, producers) {
			if !strings.HasPrefix(ref, "oci://"+si.registry+"/") {
				t.Errorf("%s names %s, outside %s", target, ref, si.registry)
			}
		}
		if e.Kind != catalogpack.KindAdapter {
			continue
		}
		proofs, err := publish.ConformanceProofs(t.Context(), si.reg, target, head.Digest, attesters)
		canonical := adapterkit.CanonicalDigest(adapterkit.FilesOf(b.FS))
		if err != nil || !slices.ContainsFunc(proofs, func(p adapterkit.SignedProof) bool { return p.Signer == "vendor" && p.Proof.Adapter == canonical }) {
			t.Errorf("%s carries no vendor proof naming %s: %v %+v", target, canonical, err, proofs)
		}
	}
}

// imported is si's starter pack copied into si's registry.
func (si *starterImport) imported(t *testing.T) {
	t.Helper()
	ctx, k := si.ctx(t), si.svc.BlockKernel()
	p, err := k.PlanChange(ctx, si.catalogChange(block.KindOffering))
	if err == nil {
		_, err = k.Publish(ctx, p, block.Approval{})
	}
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Declarations)
	}
}

// bindingCtx is si's caller with the installation facts a binding is
// judged with: the vendor attests adapters, and every offering is
// available in staging and production.
func (si *starterImport) bindingCtx(t *testing.T) context.Context {
	pem, err := os.ReadFile(si.trust)
	if err != nil {
		t.Fatal(err)
	}
	caller := app.BlockCallerOf(si.ctx(t))
	avail := map[string][]string{}
	for _, e := range si.built.Pack.Entries {
		if e.Kind == catalogpack.KindOffering {
			avail[e.Name] = []string{"staging", "production"}
		}
	}
	caller.Facts = block.Facts{Read: true, Availability: avail, Trust: &block.Trust{Publishers: []block.Publisher{
		{Key: string(pem), Attests: []block.Kind{block.KindAdapter}}}}}
	return app.WithBlockCaller(t.Context(), caller)
}

// binding is the producers file of the offering at (a repository of si's
// registry and its tag or digest).
func (si *starterImport) binding(t *testing.T, at string) producer.Binding {
	t.Helper()
	b, err := si.reg.Pull(t.Context(), si.registry+"/"+at)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := fs.ReadFile(b.FS, producer.OfferingFile)
	doc, err := producer.ParseBinding(raw)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// TestStarterBindingGate: once imported, every starter offering binds its
// default adapters through the binding plan with no refusal: each copy is
// conformant, proven by the vendor and pinned in the organization's
// registry. Rebinding the adapters the import already binds changes nothing,
// so it is NothingToChange. Binding production to the imported awsRds adapter needs its
// platform values (ParameterRequired without them), asks a person, as
// rebinding staging does (any environment binding otherwise, unified audit
// RC62), and publishes the offering's next patch with the override.
func TestStarterBindingGate(t *testing.T) {
	si := newStarterImport(t)
	si.imported(t)
	ctx, k := si.bindingCtx(t), si.svc.BlockKernel()
	for _, e := range si.built.Pack.Entries {
		if e.Kind != catalogpack.KindOffering {
			continue
		}
		set := map[string]any{}
		for at, ref := range si.binding(t, e.Name+":"+e.Version).AdapterRefs() {
			set[at] = ref
		}
		p, err := k.PlanChange(ctx, block.Change{Kind: block.KindOffering, Name: e.Name, Registry: si.registry, Edit: &block.Edit{Set: set}})
		if refused(err, refusal.NothingToChange) {
			// the import already binds these adapters: the kernel judged the edit's refs and plans no version that changes nothing
			for at, ref := range set {
				if !strings.Contains(ref.(string), si.registry+"/adapters/") {
					t.Errorf("%s binds %s to %s, no adapter of %s", e.Name, at, ref, si.registry)
				}
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", e.Name, err)
			continue
		}
		if !strings.Contains(string(p.Files[producer.OfferingFile]), si.registry+"/adapters/") {
			t.Errorf("%s binds no adapter of %s:\n%s", e.Name, si.registry, p.Files[producer.OfferingFile])
		}
		if slices.Contains(p.NeedsPerson, refusal.BindingNeedsPerson) {
			t.Errorf("%s: rebinding the adapters it binds needs a person", e.Name)
		}
	}
	rds := "oci://" + si.registry + "/adapters/postgresql/aws-rds:1.1.0@" + headDigest(t, si.reg, si.registry+"/adapters/postgresql/aws-rds:1.1.0")
	change := block.Change{Kind: block.KindOffering, Name: "postgresql", Registry: si.registry, Edit: &block.Edit{Set: map[string]any{"adapters.production.ref": rds}}}
	if _, err := k.PlanChange(ctx, change); !refused(err, refusal.ParameterRequired) {
		t.Fatalf("awsRds bound with no platform values: %v", err)
	}
	change.Edit.Set["adapters.production.values.region"] = "eu-west-1"
	change.Edit.Set["adapters.production.values.subnetGroup"] = "db"
	change.Edit.Set["adapters.production.values.securityGroups"] = []any{"sg-0123456789abcdef0"}
	p, err := k.PlanChange(ctx, change)
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Files[producer.OfferingFile])
	}
	if !slices.Contains(p.NeedsPerson, refusal.BindingNeedsPerson) {
		t.Errorf("rebinding production needs no person: %v", p.NeedsPerson)
	}
	staging := block.Change{Kind: block.KindOffering, Name: "postgresql", Registry: si.registry, Edit: &block.Edit{Set: map[string]any{}}}
	for at, v := range change.Edit.Set {
		staging.Edit.Set[strings.Replace(at, "production", "staging", 1)] = v
	}
	// staging binds otherwise too, so a person decides it as much as production (unified audit RC62)
	if sp, err := k.PlanChange(ctx, staging); err != nil || !slices.Contains(sp.NeedsPerson, refusal.BindingNeedsPerson) {
		t.Errorf("rebinding staging to an adapter of the same target needs no person: %v %v", err, sp.NeedsPerson)
	}
	// a key names no person, so the kernel holds what BindingNeedsPerson
	// asks for (block.Decide, unified audit R12-13); a person's login
	// publishes it. A key's draft names the person it is for (R14-32)
	if _, err := k.Publish(ctx, p, block.Approval{OnBehalfOf: "dana"}); !refused(err, refusal.BindingNeedsPerson) {
		t.Fatalf("a key published a rebinding: %v", err)
	}
	ref, err := k.Publish(personCtx(t, ctx), p, block.Approval{})
	if err != nil {
		t.Fatal(err)
	}
	if ref.Version != "1.2.2" {
		t.Errorf("published %s, want the next patch 1.2.2", ref.Version)
	}
	got := si.binding(t, "postgresql@"+ref.Digest)
	if got.Adapters["production"].Ref != rds || got.Adapter == "" {
		t.Errorf("binding %+v", got)
	}

	// A second offering of the interface: --implements copies its core.
	iface := "oci://" + si.registry + "/interfaces/postgresql:1.1.0@" + headDigest(t, si.reg, si.registry+"/interfaces/postgresql:1.1.0")
	p, err = k.PlanChange(ctx, block.Change{Kind: block.KindOffering, Name: "postgresql-dedicated", Registry: si.registry, Owner: "platform",
		Edit: &block.Edit{Set: map[string]any{"implements": iface, "adapter": got.Adapter}}})
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Declarations)
	}
	core, _ := os.ReadFile(filepath.Join(tree, "interfaces/postgresql/configuration/provisioning.schema.json"))
	if !slices.Contains(p.NeedsPerson, refusal.BindingNeedsPerson) {
		t.Errorf("a new offering introduces its adapter target and needs no person: %v", p.NeedsPerson)
	}
	if !bytes.Equal(p.Files["configuration/provisioning.schema.json"], core) || !strings.Contains(string(p.Declarations), iface) {
		t.Errorf("the new offering does not copy the interface core or name it:\n%s", p.Declarations)
	}
}

// personCtx is ctx's caller signing as ana@acme.com through a private
// Sigstore's login, which names a person.
func personCtx(t *testing.T, ctx context.Context) context.Context {
	t.Helper()
	ss := testutil.New(t)
	root := filepath.Join(t.TempDir(), "trusted_root.json")
	if err := os.WriteFile(root, ss.RootJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	caller := app.BlockCallerOf(ctx)
	caller.Declare.Signing.Key = ""
	caller.Declare.Signing.FulcioURL, caller.Declare.Signing.TimestampURL, caller.Declare.Signing.TrustedRoot = ss.Fulcio, ss.TSA, root
	tok := testutil.TokenWith(map[string]string{"sub": "ana@acme.com", "email": "ana@acme.com", "email_verified": "true", "iss": "https://accounts.google.com"})
	login := func(context.Context) (string, error) { return tok, nil }
	caller.Declare.Login, caller.Declare.Signing.Login = login, login
	return app.WithBlockCaller(t.Context(), caller)
}

func headDigest(t *testing.T, reg publish.Registry, at string) string {
	t.Helper()
	h, err := reg.Head(t.Context(), at)
	if err != nil || h == nil {
		t.Fatalf("%s: %v", at, err)
	}
	return h.Digest
}

// refused says err is a refusal with code.
func refused(err error, code refusal.Code) bool {
	var r *refusal.Refusal
	return errors.As(err, &r) && r.Code == code
}
