package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/internal/ci"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v5/pkg/capability"
	"github.com/trianalab/pacto/v5/pkg/catalog"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/graph"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/openapi"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/tasks"
	"k8s.io/client-go/dynamic"
)

func newMCPCommand(svc *app.Service, version string, d deps) *cobra.Command {
	cmd := &cobra.Command{
		Annotations: map[string]string{buildVersionKey: version},
		Use:         "mcp [bundle-ref]",
		Short:       "Start an MCP server",
		Long: "Starts a Model Context Protocol (MCP) server exposing Pacto tools for AI agents. " +
			"Supports stdio (default) and HTTP transports. With no flag, the stdio server also serves pacto_impact over the contracts in --local " +
			"(default .), as pacto impact --local . reads them, so it answers who a change breaks with no registry; pacto mcp config --registry " +
			"writes the server that serves a whole change. Every server lists every Pacto tool: one it does not serve answers ToolNotServed with the " +
			"pacto mcp that serves it.\n\n" +
			"When a bundle reference (local directory or oci:// ref) is given, the server also " +
			"exposes one executable tool per OpenAPI operation in the bundle's openapi interfaces, " +
			"plus a pacto_bundle_notes tool for any skills/*.md domain knowledge. Read-only (GET/HEAD) " +
			"operations are exposed by default; pass --allow-writes to expose mutating operations. A generated write calls the service with this " +
			"server's credential (--auth), never the caller's identity, and is refused beyond loopback. Pacto's own bundle is refused: its API " +
			"is served as curated tools (--fleet, --delivery), unless --allow-self-api.\n\n" +
			"With --root, the server exposes a read-only contract catalog: the given roots " +
			"plus their dependency closure, resolved once at startup and then frozen, so the session keeps " +
			"its startup view even when a registry tag moves. Roots that fail to resolve stay visible " +
			"as partial knowledge. The catalog grants no authorization and executes nothing.\n\n" +
			"With --fleet, the server exposes the read-only operational-graph query tools " +
			"over a fleet snapshot, rebuilt when a call arrives 30 seconds or more after the last rebuild attempt. " +
			"With --dashboard-url their answers link each entity to its page on that dashboard. The shared fleet source flags (--local, --target-state, " +
			"--evidence-url, --traces, --service-map-source, --backstage-url, --oci, --cache, --k8s, --namespace and --freshness) compose " +
			"that snapshot and are read in --fleet mode only, except --backstage-url: pacto_block_plan also reads it in any mode to accept a software template that catalog lists " +
			"as a golden path (kind golden-path, start inferred <namespace>/<name>). Over stdio pacto_block_plan, pacto_block_publish and pacto_block_test also verify " +
			"the signatures of block imports and catalogs with --trusted-root, as pacto block plan --trusted-root does, so a private Sigstore root gives the same digest on both. " +
			"Over stdio pacto_block_publish (with or without preview, extend or discard) writes the agent's draft signed keyless with the OIDC token in the server's environment: " +
			"SIGSTORE_ID_TOKEN, or GitHub Actions with id-token: write, or with the key file --sign-key names. Without one it writes nothing and refuses SignerUnavailable, naming the exact pacto block publish or " +
			"pacto block preview command the person runs over the plans its answer carries.\n\n" +
			"With --delivery, the server exposes the Pacto delivery tools (pacto_delivery_*) over the " +
			"ambient cluster: operation types, plan, get, explain, history, blame, undo plans and record checks, the dashboard's delivery views " +
			"(caller, inbox, environments, autonomy, published and refusals, scoped by --namespace like the dashboard's), plus propose and cancel only when the " +
			"apiserver says the caller is an agent (a service account, or an agent by the identity policy Pacto delivery publishes). It has " +
			"no approve tool.\n\n" +
			"Over HTTP on loopback without --auth-issuer, the server prints a bearer at launch (pmcp_..., this launch only) " +
			"and every request must carry it, so other local processes cannot call the server.\n\n" +
			"Over HTTP, --auth-issuer and --resource make every request carry a bearer token the server verifies " +
			"(issuer, audience, expiry) and publish protected-resource metadata (RFC 9728); a bind beyond loopback " +
			"needs them and refuses --auth and --allow-writes, which would lend this process's service credential to every caller. With --delivery the server then exchanges each caller's token for one the apiserver accepts " +
			"(RFC 8693, --exchange-client-id) and builds the tools for that caller on every request, so an agent " +
			"proposes as itself and a person gets the read-only tools. With --fleet the server exchanges each caller's token the same way, " +
			"asks the apiserver who the caller is (a SelfSubjectReview) and asks Kubernetes RBAC what that user may read.\n\n" +
			"With --publish, the authoring server also exposes pacto_publish_plan and pacto_publish, which publish " +
			"a contract's version exactly as `pacto publish` does, with this process's registry credentials.\n\n" +
			"Every block an agent writes goes through the building-block tools (pacto_block_list, pacto_block_get, pacto_block_check, pacto_block_plan, " +
			"pacto_block_publish and pacto_block_test). Over stdio pacto_block_plan plans any change (a new contract with start scratch, a running workload " +
			"with start workload, a service from a golden path) and pacto_block_publish writes the plan's draft a person accepts. Over HTTP the contract tools " +
			"are pacto_schema and the block reads, and pacto_block_plan plans every kind against what the registry publishes, in the caller's view, as a draft " +
			"that names the caller as its author and waits for a person: nothing over HTTP publishes or approves it. A published service changes there with " +
			"kind service and edit set to pacto_edit's fields, a draft a person publishes with pacto block publish --pending. pacto_edit, pacto_check and a " +
			"start that reads the server's folders or another registry run beside the agent over stdio.\n\n" +
			"A bundle reference, --fleet and --delivery combine in one server; --root and --publish select servers of their own. " +
			"Call pacto_capabilities to learn what a server serves.\n\n" + tasks.FamilyModes() + " There <registry> is " +
			"the registry your services are published to (host/path, such as ghcr.io/acme). An agent on a server without it reads the same command, " +
			"with the registry filled in when the server knows it, as restartAs from pacto_capabilities.",
		Example: `  # Start MCP server over stdio (default)
  pacto mcp

  # Start MCP server over HTTP
  pacto mcp -t http

  # Expose a bundle's OpenAPI operations as agent tools
  pacto mcp ./my-service --base-url https://api.example.com

  # Include mutating operations and an auth credential
  pacto mcp oci://ghcr.io/acme/svc:1.0.0 --base-url https://api.example.com \
    --auth bearerAuth=$TOKEN --allow-writes

  # Expose a contract catalog discovered from explicit roots
  pacto mcp --root oci://ghcr.io/acme/platform:1.4.0 --root ./experimental-platform`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s := mcpServe{}
			s.transport, _ = cmd.Flags().GetString("transport")
			s.port, _ = cmd.Flags().GetInt("port")
			if err := checkMCPTransport(s.transport); err != nil {
				return err
			}
			if err := checkMCPFlags(cmd, svc, args, s.transport); err != nil {
				return err
			}
			fleetMode, _ := cmd.Flags().GetBool("fleet")
			deliveryMode, _ := cmd.Flags().GetBool("delivery")
			if err := mcpRemote(cmd, d, &s); err != nil {
				return err
			}
			// Delivery over HTTP always names its callers (or refuses); fleet
			// does once callers sign in.
			if s.transport == "http" && (deliveryMode || fleetMode && s.issuer != "") {
				if err := remoteCallerFor(cmd, svc, version, args, d, &s); err != nil {
					return err
				}
				return runMCPServer(cmd.Context(), s, cmd.ErrOrStderr())
			}
			var err error
			if s.server, err = buildMCPServer(cmd, svc, version, args, d); err != nil {
				return err
			}
			// The catalog server registers no contract tools at all.
			s.remoteAuthoring = s.transport != "stdio" && !cmd.Flags().Changed("root")
			return runMCPServer(cmd.Context(), s, cmd.ErrOrStderr())
		},
	}

	cmd.Flags().StringP("transport", "t", "stdio", "transport type: stdio or http")
	_ = cmd.RegisterFlagCompletionFunc("transport", staticCompletions(mcpTransports...))
	cmd.Flags().Int("port", 8585, "port for HTTP transport")
	cmd.Flags().String("host", "127.0.0.1", "bind address for HTTP transport; beyond loopback it needs --auth-issuer, and on loopback without it every request carries the bearer printed at launch")
	cmd.Flags().String("auth-issuer", "", "OpenID issuer whose bearer tokens every HTTP request must carry")
	cmd.Flags().String("resource", "", "with --auth-issuer: this endpoint's URL as clients reach it, served as protected-resource metadata (RFC 9728)")
	cmd.Flags().String("review", reviewCluster, "with --fleet over HTTP with --auth-issuer: "+reviewUsage)
	cmd.Flags().String("audience", "", "with --auth-issuer: the audience incoming tokens must carry (default --resource)")
	cmd.Flags().String("exchange-client-id", "", "with --fleet or --delivery over HTTP with --auth-issuer: the server's own OAuth client, which exchanges each caller's token for the cluster "+
		"(RFC 8693); its secret comes from PACTO_MCP_EXCHANGE_CLIENT_SECRET")
	cmd.Flags().String("exchange-audience", "pacto-cli", "with --fleet or --delivery over HTTP with --auth-issuer: the audience to exchange for, one the apiserver accepts")
	addClaimFlags(cmd)
	cmd.Flags().String("base-url", "", "base URL for live invocation (overrides the OpenAPI servers[] URL; a servers[] URL that reaches a loopback, private or link-local address is refused, name it here to call it)")
	cmd.Flags().StringArray("auth", nil, "credential for a security scheme as name=value (repeatable)")
	cmd.Flags().Bool("allow-writes", false, "expose mutating operations (POST/PUT/PATCH/DELETE) as tools")
	cmd.Flags().Bool("allow-self-api", false, "generate tools from Pacto's own bundle (pacto-dashboard), which pacto mcp refuses by default: its API is served as curated tools, and a generated write acts with this server's credential, never the caller's")
	cmd.Flags().Bool("fleet", false, "expose read-only operational-graph (fleet) query tools")
	cmd.Flags().String("dashboard-url", "", "with --fleet: base URL of a Pacto dashboard; fleet answers then carry an href to each entity's page there")
	cmd.Flags().String("stats-read-registry", "", "with --fleet: the stats repository pacto_stats reads; it reads and never records, and pacto_feedback records only with --feedback-registry. "+
		"Over stdio the default is $PACTO_STATS_REGISTRY; over HTTP only this flag enables pacto_stats")
	cmd.Flags().String("feedback-registry", "", "publish each pacto_feedback report as an unsigned run record to this stats repository, holding the message's length and a keyed digest, never the message; "+
		"no environment variable sets it. Without it or --feedback-file a report lands in the server's audit log only")
	cmd.Flags().String("feedback-file", "", "write each pacto_feedback report as a run record to this file, for pacto stats publish, replacing the report it holds")
	cmd.Flags().String("drafts-registry", "", "over stdio: keep each draft an agent writes, and each publish or preview that needs a person, as a pending draft in <registry>/pacto-drafts (default --registry), so it outlives the session, and serve pacto_block_drafts and pacto_block_withdraw; "+
		"over HTTP with --fleet: store each draft pacto_block_plan answers as pending in <registry>/pacto-drafts, unsigned, "+
		"written with this machine's registry credentials, and serve pacto_block_drafts and pacto_block_withdraw; a person publishes one with pacto block publish --pending")
	cmd.Flags().Duration("drafts-ttl", blockdraft.DefaultTTL, "with --drafts-registry: how long a draft stays pending before it expires, at most 744h")
	cmd.Flags().Bool("feedback-keep-message", false, "with --feedback-file and no --feedback-registry: keep the report's message in the record, with secrets replaced by [redacted]; the message is untrusted input")
	cmd.Flags().Bool("delivery", false, "expose the Pacto delivery tools over the ambient cluster")
	cmd.Flags().String("owner-policy", "", "over HTTP: the mounted owner policy (the chart's declare block as policy.json) that names who may set a service owner in declaration plans; "+
		"refused over stdio, which reads it from the signed target snapshots")
	cmd.Flags().String("agent-access", "", "over HTTP: the mounted agent-access grant the operator applied from OCI (values.yaml of <release>-agent-access); an identity it names calls only the tools it lists")
	cmd.Flags().Bool("publish", false, "expose pacto_publish_plan and pacto_publish beside the authoring tools")
	cmd.Flags().String("sign-key", "", "over stdio: the key file pacto_block_publish signs the agent's drafts, previews, extends and discards with, recorded in no transparency log; "+
		"a key names no person, so it writes drafts a person accepts and never publishes")
	trustFileFlag(cmd.Flags(), new(string))
	cmd.Flags().String("registry", "", "the installation's registry, as host/path such as ghcr.io/acme: pacto_block_list, pacto_block_get and pacto_block_plan read it when a call names none, "+
		"and pacto_capabilities reports it; over HTTP a plan reads only it. Without --fleet it turns the fleet reads on, reading <registry>/pacto-index unless --index names another, as pacto_capabilities fleetSource says")
	cmd.Flags().String("delivery-namespace", delivery.PolicyNamespace, "in --delivery mode: "+"namespace Pacto delivery runs in, whose published identity policy (agent, emergency access and human groups, team prefix) says who is an agent and who may answer")
	cmd.Flags().String("delivery-trust", "", "the trust config delivery records (in --delivery mode), the golden paths pacto_block_plan creates from and the target snapshots (the owner policy declaration plans read included) "+
		"pacto_impact and --target-snapshot read are verified with (a PEM public key or a YAML trust config: the recorder's key for records, the operator's advertised installation key "+
		"for a target snapshot, which verifies only under a key scoped to its cluster: streams [\"<uid>/*/*\"]; default $"+app.TrustEnv+")")
	// Declared before the shared set so this spelling wins: here --root selects a
	// catalog to discover, not a closure to fold into a snapshot.
	cmd.Flags().StringArray("root", nil, "contract root to discover a read-only catalog from: a local bundle path or an oci:// reference (repeatable)")
	cmd.Flags().StringArray("local", []string{"."}, "local bundle root(s) to scan in --fleet mode (repeatable); over HTTP none unless set")
	// The rest are the fleet source flags, from the one declaration `pacto fleet`
	// uses, and they apply in --fleet mode only.
	addFleetSourceFlags(cmd.Flags())
	cmd.AddCommand(newMCPConfigCommand())

	return readsSourceWhen(cmd, sourceCluster) // --delivery serves delivery when a cluster is configured, else says why not
}

