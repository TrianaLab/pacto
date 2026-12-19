// Command seedregistry serves a local OCI registry, in memory, that already
// holds the starter catalog imported into an organization, so an agent or a
// person can list offerings and plan a change with no cluster, no Docker and
// no registry of their own (cold test r12 B6).
//
//	go run ./cmd/seedregistry [--addr 127.0.0.1:5055] [--org acme] [--dir catalog/starter] [--keys dir]
//
// It builds the starter catalog from --dir (its Configuration packages are
// placeholders, so a plan works and an install does not), pushes it under
// <addr>/upstream signed by a vendor key, then runs pacto block starter
// into <addr>/<org> signed by an installation key, the same import an
// installation runs. It prints the environment and the commands that use
// the registry, then serves until it is stopped. The registry forgets
// everything when it stops; run it again to seed a fresh one.
package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/plugin"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// packVersion is the version the seeded starter catalog is pushed at.
const packVersion = "1.0.0"

type opts struct {
	addr, org, dir, keys string
}

// stdout and exit are where main prints and how it ends (a test's).
var (
	stdout io.Writer = os.Stdout
	exit             = os.Exit
)

func main() {
	var o opts
	fs := flag.NewFlagSet("seedregistry", flag.ContinueOnError)
	fs.StringVar(&o.addr, "addr", "127.0.0.1:5055", "the address the registry listens on")
	fs.StringVar(&o.org, "org", "acme", "the organization path the starter catalog is imported under")
	fs.StringVar(&o.dir, "dir", "catalog/starter", "the starter catalog source tree")
	fs.StringVar(&o.keys, "keys", "", "where the vendor and installation keys and the built catalog are written (default: pacto-seed under the temporary directory)")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := fs.Parse(os.Args[1:])
	if err == nil {
		err = run(ctx, o, stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		exit(1)
	}
}

// run seeds a registry at o.addr, prints how to use it to w, then serves
// until ctx ends.
func run(ctx context.Context, o opts, w io.Writer) error {
	ln, err := net.Listen("tcp", o.addr)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: registry.New(registry.Logger(log.New(io.Discard, "", 0)), registry.WithReferrersSupport(true)), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close() //nolint:errcheck // the registry stops with the command
	s, err := seed(ctx, ln.Addr().String(), o)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(w, s.usage())
	<-ctx.Done()
	return nil
}

// seeded is what seed wrote: the registry host, the organization registry
// the starter catalog was imported into and the key files.
type seeded struct {
	host, registry, installKey, installPub, vendorPub, trust string
}

// usage is the environment and the commands that use the seeded registry.
func (s seeded) usage() string {
	return fmt.Sprintf(`The starter catalog is imported into %[2]s.

Use it from another shell:
  export PACTO_INSECURE_REGISTRIES=%[1]s PACTO_DELIVERY_TRUST=%[5]s KUBECONFIG=%[6]s
  pacto block list --registry %[2]s --kind offering
  pacto mcp --registry %[2]s --delivery-trust %[5]s

PACTO_DELIVERY_TRUST trusts the catalog's and the installation's golden
paths, and KUBECONFIG names no cluster, so nothing reads one.
Publish with the installation key: --sign-key %[3]s
The registry forgets everything when this command stops (Ctrl+C).
`, s.host, s.registry, s.installKey, s.installPub, s.trust, filepath.Join(filepath.Dir(s.trust), "no-cluster"))
}

// trustConfig is the trust config whose template keys are the catalog's
// vendor key and the installation key: a golden path the import copied
// keeps the vendor's signature, one it rewrote carries the installation's.
func trustConfig(vendorPub, installPub string) ([]byte, error) {
	var b strings.Builder
	b.WriteString("keys:\n")
	for _, k := range []struct{ name, pub string }{{"catalog", vendorPub}, {"installation", installPub}} {
		raw, err := os.ReadFile(k.pub)
		if err != nil {
			return nil, err
		}
		b.WriteString("  - name: " + k.name + "\n    role: template\n    publicKey: |\n")
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			b.WriteString("      " + line + "\n")
		}
	}
	return []byte(b.String()), nil
}

// seed builds the starter catalog, pushes it under host/upstream signed by
// a vendor key and imports it into host/<org> with pacto block starter,
// signed by an installation key.
func seed(ctx context.Context, host string, o opts) (seeded, error) {
	keys := cmp.Or(o.keys, filepath.Join(os.TempDir(), "pacto-seed"))
	// The registry is anonymous plain HTTP: no credential helper runs.
	// os.Setenv fails only on a malformed name.
	_ = os.Setenv("PACTO_INSECURE_REGISTRIES", host)
	_ = os.Setenv("DOCKER_CONFIG", keys)
	s := seeded{host: host, registry: host + "/" + o.org, installKey: filepath.Join(keys, "installation.key"),
		installPub: filepath.Join(keys, "installation.pub"), vendorPub: filepath.Join(keys, "vendor.pub"), trust: filepath.Join(keys, "trust.yaml")}
	vendorKey := filepath.Join(keys, "vendor.key")
	err := errors.Join(os.MkdirAll(keys, 0o700), writeKey(vendorKey, s.vendorPub), writeKey(s.installKey, s.installPub))
	var trust []byte
	if err == nil {
		trust, err = trustConfig(s.vendorPub, s.installPub)
	}
	if err == nil {
		err = os.WriteFile(s.trust, trust, 0o600)
	}
	var pack string
	if err == nil {
		pack, err = pushStarter(ctx, host, o.dir, keys, vendorKey)
	}
	var out bytes.Buffer
	if err == nil {
		err = pacto(ctx, &out, "block", "starter", "--registry", s.registry, "--sign-key", s.installKey,
			"--catalog", pack, "--trust-key", s.vendorPub, "--no-cluster")
	}
	if err != nil {
		return seeded{}, fmt.Errorf("seeding the starter catalog: %w\n%s", err, out.String())
	}
	return s, nil
}

