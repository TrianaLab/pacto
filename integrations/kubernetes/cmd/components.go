/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	metav1ac "k8s.io/client-go/applyconfigurations/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/adapterworkload"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/controller"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/dashboard"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/detection"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/evidence"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/loader"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/selfobserve"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/starterimport"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/flagx"
	"github.com/trianalab/pacto/v5/pkg/kubecluster"
)

// wiring is what the operator's components share. addComponents builds its first block once; the table fills
// the rest in as it runs: the Evidence Server's gate, URL and the provider adapter, then the detector, the
// installation and the offerings, then the Evidence Server configuration.
type wiring struct {
	mgr       ctrl.Manager
	o         *options
	namespace string
	ident     kubecluster.Identity
	// kc is the target snapshot publisher's keychain, loaderKC the contract loader's; rec judges linked workloads.
	kc, loaderKC       authn.Keychain
	rec                *controller.PactoReconciler
	ownerRef           *metav1ac.OwnerReferenceApplyConfiguration
	recorder, guard    string // the parsed --idp-recorder and --idp-namespace-guard
	insecureRegistries string

	gate        *evidence.Gate
	adapter     *adapterworkload.Adapter
	evidenceURL func() string
	detector    *detection.Detector
	inst        *detect.Installation
	offerings   func() *detect.OfferingsAd
	evidenceCfg evidence.Config
}

// operatorComponent is one row of the wiring table: the flags it binds (nil when its flags live in bindFlags)
// and how it is added to the manager.
type operatorComponent struct {
	name string
	bind func(*flag.FlagSet, *options)
	add  func(*wiring) error
}

// components is the operator's wiring table, in the order the components are added: each row reads what the
// rows above it left in the wiring. A disabled component is still added: its first sync is its cleanup.
var components = []operatorComponent{
	{"platform installs", func(fs *flag.FlagSet, o *options) { bindIdpInstallFlags(fs, &o.idpInstalls) },
		func(w *wiring) error { addIdpInstalls(w.mgr, w.o, w.namespace); return nil }},
	{"flux gate", nil, func(w *wiring) error { return addFluxGate(w.mgr, w.o) }},
	// While the Evidence Server runs, the dashboard and the target snapshot read its internal Service, so the
	// dashboard consumes the evidence Operational Graph contribution read-only over HTTP.
	{"evidence gate and provider adapter", func(fs *flag.FlagSet, o *options) { bindAdapterFlags(fs, &o.adapter) },
		func(w *wiring) (err error) {
			w.gate, w.adapter, w.evidenceURL, err = evidenceComponents(w.mgr, w.o, w.namespace, w.ident, w.kc)
			// The controller observes a configuration no binding gives the workload through the provisioning
			// reports the same Evidence Server serves.
			w.rec.EvidenceURL = w.evidenceURL
			return err
		}},
	// The member issuers a stack's ingest validates collector tokens against, read from the provisioning reports
	// the Evidence Server serves.
	{"idp members", nil, func(w *wiring) error {
		addIdpMembers(w.mgr, w.o, w.namespace, w.ident.ID, w.evidenceURL)
		return nil
	}},
	// Detection is built before the publishers, so the inferred publisher reads its last Result in process.
	{"publishers", nil, func(w *wiring) (err error) {
		w.detector = newDetector(w.mgr, w.o, w.namespace, w.ident)
		w.inst, w.offerings, err = addPublishers(w.mgr, w.o, w.namespace, w.ident, w.evidenceURL, w.kc, w.loaderKC, w.rec)
		return err
	}},
	{"detection", nil, (*wiring).addDetection},
	{"dashboard", bindDashboardDeclareFlags, (*wiring).addDashboard},
	{"fleet-read minter", nil,
		func(w *wiring) error { return addFleetReadMinter(w.mgr, w.o.fleetReadSecret, w.namespace) }},
	{"evidence server", nil, (*wiring).addEvidence},
	// Profile observe adds neither: the installer writes packages, the node agent a DaemonSet.
	{"producer installer", func(fs *flag.FlagSet, o *options) { bindInstallerFlags(fs, &o.producerInstaller) },
		writing(func(w *wiring) error { return addProducerInstaller(w.mgr, w.o, w.namespace, w.evidenceCfg) })},
	{"node agent", nil, writing(func(w *wiring) error { return addNodeAgent(w.mgr, w.o, w.namespace) })},
	{"self-observation", func(fs *flag.FlagSet, o *options) {
		fs.StringVar(&o.selfContracts, "self-contracts", "",
			"Registry prefix of Pacto's own contract bundles (ghcr.io/trianalab/pacto): the operator applies a Pacto "+
				"in its namespace for itself, the dashboard and the Evidence Server at the versions that run. Empty: off")
	}, func(w *wiring) error { return w.mgr.Add(selfObserver(w.mgr.GetClient(), w.o, w.namespace)) }},
	// Profile observe writes nothing to the registry but its own records: the catalog copy is a write.
	{"starter catalog", bindStarterFlags, writing((*wiring).addStarterImport)},
}

