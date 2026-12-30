package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/positioning"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/internal/fleetsrc"
	"github.com/trianalab/pacto/v5/internal/k8sclient"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/graph"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// dashboardCacheDir is the --cache-dir, else the BundleStore's own, so the
// disk cache the store actually writes is the one detection looks at.
func dashboardCacheDir(flag string, store any) string {
	if cs, ok := store.(oci.CacheLocator); ok && flag == "" {
		return cs.CacheDir()
	}
	return flag
}

func newDashboardCommand(svc *app.Service, v *viper.Viper, version string, d deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dashboard [sources...]",
		Short: "Start the dashboard, where you see, gate and deliver changes",
		Long: positioning.Tagline + " The dashboard is where you see, gate and deliver changes.\n\n" + `Launches an operational dashboard over the fleet snapshot: the same
operational graph the CLI's ` + "`pacto fleet`" + ` commands query, served as a web UI.

It shows the same contracts the CLI manages and the operator verifies: Home
(what needs you and the fleet drawn by domain), Delivery, Offerings, Build,
Metrics, Data sources, the Audit log and Settings.

Each positional argument is a contract source reference:
  - oci://registry/repo  → OCI registry source (can be repeated)
  - ./path/to/dir        → local filesystem source (at most one)

When no arguments are given, sources are auto-detected:
  - local: enabled if pacto.yaml is found in the working directory
  - cache: enabled if the OCI bundle cache (~/.cache/pacto/oci) holds bundles
  - k8s:   enabled if a kubeconfig or in-cluster config resolves
  - oci:   from the positional arguments, the PACTO_DASHBOARD_REPO env var, or
           the status.contract.resolvedRef of the cluster's Pacto resources

When running alongside the Kubernetes operator, OCI repositories are
automatically discovered from the status.contract.resolvedRef fields of Pacto
CRD resources on every refresh. The result combines runtime state from the
operator with contract content from OCI.

Every source contributes to one snapshot, rebuilt in the background, and each
answer carries the as-of time and the completeness of the sources behind it.`,
		Example: `  # Start dashboard with auto-detected sources
  pacto dashboard

  # Start from a specific directory
  pacto dashboard ./services

  # Include OCI repositories
  pacto dashboard oci://ghcr.io/org/order-service oci://ghcr.io/org/payment-service

  # Mix local and OCI sources
  pacto dashboard ./services oci://ghcr.io/org/payment-service

  # Custom port
  pacto dashboard --port 9090

  # Read only some Kubernetes namespaces (default: all namespaces)
  pacto dashboard --namespace payments,ledger`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			host := v.GetString("dashboard.host")
			port := v.GetInt("dashboard.port")
			namespaces := splitNamespaces(v.GetString("dashboard.namespace"))
			noCache := v.GetBool("no-cache")
			corsOrigin := v.GetString("dashboard.cors-origin")
			traces := v.GetStringSlice("dashboard.traces")
			traceSources := v.GetStringSlice("dashboard.trace-sources")
			miraURLs := v.GetStringSlice("dashboard.mira-sources")

			dir, repos, err := parseDashboardArgs(args, v.GetString("dashboard.repo"))
			if err != nil {
				return err
			}

			// Resolve the observation sources before anything is started: a
			// configuration that cannot name its Data Sources unambiguously is a
			// startup error, not something to discover halfway through a snapshot.
			observation, err := observationSources(traces, traceSources)
			if err != nil {
				return err
			}
			backstageURL, backstageToken := v.GetString("dashboard.backstage-url"), os.Getenv(backstageTokenEnv)
			if err := checkSourceURLs(miraURLs, backstageURL, backstageToken); err != nil {
				return err
			}
			openCost, err := parseOpenCost(v.GetStringSlice("dashboard.opencost"))
			if err != nil {
				return err
			}
			externalCatalog := v.GetString("dashboard.external-catalog")
			portal := dashboard.Portal{Name: v.GetString("dashboard.portal-name"), EntityURL: v.GetString("dashboard.portal-entity-url")}
			svc.OwnerPolicyPath = v.GetString("dashboard.owner-policy")
			// Named contexts outside a pod replace the ambient one, as a source
			// and as the sign-in cluster.
			contexts := splitList(v.GetStringSlice("dashboard.context"))
			includeCurrent, clusterCfg, signInErr := signInCluster(v, contexts, d)
			receiver, receiverErr := startReceiver(cmd.Context(), v.GetString("dashboard.otlp-receiver"))
			registry, registryErr := dashboardRegistry(v.GetString("dashboard.registry"))
			badges := splitList(v.GetStringSlice("dashboard.badges"))
			_, badgesErr := dashboard.ParseBadgeOptIn(badges)
			if err := errors.Join(app.CheckExternalCatalogRef(externalCatalog), app.CheckDetectedRef(v.GetString("dashboard.detected")), dashboardIndexErr(v.GetString("dashboard.index")),
				registryErr, signInErr, receiverErr, dashboard.CheckPortal(portal), badgesErr); err != nil {
				return err
			}

			cacheDir := dashboardCacheDir(v.GetString("cache-dir"), svc.BundleStore)

			// A cluster the ambient configuration cannot even build a client for is
			// not a source. Reachability is NOT probed here: an unreachable cluster
			// is reported per refresh, as an unavailable source with a reason, which
			// is the only place that answer stays true.
			cluster := currentClient(includeCurrent)
			det := dashboardSources{
				local:           localRootHasBundle(dir),
				cache:           !noCache && cacheHasEntries(cacheDir),
				cluster:         cluster,
				contexts:        contexts,
				evidenceURL:     v.GetString("evidence-source-url"),
				miraURLs:        miraURLs,
				backstageURL:    backstageURL,
				backstageToken:  backstageToken,
				openCost:        withOpenCostToken(openCost),
				externalCatalog: externalCatalog,
				detected:        v.GetString("dashboard.detected"),
				fingerprints:    v.GetString("dashboard.fingerprints"),
				index:           v.GetString("dashboard.index"),
				registry:        registry,
				trustedRoot:     v.GetString("dashboard.trusted-root"),
			}

			fopts := dashboardFleetOptions(dir, repos, namespaces, observation, det)
			fopts.Provenance.Trust = publisherTrust(cmd, d, det.detected)
			fopts.LiveEdges.Receiver = receiver
			fopts.ClusterJoins = dashboardJoins(d, clusterCfg, det.detected, v.GetString("dashboard.delivery-namespace"))
			configured := configuredSources(fopts)
			if answersNothing(configured) {
				return fmt.Errorf("no data sources detected: no pacto.yaml in %s, no oci:// argument, no --index, no --registry, no cached bundles and no Kubernetes configuration", dir)
			}

			joins := joinLister(svc, fopts.ClusterJoins, time.Now)
			members := dashboardMembers(cmd.Context(), v, joins, logging.LoggerFromContext(cmd.Context()))
			fopts.MemberLinks = members.linksFunc()

			// One snapshot Manager serves many requests from one coherent,
			// atomically-refreshed view of the whole fleet, rather than rebuilding
			// per request. The dashboard is a CONSUMER of the reusable fleet layer:
			// graph, freshness and completeness semantics live there, once.
			discover := clusterContractRefs(contractRefClients(cluster, contexts), namespaces)
			cacheUse := cacheLifecycle{
				permitted:    !noCache,
				baseline:     fopts.IncludeCache,
				materialized: cacheMaterialization(svc.BundleStore),
			}
			mgr := fleet.NewManager(func(ctx context.Context) (*fleet.FleetSnapshot, error) {
				return svc.Fleet(ctx, withClusterContractRefs(ctx, fopts, discover, cacheUse))
			})
			go mgr.Start(cmd.Context(), fleetRefreshInterval)

			// clusterCfg is the sign-in cluster the callers' own clients are
			// built from: its address and CA, never its credentials. No
			// cluster, no delivery.
			identity, declarer, err := newDashboardHost(v, host, clusterCfg, svc, fleetEntries(svc, d, fopts), fopts.Provenance.Trust, d, members)
			if err != nil {
				return err
			}
			identity.members = newMemberDelivery(svc, fopts.ClusterJoins)
			identity.planMembers = svc.PlanMembers(fopts.ClusterJoins)
			identity.joins = joins
			identity.planPeers = svc.PlanPeerStages(fopts.ClusterJoins)
			identity.appliers = svc.ApplierSources(fopts.Discover)
			go identity.signing.report(cmd.Context())
			warnOpen(cmd.Context(), identity)
			opts := dashboard.Options{
				UI:   dashboard.EmbeddedUI(),
				Host: host,
				Port: port,
				// Thread this command's logger into the server so request handlers log
				// through it (via request-context injection) rather than the
				// process-global slog default.
				Logger:     logging.LoggerFromContext(cmd.Context()),
				Version:    version,
				CORSOrigin: corsOrigin,
				Fleet:      managerFleetProvider(mgr),
				Published:  managerPublished(mgr),
				Changed:    mgr.Changed,
				Impact:     impactProviderForFleet(svc, identity.auth.Local(), fopts.Provenance),
				AcceptPlan: dashboardAcceptPlan(svc, fopts.Provenance.Trust),
				// The shared agent prompts, the text the MCP prompts give.
				AgentPrompt: pactomcp.PromptText,
				// The door's recipes, the ones pacto bootstrap runs.
				Recipes: doorRecipes(svc, d),
				Refresh: mgr.Refresh,
				MiraURL: v.GetString("dashboard.mira-url"),
				Portal:  dashboardPortal(portal),

				InstallationConfig: svc.InstallationConfig(det.detected),
				OwnerPolicy:        dashboardOwnerPolicy(svc.OwnerPolicyPath),

				DeliveryNamespace: deliveryNarrowing(namespaces),
				Badges:            badges,
			}
			opts.Stats, opts.StatsRegistry = dashboardStats(cmd, svc)
			checkpoints, err := auditCheckpoints(v)
			if err != nil {
				return err
			}
			opts.Audit, opts.AuditCheck = dashboardAudit(cmd.Context(), append(slices.Clone(repos), auditRepositories(v)...), opts.StatsRegistry, provenanceVerdict(fopts.Provenance), checkpoints)
			identity.options(&opts)
			opts.Declare = declarer
			opts.Blocks, opts.BlockRegistry = d.blockKernel(svc), v.GetString("dashboard.registry")
			opts.BlockWrites = newDashboardBlocks(declarer, opts.Blocks)
			if err := identity.storeDrafts(v, declarer, &opts); err != nil {
				return err
			}
			opts.CreateService, opts.PortalCreateURL = newDashboardCreator(declarer), portalCreateURL(v)
			opts.Outside = withAgentContext(members.outside())
			opts.ClusterJoins = identity.clusterJoins(joins)
			opts.ClusterInstall = dashboardInstall(d, clusterCfg, det.detected, fopts.ClusterJoins, joins)
			mcpLine, err := mountDashboardMCP(v, svc, version, repos, identity, managerFleetProvider(mgr), fopts.Provenance, d, &opts)
			if err != nil {
				return err
			}
			server := dashboard.NewServer(opts)

			ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()

			addr := fmt.Sprintf("http://%s:%d", displayHost(host), port)
			if identity.auth.Local() {
				// The per-launch token: delivery and every state-changing request in this browser need it.
				addr = identity.auth.LaunchURL(addr)
			}
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "\nPacto Dashboard running at %s\nSources: %s\n%s%sPress Ctrl+C to stop\n", addr, strings.Join(configured, ", "), signInLine(includeCurrent, contexts, clusterCfg != nil), mcpLine)

			return server.Serve(ctx)
		},
	}

	cmd.Flags().String("host", "127.0.0.1", "bind address for the dashboard server")
	cmd.Flags().Int("port", 3000, "port for the dashboard server")
	cmd.Flags().String("namespace", "", "Kubernetes namespaces to read, comma-separated (empty = all namespaces); delivery reads narrow to it only when it names one")
	cmd.Flags().StringArray("context", nil, "kubeconfig context to read live Pacto CRs from (repeatable, each cluster read once); outside a pod the named contexts replace the current one and people sign in against the first (also PACTO_DASHBOARD_CONTEXT)")
	cmd.Flags().String("detected", "", "what the operator detected, shown as inferred rows, and the workloads it linked to a published contract, shown as targets: k8s:<namespace>/<name> of its <release>-detected ConfigMap, or a file holding the same JSON with linked.json beside it (also PACTO_DASHBOARD_DETECTED)")
	cmd.Flags().String("otlp-receiver", "", "address Collectors in the cluster export OTLP/HTTP JSON traces to, as http://HOST:PORT; Pacto maps spans to observed calls, keeps no span and serves nothing else there; empty turns it off (also PACTO_DASHBOARD_OTLP_RECEIVER)")
	cmd.Flags().String("fingerprints", "", "a file (YAML or JSON) of the workload managers and promoters this installation runs, as the chart's fingerprints value: each promoter found reads promotion owned by <product> in the detected providers (also PACTO_DASHBOARD_FINGERPRINTS)")
	cmd.Flags().String("cors-origin", "", "explicit cross-origin allowed to call the API (default: same-origin only)")
	cmd.Flags().StringArray("audit-repositories", nil, "repositories the Audit log reads beside the oci:// sources and the stats repository, such as block, settings and catalog repositories, as <registry>/<path>; "+
		"repeatable or comma-separated (also PACTO_DASHBOARD_AUDIT_REPOSITORIES)")
	cmd.Flags().String("audit-checkpoints", "", "repository the Audit log index keeps its signed checkpoints in, as <registry>/<path>, so a restart reads only what changed since the newest one; "+
		"needs --audit-checkpoint-key and push access; empty walks every repository again on each start (also PACTO_DASHBOARD_AUDIT_CHECKPOINTS)")
	cmd.Flags().String("audit-checkpoint-key", "", "the key the Audit log checkpoints are signed with and the only one a checkpoint is loaded under, such as the key Secret the operator creates for the dashboard: a PEM private key or a seed that pacto evidence keygen wrote "+
		"(also PACTO_DASHBOARD_AUDIT_CHECKPOINT_KEY)")
	cmd.Flags().StringArray("traces", nil, "OTLP/JSON trace file to fold observed dependencies from (repeatable; also PACTO_DASHBOARD_TRACES)")
	cmd.Flags().StringArray("trace-source", nil, "named offline OTLP/JSON trace source as NAME=PATH, where NAME is its stable data-source identity (repeatable; also PACTO_DASHBOARD_TRACE_SOURCES)")
	cmd.Flags().StringArray("mira-source", nil, "base URL of a Mira node whose service map supplies observed calls between services (repeatable; also PACTO_DASHBOARD_MIRA_SOURCES)")
	cmd.Flags().String("backstage-url", "", "base URL of a Backstage catalog whose owners, systems and dependencies join the snapshot as inferred values and whose software templates are listed as inferred golden paths a person can accept; the reader token comes from "+
		backstageTokenEnv+" (also PACTO_DASHBOARD_BACKSTAGE_URL)")
	cmd.Flags().StringArray("opencost", nil, "an OpenCost API whose actual spend the cost answers read, as name=<name>,url=<url>[,currency=<ISO 4217 code>]; the currency defaults to the one OpenCost reports and the reader token comes from "+
		openCostTokenEnv+"; the cost data sources published under --registry join without this flag (repeatable; also PACTO_DASHBOARD_OPENCOST)")
	cmd.Flags().String("external-catalog", "", "organization external catalog to merge over the default, as oci://REPOSITORY@sha256:DIGEST; a tag is refused (also PACTO_DASHBOARD_EXTERNAL_CATALOG)")
	cmd.Flags().String("owner-policy", "", "the mounted owner policy (the chart's declare block as policy.json) that decides who may set a service owner (also PACTO_DASHBOARD_OWNER_POLICY)")
	cmd.Flags().String("agent-access", "", "with --mcp: the mounted agent-access grant the operator applied from OCI (values.yaml of <release>-agent-access); an identity it names calls only the tools it lists (also PACTO_DASHBOARD_AGENT_ACCESS)")
	cmd.Flags().String("oidc-issuer-url", "", "OpenID Connect issuer people sign in with before the dashboard shows anything; every view then shows what the signed-in person's Kubernetes RBAC lets them read, and every action runs as them (also PACTO_DASHBOARD_OIDC_ISSUER_URL; the client secret comes from PACTO_DASHBOARD_OIDC_CLIENT_SECRET)")
	cmd.Flags().String("oidc-client-id", "", "OpenID Connect client id of the dashboard")
	cmd.Flags().String("oidc-redirect-url", "", "the dashboard's /auth/callback as browsers reach it (https)")
	cmd.Flags().String("oidc-display-name", "", "the identity provider's name on the sign-in button, as in Sign in with Keycloak (default OIDC; also PACTO_DASHBOARD_OIDC_DISPLAY_NAME)")
	cmd.Flags().StringSlice("oidc-extra-scopes", nil, "scopes to ask for beyond openid, profile and groups")
	cmd.Flags().String("oidc-ca-file", "", "PEM bundle of the CAs that sign the issuer's certificate, trusted on top of the system roots (also PACTO_DASHBOARD_OIDC_CA_FILE)")
	cmd.Flags().String("oidc-internal-issuer-url", "", "address the dashboard reaches the issuer at when it differs from the public issuer URL browsers use, such as an in-cluster Service; ID tokens must still name the public issuer (also PACTO_DASHBOARD_OIDC_INTERNAL_ISSUER_URL)")
	addClaimFlags(cmd)
	addSignFlags(cmd, v)
	cmd.Flags().String("registry", "", "the installation registry (<host>/<path>): the dashboard lists the golden paths and offerings published under it, "+
		"and declarations made in the dashboard are published there; without it the dashboard offers no Declare (also PACTO_DASHBOARD_REGISTRY)")
	cmd.Flags().String("declare-registry-config", "", "a Docker config.json with push access to --registry: a shared dashboard writes declarations and drafts only with this credential of its own, "+
		"never with the credentials it reads registries with (also PACTO_DASHBOARD_DECLARE_REGISTRY_CONFIG)")
	cmd.Flags().Duration("drafts-ttl", blockdraft.DefaultTTL, "how long a draft an agent plans over /mcp stays pending in <registry>/pacto-drafts before it expires, at most 744h; "+
		"the dashboard stores drafts only with a push credential for --registry (also PACTO_DASHBOARD_DRAFTS_TTL; the chart's dashboard.declare.draftsTTL)")
	cmd.Flags().Var(new(indexFlag), "index", "organization index whose every service the dashboard reads, as <registry>/pacto-index; none or unset reads none "+
		"(also PACTO_DASHBOARD_INDEX; the operator sets it from its registry)")
	cmd.Flags().Duration("session-idle-timeout", 0, "a session without a request for this long ends (default 1h)")
	cmd.Flags().Duration("session-max-age", 0, "a session ends this long after sign-in, renewed or not (default 12h)")
	cmd.Flags().Bool("token-login", false, "let people sign in with a Kubernetes token: a ServiceAccount token minted with --audience pacto-dashboard reads the fleet only, and a person's own token acts as them (also PACTO_DASHBOARD_TOKEN_LOGIN)")
	cmd.Flags().Bool("mcp", false, "serve MCP to agents at /mcp with the dashboard's sign-in: a Kubernetes token (token sign-in) or, with "+
		"--oidc-issuer-url and --mcp-exchange-audience, an issuer token exchanged for the cluster (also PACTO_DASHBOARD_MCP)")
	cmd.Flags().String("mcp-url", "", "the /mcp URL as agents reach it, the RFC 9728 resource: absolute http(s), path exactly /mcp (no path prefix); empty: the request's own address, token sign-in only (also PACTO_DASHBOARD_MCP_URL)")
	cmd.Flags().String("mcp-exchange-audience", "", "the audience asked for when exchanging an issuer token, one the API server accepts; "+
		"with it, every token from the dashboard's issuer must name the MCP URL as its audience; without it every token is checked as a Kubernetes token (also PACTO_DASHBOARD_MCP_EXCHANGE_AUDIENCE)")
	cmd.Flags().StringSlice("badges", nil, "who may show README badges of their services at /badge/<service>/<metric>.svg (ci-plan, match or completeness), comma-separated team:<name>, dri:<name> or service:<name>; "+
		"an owner entry counts only for a declared or attested owner, and a signed-out reader sees a badge only with --allow-anonymous (also PACTO_DASHBOARD_BADGES)")
	cmd.Flags().Bool("allow-anonymous", false, "serve beyond loopback without sign-in: everyone who reaches the address reads the whole fleet (also PACTO_DASHBOARD_ALLOW_ANONYMOUS)")
	cmd.Flags().StringSlice("allowed-hosts", nil, "with --allow-anonymous, the names the dashboard is reached on beyond loopback, IP addresses and single-label or cluster-internal (.svc, .cluster.local) names; any other Host is refused, so a page that rebinds its name to the dashboard reads nothing (also PACTO_DASHBOARD_ALLOWED_HOSTS)")
	cmd.Flags().String("review", reviewCluster, reviewUsage+" (also PACTO_DASHBOARD_REVIEW)")
	cmd.Flags().String("mira-url", "", "Mira's address, to link health-check citations and open a service in Mira")
	// The operator-managed dashboard takes no portal yet: the operator renders
	// the dashboard's env from its own flags, so a chart value needs an
	// operator flag and a PACTO_DASHBOARD_PORTAL_* passthrough first.
	cmd.Flags().String("portal-name", "", "your organization's portal, named on every entity page as Open in <name>; needs --portal-entity-url (also PACTO_DASHBOARD_PORTAL_NAME)")
	cmd.Flags().String("portal-entity-url", "", "the portal's entity page as a URL template with the placeholders {kind}, {key}, {name}, {namespace} and {owner}, "+
		"each filled URL-encoded; an unknown placeholder is refused at start (also PACTO_DASHBOARD_PORTAL_ENTITY_URL)")
	// Not bound to viper, which also reads ./pacto.yaml, the contract.
	cmd.Flags().String("stats-registry", "", "stats repository the Metrics page reads run records from (unsigned statistics; also PACTO_STATS_REGISTRY); "+
		"a public repository is read anonymously, otherwise with the dashboard's registry credentials")
	cmd.Flags().String("members-host", "", "the dashboard's external host as member clusters dial it (their hub.url host), used only when --oidc-redirect-url is not set, whose host wins (also PACTO_DASHBOARD_MEMBERS_HOST)")
	cmd.Flags().String("members-token-audience", authn.DefaultMemberAudience, "audience a signed-in person's token is exchanged for before a member cluster reviews them, {uid} replaced by the member's UID; each member's apiserver accepts it and the hub's does not (also PACTO_DASHBOARD_MEMBERS_TOKEN_AUDIENCE)")
	cmd.Flags().String("delivery-namespace", delivery.PolicyNamespace, "namespace Pacto delivery runs in, whose published identity policy (agent, emergency access and human groups, team prefix) says who is an agent and who may answer")
	cmd.Flags().String("delivery-trust", "", "the trust config delivery records are verified with, so History reads signed records "+
		"(the recorder's PEM public key or a YAML trust config; default $"+app.TrustEnv+")")

	// Bind to viper so flags can be overridden via PACTO_DASHBOARD_* env vars.
	_ = v.BindPFlag("dashboard.host", cmd.Flags().Lookup("host"))
	_ = v.BindPFlag("dashboard.port", cmd.Flags().Lookup("port"))
	_ = v.BindPFlag("dashboard.namespace", cmd.Flags().Lookup("namespace"))
	_ = v.BindPFlag("dashboard.context", cmd.Flags().Lookup("context"))
	_ = v.BindPFlag("dashboard.cors-origin", cmd.Flags().Lookup("cors-origin"))
	_ = v.BindPFlag("dashboard.traces", cmd.Flags().Lookup("traces"))
	_ = v.BindPFlag("dashboard.audit-repositories", cmd.Flags().Lookup("audit-repositories"))
	_ = v.BindPFlag("dashboard.audit-checkpoints", cmd.Flags().Lookup("audit-checkpoints"))
	_ = v.BindPFlag("dashboard.audit-checkpoint-key", cmd.Flags().Lookup("audit-checkpoint-key"))
	_ = v.BindPFlag("dashboard.trace-sources", cmd.Flags().Lookup("trace-source"))
	_ = v.BindPFlag("dashboard.mira-sources", cmd.Flags().Lookup("mira-source"))
	_ = v.BindPFlag("dashboard.backstage-url", cmd.Flags().Lookup("backstage-url"))
	_ = v.BindPFlag("dashboard.opencost", cmd.Flags().Lookup("opencost"))
	_ = v.BindPFlag("dashboard.external-catalog", cmd.Flags().Lookup("external-catalog"))
	_ = v.BindPFlag("dashboard.owner-policy", cmd.Flags().Lookup("owner-policy"))
	_ = v.BindPFlag("dashboard.agent-access", cmd.Flags().Lookup("agent-access"))
	_ = v.BindPFlag("dashboard.registry", cmd.Flags().Lookup("registry"))
	_ = v.BindPFlag("dashboard.declare-registry-config", cmd.Flags().Lookup("declare-registry-config"))
	_ = v.BindPFlag("dashboard.drafts-ttl", cmd.Flags().Lookup("drafts-ttl"))
	_ = v.BindPFlag("dashboard.detected", cmd.Flags().Lookup("detected"))
	_ = v.BindPFlag("dashboard.otlp-receiver", cmd.Flags().Lookup("otlp-receiver"))
	_ = v.BindPFlag("dashboard.fingerprints", cmd.Flags().Lookup("fingerprints"))
	_ = v.BindPFlag("dashboard.index", cmd.Flags().Lookup("index"))
	for _, f := range []string{"oidc-issuer-url", "oidc-client-id", "oidc-redirect-url", "oidc-display-name", "oidc-extra-scopes", "oidc-ca-file", "oidc-internal-issuer-url",
		"oidc-username-claim", "oidc-username-prefix", "oidc-groups-claim", "oidc-groups-prefix",
		"session-idle-timeout", "session-max-age", "token-login", "badges", "mcp", "mcp-url", "mcp-exchange-audience", "allow-anonymous", "allowed-hosts", "review", "mira-url", "portal-name", "portal-entity-url", "delivery-namespace", "delivery-trust", "members-host", "members-token-audience"} {
		_ = v.BindPFlag("dashboard."+f, cmd.Flags().Lookup(f))
	}
	// A secret never goes on a command line, where any process can read it.
	_ = v.BindEnv("dashboard.oidc-client-secret", "PACTO_DASHBOARD_OIDC_CLIENT_SECRET")
	// Env-only settings, bound by name so they read the same through any viper.
	_ = v.BindEnv("dashboard.repo", "PACTO_DASHBOARD_REPO")
	_ = v.BindEnv("evidence-source-url", "PACTO_EVIDENCE_SOURCE_URL")

	return cmd
}

