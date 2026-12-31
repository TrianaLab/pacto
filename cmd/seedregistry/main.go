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
// installation runs, and publishes the services the help's worked example
// names (payments-webhooks and the shared gateway edge-gateway). It prints the environment and the commands that use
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
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/plugin"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// SeedCommand is the one line that seeds a registry, every flag at its
// default, as --help opens with it so a brief can quote it (cold test r18
// R18-9).
const SeedCommand = "go run ./cmd/seedregistry --addr 127.0.0.1:5055 --org acme --dir catalog/starter"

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
	fs.SetOutput(stdout)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(stdout, "Seed a local registry with the starter catalog, from the repository root:\n  %s\n\nIt prints the environment and every command that uses it, then serves until Ctrl+C.\n\nFlags:\n", SeedCommand)
		fs.PrintDefaults()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := fs.Parse(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return // --help printed the usage
	}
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
	host, registry, installKey, installPub, vendorPub, trust, agentKey string
	// blocksTrust is the blocks trust file (--trust-file): the vendor and
	// the installation as publishers, the vendor attesting adapters.
	blocksTrust string
	// recipe is the imported pacto-k3s adapter, pinned: the recipe pacto
	// bootstrap runs, signed by the installation key.
	recipe string
}

// usage is the environment and the commands that use the seeded registry.
func (s seeded) usage() string {
	return fmt.Sprintf(`Ready: the registry serves on %[1]s.

The starter catalog is imported into %[2]s, beside the services
payments-webhooks (team payments) and edge-gateway (team bookings), the
shared gateway that pacto block plan --help's worked example routes through.

It also declares the platform map (ladder %[10]s over staging and
production, gated by the approval gate %[11]s), the Stage %[12]s, the
placement %[13]s and the producer %[14]s, so every kind the help plans has a
block.

Use it from another shell:
  export PACTO_INSECURE_REGISTRIES=%[1]s PACTO_DELIVERY_TRUST=%[5]s KUBECONFIG=%[6]s
  pacto block list --registry %[2]s --kind offering
  pacto block list --registry %[2]s --kind service
  %[8]s --delivery-trust %[5]s --sign-key %[7]s --trust-file %[9]s

Plan an installation from the starter recipe the import signed:
  pacto bootstrap oracle --recipe %[15]s --trust-key %[4]s --input region=<region> --input compartment=<compartment> --plan plan.json

The blocks trust file %[9]s trusts the catalog's vendor (who
attests its adapters' conformance) and the installation as publishers:
pacto mcp above reads it, and a pacto block command takes it as
--trust-file too; without it an adapter's conformance is refused
AdapterNotConformant.

PACTO_DELIVERY_TRUST trusts the catalog's and the installation's golden
paths, and KUBECONFIG names no cluster, so nothing reads one: the MCP server
serves the fleet reads and the block tools, and no --delivery.
The installation key, %[3]s, signed the import and
the two services. Like every key it names no person, so a publish signed
with it writes a draft too; only a person's login publishes.

An agent drafts and previews with its own key, %[7]s: a key names
no person, so everything it signs is a draft a person accepts. pacto mcp
above signs pacto_block_publish's drafts and previews with it; on the CLI:
  pacto block publish --plan plan.json --draft --on-behalf-of <person> --sign-key %[7]s --rekor-url "" --registry %[2]s
  pacto block preview --plan plan.json --draft --on-behalf-of <person> --sign-key %[7]s --rekor-url "" --registry %[2]s
The registry forgets everything when this command stops (Ctrl+C).
`, s.host, s.registry, s.installKey, s.installPub, s.trust, filepath.Join(filepath.Dir(s.trust), "no-cluster"), s.agentKey, mcpCommand(s.registry),
		s.blocksTrust, SeedLadder, SeedGate, SeedStage, SeedPlacement, SeedProducer, s.recipe)
}

