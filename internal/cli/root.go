package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"golang.org/x/term"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/internal/ci"
	"github.com/trianalab/pacto/v5/internal/k8sclient"
	"github.com/trianalab/pacto/v5/internal/runtimewatch"
	"github.com/trianalab/pacto/v5/internal/runtimewatch/ebpf"
	"github.com/trianalab/pacto/v5/internal/runtimewatch/evalsink"
	"github.com/trianalab/pacto/v5/internal/update"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/doc"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/tasks"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

const outputFormatKey = "output-format"

// deps are what the commands reach beyond the process through: the update server, the terminal, the
// kernel, a cluster, the Docker Engine and the registry. NewRootCommand wires the real ones; a test builds
// a command with its own, so no test swaps package state.
type deps struct {
	checkForUpdate    func(current string) *update.CheckResult
	readPassword      func(fd int) ([]byte, error)
	buildStaticExport func(*dashboard.ServiceDetails, *dashboard.GlobalGraph) (map[string][]byte, error)
	// The runtime commands: the collector and a session touch the kernel, the dynamic client a cluster,
	// runAgent blocks until its context ends.
	newCollector func(ringbuf uint32) (runtimewatch.Collector, error)
	newDynamic   func() (dynamic.Interface, error)
	// clusterConfig is the ambient cluster config the dashboard builds callers' clients from (address and CA
	// only); served asks discovery whether an API group version is installed.
	clusterConfig func() (*rest.Config, error)
	// contextConfig is the config of one named kubeconfig context; inCluster is the pod's own config, an
	// error outside a pod.
	contextConfig func(string) (*rest.Config, error)
	inCluster     func() (*rest.Config, error)
	// resolveK8s resolves the kubeconfig contexts the fleet reads, once for its sources and its reviewers.
	resolveK8s func(svc *app.Service, ctx context.Context, includeCurrent bool, contexts []string) []app.K8sEntry
	served     func(*rest.Config, string) (bool, error)
	// dynamicFor builds a client from a caller's own config; newMCPAuth reads the remote MCP issuer.
	dynamicFor func(*rest.Config) (dynamic.Interface, error)
	newMCPAuth func(authn.MCPConfig) (mcpAuth, error)
	// freshLogin makes the person log in again for `pacto delivery approve`.
	freshLogin func(context.Context, authn.FreshConfig) (string, error)
	// newDeliveryRegistry is the read-only registry `pacto delivery` resolves artifacts through.
	newDeliveryRegistry func(insecureHosts ...string) app.DeliveryRegistry
	// revisionEvidence, when set, is what a client plan reads as a promote's
	// vulnerability evidence in place of the registry (app.Delivery.Vulnerabilities).
	revisionEvidence func(context.Context, delivery.Revision) (vuln.Evidence, []vuln.Exception)
	// newRecordRepo opens a repository delivery records are read from.
	newRecordRepo app.RecordRepo
	runAgent      func(context.Context, runtimewatch.Config)
	newDocker     func(socket string) *evalsink.Docker
	newSession    func(parent, name string) (ebpf.Session, error)
	setSubreaper  func() error
	notifySignals func(chan<- os.Signal, ...os.Signal)
	resolveBundle func(svc *app.Service, ctx context.Context, ref string) (*contract.Bundle, error)
	// publish runs `pacto publish`: it builds, signs and writes to a registry.
	publish func(svc *app.Service, ctx context.Context, opts app.PublishOptions) (*publish.Result, error)
	// ciPublish runs `pacto ci --publish`: it publishes every changed service of a repository.
	ciPublish func(svc *app.Service, ctx context.Context, opts app.CIPublishOptions) (*ci.Plan, error)
	// gitTransport carries `pacto block publish --pr`'s requests to the Git host (nil is http.DefaultTransport);
	// gitCredentialFill asks git's credential helper for the person's token (nil runs git credential fill).
	gitTransport      http.RoundTripper
	gitCredentialFill func(ctx context.Context, stdin string) (string, error)
	// bootstrapRecipe reads and verifies the recipe block `pacto bootstrap` runs; runShell runs one of its steps.
	bootstrapRecipe func(svc *app.Service, ctx context.Context, ref string) (block.Block, error)
	runShell        func(ctx context.Context, shell string, out, errOut io.Writer) error
	// installationFound is whether bare pacto finds something to work on: a
	// pacto.yaml here or a kube context; without one its help points at
	// pacto bootstrap.
	installationFound func() bool
	// blockKernel is the kernel `pacto block` calls: the service's planners and registry.
	blockKernel func(svc *app.Service) *block.Kernel
	// blockSchema explains a published block's fields: `pacto block get --detail schema` and `pacto block plan --explain`.
	blockSchema func(svc *app.Service, ctx context.Context, ref, path, cursor string, limit int) (block.SchemaDetail, error)
	// producerInstall reads what installing a producer takes per member: `pacto block get --detail install`.
	producerInstall func(svc *app.Service, ctx context.Context, ref, cluster string) (block.InstallDetail, error)
	// attachBlockTest signs a test report and attaches it to the block's digest: `pacto block test --attach`.
	attachBlockTest func(svc *app.Service, ctx context.Context, rep block.Report) (string, error)
	// attachConformance signs an adapter's conformance proof after its live
	// leg passed and attaches it: `pacto block test --live --attach`.
	attachConformance func(svc *app.Service, ctx context.Context, rep block.Report) error
	// publishRunRecord writes one unsigned run record to a stats repository and returns "<repo>@<digest>".
	publishRunRecord func(ctx context.Context, repo string, r runrecord.Record) (string, error)
	// selfProc is this process's own /proc, read for its network namespace.
	selfProc runtimewatch.ProcFS
	// attachTimeout bounds the wait for `pacto run`'s eBPF program before the command starts.
	attachTimeout time.Duration
	// pollInterval is how often `pacto run`'s unprivileged mode reads the tree's sockets: a connection
	// shorter than this may go unseen.
	pollInterval time.Duration
	// updateWait is how long a command waits, once done, for the update check: long enough for a cache
	// read, short enough that a slow network fetch never delays the user.
	updateWait time.Duration
}