// newMCPConfigCommand is pacto mcp config: the MCP client configuration for
// a stdio pacto mcp, or with --url for a served /mcp, read without MCP.
// checkMCPFlags is every check pacto mcp makes of its flags before it
// builds a server, with the modes the flags imply set.
func checkMCPFlags(cmd *cobra.Command, svc *app.Service, args []string, transport string) error {
	publishMode, _ := cmd.Flags().GetBool("publish")
	impliedFleet(cmd, publishMode)
	fleetMode, _ := cmd.Flags().GetBool("fleet")
	deliveryMode, _ := cmd.Flags().GetBool("delivery")
	// The mode is selected by --root being present, not by the values surviving:
	// pflag round-trips a repeated flag through CSV, so a lone `--root ""` comes
	// back as no roots at all. That has to fail, not turn into a different server.
	if err := checkMCPMode(len(args) > 0, cmd.Flags().Changed("root"), fleetMode, deliveryMode, publishMode); err != nil {
		return err
	}
	if err := checkFleetOnlyFlags(cmd, fleetMode); err != nil {
		return err
	}
	if err := checkFeedbackFlags(cmd, publishMode || cmd.Flags().Changed("root")); err != nil {
		return err
	}
	return checkTransportOnly(cmd, svc, transport, publishMode)
}

// MCPServer is the stdio server pacto mcp <args> serves, built and not
// served: the seed registry's every-surface test calls the same tools an
// agent calls, against the same registry the CLI reads (unified audit
// RC18). ctx is the server's lifetime.
func MCPServer(ctx context.Context, svc *app.Service, args ...string) (*mcpsdk.Server, error) {
	d := defaultDeps()
	cmd := newMCPCommand(svc, "dev", d)
	cmd.SetContext(ctx)
	if err := cmd.ParseFlags(args); err != nil {
		return nil, err
	}
	if err := checkMCPFlags(cmd, svc, cmd.Flags().Args(), "stdio"); err != nil {
		return nil, err
	}
	return buildMCPServer(cmd, svc, "dev", cmd.Flags().Args(), d)
}

func newMCPConfigCommand() *cobra.Command {
	var url, scope, registry string
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Print the MCP client configuration that connects an agent to Pacto",
		Long: "Prints the mcpServers entry an MCP client adds to reach Pacto: a stdio pacto mcp on this machine, or with --url the /mcp a dashboard serves, " +
			"the same the dashboard's GET /api/connect answers. With a registry (--registry, or the one pacto ci resolves from the CI environment) the stdio server " +
			"serves a whole change: the fleet reads, delivery and local impact; with none it is bare pacto mcp, which answers who a change breaks from the contracts in its folder. " +
			"It never holds a token: the agent signs in with its own identity. " +
			"What the agent is told about acting goes to stderr; with --output-format json both come as one document.",
		Example: `  # A stdio server on this machine that serves a whole change
  pacto mcp config --registry ghcr.io/acme

  # Bare pacto mcp: who a change breaks, from the contracts in its folder
  pacto mcp config

  # The dashboard's /mcp, narrowed to reads
  pacto mcp config --url https://pacto.example.com --scope read-only`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if url == "" {
				v, _ := ci.ResolveRegistry(registry, ci.Value{}, ci.Detect(os.Getenv), nil)
				registry = v.Value
			}
			c, err := dashboard.ConnectRecipe(url, scope, registry)
			if err != nil {
				return err
			}
			if f, _ := cmd.Flags().GetString(outputFormatKey); f == "json" {
				return printJSON(cmd, c)
			}
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), c.Note)
			return printJSON(cmd, c.Client)
		},
	}
	cmd.Flags().StringVar(&url, "url", "", "the dashboard's origin, such as https://pacto.example.com, whose /mcp the agent connects to; empty configures a stdio pacto mcp")
	cmd.Flags().StringVar(&scope, "scope", "", "with --url, narrows the tools the agent's grant allows: read-only or authoring")
	cmd.Flags().StringVar(&registry, "registry", "", "the registry the services publish to: the stdio server then serves the fleet reads and delivery too; empty reads the one pacto ci resolves from the CI environment")
	return cmd
}

