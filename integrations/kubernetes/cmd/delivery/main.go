/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Command delivery is the opt-in Pacto delivery image (pacto-delivery), with
// two subcommands deployed as two Deployments and a third run as a helm
// uninstall hook. `promoter` is the
// leader-elected controller that decides which version each Stage runs; it
// holds no signing key and only reads the registry. `recorder` writes the
// signed record of every concluded operation; it is the only holder of the
// signing key and the registry push credentials. `uninstall` releases the
// record finalizers the recorder did not get to and names those operations.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/dynamic"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	toolscache "k8s.io/client-go/tools/cache"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/credentials"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/delivery"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/managerx"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/runstats"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/storagemigrate"
	"github.com/trianalab/pacto/v5/pkg/contract"
	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
	"github.com/trianalab/pacto/v5/pkg/flagx"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/kubecluster"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
)

var version = "dev"

func main() {
	run := map[string]func([]string) error{"promoter": runPromoter, "recorder": runRecorder, "uninstall": runUninstall}
	if len(os.Args) < 2 || run[os.Args[1]] == nil {
		fmt.Fprintln(os.Stderr, "usage: delivery promoter|recorder|uninstall [flags]  (pacto-delivery "+version+")")
		os.Exit(2)
	}
	if err := run[os.Args[1]](os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, os.Args[1]+":", err)
		os.Exit(1)
	}
}

