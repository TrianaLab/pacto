package block

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const (
	ifaceRepo   = "ghcr.io/trianalab/pacto/catalog/interfaces/postgresql"
	ifaceDigest = "sha256:5e1c000000000000000000000000000000000000000000000000000000000000"
)

// kitBlock is the adapterkit fixture bundle dir read as a block at r.
func kitBlock(t *testing.T, dir string, r Ref) Block {
	t.Helper()
	root := filepath.Join("..", "adapterkit", "testdata", dir)
	files := map[string][]byte{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)], err = os.ReadFile(p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	c, err := contract.Parse(bytes.NewReader(files["pacto.yaml"]))
	if err != nil {
		t.Fatal(err)
	}
	return FromBundle(r, c, files)
}

func ifaceBlock(t *testing.T, signer string) Block {
	b := kitBlock(t, "interface", Ref{Repo: ifaceRepo, Version: "1.0.0", Digest: ifaceDigest})
	b.Provenance.Signer = signer
	return b
}

func TestFromBundleReadsInterfaceAndAdapter(t *testing.T) {
	iface := ifaceBlock(t, "")
	rds := kitBlock(t, "aws-rds", Ref{Repo: "reg.io/acme/adapters/postgresql/aws-rds", Digest: "sha256:a"})
	if iface.Kind != KindInterface || iface.Params["properties"] == nil || iface.ParamsUnread != "" {
		t.Fatalf("interface %+v", iface)
	}
	if rds.Kind != KindAdapter || rds.Params["properties"] == nil ||
		!slices.ContainsFunc(rds.Requires, func(q Requirement) bool {
			return q.Kind == string(KindInterface) && q.Name == "postgresql" && q.Ref == "oci://"+ifaceRepo+"@"+ifaceDigest
		}) {
		t.Fatalf("adapter %+v", rds)
	}
}

func TestInterfaceCoreCheck(t *testing.T) {
	iface := ifaceBlock(t, "")
	if got := interfaceCoreCheck(t.Context(), nil, iface); len(got) != 0 {
		t.Fatalf("a canonical core: %v", got)
	}
	iface.Files = map[string][]byte{"pacto.yaml": iface.Files["pacto.yaml"], "configuration/provisioning.schema.json": []byte(`{"type":"object","additionalProperties":false,"properties":{}}`)}
	if got := interfaceCoreCheck(t.Context(), nil, iface); len(got) == 0 || got[0].Code != refusal.InterfaceInvalid {
		t.Fatalf("a core with no extensions: %v", got)
	}
	if got := interfaceCoreCheck(t.Context(), nil, Block{Files: map[string][]byte{"pacto.yaml": []byte(":")}}); len(got) != 1 || got[0].Code != refusal.ContractInvalid {
		t.Fatalf("an unreadable contract: %v", got)
	}
}

func TestKitCheck(t *testing.T) {
	rds := kitBlock(t, "aws-rds", Ref{Repo: "reg.io/acme/adapters/postgresql/aws-rds", Digest: "sha256:a"})
	bf := kitBlock(t, "acme-xpostgres", Ref{Repo: "reg.io/acme/adapters/postgresql/acme-xpostgres", Digest: "sha256:b"})
	trusted := func(signer string) *Kernel {
		return NewKernel(Options{Registry: (&fakeRegistry{}).add(ifaceBlock(t, signer)), Facts: func(context.Context) Facts { return Facts{Trust: &Trust{Signers: []string{"pacto release"}}} }})
	}
	if v, why, out := kitCheck(t.Context(), trusted("pacto release"), rds); v != "" || len(out) != 0 || why != "serves large, medium, small" {
		t.Fatalf("a conformant adapter: %q %q %v", v, why, out)
	}
	if _, why, out := kitCheck(t.Context(), trusted(""), bf); len(out) != 0 || !strings.Contains(why, "narrows version") || !strings.Contains(why, "ADAPTER_PARTIAL_COVERAGE") {
		t.Fatalf("a brownfield adapter: %q %v", why, out)
	}
	if _, _, out := kitCheck(t.Context(), trusted("someone else"), rds); len(out) != 1 || out[0].Code != refusal.AdapterInterfaceMismatch {
		t.Fatalf("an interface of the same slug from another signer: %v", out)
	}
	if v, why, _ := kitCheck(t.Context(), NewKernel(Options{Registry: &fakeRegistry{}}), rds); v != VerdictNotRun || !strings.Contains(why, "was not read") {
		t.Fatalf("an unread interface: %q %q", v, why)
	}
	broken := ifaceBlock(t, "")
	broken.Files = map[string][]byte{"pacto.yaml": []byte(":")}
	if _, _, out := kitCheck(t.Context(), NewKernel(Options{Registry: (&fakeRegistry{}).add(broken)}), rds); len(out) != 1 || out[0].Code != refusal.ContractInvalid {
		t.Fatalf("an unreadable interface: %v", out)
	}
	if _, _, out := kitCheck(t.Context(), nil, Block{Files: map[string][]byte{"pacto.yaml": []byte(":")}}); len(out) != 1 || out[0].Code != refusal.ContractInvalid {
		t.Fatalf("an unreadable adapter: %v", out)
	}
}