// mcpCommand is the pacto mcp the seed prints, every flag explicit (cold
// test r15 M21): pacto_capabilities then reports the fleet this command
// passed, with the index it reads. It is the restart command less
// --delivery, since the seed has no cluster.
func mcpCommand(registry string) string {
	return strings.Replace(tasks.RestartCommand(registry), " --delivery", "", 1)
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
		installPub: filepath.Join(keys, "installation.pub"), vendorPub: filepath.Join(keys, "vendor.pub"), trust: filepath.Join(keys, "trust.yaml"),
		agentKey: filepath.Join(keys, "agent.key")}
	vendorKey := filepath.Join(keys, "vendor.key")
	err := errors.Join(os.MkdirAll(keys, 0o700), writeKey(vendorKey, s.vendorPub), writeKey(s.installKey, s.installPub),
		writeKey(s.agentKey, filepath.Join(keys, "agent.pub")))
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
	if err == nil {
		err = pushServices(ctx, s.registry, s.installKey, keys)
	}
	if err == nil {
		err = seedPlatform(ctx, s.registry, s.installKey)
	}
	if err == nil {
		s.recipe, err = seedRecipe(ctx, s.registry)
	}
	if err == nil {
		s.blocksTrust = filepath.Join(keys, "blocks-trust.yaml")
		err = writeBlocksTrust(s.blocksTrust, s.vendorPub, s.installPub)
	}
	if err != nil {
		return seeded{}, fmt.Errorf("seeding the starter catalog: %w\n%s", err, out.String())
	}
	return s, nil
}

// seedRecipe is the pinned ref of the app.StarterRecipe adapter the import
// wrote under registry.
func seedRecipe(ctx context.Context, registry string) (string, error) {
	var list bytes.Buffer
	if err := pacto(ctx, &list, "block", "list", "--registry", registry, "--kind", "adapter", "--q", app.StarterRecipe); err != nil {
		return "", err
	}
	for _, line := range strings.Split(list.String(), "\n") {
		if f := strings.Fields(line); len(f) >= 3 && f[1] == app.StarterRecipe && strings.Contains(f[2], "@sha256:") {
			return f[2], nil
		}
	}
	return "", fmt.Errorf("the import wrote no pinned %s adapter:\n%s", app.StarterRecipe, list.String())
}

// Services are the services the help's worked example and the cold tests
// name (cold test r13 B5): payments-webhooks, the service the example
// edits, and edge-gateway, the shared gateway its route goes through.
const (
	ExampleService = "payments-webhooks"
	ExampleGateway = "edge-gateway"
	// ExampleDatabaseService is a service that already holds a database,
	// db, the configuration the backup task attaches to.
	ExampleDatabaseService = "orders"
)

// exampleServiceYAML is payments-webhooks as published: one http
// interface with a port, the one a route sends to.
const exampleServiceYAML = `pactoVersion: "2.6"
service:
  name: payments-webhooks
  version: 1.0.0
  summary: Receives the payment provider's webhooks
  owner:
    team: payments
interfaces:
  - name: api
    type: openapi
    ref: interfaces/openapi.yaml
    port: 8080
workload: service
state:
  type: stateless
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: medium
`

// exampleOpenAPI is payments-webhooks' interface.
const exampleOpenAPI = `openapi: 3.0.3
info: {title: payments-webhooks, version: 1.0.0}
paths:
  /webhooks:
    post:
      responses:
        "204": {description: accepted}
`

// seedGateway is the pacto.yaml of edge-gateway: the shared-gateway golden
// path registry lists, as its service owned by team bookings at 1.0.0.
func seedGateway(ctx context.Context, registry string) ([]byte, error) {
	var list bytes.Buffer
	err := pacto(ctx, &list, "block", "list", "--registry", registry, "--kind", "golden-path")
	gpRef := ""
	for _, line := range strings.Split(list.String(), "\n") {
		if f := strings.Fields(line); len(f) == 3 && f[1] == block.GatewayGoldenPath {
			gpRef = f[2]
		}
	}
	var gw []byte
	if err == nil {
		c := oci.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.WithInsecureRegistries(oci.EnvInsecureRegistries()...))
		var gp *contract.Bundle
		if gp, err = c.Pull(ctx, gpRef); err == nil { // no shared-gateway golden path names no ref, which pulls nothing
			gw, err = gp.Raw()
		}
	}
	for _, set := range []struct {
		path []string
		v    any
	}{{[]string{"service", "name"}, ExampleGateway}, {[]string{"service", "version"}, "1.0.0"}, {[]string{"service", "owner", "team"}, "bookings"},
		{[]string{"service", "summary"}, "The shared gateway the routes of every team attach to"}, {[]string{"service", "template"}, nil}} {
		if err == nil {
			gw, err = producer.SetYAML(gw, set.path, set.v)
		}
	}
	return gw, err
}