func runPromoter(args []string) error {
	fs := flag.NewFlagSet("promoter", flag.ExitOnError)
	var metrics managerx.Metrics
	metrics.Bind(fs)
	probeAddr := fs.String("health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	leaderElect := fs.Bool("leader-elect", true, "Elect one active promoter.")
	controllerUser := fs.String("controller-user", "",
		"The promoter's own apiserver username. Empty derives it from POD_NAMESPACE and SERVICE_ACCOUNT.")
	identities := fs.String("identities", "",
		"The identity policy (agent, break-glass and human groups, the team group prefix and whether an owner team "+
			"is required) as JSON, mounted from the ConfigMap the chart publishes for clients. Empty keeps the defaults.")
	workers := fs.Int("workers", 4,
		"How many operations and Stages the promoter reconciles at once, "+
			"so one slow health provider does not hold up the rest.")
	poll := fs.Duration("poll", 3*time.Second, "How often an operation waiting on Flux, Pacto or a person is looked at.")
	resync := fs.Duration("resync", delivery.DefaultResync,
		"How often a Stage is looked at when nothing it watches (its operations, upstream Stage and the Flux or "+
			"Argo CD objects the promoter watches) changed.")
	argocd := fs.Bool("argocd", false, "Stages may apply through Argo CD Applications: watch and cache them.")
	flux := fs.Bool("flux", true, "Stages may apply through Flux OCIRepositories and Kustomizations: watch them.")
	fluxHelm := fs.Bool("flux-helm", false, "Stages may apply through Flux HelmReleases: watch them.")
	qps := fs.Float64("kube-api-qps", 50, "The apiserver requests per second the promoter's client may make.")
	burst := fs.Int("kube-api-burst", 100, "The apiserver requests the promoter's client may burst above kube-api-qps.")
	authFreshness := fs.Duration("auth-freshness", 0,
		"How old a person's login may be when their approval is given; an older one is ignored. Zero: no login is too old.")
	records := fs.Bool("records", false,
		"The recorder runs: leave the record finalizer of every operation that got a seq to it.")
	recordedTTL := fs.Duration("recorded-ttl", 0,
		"Delete a recorded operation this long after it concluded (its record keeps what happened); 0 keeps them all. "+
			"The operation a Stage runs is never deleted.")
	gateProviders := fs.String("gate-providers", "",
		`The health gate providers Stages may name, as JSON: `+
			`[{"name":"mira","type":"mira","url":"https://mira:4318"}]. Types: mira, http, eval and the error budget `+
			`sources prometheus, grafana and openslo (a mira provider with an objective reads one too). `+
			`Plain http only on loopback or with "allowPlainHTTP": true. `+
			`A loopback, private or link-local address only with "allowPrivate": true.`)
	upstreamTrust := fs.String("upstream-trust-config", "",
		"A trust config (YAML) of the recorder keys of other clusters, per stream glob. "+
			"Stages with candidates.upstreamRecords promote only on records these keys signed.")
	pubRegistry := fs.String("publishers-registry", "",
		"The registry (host/org) the installation's services publish to. Stages with candidates.registry accept a "+
			"version only when its Sigstore signature comes from the publisher rule derived from it: on ghcr.io and "+
			"registry.gitlab.com the organization's CI on the default branch. "+
			"Empty: no rule, so only the signed delivery policy or a person's confirmation (a pin) accepts a signer.")
	pubBranch := fs.String("publishers-default-branch", "main",
		"The default branch whose CI the derived publisher rule accepts.")
	pubRoot := fs.String("publishers-trusted-root", "",
		"A Sigstore trusted root (trusted_root.json) publisher signatures must chain to. Empty fetches public-good "+
			"Sigstore's root through TUF, caching nothing on disk.")
	pubPolicy := fs.String("publishers-policy", "",
		"The signed delivery policy (repository:tag) whose publisher rules replace the derived rule once verified. "+
			"One that never verified gives no rule: only pinned signers are accepted. Empty: none.")
	pubPolicySigners := fs.String("publishers-policy-signers", "",
		"A trust config (YAML) whose role: policy keys sign the delivery policy. Required with --publishers-policy.")
	ownerPolicy := fs.String("owner-policy", "",
		"The installation's owner policy (JSON, the chart's declare block), as the operator mounts and publishes "+
			"it: who may accept a vulnerability exception for a service. Empty or unreadable: only the declared "+
			"owner accepts.")
	recordsRepo := fs.String("records-repository", "",
		"The recorder's streams repository (host/path), where it writes the identity pins of confirmed signers. "+
			"Empty reads no pins.")
	pinSignerConfig := fs.String("pin-signer-config", "",
		"A trust config (YAML) naming this cluster's recorder key or keyless identity for streams pins/*/*: "+
			"the pins the recorder writes verify under it. Empty: no new signer can be confirmed.")
	recordTrustConfig := fs.String("record-trust-config", "",
		"The recorder's trust config (YAML, delivery.recorder.trust): only its keys that list an explicit pins/ "+
			"stream also verify pins.")
	admissionPolicies := fs.String("admission-policies", "",
		"Comma-separated ValidatingAdmissionPolicies (each with a binding of the same name) the promoter trusts. "+
			"While one is missing, fails open or is not bound with Deny to every object, no operation is admitted, "+
			"no approval counts and every Stage is not Ready. Required: with none set, the promoter admits nothing.")
	registry := fs.String("registry", "", registryUsage)
	member := fs.Bool("member", false,
		"This cluster is a member of a hub: consumers in other clusters are read on the hub, so a promote that is "+
			"not plainly non-breaking asks a person here. Off: a promote also reads the members that joined this "+
			"cluster through --targets-repository.")
	statsRepository := fs.String("stats-repository", "",
		"A repository (host/path) the promoter publishes an unsigned run record of every concluded operation to, "+
			"best effort. Empty records none.")
	statsDockerConfig := fs.String("stats-docker-config", "",
		"A directory holding a config.json with push credentials for --stats-repository. "+
			"Empty uses the promoter's own registry credentials.")
	fingerprints := fs.String("fingerprints", "",
		"A file (YAML or JSON) of the workload managers and promoters this installation runs, "+
			"as the chart's fingerprints value. A workload a configured manager applies reads external: <product>, "+
			"and the promoter writes no pointer for it.")
	environments := fs.Bool("environments", false,
		"Publish the installation ladder and the rungs Pacto proposes from the cluster in the ConfigMap "+
			core.EnvironmentsConfigMap+" of the promoter's namespace.")
	ladder := fs.String("environment-ladder", "staging,production",
		"The installation ladder, comma-separated in promotion order: each rung takes what the one before verified.")
	targetsRepo := fs.String("targets-repository", "",
		"The members' target snapshot repository (<registry>/pacto-targets). A rung whose upstream rung runs on "+
			"another member follows that member's Stage stream once this cluster's own approvers vouch for it. "+
			"Empty follows none.")
	handoffCM := fs.String("handoff-configmap", "",
		"On a hub, the recorder's identity ConfigMap (namespace/name) the promoter writes the recorder keys of the "+
			"members it approved into, each scoped to its hand-off stream, for the provider adapter. Empty, on a "+
			"member or without --targets-repository: none.")
	ladderRepo := fs.String("ladder-repository", "",
		"The approvals repository (host/path) people push signed installation ladder confirmations to. "+
			"Empty reads none, so only the declared installation ladder holds.")
	createAppliers := fs.Bool("environment-create-appliers", false,
		"For a service no applier runs yet, create the suspended Flux objects of each placed environment and its "+
			"deployer identity (profile platform). Needs --environment-deployer-role.")
	deployerRole := fs.String("environment-deployer-role", "",
		"The ClusterRole each service's deployer account is bound to in its own namespace by a RoleBinding.")
	installerRole := fs.String("environment-installer-role", "",
		"The ClusterRole the composition's installer account is bound to, by a RoleBinding, in the namespace of "+
			"each environment Pacto provisions (profile platform). Empty binds none.")
	createNamespaces := fs.Bool("environment-create-namespaces", false,
		"Create the namespace a service is placed in when it does not exist: at once for a declared or observed "+
			"placement, once a person's installation ladder confirmation allows it for any other.")
	retireAfter := fs.Duration("environment-retire-after", delivery.DefaultRetireAfter,
		"How long a Stage Pacto created is kept after its environment leaves the installation ladder or the "+
			"contract, or a temporary environment expires, before Pacto retires it.")
	provisionEnvironments := fs.Bool("environment-provision", false,
		"Raise the provision operation of each environment an accepted revision or a rung declares on an offering "+
			"(profile platform): create, update and retire it once it expires or nothing declares it.")
	envOfferings := fs.String("environment-offerings", "",
		"A file (YAML) of the rungs of the installation ladder an accepted offering builds, by rung name: "+
			"{ref, compatibility, values}. Empty builds none.")
	sink := fs.String("cdevents-sink", "", "A URL to POST a CDEvent to when a Stage Pacto created from the "+
		"installation ladder is created or deleted (environment.created, environment.deleted), best effort.")
	linked := fs.String("linked-configmap", "",
		"The operator's detection ConfigMap (namespace/name): the pacto.contract and pacto.runtime gates read the "+
			"workloads its linker linked by image digest with no Pacto. Empty reads none.")
	var evidenceURLs, remoteEvidenceURLs []string
	flagx.List(fs, &evidenceURLs, "evidence-url", "An Evidence Server of this cluster whose provisioning reports, as "+
		"its targets projection states them, a provision plan reads (pacto.impact, and the values a part's fills "+
		"take); repeat it for several. Empty reads none, so pacto.impact is unknown and a person decides.")
	flagx.List(fs, &remoteEvidenceURLs, "remote-evidence-url", "An Evidence Server of another cluster (such as the "+
		"hub's) whose signed provisioning reports a provision plan reads, each verified here under --evidence-trust: "+
		"one that does not verify is ignored, whatever the server says. Repeat it for several.")
	evidenceTrust := fs.String("evidence-trust", "", "The evidence trust --remote-evidence-url reports are verified "+
		"under: a structured trust config (.yaml), a directory of *.pub keys or one key, as `pacto evidence "+
		"serve --trust` reads it. Read at every plan, so a rotated key is read without a restart.")
	silence := fleet.AdapterSilenceFlag(fleet.DefaultAdapterSilence)
	fs.Var(&silence, "adapter-silence", "How long a provisioning adapter may go without any report before a "+
		"provision plan reads every report it signed as Unknown, as a positive `duration`.")
	zopts := zap.Options{}
	zopts.BindFlags(fs)
	var allowed *validation.AllowedLists
	delivery.BindAllowed(fs, &allowed)
	_ = fs.Parse(args)
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&zopts)))
	linkedCM, rungs, err := preflight(*linked, *createAppliers, *deployerRole, *envOfferings,
		len(remoteEvidenceURLs) > 0, *evidenceTrust)
	if err != nil {
		return err
	}

	watches := &delivery.WatchHealth{Now: time.Now}
	mgr, err := managerx.New(managerSettings(metrics, *probeAddr, *leaderElect, "pacto-delivery-promoter",
		float32(*qps), *burst, watches.Handler()))
	if err != nil {
		return err
	}
	user, policy, err := promoterPolicy(*controllerUser, *identities)
	if err != nil {
		return err
	}

	ident, err := kubeIdentity(mgr)
	if err != nil {
		return err
	}
	clusterID := ident.ID
	scope, keychain := writerScope(*registry, *statsRepository)
	insecure := oci.EnvInsecureRegistries()
	configured, budgets, err := configuredGates(*gateProviders)
	if err != nil {
		return err
	}
	managers, promoterCRDs, err := loadManagers(*fingerprints)
	if err != nil {
		return err
	}
	cluster := delivery.Cluster{Client: mgr.GetClient(), Cache: mgr.GetCache(), CacheApplications: *argocd,
		NoFlux: !*flux, FluxHelm: *fluxHelm, Managers: managers, PromoterCRDs: promoterCRDs, Linked: linkedCM,
		Allowed: allowed, Budgets: budgets,
		Registry: func(hosts ...string) core.Registry {
			return oci.NewClient(keychain, oci.WithInsecureRegistries(slices.Concat(insecure, hosts)...))
		}}
	if cluster.Infra, cluster.Discovery, err = infra(mgr); err != nil {
		return err
	}
	cluster.Place = delivery.OwnPlace(clusterID, *member, mgr.GetClient(), hostedFiles(keychain, insecure))
	pinSigner, recordRule, err := peerTrust(*pinSignerConfig, *recordTrustConfig)
	if err != nil {
		return err
	}
	cluster.Members = delivery.PeerMembers(peerOptions(*targetsRepo, clusterID, *member, policy, mgr.GetClient(),
		keychain, insecure, pinSigner, recordRule))
	peers, err := followUpstream(&cluster, mgr, *targetsRepo, *upstreamTrust, clusterID, policy, keychain, insecure)
	if err != nil {
		return err
	}
	cluster.PeerStages = delivery.PeerStages(peerOptions(*targetsRepo, clusterID, *member, policy, mgr.GetClient(),
		keychain, insecure, pinSigner, recordRule), peers)
	pubs, rootJSON, err := publishers(*pubRegistry, *pubBranch, *pubRoot, keychain, insecure, *resync)
	if err != nil {
		return err
	}
	if err := addMemberHandoff(mgr, *handoffCM, *member, peerOptions(*targetsRepo, clusterID, *member, policy,
		mgr.GetClient(), keychain, insecure, pinSigner, recordRule), pubs.VerifiedPlacement); err != nil {
		return err
	}
	cluster.Place = delivery.WithIngestRules(cluster.Place, pubs.VerifiedPlacement)
	provisionSources(&cluster, pubs, evidenceReader(evidenceURLs, remoteEvidenceURLs, *evidenceTrust,
		oci.NewClient(keychain, oci.WithInsecureRegistries(insecure...))))
	pubs.OwnerPolicy, pubs.Identities = readOwnerPolicy(*ownerPolicy), policy
	if why := unscopedPublishers(*pubRegistry != "" || *pubPolicy != "", pubs.OwnerPolicy); why != "" {
		ctrl.Log.Info("WARNING: " + why)
	}
	pubs.IdentitiesFile, pubs.OwnerPolicyFile = *identities, *ownerPolicy
	cluster.AdapterSilence = time.Duration(silence)
	cluster.Vulnerabilities = pubs.Vulnerabilities(readOnlyOptions(keychain, insecure), policy.Signers)
	recordOpts := ocireferrer.Options{Keychain: keychain, Insecure: insecure, Scope: scope}
	// Interface references resolve through the platform map envs, set
	// below, verifies, and the offerings published under --registry.
	var envs *delivery.EnvironmentReconciler
	offerings := oci.NewClient(keychain, oci.WithInsecureRegistries(insecure...))
	cluster.Interfaces = func(ctx context.Context) core.InterfaceReader { return envs.Interfaces(ctx, offerings) }
	if err := trustSources(pubs, policy, recordOpts, *records, *pubPolicy, *pubPolicySigners,
		*recordsRepo, *pinSignerConfig, *recordTrustConfig); err != nil {
		return err
	}
	gates := delivery.NewGates(cluster, configured)
	stats, err := addStats(mgr, *statsRepository, *statsDockerConfig, keychain, insecure, scope, clusterID)
	if err != nil {
		return err
	}
	envs = &delivery.EnvironmentReconciler{Client: mgr.GetClient(), APIReader: mgr.GetAPIReader(),
		Namespace: os.Getenv("POD_NAMESPACE"), ClusterID: clusterID, Marks: pubs.Marks, ClusterName: ident.Name, NameSource: ident.NameSource,
		Ladder: flagx.SplitList(*ladder), Off: !*environments, Now: time.Now,
		Resync: *resync, Policy: policy, LadderRepository: *ladderRepo,
		RecordOptions: recordOpts, Registry: *registry, Cluster: cluster,
		Accepted: pubs.NewestAccepted, AdoptCandidate: pubs.AcceptedVersion, Placement: pubs.VerifiedPlacement, Peers: peers,
		CreateAppliers: *createAppliers, DeployerRole: *deployerRole, InstallerRole: *installerRole,
		CreateNamespaces: *createNamespaces, TrustedRoot: rootJSON, EnvironmentOfferings: rungs,
		ProvisionEnvironments: *provisionEnvironments, RetireAfter: *retireAfter, CDEvents: cdevents(*sink, clusterID),
		//nolint:staticcheck // TODO: migrate to mgr.GetEventRecorder(), as cmd/main.go
		Events: mgr.GetEventRecorderFor("pacto-delivery")}
	if err := firstErr(func() error { return readDeclarations(envs, *registry, recordOpts) },
		func() error { return envs.SetupWithManager(mgr) },
		func() error {
			return (&delivery.OperationReconciler{Client: mgr.GetClient(), APIReader: mgr.GetAPIReader(), Cluster: cluster,
				Policy: policy, Workers: *workers, Gates: gates, Now: time.Now, Poll: *poll, Records: *records,
				RecordOptions: recordOpts,
				Freshness:     *authFreshness,
				RecordedTTL:   *recordedTTL,
				//nolint:staticcheck // TODO: migrate to mgr.GetEventRecorder(), as cmd/main.go
				Events:            mgr.GetEventRecorderFor("pacto-delivery"),
				Stats:             stats,
				Environments:      envs,
				AdmissionPolicies: flagx.SplitList(*admissionPolicies)}).SetupWithManager(mgr)
		},
		func() error {
			return (&delivery.StageReconciler{Client: mgr.GetClient(), APIReader: mgr.GetAPIReader(), Cluster: cluster,
				Policy: policy, Workers: *workers, ClusterID: clusterID, Gates: gates, Now: time.Now,
				Resync: *resync, AdmissionPolicies: flagx.SplitList(*admissionPolicies), Freshness: *authFreshness,
				Publishers: pubs, Environments: envs, WatchHealth: watches,
				//nolint:staticcheck // TODO: migrate to mgr.GetEventRecorder(), as cmd/main.go
				Events: mgr.GetEventRecorderFor("pacto-delivery")}).SetupWithManager(mgr)
		}); err != nil {
		return err
	}
	return startPromoter(mgr, user)
}