// defaultDeps are the real dependencies.
func defaultDeps() deps {
	return deps{
		checkForUpdate:      update.CheckForUpdate,
		readPassword:        term.ReadPassword,
		buildStaticExport:   doc.BuildStaticExport,
		newCollector:        ebpf.New,
		newDynamic:          kubeconfigDynamic,
		clusterConfig:       k8sclient.Config,
		contextConfig:       k8sclient.ConfigFor,
		inCluster:           rest.InClusterConfig,
		resolveK8s:          (*app.Service).ResolveK8sContexts,
		served:              k8sclient.Served,
		dynamicFor:          newDynamicForConfig,
		newMCPAuth:          newMCPAuth,
		freshLogin:          authn.FreshIDToken,
		newDeliveryRegistry: newDeliveryRegistry,
		newRecordRepo:       newRecordRepo,
		runAgent:            runtimewatch.Run,
		newDocker:           evalsink.NewDocker,
		newSession:          ebpf.NewSession,
		setSubreaper:        ebpf.SetSubreaper,
		notifySignals:       signal.Notify,
		resolveBundle:       (*app.Service).ResolveBundle,
		publish:             (*app.Service).PublishBlock,
		ciPublish:           (*app.Service).CIPublish,
		blockKernel:         (*app.Service).BlockKernel,
		bootstrapRecipe:     (*app.Service).BootstrapRecipe,
		runShell:            runShell,
		installationFound:   installationFound,
		blockSchema:         blockSchemaDetail,
		producerInstall:     producerInstallDetail,
		attachBlockTest:     (*app.Service).AttachBlockTest,
		attachConformance:   (*app.Service).AttachConformance,
		publishRunRecord:    defaultPublishRunRecord,
		selfProc:            runtimewatch.OSProcFS{Root: "/proc"},
		attachTimeout:       10 * time.Second,
		pollInterval:        time.Second,
		updateWait:          200 * time.Millisecond,
	}
}

// NewRootCommand constructs the Cobra command tree with the given app service.
func NewRootCommand(svc *app.Service, info VersionInfo) *cobra.Command {
	return newRootCommand(svc, info, defaultDeps())
}

