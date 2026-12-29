/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Command crossplane-adapter is Pacto's first-party provider adapter: it
// reads the signed provision intents of its cluster from the registry,
// renders them as Crossplane XRs or Claims and reports what it did, signed
// with its own key, to the Evidence Server. It ships in the pacto-delivery
// image and runs as its own Deployment. Every rule lives in
// internal/crossplaneadapter; this is flag parsing and wiring only.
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
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/crossplaneadapter"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settingsdecl"
	"github.com/trianalab/pacto/v5/pkg/block"
	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/flagx"
	"github.com/trianalab/pacto/v5/pkg/kubecluster"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("crossplane-adapter", flag.ContinueOnError)
	records := fs.String("records-repository", "",
		"The repository (host/path) the delivery recorder pushes provision intents to.")
	trust := fs.String("records-trust", "",
		"The directory holding "+crossplaneadapter.SignerFile+" (the recorder's published identity) and, optionally, "+
			crossplaneadapter.RecordTrustFile+" (extra record keys; only those scoped to this cluster's intent stream count).")
	evidenceURL := fs.String("evidence-url", "",
		"The Evidence Server the adapter posts its signed reports to. Empty: it posts nothing.")
	keySecret := fs.String("key-secret", "", "The Secret holding the adapter's signing key, created by the operator.")
	state := fs.String("state-configmap", "",
		"The ConfigMap holding the seq of the last intent applied, created by the operator.")
	namespace := fs.String("namespace", os.Getenv("POD_NAMESPACE"),
		"The namespace of the key Secret and the state ConfigMap.")
	interval := fs.Duration("interval", crossplaneadapter.DefaultInterval, "How often the adapter reads new intents.")
	insecure := fs.String("insecure-registries", "", "Comma-separated registry hosts reached over plain HTTP.")
	registry := fs.String("registry", "",
		"The installation's registry (host/path): a member's hand-off change pulls offerings and adapters only under it. "+
			"Empty refuses every hand-off change.")
	approvers := fs.String("approver-policy-configmap", "",
		"The ConfigMap (namespace/name) naming the approver signers a child Pacto installation's settings declaration "+
			"must verify under before it seeds the child's chart values. Empty: a published declaration is refused.")
	var budget block.Budget
	fs.Func("budget", "The installation's monthly ceiling as JSON ({monthly, currency, mode}): an agent's intent past it "+
		"writes nothing. Empty: no ceiling.", func(v string) error {
		t, err := block.ParseTrust([]byte("budget: " + v)) // the trust list's own reader validates and defaults it
		budget = t.Budget
		return err
	})
	zopts := zap.Options{}
	zopts.BindFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&zopts)))
	if *records == "" || *trust == "" || *keySecret == "" || *state == "" || *namespace == "" {
		return errors.New("--records-repository, --records-trust, --key-secret, --state-configmap " +
			"and --namespace are required")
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
	ctx := ctrl.SetupSignalHandler()
	cluster, err := kubecluster.ID(ctx, dyn)
	if err != nil {
		return err
	}
	verify, handoffs, err := crossplaneadapter.LoadVerifier(*trust, cluster)
	if err != nil {
		return err
	}
	placement, err := crossplaneadapter.LoadHandoffPlacement(*trust)
	if err != nil {
		return err
	}
	key, keyID, err := crossplaneadapter.LoadKey(ctx, kube, *namespace, *keySecret)
	if err != nil {
		return err
	}
	// The registry credentials are the mounted Docker config (DOCKER_CONFIG).
	extra := flagx.SplitList(*insecure)
	hosts := slices.Concat(oci.EnvInsecureRegistries(), extra)
	repo, err := ocireferrer.Open(*records, ocireferrer.Options{Keychain: authn.DefaultKeychain, Insecure: hosts})
	if err != nil {
		return err
	}
	reg := oci.NewClient(authn.DefaultKeychain, oci.WithInsecureRegistries(hosts...))
	log := ctrl.Log.WithName("crossplane-adapter")
	log.Info("starting the Pacto Crossplane adapter", "version", version, "cluster", cluster, "keyId", keyID,
		"evidence", *evidenceURL != "", "handoffs", len(handoffs))
	r := &crossplaneadapter.Runner{Repo: repo, Verify: verify, Handoffs: handoffs, Cluster: cluster, Placement: placement,
		Registry: *registry, Dynamic: dyn,
		// ponytail: the config the dynamic client already accepted never fails here.
		Discovery: discovery.NewDiscoveryClientForConfigOrDie(cfg),
		Client:    kube,
		Namespace: *namespace, State: *state, Pull: reg.Pull, EvidenceURL: *evidenceURL, Key: key, KeyID: keyID,
		Settings: seedSettings(kube, *approvers, hosts), SecretApprover: secretApprover(kube, *approvers, hosts),
		Budget: budget, Interval: *interval, Log: log}
	return r.Start(ctx)
}

// seedSettings reads a child Pacto installation's newest settings declaration
// from <registry>/pacto-settings, verified under the approver signers of the
// ConfigMap approvers names (namespace/name; empty verifies none).
func seedSettings(kube client.Reader, approvers string,
	insecure []string) func(context.Context, string) (map[string]any, string, string, error) {
	var policy func(context.Context) (core.ClassPolicy, error)
	if ns, name, ok := strings.Cut(approvers, "/"); ok {
		policy = settingsdecl.ClassPolicyFrom(kube, types.NamespacedName{Namespace: ns, Name: name})
	}
	opts := ocireferrer.Options{Keychain: authn.DefaultKeychain, Insecure: insecure}
	return settingsdecl.Seed(func(ctx context.Context, registry string) ([]byte, string, error) {
		repo, err := ocireferrer.Open(oci.InstallationRepository(registry, oci.SettingsRepository), opts)
		if err != nil {
			return nil, "", err
		}
		return settingsdecl.Newest(repo)(ctx)
	}, policy)
}

// secretApprover is who may grant the secret exceptions an offering or
// adapter bundle carries: a person the approver signers of the ConfigMap
// approvers names (namespace/name) let approve, whose keyless signature on
// the bundle verifies. With none named nobody does.
func secretApprover(kube client.Reader, approvers string,
	insecure []string) func(context.Context, string, string) string {
	var policy func(context.Context) (core.ClassPolicy, error)
	if ns, name, ok := strings.Cut(approvers, "/"); ok {
		policy = settingsdecl.ClassPolicyFrom(kube, types.NamespacedName{Namespace: ns, Name: name})
	}
	return settingsdecl.SecretApprover(publish.NewClient(authn.DefaultKeychain, insecure...), policy)
}