// preflight checks the promoter's flags that need no cluster: the linked
// ConfigMap reference, appliers with a deployer role and the environment
// offerings file, and a remote Evidence Server with the trust it is verified
// under.
func preflight(linked string, createAppliers bool, deployerRole, envOfferings string, remoteEvidence bool,
	evidenceTrust string) (types.NamespacedName, map[string]contract.EnvironmentOffering, error) {
	if remoteEvidence && evidenceTrust == "" {
		return types.NamespacedName{}, nil,
			errors.New("--remote-evidence-url needs --evidence-trust: another cluster's reports are verified here")
	}
	linkedCM, err := namespacedName(linked)
	if err != nil {
		return types.NamespacedName{}, nil, err
	}
	if err := checkAppliers(createAppliers, deployerRole); err != nil {
		return types.NamespacedName{}, nil, err
	}
	rungs, err := environmentOfferings(envOfferings)
	return linkedCM, rungs, err
}

// peerTrust reads this cluster's pin signer and the record trust's
// requirePostQuantum rule.
func peerTrust(pinSignerConfig, recordTrustConfig string) ([]byte, []string, error) {
	pinSigner, err := readOptional(pinSignerConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("--pin-signer-config: %w", err)
	}
	recordRule, err := trustRule(recordTrustConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("--record-trust-config: %w", err)
	}
	return pinSigner, recordRule, nil
}