// buildMCPServer constructs the MCP server the invocation selected (RunE
// checked the combination): the catalog from explicit roots, the publish
// server, or the contract tools composed with any of fleet, delivery and a
// bundle's operations.
func buildMCPServer(cmd *cobra.Command, svc *app.Service, version string, args []string, d deps) (*mcpsdk.Server, error) {
	// A tag is refused at startup, as pacto init refuses it, so no tool
	// classifies with the default while another fails on every call.
	ref, _ := cmd.Flags().GetString("external-catalog")
	if err := app.CheckExternalCatalogRef(cmp.Or(ref, svc.ExternalCatalogRef)); err != nil {
		return nil, err
	}
	roots, _ := cmd.Flags().GetStringArray("root")
	deliveryMode, _ := cmd.Flags().GetBool("delivery")
	publishMode, _ := cmd.Flags().GetBool("publish")
	switch {
	case publishMode:
		return pactomcp.NewPublishServer(version, mcpPublish(svc, d), mcpAuthoring(cmd, svc)), nil
	case cmd.Flags().Changed("root"):
		cat, err := buildCatalog(cmd, svc, roots)
		if err != nil {
			return nil, err
		}
		return pactomcp.NewCatalogServer(version, cat), nil
	}
	m, err := mcpModes(cmd, svc, version, args, d)
	if err == nil && deliveryMode {
		m.Delivery, err = buildDeliveryMode(cmd, svc, d, m.Fleet)
		if _, derr := d.newDynamic(); m.Delivery == nil && derr != nil {
			m.DeliveryUnserved = deliveryUnserved(derr)
		}
	}
	if err != nil {
		return nil, err
	}
	return pactomcp.New(version, mcpAuthoring(cmd, svc), m)
}

// mcpModes builds the modes every request shares: the fleet over one
// refreshing snapshot and the bundle's operations. Delivery is per caller.
func mcpModes(cmd *cobra.Command, svc *app.Service, version string, args []string, d deps) (pactomcp.Modes, error) {
	transport, _ := cmd.Flags().GetString("transport")
	fleetMode, _ := cmd.Flags().GetBool("fleet")
	m := pactomcp.Modes{Transport: transport, Door: doorRecipes(svc, d)}
	var err error
	if fleetMode {
		if m.Fleet, err = buildFleetMode(cmd, svc, d); err != nil {
			return m, err
		}
	} else if transport == "stdio" {
		m.LocalImpact = localImpactMode(cmd, svc, d)
	}
	if len(args) > 0 {
		m.Bundle, err = buildBundleMode(cmd, svc, version, args[0])
	}
	m.Feedback = mcpFeedbackSink(cmd, d)
	switch {
	case transport == "stdio":
		m.Blocks = mcpBlocks(cmd, svc, d, m.Fleet)
	case m.Fleet != nil && m.Fleet.Opts.View != nil:
		drafts, derr := mcpDrafts(cmd, "")
		m.Blocks, err = remoteBlocks(svc, d.blockKernel(svc), m.Fleet, flagString(cmd)("detected"), flagString(cmd)("registry"), flagString(cmd)("delivery-trust"), drafts), errors.Join(err, derr)
	}
	return m, err
}

// mcpBlocks serves the block tools over the kernel on a stdio server: the
// planners read this machine's cluster and folders, and every write is an
// agent's draft signed only by an ambient OIDC token, as pacto block
// publish --draft writes it. Over HTTP a caller would borrow those, so
// there only the reads serve, narrowed by each caller's fleet view. With
// the fleet f a plan reads f's snapshot, as over HTTP, so an edit's impact
// and the plan's impact come from the one snapshot capabilities reports as
// fleet (cold test r15 C19).
func mcpBlocks(cmd *cobra.Command, svc *app.Service, d deps, f *pactomcp.FleetMode) *pactomcp.BlockMode {
	trust, _ := cmd.Flags().GetString("delivery-trust")
	detected, _ := cmd.Flags().GetString("detected")
	backstageURL, _ := cmd.Flags().GetString("backstage-url")
	base := app.DeclareRequest{DeliveryTrust: trust, Detected: detected, BackstageURL: backstageURL}
	base.Signing.FulcioURL, base.Signing.RekorURL = signing.PublicFulcio, signing.PublicRekor
	// The same root pacto block plan --trusted-root verifies imports with.
	base.Signing.TrustedRoot, _ = cmd.Flags().GetString("trusted-root")
	base.Signing.Key, _ = cmd.Flags().GetString("sign-key")
	base.KeyTransparency(false)
	accept := app.AcceptOptions{Trust: publisherTrust(cmd, fleetDeps(), ""), Getenv: os.Getenv, Agent: true}
	accept.Signing = base.Signing
	registry, _ := cmd.Flags().GetString("registry")
	trustFile, _ := cmd.Flags().GetString("trust-file")
	// A held write outlives the session as a pending draft, as a dashboard
	// proposal does (cold test r14); with no registry it lasts the session.
	pending, _ := mcpDrafts(cmd, registry)
	return &pactomcp.BlockMode{Kernel: d.blockKernel(svc), Writes: true, Registry: registry, Pending: pending, PreviewOffering: svc.PreviewOffering, Caller: func(ctx context.Context, c block.Change, a block.Approval) (context.Context, error) {
		req := base
		req.Registry, req.Version, req.Owner, req.Draft = c.Registry, c.Version, c.Owner, a.Agent
		if f != nil {
			if q, qerr := f.Src(ctx); qerr == nil {
				req.Fleet = q.Snapshot() // a fleet that fails to read leaves the impact unknown, never none
			}
		}
		bc, err := blockCallerFor(ctx, svc, req, c, app.RunTrust{}, cmd.ErrOrStderr())
		bc.Accept = accept
		if err == nil && trustFile != "" { // the trust pacto block plan --trust-file judges with (unified audit W25)
			bc.Facts, err = trustFacts(trustFile)
		}
		if err == nil && c.Kind == block.KindAdoption {
			bc.Delivery, _, err = deliveryClient(cmd, d)
		}
		return app.WithBlockCaller(ctx, bc), err
	}, Sandbox: func(ctx context.Context, namespace, name, class string) (context.Context, error) {
		c, _, err := deliveryClient(cmd, d)
		bc := app.BlockCallerOf(ctx)
		bc.Sandbox = app.BlockSandbox{Delivery: c, Namespace: namespace, Stage: name, Class: class}
		return app.WithBlockCaller(ctx, bc), err
	}, Live: func(ctx context.Context) (context.Context, error) {
		dyn, err := d.newDynamic()
		if err != nil {
			return ctx, refusal.New(refusal.ClusterUnreachable, "live", "the live leg reads the cluster your kubeconfig reaches: "+err.Error())
		}
		bc := app.BlockCallerOf(ctx)
		bc.LiveCluster = app.NewKubeLive(dyn)
		return app.WithBlockCaller(ctx, bc), nil
	}}
}

// remoteBlocks serves the block tools over HTTP: the reads, narrowed by
// each caller's fleet view, and pacto_block_plan for every kind, answered
// as the caller's draft that waits for a person (remoteBlockCaller). No
// publish, no approve. registry is the installation's (the dashboard's
// --registry, as pacto mcp --registry names it; "" for none): a plan reads only it, and
// a change that names none plans against it; trust is the trust config
// file the server was started with (--delivery-trust).
func remoteBlocks(svc *app.Service, k *block.Kernel, f *pactomcp.FleetMode, detected, registry, trust string, drafts *draftstore.Store) *pactomcp.BlockMode {
	b := pactomcp.ViewedBlocks(k, f)
	var members pactomcp.ClustersProvider
	if f != nil {
		members = f.Opts.Clusters
	}
	b.Plans, b.Drafts, b.Caller, b.Pending, b.Registry = true, true, remoteBlockCaller(svc, detected, registry, trust, members), drafts, registry
	return b
}