// pacto runs one pacto command in process, wired as cmd/pacto wires it.
func pacto(ctx context.Context, out io.Writer, args ...string) error {
	c := oci.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.WithInsecureRegistries(oci.EnvInsecureRegistries()...))
	svc := app.NewService(oci.NewCachedStore(c), &plugin.SubprocessRunner{})
	svc.RegistryIndex = true
	root := cli.NewRootCommand(svc, cli.VersionInfo{Version: "dev"})
	root.SetOut(out)
	root.SetErr(out)
	return cli.Execute(oci.WithPingCache(ctx), root, args)
}

// writeKey writes a new plain PKCS#8 ECDSA key to priv and its public key
// to pub.
func writeKey(priv, pub string) error {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader) // crypto/rand never fails
	der, _ := x509.MarshalPKCS8PrivateKey(k)                // an ECDSA key always marshals
	pder, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)      // so does its public key
	return errors.Join(
		os.WriteFile(priv, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600),
		os.WriteFile(pub, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pder}), 0o600))
}

// placeholderXpkg writes a placeholder Configuration package: building a
// real one takes the crossplane CLI, and a plan never installs it.
// ponytail: placeholder packages; build with catalogsrc.CrossplaneXpkg if a seeded registry must install.
func placeholderXpkg(_, out string) error {
	img, _ := random.Image(64, 1) // crypto/rand never fails
	return tarball.WriteToFile(out, name.MustParseReference("pkg.local/placeholder:1"), img)
}

// noRenderer is a crossplane render that cannot run: each adapter's proof
// carries its static leg alone.
func noRenderer(context.Context, ...string) ([]byte, error) {
	return nil, adapterkit.ErrRendererUnavailable
}

// pushStarter builds the starter catalog from dir into out, pushes every
// entry and the pack under host/upstream, each signed by the vendor key
// and each adapter carrying its conformance proof, and answers the pack's
// <repository>:<version>.
func pushStarter(ctx context.Context, host, dir, out, vendorKey string) (string, error) {
	src, err := catalogsrc.Load(dir)
	var b *catalogsrc.Built
	var proofs map[string]adapterkit.Proof
	var kp *signing.Keypair
	if err == nil {
		b, err = src.Build(ctx, host+"/upstream", packVersion, out, placeholderXpkg)
	}
	if err == nil {
		proofs, err = b.Proofs(ctx, src, noRenderer)
	}
	if err == nil {
		kp, err = signing.LoadKey(vendorKey)
	}
	if err != nil {
		return "", err
	}
	signer := signing.Keyed(kp, "")
	kc := oci.NewKeychain(oci.EnvCredentialOptions())
	reg := publish.NewClient(kc, host)
	c := oci.NewClient(kc, oci.WithInsecureRegistries(host))
	for _, e := range b.Pack.Entries {
		err = errors.Join(err, pushEntry(ctx, c, reg, b, e), publish.SignDigest(ctx, reg, signer, e.Repo(), e.Digest()))
		if p, ok := proofs[e.Name]; ok && e.Kind == catalogpack.KindAdapter {
			err = errors.Join(err, publish.AttachConformance(ctx, reg, signer, e.Repo(), e.Digest(), p))
		}
	}
	raw, _ := json.Marshal(b.Pack) // plain data
	art := ocireferrer.Build(catalogpack.ArtifactType, catalogpack.ArtifactType, raw, nil, nil)
	at := catalogsrc.PackRef(host+"/upstream", b.Pack)
	packRepo := strings.TrimSuffix(at, ":"+b.Pack.Version)
	r, _ := remote.NewRepository(packRepo) // host is the listener's address, so the reference parses
	r.PlainHTTP = true
	digest := art.ManifestDesc.Digest.String()
	return at, errors.Join(err, ocireferrer.Push(ctx, r, art), reg.Tag(ctx, packRepo, digest, b.Pack.Version),
		publish.SignDigest(ctx, reg, signer, packRepo, digest))
}

// pushEntry pushes the built entry e by digest and tags its version.
func pushEntry(ctx context.Context, c *oci.Client, reg publish.Registry, b *catalogsrc.Built, e catalogpack.Entry) error {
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