// firstErr runs steps in order and stops at the first error.
func firstErr(steps ...func() error) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// addJoinProvisioner runs j, reading the provisioning reports of the
// Evidence Server at evidenceURL, when both it and j's targets repository
// are set: the recorder then joins the clusters environment offerings
// produce.
func addJoinProvisioner(mgr ctrl.Manager, j *delivery.JoinProvisioner, evidenceURL string) error {
	if j.Repository == "" || evidenceURL == "" {
		return nil
	}
	j.Provisioned = evidenceingest.ProvisionedReader(&http.Client{Timeout: 10 * time.Second}, evidenceURL)
	j.Now, j.Log = time.Now, ctrl.Log.WithName("join-provisioner")
	return mgr.Add(j)
}

// platformMap reads the newest platform map declaration in <registry>/pacto-ladder; nil without a registry.
func platformMap(registry string, o ocireferrer.Options) (func(context.Context) ([]byte, string, error), error) {
	if registry == "" {
		return nil, nil
	}
	repo, err := ocireferrer.Open(oci.InstallationRepository(registry, oci.LadderRepository), o)
	if err != nil {
		return nil, fmt.Errorf("the platform map repository: %w", err)
	}
	return settings.NewestOf(repo, core.LadderTagPrefix), nil
}

// readDeclarations sets envs to read the platform map, the gate blocks,
// the placements and the Stage blocks a person published under registry.
func readDeclarations(envs *delivery.EnvironmentReconciler, registry string, o ocireferrer.Options) (err error) {
	if envs.Platform, err = platformMap(registry, o); err != nil {
		return err
	}
	if envs.Gate, err = gateBlocks(registry, o); err != nil {
		return err
	}
	if envs.Placements, err = placements(registry, o); err != nil {
		return err
	}
	envs.Stages, err = newestEach(registry, oci.StagesRepository, o)
	return err
}

// placements reads the newest declaration of each placement in
// <registry>/pacto-placements, one <name>-<n> tag each; nil without a
// registry.
func placements(registry string, o ocireferrer.Options) (func(context.Context) (map[string][]byte, error), error) {
	read, err := newestEach(registry, oci.PlacementsRepository, o)
	if read == nil || err != nil {
		return nil, err
	}
	return func(ctx context.Context) (map[string][]byte, error) {
		decls, err := read(ctx)
		out := map[string][]byte{}
		for name, d := range decls {
			out[name] = d.Bundle
		}
		return out, err
	}, nil
}

// newestEach reads the newest declaration of each name in the installation
// repository repo under registry, one <name>-<n> tag each, with its
// repo@digest; nil without a registry.
func newestEach(registry, repoName string, o ocireferrer.Options) (
	func(context.Context) (map[string]delivery.StageDeclaration, error), error) {
	if registry == "" {
		return nil, nil
	}
	ref := oci.InstallationRepository(registry, repoName)
	repo, err := ocireferrer.Open(ref, o)
	if err != nil {
		return nil, fmt.Errorf("the %s repository: %w", repoName, err)
	}
	return func(ctx context.Context) (map[string]delivery.StageDeclaration, error) {
		tags, err := ocireferrer.Tags(ctx, repo, "")
		switch {
		case ocireferrer.RepositoryNotFound(err):
			return nil, nil
		case err != nil:
			return nil, err
		}
		out := map[string]delivery.StageDeclaration{}
		for _, t := range tags {
			name := t[:max(strings.LastIndex(t, "-"), 0)]
			if _, seen := out[name]; seen || name == "" {
				continue
			}
			tag, _ := core.NewestTag(tags, name+"-")
			if tag == "" {
				continue
			}
			b, dgst, err := settings.FetchDeclaration(ctx, repo, tag)
			if err != nil {
				return nil, err
			}
			out[name] = delivery.StageDeclaration{Bundle: b, Ref: ref + "@" + dgst}
		}
		return out, nil
	}, nil
}

// gateBlocks reads the newest declaration of a gate block in
// <registry>/pacto-gates, cited repo@digest; nil without a registry.
func gateBlocks(registry string, o ocireferrer.Options) (func(context.Context, string) ([]byte, string, error), error) {
	if registry == "" {
		return nil, nil
	}
	name := oci.InstallationRepository(registry, oci.GatesRepository)
	repo, err := ocireferrer.Open(name, o)
	if err != nil {
		return nil, fmt.Errorf("the gates repository: %w", err)
	}
	return func(ctx context.Context, gate string) ([]byte, string, error) {
		bundle, dgst, err := settings.NewestOf(repo, gate+"-")(ctx)
		if dgst != "" {
			dgst = name + "@" + dgst
		}
		return bundle, dgst, err
	}, nil
}

// namespacedName parses namespace/name; empty is the zero name.
func namespacedName(s string) (types.NamespacedName, error) {
	ns, name, ok := strings.Cut(s, "/")
	if s != "" && (!ok || ns == "" || name == "") {
		return types.NamespacedName{}, fmt.Errorf("%q is not namespace/name", s)
	}
	return types.NamespacedName{Namespace: ns, Name: name}, nil
}

// provisionSources sets what a provision plan reads: the offerings'
// signatures judged by the registry watch, the adapters' conformance proofs
// under the trust the operator's detection advertises, and the provisioning
// reports provisioned reads (none when it is nil).
func provisionSources(c *delivery.Cluster, pubs *delivery.Publishers,
	provisioned func(context.Context) ([]fleet.RawProvisioning, string)) {
	c.Offerings = pubs.Offerings
	if c.Linked.Name != "" {
		c.AdapterProofs = delivery.DetectedAdapterProofs(c.Client, c.Linked, pubs)
	}
	c.Provisioned = provisioned
}

