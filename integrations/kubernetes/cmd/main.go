/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package main

import (
	"cmp"
	"context"
	"crypto"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	// Import all Kubernetes client auth plugins (e.g. Azure, GCP, OIDC, etc.)
	// to ensure that exec-entrypoint and run can make use of them.
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	metav1ac "k8s.io/client-go/applyconfigurations/meta/v1"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	corev1client "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	pactov1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/v1"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/adapterworkload"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/adoptdecl"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/agentaccess"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/changerecorder"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/controller"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/credentials"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/dashboard"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/declscope"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/delivery"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/detection"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/evidence"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/idpinstalls"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/inferredpublish"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/installerworkload"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/installkey"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/linker"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/loader"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/managerx"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/member"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/nodeagent"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/observer"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/offeringpublish"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/producerinstaller"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/scope"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settingsdecl"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/storagemigrate"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/targetsnapshot"
	"github.com/trianalab/pacto/v5/pkg/block"
	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
	"github.com/trianalab/pacto/v5/pkg/flagx"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/kubecluster"
	"github.com/trianalab/pacto/v5/pkg/managedres"
	"github.com/trianalab/pacto/v5/pkg/managedres/cloud"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
	pvalidation "github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
	// +kubebuilder:scaffold:imports
)

// Build metadata — injected via ldflags at build time.
var (
	version   = "dev"
	gitCommit = "unknown"
	buildDate = "unknown"

	// dashboardImage is the full dashboard container image reference.
	// Set at build time via ldflags to couple the dashboard version to the
	// Pacto library dependency used by the controller.
	dashboardImage = ""
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))

	utilruntime.Must(pactov1.AddToScheme(scheme))
	utilruntime.Must(dv1.AddToScheme(scheme))
	// +kubebuilder:scaffold:scheme
}

// options holds every command-line setting of the operator.
type options struct {
	metrics              managerx.Metrics
	enableLeaderElection bool
	probeAddr            string
	showVersion          bool
	watchNamespace       string // deprecated --watch-namespace, merged into namespaces
	watchNamespacesRaw   string
	namespaces           []string

	enableDashboard          bool
	dashboardOCISecrets      string
	dashboardResources       component.Resources
	dashboardObservation     []dashboard.ObservationSource
	dashboardAuth            dashboard.AuthConfig
	dashboardExtraScopes     []string
	fleetReadSecret          string
	dashboardMiraURL         string
	dashboardBackstageURL    string
	dashboardBackstageToken  dashboard.KeyRef
	dashboardStatsRegistry   string
	dashboardBadges          []string
	dashboardIndex           string
	dashboardDeliveryNS      string
	dashboardDeliveryTrust   dashboard.KeyRef
	dashboardRepositories    []string
	dashboardAuditRepos      []string
	dashboardExternalCatalog string
	dashboardFingerprints    string
	dashboardOwnerPolicy     string
	// dashboardDeclare holds the Sigstore, TrustedRootConfigMap, Registry,
	// DeclareRegistrySecret and DraftsTTL.
	dashboardDeclare dashboard.Config

	enableEvidence            bool
	selfContracts             string // --self-contracts, the registry prefix of Pacto's own bundles
	evidenceAuto              bool
	idpRecorder               string
	idpNamespaceGuard         string
	idpNamespaceGuardBinding  string
	evidenceTrustSecret       string
	evidenceTrustConfigKey    string
	evidenceCredentialsSecret string
	evidenceSubjects          []string
	evidenceSubjectPrefixes   []string
	evidenceResources         component.Resources

	stabilizationWindow               time.Duration
	metricsObservation                observer.Mode
	probing                           observer.Mode
	enableInterfaceNameMatchDiscovery bool
	enableKernelEvidence              bool
	kernelEvidenceNamespace           string
	kernelEvidenceStaleness           time.Duration
	adapterSilence                    fleet.AdapterSilenceFlag
	egressGatewayLogs                 string
	callerIgnoreNamespaces            []string
	terraformStates                   []string
	cloudInventory                    string
	workloadIdentity                  string

	enableNodeAgent          bool
	nodeAgentNamespace       string
	nodeAgentImage           string
	imagePullSecrets         []string
	nodeAgentPublishInterval time.Duration
	nodeAgentResources       component.Resources

	registry string
	// starter is the starter catalog import (--starter-catalog-*).
	starter struct {
		enabled             bool
		ref, trustConfigMap string
		seedLadder          []string
	}
	profile string
	scope   string
	// profiles is --profile and --scope parsed once in main.
	profiles  []string
	hubURL    string
	hubCAFile string
	// changeRecorderCertDir serves the change recorder webhook; empty is
	// off. changeRecorderOwn are the namespaces of Pacto's own controllers.
	changeRecorderCertDir string
	changeRecorderOwn     []string
	inventory             detection.InventoryConfig
	chartVersion          string
	// allowed are the installation's lists (--allowed-*), nil when none was given.
	allowed *pvalidation.AllowedLists
	// blocks is the trust list --blocks-file names (blocks.publishers and
	// blocks.catalogs): empty, and still read, when none is given.
	blocks block.Trust
	// scanMaxAge is vulnerabilities.scanMaxAge (--vulnerability-scan-max-age), advertised for fleet affected.
	scanMaxAge          string
	crossplaneOfferings bool
	adapter             adapterOptions
	producerInstaller   installerOptions
	// providerConfigResources and allowStaticCredentials are
	// --provider-config-resources and --allow-static-credentials.
	providerConfigResources []schema.GroupResource
	allowStaticCredentials  []string
	idpInstalls             idpinstalls.Installer
	registryPullSecret      string
	registryPushPrefixes    []string

	memberRequests          bool
	memberAllowServices     []string
	memberAllowNamespaces   []string
	memberAllowEnvironments []string
	deliveryPolicyConfigMap string
	recordedTTL             time.Duration
	recorderTrustFile       string
	installKeyAlgorithm     string
	memberStreamsRepository string

	ownerPolicy string
	// adoptionGateSelector and adoptionGateNamespaceSelector declare the
	// impact gate by object label or namespace label (chart adoption.gate).
	adoptionGateSelector, adoptionGateNamespaceSelector string
	// adoptionFluxGate and adoptionFluxAllowUnverified turn the Flux gate on
	// and let it lift a hold on an unverified verdict (chart adoption.flux).
	adoptionFluxGate, adoptionFluxAllowUnverified bool
	// fluxGate is the Flux gate registerControllers added, nil when off.
	fluxGate           *delivery.FluxGateReconciler
	trustedRoot        string
	publishersRegistry string
	publishersBranch   string
	publishersPolicy   string
	policySigners      string

	zap zap.Options
}

// bindDashboardDeclareFlags registers how the dashboard signs and publishes
// declarations.
func bindDashboardDeclareFlags(fs *flag.FlagSet, o *options) {
	fs.StringVar(&o.dashboardAuth.SignClientID, "dashboard-sign-client-id", "",
		"A second OpenID Connect client at the dashboard's issuer whose audience Fulcio trusts and the API server "+
			"does not: a signed-in person logs in again with it to sign a declaration. Empty: the dashboard saves drafts.")
	fs.StringVar(&o.dashboardAuth.SignClientSecretName, "dashboard-sign-client-secret-name", "",
		"Secret in the operator namespace holding the sign client's secret, passed to the dashboard by secretKeyRef.")
	fs.StringVar(&o.dashboardAuth.SignClientSecretKey, "dashboard-sign-client-secret-key", "client-secret",
		"Key of the sign client's secret in that Secret.")
	fs.StringVar(&o.dashboardAuth.SignRedirectURL, "dashboard-sign-redirect-url", "",
		"The dashboard's signing callback as browsers reach it.")
	fs.StringVar(&o.dashboardDeclare.FulcioURL, "dashboard-fulcio-url", "",
		"Fulcio the dashboard gets a person's signing certificate from (empty: public-good Sigstore).")
	fs.StringVar(&o.dashboardDeclare.RekorURL, "dashboard-rekor-url", "",
		"Rekor the dashboard records signatures in (empty: public-good Sigstore).")
	fs.StringVar(&o.dashboardDeclare.TimestampURL, "dashboard-timestamp-url", "",
		"Timestamp authority the dashboard's signatures use (empty: public-good Sigstore).")
	fs.StringVar(&o.dashboardDeclare.TrustedRootConfigMap, "dashboard-trusted-root-configmap", "",
		"Immutable ConfigMap in the operator namespace whose trusted_root.json the dashboard verifies the registry "+
			"signatures it shows and the declarations it signs with (a private Sigstore or an air-gapped install). "+
			"Empty: public-good Sigstore.")
	fs.StringVar(&o.dashboardDeclare.Registry, "dashboard-registry", "",
		"The installation registry (<host>/<path>): the dashboard lists the golden paths and offerings published "+
			"under it, and publishes declarations there; empty: the dashboard offers no Declare.")
	fs.StringVar(&o.dashboardDeclare.DeclareRegistrySecret, "dashboard-declare-registry-secret", "",
		"An existing kubernetes.io/dockerconfigjson Secret in the operator namespace with push access to "+
			"--dashboard-registry, mounted for the dashboard's Declare writer only. Empty: the dashboard plans only.")
	fs.DurationVar(&o.dashboardDeclare.DraftsTTL, "dashboard-drafts-ttl", 0,
		"How long a draft an agent plans over the dashboard's /mcp stays pending before it expires (at most 744h). "+
			"Zero: the dashboard's default, 168h.")
}