// bindStarterFlags registers the starter catalog import's flags.
func bindStarterFlags(fs *flag.FlagSet, o *options) {
	fs.BoolVar(&o.starter.enabled, "starter-catalog-import", false,
		"Import the starter catalog into --registry once per Pacto version: a Job runs pacto block starter "+
			"from the dashboard image, signed with the installation key; after an upgrade the newer catalog "+
			"waits as a pending draft a person publishes")
	fs.StringVar(&o.starter.ref, "starter-catalog-ref", "",
		"The catalog pack the import copies, as <repository>:<version>, such as a mirror. "+
			"Empty: the Pacto starter catalog of the bundled version")
	fs.Func("starter-catalog-seed-ladder", "The installation's seed ladder, comma separated in promotion order (the chart's "+
		"delivery.environments.ladder): the import publishes the catalog's ladder only when it names these environments. Empty: no seed",
		func(v string) error {
			o.starter.seedLadder = nil
			if v != "" {
				o.starter.seedLadder = strings.Split(v, ",")
			}
			return nil
		})
	fs.StringVar(&o.starter.trustConfigMap, "starter-catalog-trust-configmap", "",
		"ConfigMap in the operator namespace whose "+starterimport.TrustKey+" is the PEM public key "+
			"the catalog at --starter-catalog-ref is signed with. Empty: the Pacto release workflow's signature")
}

// addStarterImport adds the Job that imports the starter catalog, when --starter-catalog-import is set and the
// installation has a registry and an installation key to sign with.
func (w *wiring) addStarterImport() error {
	o := w.o
	deploy := os.Getenv("OPERATOR_DEPLOYMENT_NAME")
	switch {
	case !o.starter.enabled:
		return nil
	case o.registry == "" || deploy == "" || dashboardImage == "":
		setupLog.Info("Starter catalog import is off: it needs registry, OPERATOR_DEPLOYMENT_NAME " +
			"and a build with a dashboard image")
		return nil
	}
	return w.mgr.Add(&starterimport.Importer{Client: w.mgr.GetClient(), Config: starterimport.Config{
		Namespace: w.namespace, Deployment: deploy, ServiceAccount: os.Getenv("OPERATOR_SERVICE_ACCOUNT"),
		Image:    dashboardImage,
		Registry: o.registry, Ref: o.starter.ref, TrustConfigMap: o.starter.trustConfigMap, SeedLadder: o.starter.seedLadder,
		RegistrySecret: o.dashboardDeclare.DeclareRegistrySecret, Insecure: w.insecureRegistries,
		PullSecrets: o.imagePullSecrets, OwnerRef: w.ownerRef}})
}

// selfObserver is the Observer of the operator's own components. A dev build, a component that is off or an
// empty --self-contracts leaves its Pacto out (and removes one an earlier start applied).
func selfObserver(c client.Client, o *options, namespace string) *selfobserve.Observer {
	ref := func(on bool, repo, tag string) string {
		if !on || o.selfContracts == "" || tag == "" || tag == "dev" {
			return ""
		}
		return strings.TrimSuffix(o.selfContracts, "/") + "/" + repo + ":" + tag
	}
	image, _, _ := strings.Cut(dashboardImage[strings.LastIndex(dashboardImage, "/")+1:], "@")
	_, dashTag, _ := strings.Cut(image, ":")
	operator := os.Getenv("OPERATOR_DEPLOYMENT_NAME")
	return &selfobserve.Observer{Client: c, Namespace: namespace, Components: []selfobserve.Component{
		{Service: "pacto-operator", Deployment: operator, Contract: ref(operator != "", "operator-contract", version)},
		{Service: dashboard.Name, Deployment: dashboard.Name,
			Contract: ref(o.enableDashboard, "dashboard-contract", dashTag)},
		{Service: evidence.Name, Deployment: evidence.Name, Contract: ref(o.enableEvidence, "evidence-contract", version)},
	}}
}

// writing skips add under profile observe.
func writing(add func(*wiring) error) func(*wiring) error {
	return func(w *wiring) error {
		if w.o.readOnly() {
			return nil
		}
		return add(w)
	}
}