// mcpDrafts is the store --drafts-registry names, else fallback, written
// with this machine's registry credentials; nil without either.
func mcpDrafts(cmd *cobra.Command, fallback string) (*draftstore.Store, error) {
	registry, _ := cmd.Flags().GetString("drafts-registry")
	if registry = cmp.Or(registry, fallback); registry == "" {
		return nil, nil
	}
	ttl, _ := cmd.Flags().GetDuration("drafts-ttl")
	if err := draftstore.CheckTTL(ttl); err != nil {
		return nil, fmt.Errorf("--drafts-ttl: %w", err)
	}
	s, err := openDrafts(registry)
	if s != nil {
		s.TTL = ttl
	}
	return s, err
}

// remoteBlockCaller is what an HTTP caller's plan reads: the registry the
// change names, the caller's view of the fleet, the cluster through the
// caller's own credential (nil for a token that reads the fleet only) and
// the installation detected names; never this server's working tree,
// kubeconfig or cluster credentials. So a start that reads a folder or
// another registry, or a registry other than the installation's, is
// refused (remoteStart), and what only this server's credentials read (a
// placement's target cluster, the objects Pacto manages) stays unread. A
// change that names no registry plans against registry, the installation's
// own: an agent on the dashboard's /mcp knows no registry host, and the
// platform map, gates and sources it plans against live there. A producer
// or cluster-member change resolves its members from members, the hub's
// list as pacto_fleet_clusters shows it to the caller (nil leaves the
// caller's own credential to read them): a caller's token reads no join
// records, and the list it may see names no more than that tool does. A
// golden path is verified with the template keys of trust, the server's
// own trust config ("" reads $PACTO_DELIVERY_TRUST), as the refusal's next
// step says.
func remoteBlockCaller(svc *app.Service, detected, registry, trust string, members pactomcp.ClustersProvider) func(ctx context.Context, c block.Change, a block.Approval) (context.Context, error) {
	return func(ctx context.Context, c block.Change, a block.Approval) (context.Context, error) {
		if rf := remoteStart(c, registry); rf != nil {
			return ctx, rf
		}
		c.Registry = cmp.Or(c.Registry, registry)
		who := reviewedFrom(ctx)
		var dyn dynamic.Interface
		if who.own != nil {
			dyn = who.own.Dynamic
		}
		req := app.DeclareRequest{Registry: c.Registry, Version: c.Version, Owner: c.Owner, Draft: a.Agent, Detected: detected, DeliveryTrust: trust, Fleet: pactomcp.ViewSnapshot(ctx)}
		bc, err := blockCallerOn(ctx, svc, req, c, app.RunTrust{}, io.Discard, dyn)
		bc.OpenAPI, bc.Objects, bc.Managed = nil, nil, nil
		if members != nil && (c.Kind == block.KindProducer || c.Kind == block.KindClusterMember) {
			bc.Joins, bc.Members = nil, members
		}
		if who.delivery != nil && (c.Kind == block.KindEnvironmentOffering || c.Kind == block.KindAdoption) {
			bc.Delivery = who.delivery
		}
		bc.Accept = app.AcceptOptions{Getenv: os.Getenv, Agent: true}
		return app.WithBlockCaller(ctx, bc), err
	}
}

// remoteStart refuses over HTTP a change that reads what only this server
// holds: its folders, or a registry other than the installation's (an
// import, a catalog entry or a registry the caller names) with its registry
// credentials. registry is the installation's, "" when the server has none.
func remoteStart(c block.Change, registry string) *refusal.Refusal {
	next := ": plan it with pacto mcp --transport stdio beside you, or with pacto block plan on your machine"
	s, reg := c.Start, contract.TrimOCIScheme(c.Registry)
	switch {
	case reg != "" && registry == "":
		return refusal.New(refusal.ExecuteNeedsStdio, "registry", "over HTTP this server reads no registry you name, since it would read it with its own registry credentials"+next)
	case reg != "" && reg != registry && !strings.HasPrefix(reg, registry+"/"):
		return refusal.New(refusal.NotAllowed, "registry", "this server plans only under its installation's registry "+registry+", not "+reg+next)
	case s == nil:
		return nil
	case s.Scratch != nil && s.Scratch.Dir != "":
		return refusal.New(refusal.ExecuteNeedsStdio, "start.scratch.dir", "over HTTP a plan never reads this server's folders"+next)
	case s.UpgradeOrigin != nil:
		// The merge reads the service's working tree, with the team's own
		// edits, which only the folder holds.
		return refusal.New(refusal.ExecuteNeedsStdio, "start.upgrade_origin", "over HTTP a plan never reads this server's folders, "+
			"and an upgrade merges the golden path's change over the service's own files in its folder"+next)
	case s.Import != nil || s.Catalog != nil:
		return refusal.New(refusal.ExecuteNeedsStdio, "start", "over HTTP an import or a catalog entry would be read with this server's registry credentials, which you would borrow"+next)
	}
	return nil
}

// stdioReached reads delivery for reached as this process's own user, over
// stdio only: an HTTP server's callers are not that user.
func stdioReached(cmd *cobra.Command, d deps, transport string) pactomcp.ReachedReader {
	if transport != "stdio" {
		return nil
	}
	return attachReached(cmd, d)
}

// stdioErrorBudgets reads the Stages' error budgets as this process's own
// user, over stdio only, as stdioReached reads delivery.
func stdioErrorBudgets(d deps, transport string) pactomcp.ErrorBudgetReader {
	if transport != "stdio" {
		return nil
	}
	return stageErrorBudgets(d)
}

// stdioBackups reads the backups of a namespace as this process's own user,
// over stdio only, as stdioReached reads delivery.
func stdioBackups(d deps, transport string) fleet.BackupReader {
	if transport != "stdio" {
		return nil
	}
	return func(ctx context.Context, ns string) ([]fleet.BackupRun, []fleet.ContinuousLog, error) {
		dyn, err := d.newDynamic()
		if err != nil {
			return nil, nil, errors.New("no cluster to read the backups from: " + err.Error())
		}
		return delivery.BackupReader((&app.Delivery{Dynamic: dyn}).Day2Facts)(ctx, ns)
	}
}

// buildFleetMode serves the fleet tools over a snapshot that rebuilds after
// the dashboard's refresh interval. The first build fails startup; later ones
// run on the command's lifetime context, never a request's, so a cancelled call
// cannot abort the build other sessions wait on.
func buildFleetMode(cmd *cobra.Command, svc *app.Service, d deps) (*pactomcp.FleetMode, error) {
	fopts := mcpFleetOptions(cmd)
	if transport, _ := cmd.Flags().GetString("transport"); transport != "stdio" && len(fopts.TargetSnapshot) > 0 {
		return nil, errMCPTargetSnapshotHTTP
	}
	if _, err := impactSnapshotAuto(cmd); err != nil {
		return nil, err
	}
	src, err := mcpFleetSource(cmd.Context(), func(ctx context.Context) (*fleet.FleetSnapshot, error) {
		return svc.Fleet(ctx, fopts)
	}, fleetRefreshInterval, time.Now)
	if err != nil {
		return nil, err
	}
	view, home := mcpFleetView(cmd, svc, d)
	url, _ := cmd.Flags().GetString("dashboard-url")
	// view is nil for an HTTP server without --auth-issuer too, so only the
	// transport says whether the caller is this process's own user.
	transport, _ := cmd.Flags().GetString("transport")
	// The Audit log reads the repositories --oci names, as pacto fleet audit does.
	audit, _ := dashboardAudit(cmd.Context(), fopts.OCIRefs, "", provenanceVerdict(fopts.Provenance), nil)
	return &pactomcp.FleetMode{Src: src, Live: liveFleet(fopts), Refresh: fleetRefreshInterval, TurnedOnBy: cmd.Annotations[fleetTurnedOnBy], Index: fopts.ReadIndex, Opts: pactomcp.FleetOptions{
		Audit: audit,
		// Under a view the new revision is never added: the rebuild would read
		// the unrestricted sources.
		Impact: mcpImpactProvider(cmd, svc, d, view == nil, transport == "stdio"), View: view, DashboardURL: url,
		Reached:            stdioReached(cmd, d, transport),
		ErrorBudgets:       stdioErrorBudgets(d, transport),
		Backups:            stdioBackups(d, transport),
		Stats:              mcpStatsProvider(cmd, svc, transport == "stdio", home),
		Runs:               mcpRepositoryRuns(cmd, svc, transport == "stdio"),
		Records:            factsRecords(mcpRecordsReader(cmd, svc, transport == "stdio")),
		InstallationConfig: svc.InstallationConfig(fopts.Detected),
		Clusters:           mcpClusters(svc, d, fopts.ClusterJoins, view != nil),
		Export:             mcpExport(svc, d, transport, fopts.ClusterJoins),
	}}, nil
}