// bindFlags registers every operator flag on fs.
func bindFlags(fs *flag.FlagSet, o *options) {
	o.metrics.Bind(fs)
	fs.StringVar(&o.probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	fs.BoolVar(&o.enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	fs.BoolVar(&o.enableDashboard, "enable-dashboard", false,
		"Enable the managed Pacto dashboard deployment. Disabled by default.")
	fs.StringVar(&o.watchNamespacesRaw, "watch-namespaces", "",
		"Restrict the controller and the managed dashboard to these namespaces (comma-separated). "+
			"Empty (default) means cluster-wide.")
	fs.StringVar(&o.watchNamespace, "watch-namespace", "",
		"Deprecated: use --watch-namespaces. Merged into the --watch-namespaces list.")
	fs.StringVar(&o.dashboardOCISecrets, "dashboard-oci-secrets", "",
		"Optional: comma-separated list of Secret names in the operator namespace for OCI registry credentials. "+
			"Supports Opaque (registry + token, or registry + username + password) and kubernetes.io/dockerconfigjson "+
			"secrets; later Secrets override earlier ones for the same registry.")
	bindResourceFlags(fs, &o.dashboardResources, "dashboard", "dashboard")
	fs.Func("dashboard-trace-source",
		"Repeatable: an offline OTLP/JSON trace file to mount read-only into the dashboard, as "+
			"name=NAME,file=RELATIVE_PATH,existingClaim=PVC (or configMap=NAME). NAME is the stable Data Source "+
			"identity. Configures offline input; the dashboard also receives OTLP/HTTP JSON in the cluster.",
		func(spec string) error {
			src, err := dashboard.ParseObservationSource(spec)
			if err != nil {
				return err
			}
			o.dashboardObservation = append(o.dashboardObservation, src)
			return nil
		})
	fs.StringVar(&o.dashboardAuth.IssuerURL, "dashboard-oidc-issuer-url", "",
		"OpenID Connect issuer people sign in to the dashboard with. Every view and action then runs with each "+
			"person's own token and RBAC; the delivery views need sign-in.")
	fs.StringVar(&o.dashboardAuth.InternalIssuerURL, "dashboard-oidc-internal-issuer-url", "",
		"Where the dashboard reaches the issuer when it differs from the public issuer URL browsers use, such as an "+
			"in-cluster Service; ID tokens must still name the public issuer.")
	fs.StringVar(&o.dashboardAuth.DisplayName, "dashboard-oidc-display-name", "",
		"The identity provider's name on the dashboard's sign-in button, as in Sign in with Keycloak (empty: OIDC).")
	fs.StringVar(&o.dashboardAuth.CAConfigMap, "dashboard-oidc-ca-configmap", "",
		"ConfigMap in the operator namespace holding the PEM bundle of the CAs that sign the issuer's certificate.")
	fs.StringVar(&o.dashboardAuth.CASecret, "dashboard-oidc-ca-secret", "",
		"Secret in the operator namespace holding that PEM bundle, instead of a ConfigMap.")
	fs.StringVar(&o.dashboardAuth.CAKey, "dashboard-oidc-ca-key", "ca.crt",
		"Key of the PEM bundle in that ConfigMap or Secret.")
	fs.StringVar(&o.dashboardDeliveryTrust.Name, "dashboard-delivery-trust-configmap", "",
		"ConfigMap in the operator namespace holding the trust config the dashboard verifies delivery records with, "+
			"so History reads signed records.")
	fs.StringVar(&o.dashboardDeliveryTrust.Key, "dashboard-delivery-trust-key", "trust.yaml",
		"Key of the trust config in that ConfigMap.")
	fs.Func("dashboard-repositories",
		"Deprecated: set --dashboard-registry (the chart's registry value); "+
			"the dashboard lists every golden path and offering published under it. "+
			"Comma-separated oci:// references the dashboard reads beside the contracts it discovers from Pacto "+
			"resources, such as golden paths, which are never deployed.",
		func(v string) error {
			o.dashboardRepositories = append(o.dashboardRepositories, flagx.SplitList(v)...)
			return nil
		})
	fs.Func("dashboard-audit-repositories",
		"Comma-separated repositories (<registry>/<path>) the dashboard's Audit log reads "+
			"beside its sources and the stats repository, such as block, settings and catalog repositories.",
		func(v string) error {
			o.dashboardAuditRepos = append(o.dashboardAuditRepos, strings.Split(v, ",")...)
			return nil
		})
	fs.StringVar(&o.dashboardExternalCatalog, "dashboard-external-catalog", "",
		"Organization external catalog the dashboard merges over Pacto's default, as oci://REPOSITORY@sha256:DIGEST.")
	fs.StringVar(&o.dashboardFingerprints, "dashboard-fingerprints-configmap", "",
		"ConfigMap in the operator namespace holding the workload manager and promoter fingerprints (fingerprints.yaml) "+
			"the dashboard reads as --fingerprints.")
	fs.StringVar(&o.dashboardAuth.ClientID, "dashboard-oidc-client-id", "", "The dashboard's OpenID Connect client id.")
	fs.StringVar(&o.dashboardAuth.RedirectURL, "dashboard-oidc-redirect-url", "",
		"The dashboard's /auth/callback as browsers reach it; TLS must terminate in front of it.")
	fs.StringVar(&o.fleetReadSecret, "fleet-read-token-secret", "",
		"Mint a pacto-viewer token for the pacto-dashboard audience (24h, renewed at half its life) into this Secret "+
			"in the operator namespace, for a parent installation to read this fleet with. Empty mints none.")
	flagx.List(fs, &o.dashboardExtraScopes, "dashboard-oidc-extra-scopes",
		"Comma-separated scopes beyond openid, profile and groups.")
	fs.StringVar(&o.dashboardAuth.ClientSecretName, "dashboard-oidc-client-secret-name", "",
		"Secret in the operator namespace holding the client secret, passed to the dashboard by secretKeyRef.")
	fs.StringVar(&o.dashboardAuth.ClientSecretKey, "dashboard-oidc-client-secret-key", "client-secret",
		"Key of the client secret in that Secret.")
	fs.StringVar(&o.dashboardAuth.UsernameClaim, "dashboard-oidc-username-claim", "",
		"ID token claim the API server takes the username from; must match its claim mapping (empty: sub).")
	fs.StringVar(&o.dashboardAuth.UsernamePrefix, "dashboard-oidc-username-prefix", "",
		"Prefix the API server puts before the username; must match its claim mapping "+
			"(empty: the issuer URL and #; - for none).")
	fs.StringVar(&o.dashboardAuth.GroupsClaim, "dashboard-oidc-groups-claim", "",
		"ID token claim the API server takes the groups from; must match its claim mapping (empty: groups).")
	fs.StringVar(&o.dashboardAuth.GroupsPrefix, "dashboard-oidc-groups-prefix", "",
		"Prefix the API server puts before every group; must match its claim mapping.")
	fs.DurationVar(&o.dashboardAuth.SessionIdleTimeout, "dashboard-session-idle-timeout", 0,
		"A dashboard session without a request for this long ends (0: 1h).")
	fs.DurationVar(&o.dashboardAuth.SessionMaxAge, "dashboard-session-max-age", 0,
		"A dashboard session ends this long after sign-in, renewed or not (0: 12h).")
	fs.BoolVar(&o.dashboardAuth.TokenLogin, "dashboard-token-login", false,
		"Let people sign in to the dashboard with a Kubernetes token; a ServiceAccount token minted for the "+
			"pacto-dashboard audience reads the fleet only, and a person's own token acts as them.")
	fs.BoolVar(&o.dashboardAuth.AllowAnonymous, "dashboard-allow-anonymous", false,
		"Serve the dashboard without sign-in when neither an issuer nor token sign-in is set; "+
			"everyone who reaches it reads what its ServiceAccount reads.")
	fs.StringVar(&o.dashboardAuth.AllowedHosts, "dashboard-allowed-hosts", "",
		"With --dashboard-allow-anonymous, the comma-separated names the dashboard is reached on "+
			"(its Ingress or HTTPRoute hosts); "+
			"it answers no other Host beyond loopback, IP addresses and cluster-internal names.")
	fs.BoolVar(&o.dashboardAuth.MCP, "dashboard-mcp", false,
		"Serve MCP to agents at /mcp on the managed dashboard, with its sign-in.")
	fs.StringVar(&o.dashboardAuth.MCPURL, "dashboard-mcp-url", "",
		"The dashboard's /mcp URL as agents reach it (empty: the address the agent used).")
	fs.StringVar(&o.dashboardAuth.MCPExchangeAudience, "dashboard-mcp-exchange-audience", "",
		"With an issuer, the audience an agent's issuer token is exchanged for, one the API server accepts; "+
			"needs --dashboard-mcp-url.")
	fs.StringVar(&o.dashboardDeliveryNS, "dashboard-delivery-namespace", "",
		"Namespace Pacto delivery runs in, whose published identity policy the dashboard reads; "+
			"empty means pacto-delivery.")
	fs.StringVar(&o.dashboardMiraURL, "dashboard-mira-url", "",
		"Mira's address, to link the dashboard's health-check citations.")
	fs.StringVar(&o.dashboardBackstageURL, "dashboard-backstage-url", "",
		"Base URL of a Backstage catalog whose owners, systems and dependencies the dashboard shows as inferred values.")
	fs.StringVar(&o.dashboardBackstageToken.Name, "dashboard-backstage-token-secret", "",
		"Secret in the operator namespace holding the catalog reader token, "+
			"which the dashboard sends only to --dashboard-backstage-url; the operator never reads it.")
	fs.StringVar(&o.dashboardBackstageToken.Key, "dashboard-backstage-token-key", "token",
		"Key of the reader token in that Secret.")
	flagx.List(fs, &o.dashboardBadges, "dashboard-badges",
		"Comma-separated owners or services whose README badges the dashboard serves: team:NAME, dri:NAME or service:NAME; "+
			"empty serves none. The dashboard.badges the applied settings declaration sets wins over it.")
	fs.StringVar(&o.dashboardStatsRegistry, "dashboard-stats-registry", "",
		"Stats repository the dashboard's Metrics page reads run records from, with the dashboard's OCI credentials; "+
			"empty: the page explains how to turn recording on.")
	o.dashboardIndex = dashboardIndexAuto
	fs.Func("dashboard-index",
		"Organization index the dashboard reads every published service from, written `=mode`: auto reads "+
			"<registry>/pacto-index when --registry is set, none reads none. auto by default.",
		func(v string) error {
			if v != dashboardIndexAuto && v != dashboardIndexNone {
				return fmt.Errorf("want auto or none, got %q", v)
			}
			o.dashboardIndex = v
			return nil
		})
	fs.BoolVar(&o.enableEvidence, "enable-evidence-server", false,
		"Enable the managed Pacto Evidence Server deployment. Disabled by default.")
	fs.BoolVar(&o.evidenceAuto, "evidence-server-auto", false,
		"Profile platform: run the managed Evidence Server only while the registry serves native OCI Referrers, "+
			"a subject or subject prefix is set and the trust Secret holds a public key. "+
			"Ignored with --enable-evidence-server.")
	fs.StringVar(&o.idpRecorder, "idp-recorder", "",
		"Profile platform: what the chart decided about the delivery recorder (on, off, no-signer, no-streams, "+
			"signer-incomplete or delivery-off); advertised in the detected ConfigMap, never acted on.")
	fs.StringVar(&o.idpNamespaceGuard, "idp-namespace-guard", "",
		"Profile platform: what the chart decided about the namespace guard (on, off, adapter-disabled, "+
			"crossplane-namespace-unset or hardened); advertised in the detected ConfigMap, never acted on.")
	fs.StringVar(&o.idpNamespaceGuardBinding, "idp-namespace-guard-binding", "",
		"Profile platform: the namespace guard's ValidatingAdmissionPolicy and binding (one name), read by name "+
			"while --idp-namespace-guard is on so Detected providers shows on only when the cluster refuses.")
	fs.Func("evidence-subject",
		"Repeatable: an exact contract revision evidence is stored on, as oci://<repo>@sha256:<digest>. "+
			"The registry holding it is the durable evidence store: accepted records are published as OCI 1.1 "+
			"referrers of that manifest where the registry serves them, as write-once tags in <prefix>pacto-evidence "+
			"under a covering subject prefix otherwise. A subject or a prefix is required when the Evidence Server is enabled.",
		func(subject string) error {
			o.evidenceSubjects = append(o.evidenceSubjects, subject)
			return nil
		})
	fs.Func("evidence-subject-prefix",
		"Repeatable: a registry prefix, oci://<registry>/<path>/, whose immutable revisions evidence may be stored on. "+
			"The Evidence Server records each subject in <prefix>pacto-evidence and accepts new revisions with no restart. "+
			"A subject or a prefix is required when the Evidence Server is enabled.",
		func(prefix string) error {
			o.evidenceSubjectPrefixes = append(o.evidenceSubjectPrefixes, prefix)
			return nil
		})
	fs.StringVar(&o.evidenceCredentialsSecret, "evidence-credentials-secret", "",
		"Optional: name of an existing kubernetes.io/dockerconfigjson Secret with contract-registry credentials, "+
			"mounted read-only. Empty means anonymous or in-cluster registry access.")
	fs.StringVar(&o.evidenceTrustSecret, "evidence-trust-secret", "",
		"Name of a Secret of trusted producer public keys, mounted read-only. Required when the Evidence Server is enabled.")
	fs.StringVar(&o.evidenceTrustConfigKey, "evidence-trust-config-key", "",
		"Optional: key of the trust Secret holding a structured trust config (pacto.dev/evidence-trust/v1, a .yaml key). "+
			"Set it to grant per-key allowlists such as ResourceProvisioned. Empty trusts every *.pub key in the Secret.")
	bindResourceFlags(fs, &o.evidenceResources, "evidence", "Evidence Server")
	fs.BoolVar(&o.showVersion, "version", false, "Print version information and exit.")
	o.adapterSilence = fleet.AdapterSilenceFlag(fleet.DefaultAdapterSilence)
	fs.Var(&o.adapterSilence, "adapter-silence",
		"How long a provisioning adapter may go without any report before every report it signed reads Unknown, "+
			"as a positive `duration`. Readers take a running adapter for stopped after this; the first-party "+
			"adapter reports each unchanged resource again every hour.")
	fs.DurationVar(&o.stabilizationWindow, "stabilization-window", 2*time.Minute,
		"The stabilization window duration for compliance assertions before they trigger a false condition. "+
			"Assertions must remain unsatisfied for this entire window before being considered a failure.")
	fs.Var(&o.metricsObservation, "enable-metrics-observation",
		"Metrics observation (discovery and active probe), written `=mode`: on, off or auto. auto observes metrics only in "+
			"namespaces labelled pacto.trianalab.io/observe with metrics. The bare flag means on. Off by default; "+
			"when off, metrics read Unsupported.")
	fs.Var(&o.probing, "enable-probing",
		"Active in-cluster probing (health endpoints over HTTP and each present interface's wire protocol), "+
			"written `=mode`: "+
			"on, off or auto. auto probes only in namespaces labelled pacto.trianalab.io/observe with probing. "+
			"The bare flag means on. Off by default; when off, health uses passive readiness-probe and "+
			"EndpointSlice signals only and interface protocols read unverified.")
	fs.BoolVar(&o.enableInterfaceNameMatchDiscovery, "interface-name-match-discovery", false,
		"Enable resolving an unbound interface's Service port by matching a Service port whose name equals "+
			"the interface name (positive availability assist only; never produces an absent or error result).")
	fs.BoolVar(&o.enableKernelEvidence, "enable-kernel-evidence", false,
		"Merge the node agent's kernel observations (NodeRuntimeObservation objects) into interface and "+
			"dependency evidence. Off by default; when off, evidence comes from the Kubernetes API only.")
	fs.StringVar(&o.kernelEvidenceNamespace, "kernel-evidence-namespace", "",
		"Namespace the node agent publishes NodeRuntimeObservation objects and heartbeat Leases to. "+
			"Empty uses --node-agent-namespace.")
	fs.DurationVar(&o.kernelEvidenceStaleness, "kernel-evidence-staleness", 0,
		"How old a node's heartbeat (its Lease renewal, or the observation's lastPublished without a Lease) may be "+
			"before its evidence reads stale. 0 uses three times the publish interval the node agent reports.")
	o.egressGatewayLogs = detect.GatewayLogsAuto
	fs.Func("egress-gateway-logs",
		"Istio egress gateway access logs, written `=mode`: auto, on or off. on reads the access log tail of the "+
			"pods labelled istio=egressgateway in istio-system to name the calls that left through them (the chart "+
			"then grants pods/log get there); auto reads nothing and proposes on in the detected providers; off "+
			"reads nothing and proposes nothing. auto by default.",
		func(v string) error {
			switch v {
			case detect.GatewayLogsAuto, detect.GatewayLogsOn, detect.GatewayLogsOff:
				o.egressGatewayLogs = v
				return nil
			}
			return fmt.Errorf("want auto, on or off, got %q", v)
		})
	fs.Func("terraform-state",
		"A remote Terraform or OpenTofu state to read managed resources from (repeatable), written "+
			"s3://<bucket>/<key>?region=<region>, gs://<bucket>/<object> or azurerm://<account>/<container>/<key>. "+
			"Read through the operator's workload identity; only resource types, ids, regions and engines are kept.",
		func(v string) error {
			loc, err := managedres.ParseLocation(v)
			if err == nil {
				o.terraformStates = append(o.terraformStates, loc.String())
			}
			return err
		})
	o.cloudInventory = "off"
	fs.Func("cloud-inventory",
		"The cloud whose inventory to read managed resources from, written `=cloud`: aws (Resource Explorer), "+
			"gcp (Cloud Asset Inventory), azure (Resource Graph) or off. Read only through the operator's workload "+
			"identity for that cloud. off by default.",
		func(v string) error {
			switch v {
			case "off", cloud.CloudAWS, cloud.CloudGCP, cloud.CloudAzure:
				o.cloudInventory = v
				return nil
			}
			return fmt.Errorf("want aws, gcp, azure or off, got %q", v)
		})
	fs.StringVar(&o.workloadIdentity, "workload-identity", "",
		"The workload identity bound to the operator ServiceAccount, written <cloud>=<value>, the value being a role "+
			"ARN, a service account email or a client id; the chart renders it from serviceAccount.annotations. Empty "+
			"reads the identity webhooks' environment.")
	fs.Func("caller-coverage-ignore-namespace",
		"Namespace whose host-network pods are taken not to call workloads, so they leave a Service's caller "+
			"coverage complete (repeatable). kube-system and the other cluster namespaces and the node agent's "+
			"are always ignored.",
		func(v string) error {
			o.callerIgnoreNamespaces = append(o.callerIgnoreNamespaces, v)
			return nil
		})
	fs.BoolVar(&o.enableNodeAgent, "enable-node-agent", false,
		"Enable the managed node agent DaemonSet, which observes TCP socket state with eBPF on every node and "+
			"publishes it as NodeRuntimeObservation objects. Disabled by default.")
	fs.StringVar(&o.nodeAgentNamespace, "node-agent-namespace", nodeagent.DefaultNamespace,
		"Dedicated namespace the node agent runs and publishes in. The operator labels it privileged for Pod "+
			"Security, so it must not be the operator namespace.")
	fs.StringVar(&o.nodeAgentImage, "node-agent-image", "",
		"Image the node agent runs pacto agent from. Empty uses the dashboard image this binary was built "+
			"with, the runtime image the Evidence Server runs too.")
	pullSecret := func(v string) error {
		o.imagePullSecrets = append(o.imagePullSecrets, v)
		return nil
	}
	fs.Func("image-pull-secret",
		"Secret the managed workloads (dashboard, Evidence Server, provider adapter, producer installer and node agent) "+
			"pull their images with (repeatable). It must exist in each workload's namespace.", pullSecret)
	fs.Func("node-agent-image-pull-secret", "Deprecated: use --image-pull-secret, which it adds to.", pullSecret)
	fs.DurationVar(&o.nodeAgentPublishInterval, "node-agent-publish-interval", 30*time.Second,
		"How often each node agent publishes its node's NodeRuntimeObservation.")
	bindResourceFlags(fs, &o.nodeAgentResources, "node-agent", "node agent")
	fs.StringVar(&o.profile, "profile", "govern",
		"What Pacto may write, the level the chart rendered (observe, govern or platform); advertised in the detected "+
			"ConfigMap; under platform it also runs the Envoy Gateway, cert-manager and external-dns installer, and under "+
			"observe the operator writes nothing outside its namespace.")
	fs.StringVar(&o.scope, "scope", "cluster",
		"Where Pacto acts, the scope the chart rendered: cluster, or namespace (only the watched namespaces); advertised "+
			"beside the level in the detected ConfigMap.")
	fs.StringVar(&o.registry, "registry", "",
		"The installation registry (host/path): Pacto publishes the target snapshot and inferred contracts under it "+
			"and pushes nowhere else; empty turns those features off.")
	fs.StringVar(&o.hubURL, "hub-url", "",
		"The hub's https:// or wss:// URL. Setting it makes this joined cluster a member: the elected leader dials "+
			"the hub, proves the installation key and answers the hub's per-person reviews with this cluster's own "+
			"SubjectAccessReview. Nothing listens for the hub; needs --registry.")
	fs.StringVar(&o.changeRecorderCertDir, "change-recorder-cert-dir", "",
		"The directory of the change recorder webhook's serving certificate (tls.crt, tls.key). Set, every replica "+
			"serves the record-only webhook on :9443"+changerecorder.Path+" and records each write made outside a plan "+
			"to <registry>/pacto-targets, signed with the installation key; needs --registry.")
	flagx.List(fs, &o.changeRecorderOwn, "change-recorder-own-namespaces",
		"Comma-separated namespaces of Pacto's own controllers, whose writes the change recorder leaves out: "+
			"they have their own records.")
	fs.BoolVar(&o.inventory.Enabled, "cluster-inventory", false,
		"List the candidate clusters Argo CD, Flux, Cluster API, OCM and Rancher know into the detected ConfigMap, "+
			"as metadata only; nothing joins on its own.")
	fs.Func("cluster-inventory-namespaces",
		"Comma-separated namespaces the chart grants Secret list in: the operator reads Argo CD cluster Secrets and "+
			"Flux kubeconfig Secrets there, metadata only, and nowhere else.",
		func(v string) error {
			for _, ns := range flagx.SplitList(v) {
				if errs := validation.IsDNS1123Label(ns); len(errs) > 0 {
					return fmt.Errorf("%q is not a namespace name: %s", ns, strings.Join(errs, "; "))
				}
				o.inventory.SecretNamespaces = append(o.inventory.SecretNamespaces, ns)
			}
			return nil
		})
	fs.StringVar(&o.chartVersion, "chart-version", "",
		"The chart version this operator was installed with, advertised in the detected ConfigMap so a generated "+
			"member install pins the same chart.")
	delivery.BindAllowed(fs, &o.allowed)
	fs.StringVar(&o.scanMaxAge, "vulnerability-scan-max-age", "",
		"The chart value vulnerabilities.scanMaxAge, a Go duration, advertised in the detected ConfigMap: the scan age "+
			"pacto fleet affected applies when a query names none.")
	fs.Func("blocks-file", "The trust list (blocks.yaml of the ConfigMap <fullname>-blocks): the publishers and catalogs "+
		"this installation trusts, advertised in the detected ConfigMap. Without it no publisher is trusted.",
		func(path string) error {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			o.blocks, err = block.ParseTrust(raw)
			return err
		})
	fs.BoolVar(&o.crossplaneOfferings, "crossplane-offerings", true,
		"Push each Crossplane XRD as an inferred offering to <registry>/pacto-inferred/crossplane-<clusterID>/services. "+
			"Needs --registry and a cluster-wide operator; the operator only reads XRDs and Compositions.")
	fs.Func("provider-config-resources",
		"Comma-separated ProviderConfig resources, written <group>/<resource>, the operator reads to check the targets "+
			"of environment offerings (platform.environments.providerConfigResources): only each one's name and "+
			"spec.credentials.source, never a Secret. Empty reads none, so every target reads unknown.",
		func(v string) error {
			for _, r := range flagx.SplitList(v) {
				group, resource, ok := strings.Cut(r, "/")
				if !ok || group == "" || resource == "" {
					return fmt.Errorf("%q is not <group>/<resource>", r)
				}
				o.providerConfigResources = append(o.providerConfigResources,
					schema.GroupResource{Group: group, Resource: resource})
			}
			return nil
		})
	flagx.List(fs, &o.allowStaticCredentials, "allow-static-credentials",
		"Comma-separated ProviderConfig names that may use static keys under profile platform "+
			"(platform.environments.allowStaticCredentials); each reads as a risk.")
	bindComponentFlags(fs, o)
	fs.BoolVar(&o.memberRequests, "member-requests", false,
		"Take member requests: the elected leader reads this cluster's request stream in <registry>/pacto-targets and "+
			"raises one promote, as an agent on the person's behalf, for each request a person signed that this cluster's "+
			"approver signers verify, its RBAC allows and its allowlist takes. "+
			"Needs --registry and --delivery-policy-configmap.")
	flagx.List(fs, &o.memberAllowServices, "member-allow-services",
		"Comma-separated service name patterns member requests are taken for; empty takes every service.")
	flagx.List(fs, &o.memberAllowNamespaces, "member-allow-namespaces",
		"Comma-separated namespaces member requests are taken for, among the watched ones; "+
			"empty takes every watched namespace.")
	flagx.List(fs, &o.memberAllowEnvironments, "member-allow-environments",
		"Comma-separated environments member requests are taken for, among those the cluster name hosts; "+
			"empty takes them all.")
	fs.StringVar(&o.deliveryPolicyConfigMap, "delivery-policy-configmap", "",
		"namespace/name of the ConfigMap holding the approver signers (policy.json, the delivery identity policy or, "+
			"with delivery off, the chart's <release>-approver-signers) that verify member requests and the published "+
			"settings declarations, agent-access grants and adoption steps.")
	fs.DurationVar(&o.recordedTTL, "recorded-ttl", 0,
		"How long the delivery recorder keeps a concluded Operation: no member request outlives it. 0 adds no bound.")
	fs.StringVar(&o.installKeyAlgorithm, "installation-key-algorithm", "ed25519",
		"Algorithm of the installation key the operator creates: "+strings.Join(installkey.Algorithms(), ", ")+
			". mlDsa* is post-quantum (FIPS 204). An existing key of another algorithm stops the operator at start.")
	fs.StringVar(&o.recorderTrustFile, "recorder-trust-file", "",
		"File holding a one-key trust config: the key the delivery recorder signs Stage records with, named in the "+
			"join block so other members can follow them. A file that does not parse stops the operator.")
	fs.StringVar(&o.memberStreamsRepository, "member-streams-repository", "",
		"The delivery recorder's streams repository: the join block names it and lists the Stages that record a "+
			"stream. Empty lists no Stage.")
	fs.StringVar(&o.hubCAFile, "hub-ca-file", "",
		"File holding the PEM CAs the hub's certificate may chain to, beside the system pool.")
	fs.StringVar(&o.registryPullSecret, "registry-pull-secret", "",
		"namespace/name of the Secret that authenticates to the installation registry; used only under the push prefixes.")
	fs.Func("registry-push-prefix",
		"Repeatable: a repository prefix a Pacto component may push under; the chart renders every one.",
		func(v string) error {
			o.registryPushPrefixes = append(o.registryPushPrefixes, v)
			return nil
		})
	fs.StringVar(&o.ownerPolicy, "owner-policy", "",
		"File holding the owner policy (policy.json from the chart's declare block): who may set a service owner. "+
			"Published in the target snapshot; empty publishes none.")
	fs.StringVar(&o.adoptionGateSelector, "adoption-gate-selector", "",
		"Label selector: every Argo CD Application, Flux Kustomization and Flux HelmRelease it matches "+
			"declares the impact gate. Published in the adoptions statement beside the target snapshot; "+
			"empty declares none.")
	fs.StringVar(&o.adoptionGateNamespaceSelector, "adoption-gate-namespace-selector", "",
		"Namespace label selector: every Application, Kustomization and HelmRelease in a matching "+
			"namespace declares the impact gate, whatever its annotations say. Empty declares none.")
	fs.BoolVar(&o.adoptionFluxGate, "adoption-flux-gate", false,
		"Hold a declared Flux Kustomization or HelmRelease (spec.suspend and the pacto.trianalab.io/held annotation) "+
			"while the impact of the Pactos it applies reads blocked, and lift only that hold. Off under profile observe.")
	fs.BoolVar(&o.adoptionFluxAllowUnverified, "adoption-flux-allow-unverified", false,
		"Let the Flux gate lift its hold when the impact reads unverified; only blocked then holds.")
	fs.StringVar(&o.dashboardOwnerPolicy, "dashboard-owner-policy-configmap", "",
		"Immutable ConfigMap in the operator namespace holding the owner policy (policy.json) the dashboard mounts.")
	fs.StringVar(&o.trustedRoot, "trusted-root", "",
		"File holding a Sigstore trusted root (trusted_root.json) that the signatures of an owner change must chain to. "+
			"Empty fetches public-good Sigstore's root through TUF, caching nothing on disk.")
	fs.StringVar(&o.publishersRegistry, "publishers-registry", "",
		"The registry (host/org) the installation's services publish to: its derived publisher rule (the organization's "+
			"CI on the default branch) is the only CI identity whose signed CODEOWNERS or catalog-info.yaml owner counts "+
			"as attested when an owner change is judged. Empty: no owner is attested.")
	fs.StringVar(&o.publishersBranch, "publishers-default-branch", "main",
		"The default branch whose CI the derived publisher rule accepts.")
	fs.StringVar(&o.publishersPolicy, "publishers-policy", "",
		"The signed delivery policy's tag reference (delivery.publishers.policy): once verified, its publisher rules "+
			"replace the derived rule and its signer class rules classify who signed an owner change, as the fleet does.")
	fs.StringVar(&o.policySigners, "publishers-policy-signers", "",
		"A trust config (YAML) whose role: policy keys sign the delivery policy. Required with --publishers-policy.")
	o.zap.BindFlags(fs)
}

// bindResourceFlags registers --<prefix>-{cpu,memory}-{request,limit} for one component's container.
func bindResourceFlags(fs *flag.FlagSet, rc *component.Resources, prefix, container string) {
	for _, f := range []struct {
		name, resource, kind string
		into                 *string
	}{
		{"cpu-request", "CPU", "request", &rc.CPURequest},
		{"cpu-limit", "CPU", "limit", &rc.CPULimit},
		{"memory-request", "Memory", "request", &rc.MemoryRequest},
		{"memory-limit", "Memory", "limit", &rc.MemoryLimit},
	} {
		help := fmt.Sprintf("%s %s for the %s container.", f.resource, f.kind, container)
		fs.StringVar(f.into, prefix+"-"+f.name, "", help+" Empty uses the built-in default.")
	}
}

// noStrayArgs refuses positional arguments. Boolean-style flags never take the next argument as their
// value, so `--enable-probing off` reads as on and parsing stops at "off", silently dropping every later
// flag.
func noStrayArgs(fs *flag.FlagSet) error {
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q: write a flag value after an equals sign, as in "+
			"--enable-probing=off", fs.Arg(0))
	}
	return nil
}