// evidenceReader reads the provisioning reports of this cluster's Evidence
// Servers at urls by their targets projection, and those of other clusters'
// at remote verified here under the trust at trust (read at every read) and
// the contract contracts resolves for each; nil for no url.
func evidenceReader(urls, remote []string, trust string,
	contracts *oci.Client) func(context.Context) ([]fleet.RawProvisioning, string) {
	c := &http.Client{Timeout: 10 * time.Second}
	own := evidenceingest.ProvisionedReader(c, urls...)
	others := evidenceingest.VerifiedProvisionedReader(c, func() (evidenceenvelope.TrustStore, error) {
		return evidenceingest.LoadTrustStore(trust)
	}, ociContracts{contracts}, remote...)
	switch {
	case others == nil:
		return own
	case own == nil:
		return others
	}
	return func(ctx context.Context) ([]fleet.RawProvisioning, string) {
		raws, why := own(ctx)
		more, whyMore := others(ctx)
		whys := slices.DeleteFunc([]string{why, whyMore}, func(s string) bool { return s == "" })
		return append(raws, more...), strings.Join(whys, "; ")
	}
}

// ociContracts resolves the contract an evidence report names from its
// registry.
type ociContracts struct{ c *oci.Client }

func (o ociContracts) Resolve(ctx context.Context, ref string) (contract.Contract, error) {
	b, err := o.c.Pull(ctx, contract.TrimOCIScheme(ref))
	if err != nil {
		return contract.Contract{}, err
	}
	return *b.Contract, nil
}

// environmentOfferings reads the rungs an offering builds from the file at
// path; none when path is empty.
func environmentOfferings(path string) (map[string]contract.EnvironmentOffering, error) {
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return core.ParseEnvironmentOfferings(raw)
}

// checkAppliers refuses --environment-create-appliers without
// --environment-deployer-role.
func checkAppliers(create bool, role string) error {
	if create && role == "" {
		return errors.New("--environment-create-appliers needs --environment-deployer-role")
	}
	return nil
}

// configuredGates are the health gate providers of the JSON in raw and
// the error budget sources among them.
func configuredGates(raw string) (map[string]core.Gate, *core.Budgets, error) {
	providers, err := core.ParseProviders(raw)
	if err == nil {
		err = core.ReadCredentials(providers, os.Getenv)
	}
	if err != nil {
		return nil, nil, err
	}
	hc := &http.Client{Timeout: 30 * time.Second}
	gates, err := core.NewGates(providers, hc, signing.OpenKey)
	if err != nil {
		return nil, nil, err
	}
	budgets, err := core.NewBudgets(providers, hc)
	return gates, budgets, err
}

// infra reads the cluster's infrastructure objects and tells which APIs it
// serves. Discovery is cached for the life of the process; Infra
// invalidates it once on a kind it does not list, so a Crossplane kind
// served after start is read, and one still missing reads Unknown, never
// Pass. The served-API check (promoter CRDs, applier kinds) refreshes it on
// a miss at most every minute. It also adds the delivery storage migration,
// which reads the same uncached discovery.
func infra(mgr manager.Manager) (core.InfraFunc, *delivery.Discovery, error) {
	dc, err := discovery.NewDiscoveryClientForConfig(mgr.GetConfig())
	if err != nil {
		return nil, nil, err
	}
	if err := managerx.AddStorageMigration(mgr, dc, storagemigrate.DeliveryTargets()); err != nil {
		return nil, nil, err
	}
	cached := memory.NewMemCacheClient(dc)
	return kubecluster.Infra(cached), &delivery.Discovery{Client: cached, Refresh: time.Minute, Now: time.Now}, nil
}

// followUpstream sets c.Upstream to read other clusters' Stage streams under
// the trust config in trustFile and, with a targets repository, the recorder
// keys of the members this cluster's approvers vouch for; the Peers that
// vouch, nil without a targets repository.
func followUpstream(c *delivery.Cluster, mgr manager.Manager, targets, trustFile, clusterID string,
	policy core.ClassPolicy, keychain authn.Keychain, insecure []string) (*delivery.Peers, error) {
	var peers *delivery.Peers
	var memberKey func(string) *core.TrustedKey
	readOpts := readOnlyOptions(keychain, insecure)
	if targets != "" {
		peers = &delivery.Peers{Client: mgr.GetClient(), Targets: targets, Options: readOpts,
			ClusterID: clusterID, Policy: policy, Now: time.Now}
		memberKey = peers.Key
	}
	static, err := upstreamTrustConfig(trustFile)
	if err != nil {
		return nil, err
	}
	c.Upstream, err = delivery.UpstreamReader(static, memberKey, readOpts)
	return peers, err
}

// cdevents posts environment CDEvents to sink, nil when sink is empty.
func cdevents(sink, clusterID string) *delivery.Events {
	if sink == "" {
		return nil
	}
	return &delivery.Events{Sink: sink, Source: "/pacto-delivery/" + clusterID}
}

// startPromoter adds the promoter's health checks and runs the manager.
func startPromoter(mgr manager.Manager, user string) error {
	if err := mgr.Add(&delivery.Heartbeat{Reader: mgr.GetAPIReader(), Writer: mgr.GetClient(),
		Namespace: os.Getenv("POD_NAMESPACE"), Holder: os.Getenv("POD_NAME"),
		Every: 30 * time.Second, Duration: 90 * time.Second, Now: time.Now}); err != nil {
		return err
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		return err
	}
	ctrl.Log.Info("starting the Pacto delivery promoter", "version", version, "controllerUser", user)
	// What the promoter writes in Stage and Operation status, remote callers
	// of the dashboard and an HTTP MCP server read: a failed call's error is
	// logged, never written there, but a gate verdict keeps it in its cause
	// (sec-c p12 fixI).
	return mgr.Start(refusal.LogCauses(ctrl.SetupSignalHandler()))
}

// promoterPolicy resolves the promoter's own apiserver username (derived from
// POD_NAMESPACE and SERVICE_ACCOUNT when user is empty) and loads the identity
// policy for it.
func promoterPolicy(user, identities string) (string, core.ClassPolicy, error) {
	if user == "" {
		user = delivery.ServiceAccountUser(os.Getenv("POD_NAMESPACE"), os.Getenv("SERVICE_ACCOUNT"))
	}
	policy, err := delivery.LoadClassPolicy(identities, user)
	return user, policy, err
}

// addMemberHandoff keeps the approved members' hand-off keys in ref (the
// --handoff-configmap, namespace/name) on a hub that reads joins, under the
// record trust's requirePostQuantum rule o carries, with the verified
// placement policy placement reads; nothing on a member, without a targets
// repository or with no ref.
func addMemberHandoff(mgr manager.Manager, ref string, member bool, o delivery.PeerOptions,
	placement func(context.Context) (*core.PlacementPolicy, string)) error {
	ns, name, ok := strings.Cut(ref, "/")
	if !ok || member || o.Repository == "" {
		return nil
	}
	c, err := client.New(mgr.GetConfig(), client.Options{})
	if err != nil {
		return err
	}
	return mgr.Add(&delivery.MemberHandoff{Peers: o, Client: c, Namespace: ns, Name: name,
		RequirePostQuantum: o.RequirePostQuantum, Placement: placement})
}

