package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// kitDir is where the adapter kit's postgresql fixtures live.
const kitDir = "../../pkg/adapterkit/testdata"

// kitFixtureRef is the interface ref the kit's adapter fixtures pin.
const kitFixtureRef = "oci://ghcr.io/trianalab/pacto/catalog/interfaces/postgresql@sha256:5e1c000000000000000000000000000000000000000000000000000000000000"

// canonEnv is catEnv holding, under host/acme, the kit's postgresql
// interface and its aws-rds adapter pinned to it, each signed by the vendor.
type canonEnv struct {
	*catEnv
	iface, adapter block.Ref
}

func newCanonEnv(t *testing.T) *canonEnv {
	t.Helper()
	e := &canonEnv{catEnv: newCatEnv(t, false)}
	repo := e.registry + "/interfaces/postgresql"
	e.iface = block.Ref{Repo: repo, Version: "1.0.0", Digest: e.pushFiles(t, repo, "1.0.0", dirFiles(t, filepath.Join(kitDir, "interface")), e.vendor)}
	e.adapter = e.pushAdapter(t, "aws-rds", "oci://"+repo+"@"+e.iface.Digest)
	return e
}

// pushAdapter pushes the kit's aws-rds adapter as name, implementing the
// interface implements names.
func (e *canonEnv) pushAdapter(t *testing.T, name, implements string) block.Ref {
	t.Helper()
	files := dirFiles(t, filepath.Join(kitDir, "aws-rds"))
	files[DefaultContractPath] = []byte(strings.Replace(string(files[DefaultContractPath]), kitFixtureRef, implements, 1))
	repo := e.registry + "/adapters/postgresql/" + name
	return block.Ref{Repo: repo, Version: "1.0.0", Digest: e.pushFiles(t, repo, "1.0.0", files, e.vendor)}
}

// dirFiles is every file under dir by its slash path.
func dirFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)] = raw
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// pushFiles pushes files as a bundle tagged tag in repo, signed by kp.
func (e *catEnv) pushFiles(t *testing.T, repo, tag string, files map[string][]byte, kp *signing.Keypair) string {
	t.Helper()
	c, err := contract.Parse(strings.NewReader(string(files[DefaultContractPath])))
	if err != nil {
		t.Fatal(err)
	}
	b := &contract.Bundle{Contract: c, RawYAML: files[DefaultContractPath], FS: mapFS(files)}
	digest, _ := oci.BundleDigest(b)
	img, _ := oci.BundleImage(b)
	h, _ := v1.NewHash(digest)
	e.write(t, repo, tag, digest, func() error { _, err := e.reg.Write(t.Context(), repo, pinnedImage{img, h}); return err }, kp)
	return digest
}

// pushProducer pushes a producer artifact under host/acme/platform/producers
// that hosts a pacto.yaml which does not parse.
func (e *catEnv) pushProducer(t *testing.T) block.Ref {
	t.Helper()
	repo := e.registry + "/platform/producers/provider-aws"
	digest, err := e.reg.Write(t.Context(), repo, publish.FilesArtifact(producer.MediaType, map[string][]byte{producer.File: producerYAML(installDoc), DefaultContractPath: []byte("service: [")},
		func(string) string { return producer.MediaType }))
	if err != nil {
		t.Fatal(err)
	}
	return block.Ref{Repo: repo, Digest: digest}
}

// resolved is the block ref names, read through e's kernel registry.
func (e *canonEnv) resolved(t *testing.T, ref block.Ref) block.Block {
	t.Helper()
	b, err := blockRegistry{e.svc}.Resolve(t.Context(), ref)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestBlockLiveRunsOnTheCallersCluster: the live leg reads the adapter's
// interface by the digest it pins and runs on the caller's cluster with
// the values a binding sets, hashed as the same values passed by hand; a
// cluster that serves no XRD of the target fails the leg.
func TestBlockLiveRunsOnTheCallersCluster(t *testing.T) {
	e := newCanonEnv(t)
	offering := e.registry + "/postgresql"
	e.pushFiles(t, offering, "1.0.0", map[string][]byte{DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: postgresql, version: 1.0.0, offering: postgresql}\n"),
		producer.OfferingFile: []byte("adapter: oci://" + e.adapter.Repo + "@" + e.adapter.Digest + "\nadapterValues: {region: eu-west-1}\n")}, nil)
	ctx := WithBlockCaller(t.Context(), BlockCaller{LiveCluster: emptyCluster(), Declare: DeclareRequest{Registry: e.registry}})
	b := e.resolved(t, e.adapter)
	bound, err := e.svc.blockLive(ctx, b, block.LiveTest{Binding: "postgresql@staging"})
	if err != nil || bound.Result != adapterkit.ResultFailed || len(bound.Refusals) != 1 || !strings.Contains(bound.Refusals[0].Message, "serves no XRD") {
		t.Fatalf("%+v %v", bound, err)
	}
	byHand, err := e.svc.blockLive(ctx, b, block.LiveTest{Values: map[string]any{"region": "eu-west-1"}})
	if err != nil || byHand.Platform == "" || byHand.Platform != bound.Platform {
		t.Fatalf("the binding's values hash %q, by hand %q (%v)", bound.Platform, byHand.Platform, err)
	}
	if _, err := e.svc.blockLive(ctx, b, block.LiveTest{Binding: "postgresql"}); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatalf("a binding with no environment: %v", err)
	}
}