func main() {
	// Production logging by default: JSON, info level, no stack traces on warnings. --zap-devel turns on the
	// development encoder.
	o := options{zap: zap.Options{Development: false}}
	bindFlags(flag.CommandLine, &o)
	flag.Parse()
	if err := noStrayArgs(flag.CommandLine); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	if o.showVersion {
		fmt.Printf("pacto-operator %s (commit: %s, built: %s)\n", version, gitCommit, buildDate)
		fmt.Printf("dashboard-image: %s\n", dashboardImage)
		os.Exit(0)
	}

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&o.zap)))
	o.namespaces = scope.Namespaces(o.watchNamespacesRaw, o.watchNamespace)
	if o.watchNamespace != "" {
		setupLog.Info("--watch-namespace is deprecated; use --watch-namespaces")
	}

	setupLog.Info("Starting pacto-operator",
		"version", version,
		"commit", gitCommit,
		"built", buildDate,
		"dashboard-image", dashboardImage,
	)

	// The dashboard and the Evidence Server are always deployed to the operator's own namespace; the node
	// agent to its own (--node-agent-namespace).
	var err error
	operatorNamespace := os.Getenv("POD_NAMESPACE")
	if operatorNamespace == "" {
		setupLog.Error(nil, "POD_NAMESPACE environment variable must be set (use the downward API)")
		os.Exit(1)
	}
	// The kernel evidence namespace defaults to the managed node agent's.
	o.kernelEvidenceNamespace = cmp.Or(o.kernelEvidenceNamespace, o.nodeAgentNamespace)
	if o.profiles, err = detection.ParseProfile(o.profile, o.scope); err != nil {
		setupLog.Error(err, "Invalid --profile")
		os.Exit(1)
	}

	if len(o.namespaces) > 0 {
		setupLog.Info("Watching namespaces", "namespaces", o.namespaces)
	}
	mgr, err := managerx.New(managerSettings(&o))
	if err != nil {
		setupLog.Error(err, "Failed to start manager")
		os.Exit(1)
	}

	// The installation identity (registryPullSecret and the cloud sources) answers the tenant-facing
	// loader only under the inferred contracts, so a tenant's contract ref never rides on it and never
	// lists the snapshot, index or delivery repositories with it.
	prefixes := credentials.InstallationPrefixes(o.registry, o.registryPushPrefixes)
	tenantPrefixes := credentials.TenantPrefixes(o.registry)
	keychain, err := credentials.OperatorKeychain(mgr.GetAPIReader(), o.registryPullSecret, tenantPrefixes, false)
	if err != nil {
		setupLog.Error(err, "Invalid registry settings")
		os.Exit(1)
	}
	// The snapshot publisher's own instance also answers host-only resources: its one repository is
	// opened behind the push scope.
	// The settings were checked just above.
	publishKeychain, _ := credentials.OperatorKeychain(mgr.GetAPIReader(), o.registryPullSecret, prefixes, true)

	contractLoader := loader.New(loader.WithKeychain(keychain),
		loader.WithSecretApprover(secretApprover(mgr.GetAPIReader(), &o, keychain)))
	owners, err := ownerCheck(&o, contractLoader)
	if err != nil {
		setupLog.Error(err, "Invalid owner check settings")
		os.Exit(1)
	}

	pactoReconciler := &controller.PactoReconciler{
		Client:                            mgr.GetClient(),
		Scheme:                            mgr.GetScheme(),
		Recorder:                          eventRecorder(mgr, &o, "pacto-controller"),
		Loader:                            contractLoader,
		StabilizationWindow:               o.stabilizationWindow,
		MetricsObservation:                o.metricsObservation,
		Probing:                           o.probing,
		EnableInterfaceNameMatchDiscovery: o.enableInterfaceNameMatchDiscovery,
		KernelEvidence:                    o.enableKernelEvidence,
		KernelEvidenceNamespace:           o.kernelEvidenceNamespace,
		KernelEvidenceStaleness:           o.kernelEvidenceStaleness,
		AdapterSilence:                    time.Duration(o.adapterSilence),
		CallerIgnoreNamespaces:            o.callerIgnoreNamespaces,
		Scoped:                            len(o.namespaces) > 0,
		ServiceEntries:                    servesServiceEntries(mgr),
		CiliumPolicies:                    servesCiliumPolicies(mgr),
		GatewayLogs:                       gatewayLogs(o.egressGatewayLogs, mgr.GetConfig()),
		Owners:                            owners,
	}
	// Whether a chart Stage's HelmRelease can label its workload with its environment, read through
	// OpenAPI discovery, which needs no grant.
	if dc, err := discovery.NewDiscoveryClientForConfig(mgr.GetConfig()); err == nil {
		pactoReconciler.HelmCommonMetadata = controller.HelmCommonMetadata(dc.OpenAPIV3(), mgr.GetAPIReader())
	}
	if err := registerControllers(mgr, &o, operatorNamespace, publishKeychain, keychain, pactoReconciler); err != nil {
		setupLog.Error(err, "Failed to set up the controllers")
		os.Exit(1)
	}

	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "Failed to set up ready check")
		os.Exit(1)
	}

	setupLog.Info("Starting manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "Failed to run manager")
		os.Exit(1)
	}
}