// trustRule is the requirePostQuantum rule of the trust config in file,
// none when file is empty.
func trustRule(file string) ([]string, error) {
	t, err := upstreamTrustConfig(file)
	if t == nil || err != nil {
		return nil, err
	}
	return t.RequirePostQuantum, nil
}

// peerOptions read the members that joined this cluster from targets, the
// --targets-repository: none when it is empty. pinSigner, this cluster's
// recorder key, judges the automatic joins of the clusters it produced under
// rule, the record trust's requirePostQuantum.
func peerOptions(targets, clusterID string, member bool, policy core.ClassPolicy, c client.Client,
	keychain authn.Keychain, insecure []string, pinSigner []byte, rule []string) delivery.PeerOptions {
	return delivery.PeerOptions{Repository: targets, ClusterID: clusterID, Member: member, Policy: policy, Client: c,
		Registry: readOnlyOptions(keychain, insecure), PinSigner: pinSigner, RequirePostQuantum: rule, Now: time.Now}
}

// readOptional is the content of file, nil when file is empty.
func readOptional(file string) ([]byte, error) {
	if file == "" {
		return nil, nil
	}
	return os.ReadFile(file)
}

// registryUsage is the --registry help of both delivery subcommands.
const registryUsage = "The installation registry (host/path): this component pushes only under its installation " +
	"repositories and its own repositories, and reaches them with the cloud workload identity. Empty: only its own."

// writerScope is a delivery writer's push scope over registry and repos,
// and the keychain that reaches them with the cloud workload identity only
// under that scope (no pull Secret: that is the operator's alone).
func writerScope(registry string, repos ...string) (*oci.PushScope, authn.Keychain) {
	scope := oci.NewPushScope(registry, repos...)
	kc, _ := credentials.OperatorKeychain(nil, "", scope.Prefixes(), true) // no pull Secret: never fails
	return scope, kc
}

// addStats runs a run record emitter when repository is set and returns its
// Emit, or nil. A bad repository or docker config fails startup.
func addStats(mgr manager.Manager, repository, dockerConfig string, kc authn.Keychain, insecure []string,
	scope *oci.PushScope, clusterID string) (func(*dv1.Operation), error) {
	if repository == "" {
		return nil, nil
	}
	if err := runstats.CheckDockerConfig(dockerConfig); err != nil {
		return nil, err
	}
	e, err := runstats.New(repository, runstats.Keychain(dockerConfig, kc), insecure, scope, clusterID, version)
	if err != nil {
		return nil, err
	}
	if err := mgr.Add(manager.RunnableFunc(e.Run)); err != nil {
		return nil, err
	}
	ctrl.Log.Info("run records on", "repository", repository)
	return e.Emit, nil
}

func runRecorder(args []string) error {
	fs := flag.NewFlagSet("recorder", flag.ExitOnError)
	var metrics managerx.Metrics
	metrics.Bind(fs)
	probeAddr := fs.String("health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	leaderElect := fs.Bool("leader-elect", true, "Elect one active recorder.")
	poll := fs.Duration("poll", 30*time.Second, "How long a registry or signer failure backs off.")
	streams := fs.String("streams-repository", "",
		"The repository (host/path) that holds one anchor per stream. Required.")
	keyFile := fs.String("signing-key-file", "", "A PEM private key to sign with (ML-DSA, Ed25519, ECDSA P-256 or RSA).")
	kmsKey := fs.String("kms-key", "",
		"A KMS key URI to sign with (awskms://, gcpkms://, azurekms://, hashivault://).")
	keyless := fs.Bool("keyless", false, "Sign keyless with a Fulcio certificate for the pod's identity.")
	identity := fs.String("keyless-identity", "", "The certificate identity keyless signing produces.")
	issuer := fs.String("keyless-issuer", "", "The OIDC issuer keyless signing uses.")
	fulcio := fs.String("keyless-fulcio-url", "", "The Fulcio that issues the keyless certificate.")
	tsa := fs.String("keyless-timestamp-url", "",
		"The timestamp authority whose signed time a keyless certificate verifies at.")
	token := fs.String("keyless-token-file", "",
		"The OIDC token Fulcio checks: a projected service account token for the sigstore audience.")
	trustedRoot := fs.String("keyless-trusted-root", "",
		"The Sigstore trusted root (trusted_root.json) naming that Fulcio and timestamp authority.")
	trustFile := fs.String("trust-config", "",
		"A trust config (YAML) of other keys whose records the recorder accepts, per stream glob, "+
			"such as the old key during a rotation.")
	sink := fs.String("cdevents-sink", "", "A URL to POST a CDEvent to for every record written and when a Stage "+
		"is created or deleted (environment.created, environment.deleted), best effort.")
	approvals := fs.String("approvals-repository", "",
		"The repository (host/path) a person's client pushes signed approvals to, one anchor per stream. "+
			"Empty is <streams-repository>-approvals.")
	admissionPolicies := fs.String("admission-policies", "",
		"Comma-separated ValidatingAdmissionPolicy names (each bound by a binding of the same name) that must "+
			"guard Approvals before the recorder signs one on its creator's behalf; empty signs none.")
	registry := fs.String("registry", "", registryUsage)
	identities := fs.String("identities", "",
		"The identity policy as JSON, the one the promoter reads: its approver signers are the issuers whose keyless "+
			"approval records the recorder views. Empty views none.")
	signerCM := fs.String("signer-configmap", "",
		"namespace/name of the ConfigMap the recorder publishes its public identity and --trust-config in, "+
			"for a provider adapter to verify this cluster's provision intents. Empty publishes none.")
	targetsRepo := fs.String("targets-repository", "",
		"The <registry>/pacto-targets repository members publish to: with --evidence-url, the recorder joins the "+
			"cluster an environment offering produced as a member once the adapter reports it Ready, and removes it "+
			"once its environment is retired. Empty joins none.")
	evidenceURL := fs.String("evidence-url", "", "The Evidence Server whose provisioning reports bind a produced "+
		"cluster's key (with --targets-repository). Empty joins none.")
	zopts := zap.Options{}
	zopts.BindFlags(fs)
	_ = fs.Parse(args)
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&zopts)))
	if *streams == "" {
		return fmt.Errorf("--streams-repository is required")
	}

	ctx := context.Background()
	signer, own, err := delivery.NewSigner(ctx, delivery.SigningConfig{KeyFile: *keyFile, KMSKey: *kmsKey,
		Keyless: *keyless, Identity: *identity, Issuer: *issuer, FulcioURL: *fulcio, TimestampURL: *tsa,
		TokenFile: *token, TrustedRootFile: *trustedRoot})
	if err != nil {
		return err
	}
	trust, err := delivery.RecorderTrust(own, *trustFile)
	if err != nil {
		return err
	}
	verify, _ := signing.TrustVerifier(trust) // RecorderTrust checked it
	policy, err := delivery.LoadClassPolicy(*identities, "")
	if err != nil {
		return err
	}
	mgr, err := managerx.New(managerSettings(metrics, *probeAddr, *leaderElect, "pacto-delivery-recorder", 0, 0, nil))
	if err != nil {
		return err
	}
	clusterID, err := kubeClusterID(mgr)
	if err != nil {
		return err
	}
	intentVerify, err := delivery.ProvisionIntentVerifier(own, *trustFile, clusterID)
	if err != nil {
		return err
	}
	approvalsRepo := cmp.Or(*approvals, *streams+"-approvals")
	writes := []string{*streams, approvalsRepo}
	if *targetsRepo != "" {
		writes = append(writes, *targetsRepo)
	}
	scope, keychain := writerScope(*registry, writes...)
	store := &delivery.RecordStore{Streams: *streams, Approvals: approvalsRepo, Verify: verify,
		Options: ocireferrer.Options{Keychain: keychain, Insecure: oci.EnvInsecureRegistries(), Scope: scope}}
	// The registry reads the revision a provision renders, for the values
	// its intent carries.
	cluster := delivery.Cluster{Client: mgr.GetClient(), Registry: func(hosts ...string) core.Registry {
		return oci.NewClient(keychain, oci.WithInsecureRegistries(slices.Concat(oci.EnvInsecureRegistries(), hosts)...))
	}}
	// An intent reads back the offering the approved plan pinned; it
	// needs no platform map.
	offerings := oci.NewClient(keychain, oci.WithInsecureRegistries(oci.EnvInsecureRegistries()...))
	cluster.Interfaces = func(context.Context) core.InterfaceReader {
		return core.RegistryInterfaces(nil, "the recorder reads no platform map", *registry, offerings)
	}
	recorder := &delivery.Recorder{Client: mgr.GetClient(), APIReader: mgr.GetAPIReader(), Cluster: cluster, Store: store,
		Signer: signer, Trust: trust.Digest(), ClusterID: clusterID, Now: time.Now, Poll: *poll, GapGrace: time.Minute,
		AdmissionPolicies: flagx.SplitList(*admissionPolicies), Policy: policy, IntentVerify: intentVerify}
	if *sink != "" {
		recorder.Events = &delivery.Events{Sink: *sink, Source: "/pacto-delivery/" + clusterID}
	}
	if err := recorder.SetupWithManager(mgr); err != nil {
		return err
	}
	joins := &delivery.JoinProvisioner{Client: mgr.GetClient(), ClusterID: clusterID, Repository: *targetsRepo,
		Registry: store.Options, Signer: signer, Verify: verify, Policy: policy}
	if err := addJoinProvisioner(mgr, joins, *evidenceURL); err != nil {
		return err
	}
	// Ready while the streams repository can be written and listed in
	// either mode: native referrers, or write-once tags where the registry
	// serves no Referrers API.
	if err := mgr.AddReadyzCheck("records", func(req *http.Request) error {
		ctx, cancel := context.WithTimeout(req.Context(), 10*time.Second)
		defer cancel()
		_, err := store.Probe(ctx)
		return err
	}); err != nil {
		return err
	}
	publishSigner(ctx, *signerCM, own, *trustFile)
	ctrl.Log.Info("starting the Pacto delivery recorder", "version", version, "streams", *streams)
	return mgr.Start(ctrl.SetupSignalHandler())
}