// dashboardPortal is the portal entity pages link to, nil when none is set.
func dashboardPortal(p dashboard.Portal) *dashboard.Portal {
	if p.EntityURL == "" {
		return nil
	}
	return &p
}

// checkSourceURLs refuses a Mira or Backstage source the fleet would refuse.
// The dashboard builds only inside the Manager, where a bad URL would surface
// as a failed refresh; refusing it at startup says so once.
func checkSourceURLs(miraURLs []string, backstageURL, backstageToken string) error {
	for _, u := range miraURLs {
		if err := fleetsrc.CheckSourceURL("mira", u); err != nil {
			return err
		}
	}
	if backstageURL == "" {
		return nil
	}
	return fleetsrc.CheckTokenURL("backstage", backstageURL, backstageToken)
}

// startReceiver starts the OTLP receiver at advertised (--otlp-receiver)
// until ctx ends; empty starts nothing and returns nil.
func startReceiver(ctx context.Context, advertised string) (*fleetsrc.Receiver, error) {
	if advertised == "" {
		return nil, nil
	}
	r, err := fleetsrc.NewReceiver(advertised, time.Now)
	if err == nil {
		_, err = serveReceiver(ctx, r)
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// serveReceiver serves r on its own listener at r.Addr(), never on the
// dashboard's, until ctx ends, and returns the address it listens on. A
// listen error fails the command.
func serveReceiver(ctx context.Context, r *fleetsrc.Receiver) (string, error) {
	ln, err := net.Listen("tcp", r.Addr())
	if err != nil {
		return "", fmt.Errorf("--otlp-receiver: %w", err)
	}
	srv := &http.Server{Handler: r, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, MaxHeaderBytes: 64 << 10}
	go func() { _ = srv.Serve(ln) }()
	context.AfterFunc(ctx, func() { _ = srv.Close() })
	return ln.Addr().String(), nil
}

// addClaimFlags registers the claim mapping the API server applies to an ID
// token. The dashboard and the remote MCP server take the same flags, so one
// person is one Kubernetes identity in both.
func addClaimFlags(cmd *cobra.Command) {
	cmd.Flags().String("oidc-username-claim", "", "ID token claim the API server takes the username from; must match its claim mapping (default sub)")
	cmd.Flags().String("oidc-username-prefix", "", "prefix the API server puts before the username; must match its claim mapping (default the issuer URL and #, none for the email claim; - for none)")
	cmd.Flags().String("oidc-groups-claim", "", "ID token claim the API server takes the groups from; must match its claim mapping (default groups)")
	cmd.Flags().String("oidc-groups-prefix", "", "prefix the API server puts before every group; must match its claim mapping")
}

// claimsFlags is the claim mapping addClaimFlags registers, each setting read
// by its flag name from get: the dashboard's viper, which also reads
// PACTO_DASHBOARD_*, or the MCP server's flags.
func claimsFlags(get func(name string) string) authn.Claims {
	return authn.Claims{UsernameClaim: get("oidc-username-claim"), UsernamePrefix: get("oidc-username-prefix"),
		GroupsClaim: get("oidc-groups-claim"), GroupsPrefix: get("oidc-groups-prefix")}
}

// flagString reads a string flag of cmd by name.
func flagString(cmd *cobra.Command) func(string) string {
	return func(name string) string { v, _ := cmd.Flags().GetString(name); return v }
}

// parseDashboardArgs splits positional arguments into a local directory and
// OCI repository references. Arguments prefixed with "oci://" are treated as
// OCI refs (prefix stripped); all others are local paths. At most one local
// path is allowed. When no OCI args are given, falls back to envRepos (the
// comma-separated PACTO_DASHBOARD_REPO). When no local path is given, defaults to ".".
func parseDashboardArgs(args []string, envRepos string) (dir string, repos []string, err error) {
	for _, arg := range args {
		if ref, ok := strings.CutPrefix(arg, contract.OCIScheme); ok {
			if ref == "" {
				return "", nil, fmt.Errorf("empty OCI reference: %q", arg)
			}
			repos = append(repos, ref)
		} else {
			if dir != "" {
				return "", nil, fmt.Errorf("only one local path is allowed, got both %q and %q", dir, arg)
			}
			dir = arg
		}
	}
	if len(repos) == 0 && envRepos != "" {
		repos = strings.Split(envRepos, ",")
	}
	if dir == "" {
		dir = "."
	}
	return dir, repos, nil
}

// warnOpen warns that a dashboard serving beyond loopback without sign-in
// shows the whole fleet to everyone who reaches it.
func warnOpen(ctx context.Context, id *dashboardIdentity) {
	if !id.auth.Local() && !id.auth.SignsIn() {
		logging.LoggerFromContext(ctx).Warn("serving beyond loopback without sign-in: everyone who reaches this address reads the whole fleet")
	}
}

// displayHost returns a user-friendly address for display (maps 0.0.0.0 to 127.0.0.1).
func displayHost(host string) string {
	if host == "" || host == "0.0.0.0" {
		return "127.0.0.1"
	}
	return host
}

// dashboardSources is what startup detection found: which of the dashboard's
// possible inputs exist on this machine at all. It answers whether a source is
// worth CONFIGURING, never whether it is currently healthy — that second
// question belongs to the refresh that asks it, and is reported per snapshot.
type dashboardSources struct {
	local   bool
	cache   bool
	cluster k8sclient.K8sClient // nil when no cluster client could be built
	// contexts are the kubeconfig contexts read beside (or, outside a pod,
	// instead of) the current one.
	contexts []string
	// evidenceURL is the operator-wired Evidence Server (PACTO_EVIDENCE_SOURCE_URL);
	// empty means none is configured.
	evidenceURL string
	// miraURLs are the operator-configured Mira nodes (--mira-source,
	// PACTO_DASHBOARD_MIRA_SOURCES), already checked by fleetsrc.CheckSourceURL.
	miraURLs []string
	// backstageURL is the Backstage catalog (--backstage-url,
	// PACTO_DASHBOARD_BACKSTAGE_URL) and backstageToken its reader token
	// (PACTO_BACKSTAGE_TOKEN), already checked by fleetsrc.CheckTokenURL.
	backstageURL, backstageToken string
	// openCost are the OpenCost cost sources (--opencost,
	// PACTO_DASHBOARD_OPENCOST), already checked, each with its token.
	openCost []fleetsrc.OpenCostSpec
	// externalCatalog is the organization external catalog (--external-catalog,
	// PACTO_DASHBOARD_EXTERNAL_CATALOG), already checked by
	// app.CheckExternalCatalogRef.
	externalCatalog string
	// detected is what the operator detected (--detected,
	// PACTO_DASHBOARD_DETECTED): a k8s: ConfigMap ref or a file.
	detected string
	// trustedRoot is the Sigstore trusted_root.json the registry revisions'
	// signatures are verified with (--trusted-root,
	// PACTO_DASHBOARD_TRUSTED_ROOT, the installation's root the operator
	// mounts), as pacto fleet --trusted-root does; empty is public-good.
	trustedRoot string
	// fingerprints is the installation's workload manager and promoter
	// fingerprints file (--fingerprints, PACTO_DASHBOARD_FINGERPRINTS).
	fingerprints string
	// index is the organization index whose every service the dashboard
	// reads (--index, PACTO_DASHBOARD_INDEX, written by the operator from its
	// own registry); empty or none reads none.
	index string
	// registry is the installation registry (--registry,
	// PACTO_DASHBOARD_REGISTRY) whose golden paths and offerings the
	// dashboard discovers; empty discovers none.
	registry string
}

// dashboardIndexErr checks a non-empty dashboard index, which
// PACTO_DASHBOARD_INDEX sets without the flag's own check.
func dashboardIndexErr(v string) error {
	if v == "" {
		return nil
	}
	return checkIndexRef(v)
}

// dashboardRegistry is the dashboard registry normalized as a discovery
// prefix, "" when unset. A value discovery refuses (a tag, a digest) is a
// startup error naming the dashboard's own setting: left to the snapshot, it
// would fail every refresh with a message about --discover.
func dashboardRegistry(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	p, err := app.CheckDiscover(v)
	if err != nil {
		return "", fmt.Errorf("--registry (PACTO_DASHBOARD_REGISTRY) %q takes <registry>[/<path>] with no tag or digest", v)
	}
	return p, nil
}

// localRootHasBundle reports whether dir looks like a place contracts live: a
// pacto.yaml in the root or in one immediate, non-hidden subdirectory.
//
// The guard matters because dir defaults to the working directory. Configuring
// a local source unconditionally would point the fleet's recursive walk at
// whatever the user happened to be sitting in — $HOME, or /, where the scan
// costs far more than the zero contracts it finds.
func localRootHasBundle(dir string) bool {
	if dir == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, "pacto.yaml")); err == nil {
		return true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, name, "pacto.yaml")); err == nil {
			return true
		}
	}
	return false
}