// readOnly reports whether the profile holds observe: the operator then registers no controller, recorder
// or reconciler that writes outside its own namespace. Every skip reads this one answer.
func (o *options) readOnly() bool { return slices.Contains(o.profiles, "observe") }

// refresher is the writer the target snapshot asks Argo CD for a hard
// refresh with when an Application's gate changes; nil under profile
// observe, whose ClusterRole grants no patch on Applications.
func refresher(mgr ctrl.Manager, o *options) client.Writer {
	if o.readOnly() {
		return nil
	}
	return mgr.GetClient()
}

// eventRecorder is the manager's recorder for name, and under profile observe one that records nothing: an
// Event is a write, and the observe ClusterRole grants none.
func eventRecorder(mgr ctrl.Manager, o *options, name string) record.EventRecorder {
	if o.readOnly() {
		return &record.FakeRecorder{} // nil Events: every event is dropped
	}
	//nolint:staticcheck // TODO: migrate to mgr.GetEventRecorder()
	return mgr.GetEventRecorderFor(name)
}

// registerControllers registers the Pacto controller, its revision mirror, the storage migration, the platform
// installs and the managed components. rec is built either way: the linker judges linked workloads through it.
// kc is the target snapshot publisher's keychain, loaderKC the contract loader's.
func registerControllers(mgr ctrl.Manager, o *options, namespace string, kc, loaderKC authn.Keychain,
	rec *controller.PactoReconciler) error {
	// Profile observe: reconciling a Pacto writes its status, its PactoRevisions and Events in the Pacto's
	// namespace, and the storage migration rewrites stored objects and CRD status.
	if !o.readOnly() {
		if err := rec.SetupWithManager(mgr); err != nil {
			return fmt.Errorf("failed to create the Pacto controller: %w", err)
		}
		// Tag mirroring runs on its own ticker rather than inside Reconcile: it costs a
		// registry ListTags plus a Load per tag, and Reconcile fires on every write to
		// every watched workload.
		if err := mgr.Add(&controller.RevisionMirror{Reconciler: rec}); err != nil {
			return fmt.Errorf("failed to add the revision mirror: %w", err)
		}
		if err := addStorageMigration(mgr, o.namespaces); err != nil {
			return fmt.Errorf("failed to add the storage migration: %w", err)
		}
	}
	// +kubebuilder:scaffold:builder
	return addComponents(mgr, o, namespace, kc, loaderKC, rec)
}

// addFluxGate registers the Flux gate when adoption.flux.gate is on and the
// profile writes: it patches declared Kustomizations and HelmReleases.
func addFluxGate(mgr ctrl.Manager, o *options) error {
	if !o.adoptionFluxGate || o.readOnly() {
		return nil
	}
	declared, err := declscope.Parse(o.adoptionGateSelector, o.adoptionGateNamespaceSelector)
	if err != nil {
		return err
	}
	o.fluxGate = &delivery.FluxGateReconciler{Client: mgr.GetClient(), Scope: declared,
		AllowUnverified: o.adoptionFluxAllowUnverified, Interval: fluxGateInterval, Now: time.Now,
		Log: ctrl.Log.WithName("flux-gate")}
	return mgr.Add(o.fluxGate)
}

// fluxGateInterval is how often the Flux gate judges the declared objects: a
// hold lands within one interval of the verdict, so it is far shorter than
// the target snapshot's. ponytail: fixed, a flag when someone needs another.
const fluxGateInterval = 30 * time.Second

// fluxGateState is what the Flux gate last did, nil when it is off.
func (o *options) fluxGateState() func(core.DeclaredObject) (core.Adoption, bool) {
	if o.fluxGate == nil {
		return nil
	}
	return o.fluxGate.Last
}

// judgeWith is the operator's own impact read of the declared objects, built
// once per publish from every Pacto r lists.
func judgeWith(r client.Reader) func(context.Context) func(context.Context, core.DeclaredObject) core.GateVerdict {
	return func(ctx context.Context) func(context.Context, core.DeclaredObject) core.GateVerdict {
		return delivery.ReadJudge(ctx, r, time.Now()).Verdict
	}
}

// servesServiceEntries reports whether the cluster serves Istio's networking.istio.io/v1 ServiceEntry at
// startup. Without it the externals list reads no ServiceEntry and says so in its coverage.
// ponytail: an Istio installed later is read after the operator restarts.
func servesServiceEntries(mgr ctrl.Manager) bool {
	_, err := mgr.GetRESTMapper().RESTMapping(schema.GroupKind{Group: "networking.istio.io", Kind: "ServiceEntry"}, "v1")
	return err == nil
}

// servesCiliumPolicies reports whether the cluster serves Cilium's cilium.io/v2 CiliumNetworkPolicy at
// startup. Without it no toFQDNs rule can exist, so the externals list reads none and loses no coverage.
// ponytail: a Cilium installed later is read after the operator restarts.
func servesCiliumPolicies(mgr ctrl.Manager) bool {
	_, err := mgr.GetRESTMapper().RESTMapping(schema.GroupKind{Group: "cilium.io", Kind: "CiliumNetworkPolicy"}, "v2")
	return err == nil
}

// gatewayLogs is the Istio egress gateway log reader when a person set the mode on, nil otherwise: auto and
// off read no log.
func gatewayLogs(mode string, cfg *rest.Config) *observer.GatewayLogs {
	if mode != detect.GatewayLogsOn {
		return nil
	}
	c, err := corev1client.NewForConfig(cfg)
	if err != nil {
		setupLog.Error(err, "Failed to build the egress gateway log reader")
		os.Exit(1)
	}
	return observer.NewGatewayLogs(c)
}

// managerSettings are the operator's manager: its scheme, metrics, probes,
// leader election and the namespaced cache.
func managerSettings(o *options) managerx.Settings {
	return managerx.Settings{Scheme: scheme, Metrics: o.metrics, ProbeAddr: o.probeAddr,
		WebhookCertDir: o.changeRecorderCertDir,
		LeaderElect:    o.enableLeaderElection, LeaderElectionID: "a4917283.pacto.io",
		Cache: scope.CacheOptions(o.namespaces, o.kernelEvidenceNamespace, o.enableKernelEvidence)}
}

// installerOptions are the producer installer flags (profile platform).
type installerOptions struct {
	auto       bool
	image      string
	publishers string
	resources  component.Resources
}

func bindInstallerFlags(fs *flag.FlagSet, p *installerOptions) {
	fs.BoolVar(&p.auto, "producer-installer-auto", false,
		"Profile idp: run the producer installer Deployment only while "+installerworkload.PackagesAPI+
			" is served. It installs the "+
			"verified producers that name this cluster. Off removes the Deployment, never a package.")
	fs.StringVar(&p.image, "producer-installer-image", "",
		"The delivery image the installer runs (/producer-installer). Required with --producer-installer-auto.")
	fs.StringVar(&p.publishers, "producer-installer-publishers", "",
		"The ConfigMap, in the operator's namespace, the chart renders with the signers trusted for producer. "+
			"Required with --producer-installer-auto.")
	bindResourceFlags(fs, &p.resources, "producer-installer", "producer installer")
}