// runUninstall is the helm uninstall hook: it releases the record finalizers
// the recorder did not get to within --wait, logs the operations it could not
// record and, with --delete-namespaces, deletes the namespaces Pacto created.
func runUninstall(args []string) error {
	fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
	wait := fs.Duration("wait", 2*time.Minute,
		"How long to wait for the recorder to record concluded operations before releasing their finalizers.")
	deleteNamespaces := fs.Bool("delete-namespaces", false,
		"Delete the namespaces Pacto created for services, as its private state records them, with every workload in them.")
	namespace := fs.String("delivery-namespace", "", "The namespace the promoter runs in, which holds its private state.")
	if err := fs.Parse(args); err != nil {
		return err
	}
	log := zap.New()
	c, err := client.New(ctrl.GetConfigOrDie(), client.Options{Scheme: newScheme()})
	if err != nil {
		return err
	}
	_, err = (&delivery.Uninstall{Client: c, Namespace: *namespace, Wait: *wait, Poll: 5 * time.Second,
		DeleteNamespaces: *deleteNamespaces, Log: log, Now: time.Now}).Run(ctrl.SetupSignalHandler())
	return err
}

// publishSigner publishes the recorder's public identity into ConfigMap ref
// (namespace/name), when set. A failure is logged and never stops the
// recorder: only the provider adapter needs it, and it stays off until it reads it.
func publishSigner(ctx context.Context, ref string, own core.TrustedKey, trustFile string) {
	ns, name, ok := strings.Cut(ref, "/")
	if !ok {
		return
	}
	c, err := client.New(ctrl.GetConfigOrDie(), client.Options{})
	if err == nil {
		err = delivery.PublishProvisionSigner(ctx, c, ns, name, own, trustFile)
	}
	if err != nil {
		ctrl.Log.Error(err, "publishing the recorder's identity for the provider adapter failed", "configmap", ref)
	}
}

// newScheme is the delivery binaries' scheme: client-go's kinds and delivery's.
func newScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(dv1.AddToScheme(scheme))
	return scheme
}

// managerSettings are a delivery binary's manager, serving metrics as the
// operator does (HTTP/2 off, authenticated under --metrics-secure), whose
// client makes qps requests a second, bursting to burst; zero keeps
// client-go's 20 and 30. Its client reads unstructured objects live
// (Cluster.Client). onWatchError, when set, sees every watch its cache drops
// with an error.
func managerSettings(metrics managerx.Metrics, probeAddr string, leaderElect bool, id string,
	qps float32, burst int, onWatchError toolscache.WatchErrorHandlerWithContext) managerx.Settings {
	return managerx.Settings{Scheme: newScheme(), Metrics: metrics, ProbeAddr: probeAddr, LeaderElect: leaderElect,
		LeaderElectionID: id, Cache: cache.Options{DefaultWatchErrorHandler: onWatchError}, QPS: qps, Burst: burst}
}

// kubeIdentity reads the cluster id and display name (kubecluster.Identify).
// The promoter may not list nodes, so the name is the uid's unless a node
// label is readable.
func kubeIdentity(mgr ctrl.Manager) (kubecluster.Identity, error) {
	dyn, err := dynamic.NewForConfig(mgr.GetConfig())
	if err != nil {
		return kubecluster.Identity{}, err
	}
	return kubecluster.Identify(context.Background(), dyn, "")
}