// cacheHasEntries reports whether the OCI bundle cache holds anything, so an
// empty cache is not published as a Data Source that answers nothing.
func cacheHasEntries(cacheDir string) bool {
	if cacheDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return false
		}
		cacheDir = oci.CacheDirFor(home)
	}
	entries, err := os.ReadDir(cacheDir)
	return err == nil && len(entries) > 0
}

// configuredSources names, in a stable order, the Data Sources this invocation
// builds the fleet from. It is what the startup banner reports and what the
// "nothing to show" check reads: a dashboard with no configured source has no
// question it can answer, so it says so instead of serving an empty fleet.
func configuredSources(fopts app.FleetOptions) []string {
	var names []string
	for _, s := range []struct {
		name string
		on   bool
	}{
		{"local", len(fopts.LocalRoots) > 0},
		{"oci", len(fopts.OCIRefs) > 0},
		{"index", fopts.ReadIndex != ""},
		{"registry", len(fopts.Discover) > 0},
		{"cache", fopts.IncludeCache},
		{"k8s", fopts.IncludeK8s},
		{"context " + strings.Join(fopts.K8sContexts, ", context "), len(fopts.K8sContexts) > 0},
		{"observation", len(fopts.ObservationSources) > 0},
		{"evidence", len(fopts.EvidenceURLs) > 0},
		{"mira", len(fopts.MiraURLs) > 0},
		{"backstage", fopts.BackstageURL != ""},
		{"detection", fopts.Detected != ""},
	} {
		if s.on {
			names = append(names, s.name)
		}
	}
	return names
}