// newRootCommand constructs the command tree over d.
func newRootCommand(svc *app.Service, info VersionInfo, d deps) *cobra.Command {
	v := viper.New()

	root := &cobra.Command{
		Use:           "pacto",
		Short:         positioning.Tagline,
		Long:          positioning.Text() + "\n\n" + startHere(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	// Persistent flags
	root.PersistentFlags().String("config", "", "config file path")
	root.PersistentFlags().String(outputFormatKey, "text", "output format (text, json, markdown)")
	root.PersistentFlags().Bool("no-cache", false, "disable OCI bundle cache")
	root.PersistentFlags().Bool("no-anim", false, "disable animations")
	root.PersistentFlags().BoolP("verbose", "v", false, "enable verbose output")

	// A closed vocabulary the code already owns, so declaring it costs nothing
	// at runtime and turns empty completion into real completion.
	_ = root.RegisterFlagCompletionFunc(outputFormatKey, staticCompletions(outputFormats...))

	// Bind to Viper
	_ = v.BindPFlag("config", root.PersistentFlags().Lookup("config"))
	_ = v.BindPFlag(outputFormatKey, root.PersistentFlags().Lookup(outputFormatKey))
	_ = v.BindPFlag("no-cache", root.PersistentFlags().Lookup("no-cache"))
	_ = v.BindPFlag("no-anim", root.PersistentFlags().Lookup("no-anim"))
	_ = v.BindPFlag("verbose", root.PersistentFlags().Lookup("verbose"))

	// Env prefix
	v.SetEnvPrefix("PACTO")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()

	// Channel for async update check result
	updateResultCh := make(chan *update.CheckResult, 1)

	// Config file search + async update check
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		// Configure one logger for THIS command Execute and carry it on the
		// command context (per-invocation, never a process global). Every app
		// and pkg call site logs through it via logging.LoggerFromContext, so
		// concurrent in-process Execute calls never race on a shared logger.
		lg := newCommandLogger(cmd, v)
		cmd.SetContext(logging.WithLogger(cmd.Context(), lg))

		cfgFile := v.GetString("config")
		if cfgFile != "" {
			v.SetConfigFile(cfgFile)
		} else {
			v.SetConfigName("pacto")
			v.SetConfigType("yaml")
			v.AddConfigPath(".")
			v.AddConfigPath("$HOME/.config/pacto")
		}
		// Read config silently — it's optional
		_ = v.ReadInConfig()

		// After the config read, so a bad value in pacto.yaml is caught too.
		if err := checkOutputFormat(v.GetString(outputFormatKey)); err != nil {
			return err
		}
		if svc != nil {
			svc.ExternalCatalogRef = externalCatalogRef(cmd, v.GetString(externalCatalogKey))
		}

		if v.GetBool("no-cache") {
			// Materialize the resolved decision back onto the flag: viper also
			// answers from PACTO_NO_CACHE and the config file, and everything
			// downstream (fleetOptions) reads the flag, so this keeps one answer.
			_ = cmd.Flags().Set("no-cache", "true")
			// A nil store reads nothing, so there is no cache that could answer
			// in the registry's place and nothing to disable.
			if svc.BundleStore != nil {
				toggler, ok := svc.BundleStore.(oci.CacheDisabler)
				if !ok {
					// Silently proceeding would run the whole command against the very
					// cache the caller asked it to ignore, and report success.
					return fmt.Errorf("--no-cache: this bundle store has no cache to disable")
				}
				toggler.DisableCache()
			}
		}

		// Carry the --no-anim decision on the command context (per-invocation),
		// so concurrent in-process Execute calls never race on shared state.
		cmd.SetContext(withAnimDisabled(cmd.Context(), v.GetBool("no-anim")))
		// The running registries as pacto impact reads them (flag-less: env
		// or config file), so pacto mcp reads the same list.
		cmd.SetContext(context.WithValue(cmd.Context(), runningRegistriesKey{}, v.GetString("running-registries")))
		markAgentRun(cmd)
		// Last, so a malformed flag the steps above check is said first.
		if err := requireSource(cmd, d); err != nil {
			return err
		}

		// Start async update check
		if info.Version != "dev" && !envFlag("PACTO_NO_UPDATE_CHECK") {
			go func() {
				defer func() {
					if r := recover(); r != nil {
						lg.Debug("update check panicked", "panic", r)
						sendUpdate(updateResultCh, nil)
					}
				}()
				sendUpdate(updateResultCh, d.checkForUpdate(info.Version))
			}()
		} else {
			// Non-blocking: cobra skips PersistentPostRunE when RunE errors, so
			// the buffer can still hold a value from a previous failed Execute.
			// Dropping the nil is correct — it only means "no update to report".
			sendUpdate(updateResultCh, nil)
		}

		return nil
	}

	// Post-run: show update notification if available
	root.PersistentPostRunE = func(cmd *cobra.Command, args []string) error {
		// Wait briefly for async check to complete (cache reads are near-instant)
		select {
		case result := <-updateResultCh:
			if result != nil && cmd.Name() != "update" && v.GetString(outputFormatKey) == "text" {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "\nA new version of pacto is available: %s -> %s\nRun 'pacto update' to update.\n", result.CurrentVersion, result.LatestVersion)
			}
		case <-time.After(d.updateWait):
			// Check took too long (likely a network fetch) — don't delay the user
		}
		return nil
	}

	// Register subcommands
	rec := newRunRecorder(info.Version, d)
	root.AddCommand(newInitCommand(svc, v))
	root.AddCommand(newValidateCommand(svc, v))
	root.AddCommand(newDiffCommand(svc, v, rec))
	root.AddCommand(newPackCommand(svc, v))
	root.AddCommand(newPushCommand(svc, v))
	root.AddCommand(newPublishCommand(svc, v, d, rec))
	root.AddCommand(newBlockCommand(svc, v, d))
	root.AddCommand(newBootstrapCommand(svc, v, d))
	root.AddCommand(newPullCommand(svc, v))
	root.AddCommand(newGraphCommand(svc, v))
	root.AddCommand(newExportCommand(svc, v, d))
	root.AddCommand(newFleetCommand(svc, v, d, rec))
	root.AddCommand(newEvidenceCommand(svc, v))
	root.AddCommand(newAgentCommand(svc, v, info.Version, d))
	root.AddCommand(newRunCommand(svc, v, info.Version, d))
	root.AddCommand(newImpactCommand(svc, v, d, rec))
	root.AddCommand(newClusterCommand(svc, v, d))
	root.AddCommand(newCICommand(svc, v, d, rec, ci.Build{Version: info.Version, Commit: info.GitCommit}))
	root.AddCommand(newOTelCommand(svc, v))
	root.AddCommand(newExplainCommand(svc, v))
	root.AddCommand(newDocCommand(svc, v, d))
	root.AddCommand(newGenerateCommand(svc, v))
	root.AddCommand(newLockCommand(svc, v))
	root.AddCommand(newKeyCommand())
	root.AddCommand(newMigrateCommand(svc, v))
	root.AddCommand(newLoginCommand(d))
	root.AddCommand(newLogoutCommand())
	root.AddCommand(newVersionCommand(info, v))
	root.AddCommand(newUpdateCommand(info.Version, update.New()))
	mcpCmd := newMCPCommand(svc, info.Version, d)
	mcpCmd.Annotations[buildCommitKey] = info.GitCommit
	root.AddCommand(mcpCmd)
	root.AddCommand(newSkillsCommand(v))
	root.AddCommand(newDeliveryCommand(svc, v, d))
	root.AddCommand(newDashboardCommand(svc, v, info.Version, d))
	root.AddCommand(newStatsCommand(svc, v, d))
	root.AddCommand(newSandboxCommand())

	mergeCommands(root)
	groupCommands(root)
	attachBanner(root, d)
	wrapJSONExit(root, v)
	return root
}

