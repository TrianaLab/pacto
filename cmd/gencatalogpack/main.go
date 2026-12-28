// Command gencatalogpack validates, builds, checks and pushes a catalog pack
// from its source tree (default catalog/starter).
//
//	gencatalogpack validate [--dir d]
//	gencatalogpack build --out <dir> [--dir d] [--base b] [--version v]
//	gencatalogpack check [--dir d] [--base b] [--digest-only] [--update-golden] [--sign-key file]
//	gencatalogpack push [--dir d] [--base b] --version v [--sign-key file]
//
// validate runs pacto check on every bundle with a resolver over the tree,
// then the layout of its interfaces and adapters. build validates, pins
// each bundle's references to the digests of the entries it builds, builds
// each package with the crossplane CLI and writes pack.json, the xpkg files
// and each adapter's conformance proof predicate (proofs/<adapter>.json,
// the kit's static and render legs) to --out. check runs the block
// conformance suite on every bundle entry (a failed check exits 1; check 9
// runs each adapter's render leg and renders each offering's Compositions
// against the goldens under render/<offering> of the tree, written by
// --update-golden; a missing golden or CLI leaves it not run), then
// compares every entry with what is published at its version: absent and
// identical pass, a conflict fails (exit 1) and an unreadable registry
// exits 75; with --sign-key it also requires every adapter to carry a
// conformance proof that key signed. push builds and pushes every entry, then the pack (refused
// under ghcr.io/trianalab unless PACTO_ALLOW_PROD=1; the release job signs
// keyless); with --sign-key it signs every entry and the pack and attaches
// each adapter's conformance proof, which the release job attests keyless
// instead. The logic lives in catalogsrc; this file only wires flags.
package main

import (
	"bytes"
	"context"
	"crypto"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/words"
)

const usage = "usage: gencatalogpack validate|build|check|push [--dir d] [--base b] [--version v] [--out dir] [--digest-only] [--update-golden] [--sign-key file]"

// exitUnread is the exit code of a check that could not read the registry:
// confirm in CI, never a pass.
const exitUnread = 75

// errUnread marks a check that could not read the registry.
var errUnread = errors.New("unread")

func main() {
	if err := run(oci.WithPingCache(context.Background()), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		if errors.Is(err, errUnread) {
			os.Exit(exitUnread)
		}
		os.Exit(1)
	}
}

type opts struct {
	dir, base, version, out, signKey string
	digestOnly, updateGolden         bool
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	var o opts
	fs.StringVar(&o.dir, "dir", "catalog/starter", "the catalog source tree")
	fs.StringVar(&o.base, "base", catalogsrc.SourceBase, "the registry path the pack and its entries are published under")
	fs.StringVar(&o.version, "version", "0.0.0-dev", "the pack version (the core version on release)")
	fs.StringVar(&o.out, "out", "", "where build writes pack.json and the packages")
	fs.StringVar(&o.signKey, "sign-key", "", "a cosign key push signs every entry, the pack and each adapter's conformance proof with, and check verifies each adapter's proof against")
	fs.BoolVar(&o.digestOnly, "digest-only", false, "check prints only the pack digest")
	fs.BoolVar(&o.updateGolden, "update-golden", false, "check writes each offering's golden renders instead of comparing them")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	src, err := catalogsrc.Load(o.dir)
	if err != nil {
		return err
	}
	switch args[0] {
	case "validate":
		return src.Validate(ctx)
	case "build":
		if o.out == "" {
			return errors.New("build needs --out <dir>")
		}
		return build(ctx, src, o)
	case "check":
		return check(ctx, src, o)
	case "push":
		return push(ctx, src, o)
	}
	return fmt.Errorf("unknown subcommand %q; %s", args[0], usage)
}

// built builds src for o into o.out, a temporary directory when unset.
func built(ctx context.Context, src *catalogsrc.Source, o opts) (*catalogsrc.Built, []byte, error) {
	out := o.out
	if out == "" {
		tmp, err := os.MkdirTemp("", "gencatalogpack-")
		if err != nil {
			return nil, nil, err
		}
		out = tmp
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, nil, err
	}
	b, err := src.Build(ctx, o.base, o.version, out, catalogsrc.CrossplaneXpkg)
	if err != nil {
		return nil, nil, err
	}
	raw, err := json.Marshal(b.Pack)
	return b, raw, err
}