// TestAdapterAndInterfaceRefusals: an adapter whose contract does not
// parse, that implements nothing or whose interface is not read or does
// not parse is refused before the cluster is touched.
func TestAdapterAndInterfaceRefusals(t *testing.T) {
	e := newCanonEnv(t)
	ctx := WithBlockCaller(t.Context(), BlockCaller{LiveCluster: emptyCluster()})
	if _, err := e.svc.blockLive(ctx, block.Block{Files: map[string][]byte{DefaultContractPath: []byte("service: [")}}, block.LiveTest{}); !isRefusal(err, refusal.ContractInvalid) {
		t.Fatalf("a pacto.yaml that does not parse: %v", err)
	}
	plain := block.Block{Files: map[string][]byte{DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: x, version: 1.0.0}\n")}}
	if _, err := e.svc.blockLive(ctx, plain, block.LiveTest{}); !isRefusal(err, refusal.AdapterInterfaceMismatch) {
		t.Fatalf("no implements: %v", err)
	}
	missing := e.pushAdapter(t, "missing", "oci://"+e.registry+"/interfaces/gone@sha256:"+strings.Repeat("0", 64))
	if _, err := e.svc.blockLive(ctx, e.resolved(t, missing), block.LiveTest{}); err == nil {
		t.Fatal("an interface that is not published read")
	}
	p := e.pushProducer(t)
	onProducer := e.pushAdapter(t, "on-producer", "oci://"+p.Repo+"@"+p.Digest)
	if _, err := e.svc.blockLive(ctx, e.resolved(t, onProducer), block.LiveTest{}); !isRefusal(err, refusal.ContractInvalid) {
		t.Fatalf("an interface ref that names a producer: %v", err)
	}
	if _, err := e.svc.blockLive(ctx, e.resolved(t, e.adapter), block.LiveTest{Binding: "gone@staging"}); !isRefusal(err, refusal.NoRegistry) {
		t.Fatalf("a binding by name with no registry: %v", err)
	}
}

// emptyCluster is a live cluster that defines no XRD.
func emptyCluster() adapterkit.LiveCluster {
	return NewKubeLive(dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		gvrXRDs: "CompositeResourceDefinitionList", gvrCompositions: "CompositionList"}))
}

// failingTags is a registry whose tag listing fails.
type failingTags struct{ publish.Registry }

func (failingTags) Tags(context.Context, string) ([]string, error) {
	return nil, errors.New("tags down")
}