// answersNothing reports whether configured names no source that answers a
// question. Detection and a Backstage catalog answer none: they only add hints
// and inferred values to a fleet.
func answersNothing(configured []string) bool {
	return !slices.ContainsFunc(configured, func(n string) bool { return n != "detection" && n != "backstage" })
}

// fleetRefreshInterval is how often the dashboard's snapshot Manager rebuilds
// the operational graph in the background.
const fleetRefreshInterval = 30 * time.Second

// currentSnapshot returns the Manager's published snapshot (the original, with
// its query indexes intact — NOT a serialization clone), triggering a coalesced
// first build if none exists yet.
func currentSnapshot(ctx context.Context, mgr *fleet.Manager) (*fleet.FleetSnapshot, error) {
	snap, err := mgr.Current()
	if errors.Is(err, fleet.ErrNoSnapshot) {
		if rerr := mgr.Refresh(ctx); rerr != nil {
			return nil, rerr
		}
		return mgr.Current()
	}
	return snap, err
}

// snapshotQuery is the query over one published snapshot.
type snapshotQuery struct {
	snap *fleet.FleetSnapshot
	q    *fleet.Query
}

// managerFleetProvider serves the fleet query from a shared snapshot Manager,
// triggering a coalesced first build if none exists yet. Every request over
// the same snapshot reads one query, so what a query computes once (the
// attention, the map's groups) is computed once per snapshot. A new snapshot
// precomputes what the first paint reads (Query.Precompute).
func managerFleetProvider(mgr *fleet.Manager) func(context.Context) (*fleet.Query, error) {
	var last atomic.Pointer[snapshotQuery]
	return func(ctx context.Context) (*fleet.Query, error) {
		snap, err := currentSnapshot(ctx, mgr)
		if err != nil {
			return nil, err
		}
		if l := last.Load(); l != nil && l.snap == snap {
			return l.q, nil
		}
		q := fleet.NewQuery(snap)
		last.Store(&snapshotQuery{snap: snap, q: q})
		go q.Precompute()
		return q, nil
	}
}