// installerWorkload is what --producer-installer-auto needs.
func installerWorkload(p installerOptions, registry, fullname string) component.Workload {
	return component.Workload{Name: "producer installer", Enabler: "--producer-installer-auto", Image: p.image,
		Resources: p.resources, Requires: []component.Input{{Name: "--producer-installer-image", Value: p.image},
			{Name: "--producer-installer-publishers", Value: p.publishers}, {Name: "--registry", Value: registry},
			{Name: "OPERATOR_DEPLOYMENT_NAME", Value: fullname}}}
}

// addProducerInstaller adds the producer installer gate: on under --producer-installer-auto, else an Off one that
// removes the Deployment an earlier configuration applied (none without OPERATOR_DEPLOYMENT_NAME). The operator
// reads the trusted publishers and the verified producers, and writes the accepted ConfigMap; the installer writes
// neither.
func addProducerInstaller(mgr ctrl.Manager, o *options, namespace string, cfg evidence.Config) error {
	p, fullname := o.producerInstaller, os.Getenv("OPERATOR_DEPLOYMENT_NAME")
	in := &installerworkload.Installer{Reader: mgr.GetAPIReader(), Client: mgr.GetClient(), Config: cfg,
		Fullname: fullname,
		Image:    p.image, Registry: o.registry, Served: detection.ServedFor(mgr.GetConfig()), Resources: p.resources,
		Off: !p.auto}
	switch {
	case !p.auto && fullname == "":
		return nil
	case !p.auto:
		return mgr.Add(in)
	}
	if err := installerWorkload(p, o.registry, fullname).Validate(); err != nil {
		return err
	}
	key, err := installkey.Read(context.Background(), mgr.GetAPIReader(), namespace, installkey.SecretName(fullname))
	if err != nil {
		return err
	}
	in.Key = key
	publicGood, err := signing.PublicGoodRootReadOnly(tuf.DefaultMirror)
	if err != nil {
		return err
	}
	runner := &producerinstaller.Runner{Log: ctrl.Log.WithName("producer-installer")}
	in.Packages = func(ctx context.Context, id string) ([]string, error) {
		cm := &corev1.ConfigMap{}
		if err := mgr.GetAPIReader().Get(ctx, client.ObjectKey{Namespace: namespace, Name: p.publishers}, cm); err != nil {
			return nil, err
		}
		rules, err := producerinstaller.ParsePublishers([]byte(cm.Data[installerworkload.PublishersFile]))
		if err != nil {
			return nil, err
		}
		// The installer verifies with the same root: the chart's trusted root, else public-good Sigstore.
		tm := publicGood
		if raw := strings.TrimSpace(cm.Data[installerworkload.TrustedRootFile]); raw != "" {
			if tm, err = root.NewTrustedRootFromJSON([]byte(raw)); err != nil {
				return nil, fmt.Errorf("the producer trusted root: %w", err)
			}
		}
		if err := runner.UseRegistry(o.registry, authn.DefaultKeychain, oci.EnvInsecureRegistries(), tm); err != nil {
			return nil, err
		}
		runner.Publishers = rules
		return runner.Packages(ctx, id)
	}
	return mgr.Add(in)
}

// newDetector is the operator's detector, nil without OPERATOR_DEPLOYMENT_NAME. It sets lastDetected to the
// detector's Last; its Installation is set once the publishers have built it.
func newDetector(mgr ctrl.Manager, o *options, namespace string, ident kubecluster.Identity) *detection.Detector {
	d := detection.ForOperator(os.Getenv("OPERATOR_DEPLOYMENT_NAME"), namespace, o.namespaces,
		o.nodeAgentNamespace, ident, mgr.GetAPIReader(), mgr.GetClient(), detection.ServedFor(mgr.GetConfig()),
		nil, lastPush.Load, detection.Readers{GatewayLogs: o.egressGatewayLogs, KernelEvidence: o.enableKernelEvidence,
			ServiceEntries: servesServiceEntries(mgr), CiliumPolicies: servesCiliumPolicies(mgr),
			Managed: detection.ManagedFor(mgr.GetConfig()), TerraformStates: o.terraformStates,
			CloudInventory: o.cloudInventory, WorkloadIdentity: o.workloadIdentity,
			ProviderConfigResources: o.providerConfigResources, AllowStaticCredentials: o.allowStaticCredentials})
	if d != nil {
		lastDetected = d.Last
	}
	return d
}

// namespaceGuard is what the Namespace guard row reads: the chart's state and,
// when on, the policy and binding name, through r.
type namespaceGuard struct {
	r           client.Reader
	state, name string
}

// idpPieces are the profile platform rows detection writes (the Evidence Server, the recorder, under
// --crossplane-adapter-auto the provisioner and, with --idp-namespace-guard, the namespace guard),
// nil outside platform. The guard row copies the provisioner's off reason.
func idpPieces(inst *detect.Installation, gate *evidence.Gate, enabled bool, recorder string,
	adapter *adapterworkload.Adapter, guard namespaceGuard) func(context.Context) []detect.Entry {
	if !slices.Contains(inst.Profile, "platform") {
		return nil
	}
	return func(ctx context.Context) []detect.Entry {
		pieces := append([]detect.Entry{evidence.Piece(gate, enabled), detect.RecorderPiece(recorder)},
			adapterworkload.ProvisionerPiece(adapter)...)
		if guard.state == "" {
			return pieces
		}
		return append(pieces, detection.NamespaceGuardEntry(ctx, guard.r, guard.state, guard.name, provisionerOffWhy(pieces)))
	}
}

// provisionerOffWhy is why the provisioner row among pieces is off, empty
// when there is none or it is not off.
func provisionerOffWhy(pieces []detect.Entry) string {
	const off = "off"
	for _, p := range pieces {
		if p.Kind == fleet.ProviderProvisioner && p.Value == off {
			return p.Evidence
		}
	}
	return ""
}

func bindIdpInstallFlags(fs *flag.FlagSet, i *idpinstalls.Installer) {
	fs.StringVar(&i.GatewayChart, "idp-gateway-chart", "",
		"Profile platform: the Envoy Gateway chart (<oci chart>@<digest>) the operator installs through a Flux "+
			"OCIRepository and HelmRelease once Flux is served. Empty removes that HelmRelease and keeps the CRDs.")
	fs.StringVar(&i.CertManagerChart, "idp-cert-manager-chart", "",
		"Profile platform: the cert-manager chart (<oci chart>@<digest>) the operator installs through a Flux "+
			"OCIRepository and HelmRelease once Flux is served. Empty removes that HelmRelease and keeps the CRDs.")
	fs.StringVar(&i.ExternalDNSChart, "idp-external-dns-chart", "",
		"Profile platform: the external-dns chart (<oci chart>@<digest>) the operator installs through a Flux "+
			"OCIRepository and HelmRelease once Flux is served. Empty removes that HelmRelease and keeps the CRDs.")
	fs.Func("idp-external-dns-values",
		"Profile platform: the external-dns chart values as a JSON object (provider, sources, the allowed domains as "+
			"domain filters, the ServiceAccount's federated identity, the provider's env and extraArgs), rendered by the chart.",
		func(s string) error { return json.Unmarshal([]byte(s), &i.ExternalDNSValues) })
	fs.Func("idp-gateway-values",
		"Profile platform: the Envoy Gateway chart values as a JSON object (the rate limit, extension server and "+
			"extension APIs of its EnvoyGateway configuration), rendered by the chart.",
		func(s string) error { return json.Unmarshal([]byte(s), &i.GatewayValues) })
	fs.StringVar(&i.GatewayClass, "idp-gateway-class", "",
		"Profile platform: the public GatewayClass the operator creates once Envoy Gateway is served, beside "+
			"<name>-internal (ClusterIP) and <name>-models (ClusterIP, one proxy per Gateway); it never deletes any.")
}

// addFleetReadMinter keeps the fleet-read token a parent installation reads this fleet with in secret, when
// set. Its client is uncached: the operator may read that one Secret, never list Secrets.
func addFleetReadMinter(mgr ctrl.Manager, secret, namespace string) error {
	if secret == "" {
		return nil
	}
	c, err := client.New(mgr.GetConfig(), client.Options{Scheme: mgr.GetScheme()})
	if err != nil {
		return fmt.Errorf("fleet-read token client: %w", err)
	}
	minter := &dashboard.FleetReadMinter{Client: c, Namespace: namespace, Secret: secret, Now: time.Now}
	if err := mgr.Add(minter); err != nil {
		return fmt.Errorf("failed to add the fleet-read token minter: %w", err)
	}
	return nil
}

// addIdpInstalls runs the Envoy Gateway, cert-manager and external-dns installer under profile platform (never
// hardened), so a value turned off still removes its HelmRelease. It needs the operator's fullname, which names
// its objects.
func addIdpInstalls(mgr ctrl.Manager, o *options, namespace string) {
	fullname := os.Getenv("OPERATOR_DEPLOYMENT_NAME")
	if !detect.PlatformProfile(o.profiles) || fullname == "" {
		return
	}
	i := &o.idpInstalls
	i.Client, i.Served = dynamic.NewForConfigOrDie(mgr.GetConfig()), detection.ServedFor(mgr.GetConfig())
	i.Namespace, i.Fullname, i.Log = namespace, fullname, ctrl.Log.WithName("idp-installs")
	if err := mgr.Add(i); err != nil {
		setupLog.Error(err, "Failed to add the platform installs")
		os.Exit(1)
	}
}

// addIdpMembers writes the member issuers ConfigMap under profile platform (never hardened) while the Evidence
// Server runs: each environment's produced cluster and this one, the host of its namespace environments.
func addIdpMembers(mgr ctrl.Manager, o *options, namespace, clusterID string, evidenceURL func() string) {
	fullname := os.Getenv("OPERATOR_DEPLOYMENT_NAME")
	if !detect.PlatformProfile(o.profiles) || fullname == "" || evidenceURL == nil {
		return
	}
	hc := &http.Client{Timeout: 10 * time.Second}
	m := &idpinstalls.Members{
		Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Namespace: namespace, Fullname: fullname, OwnUID: clusterID,
		Log: ctrl.Log.WithName("idp-members"), OwnIssuer: ownIssuer(mgr.GetConfig()), OwnCA: ownCA(mgr.GetConfig()),
		Provisioned: func(ctx context.Context) ([]fleet.RawProvisioning, string) {
			url := evidenceURL()
			if url == "" {
				return nil, "the Evidence Server is off"
			}
			return evidenceingest.ProvisionedReader(hc, url)(ctx)
		}}
	if err := mgr.Add(m); err != nil {
		setupLog.Error(err, "Failed to add the member issuers")
		os.Exit(1)
	}
}

// ownIssuer reads the issuer of this cluster's ServiceAccount tokens from its service account issuer discovery,
// which every ServiceAccount may read.
// ownCA is the certificate authority cfg trusts this cluster's API server
// with, which serves its issuer: nil when none is configured or readable.
func ownCA(cfg *rest.Config) []byte {
	if len(cfg.CAData) > 0 || cfg.CAFile == "" {
		return cfg.CAData
	}
	b, _ := os.ReadFile(cfg.CAFile)
	return b
}