// TestBindingValues: a binding names an offering by name under the
// caller's registry or by reference; its platform values are its
// adapterValues under the environment's own. An offering not published,
// not read or whose producers file does not parse is refused.
func TestBindingValues(t *testing.T) {
	e := newCanonEnv(t)
	repo := e.registry + "/postgresql"
	pacto := []byte("pactoVersion: \"2.6\"\nservice: {name: postgresql, version: 1.0.0, offering: postgresql}\n")
	digest := e.pushFiles(t, repo, "1.0.0", map[string][]byte{DefaultContractPath: pacto,
		producer.OfferingFile: []byte("adapterValues: {region: eu-west-1, size: s}\nadapters:\n  staging: {values: {size: m}}\n")}, nil)
	bare := e.pushFiles(t, e.registry+"/bare", "1.0.0", map[string][]byte{DefaultContractPath: pacto}, nil)
	broken := e.pushFiles(t, e.registry+"/broken", "1.0.0", map[string][]byte{DefaultContractPath: pacto, producer.OfferingFile: []byte("bogus: 1\n")}, nil)
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Registry: e.registry}})
	got, err := e.svc.bindingValues(ctx, "postgresql@staging")
	if err != nil || got["region"] != "eu-west-1" || got["size"] != "m" || len(got) != 2 {
		t.Fatalf("by name: %v %v", got, err)
	}
	if got, err := e.svc.bindingValues(ctx, "oci://"+repo+"@"+digest+"@production"); err != nil || got["size"] != "s" {
		t.Fatalf("by reference: %v %v", got, err)
	}
	if got, err := e.svc.bindingValues(ctx, e.registry+"/bare@"+bare+"@dev"); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("an offering that sets no values: %v %v", got, err)
	}
	for name, tc := range map[string]struct {
		ctx     context.Context
		binding string
		want    refusal.Code
	}{
		"no environment":     {ctx, "@staging", refusal.ArgumentInvalid},
		"not published":      {ctx, "nothing@staging", refusal.RegistryUnreadable},
		"unreadable listing": {WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Registry: e.registry, Store: failingTags{e.reg}}}), "postgresql@staging", refusal.RegistryUnreadable},
		"broken producers":   {ctx, e.registry + "/broken@" + broken + "@staging", refusal.ContractInvalid},
	} {
		if _, err := e.svc.bindingValues(tc.ctx, tc.binding); !isRefusal(err, tc.want) {
			t.Errorf("%s: %v, want %s", name, err, tc.want)
		}
	}
	if _, err := e.svc.bindingValues(ctx, repo+"@sha256:"+strings.Repeat("0", 64)+"@staging"); err == nil {
		t.Error("a digest no manifest holds read")
	}
}

// TestAttachConformance: a published adapter whose live leg passed gets
// the caller's signed proof, the guarantees the live leg verified marked
// verified, readable as an attester's; a leg that did not pass, an
// adapter not read, one the static leg refuses or no signer attaches
// nothing.
func TestAttachConformance(t *testing.T) {
	e := newCanonEnv(t)
	passed := &adapterkit.LiveReport{Result: adapterkit.ResultPassed, Platform: "sha256:p", Verified: []string{"restore"}}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: declareSigning{Key: e.signKey}}})
	if err := e.svc.AttachConformance(ctx, block.Report{Ref: e.adapter, Live: passed}); err != nil {
		t.Fatal(err)
	}
	pem, _ := delivery.PublicKeyPEM(e.orgPub)
	trust := WithBlockCaller(t.Context(), BlockCaller{Facts: block.Facts{Read: true, Trust: &block.Trust{Publishers: []block.Publisher{{Key: pem, Attests: []block.Kind{block.KindAdapter}}}}}})
	proofs := e.svc.adapterProofs(trust, e.adapter.Repo+"@"+e.adapter.Digest)
	if len(proofs.Proofs) != 1 || !proofs.Proofs[0].Attests || proofs.Proofs[0].Proof.Live != adapterkit.ResultPassed || proofs.Proofs[0].Proof.Platform != "sha256:p" {
		t.Fatalf("%+v", proofs)
	}
	for name, tc := range map[string]struct {
		rep  block.Report
		want refusal.Code
	}{
		"failed leg":      {block.Report{Ref: e.adapter, Live: &adapterkit.LiveReport{Result: adapterkit.ResultFailed}}, refusal.ArgumentInvalid},
		"no digest":       {block.Report{Ref: block.Ref{Repo: e.adapter.Repo}, Live: passed}, refusal.ArgumentInvalid},
		"static refusal":  {block.Report{Ref: e.pushAdapter(t, "on-offering", "oci://"+e.host+"/vendor/catalog/postgresql@"+e.pg), Live: passed}, refusal.AdapterInterfaceMismatch},
		"implements none": {block.Report{Ref: block.Ref{Repo: e.host + "/vendor/catalog/postgresql", Digest: e.pg}, Live: passed}, refusal.AdapterInterfaceMismatch},
	} {
		if err := e.svc.AttachConformance(ctx, tc.rep); !isRefusal(err, tc.want) {
			t.Errorf("%s: %v, want %s", name, err, tc.want)
		}
	}
	missing := e.pushAdapter(t, "missing", "oci://"+e.registry+"/interfaces/gone@sha256:"+strings.Repeat("0", 64))
	for name, ref := range map[string]block.Ref{"adapter not read": {Repo: e.adapter.Repo, Digest: "sha256:" + strings.Repeat("0", 64)}, "interface not read": missing} {
		if err := e.svc.AttachConformance(ctx, block.Report{Ref: ref, Live: passed}); err == nil {
			t.Errorf("%s: attached", name)
		}
	}
	p := e.pushProducer(t)
	onProducer := e.pushAdapter(t, "on-producer", "oci://"+p.Repo+"@"+p.Digest)
	if err := e.svc.AttachConformance(ctx, block.Report{Ref: onProducer, Live: passed}); !isRefusal(err, refusal.ContractInvalid) {
		t.Errorf("an interface ref that names a producer: %v", err)
	}
	noKey := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: declareSigning{Key: filepath.Join(t.TempDir(), "none.key")}}})
	if err := e.svc.AttachConformance(noKey, block.Report{Ref: e.adapter, Live: passed}); err == nil || !strings.Contains(err.Error(), "none.key") {
		t.Errorf("no signer: %v", err)
	}
}