// managerPublished serves the published snapshot and never starts a build.
func managerPublished(mgr *fleet.Manager) func() *fleet.Query {
	return func() *fleet.Query { q, _ := mgr.Query(); return q }
}

// impactProviderForFleet returns an impact provider backing /api/fleet/impact.
// It analyzes the change against the snapshot the dashboard hands it: the
// Manager's published one as the caller sees it, so the impact answer's
// snapshotId matches the Operational Graph the user is looking at and leaves
// out what their permissions hide. The snapshot keeps its query indexes, which
// impact traverses and a serialization clone would not.
//
// A shared or open dashboard (not trusted) resolves no local dir and no ref a
// caller names: each ref must name a revision in the caller's view, and the
// revision's pinned ResolvedRef is what gets read.
func impactProviderForFleet(svc *app.Service, trusted bool, prov *app.ProvenanceChecker) func(ctx context.Context, snap *fleet.FleetSnapshot, oldRef, newRef string, includeObserved bool) (*impact.Result, error) {
	return func(ctx context.Context, snap *fleet.FleetSnapshot, oldRef, newRef string, includeObserved bool) (*impact.Result, error) {
		// An unpublished contract (dashboard.ProposedContract) has no new ref: it is read over the old revision's files
		proposed := dashboard.ProposedContract(ctx)
		if !trusted {
			var err error
			if proposed != nil {
				oldRef, _, err = pinSharedImpactRefs(snap, oldRef, oldRef)
			} else {
				oldRef, newRef, err = pinSharedImpactRefs(snap, oldRef, newRef)
			}
			if err != nil {
				return nil, err
			}
		}
		// Acceptances are read for a local viewer or a signed-in person
		// only, over revisions of the snapshot they see.
		return svc.ImpactWithSnapshot(ctx, app.ImpactOptions{
			OldPath: oldRef, NewPath: newRef, NewContract: proposed,
			IncludeObserved: includeObserved,
			Acceptances:     dashboard.ReadsAcceptances(ctx),
			Fleet:           app.FleetOptions{Provenance: prov},
		}, snap)
	}
}