// localImpactMode is what bare pacto mcp over stdio serves pacto_impact
// over (decision D6): the snapshot of the --local folders (default .), the
// one pacto impact --local . reads.
func localImpactMode(cmd *cobra.Command, svc *app.Service, d deps) *pactomcp.FleetMode {
	fopts := mcpFleetOptions(cmd)
	src := func(ctx context.Context) (*fleet.Query, error) {
		snap, err := svc.Fleet(ctx, fopts)
		if err != nil {
			return nil, err
		}
		return fleet.NewQuery(snap), nil
	}
	return &pactomcp.FleetMode{Src: src, Opts: pactomcp.FleetOptions{Impact: mcpImpactProvider(cmd, svc, d, true, true)}}
}

// liveFleet reports whether some source of fopts reads a system that changes
// while the server runs: Kubernetes, an Evidence Server, Mira or a registry.
// Local folders, trace files and state files change only when read again.
func liveFleet(fopts app.FleetOptions) bool {
	return fopts.IncludeK8s || len(fopts.K8sContexts)+len(fopts.EvidenceURLs)+len(fopts.MiraURLs)+len(fopts.OCIRefs) > 0
}

// errMCPTargetSnapshotHTTP refuses --target-snapshot on a server that answers
// over HTTP: restriction reviews a viewer in this cluster only.
var errMCPTargetSnapshotHTTP = errors.New("this server answers over HTTP, and reading another cluster's snapshot for a signed-in viewer " +
	"needs a review in that cluster; serve target snapshots over stdio")

// mcpFleetOptions is fleetOptions for the fleet server. Over HTTP every caller
// reads the snapshot as this process, so the server scans the working
// directory's bundles only when --local says so; stdio keeps `--local .`.
func mcpFleetOptions(cmd *cobra.Command) app.FleetOptions {
	fopts := longRunning(fleetOptions(cmd))
	if transport, _ := cmd.Flags().GetString("transport"); transport != "stdio" && !cmd.Flags().Changed("local") {
		fopts.LocalRoots = nil
	}
	return fopts
}

// mcpFleetSource builds the first snapshot (its error fails startup) and
// returns a source that rebuilds when a call arrives at least interval after
// the last attempt, successful or not, so a broken source is retried once per
// interval, never per call. A failed rebuild keeps the last good snapshot.
// ponytail: lazy, not a ticker, so an idle stdio session never polls a cluster.
func mcpFleetSource(life context.Context, build fleet.Builder, interval time.Duration, now func() time.Time) (pactomcp.FleetQuerySource, error) {
	mgr := fleet.NewManager(build, fleet.ManagerOptions{Now: now, RefreshInterval: interval})
	if err := mgr.Refresh(life); err != nil {
		return nil, err
	}
	var mu sync.Mutex
	last := now()
	return func(ctx context.Context) (*fleet.Query, error) {
		mu.Lock()
		due := now().Sub(last) >= interval
		if due {
			last = now()
		}
		mu.Unlock()
		if due {
			// The build runs on life; the call waits for it only as long as its
			// own context lives, then answers from the last good snapshot.
			done := make(chan struct{})
			go func() {
				_ = mgr.Refresh(life) // a failure keeps the last good snapshot
				close(done)
			}()
			select {
			case <-done:
			case <-ctx.Done():
			}
		}
		return mgr.Query()
	}, nil
}

// errDashboardURLNeedsFleet: only the fleet tools answer with entities to link.
var errDashboardURLNeedsFleet = errors.New("--dashboard-url needs --fleet: only the fleet tools link answers to a dashboard")

// errStatsRegistryNeedsFleet: pacto_stats registers on the fleet server only.
var errStatsRegistryNeedsFleet = errors.New("--stats-read-registry needs --fleet: pacto_stats is a fleet tool")

// errReviewNeedsFleet: only the fleet tools review a caller's namespaces.
var errReviewNeedsFleet = errors.New("--review needs --fleet: only the fleet tools review which namespaces a caller may read")

// checkFleetOnlyFlags refuses a flag only the fleet tools read when the
// server has none, so it is never silently ignored, and checks --review
// before any source is built.
// fleetSourceFlags are the flags that name where a fleet is read from: any of
// them, or --registry, serves the fleet reads without --fleet.
var fleetSourceFlags = []string{"target-state", "tf-state", "evidence-url", "service-map-source", "backstage-url", "opencost", "traces", "oci", "cache", "k8s", "context", "detected", "target-snapshot", "discover", "index"}

// fleetTurnedOnBy is the annotation impliedFleet records the flag that
// turned on --fleet under.
const fleetTurnedOnBy = "pacto.fleet.turnedOnBy"

// impliedFleet turns on --fleet when the server is told where a fleet is
// (cold test 6, B5): a registry or a fleet source means the agent's flow reads
// it, so a server given one never answers that pacto_fleet_get is not served.
// The catalog (--root) and the publish server keep their own tool sets.
// The registry also feeds the fleet (cold test r14 C19): with no --index,
// the fleet reads <registry>/pacto-index, the organization index every
// pacto push there writes, so pacto_fleet_get finds what the registry
// publishes.
func impliedFleet(cmd *cobra.Command, publishMode bool) {
	f := cmd.Flags()
	if publishMode || f.Changed("root") {
		return
	}
	r, _ := f.GetString("registry")
	if !f.Changed("fleet") && (r != "" || slices.ContainsFunc(fleetSourceFlags, f.Changed)) {
		by := "--registry"
		if i := slices.IndexFunc(fleetSourceFlags, f.Changed); i >= 0 {
			by = "--" + fleetSourceFlags[i]
		}
		_ = f.Set("fleet", "true") // a bool flag always takes "true"
		// pacto_capabilities says which flag turned it on (cold test r15 M21)
		if cmd.Annotations == nil {
			cmd.Annotations = map[string]string{}
		}
		cmd.Annotations[fleetTurnedOnBy] = by
	}
	if on, _ := f.GetBool("fleet"); on && r != "" && !f.Changed("index") {
		_ = f.Set("index", tasks.IndexOf(r)) // a bad registry fails where the block tools read it
	}
}

func checkFleetOnlyFlags(cmd *cobra.Command, fleetMode bool) error {
	switch {
	case fleetMode:
		mode, _ := cmd.Flags().GetString("review")
		return checkReview(mode, flagNamespaces(cmd))
	case cmd.Flags().Changed("review"):
		return errReviewNeedsFleet
	case cmd.Flags().Changed("dashboard-url"):
		return errDashboardURLNeedsFleet
	case cmd.Flags().Changed("stats-read-registry"):
		return errStatsRegistryNeedsFleet
	}
	return nil
}

// checkMCPMode rejects --root or --publish beside any other mode: each
// selects a server of its own, so honouring one and dropping the rest would
// hand a client a server it did not ask for. A bundle reference, --fleet and
// --delivery combine in one server.
func checkMCPMode(hasBundle, hasRoots, fleetMode, deliveryMode, publishMode bool) error {
	var selected []string
	for _, m := range []struct {
		on   bool
		name string
	}{{hasBundle, "a bundle reference"}, {hasRoots, "--root"}, {fleetMode, "--fleet"}, {deliveryMode, "--delivery"}, {publishMode, "--publish"}} {
		if m.on {
			selected = append(selected, m.name)
		}
	}
	if len(selected) > 1 && (hasRoots || publishMode) {
		return fmt.Errorf("%s cannot be combined: --root and --publish each select an MCP server of their own, so pass them alone",
			strings.Join(selected, ", "))
	}
	return nil
}

// buildDeliveryMode serves the delivery tools for the kubeconfig's caller.
// Write tools register only when the apiserver says the caller is an agent:
// an agent must run under its own identity, and a person's credentials get
// the read-only surface. The read tools run the dashboard's routes over fm,
// the fleet mode when there is one. With no cluster to read (no kubeconfig)
// it serves no delivery, says so on stderr and pacto_capabilities answers
// delivery false: the rest of the server still starts (flow audit C17).
func buildDeliveryMode(cmd *cobra.Command, svc *app.Service, d deps, fm *pactomcp.FleetMode) (*pactomcp.DeliveryMode, error) {
	if _, err := d.newDynamic(); err != nil {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "pacto mcp: "+deliveryUnserved(err)+"; pacto_capabilities answers delivery false with this reason")
		return nil, nil
	}
	c, _, err := deliveryClient(cmd, d)
	if err != nil {
		return nil, err
	}
	caller, err := c.WhoAmI(cmd.Context())
	if err != nil {
		return nil, err
	}
	cluster, _ := d.clusterConfig() // nil: delivery reads skip discovery and cannot list namespaces
	id := baseDashboardIdentity(cluster, d, c.Trust, c.PolicyNamespace)
	// Over stdio the caller is this process's own user: members a hub
	// detection names read unrestricted, as pacto delivery plan reads them.
	id.members = newMemberDelivery(svc, mcpFleetOptions(cmd).ClusterJoins)
	// The kubeconfig user reads every other context the fleet reads with
	// that context's own credentials, as the fleet does.
	id.entries = memoEntries(fleetEntries(svc, d, mcpFleetOptions(cmd)))
	reads := mcpDeliveryReads(id, fm, deliveryNarrowing(flagNamespaces(cmd)))
	if fm != nil { // pacto_fleet_facts' live facts read this caller's delivery as the dashboard's GET /api/facts does
		fm.Opts.Live = mcpFactsLive(id, fm, deliveryNarrowing(flagNamespaces(cmd)), false, nil)(c, "")
		fm.Opts.AffectedGates = mcpAffectedGates(id, fm, deliveryNarrowing(flagNamespaces(cmd)))(c, "")
	}
	return &pactomcp.DeliveryMode{API: mcpDelivery{Delivery: c, members: id.members}, Writes: caller.Class == delivery.ClassAgent, Caller: caller,
		Reads: reads(c, ""), CallerAt: time.Now(), Installed: id.installedProbe(), InstalledAt: id.installedAt(), Refs: c}, nil
}