// pushServices publishes, under registry with pacto push signed by the
// installation key (which writes each one's organization index entry),
// payments-webhooks and edge-gateway, the shared-gateway golden path's
// service owned by team bookings, at 1.0.0: the services the help's worked
// example plans against. Their folders are written under dir.
func pushServices(ctx context.Context, registry, installKey, dir string) error {
	gw, err := seedGateway(ctx, registry)
	var offerings bytes.Buffer
	if err == nil {
		err = pacto(ctx, &offerings, "block", "list", "--registry", registry, "--kind", "offering")
	}
	pg := ""
	for _, line := range strings.Split(offerings.String(), "\n") {
		if f := strings.Fields(line); len(f) == 3 && f[1] == "postgresql" {
			pg = f[2]
		}
	}
	orders := strings.NewReplacer("payments-webhooks", ExampleDatabaseService, "Receives the payment provider's webhooks", "Takes the shop's orders",
		"workload: service", "configurations:\n  - name: db\n    ref: oci://"+pg+"\n    required: true\n    values: {class: small, version: \"17\"}\nworkload: service").Replace(exampleServiceYAML)
	for name, files := range map[string]map[string][]byte{
		ExampleService:         {"pacto.yaml": []byte(exampleServiceYAML), "interfaces/openapi.yaml": []byte(exampleOpenAPI)},
		ExampleGateway:         {"pacto.yaml": gw},
		ExampleDatabaseService: {"pacto.yaml": []byte(orders), "interfaces/openapi.yaml": []byte(exampleOpenAPI)},
	} {
		at := filepath.Join(dir, "services", name)
		for rel, data := range files {
			err = errors.Join(err, os.MkdirAll(filepath.Dir(filepath.Join(at, rel)), 0o700), os.WriteFile(filepath.Join(at, rel), data, 0o600))
		}
		var out bytes.Buffer
		if err == nil {
			err = pacto(ctx, &out, "push", "oci://"+registry+"/"+name, "-p", at, "--sign-key", installKey, "--force")
		}
		if err != nil {
			return fmt.Errorf("publishing %s: %w\n%s", name, err, out.String())
		}
	}
	return nil
}

// Platform documents the seed declares beside the catalog, so every kind a
// help example plans has a block to plan against (unified audit V22): the
// platform map with its ladder, the approval gate on its production step,
// the Stage that promotes payments-webhooks to production and the
// placement of staging.
const (
	SeedLadder    = "default"
	SeedGate      = "approval"
	SeedStage     = "payments-webhooks-production"
	SeedPlacement = "staging"
)

// seedDocs are the seeded documents by kind and name.
var seedDocs = []struct {
	kind         block.Kind
	name, values string
}{
	{block.KindPolicy, SeedGate, "type: approval\napprovers: [\"team:platform\"]\n"},
	{block.KindLadder, SeedLadder, `environments:
  - name: staging
    offerings: [postgresql, cache, bucket, queue, http-route, certificate, backup, gateway]
  - name: production
    upstreams: [staging]
    offerings: [postgresql, cache, bucket, queue, http-route, certificate, backup, gateway]
ladders:
  - name: default
    path: [staging, production]
    gates:
      staging>production: [approval]
assignments:
  - ladder: default
    default: true
`},
	{block.KindStage, SeedStage, `namespace: payments
spec:
  service: {name: payments-webhooks}
  environment: production
  applyRef: {name: payments-webhooks}
  gates:
    vulnerabilities: {minSeverity: high}
`},
	{block.KindPlacement, SeedPlacement, "environment: staging\n"},
}