func build(ctx context.Context, src *catalogsrc.Source, o opts) error {
	b, raw, err := built(ctx, src, o)
	if err != nil {
		return err
	}
	var pretty bytes.Buffer
	_ = json.Indent(&pretty, raw, "", "  ")
	if err := os.WriteFile(filepath.Join(o.out, "pack.json"), append(pretty.Bytes(), '\n'), 0o644); err != nil {
		return err
	}
	proofs, err := b.Proofs(ctx, src, catalogsrc.CrossplaneCLI)
	if err != nil {
		return err
	}
	if err := writeProofs(filepath.Join(o.out, "proofs"), proofs); err != nil {
		return err
	}
	for _, e := range b.Pack.Entries {
		fmt.Printf("%-9s %-24s %s %s\n", e.Kind, e.Name, e.Version, e.Ref)
	}
	fmt.Printf("pack %s, %s: %s\n", catalogsrc.PackRef(o.base, b.Pack), words.Count(len(b.Pack.Entries), "entry", "entries"), packArtifact(raw).ManifestDesc.Digest)
	return nil
}

// check runs the conformance suite on every bundle entry, then compares
// every entry with what is published at its version.
func check(ctx context.Context, src *catalogsrc.Source, o opts) error {
	b, raw, err := built(ctx, src, o)
	if err != nil {
		return err
	}
	if o.digestOnly {
		fmt.Println(packArtifact(raw).ManifestDesc.Digest)
		return nil
	}
	reports, err := b.Test(ctx, src.Render(catalogsrc.CrossplaneCLI, o.updateGolden))
	for _, r := range reports {
		fmt.Printf("suite %-10s %s\n", r.Verdict, r.Ref)
	}
	if err != nil {
		return fmt.Errorf("the conformance suite failed:\n%w", err)
	}
	reg := publish.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.EnvInsecureRegistries()...)
	lines, conflicts, err := b.Published(ctx, func(ctx context.Context, at string) (string, error) {
		head, err := reg.Head(ctx, at)
		if head == nil || err != nil {
			return "", err
		}
		return head.Digest, nil
	})
	for _, l := range lines {
		fmt.Println(l)
	}
	if err != nil {
		return fmt.Errorf("%w: %v", errUnread, err)
	}
	if conflicts != nil {
		return fmt.Errorf("published entries changed without a new version: %s; raise each entry's version in catalog.yaml", strings.Join(conflicts, ", "))
	}
	if o.signKey == "" {
		return nil
	}
	kp, err := signing.LoadKey(o.signKey)
	if err != nil {
		return err
	}
	return checkProofs(ctx, reg, b, kp.GetPublicKey())
}

// checkProofs: every adapter entry of b carries a conformance proof, signed
// by the key pub, that names the adapter as built.
func checkProofs(ctx context.Context, reg *publish.Client, b *catalogsrc.Built, pub crypto.PublicKey) error {
	attesters := []publish.Attester{{Name: "--sign-key", Verify: publish.PolicyVerifier(signing.Policy{Key: pub})}}
	var missing []string
	for _, e := range b.Pack.Entries {
		if e.Kind != catalogpack.KindAdapter {
			continue
		}
		proofs, err := publish.ConformanceProofs(ctx, reg, e.Repo(), e.Digest(), attesters)
		if err != nil {
			return fmt.Errorf("%w: reading the conformance proofs of %s: %v", errUnread, e.Ref, err)
		}
		built := adapterkit.CanonicalDigest(adapterkit.FilesOf(b.Bundles[e.Path()].FS))
		if !slices.ContainsFunc(proofs, func(p adapterkit.SignedProof) bool { return p.Attests && p.Proof.Adapter == built }) {
			missing = append(missing, e.Ref)
			continue
		}
		fmt.Printf("proof     %s\n", e.Ref)
	}
	if missing != nil {
		return fmt.Errorf("adapters with no conformance proof signed by --sign-key: %s", strings.Join(missing, ", "))
	}
	return nil
}