// deliveryUnserved is why --delivery serves no delivery tools when the
// kubeconfig names no cluster to read: the stderr line and
// pacto_capabilities' deliveryReason say it alike.
func deliveryUnserved(err error) string {
	return "--delivery serves no delivery tools, since the kubeconfig names no cluster to read (" + err.Error() +
		"): point KUBECONFIG or --context at the hub that runs pacto-operator, then restart this server"
}

// mcpDelivery adapts app.Delivery to the MCP tools' interface. members
// plans member requests, narrowed by scope when set (else as the server's
// own user); nil reads no members.
type mcpDelivery struct {
	*app.Delivery
	members *memberDelivery
	scope   func(context.Context, *app.MemberPlanOptions)
}

func (m mcpDelivery) Plan(ctx context.Context, req delivery.Request) (delivery.PlanAnswer, error) {
	if memberRequest(req) {
		return m.members.plan(ctx, req, func(o *app.MemberPlanOptions) {
			if m.scope != nil {
				m.scope(ctx, o)
			}
		})
	}
	p, _, err := m.Delivery.Plan(ctx, req)
	return p, err
}

// mcpTransports is the closed --transport vocabulary. checkMCPTransport
// validates against it and shell completion offers it, so the two cannot drift.
var mcpTransports = []string{"stdio", "http"}

// checkMCPTransport rejects an unknown -t value. Falling back to stdio would
// hand the client a transport it never asked for and report success doing it,
// so a typo has to fail before anything is resolved or served.
func checkMCPTransport(transport string) error {
	if slices.Contains(mcpTransports, transport) {
		return nil
	}
	return fmt.Errorf("unsupported transport %q: only \"stdio\" and \"http\" are supported", transport)
}

// errDeliveryOverHTTP refuses to serve the delivery tools to unauthenticated
// remote callers: every caller would act as this process's own identity, so a
// person's or an agent's request could not be told apart from the server's.
// With --auth-issuer and token exchange each request acts as its caller.
var errDeliveryOverHTTP = errors.New("--delivery over HTTP needs --auth-issuer, --resource and token exchange, so every request " +
	"acts as its own caller; without them run `pacto mcp --delivery` over stdio beside the agent, under the agent's own credentials")

// errPublishOverHTTP refuses to serve the publish tools to remote callers:
// every caller would publish with this process's registry credentials.
var errPublishOverHTTP = errors.New("--publish serves stdio only: over HTTP every caller would publish with this process's " +
	"registry credentials; run `pacto mcp --publish` beside the agent, under the agent's own credentials")

// checkTransportOnly refuses --publish over HTTP and --owner-policy over
// stdio, and hands an HTTP server its owner policy mount.
func checkTransportOnly(cmd *cobra.Command, svc *app.Service, transport string, publishMode bool) error {
	path, _ := cmd.Flags().GetString("owner-policy")
	switch {
	case publishMode && transport != "stdio":
		return errPublishOverHTTP
	case path != "" && transport == "stdio":
		return errOwnerPolicyOverStdio
	case cmd.Flags().Changed("sign-key") && transport != "stdio":
		return errSignKeyOverHTTP
	case cmd.Flags().Changed("trust-file") && transport != "stdio":
		return errTrustFileOverHTTP
	}
	svc.OwnerPolicyPath = cmp.Or(path, svc.OwnerPolicyPath)
	return nil
}

// errSignKeyOverHTTP refuses an agent key over HTTP, where no tool
// publishes: every caller would sign with this process's key.
var errSignKeyOverHTTP = errors.New("--sign-key serves stdio only: over HTTP a plan is a draft that waits for a person, and every caller would sign with this process's key")

// errTrustFileOverHTTP refuses a local trust list over HTTP, where every
// plan is judged with the installation --detected names.
var errTrustFileOverHTTP = errors.New("--trust-file serves stdio only: over HTTP a plan is judged with the trust of the installation --detected names")

// errOwnerPolicyOverStdio refuses a local owner policy file beside the agent:
// whoever runs the agent could name themselves an approver, so stdio reads
// the policy only from the signed target snapshots.
var errOwnerPolicyOverStdio = errors.New("--owner-policy serves HTTP only: over stdio the owner policy is read from the signed target snapshots, " +
	"never from a file the agent's user writes")

// mcpAuthoring is what every server's authoring tools get. pacto_edit and
// pacto_check serve stdio only: over HTTP every caller would read and write
// this process's folders and follow refs with its registry credentials, so
// Remote leaves only pacto_schema there. Over stdio --external-catalog is
// the catalog a new contract's external systems are classified with.
func mcpAuthoring(cmd *cobra.Command, svc *app.Service) pactomcp.Authoring {
	transport, _ := cmd.Flags().GetString("transport")
	if ref, _ := cmd.Flags().GetString("external-catalog"); ref != "" {
		svc.ExternalCatalogRef = ref
	}
	return pactomcp.Authoring{Validate: svc.ValidationReport, Remote: transport != "stdio",
		Build: ci.Build{Version: cmd.Annotations[buildVersionKey], Commit: cmd.Annotations[buildCommitKey]}}
}

// The build pacto mcp was built from, as its annotations carry it:
// pacto_ci_init pins the action pacto ci init pins (ci.Build).
const (
	buildVersionKey = "pacto.build.version"
	buildCommitKey  = "pacto.build.commit"
)

// mcpPublish adapts Service.Publish to the publish tools.
func mcpPublish(svc *app.Service, d deps) pactomcp.PublishFunc {
	return func(ctx context.Context, a pactomcp.PublishArgs, plan bool) (*publish.Result, error) {
		return d.publish(svc, ctx, app.PublishOptions{Path: a.Path, Revision: a.Revision, Plan: plan,
			Image: a.Image, Registry: a.Registry, SignKey: a.SignKey, NoTransparencyLog: a.NoTransparencyLog,
			Getenv: os.Getenv}) // the pull-request refusal reads the runner, as pacto publish does
	}
}

// errRootNeedsRef is returned when catalog mode was selected without a usable
// reference. An empty root set fails closed: an empty catalog would otherwise
// read as an authoritative "there is nothing here".
var errRootNeedsRef = errors.New("--root needs a reference: a local bundle path or an oci:// reference")

// buildCatalog resolves the requested roots into a frozen catalog session,
// exactly once, before any client can connect.
//
// Resolution goes through the service's catalog resolver, so reference parsing,
// registry credentials, the OCI cache, digest pinning and local hashing are the
// ones the rest of the CLI already uses. Nothing here re-implements them and
// nothing reaches a registry again once this returns.
func buildCatalog(cmd *cobra.Command, svc *app.Service, roots []string) (*catalog.Catalog, error) {
	if len(roots) == 0 {
		return nil, errRootNeedsRef
	}
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			return nil, errRootNeedsRef
		}
	}
	return catalog.Build(cmd.Context(), catalog.Request{
		Roots:    roots,
		Resolver: svc.CatalogResolver(),
	})
}

// buildBundleMode serves one bundle's OpenAPI operations and skills.
// selfComponents are the services of Pacto's own contracts (pactos/): the
// dashboard, the operator, the promoter and the Evidence Server. Their APIs
// reach agents as curated tools, never generated ones.
var selfComponents = []string{"pacto-dashboard", "pacto-operator", "pacto-promoter", "pacto-evidence"}

// selfWriteRoutes are routes only Pacto's own API serves: the block
// kernel's publish and the delivery operations, whose decision route
// approves. A copy of the dashboard bundle under another service name, or
// one that keeps only some of its routes, still declares one.
var selfWriteRoutes = regexp.MustCompile(`/api/block/publish$|/api/delivery/operations(/|$)`)

// isSelfAPI says bundle is Pacto's own: by service name, or by an OpenAPI
// interface that serves one of Pacto's write routes (a renamed copy).
func isSelfAPI(bundle *contract.Bundle) bool {
	if slices.Contains(selfComponents, bundle.Contract.Service.Name) {
		return true
	}
	for _, it := range capability.ToolsForContract(bundle.Contract, bundle.FS, true) {
		if it.Doc != nil && slices.ContainsFunc(it.Doc.Operations, func(op openapi.Operation) bool { return selfWriteRoutes.MatchString(op.Path) }) {
			return true
		}
	}
	return false
}