// bindComponentFlags registers every flag the wiring table's rows bind.
func bindComponentFlags(fs *flag.FlagSet, o *options) {
	for _, c := range components {
		if c.bind != nil {
			c.bind(fs, o)
		}
	}
}

// addComponents builds the shared wiring and adds every row of the wiring table to the manager, in order.
// kc is the target snapshot publisher's keychain, loaderKC the contract loader's; rec judges linked workloads.
func addComponents(mgr ctrl.Manager, o *options, namespace string, kc, loaderKC authn.Keychain,
	rec *controller.PactoReconciler) error {
	if o.enableDashboard && dashboardImage == "" {
		return fmt.Errorf("dashboard enabled but no dashboard image was set at build time: " +
			"this binary was not built with the required -ldflags for dashboard support")
	}
	w := &wiring{mgr: mgr, o: o, namespace: namespace, kc: kc, loaderKC: loaderKC, rec: rec,
		ownerRef: operatorOwnerRef(mgr, namespace),
		// The controller and the workloads it manages resolve contract refs against the same registries, so
		// the plain-HTTP allowance is inherited from the operator's own environment.
		insecureRegistries: os.Getenv(loader.InsecureRegistriesEnvVar),
		// The cluster id names the cluster in Evidence Server reports and in what detection writes; read once.
		ident: readClusterIdentity(mgr)}
	var err error
	if w.recorder, err = detection.ParseRecorderState(o.idpRecorder); err != nil {
		return err
	}
	if w.guard, err = detection.ParseNamespaceGuardState(o.idpNamespaceGuard); err != nil {
		return err
	}
	for _, c := range components {
		setupLog.V(1).Info("Adding component", "component", c.name)
		if err := c.add(w); err != nil {
			return err
		}
	}
	return nil
}

// addDetection adds the detector, which proposes what the cluster provides in one ConfigMap; it never changes
// an argument, a rule or a feature.
func (w *wiring) addDetection() error {
	d := w.detector
	if d == nil {
		setupLog.Info("Detection is off: OPERATOR_DEPLOYMENT_NAME is not set, so nothing would own its ConfigMap")
		return nil
	}
	d.Installation = w.inst
	d.Wake, d.Offerings = pushed, w.offerings
	d.Pieces = idpPieces(w.inst, w.gate, w.o.enableEvidence, w.recorder, w.adapter,
		namespaceGuard{r: w.mgr.GetAPIReader(), state: w.guard, name: w.o.idpNamespaceGuardBinding})
	d.Inventory = w.o.inventory
	if err := w.mgr.Add(d); err != nil {
		return fmt.Errorf("failed to add detection: %w", err)
	}
	return nil
}