// pinSharedImpactRefs refuses a local ref, then pins each ref with
// pinVisibleRef. A refusal is an *oci.InvalidRefError, so the route answers 422.
func pinSharedImpactRefs(snap *fleet.FleetSnapshot, oldRef, newRef string) (string, string, error) {
	refs := [2]string{oldRef, newRef}
	for i, name := range [2]string{"old", "new"} {
		ref := refs[i]
		if graph.ParseDependencyRef(ref).IsLocal() {
			return "", "", &oci.InvalidRefError{Ref: ref, Err: errors.New("this dashboard serves other people, so it reads no local folder: pass oci:// references")}
		}
		pinned, err := pinVisibleRef(snap, ref)
		if err != nil {
			return "", "", &oci.InvalidRefError{Ref: ref, Err: fmt.Errorf("%s %w", name, err)}
		}
		refs[i] = pinned
	}
	return refs[0], refs[1], nil
}

// observationSources resolves the dashboard's two ways of naming offline trace
// input into one identified list: `--traces PATH` keeps the ad-hoc positional
// id, while `--trace-source NAME=PATH` carries an explicit id that survives
// reordering — the form a declarative configuration (the operator-managed
// dashboard) uses. Ids are rejected as duplicates here rather than collapsed
// downstream: an identity two configured sources share is not an identity.
//
// A named source also declares a read root: the file's own directory, which it
// may not read outside of. That is what makes the declarative form safe over
// storage Pacto does not own — the operator mounts each source at its own
// directory with the export directly inside it, so the file's parent IS the
// mount, and a symlink placed in the volume cannot walk out of it.
func observationSources(traces, named []string) ([]app.ObservationSourceSpec, error) {
	specs := app.TraceFileSources(traces)
	for _, raw := range named {
		// Cut on the FIRST "=", so a path may contain one and a name may not.
		name, p, found := strings.Cut(raw, "=")
		if !found || name == "" || p == "" {
			return nil, fmt.Errorf("invalid --trace-source %q: want NAME=PATH", raw)
		}
		specs = append(specs, app.ObservationSourceSpec{
			ID: name, Root: filepath.Dir(p), Path: filepath.Base(p),
		})
	}
	seen := make(map[string]struct{}, len(specs))
	for _, s := range specs {
		if _, dup := seen[s.ID]; dup {
			return nil, fmt.Errorf("duplicate observation source name %q: each trace source needs its own stable identity", s.ID)
		}
		seen[s.ID] = struct{}{}
	}
	return specs, nil
}