// seedPlatform declares the seed's platform documents under registry,
// signed by the installation key.
func seedPlatform(ctx context.Context, registry, installKey string) error {
	kp, err := signing.LoadKey(installKey)
	if err != nil {
		return err
	}
	c := oci.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.WithInsecureRegistries(oci.EnvInsecureRegistries()...))
	svc := app.NewService(oci.NewCachedStore(c), &plugin.SubprocessRunner{})
	for _, d := range seedDocs {
		if err := svc.SeedDeclaration(ctx, signing.Keyed(kp, ""), d.kind, registry, d.name, d.values); err != nil {
			return fmt.Errorf("declaring %s %s: %w", d.kind, d.name, err)
		}
	}
	return seedProducer(ctx, svc, registry, signing.Keyed(kp, ""))
}

// SeedProducer is the producer the seed publishes, so a level 5 task (a
// producer, its install detail and the accounts it runs as) has a block to
// read with no cluster (unified audit W25).
const SeedProducer = "provider-aws"

// seedProducer pushes a placeholder package under registry/packages and
// publishes the producer SeedProducer that pins it, installed on one
// member under one AWS role.
func seedProducer(ctx context.Context, svc *app.Service, registry string, signer signing.Signer) error {
	host, _, _ := strings.Cut(registry, "/")
	reg := publish.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), host)
	pkg := registry + "/packages/" + SeedProducer
	img, _ := random.Image(64, 1) // crypto/rand never fails
	digest, err := reg.Write(ctx, pkg, img)
	if err == nil {
		err = reg.Tag(ctx, pkg, digest, "v1.14.0")
	}
	if err != nil {
		return fmt.Errorf("pushing the package of %s: %w", SeedProducer, err)
	}
	provider := producer.Doc{Kind: "Producer", Name: SeedProducer, Version: "1.14.0", Spec: producer.Spec{Type: producer.TypeProvider, Package: pkg + ":v1.14.0@" + digest,
		Install:  []producer.Install{{Member: "eu-prod"}},
		Identity: []producer.Identity{{Member: "eu-prod", Cloud: "aws", Source: "IRSA", Principal: "arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod"}}}}
	// The package the imported aws-rds adapter installs is a configuration
	// that depends on provider-aws: its producer pins it, so an offering
	// that binds the adapter judges allowedAccounts against provider-aws's
	// account (unified audit R16-13).
	cfg := registry + "/crossplane/" + SeedAdapterPackage + ":1.1.0"
	head, err := reg.Head(ctx, cfg)
	if err != nil || head == nil {
		return fmt.Errorf("reading the package %s the aws-rds adapter installs: %v", cfg, err)
	}
	configuration := producer.Doc{Kind: "Producer", Name: SeedAdapterPackage, Version: "1.1.0", Spec: producer.Spec{Type: producer.TypeConfiguration, Package: cfg + "@" + head.Digest,
		Dependencies: []producer.Package{{Type: producer.TypeProvider, Package: provider.Spec.Package}}, Install: []producer.Install{{Member: "eu-prod"}}}}
	for _, d := range []producer.Doc{provider, configuration} {
		if _, err := svc.SeedProducer(ctx, signer, registry, d); err != nil {
			return fmt.Errorf("publishing the producer %s: %w", d.Name, err)
		}
	}
	return nil
}

// SeedAdapterPackage is the package the imported aws-rds adapter of the
// postgresql interface installs, whose producer the seed publishes.
const SeedAdapterPackage = "postgresql-aws-rds"

// writeBlocksTrust writes the blocks trust file pacto block commands read
// with --trust-file: the catalog's vendor (which attests its adapters'
// conformance) and the installation as publishers of every kind.
func writeBlocksTrust(path, vendorPub, installPub string) error {
	var b strings.Builder
	b.WriteString("publishers:\n")
	for _, k := range []struct {
		pub     string
		attests bool
	}{{vendorPub, true}, {installPub, false}} {
		raw, err := os.ReadFile(k.pub)
		if err != nil {
			return err
		}
		b.WriteString("  - kinds: [service, offering, golden-path, interface, adapter, producer]\n")
		if k.attests {
			b.WriteString("    attests: [adapter]\n")
		}
		b.WriteString("    key: |\n")
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			b.WriteString("      " + line + "\n")
		}
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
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