func buildBundleMode(cmd *cobra.Command, svc *app.Service, version, ref string) (*pactomcp.BundleMode, error) {
	bundle, err := svc.ResolveBundle(cmd.Context(), ref)
	if err != nil {
		return nil, err
	}
	if self, _ := cmd.Flags().GetBool("allow-self-api"); !self && isSelfAPI(bundle) {
		return nil, refusal.New(refusal.ArgumentInvalid, "bundle-ref", "Pacto's own API is served as curated tools; use pacto mcp --fleet --delivery "+
			"(--allow-self-api generates tools from "+bundle.Contract.Service.Name+"'s OpenAPI anyway, acting with this server's credential)")
	}
	authPairs, _ := cmd.Flags().GetStringArray("auth")
	creds, err := parseAuthFlags(authPairs)
	if err != nil {
		return nil, err
	}
	baseURL, _ := cmd.Flags().GetString("base-url")
	allowWrites, _ := cmd.Flags().GetBool("allow-writes")
	return &pactomcp.BundleMode{Bundle: bundle, Stderr: cmd.ErrOrStderr(), Opts: pactomcp.CapabilityOptions{
		BaseURL:     baseURL,
		Creds:       creds,
		AllowWrites: allowWrites,
		Version:     version,
	}}, nil
}

// mcpImpactProvider builds the impact provider for pacto_impact. It analyses
// over the snapshot the fleet tools answer from; with addMissing it adds the new
// revision, rebuilt from the same fleet source flags, when no source holds the
// changed service. Only a trusted server (stdio: the caller is this process's
// own user, as mcpAuthoring decides) reads a traces file, a local ref or
// delivery: over HTTP every caller would read them as this process.
// Extracted so the wiring is directly testable.
func mcpImpactProvider(cmd *cobra.Command, svc *app.Service, d deps, addMissing, trusted bool) func(ctx context.Context, snap *fleet.FleetSnapshot, req pactomcp.ImpactRequest) (*impact.Result, error) {
	fopts := mcpFleetOptions(cmd)
	if !trusted {
		// Over HTTP every caller would read the index as this process, and
		// addMissing is also true without --auth-issuer (buildFleetMode).
		fopts.Index = app.IndexNever
	}
	auto, _ := impactSnapshotAuto(cmd) // buildFleetMode refused a mix at startup
	return func(ctx context.Context, snap *fleet.FleetSnapshot, req pactomcp.ImpactRequest) (*impact.Result, error) {
		if req.Running && !addMissing {
			// A hidden target could hide a running revision, and an empty
			// running set reads as a first version.
			return nil, errRunningRestricted
		}
		req, err := refuseUntrustedImpact(req, trusted, snap)
		if err != nil {
			return nil, err
		}
		var traces []byte
		if req.TracesPath != "" {
			var err error
			if traces, err = os.ReadFile(req.TracesPath); err != nil {
				return nil, err
			}
			req.IncludeObserved = true
		}
		if req.Event != nil {
			opts := app.ImpactEventOptions{Event: *req.Event, Traces: traces}
			opts.ReadRegression = func(ctx context.Context, ev impact.Event) *impact.Regression {
				return mcpRegression(ctx, cmd, d, ev, trusted)
			}
			return svc.ImpactEventOnSnapshot(ctx, opts, snap)
		}
		// Only a trusted (stdio) server derives the change's target snapshot:
		// reading another cluster for a signed-in viewer needs a review there.
		opts := app.ImpactOptions{OldPath: req.OldRef, NewPath: req.NewRef, NewDirName: req.NewDirName, Domain: req.Domain, Fleet: fopts,
			IncludeObserved: req.IncludeObserved, Traces: traces, TargetSnapshotAuto: trusted && auto, Acceptances: trusted, Policy: req.Policy}
		if req.Running {
			if trusted {
				opts.RunningRegistries = runningRegistries(cmd)
			}
			// Over HTTP the running refs come from the caller's whole view
			// and only the host of the pinned new_ref is pulled from.
			return svc.ImpactRunning(ctx, opts, snap)
		}
		return svc.ImpactOnSnapshot(ctx, opts, snap, addMissing)
	}
}

// errRunningRestricted refuses a running question on a server whose answers
// are restricted to the caller's view.
var errRunningRestricted error = refusal.New(refusal.ArgumentInvalid, "running", "running needs every target of the service, and your view hides some")

// refuseUntrustedImpact keeps an HTTP caller from naming a file path, a
// local ref or a revision outside their fleet view: the server would read
// them with its own access. Over HTTP the returned request carries each
// revision's pinned ResolvedRef in place of the caller's string. Each
// refusal is ArgumentInvalid, so a remote caller reads it as it is: only a
// call's plain error reads fixed words over HTTP (sec-c p12 fixF).
func refuseUntrustedImpact(req pactomcp.ImpactRequest, trusted bool, snap *fleet.FleetSnapshot) (pactomcp.ImpactRequest, error) {
	switch {
	case trusted:
		return req, nil
	case req.TracesPath != "":
		return req, refusal.New(refusal.ArgumentInvalid, "traces", "this server answers over HTTP: it reads no file path a caller names")
	case req.Event != nil:
		return req, nil
	case req.Running:
		if graph.ParseDependencyRef(req.NewRef).IsLocal() {
			return req, refusal.New(refusal.ArgumentInvalid, "new_ref", "this server answers over HTTP: pass an oci:// reference")
		}
		pinned, err := pinVisibleRef(snap, req.NewRef)
		if err != nil {
			return req, refusal.New(refusal.ArgumentInvalid, "new_ref", "new_ref "+err.Error())
		}
		req.NewRef = pinned
		return req, nil
	case graph.ParseDependencyRef(req.OldRef).IsLocal() || graph.ParseDependencyRef(req.NewRef).IsLocal():
		return req, refusal.New(refusal.ArgumentInvalid, "old_ref", "this server answers over HTTP: pass oci:// references for old_ref and new_ref")
	}
	var err error
	req.OldRef, req.NewRef, err = pinVisibleRefs(snap, req.OldRef, req.NewRef, "old_ref", "new_ref")
	if err != nil {
		arg, _, _ := strings.Cut(err.Error(), " ") // pinVisibleRefs names old_ref or new_ref first
		return req, refusal.New(refusal.ArgumentInvalid, arg, err.Error())
	}
	return req, nil
}

// mcpNoDelivery says why an HTTP server reads no delivery for its callers.
const mcpNoDelivery = "this server answers over HTTP and reads no delivery for its callers; " +
	"run pacto mcp --fleet over stdio beside the agent, under its own cluster credentials, to read delivery evidence"

// mcpRegression reads delivery about a regressed revision for a trusted
// caller, with the kubeconfig the server runs under, which is the caller's.
func mcpRegression(ctx context.Context, cmd *cobra.Command, d deps, ev impact.Event, trusted bool) *impact.Regression {
	if !trusted {
		return &impact.Regression{Unavailable: mcpNoDelivery}
	}
	return readRegression(ctx, cmd, d, ev)
}

// mcpFleetView narrows the fleet tools of a server whose callers sign in
// (HTTP with --auth-issuer) to what each caller's Kubernetes RBAC lets them
// read, asked in each cluster the fleet reads (--k8s, --context) with that
// context's own credentials about the person the apiserver reviewed for the
// request (remoteCaller). Other servers answer from the whole snapshot, as
// their single local user would read it. checkFleetOnlyFlags already checked
// --review. home is the sign-in cluster's cached id, which the stats
// provider reviews operation records in; nil without a view.
func mcpFleetView(cmd *cobra.Command, svc *app.Service, d deps) (pactomcp.FleetView, func(context.Context) (string, bool)) {
	transport, _ := cmd.Flags().GetString("transport")
	issuer, _ := cmd.Flags().GetString("auth-issuer")
	mode, _ := cmd.Flags().GetString("review")
	namespaces := flagNamespaces(cmd)
	if transport != "http" || issuer == "" {
		return nil, nil
	}
	cluster, _ := d.clusterConfig()
	home := newHomeCluster(cluster, d)
	fopts := mcpFleetOptions(cmd)
	_, _ = fmt.Fprint(cmd.ErrOrStderr(), mcpSignInLine(fopts))
	// A separate MCP server is no hub: its member clusters stay unreviewable.
	return viewerFleetView(clusterViewer(fleetEntries(svc, d, fopts), home, d, mode, namespaces, nil)), home.UID
}

// viewerFleetView narrows each request's fleet to what v lets the caller the
// apiserver (or the token review) named for it read; an unnamed request reads
// nothing.
func viewerFleetView(v *authn.Viewer) pactomcp.FleetView {
	return func(ctx context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) {
		p, ok := personFrom(ctx)
		if !ok {
			return nil, errNobodyReviewed
		}
		return v.Query(ctx, p, q)
	}
}