// startHere is root help's "Start here": each Start task's command and
// name, from the task registry.
func startHere() string {
	var b strings.Builder
	b.WriteString("Start here:")
	for _, t := range tasks.Start() {
		fmt.Fprintf(&b, "\n  %-16s %s", "pacto "+t.Command, t.Name)
	}
	return b.String()
}

// groupCommands puts each top-level command in the group of the first task
// that runs it (tasks.Tasks), else in its tasks.CommandGroups group.
func groupCommands(root *cobra.Command) {
	for _, g := range tasks.Groups {
		root.AddGroup(&cobra.Group{ID: g.ID, Title: g.Title})
	}
	root.SetHelpCommandGroupID("also")
	root.SetCompletionCommandGroupID("also")
	for _, c := range root.Commands() {
		c.GroupID = tasks.CommandGroups[c.Name()]
		for _, t := range tasks.Tasks() {
			if first, _, _ := strings.Cut(t.Command, " "); first == c.Name() {
				c.GroupID = t.Group
				break
			}
		}
	}
}

// rootHelp is pacto --help on one screen: the promise, Start here, one
// line of command names per group, the global flags on one line and where
// each command's own help is.
func rootHelp(root *cobra.Command) string {
	var b strings.Builder
	b.WriteString(root.Long + "\n\n")
	for _, g := range root.Groups() {
		var names []string
		for _, c := range root.Commands() {
			if c.GroupID == g.ID && c.IsAvailableCommand() {
				names = append(names, c.Name())
			}
		}
		b.WriteString(wrapList(fmt.Sprintf("%-9s", g.Title), names, 80) + "\n")
	}
	var flags []string
	root.PersistentFlags().VisitAll(func(f *pflag.Flag) {
		if !f.Hidden {
			flags = append(flags, "--"+f.Name)
		}
	})
	b.WriteString("\n" + wrapList("Flags:   ", append(flags, "--help"), 80) + "\n")
	b.WriteString("Run pacto <command> --help for its flags and examples.\n")
	return b.String()
}