func ownIssuer(cfg *rest.Config) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		dc, err := discovery.NewDiscoveryClientForConfig(cfg)
		if err != nil {
			return "", err
		}
		raw, err := dc.RESTClient().Get().AbsPath("/.well-known/openid-configuration").DoRaw(ctx)
		if err != nil {
			return "", fmt.Errorf("this cluster's issuer: %w", err)
		}
		var doc struct {
			Issuer string `json:"issuer"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return "", fmt.Errorf("this cluster's issuer: %w", err)
		}
		return doc.Issuer, nil
	}
}

// adapterOptions are the provider adapter flags (profile platform).
type adapterOptions struct {
	auto                  bool
	image, records, trust string
	providerRepos         []string
	resources             component.Resources
	// hubPublicURL and hubPublicCA are what a member environment dials the
	// hub at and the ConfigMap it reads the hub's CAs from there.
	hubPublicURL, hubPublicCA string
	// memberRecorderKey and memberEvidenceTrust name the Secrets the
	// organization provisions next to each produced cluster for its own
	// provider adapter.
	memberRecorderKey, memberEvidenceTrust string
	// hubEvidenceURL and hubEvidenceTrust are where a produced cluster reads
	// this hub's Evidence Server and the Secret the organization provisions
	// next to it with the hub adapter's trust.
	hubEvidenceURL, hubEvidenceTrust string
}

func bindAdapterFlags(fs *flag.FlagSet, a *adapterOptions) {
	fs.BoolVar(&a.auto, "crossplane-adapter-auto", false,
		"Profile platform: run the Crossplane provider adapter Deployment only while "+
			"apiextensions.crossplane.io/v1 is served, the Evidence Server runs and the delivery recorder has "+
			"published its identity. Off removes the Deployment, never an XR.")
	fs.StringVar(&a.image, "crossplane-adapter-image", "",
		"The delivery image the adapter runs (/crossplane-adapter). Required with --crossplane-adapter-auto.")
	fs.StringVar(&a.records, "crossplane-adapter-records-repository", "",
		"The repository the delivery recorder pushes provision intents to. Required with --crossplane-adapter-auto.")
	fs.StringVar(&a.trust, "crossplane-adapter-recorder-trust", "",
		"namespace/name of the ConfigMap the delivery recorder publishes its identity in. "+
			"Required with --crossplane-adapter-auto.")
	flagx.List(fs, &a.providerRepos, "crossplane-adapter-provider-repositories",
		"Comma-separated provider repositories the adapter's key may report ResourceProvisioned on; "+
			"empty is the installation registry.")
	bindResourceFlags(fs, &a.resources, "crossplane-adapter", "Crossplane provider adapter")
	fs.StringVar(&a.hubPublicURL, "hub-public-url", "",
		"With --crossplane-adapter-auto: the https:// URL a cluster an environment offering produces dials this hub at, "+
			"written to the EnvironmentConfig pacto-member-baseline the composition reads.")
	fs.StringVar(&a.hubPublicCA, "hub-public-ca-configmap", "",
		"With --crossplane-adapter-auto: the name of the ConfigMap holding ca.crt for --hub-public-url that the "+
			"organization provisions in a produced cluster; empty means the hub's certificate chains to a public CA.")
	fs.StringVar(&a.memberRecorderKey, "hub-member-recorder-key-secret", "",
		"With --crossplane-adapter-auto: the name of the Secret (key key.pem, a PKCS#8 PEM Ed25519 key) the "+
			"organization provisions next to each produced cluster for its member recorder; the operator publishes its "+
			"public half in pacto-member-baseline. Empty means a produced cluster provisions nothing.")
	fs.StringVar(&a.memberEvidenceTrust, "hub-member-evidence-trust-secret", "",
		"With --crossplane-adapter-auto: the name of the Secret of trusted producer public keys the organization "+
			"provisions next to each produced cluster for its member Evidence Server.")
	fs.StringVar(&a.hubEvidenceURL, "hub-evidence-url", "",
		"With --crossplane-adapter-auto: the URL a cluster an environment offering produces reads this hub's Evidence "+
			"Server at; its promoter fills a part's needs from the hub's signed provisioning reports there, each "+
			"verified under --hub-evidence-trust-secret. Needs that flag too.")
	fs.StringVar(&a.hubEvidenceTrust, "hub-evidence-trust-secret", "",
		"With --crossplane-adapter-auto: the name of the Secret the organization provisions next to each produced "+
			"cluster holding the hub provider adapter's trust (trust.yaml and the key it names, as "+
			"<release>-evidence-managed-trust holds them).")
}

// evidenceComponents are the Evidence Server's gate and URL (evidenceGate) and the provider adapter (newAdapter).
func evidenceComponents(mgr ctrl.Manager, o *options, namespace string, ident kubecluster.Identity,
	kc authn.Keychain) (*evidence.Gate, *adapterworkload.Adapter, func() string, error) {
	gate, url, err := evidenceGate(mgr, o, namespace, ident, kc)
	if err != nil {
		return nil, nil, nil, err
	}
	adapter, err := newAdapter(mgr, o)
	return gate, adapter, url, err
}

// newAdapter is the provider adapter under --crossplane-adapter-auto, else an Off one that removes its Deployment
// (nil with no OPERATOR_DEPLOYMENT_NAME). It needs the operator's fullname (OPERATOR_DEPLOYMENT_NAME), which names
// its objects.
func newAdapter(mgr ctrl.Manager, o *options) (*adapterworkload.Adapter, error) {
	a := o.adapter
	fullname := os.Getenv("OPERATOR_DEPLOYMENT_NAME")
	switch {
	case !a.auto && fullname != "":
		// Off still removes the Deployment an earlier configuration applied.
		return &adapterworkload.Adapter{Fullname: fullname, Off: true}, nil
	case !a.auto:
		return nil, nil
	}
	ns, name, ok := strings.Cut(a.trust, "/")
	trust := ""
	if ok {
		trust = a.trust
	}
	if err := (component.Workload{Name: "crossplane adapter", Enabler: "--crossplane-adapter-auto", Image: a.image,
		Resources: a.resources, Requires: []component.Input{{Name: "--crossplane-adapter-image", Value: a.image},
			{Name: "--crossplane-adapter-records-repository", Value: a.records},
			{Name: "--crossplane-adapter-recorder-trust", Value: trust}, {Name: "OPERATOR_DEPLOYMENT_NAME", Value: fullname}},
	}).Validate(); err != nil {
		return nil, err
	}
	return &adapterworkload.Adapter{Fullname: fullname, Image: a.image, RecordsRepository: a.records,
		RecorderTrust: client.ObjectKey{Namespace: ns, Name: name}, Registry: o.registry,
		ProviderRepos: a.providerRepos,
		Served:        detection.ServedFor(mgr.GetConfig()), Resources: a.resources, Baseline: memberBaseline(o),
		KeyAlgorithm: o.installKeyAlgorithm, ApproverPolicy: o.deliveryPolicyConfigMap, Budget: o.blocks.Budget}, nil
}

// memberBaseline is what a cluster an environment offering produces reads
// to install its member Pacto: names and public values only. The pull
// Secret is named as the organization provisions it there, without the
// hub's namespace. The policy signers are public keys, carried with the
// policy so the member verifies the same policy: the member chart refuses a
// policy without them. ownerCheck fails startup on a signers file that
// cannot be read, so the read error is not repeated here.
func memberBaseline(o *options) *adapterworkload.MemberBaseline {
	_, pull, _ := strings.Cut(o.registryPullSecret, "/")
	var signers []byte
	if o.publishersPolicy != "" {
		signers, _ = os.ReadFile(o.policySigners)
	}
	return &adapterworkload.MemberBaseline{HubURL: o.adapter.hubPublicURL, Registry: o.registry,
		CAConfigMap: o.adapter.hubPublicCA, ChartVersion: o.chartVersion, RegistryPullSecret: pull,
		PublishersRegistry: o.publishersRegistry, PublishersDefaultBranch: o.publishersBranch,
		PublishersPolicy: o.publishersPolicy, PublishersPolicySigners: string(signers), TrustedRoot: o.trustedRoot != "",
		RecorderKeySecret: o.adapter.memberRecorderKey, EvidenceTrustSecret: o.adapter.memberEvidenceTrust,
		HubEvidenceURL: o.adapter.hubEvidenceURL, HubEvidenceTrustSecret: o.adapter.hubEvidenceTrust}
}

// evidenceGate is the Evidence Server's gate under --evidence-server-auto (nil otherwise) and the URL the
// dashboard and the target snapshot read on every use: constant with --enable-evidence-server, the gate's
// while it is on, empty otherwise. The gate probes the target snapshot's repository, as the snapshot does.
func evidenceGate(mgr ctrl.Manager, o *options, namespace string, ident kubecluster.Identity,
	kc authn.Keychain) (*evidence.Gate, func() string, error) {
	url := fmt.Sprintf("http://%s.%s.svc:%d", evidence.Name, namespace, evidence.EvidencePort)
	switch {
	case o.enableEvidence:
		return nil, func() string { return url }, nil
	case !o.evidenceAuto:
		return nil, func() string { return "" }, nil
	}
	g := &evidence.Gate{Reader: mgr.GetAPIReader(), Namespace: namespace, TrustSecret: o.evidenceTrustSecret,
		TrustConfigKey: o.evidenceTrustConfigKey, Registry: o.registry,
		Subjects: append(slices.Clone(o.evidenceSubjects), o.evidenceSubjectPrefixes...), LastPush: lastPush.Load, URL: url,
		FirstPush: firstPush}
	if o.registry != "" {
		probe, err := targetsnapshot.ReferrersProbe(targetsnapshot.Config{Registry: o.registry, ClusterID: ident.ID,
			Keychain: kc, Insecure: oci.EnvInsecureRegistries()})
		if err != nil {
			return nil, nil, err
		}
		g.Probe = probe
	}
	return g, g.EvidenceURL, nil
}

// addNodeAgent validates the node agent configuration and registers its reconciler.
func addNodeAgent(mgr ctrl.Manager, o *options, namespace string) error {
	nodeAgentCfg := nodeagent.Config{
		Enabled:           o.enableNodeAgent,
		Image:             cmp.Or(o.nodeAgentImage, dashboardImage), // the runtime image runs `pacto agent`
		Namespace:         o.nodeAgentNamespace,
		OperatorNamespace: namespace,
		PublishInterval:   o.nodeAgentPublishInterval,
		Resources:         o.nodeAgentResources,
		ImagePullSecrets:  o.imagePullSecrets,
	}
	if err := nodeAgentCfg.Validate(); err != nil {
		return fmt.Errorf("invalid node agent configuration: %w", err)
	}
	// Observations nobody merges, or merges from elsewhere, are a silent
	// misconfiguration worth a loud line.
	if o.enableNodeAgent && !o.enableKernelEvidence {
		setupLog.Info("Node agent enabled without --enable-kernel-evidence: its observations are published " +
			"but never merged into compliance evidence")
	}
	if o.enableNodeAgent && o.kernelEvidenceNamespace != o.nodeAgentNamespace {
		setupLog.Info("Kernel evidence is read from a namespace the managed node agent does not publish to",
			"kernelEvidenceNamespace", o.kernelEvidenceNamespace, "nodeAgentNamespace", o.nodeAgentNamespace)
	}
	if err := mgr.Add(&nodeagent.Reconciler{
		Client:    mgr.GetClient(),
		APIReader: mgr.GetAPIReader(),
		Scheme:    mgr.GetScheme(),
		Config:    nodeAgentCfg,
		Recorder:  eventRecorder(mgr, o, "pacto-node-agent"),
	}); err != nil {
		return fmt.Errorf("failed to add node agent reconciler: %w", err)
	}
	return nil
}

// The --dashboard-index modes.
const (
	dashboardIndexAuto = "auto"
	dashboardIndexNone = "none"
)

// dashboardIndex is the organization index the managed dashboard reads: the installation's own, written
// from --registry, when mode is auto. It never comes from the detection ConfigMap, which a third party
// could forge to choose the host that receives the dashboard's registry credentials.
func dashboardIndex(mode string, inst *detect.Installation) string {
	if mode != dashboardIndexAuto || inst == nil {
		return ""
	}
	return inst.Index
}

// addPublishers runs the linker, the target snapshot publisher and, with --hub-url, the member link (both
// signing with the one installation key). It returns the installation block detection advertises on every
// install, whose registry fields need --registry, and the inferred-offering publisher's advertisement, nil
// when that publisher does not run.
func addPublishers(mgr ctrl.Manager, o *options, namespace string, ident kubecluster.Identity,
	evidenceURL func() string, kc, loaderKC authn.Keychain,
	rec *controller.PactoReconciler) (*detect.Installation, func() *detect.OfferingsAd, error) {
	linked, err := addLinker(mgr, o, namespace, ident.ID, kc, loaderKC, rec)
	if err == nil {
		err = addSettings(mgr, o, namespace, os.Getenv("OPERATOR_DEPLOYMENT_NAME"), kc)
	}
	if err == nil {
		err = addAgentAccess(mgr, o, namespace, os.Getenv("OPERATOR_DEPLOYMENT_NAME"), kc)
	}
	if err == nil {
		err = addAdoptions(mgr, o, namespace, os.Getenv("OPERATOR_DEPLOYMENT_NAME"), kc)
	}
	if err != nil {
		return nil, nil, err
	}
	inst := &detect.Installation{Profile: o.profiles, Namespace: namespace, ChartVersion: o.chartVersion,
		Member:  o.hubURL != "",
		Allowed: allowedAd(o.allowed), Blocks: &o.blocks, ScanMaxAge: o.scanMaxAge}
	// The publisher starts after setup, so it reads intake as addIntake left it: nil while requests are off.
	// The intake wakes it when the approver issuers change, so a new issuer reaches the join block at once.
	var intake *member.Intake
	wake := make(chan struct{}, 1)
	key, offerings, err := addTargetSnapshot(mgr, o, namespace, ident, evidenceURL, kc, inst, linked,
		func() *core.JoinRequests { return intake.JoinRequests() }, wake)
	if err != nil {
		return nil, nil, err
	}
	if intake, err = addIntake(mgr, o, ident, key, kc, wake); err != nil {
		return nil, nil, err
	}
	if err := addChangeRecorder(mgr, o, namespace, ident, key, kc); err != nil {
		return nil, nil, err
	}
	return inst, offerings, addMember(mgr, o, ident, key)
}

// addChangeRecorder serves the change recorder webhook when --change-recorder-cert-dir is set: every write it is
// sent outside Pacto's own controllers becomes an outside-plan record on this cluster's stream in
// <registry>/pacto-targets, signed with the installation key, so a member's records reach the hub through the
// registry as its other records do.
func addChangeRecorder(mgr ctrl.Manager, o *options, namespace string, ident kubecluster.Identity, key crypto.Signer,
	kc authn.Keychain) error {
	if o.changeRecorderCertDir == "" {
		return nil
	}
	if key == nil {
		return errors.New("--change-recorder-cert-dir needs --registry: its records sit in <registry>/pacto-targets")
	}
	repo, err := ocireferrer.Open(oci.InstallationRepository(o.registry, oci.TargetsRepository), ocireferrer.Options{
		Keychain: kc, Insecure: oci.EnvInsecureRegistries(), Scope: oci.NewPushScope(o.registry)})
	if err != nil {
		return fmt.Errorf("the change recorder repository: %w", err)
	}
	md, err := metadata.NewForConfig(mgr.GetConfig())
	if err != nil {
		return err
	}
	kp, _ := signing.FromPrivateKey(key) // an Ed25519 or ML-DSA key always loads
	rec := &changerecorder.Recorder{Cluster: ident.ID, ClusterName: ident.Name, Signer: signing.Keyed(kp, ""),
		Push: changerecorder.PushTo(repo), Reader: mgr.GetAPIReader(), Namespace: namespace,
		Deployment: os.Getenv("OPERATOR_DEPLOYMENT_NAME"), Own: o.changeRecorderOwn,
		Metadata: md, Mapper: mgr.GetRESTMapper(),
		Now: time.Now, Log: ctrl.Log.WithName("change-recorder")}
	mgr.GetWebhookServer().Register(changerecorder.Path, &webhook.Admission{Handler: rec})
	setupLog.Info("The change recorder is on", "cluster", ident.ID, "path", changerecorder.Path)
	return mgr.Add(rec)
}

// addSettings reconciles the signed settings declaration in <registry>/pacto-settings into the operator's
// <deployment>-settings ConfigMap when --registry is set and the operator runs inside the chart (deployment is
// OPERATOR_DEPLOYMENT_NAME), and pushes the applied values to <registry>/pacto-settings-values. Each declaration
// verifies under the approver signers of --delivery-policy-configmap; without it none does, so nothing is applied.
func addSettings(mgr ctrl.Manager, o *options, namespace, deployment string, kc authn.Keychain) error {
	if o.registry == "" || deployment == "" {
		return nil
	}
	repo, err := ocireferrer.Open(oci.InstallationRepository(o.registry, oci.SettingsRepository),
		ocireferrer.Options{Keychain: kc, Insecure: oci.EnvInsecureRegistries()})
	if err != nil {
		return fmt.Errorf("the settings repository: %w", err)
	}
	r := &settings.Reconciler{Reader: mgr.GetAPIReader(), Writer: mgr.GetClient(), Namespace: namespace,
		Deployment: deployment, Newest: settings.Newest(repo), Registry: o.registry,
		Level: strings.Join(o.profiles[:min(1, len(o.profiles))], "")} // the level is the first profile, "" before parsing
	if ns, name, ok := strings.Cut(o.deliveryPolicyConfigMap, "/"); ok {
		r.Policy = member.ClassPolicyFrom(mgr.GetAPIReader(), types.NamespacedName{Namespace: ns, Name: name})
	}
	// The applied values go to the one repository a GitOps tool that applies Pacto's release reads.
	values := oci.InstallationRepository(o.registry, oci.SettingsValuesRepository)
	valuesRepo, err := ocireferrer.Open(values, ocireferrer.Options{Keychain: kc, Insecure: oci.EnvInsecureRegistries(),
		Scope: oci.NewPushScope("", values)})
	if err != nil {
		return fmt.Errorf("the settings values repository: %w", err)
	}
	r.PushValues = settings.PushValues(valuesRepo)
	return mgr.Add(r)
}

// addAgentAccess binds the agent identities the signed agent-access grant in <registry>/pacto-agent-access
// names to the chart's read-only ClusterRole <deployment>-agent-read when --registry is set, the operator runs
// inside the chart, writes and watches the whole cluster (profile observe and a namespace scope bind nothing).
// Each grant verifies under the approver signers of --delivery-policy-configmap; without it none does.
func addAgentAccess(mgr ctrl.Manager, o *options, namespace, deployment string, kc authn.Keychain) error {
	if o.registry == "" || deployment == "" || o.readOnly() || len(o.namespaces) > 0 {
		return nil
	}
	repo, err := ocireferrer.Open(oci.InstallationRepository(o.registry, oci.AgentAccessRepository),
		ocireferrer.Options{Keychain: kc, Insecure: oci.EnvInsecureRegistries()})
	if err != nil {
		return fmt.Errorf("the agent-access repository: %w", err)
	}
	r := &agentaccess.Reconciler{Reader: mgr.GetAPIReader(), Writer: mgr.GetClient(), Namespace: namespace,
		Deployment: deployment, Newest: settings.NewestOf(repo, core.AgentAccessTagPrefix)}
	if ns, name, ok := strings.Cut(o.deliveryPolicyConfigMap, "/"); ok {
		r.Policy = member.ClassPolicyFrom(mgr.GetAPIReader(), types.NamespacedName{Namespace: ns, Name: name})
	}
	return mgr.Add(r)
}

// addAdoptions applies the signed adoption declarations in <registry>/pacto-adoptions to the annotations of the
// Applications, Kustomizations and HelmReleases they name, when --registry is set, the operator runs inside the
// chart, writes and watches the whole cluster (the chart grants patch on those kinds only then). Each declaration
// verifies under the approver signers of --delivery-policy-configmap; without it none does, so nothing applies.
func addAdoptions(mgr ctrl.Manager, o *options, namespace, deployment string, kc authn.Keychain) error {
	if o.registry == "" || deployment == "" || o.readOnly() || len(o.namespaces) > 0 {
		return nil
	}
	repo, err := ocireferrer.Open(oci.InstallationRepository(o.registry, oci.AdoptionsRepository),
		ocireferrer.Options{Keychain: kc, Insecure: oci.EnvInsecureRegistries()})
	if err != nil {
		return fmt.Errorf("the adoptions repository: %w", err)
	}
	r := &adoptdecl.Reconciler{Reader: mgr.GetAPIReader(), Writer: mgr.GetClient(), Namespace: namespace,
		Deployment: deployment,
		Tags: func(ctx context.Context) ([]string, error) {
			tags, err := ocireferrer.Tags(ctx, repo, "")
			if ocireferrer.RepositoryNotFound(err) {
				return nil, nil
			}
			return tags, err
		},
		Fetch: func(ctx context.Context, tag string) ([]byte, string, error) {
			return settings.FetchDeclaration(ctx, repo, tag)
		}}
	if ns, name, ok := strings.Cut(o.deliveryPolicyConfigMap, "/"); ok {
		r.Policy = member.ClassPolicyFrom(mgr.GetAPIReader(), types.NamespacedName{Namespace: ns, Name: name})
	}
	return mgr.Add(r)
}

// allowedAd is the advertisement of the installation's lists: names only, nil when none was given.
func allowedAd(l *pvalidation.AllowedLists) *detect.AllowedAd {
	if l == nil {
		return nil
	}
	return &detect.AllowedAd{Domains: l.Domains, Issuers: l.Issuers, IdentityProviders: l.IdentityProviders,
		Models: l.Models, StorageLocations: l.StorageLocations}
}

// addIntake takes member requests when --member-requests is set: it opens <registry>/pacto-targets through
// the push scope and signs its outcomes with the installation key the hub already trusts. It returns the
// intake, nil while requests are off.
func addIntake(mgr ctrl.Manager, o *options, ident kubecluster.Identity, key crypto.Signer,
	kc authn.Keychain, issuersChanged chan<- struct{}) (*member.Intake, error) {
	if !o.memberRequests || o.readOnly() {
		// Profile observe: the intake writes Operations in the namespaces it serves.
		return nil, nil
	}
	if key == nil {
		return nil, errors.New("--member-requests needs --registry: " +
			"requests and their outcomes sit in <registry>/pacto-targets")
	}
	ns, name, ok := strings.Cut(o.deliveryPolicyConfigMap, "/")
	if !ok {
		return nil, errors.New("--member-requests needs --delivery-policy-configmap as namespace/name")
	}
	repo, err := ocireferrer.Open(oci.InstallationRepository(o.registry, oci.TargetsRepository), ocireferrer.Options{
		Keychain: kc, Insecure: oci.EnvInsecureRegistries(), Scope: oci.NewPushScope(o.registry)})
	if err != nil {
		return nil, fmt.Errorf("the member request repository: %w", err)
	}
	kp, _ := signing.FromPrivateKey(key) // an Ed25519 or ML-DSA key always loads
	setupLog.Info("Member requests are on", "cluster", ident.ID)
	in := &member.Intake{Reader: mgr.GetAPIReader(), Writer: mgr.GetClient(), Records: &deliveryrecord.Reader{},
		Repo: repo, Signer: signing.Keyed(kp, ""), Key: key,
		ClusterID: ident.ID, ClusterName: ident.Name, NameSource: ident.NameSource,
		WhoAmI: member.SelfActor(mgr.GetClient()), Review: member.MayPropose(mgr.GetClient()),
		Policy: member.ClassPolicyFrom(mgr.GetAPIReader(), types.NamespacedName{Namespace: ns, Name: name}),
		Allow: core.RequestAllowlist{Services: o.memberAllowServices,
			Namespaces: o.memberAllowNamespaces, Environments: o.memberAllowEnvironments},
		Observed: o.namespaces, PlacementsNamespace: ns, RecordedTTL: o.recordedTTL,
		Now: time.Now, Interval: 30 * time.Second, IssuersChanged: issuersChanged,
		Log: ctrl.Log.WithName("member-requests")}
	return in, mgr.Add(in)
}

// addMember makes this cluster a member when --hub-url is set: the elected leader dials the hub and answers
// its reviews with this cluster's SelfSubjectReview and SubjectAccessReview. It needs --registry (the
// installation key the hub approved) and the cluster id, and stops the operator at start without them.
func addMember(mgr ctrl.Manager, o *options, ident kubecluster.Identity, key crypto.Signer) error {
	if o.hubURL == "" {
		return nil
	}
	if o.registry == "" {
		return errors.New("--hub-url needs --registry: a member is a cluster that joined the hub through the registry")
	}
	rv := &member.Reviewer{Own: mgr.GetConfig(), Client: mgr.GetClient(), Now: time.Now,
		NewClient: func(c *rest.Config) (client.Client, error) {
			return client.New(c, client.Options{Scheme: mgr.GetScheme()})
		}}
	link, err := member.New(o.hubURL, o.hubCAFile, ident, key, rv)
	if err != nil {
		return err
	}
	setupLog.Info("This cluster is a member: dialling the hub", "hub", o.hubURL, "cluster", ident.ID)
	return mgr.Add(link)
}

// addLinker runs the linker when the operator runs inside the chart: it links every workload no Pacto
// targets to the published contract it runs and judges it through rec on a Pacto that is never stored.
// It returns the linker's last result for the target snapshot, nil when it is off.
func addLinker(mgr ctrl.Manager, o *options, namespace, clusterID string, kc, loaderKC authn.Keychain,
	rec *controller.PactoReconciler) (func() core.LinkedTargets, error) {
	l, err := linker.ForOperator(linker.Config{DeploymentName: os.Getenv("OPERATOR_DEPLOYMENT_NAME"), Namespace: namespace,
		Cluster: clusterID, Registry: o.registry, Watched: o.namespaces, Keychain: kc, LoaderKeychain: loaderKC,
		Insecure: oci.EnvInsecureRegistries(), Reader: mgr.GetAPIReader(), Writer: mgr.GetClient()})
	if err != nil || l == nil {
		return nil, err
	}
	// An annotation naming a repository outside the organization index is loaded with no credentials,
	// so writing a Deployment never borrows the operator's registry access.
	rec.Linked = l.Siblings
	anonymous := *rec
	anonymous.Loader = loader.New(loader.WithKeychain(authn.NewMultiKeychain()))
	l.Evaluate, l.EvaluateAnonymous = rec.EvaluateDetached, anonymous.EvaluateDetached
	return l.Current, mgr.Add(l)
}

// lastPush is the target snapshot publisher's last attempt, which detection advertises; pushed wakes
// detection after each attempt, so it is advertised at once rather than on the next detection round.
var (
	lastPush atomic.Pointer[detect.PushResult]
	pushed   = make(chan struct{}, 1)
	// lastDetected is the detector's last Result (Detector.Last), which the
	// inferred publisher reads in process; nil when detection is off.
	lastDetected func() *detect.Result
)

// recordPush stores a publish attempt and wakes detection without ever blocking the publisher.
func recordPush(r detect.PushResult) {
	lastPush.Store(&r)
	select {
	case pushed <- struct{}{}:
	default:
	}
}

// firstPush is closed by the target snapshot publisher's first attempt, so the evidence gate checks then.
var firstPush, closeFirstPush = func() (<-chan struct{}, func()) {
	c := make(chan struct{})
	var once sync.Once
	return c, func() { once.Do(func() { close(c) }) }
}()

// addTargetSnapshot runs the target snapshot publisher when --registry is set: it ensures the installation
// key, then publishes <registry>/pacto-targets:cluster-<uid> and the inferred contracts under
// <registry>/pacto-inferred on the elected leader. It fills the registry fields of inst, the installation
// detection advertises, and leaves them empty without --registry. It returns the installation key, nil
// without --registry, and the inferred-offering publisher's advertisement, nil when it does not run. A member
// (--hub-url) publishes no inferred contracts: its hub does, from the merged snapshot. Any missing piece stops
// the operator at start with its reason.
func addTargetSnapshot(mgr ctrl.Manager, o *options, namespace string, ident kubecluster.Identity,
	evidenceURL func() string, kc authn.Keychain, inst *detect.Installation,
	linked func() core.LinkedTargets, requests func() *core.JoinRequests, wake <-chan struct{},
) (crypto.Signer, func() *detect.OfferingsAd, error) {
	if o.registry == "" {
		setupLog.Info("Target snapshot and inferred contracts are off: set the registry value")
		return nil, nil, nil
	}
	deploy := os.Getenv("OPERATOR_DEPLOYMENT_NAME")
	if deploy == "" {
		return nil, nil, fmt.Errorf("--registry needs OPERATOR_DEPLOYMENT_NAME: " +
			"the installation key Secret is named after the operator Deployment")
	}
	key, err := installkey.Ensure(context.Background(), mgr.GetAPIReader(), mgr.GetClient(), namespace,
		installkey.SecretName(deploy), o.installKeyAlgorithm)
	if err != nil {
		return nil, nil, err
	}
	recorderKey, err := readRecorderKey(o.recorderTrustFile)
	if err != nil {
		return nil, nil, err
	}
	declared, err := declscope.Parse(o.adoptionGateSelector, o.adoptionGateNamespaceSelector)
	if err != nil {
		return nil, nil, err
	}
	pub, err := targetsnapshot.ForOperator(targetsnapshot.Config{Registry: o.registry, ClusterID: ident.ID,
		ClusterName: ident.Name, ClusterNameSource: ident.NameSource,
		Namespace: namespace, ServiceAccount: os.Getenv("OPERATOR_SERVICE_ACCOUNT"), EvidenceURL: evidenceURL,
		Watched: o.namespaces, Key: key, Keychain: kc, Insecure: oci.EnvInsecureRegistries(), Reader: mgr.GetAPIReader(),
		OnPush:      func(r detect.PushResult) { recordPush(r); closeFirstPush() },
		OwnerPolicy: readOwnerPolicy(o.ownerPolicy),
		Linked:      linked, Requests: requests, RecorderKey: recorderKey, StreamsRepository: o.memberStreamsRepository,
		Scope: declared, Wake: wake,
		Judge: judgeWith(mgr.GetAPIReader()), FluxGate: o.fluxGateState(), Refresher: refresher(mgr, o),
		// ponytail: the dashboard's delivery namespace, else the default; a
		// delivery namespace set only on delivery.namespace carries no ladder.
		DeliveryNamespace: cmp.Or(o.dashboardDeliveryNS, core.PolicyNamespace)})
	if err != nil {
		return nil, nil, err
	}
	if err := addInferred(mgr, o, key, kc); err != nil {
		return nil, nil, err
	}
	offerings, err := addOfferings(mgr, o, ident.ID, key, kc)
	if err != nil {
		return nil, nil, err
	}
	inst.Registry = o.registry
	inst.Targets = oci.InstallationRepository(o.registry, oci.TargetsRepository)
	inst.Index = oci.InstallationRepository(o.registry, oci.IndexRepository)
	inst.Inferred = oci.InstallationRepository(o.registry, oci.InferredRepository)
	inst.Pushes = credentials.InstallationPrefixes(o.registry, o.registryPushPrefixes)
	inst.SnapshotKey, inst.SnapshotKeyID = installkey.PublicKeyBase64(key), signing.Hint(key.Public())
	setupLog.Info("Target snapshot is on", "repository", inst.Targets,
		"snapshotKeyID", inst.SnapshotKeyID, "snapshotKey", inst.SnapshotKey)
	return key, offerings, mgr.Add(pub)
}

// addOfferings publishes each Crossplane XRD as an inferred offering under
// <registry>/pacto-inferred/crossplane-<clusterID>/services, signed with the installation key, on the elected
// leader. It runs on a cluster-wide operator with --crossplane-offerings, members included (each cluster
// writes its own repository), and asks on every tick whether Crossplane is served. It returns the
// publisher's advertisement, nil when it does not run.
func addOfferings(mgr ctrl.Manager, o *options, clusterID string, key crypto.Signer,
	kc authn.Keychain) (func() *detect.OfferingsAd, error) {
	if !o.crossplaneOfferings {
		return nil, nil
	}
	dyn, err := dynamic.NewForConfig(mgr.GetConfig())
	if err != nil {
		return nil, err
	}
	p, err := offeringpublish.ForOperator(offeringpublish.Config{Registry: o.registry, ClusterID: clusterID, Key: key,
		Keychain: kc, Insecure: oci.EnvInsecureRegistries(), Dynamic: dyn, Served: detection.ServedFor(mgr.GetConfig()),
		Watched: o.namespaces, Pacto: version})
	if err != nil || p == nil {
		return nil, err
	}
	return p.Advertisement, mgr.Add(p)
}

// addInferred publishes the inferred contracts of the externals the Pactos name, signed with the installation
// key, under <registry>/pacto-inferred: the same push scope, on the elected leader. A member publishes none.
func addInferred(mgr ctrl.Manager, o *options, key crypto.Signer, kc authn.Keychain) error {
	if o.hubURL != "" {
		setupLog.Info("Inferred contracts are off on a member: its hub publishes them")
		return nil
	}
	inferred, err := inferredpublish.ForOperator(inferredpublish.Config{Registry: o.registry, Key: key, Keychain: kc,
		Insecure: oci.EnvInsecureRegistries(), Reader: mgr.GetAPIReader(), Watched: o.namespaces, Pacto: version,
		Detected: lastDetected})
	if err != nil {
		return err
	}
	return mgr.Add(inferred)
}

// readRecorderKey reads the recorder's one-key trust config once at start (--recorder-trust-file, the chart's
// pin signer): the join block names that key and a reader scopes it to the listed streams, so its own streams
// are dropped. Empty names none; a file that does not read, parse or hold exactly one key stops the operator.
func readRecorderKey(path string) (*core.TrustedKey, error) {
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("--recorder-trust-file: %w", err)
	}
	t, err := core.ParseTrust(raw)
	if err != nil {
		return nil, fmt.Errorf("--recorder-trust-file: %w", err)
	}
	if len(t.Keys) != 1 {
		return nil, fmt.Errorf("--recorder-trust-file: %s, want the recorder's one", words.Count(len(t.Keys), "key", "keys"))
	}
	k := t.Keys[0]
	k.Streams = nil
	return &k, nil
}

// readOwnerPolicy reads the mounted owner policy once at start: the ConfigMap
// is immutable and content-named, so a chart change rolls the pod. A policy
// that does not read is logged and none is published, so readers see no policy
// (unknown) rather than an empty one.
func readOwnerPolicy(path string) *core.OwnerPolicy {
	if path == "" {
		return nil
	}
	p, why := core.ReadOwnerPolicy(path)
	if p == nil {
		setupLog.Error(errors.New(why), "The owner policy is not published")
	}
	return p
}

// ownerCheck is what OwnerVerified judges a running bundle's owner change
// with: the mounted owner policy, the trusted root (--trusted-root, else
// public-good Sigstore through TUF), the publisher rule derived from
// --publishers-registry and a registry client with each Pacto's pull
// credentials. A trusted root file that cannot be read fails startup.
func ownerCheck(o *options, ld *loader.Loader) (*controller.OwnerCheck, error) {
	fetch := func() (root.TrustedMaterial, error) { return signing.PublicGoodRootReadOnly(tuf.DefaultMirror) }
	if o.trustedRoot != "" {
		raw, err := os.ReadFile(o.trustedRoot)
		if err != nil {
			return nil, err
		}
		tr, err := root.NewTrustedRootFromJSON(raw)
		if err != nil {
			return nil, fmt.Errorf("--trusted-root: %w", err)
		}
		fetch = func() (root.TrustedMaterial, error) { return tr, nil }
	}
	oc := &controller.OwnerCheck{Root: hourlyRoot(fetch), Now: time.Now,
		PolicyFrom: "no owner policy is mounted (the chart's declare block is empty)",
		Registry: func(auth *authn.AuthConfig) publish.Registry {
			return publish.NewClient(ld.Keychain(auth), oci.EnvInsecureRegistries()...)
		}}
	if o.ownerPolicy != "" {
		oc.Policy, oc.PolicyFrom = core.ReadOwnerPolicy(o.ownerPolicy)
	}
	pubs := core.PublisherConfig{Registry: o.publishersRegistry, DefaultBranch: o.publishersBranch}
	if rule, why := pubs.Rule(); why == "" {
		oc.Rules = []core.PublisherRule{rule}
	}
	if o.publishersPolicy != "" {
		raw, err := os.ReadFile(o.policySigners)
		if err != nil {
			return nil, fmt.Errorf("--publishers-policy-signers: %w", err)
		}
		verify, err := core.PolicyVerifier(raw, signing.OpenKey)
		if err != nil {
			return nil, fmt.Errorf("--publishers-policy-signers: %w", err)
		}
		reg := func(...string) publish.Registry {
			return publish.NewClient(ld.Keychain(nil), oci.EnvInsecureRegistries()...)
		}
		pubs := &delivery.Publishers{Policy: o.publishersPolicy, PolicyVerify: verify, Reg: reg, Now: time.Now}
		oc.DeliveryPolicy = pubs.VerifiedPolicy
	}
	return oc, nil
}

// hourlyRoot is fetch, its last good root reused for an hour: Sigstore
// rotates keys through TUF. A failed fetch is tried again on the next call.
// ponytail: one mutex around the fetch; owner checks are rare (a new digest
// that changes an owner).
func hourlyRoot(fetch func() (root.TrustedMaterial, error)) func() (root.TrustedMaterial, error) {
	var mu sync.Mutex
	var tm root.TrustedMaterial
	var at time.Time
	return func() (root.TrustedMaterial, error) {
		mu.Lock()
		defer mu.Unlock()
		if tm != nil && time.Since(at) < time.Hour {
			return tm, nil
		}
		got, err := fetch()
		if err != nil {
			return nil, err
		}
		tm, at = got, time.Now()
		return tm, nil
	}
}

// operatorOwnerRef discovers the operator's own Deployment for the ownerReferences of the managed
// components' resources, so ArgoCD displays them in the operator's resource tree. nil when the Deployment
// is not named (OPERATOR_DEPLOYMENT_NAME) or cannot be read.
func operatorOwnerRef(mgr ctrl.Manager, namespace string) *metav1ac.OwnerReferenceApplyConfiguration {
	name := os.Getenv("OPERATOR_DEPLOYMENT_NAME")
	if name == "" {
		return nil
	}
	operatorDeploy := &appsv1.Deployment{}
	key := client.ObjectKey{Namespace: namespace, Name: name}
	if err := mgr.GetAPIReader().Get(context.Background(), key, operatorDeploy); err != nil {
		setupLog.Error(err, "Failed to look up operator Deployment for ownerReference", "deployment", name)
		return nil
	}
	return metav1ac.OwnerReference().
		WithAPIVersion("apps/v1").
		WithKind("Deployment").
		WithName(operatorDeploy.Name).
		WithUID(operatorDeploy.UID)
}

// readClusterIdentity reads the cluster id (the kube-system namespace UID) and
// a display name. A failure is logged and leaves the identity empty: Evidence
// Server reports then carry no cluster.
func readClusterIdentity(mgr ctrl.Manager) kubecluster.Identity {
	dyn, err := dynamic.NewForConfig(mgr.GetConfig())
	if err == nil {
		var ident kubecluster.Identity
		if ident, err = kubecluster.Identify(context.Background(), dyn, ""); err == nil {
			return ident
		}
	}
	setupLog.Info("the cluster id could not be read; Evidence Server reports carry no cluster", "error", err)
	return kubecluster.Identity{}
}

// addStorageMigration rewrites every pacto.trianalab.io object stored as
// v1alpha1 as v1, then drops v1alpha1 from the CRDs' storedVersions. A scoped
// operator cannot list other namespaces, so it leaves that to the documented
// kubectl procedure.
func addStorageMigration(mgr ctrl.Manager, namespaces []string) error {
	if len(namespaces) > 0 {
		setupLog.Info("storage migration: skipped, the operator watches only some namespaces; see the installation guide")
		return nil
	}
	dc, err := discovery.NewDiscoveryClientForConfig(mgr.GetConfig())
	if err != nil {
		return err
	}
	return managerx.AddStorageMigration(mgr, dc, storagemigrate.PactoTargets())
}

// dashboardCheckpoints ensures the key the managed dashboard signs its Audit
// log index checkpoints with, in a Secret of its own so the dashboard never
// holds the installation key, and sets in cfg where the checkpoints are kept
// (<registry>/pacto-audit-index) and that Secret. Unset without a registry,
// a dashboard or OPERATOR_DEPLOYMENT_NAME: the dashboard then rebuilds its
// index on every start.
func dashboardCheckpoints(mgr ctrl.Manager, o *options, namespace string, cfg *dashboard.Config) error {
	deploy := os.Getenv("OPERATOR_DEPLOYMENT_NAME")
	if o.registry == "" || !o.enableDashboard || deploy == "" {
		return nil
	}
	secret := deploy + "-audit-index-key"
	_, err := installkey.Ensure(context.Background(), mgr.GetAPIReader(), mgr.GetClient(), namespace, secret, "")
	if err != nil {
		return fmt.Errorf("the Audit log checkpoint key: %w", err)
	}
	cfg.AuditCheckpoints = oci.InstallationRepository(o.registry, oci.AuditIndexRepository)
	cfg.AuditCheckpointKeySecret = secret
	return nil
}

// secretApprover is who may grant the secret exceptions a contract bundle
// carries: a person the delivery identity policy (--delivery-policy-configmap)
// lets approve, whose keyless signature on the bundle verifies. With no
// policy configured nobody does, so the loader honours no exception.
func secretApprover(r client.Reader, o *options, kc authn.Keychain) func(context.Context, string, string) string {
	var policy func(context.Context) (core.ClassPolicy, error)
	if ns, name, ok := strings.Cut(o.deliveryPolicyConfigMap, "/"); ok {
		policy = member.ClassPolicyFrom(r, types.NamespacedName{Namespace: ns, Name: name})
	}
	return settingsdecl.SecretApprover(publish.NewClient(kc, oci.EnvInsecureRegistries()...), policy)
}