// remoteAuthoring is the contract tools of an HTTP server: pacto_schema.
func remoteAuthoring(svc *app.Service) pactomcp.Authoring {
	return pactomcp.Authoring{Validate: svc.ValidationReport, Remote: true}
}

// mcpSignInLine names the cluster an MCP server signs callers in against:
// always the current (or in-cluster) configuration, which --context never
// replaces. ServiceAccount and node identities and operation records are
// reviewed there only, so it warns when the fleet does not read it.
func mcpSignInLine(fopts app.FleetOptions) string {
	line := "Sign-in cluster: the current context; ServiceAccount and node identities and operation records are reviewed there only"
	if !fopts.IncludeK8s && len(fopts.K8sContexts) > 0 {
		line += ". The fleet does not read it: add --k8s, or such callers see no cluster"
	}
	return line + "\n"
}

// parseAuthFlags parses repeated name=value credential flags.
func parseAuthFlags(pairs []string) (capability.Credentials, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	creds := capability.Credentials{}
	for _, p := range pairs {
		name, value, ok := strings.Cut(p, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("invalid --auth %q: expected name=value", p)
		}
		creds[name] = value
	}
	return creds, nil
}

func runMCPServer(ctx context.Context, s mcpServe, stderr io.Writer) error {
	switch s.transport {
	case "http":
		addr := net.JoinHostPort(cmp.Or(s.host, "127.0.0.1"), strconv.Itoa(s.port))
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		if s.launch != "" {
			_, _ = fmt.Fprintf(stderr, "MCP server listening on http://%s/mcp   bearer: %s (this launch only)\n", addr, s.launch)
		} else {
			_, _ = fmt.Fprintf(stderr, "MCP server listening on http://%s/mcp\n", addr)
		}
		if s.remoteAuthoring {
			_, _ = fmt.Fprintln(stderr, "contract tools: pacto_schema only over HTTP; pacto_edit and pacto_check run beside the agent with pacto mcp over stdio")
		}
		return serveHTTP(ctx, mcpHandler(s), listener)
	case "stdio":
		_, _ = fmt.Fprintln(stderr, "MCP server running on stdio")
		return s.server.Run(ctx, &mcpsdk.StdioTransport{})
	}
	return checkMCPTransport(s.transport)
}

func serveHTTP(ctx context.Context, handler http.Handler, listener net.Listener) error {
	// Requests log through the command's logger, not the process default.
	base := logging.WithLogger(context.Background(), logging.LoggerFromContext(ctx))
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, BaseContext: func(net.Listener) context.Context { return base }}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(listener) }()

	select {
	case <-ctx.Done():
		return srv.Shutdown(context.Background())
	case err := <-errCh:
		return err
	}
}

// errNoStatsRegistryMCP is the D10 error of pacto_stats over stdio.
var errNoStatsRegistryMCP = errors.New("no stats registry: pass registry, start pacto mcp with --stats-read-registry or set PACTO_STATS_REGISTRY")

// errStatsRegistryOverHTTP: an HTTP caller cannot point the server's
// credentials at another repository.
var errStatsRegistryOverHTTP = errors.New("this server answers over HTTP: it reads only the stats repository it was started with")

// mcpStatsProvider answers pacto_stats. A trusted (stdio) server always
// serves it and reads the caller's registry argument, else
// --stats-read-registry, else $PACTO_STATS_REGISTRY. An HTTP server serves it
// only with --stats-read-registry and never reads the environment: a host
// that exports it for CI recording must not serve that repository to remote
// callers. A caller with a view is narrowed fail closed and reads only the
// operation records its own exchanged client may list, in home, the
// sign-in cluster whose cached id mcpFleetView read.
func mcpStatsProvider(cmd *cobra.Command, svc *app.Service, trusted bool, home func(context.Context) (string, bool)) pactomcp.StatsProvider {
	flag, _ := cmd.Flags().GetString("stats-read-registry")
	if !trusted && flag == "" {
		return nil
	}
	return func(ctx context.Context, _ *auth.TokenInfo, full, view *fleet.Query, req pactomcp.StatsRequest) (*pactomcp.StatsAnswer, error) {
		now := statsNow()
		if req.Registry != "" && !trusted {
			return nil, refusal.New(refusal.ArgumentInvalid, "registry", errStatsRegistryOverHTTP.Error())
		}
		repo := cmp.Or(req.Registry, flag)
		if repo == "" {
			repo = os.Getenv("PACTO_STATS_REGISTRY") // only a trusted server gets here without a flag
		}
		if repo == "" {
			return nil, refusal.New(refusal.ArgumentInvalid, "registry", errNoStatsRegistryMCP.Error())
		}
		q, err := statsQuery(req.Since, req.Until, req.By, req.Service, []string{req.Kinds}, now)
		if err != nil {
			return nil, err
		}
		scope, err := mcpStatsScope(full, view, req.Service)
		if err != nil {
			return nil, err
		}
		if q.Service, err = statsService(q.Service, full); err != nil {
			return nil, err
		}
		r := app.StatsRequest{Registry: repo, Query: q, Scope: scope, Now: now, Metric: req.Metric, Environment: req.Environment}
		// A signed-in caller's own exchanged client reviews the operation
		// records; without one there is no delivery, never the server's.
		if act := reviewedFrom(ctx).own; scope.Restricted && act != nil {
			r.Scope.NoDelivery, r.OperationAccess = "", operationAccess(act, full, home)
		}
		return mcpStatsAnswer(ctx, svc, r)
	}
}

// mcpStatsAnswer is the totals of r and, when r names a metric, the records
// behind it, from one read.
func mcpStatsAnswer(ctx context.Context, svc *app.Service, r app.StatsRequest) (*pactomcp.StatsAnswer, error) {
	if r.Metric == "" {
		st, err := svc.Stats(ctx, r)
		if err != nil {
			return nil, err
		}
		return &pactomcp.StatsAnswer{Stats: st}, nil
	}
	st, recs, err := svc.StatsRecords(ctx, r)
	if err != nil {
		return nil, err
	}
	return &pactomcp.StatsAnswer{Stats: st, Records: recs}, nil
}

// mcpRepositoryRuns reads the CI run records a repository listing joins
// from the stats repository pacto_stats reads: --stats-read-registry, else,
// over stdio only, $PACTO_STATS_REGISTRY; nil without one, so every last
// plan is unknown.
func mcpRepositoryRuns(cmd *cobra.Command, svc *app.Service, trusted bool) pactomcp.RunsReader {
	repo, _ := cmd.Flags().GetString("stats-read-registry")
	if repo == "" && trusted {
		repo = os.Getenv("PACTO_STATS_REGISTRY")
	}
	if repo == "" {
		return nil
	}
	return mcpRuns(func(ctx context.Context, sc stats.Scope) (*fleet.CIRuns, error) {
		return svc.RepositoryRuns(ctx, repo, sc)
	})
}

// mcpRecordsReader reads the stats repository pacto_fleet_facts counts its
// metrics over, as mcpRepositoryRuns names it; nil without one.
func mcpRecordsReader(cmd *cobra.Command, svc *app.Service, trusted bool) func(context.Context, []string) (stats.RecordSet, error) {
	repo, _ := cmd.Flags().GetString("stats-read-registry")
	if repo == "" && trusted {
		repo = os.Getenv("PACTO_STATS_REGISTRY")
	}
	if repo == "" {
		return nil
	}
	return func(ctx context.Context, names []string) (stats.RecordSet, error) {
		return svc.ReadRunRecords(ctx, repo, names)
	}
}

// mcpRuns is the Runs hook over read, under the scope mcpStatsScope gives
// the caller: a restricted caller reads only the records of the services
// its view places.
func mcpRuns(read func(context.Context, stats.Scope) (*fleet.CIRuns, error)) pactomcp.RunsReader {
	return func(ctx context.Context, full, view *fleet.Query) (*fleet.CIRuns, error) {
		sc, _ := mcpStatsScope(full, view, "") // no service filter, so no error
		return read(ctx, sc)
	}
}

// mcpStatsScope is what a caller sees: everything without a view; with one,
// only the services the view places and no operation records (the provider
// adds those the caller's own review allows). A service
// filter the view cannot place is the error pacto_fleet_get gives for an
// absent service, before any registry read.
func mcpStatsScope(full, view *fleet.Query, service string) (stats.Scope, error) {
	attribution := statsAttribution(full)
	if view == nil {
		return stats.Scope{Place: stats.FleetPlacement(full, nil), Snapshot: attribution}, nil
	}
	place := stats.FleetPlacement(full, view)
	if service != "" {
		if _, ok := place(service); !ok {
			return stats.Scope{}, &fleet.NotFoundError{Kind: "service", ID: service}
		}
	}
	return stats.Scope{Restricted: true, Place: place, NoDelivery: mcpNoDelivery, Snapshot: attribution, Names: stats.VisibleNames(view)}, nil
}