// TestVerifiedGuarantees: a guarantee the live leg verified, by its head
// name, reads verified; the others keep their status and the input is
// left as it was.
func TestVerifiedGuarantees(t *testing.T) {
	gs := []adapterkit.Guarantee{{Name: "restore.pitr", Status: "declared"}, {Name: "readiness", Status: "declared"}}
	got := verifiedGuarantees(gs, []string{"restore"})
	if got[0].Status != adapterkit.GuaranteeVerified || got[1].Status != "declared" || gs[0].Status != "declared" {
		t.Fatalf("%+v (input %+v)", got, gs)
	}
}

// TestKubeLiveErrors: the live cluster passes on every read that fails,
// finds no XRD of a kind none defines and reads a cluster-scoped kind
// without a namespace.
func TestKubeLiveErrors(t *testing.T) {
	dyn := dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		gvrXRDs: "CompositeResourceDefinitionList", gvrXRDsV1: "CompositeResourceDefinitionList", gvrCompositions: "CompositionList",
		{Group: "platform.acme.io", Version: "v1", Resource: "things"}: "ThingList"},
		liveObj("apiextensions.crossplane.io/v2", "CompositeResourceDefinition", "", "things.platform.acme.io", map[string]any{"spec": map[string]any{
			"group": "platform.acme.io", "names": map[string]any{"kind": "Thing", "plural": "things"}}}),
		liveObj("platform.acme.io/v1", "Thing", "", "one", nil))
	k := NewKubeLive(dyn)
	if _, err := k.Identity(t.Context()); err == nil {
		t.Error("a cluster with no kube-system read an identity")
	}
	if x, comps, err := k.Target(t.Context(), "platform.acme.io/v1", "Postgres"); x != nil || comps != nil || err != nil {
		t.Errorf("no XRD of the kind: %v %v %v", x, comps, err)
	}
	if x, _, err := k.Target(t.Context(), "platform.acme.io/v1", "Thing"); x == nil || err != nil {
		t.Fatalf("the Thing XRD: %v %v", x, err)
	}
	if got, err := k.Get(t.Context(), "platform.acme.io/v1", "Thing", "", "one"); err != nil || got["kind"] != "Thing" {
		t.Errorf("a cluster-scoped read: %v %v", got, err)
	}
	if _, err := k.Get(t.Context(), "platform.acme.io/v1", "Thing", "", "none"); err == nil {
		t.Error("a missing object read")
	}
	if _, err := k.SecretKeys(t.Context(), "shop", "none"); err == nil {
		t.Error("a missing Secret read")
	}
	dyn.PrependReactor("list", "compositeresourcedefinitions", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("xrds down")
	})
	if _, _, err := k.Target(t.Context(), "platform.acme.io/v1", "Postgres"); err == nil || !strings.Contains(err.Error(), "xrds down") {
		t.Errorf("an XRD listing that fails: %v", err)
	}
}

// TestKubeLiveCompositionsUnread: a Composition listing that fails is the
// target's error, never an XRD with no Compositions.
func TestKubeLiveCompositionsUnread(t *testing.T) {
	xrd := liveObj("apiextensions.crossplane.io/v2", "CompositeResourceDefinition", "", "xpostgres.platform.acme.io", map[string]any{"spec": map[string]any{
		"group": "platform.acme.io", "names": map[string]any{"kind": "XPostgres", "plural": "xpostgres"}}})
	dyn := dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		gvrXRDs: "CompositeResourceDefinitionList", gvrCompositions: "CompositionList"}, xrd)
	dyn.PrependReactor("list", "compositions", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("compositions down")
	})
	if _, _, err := NewKubeLive(dyn).Target(t.Context(), "platform.acme.io/v1", "XPostgres"); err == nil || !strings.Contains(err.Error(), "compositions down") {
		t.Fatalf("%v", err)
	}
}