func TestAdapterBindings(t *testing.T) {
	rds := kitBlock(t, "aws-rds", Ref{})
	if to, ok := adapterBindings(rds, "instanceClass"); !ok || to != "spec.extensions.awsRds.instanceClass" {
		t.Fatalf("identity: %q %v", to, ok)
	}
	rds.Files["producers.yaml"] = append(rds.Files["producers.yaml"], []byte("fields: {extensions.awsRds.region: spec.forProvider.region}\n")...)
	if to, ok := adapterBindings(rds, "region"); !ok || to != "spec.forProvider.region" {
		t.Fatalf("mapped: %q %v", to, ok)
	}
	if _, ok := adapterBindings(Block{Files: map[string][]byte{"pacto.yaml": []byte(":")}}, "x"); ok {
		t.Fatal("an unreadable adapter binds")
	}
}

// TestInterfaceBindings: an interface's core binds to its XRD's spec, so
// the block suite never reads a core field as one that sets nothing.
func TestInterfaceBindings(t *testing.T) {
	iface := ifaceBlock(t, "")
	for p, want := range map[string]string{"class": classField, "storageGi": "spec.storageGi", "extensions": "spec.extensions"} {
		if to, ok := interfaceBindings(iface, p); !ok || to != want {
			t.Errorf("%s: %q %v, want %s", p, to, ok, want)
		}
	}
	refs, _ := checkBindings(t.Context(), NewKernel(Options{Registry: &fakeRegistry{}}), specOf(KindInterface), iface)
	if len(refs) != 0 {
		t.Fatalf("the core of a canonical interface: %v", refs)
	}
}

func TestCatalogRegistry(t *testing.T) {
	for repo, want := range map[string]string{
		"reg.io/acme/interfaces/postgresql":       "reg.io/acme",
		"reg.io/acme/adapters/postgresql/aws-rds": "reg.io/acme",
		"reg.io/acme/postgresql":                  "reg.io/acme",
	} {
		if got := catalogRegistry(repo); got != want {
			t.Errorf("%s: %s", repo, got)
		}
	}
}

func TestInterfaceAndAdapterInUse(t *testing.T) {
	adapterRepo := "reg.io/acme/adapters/postgresql/aws-rds"
	rds := kitBlock(t, "aws-rds", Ref{Repo: adapterRepo, Digest: "sha256:a"})
	offering := Block{Ref: Ref{Repo: "reg.io/acme/postgresql", Digest: "sha256:o"}, Kind: KindOffering, Name: "postgresql",
		Requires: []Requirement{{Kind: string(KindInterface), Name: "postgresql", Ref: "oci://" + ifaceRepo + "@" + ifaceDigest},
			{Kind: string(KindAdapter), Name: "aws-rds", Ref: adapterRepo + "@sha256:a"}}}
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(rds).add(offering)})
	uses, err := interfaceInUse(t.Context(), k, Ref{Repo: ifaceRepo})
	if err != nil || !slices.Equal(uses, []Use{{Place: "adapter postgresql-aws-rds"}, {Place: "offering postgresql"}}) {
		t.Fatalf("interface uses %v %v", uses, err)
	}
	if uses, err := adapterInUse(t.Context(), k, Ref{Repo: adapterRepo}); err != nil || !slices.Equal(uses, []Use{{Place: "offering postgresql"}}) {
		t.Fatalf("adapter uses %v %v", uses, err)
	}
	down := NewKernel(Options{Registry: listing{fakeRegistry: &fakeRegistry{}, err: errors.New("registry down")}})
	if _, err := interfaceInUse(t.Context(), down, Ref{Repo: ifaceRepo}); err == nil {
		t.Fatal("an unread listing is not in use")
	}
}

func TestAdapterProducersFileIsItsOwn(t *testing.T) {
	rds := kitBlock(t, "aws-rds", Ref{})
	if got := outputsCheck(t.Context(), nil, rds); len(got) != 0 {
		t.Fatalf("an adapter's producers file: %v", got)
	}
	rds.Files["producers.yaml"] = []byte("nope: 1\n")
	if got := outputsCheck(t.Context(), nil, rds); len(got) != 1 || got[0].Code != refusal.ContractInvalid {
		t.Fatalf("an unknown key: %v", got)
	}
}

func TestTrustOfInterfacesAndAdapters(t *testing.T) {
	kindless := Publisher{Identity: "i", Issuer: "x"}
	if kindless.Judges(KindInterface) || kindless.Judges(KindAdapter) || !kindless.Judges(KindOffering) {
		t.Fatal("a kind-less publisher judges an interface or an adapter")
	}
	named := Publisher{Identity: "i", Issuer: "x", Kinds: []Kind{KindAdapter}}
	if !named.Judges(KindAdapter) || named.AttestsFor(KindAdapter) {
		t.Fatal("trust to publish an adapter attests its conformance")
	}
	if !(Publisher{Attests: []Kind{KindAdapter}}).AttestsFor(KindAdapter) {
		t.Fatal("an attester is refused")
	}
	if _, err := ParseTrust([]byte("publishers: [{identity: i, issuer: x, kinds: [adapter], attests: [adapter]}]")); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseTrust([]byte("publishers: [{identity: i, issuer: x, attests: [offering]}]")); err == nil || !strings.Contains(err.Error(), "attests") {
		t.Fatalf("attests offering: %v", err)
	}
}
