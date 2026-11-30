/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Command producer-installer installs the verified producers that name its
// cluster: the Crossplane packages, runtime configs and hosted compositions
// a signed producer declaration pins by digest. It ships in the
// pacto-delivery image and runs as its own Deployment under the
// ServiceAccount pacto-producer-installer. Every rule lives in
// internal/producerinstaller; this is flag parsing and wiring only.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	"k8s.io/client-go/dynamic"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/producerinstaller"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

var version = "dev"

// maxProducers bounds one listing of the producer repositories.
const maxProducers = 1000

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("producer-installer", flag.ContinueOnError)
	registry := fs.String("registry", "", "The installation registry (host/org) producers are published under, at platform/producers/<name>.")
	publishers := fs.String("publishers", "", "A YAML file listing the signers trusted for the kind producer ([{issuer, subject}]). Empty trusts none, so nothing installs.")
	trustedRoot := fs.String("trusted-root", "", "A Sigstore trusted root (trusted_root.json) producer signatures chain to. Empty uses public-good Sigstore.")
	accepted := fs.String("accepted-configmap", "", "The ConfigMap the operator writes this cluster's installation identity to.")
	namespace := fs.String("namespace", os.Getenv("POD_NAMESPACE"), "The namespace of the accepted ConfigMap.")
	interval := fs.Duration("interval", producerinstaller.DefaultInterval, "How often the installer reads the producers.")
	insecure := fs.String("insecure-registries", "", "Comma-separated registry hosts reached over plain HTTP.")
	zopts := zap.Options{}
	zopts.BindFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&zopts)))
	if *registry == "" || *accepted == "" || *namespace == "" {
		return errors.New("--registry, --accepted-configmap and --namespace are required")
	}
	rules, err := readPublishers(*publishers)
	if err != nil {
		return err
	}
	tm, err := trusted(*trustedRoot)
	if err != nil {
		return err
	}
	cfg, err := ctrl.GetConfig()
	if err != nil {
		return err
	}
	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return err
	}
	kube, err := client.New(cfg, client.Options{})
	if err != nil {
		return err
	}
	// The registry credentials are the mounted Docker config (DOCKER_CONFIG).
	hosts := slices.Concat(oci.EnvInsecureRegistries(), strings.FieldsFunc(*insecure, func(r rune) bool { return r == ',' }))
	reg := publish.NewClient(authn.DefaultKeychain, hosts...)
	prefix := producer.Repository(*registry, "")
	listing, err := ocireferrer.Open(prefix, ocireferrer.Options{Keychain: authn.DefaultKeychain, Insecure: hosts})
	if err != nil {
		return err
	}
	host, path, _ := strings.Cut(prefix, "/")
	log := ctrl.Log.WithName("producer-installer")
	log.Info("starting the Pacto producer installer", "version", version, "registry", *registry, "publishers", len(rules))
	r := &producerinstaller.Runner{Registry: reg,
		List: func(ctx context.Context) ([]string, error) {
			names, err := ocireferrer.Catalog(ctx, listing, path, maxProducers)
			for i := range names {
				names[i] = host + "/" + names[i]
			}
			return names, err
		},
		Signers: func(ctx context.Context, repo, digest string) ([]delivery.PublisherIdentity, error) {
			return publish.SignersOf(ctx, reg, tm, len(tm.RekorLogs()) > 0, repo, digest)
		},
		Publishers: rules, Client: kube, Namespace: *namespace, Accepted: *accepted, Dynamic: dyn, Interval: *interval, Log: log}
	return r.Start(ctrl.SetupSignalHandler())
}

// readPublishers reads the signers trusted for producer, none for no file.
func readPublishers(file string) ([]delivery.SignerRule, error) {
	if file == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var rules []delivery.SignerRule
	if err := yaml.UnmarshalStrict(raw, &rules); err != nil {
		return nil, fmt.Errorf("--publishers: %w", err)
	}
	return rules, nil
}

// trusted is the Sigstore root producer signatures chain to.
func trusted(file string) (root.TrustedMaterial, error) {
	if file == "" {
		return signing.PublicGoodRootReadOnly(tuf.DefaultMirror)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	tr, err := root.NewTrustedRootFromJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("--trusted-root: %w", err)
	}
	return tr, nil
}