// addDashboard validates the dashboard configuration and adds its reconciler. The managed dashboard mounts
// the detection ConfigMap as a file.
func (w *wiring) addDashboard() error {
	o := w.o
	dashCfg := dashboard.Config{
		Enabled:               o.enableDashboard,
		Image:                 dashboardImage,
		ImagePullSecrets:      o.imagePullSecrets,
		Namespace:             w.namespace,
		WatchNamespaces:       o.namespaces,
		OCISecrets:            flagx.SplitList(o.dashboardOCISecrets),
		OwnerRef:              w.ownerRef,
		EvidenceSourceURL:     w.evidenceURL,
		InsecureRegistries:    w.insecureRegistries,
		Observation:           o.dashboardObservation,
		Resources:             o.dashboardResources,
		Auth:                  o.dashboardAuth,
		DeliveryNamespace:     o.dashboardDeliveryNS,
		MiraURL:               o.dashboardMiraURL,
		BackstageURL:          o.dashboardBackstageURL,
		BackstageToken:        o.dashboardBackstageToken,
		StatsRegistry:         o.dashboardStatsRegistry,
		Badges:                dashboardBadges(w.mgr.GetAPIReader(), o, w.namespace),
		Index:                 dashboardIndex(o.dashboardIndex, w.inst),
		DeliveryTrust:         o.dashboardDeliveryTrust,
		Repositories:          o.dashboardRepositories,
		AuditRepositories:     o.dashboardAuditRepos,
		ExternalCatalog:       o.dashboardExternalCatalog,
		FingerprintsConfigMap: o.dashboardFingerprints,
		OwnerPolicyConfigMap:  o.dashboardOwnerPolicy,
		FulcioURL:             o.dashboardDeclare.FulcioURL,
		RekorURL:              o.dashboardDeclare.RekorURL,
		TimestampURL:          o.dashboardDeclare.TimestampURL,
		TrustedRootConfigMap:  o.dashboardDeclare.TrustedRootConfigMap,
		Registry:              o.dashboardDeclare.Registry,
		DeclareRegistrySecret: o.dashboardDeclare.DeclareRegistrySecret,
		DraftsTTL:             o.dashboardDeclare.DraftsTTL,
		// Profile observe: Helm rendered the dashboard's ClusterRole, so the reconciler applies and prunes none.
		ChartOwnsClusterRole: o.readOnly(),
	}
	if w.detector != nil {
		dashCfg.DetectedConfigMap = w.detector.Name
	}
	// The agent-access reconciler runs under the same conditions (addAgentAccess).
	if d := os.Getenv("OPERATOR_DEPLOYMENT_NAME"); o.registry != "" && d != "" && !o.readOnly() {
		dashCfg.AgentAccessConfigMap = d + "-agent-access"
	}
	dashCfg.Auth.ExtraScopes = o.dashboardExtraScopes
	// Arguments run left to right: the checkpoints are set before Validate.
	if err := errors.Join(dashboardCheckpoints(w.mgr, o, w.namespace, &dashCfg), dashCfg.Validate()); err != nil {
		return fmt.Errorf("invalid dashboard configuration: %w", err)
	}
	if err := w.mgr.Add(&dashboard.Reconciler{
		Client: w.mgr.GetClient(),
		// Uncached reader for cleanup: disabling the dashboard must not start a
		// cluster-scoped informer whose list/watch RBAC is granted only when the
		// dashboard is enabled (that would fail cache sync and crashloop).
		APIReader: w.mgr.GetAPIReader(),
		Scheme:    w.mgr.GetScheme(),
		Config:    dashCfg,
		Recorder:  eventRecorder(w.mgr, o, "pacto-dashboard"),
	}); err != nil {
		return fmt.Errorf("failed to add dashboard reconciler: %w", err)
	}
	return nil
}

// dashboardBadges are the owners and services whose badges the dashboard
// serves: those the newest applied settings declaration (from OCI) sets at
// dashboard.badges, else the --dashboard-badges the chart rendered. The key
// is x-pacto-restart, so a published change rolls the operator, which
// applies the dashboard with it.
func dashboardBadges(r client.Reader, o *options, namespace string) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if b, ok := settings.AppliedList(ctx, r, namespace, os.Getenv("OPERATOR_DEPLOYMENT_NAME"), "dashboard.badges"); ok {
		return b
	}
	return o.dashboardBadges
}

// addEvidence validates the Evidence Server configuration, hands it to the provider adapter and adds the
// Evidence Server reconciler, which syncs the adapter.
func (w *wiring) addEvidence() error {
	o := w.o
	w.evidenceCfg = evidence.Config{
		Cluster:            w.ident,
		Enabled:            o.enableEvidence,
		Auto:               w.gate != nil,
		Image:              dashboardImage, // the runtime image runs `pacto evidence serve`
		ImagePullSecrets:   o.imagePullSecrets,
		Namespace:          w.namespace,
		Subjects:           o.evidenceSubjects,
		SubjectPrefixes:    o.evidenceSubjectPrefixes,
		TrustSecret:        o.evidenceTrustSecret,
		TrustConfigKey:     o.evidenceTrustConfigKey,
		CredentialsSecret:  o.evidenceCredentialsSecret,
		InsecureRegistries: w.insecureRegistries,
		Resources:          o.evidenceResources,
		OwnerRef:           w.ownerRef,
	}
	if err := w.evidenceCfg.Validate(); err != nil {
		return fmt.Errorf("invalid evidence configuration: %w", err)
	}
	var adapterSync evidence.AdapterSync
	if w.adapter != nil {
		w.adapter.Reader, w.adapter.Client, w.adapter.Config = w.mgr.GetAPIReader(), w.mgr.GetClient(), w.evidenceCfg
		adapterSync = w.adapter
	}
	if err := w.mgr.Add(&evidence.Reconciler{
		Client:    w.mgr.GetClient(),
		APIReader: w.mgr.GetAPIReader(),
		Scheme:    w.mgr.GetScheme(),
		Config:    w.evidenceCfg,
		Gate:      w.gate,
		Adapter:   adapterSync,
		Recorder:  eventRecorder(w.mgr, o, "pacto-evidence"),
	}); err != nil {
		return fmt.Errorf("failed to add evidence reconciler: %w", err)
	}
	return nil
}