// kubeClusterID reads the cluster half of every stream id: the kube-system
// namespace uid.
func kubeClusterID(mgr ctrl.Manager) (string, error) {
	dyn, err := dynamic.NewForConfig(mgr.GetConfig())
	if err != nil {
		return "", err
	}
	return kubecluster.ID(context.Background(), dyn)
}

// loadManagers is the manager detector of the fingerprints file, with the
// promoters' label and annotation fingerprints, and the promoters' CRD
// fingerprints; none without a file.
func loadManagers(file string) (workloadmanager.Detector, []workloadmanager.Fingerprint, error) {
	if file == "" {
		return workloadmanager.Detector{}, nil, nil
	}
	f, err := os.Open(file)
	if err != nil {
		return workloadmanager.Detector{}, nil, err
	}
	defer func() { _ = f.Close() }()
	fp, err := workloadmanager.ParseFingerprints(f)
	detector, crds := fp.Split()
	return workloadmanager.Detector{Extra: detector}, crds, err
}

// publishers is the registry watch of the Stages with candidates.registry,
// judging against the rule derived from registry, or nil when registry is
// empty, and the content of the trusted root file, read once: the pointers
// Pacto creates verify against the same root. A trusted root file that
// cannot be read fails startup.
func publishers(registry, branch, trustedRoot string, keychain authn.Keychain, insecure []string,
	resync time.Duration) (*delivery.Publishers, []byte, error) {
	fetch := func() (root.TrustedMaterial, error) { return signing.PublicGoodRootReadOnly(tuf.DefaultMirror) }
	var raw []byte
	if trustedRoot != "" {
		var err error
		if raw, err = os.ReadFile(trustedRoot); err != nil {
			return nil, nil, err
		}
		tr, err := root.NewTrustedRootFromJSON(raw)
		if err != nil {
			return nil, nil, fmt.Errorf("--publishers-trusted-root: %w", err)
		}
		fetch = func() (root.TrustedMaterial, error) { return tr, nil }
	}
	// No registry derives no rule: the policy and pins still judge (TOFU).
	rule, why := core.PublisherConfig{Registry: registry, DefaultBranch: branch}.Rule()
	return &delivery.Publishers{Root: fetch, Rule: rule, HasRule: why == "", NoRule: why, Resync: resync, Now: time.Now, Marks: &fleet.AcceptedMarks{},
		Reg: func(hosts ...string) publish.Registry {
			return publish.NewClient(keychain, slices.Concat(insecure, hosts)...)
		}}, raw, nil
}

// readOwnerPolicy reads the mounted owner policy once at start, as the
// operator does: the ConfigMap is content-named, so a chart change rolls the
// pod. One that does not read is logged and none is used, the policy the
// operator then publishes to clients too.
func readOwnerPolicy(path string) *core.OwnerPolicy {
	if path == "" {
		return nil
	}
	p, why := core.ReadOwnerPolicy(path)
	if p == nil {
		ctrl.Log.Error(errors.New(why), "the owner policy is not read: only declared owners accept vulnerability exceptions")
	}
	return p
}

// unscopedPublishers is the warning the operator logs at start when
// publisher rules exist (rules) but the owner policy maps no team to its
// source repositories, "" otherwise: every CI publish of an offering is
// then refused, since a CI identity publishes only into the registry
// repositories of the team that owns its source repository.
func unscopedPublishers(rules bool, owners *core.OwnerPolicy) string {
	if !rules || owners != nil && len(owners.TeamSourceRepositories) > 0 {
		return ""
	}
	return "publisher rules are set but the owner policy maps no team to its source repositories (declare.teamSourceRepositories), " +
		"so no CI publish of an offering is accepted: map each team to its registry repositories (declare.teamRepositories) and its source repositories (declare.teamSourceRepositories)"
}

// trustSources sets what the registry watch reads beside the derived rule:
// the signed delivery policy and the pins the recorder writes, and why a new
// signer cannot be confirmed when it cannot. A policy with no policy key, or
// a trust config that cannot be read, fails startup.
func trustSources(p *delivery.Publishers, policy core.ClassPolicy, opts ocireferrer.Options, records bool,
	policyRef, policySigners, recordsRepo, pinSigner, recordTrust string) error {
	if policyRef != "" {
		raw, err := os.ReadFile(policySigners)
		if err != nil {
			return fmt.Errorf("--publishers-policy-signers: %w", err)
		}
		if p.PolicyVerify, err = core.PolicyVerifier(raw, signing.OpenKey); err != nil {
			return fmt.Errorf("--publishers-policy-signers: %w", err)
		}
		p.Policy = policyRef
	}
	var raws [2][]byte
	for i, f := range []string{pinSigner, recordTrust} {
		if f == "" {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		raws[i] = raw
	}
	verify, ok, err := delivery.PinVerifier(raws[0], raws[1])
	if err != nil {
		return err
	}
	if recordsRepo != "" && ok {
		p.Pins = delivery.PinReader(recordsRepo, opts, verify, policy)
	}
	switch {
	case !records:
		p.CannotPin = "confirming a new signer needs the recorder (delivery.recorder.enabled)"
	case recordsRepo == "" || pinSigner == "":
		p.CannotPin = "confirming a new signer needs delivery.recorder.signing.publicKey or keyless recorder signing, " +
			"so the promoter can verify the pins the recorder writes"
	}
	return nil
}

// readOnlyOptions are the options of the promoter's opens that only read:
// other clusters' records, join records and snapshots.
func readOnlyOptions(kc authn.Keychain, insecure []string) ocireferrer.Options {
	return ocireferrer.Options{Keychain: kc, Insecure: insecure}
}

// upstreamTrustConfig is the trust config (YAML) in file of other clusters'
// recorder keys, nil when file is empty.
func upstreamTrustConfig(file string) (*core.TrustConfig, error) {
	if file == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	trust, err := core.ParseTrust(raw)
	return &trust, err
}

// hostedFiles reads a producer artifact by digest for the producer
// inventory: content addressed, so the bytes are the ones the offering's
// signed producers file pins; any other artifact type is an error. It only
// reads, so it opens the registry with no push scope.
func hostedFiles(keychain authn.Keychain, insecure []string) delivery.HostedFiles {
	reg := publish.NewClient(keychain, insecure...)
	return func(ctx context.Context, repo, digest string) (map[string][]byte, error) {
		mt, files, err := reg.Files(ctx, repo, digest, producer.MaxBytes+producer.MaxHostedBytes)
		if err == nil && mt != producer.MediaType {
			err = fmt.Errorf("%s@%s is a %s artifact, no producer", repo, digest, mt)
		}
		return files, err
	}
}