// wrapList is head then names comma-joined, wrapped at width under head.
func wrapList(head string, names []string, width int) string {
	line, out := head, ""
	for i, n := range names {
		if i < len(names)-1 {
			n += ","
		}
		if len(line)+1+len(n) > width && line != head {
			out += line + "\n"
			line = strings.Repeat(" ", len(head))
		}
		if line[len(line)-1] != ' ' {
			line += " "
		}
		line += n
	}
	return out + line
}

// sendUpdate posts an update-check result without ever blocking. The channel is
// drained by PersistentPostRunE, which cobra skips when RunE errors, so a stale
// value can still be sitting in the buffer. Dropping a result is harmless: the
// notice is advisory.
func sendUpdate(ch chan<- *update.CheckResult, r *update.CheckResult) {
	select {
	case ch <- r:
	default:
	}
}

// attachBanner prints the colored logo above the root command's help on a TTY.
func attachBanner(root *cobra.Command, d deps) {
	def := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		out := cmd.OutOrStdout()
		if !cmd.HasParent() && useColor(out) {
			_, _ = fmt.Fprint(out, bannerStatic(true)) // static colored banner, no animation
		}
		if cmd.HasParent() {
			def(cmd, args)
			return
		}
		_, _ = fmt.Fprint(out, rootHelp(cmd))
		if !d.installationFound() {
			_, _ = fmt.Fprintln(out, "\nNo installation found. Start from nothing: pacto bootstrap")
		}
	})
}

// installationFound is whether there is a pacto.yaml here or a kube context
// to reach an installation through.
// ponytail: a kube context stands for a reachable installation; dialing the
// cluster on bare pacto would stall the help.
func installationFound() bool {
	if _, err := os.Stat("pacto.yaml"); err == nil {
		return true
	}
	return k8sclient.CurrentKubeContext() != ""
}

// externalCatalogRef is the one organization external catalog for every
// local completion and every snapshot of cmd: its own --external-catalog,
// else configured (PACTO_EXTERNAL_CATALOG or the config), which also reaches
// the flag, left unchanged, so fleetOptions reads the same answer.
func externalCatalogRef(cmd *cobra.Command, configured string) string {
	f := cmd.Flags().Lookup("external-catalog")
	switch {
	case f != nil && f.Changed:
		return f.Value.String()
	case f != nil && configured != "":
		_ = f.Value.Set(configured)
	}
	return configured
}

// newCommandLogger is the logger of one command Execute: a command that
// prints text (it has --output, not json) writes its audit records as text
// lines (logging.NewText), so no raw JSON line lands in what a person or an
// agent reads (cold test r16 M18); a server, which has no --output, and a
// command printing JSON keep JSON audit records for their collectors.
func newCommandLogger(cmd *cobra.Command, v *viper.Viper) *slog.Logger {
	if f := cmd.Flags().Lookup("output"); f != nil && f.Value.String() != "json" && v.GetString(outputFormatKey) != "json" {
		return logging.NewText(cmd.ErrOrStderr(), v.GetBool("verbose"))
	}
	return logging.New(cmd.ErrOrStderr(), v.GetBool("verbose"))
}