// clusterContractRefs returns the callback that reads the contract references
// the live cluster attributes to its services, or nil when no cluster client
// could be built. A cluster that is configured but unreadable contributes no
// references rather than failing the refresh: the Kubernetes source itself is
// what reports that unavailability, with its reason, and failing here would
// take the local, OCI and cache baselines down with it.
//
// The order is deliberate. [fleetsrc.ContractRefs] emits both the exact resolved
// ref a target runs and the repository that ref names, sorted ascending — and a
// bare repository sorts BEFORE its own tagged form because it is a prefix of it.
// Both fold into one revision key, and the merge keeps the first arrival's
// requested ref, so ascending order would record every pinned target as having
// requested a bare repository. Reversing puts the exact ref first.
func clusterContractRefs(clients []k8sclient.K8sClient, namespaces []string) func(context.Context) []string {
	if len(clients) == 0 {
		return nil
	}
	return func(ctx context.Context) []string {
		var all []string
		for _, client := range clients {
			refs, err := fleetsrc.ContractRefs(ctx, client, namespaces)
			if err != nil {
				continue
			}
			all = append(all, refs...)
		}
		// One sort over every cluster's refs: reversing each cluster's list
		// alone would let one cluster's bare repository come before another
		// cluster's exact tag of it.
		slices.Sort(all)
		all = slices.Compact(all)
		slices.Reverse(all)
		return all
	}
}

// contractRefClients are the clients contract references are discovered
// through: the current context's (when it is read) and one per named context
// that a client can be built for.
func contractRefClients(current k8sclient.K8sClient, contexts []string) []k8sclient.K8sClient {
	var out []k8sclient.K8sClient
	if current != nil {
		out = append(out, current)
	}
	for _, c := range contexts {
		if client, err := k8sclient.NewGoClientFor(c); err == nil {
			out = append(out, client)
		}
	}
	return out
}

// dashboardClusters says whether the dashboard reads the current context and
// which cluster people sign in against: named contexts outside a pod replace
// the current one and the first of them is the sign-in cluster; otherwise
// the ambient config (the in-cluster one in a pod) is both.
// The error is why the first named context's config cannot be loaded.
func dashboardClusters(contexts []string, d deps) (includeCurrent bool, signIn *rest.Config, err error) {
	if len(contexts) > 0 {
		if _, inErr := d.inCluster(); inErr != nil {
			cfg, err := d.contextConfig(contexts[0])
			return false, cfg, err
		}
	}
	cfg, _ := d.clusterConfig() // nil: no sign-in cluster, as without a kubeconfig
	return true, cfg, nil
}

// signInCluster is dashboardClusters, failing start-up when people sign in
// (OIDC or token sign-in) and the named sign-in cluster cannot be loaded:
// every reader would otherwise be reviewed nowhere while the banner names it.
func signInCluster(v *viper.Viper, contexts []string, d deps) (bool, *rest.Config, error) {
	include, cfg, err := dashboardClusters(contexts, d)
	if err != nil && (v.GetString("dashboard.oidc-issuer-url") != "" || v.GetBool("dashboard.token-login")) {
		return false, nil, fmt.Errorf("the sign-in cluster, context %s, cannot be loaded: %w", contexts[0], err)
	}
	return include, cfg, nil
}

// currentClient is the current context's client when the dashboard reads
// it, nil when it does not or no client can be built.
func currentClient(include bool) k8sclient.K8sClient {
	if !include {
		return nil
	}
	c, _ := k8sclient.NewGoClient() // nil when no client can be built
	return c
}

// signInLine names the sign-in cluster on the startup banner when named
// contexts replace the current one, and says so when its config could not be
// loaded.
func signInLine(includeCurrent bool, contexts []string, loaded bool) string {
	if includeCurrent || len(contexts) == 0 {
		return ""
	}
	if !loaded {
		return "Sign-in cluster: context " + contexts[0] + " cannot be loaded; delivery reads are unavailable\n"
	}
	return "Sign-in cluster: context " + contexts[0] + "\n"
}