// push builds and pushes every entry, then the pack, each signed with
// --sign-key when given.
func push(ctx context.Context, src *catalogsrc.Source, o opts) error {
	if strings.HasPrefix(o.base, "ghcr.io/trianalab") && os.Getenv("PACTO_ALLOW_PROD") != "1" {
		return errors.New("pushing under ghcr.io/trianalab is the release job's: set --base to another registry")
	}
	b, raw, err := built(ctx, src, o)
	if err != nil {
		return err
	}
	kc := oci.NewKeychain(oci.EnvCredentialOptions())
	insecure := oci.EnvInsecureRegistries()
	c := oci.NewClient(kc, oci.WithInsecureRegistries(insecure...))
	reg := publish.NewClient(kc, insecure...)
	var signer *signing.Signer
	if o.signKey != "" {
		kp, err := signing.LoadKey(o.signKey)
		if err != nil {
			return err
		}
		s := signing.Keyed(kp, "")
		signer = &s
	}
	if err := pushEntries(ctx, src, c, reg, b, signer); err != nil {
		return err
	}
	art := packArtifact(raw)
	at := catalogsrc.PackRef(o.base, b.Pack)
	if err := c.Do(ctx, at, func(r name.Reference, opts []remote.Option) error {
		for _, l := range []struct {
			data []byte
			mt   string
		}{{art.Config, art.ConfigDesc.MediaType}, {art.Payload, art.PayloadDesc.MediaType}} {
			if err := remote.WriteLayer(r.Context(), static.NewLayer(l.data, types.MediaType(l.mt)), opts...); err != nil {
				return err
			}
		}
		return remote.Put(r, rawManifest(art.Manifest), opts...)
	}); err != nil {
		return fmt.Errorf("%s: %w", at, err)
	}
	if err := sign(ctx, reg, signer, strings.TrimSuffix(at, ":"+b.Pack.Version), art.ManifestDesc.Digest.String()); err != nil {
		return err
	}
	fmt.Printf("%s@%s\n", at, art.ManifestDesc.Digest)
	return nil
}

// pushEntries pushes every entry of b, each signed by signer when there is
// one, which also attaches each adapter's conformance proof.
func pushEntries(ctx context.Context, src *catalogsrc.Source, c *oci.Client, reg *publish.Client, b *catalogsrc.Built, signer *signing.Signer) error {
	var proofs map[string]adapterkit.Proof
	if signer != nil {
		var err error
		if proofs, err = b.Proofs(ctx, src, catalogsrc.CrossplaneCLI); err != nil {
			return err
		}
	}
	for _, e := range b.Pack.Entries {
		if err := pushEntry(ctx, c, reg, b, e); err != nil {
			return fmt.Errorf("%s: %w", e.Ref, err)
		}
		if err := sign(ctx, reg, signer, e.Repo(), e.Digest()); err != nil {
			return err
		}
		if p, ok := proofs[e.Name]; ok {
			if err := publish.AttachConformance(ctx, reg, *signer, e.Repo(), e.Digest(), p); err != nil {
				return fmt.Errorf("%s: attaching its conformance proof: %w", e.Ref, err)
			}
		}
	}
	return nil
}

// writeProofs writes each adapter's conformance proof predicate to
// dir/<entry name>.json, which the release job attests keyless
// (cosign attest --type pacto.trianalab.io/adapter-conformance/v1).
func writeProofs(dir string, proofs map[string]adapterkit.Proof) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, p := range proofs {
		raw, err := json.MarshalIndent(p, "", "  ")
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name+".json"), append(raw, '\n'), 0o644)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// pushEntry pushes one entry by digest and tags its version.
func pushEntry(ctx context.Context, c *oci.Client, reg *publish.Client, b *catalogsrc.Built, e catalogpack.Entry) error {
	if e.Kind != catalogpack.KindPackage {
		d, err := c.Push(ctx, e.Repo()+":"+e.Version, b.Bundles[e.Path()])
		if err == nil && d != e.Digest() {
			err = fmt.Errorf("pushed as %s, built as %s", d, e.Digest())
		}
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

// sign signs repo@digest with signer, when there is one.
func sign(ctx context.Context, reg *publish.Client, signer *signing.Signer, repo, digest string) error {
	if signer == nil {
		return nil
	}
	return publish.SignDigest(ctx, reg, *signer, repo, digest)
}

// packArtifact is the pack layer raw as its one-layer OCI artifact.
func packArtifact(raw []byte) ocireferrer.Artifact {
	return ocireferrer.Build(catalogpack.ArtifactType, catalogpack.ArtifactType, raw, nil, nil)
}

// rawManifest is an OCI image manifest to put as is.
type rawManifest []byte

func (m rawManifest) RawManifest() ([]byte, error)      { return m, nil }
func (rawManifest) MediaType() (types.MediaType, error) { return types.OCIManifestSchema1, nil }