// cacheLifecycle answers one question per refresh — may the disk cache
// contribute a baseline? — from three facts that are NOT the same fact.
//
// Deriving it from "are there OCI refs right now" conflated all three. An
// operator-managed pod starts with an emptyDir cache and no reconciled CRs, so
// the baseline is off; refs then appear, the pulls fill the cache — and the next
// Kubernetes read that fails or comes back empty took the cache away again,
// exactly when the offline baseline was the only thing left that could answer.
// The same expression also turned the cache on for explicit refs under
// --no-cache, publishing a source over pre-existing entries the store then
// refuses to read: a partial baseline made of limitations.
type cacheLifecycle struct {
	// permitted is false when --no-cache excluded whatever the cache already
	// held. Cold start is a promise about pre-existing state, and the walk that
	// backs a cache source cannot tell those entries from this session's.
	permitted bool
	// baseline is what startup detection found: a cache with content to read.
	baseline bool
	// materialized asks the store whether THIS process has filled the cache,
	// which is the fact a pod's empty startup cache cannot report and no
	// re-inspection of a discovery result can substitute for.
	materialized func() bool
}

// contributes reports whether this refresh should read the disk cache.
func (c cacheLifecycle) contributes() bool {
	return c.permitted && (c.baseline || c.materialized())
}

// cacheMaterialization reports whether the store has written cache entries
// during this process. A store that cannot say has not filled anything this
// process can claim.
func cacheMaterialization(store oci.BundleStore) func() bool {
	if m, ok := store.(oci.CacheObserver); ok {
		return m.Materialized
	}
	return func() bool { return false }
}

// withClusterContractRefs returns the snapshot options for ONE refresh: the
// configured sources plus whatever contract references the cluster reports right
// now, and the cache verdict for this moment in the cache's lifecycle.
//
// The refresh, not startup, is the only honest place to ask. An operator-managed
// dashboard is created by the operator BEFORE any Pacto CR has been reconciled,
// so a set of references read once at startup is the empty set — permanently,
// for the life of the pod. The Product would then show runtime targets with no
// contract revision behind them: no declared dependencies, no reconciliation
// against what was observed, and no change analysis, on a cluster where the
// operator had resolved every one of those contracts.
//
// Explicit `oci://` arguments still win their place in the list; discovery adds
// to what the operator configured rather than replacing it.
func withClusterContractRefs(ctx context.Context, opts app.FleetOptions, discover func(context.Context) []string, cache cacheLifecycle) app.FleetOptions {
	if discover != nil {
		if found := discover(ctx); len(found) > 0 {
			seen := make(map[string]struct{}, len(opts.OCIRefs)+len(found))
			merged := make([]string, 0, len(opts.OCIRefs)+len(found))
			for _, ref := range slices.Concat(opts.OCIRefs, found) {
				if _, dup := seen[ref]; dup {
					continue
				}
				seen[ref] = struct{}{}
				merged = append(merged, ref)
			}
			opts.OCIRefs = merged
		}
	}
	opts.IncludeCache = cache.contributes()
	return opts
}

// dashboardFleetOptions builds fleet source options from everything the
// dashboard detected, so the operational-graph endpoints span the whole fleet
// rather than the local root alone.
func dashboardFleetOptions(dir string, repos []string, namespaces []string, observation []app.ObservationSourceSpec, det dashboardSources) app.FleetOptions {
	// Recency is one horizon per product surface, not one per code path. The
	// overview already calls evidence older than [fleet.RecentEvidenceWindow] not
	// recent; leaving the build's window at zero disabled staleness classification
	// altogether, so the same payload simultaneously withheld a target from its
	// recent-evidence list and painted it green "Fresh evidence". `pacto fleet`
	// defaults the window off because there a human picks --freshness per query;
	// a long-running dashboard has nobody to ask, and "never evaluated" is not a
	// safe thing to render as fresh.
	// One provenance checker for the dashboard's life: every refresh copies
	// these options and keeps the pointer, so its memo outlives each refresh.
	// One live-edges holder likewise: which trace source reported complete
	// coverage must outlive each refresh.
	fopts := app.FleetOptions{FreshnessWindow: fleet.RecentEvidenceWindow, Provenance: app.NewProvenanceChecker(), RegistryProbe: app.NewRegistryProbe(),
		LiveEdges: fleetsrc.NewLiveEdges(time.Now), LongRunning: true}
	if det.local && dir != "" {
		fopts.LocalRoots = []string{dir}
	}
	// Offline OTLP/JSON trace files become observation sources, so the normal
	// dashboard's Operational Graph, reconciliation and Impact see observed
	// dependencies. They come from --traces / PACTO_DASHBOARD_TRACES (ad-hoc,
	// positional ids) or --trace-source / PACTO_DASHBOARD_TRACE_SOURCES (explicit,
	// stable ids — what the operator-managed dashboard is configured with after
	// mounting each file read-only).
	if len(observation) > 0 {
		fopts.ObservationSources = observation
	}
	if len(repos) > 0 {
		fopts.OCIRefs = repos
	}
	if det.cache {
		fopts.IncludeCache = true
	}
	if det.cluster != nil || len(det.contexts) > 0 {
		fopts.IncludeK8s = det.cluster != nil
		fopts.K8sContexts = det.contexts
		fopts.K8sNamespaces = namespaces
	}
	// An operator-wired dashboard learns its managed Evidence Server via env; when
	// set, consume its read-only contribution. Unset means no evidence source
	// (unconfigured), not an unavailable one — so add nothing.
	if det.evidenceURL != "" {
		fopts.EvidenceURLs = append(fopts.EvidenceURLs, det.evidenceURL)
	}
	fopts.MiraURLs = det.miraURLs
	fopts.BackstageURL, fopts.BackstageToken = det.backstageURL, det.backstageToken
	fopts.OpenCost = det.openCost
	fopts.ExternalCatalogRef = det.externalCatalog
	fopts.Detected = det.detected
	fopts.Fingerprints = det.fingerprints
	fopts.Provenance.TrustedRoot = det.trustedRoot
	fopts.ReadIndex = readIndex(det.index)
	if det.registry != "" {
		fopts.Discover = []string{det.registry}
	}
	return fopts
}

// dashboardOwnerPolicy reads the owner policy the dashboard mounts, nil when
// it mounts none.
// ponytail: only the mount; reading the policy from signed target snapshots needs a bundle repository the /api/me read has none of.
func dashboardOwnerPolicy(path string) func(context.Context) (*delivery.OwnerPolicy, string) {
	if path == "" {
		return nil
	}
	return func(context.Context) (*delivery.OwnerPolicy, string) { return delivery.ReadOwnerPolicy(path) }
}
