package cli

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/backstage"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// newFleetCommand builds the `pacto fleet` command group: a fleet-scoped,
// cross-service operational view. It is deliberately distinct from `pacto graph`
// (which is single-root: one service's transitive dependency tree). Fleet
// commands operate over a snapshot composed from many sources.
// fleetRegistryIndex marks the --registry whose organization index the
// fleet reads when --index names none.
const fleetRegistryIndex = "pacto.fleet.registryIndex"

func newFleetCommand(svc *app.Service, v *viper.Viper, d deps, rec *runRecorder) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fleet",
		Short: "Query the Pacto operational graph across many services",
		Long: "Compose contracts, contract revisions and operational targets from " +
			"local bundles and ingested evidence into a versioned, navigable graph, " +
			"then search, inspect, traverse and explain it. Every answer reports its " +
			"as-of time and completeness.",
	}
	readsSource(cmd, sourceFleet)
	// Source flags are shared by every subcommand.
	addFleetSourceFlags(cmd.PersistentFlags())
	// --registry reads <registry>/pacto-index, as pacto mcp --registry does
	// (cold test r15 M20): one rule for where a registry's fleet is read.
	cmd.PersistentFlags().String("registry", "", "the registry your services are published to, as host/path such as ghcr.io/acme: with no --index, the fleet reads every service <registry>/pacto-index lists")
	_ = cmd.PersistentFlags().SetAnnotation("registry", fleetRegistryIndex, []string{"true"})

	cmd.AddCommand(newFleetSearchCommand(svc, v))
	cmd.AddCommand(newFleetGetCommand(svc, v, d))
	cmd.AddCommand(newFleetGraphCommand(svc, v))
	cmd.AddCommand(newFleetStatusCommand(svc, v, rec))
	cmd.AddCommand(newFleetFactsCommand(svc, v, d))
	cmd.AddCommand(newFleetProvidersCommand(svc, v))
	cmd.AddCommand(newFleetSnapshotCommand(svc, v))
	cmd.AddCommand(newFleetExplainCommand(svc, v))
	cmd.AddCommand(newFleetReconcileCommand(svc, v))
	cmd.AddCommand(newFleetEntitiesCommand(svc, v))
	cmd.AddCommand(newFleetRepositoriesCommand(svc, v))
	cmd.AddCommand(newFleetOfferingsCommand(svc, v))
	cmd.AddCommand(newFleetEntityCommand(svc, v, d))
	cmd.AddCommand(newFleetAttentionCommand(svc, v))
	cmd.AddCommand(newFleetNeighborhoodCommand(svc, v))
	cmd.AddCommand(newFleetMapCommand(svc, v))
	cmd.AddCommand(newFleetVersionsCommand(svc, v))
	cmd.AddCommand(newFleetAffectedCommand(svc, v, d))
	cmd.AddCommand(newFleetOverviewCommand(svc, v))
	cmd.AddCommand(newFleetCostCommand(svc, v))
	cmd.AddCommand(newFleetPublishInferredCommand(svc, v))
	cmd.AddCommand(newFleetAuditCommand(v))
	return cmd
}

// addFleetSourceFlags declares the shared fleet source flags on f. Callers pass
// cmd.PersistentFlags() when subcommands must inherit them (pacto fleet) and
// cmd.Flags() otherwise (pacto impact, pacto mcp).
//
// A flag the caller already declared wins: AddFlagSet ignores a name that is
// present, which is how a command keeps a deliberately narrowed spelling (`pacto
// impact --traces` takes one document and reads it itself) or its own help text
// (`pacto mcp --root` selects a catalog, not a snapshot closure) without having
// to restate the rest.
func addFleetSourceFlags(f *pflag.FlagSet) {
	shared := pflag.NewFlagSet("fleet-source", pflag.ContinueOnError)
	shared.StringArray("local", []string{"."}, "local bundle root(s) to scan (repeatable)")
	shared.StringArray("root", nil, "contract root whose whole dependency closure joins the snapshot: a local bundle path or an oci:// reference (repeatable)")
	shared.StringArray("target-state", nil, "offline target-state fixture file(s) supplying targets, for demos and tests; production targets arrive as signed EvidenceSets (repeatable)")
	shared.StringArray("tf-state", nil, "a local Terraform or OpenTofu state file to read managed resources from (type, id and region only; repeatable)")
	shared.StringArray("evidence-url", nil, "base URL of an Evidence Server to consume its read-only operational-graph contribution over HTTP (repeatable)")
	shared.StringArray("service-map-source", nil, "base URL of a service-map source whose map supplies observed calls between services (repeatable)")
	shared.String("backstage-url", "", "base URL of a Backstage catalog whose owners, systems and dependencies join the snapshot as inferred values and whose software templates are listed as inferred golden paths a person can accept; the reader token comes from "+backstageTokenEnv)
	shared.Var(new(openCostFlag), "opencost", "an OpenCost API whose cost joins the snapshot, as name=<name>,url=<url>[,currency=<ISO 4217 code>]; the currency defaults to the one OpenCost reports and the reader token comes from "+openCostTokenEnv+" (repeatable)")
	shared.StringArray("traces", nil, "OTLP/JSON trace file supplying runtime-observed dependency edges, folded into the snapshot as observed relationships (repeatable)")
	shared.StringArray("oci", nil, "registry reference to include as a published-baseline revision (repeatable)")
	shared.Bool("cache", false, "include every bundle in the local OCI cache as an offline baseline revision")
	shared.Bool("k8s", false, "include live Pacto CRs, workloads and the calls a service mesh records from the current Kubernetes cluster")
	shared.StringArray("context", nil, "kubeconfig context to read live Pacto CRs from, like --k8s for the current one; repeatable, each cluster read once")
	shared.String("namespace", "", "namespaces to read Pacto CRs from with --k8s, comma-separated (empty = all namespaces)")
	shared.Duration("freshness", fleet.RecentEvidenceWindow, "mark target evidence older than this as stale (the dashboard's window; 0 skips the check and every answer says so)")
	silence := fleet.AdapterSilenceFlag(fleet.DefaultAdapterSilence)
	shared.Var(&silence, "adapter-silence", "read every report a provisioning adapter signed as Unknown once the adapter has not reported for longer than this; must be positive")
	shared.String("external-catalog", "", "organization external catalog to merge over the default, as oci://REPOSITORY@sha256:DIGEST, else PACTO_EXTERNAL_CATALOG; a tag is refused")
	shared.String("detected", "", "add what the operator detected as inferred rows, and the workloads it linked to a published contract as targets: k8s:<namespace>/<name> of its <release>-detected ConfigMap, or a file holding the same JSON (linked.json beside it holds the linked workloads)")
	shared.String("fingerprints", "", "a file (YAML or JSON) of the workload managers and promoters this installation runs, as the chart's fingerprints value: each promoter found reads promotion owned by <product> in the detected providers")
	shared.StringArray("target-snapshot", nil, "signed target snapshot(s) to read targets from: an oci:// pacto-targets repository, or :cluster-<uid> tags or digests "+
		"to pin the clusters CI expects (repeatable); pacto impact, pacto ci and pacto_impact on a stdio pacto mcp also take auto (the default: derived from the provider ref) and off")
	shared.String("delivery-trust", "", "the trust config target snapshots are verified with: a YAML file with a key scoped to each cluster (default $"+app.TrustEnv+")")
	shared.String("trusted-root", "", "Sigstore trusted root JSON the registry revisions' signatures are verified with, as an installation with a private Sigstore sets delivery.publishers.trustedRoot (default: public-good Sigstore)")
	shared.StringArray("discover", nil, "registry whose golden paths and offerings join the snapshot, as <registry>[/<path>] with no tag or digest: "+
		"listed from <registry>/pacto-index, then _catalog (repeatable; pacto impact and pacto ci ignore it)")
	shared.Var(new(indexFlag), "index", "organization index, as <registry>/pacto-index with no tag or digest: pacto impact and pacto ci read the consumers of a change from it "+
		"(default <registry>/pacto-index from the provider reference; skipped when --root names the consumers) and pacto ci --publish writes its entries there; "+
		"every other fleet command reads every service it lists as a published revision; none reads none")
	shared.Duration("check-budget", 0, "how long the signature and owner checks of the registry revisions may take in one read, and the vulnerability evidence reads after them, each before what is left reads unknown (0 = 20s)")
	f.AddFlagSet(shared)
}

// backstageTokenEnv holds the Backstage catalog reader token.
const backstageTokenEnv = app.BackstageTokenEnv

// fleetFlagNames lists the shared fleet source flags declared by
// newFleetCommand, in declaration order. It is the single list any other
// command copies from when it wants the same source surface.
func fleetFlagNames() []string {
	return []string{
		"local", "root", "target-state", "tf-state", "evidence-url", "service-map-source", "backstage-url", "opencost", "traces", "oci",
		"cache", "k8s", "context", "namespace", "freshness", "adapter-silence", "external-catalog", "detected", "fingerprints",
		"target-snapshot", "delivery-trust", "index", "discover", "trusted-root", "check-budget",
	}
}

// fleetSourceArgs renders the source flags the caller actually set back into
// argv. Visit walks only flags with Changed set, so a default contributes
// nothing and the line stays as short as what the reader typed. It exists so
// a printed next step resolves the same snapshot the answer came from, rather
// than one rebuilt from the defaults.
func fleetSourceArgs(cmd *cobra.Command) []string {
	var out []string
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if !slices.Contains(fleetFlagNames(), f.Name) {
			return
		}
		// A repeatable flag holds every value at once, so one --name=value per
		// element; taking Value.String() would emit pflag's "[a,b]" rendering and
		// lose every element after the first.
		if sv, ok := f.Value.(pflag.SliceValue); ok {
			for _, v := range sv.GetSlice() {
				out = append(out, "--"+f.Name+"="+v)
			}
			return
		}
		// --name=value rather than two tokens: it is unambiguous for a bool, where
		// a bare --k8s would swallow the positional that follows it.
		out = append(out, "--"+f.Name+"="+f.Value.String())
	})
	return out
}

// fleetOptions reads the shared source flags into app.FleetOptions. Lookup
// errors are deliberately discarded: a command may declare a narrower subset of
// fleetFlagNames (pacto impact does), and an undeclared flag correctly
// contributes its zero value rather than failing the command.
//
// Discarding the error also swallows a TYPE mismatch, which is the sharper
// edge: a command that declares a shared flag name with a different type parses
// the user's value happily and then contributes nothing here, silently. Two
// commands do that on purpose (`pacto impact` and `pacto fleet reconcile` each
// take a single --traces document and read it themselves), and
// TestSharedFleetFlagTypesAreConsistent fails any third one that appears.
// longRunning marks opts as a process that builds again later (see
// [app.FleetOptions.LongRunning]).
func longRunning(opts app.FleetOptions) app.FleetOptions {
	opts.LongRunning = true
	return opts
}

// fleetNow is the build clock fleetOptions hands every snapshot: nil in
// production, so a build reads time.Now; tests pin it.
var fleetNow func() time.Time

// fleetDeps is where fleetOptions finds the ambient cluster it reads the
// installation's publisher trust from; tests swap it.
var fleetDeps = defaultDeps

// publisherTrust is the fleet provenance checker's reader of the
// installation's publisher trust config and pins over the ambient cluster,
// in the namespace --delivery-namespace names (the chart's default when the
// command has no such flag). detected (--detected) advertises the
// operator's signer, which never makes a publisher. With no cluster config a
// signature is judged against the rule inferred from where it lives: nil, or
// only the signer a --detected file advertises.
func publisherTrust(cmd *cobra.Command, d deps, detected string) func(context.Context) (app.Installation, error) {
	if !hasClusterConfig(d) {
		if detected == "" || strings.HasPrefix(detected, "k8s:") {
			return nil
		}
		return (&app.Delivery{Detected: detected, Now: time.Now}).DetectionTrust
	}
	ns, _ := cmd.Flags().GetString("delivery-namespace")
	ns = cmp.Or(ns, delivery.PolicyNamespace)
	return func(ctx context.Context) (app.Installation, error) {
		dyn, err := d.newDynamic()
		if err != nil {
			return app.Installation{}, err
		}
		c := &app.Delivery{Dynamic: dyn, Records: d.newRecordRepo, Policy: delivery.DefaultClassPolicy(), PolicyNamespace: ns, Detected: detected, Now: time.Now}
		return c.InstallationTrust(ctx)
	}
}

// hasClusterConfig reports whether d finds an ambient cluster config.
func hasClusterConfig(d deps) bool {
	if d.clusterConfig == nil {
		return false
	}
	_, err := d.clusterConfig()
	return err == nil
}

func fleetOptions(cmd *cobra.Command) app.FleetOptions {
	local, _ := cmd.Flags().GetStringArray("local")
	// --root is also `pacto mcp`'s catalog-server selector, where it is mutually
	// exclusive with --fleet, so reading it here never picks up a value the mcp
	// fleet path could have set.
	roots, _ := cmd.Flags().GetStringArray("root")
	targetState, _ := cmd.Flags().GetStringArray("target-state")
	tfStates, _ := cmd.Flags().GetStringArray("tf-state")
	evidenceURLs, _ := cmd.Flags().GetStringArray("evidence-url")
	miraURLs, _ := cmd.Flags().GetStringArray("service-map-source")
	backstageURL, _ := cmd.Flags().GetString("backstage-url")
	traceFiles, _ := cmd.Flags().GetStringArray("traces")
	ociRefs, _ := cmd.Flags().GetStringArray("oci")
	includeCache, _ := cmd.Flags().GetBool("cache")
	// --no-cache is the root's "ignore the disk cache" switch, and the bundle
	// store already honours it. A snapshot that kept the cache source would
	// answer from exactly the stale bundles the reader excluded while the OCI
	// source re-pulls. The root materializes an env- or config-set value back
	// onto the flag, so this one read covers all three.
	noCache, _ := cmd.Flags().GetBool("no-cache")
	includeK8s, _ := cmd.Flags().GetBool("k8s")
	contexts, _ := cmd.Flags().GetStringArray("context")
	freshness, _ := cmd.Flags().GetDuration("freshness")
	silence, _ := cmd.Flags().GetDuration("adapter-silence")
	externalCatalog, _ := cmd.Flags().GetString("external-catalog")
	detected, _ := cmd.Flags().GetString("detected")
	fingerprints, _ := cmd.Flags().GetString("fingerprints")
	snapshots, _ := cmd.Flags().GetStringArray("target-snapshot")
	index, _ := cmd.Flags().GetString("index")
	if f := cmd.Flags().Lookup("registry"); index == "" && f != nil && f.Annotations[fleetRegistryIndex] != nil && f.Value.String() != "" {
		index = tasks.IndexOf(f.Value.String())
	}
	discover, _ := cmd.Flags().GetStringArray("discover")
	prov := app.NewProvenanceChecker()
	prov.Trust = publisherTrust(cmd, fleetDeps(), detected)
	prov.TrustedRoot, _ = cmd.Flags().GetString("trusted-root")
	prov.Budget, _ = cmd.Flags().GetDuration("check-budget")
	return app.FleetOptions{
		LocalRoots:         local,
		CatalogRoots:       roots,
		TargetStateFiles:   targetState,
		TerraformStates:    tfStates,
		EvidenceURLs:       evidenceURLs,
		MiraURLs:           miraURLs,
		BackstageURL:       backstageURL,
		BackstageToken:     os.Getenv(backstageTokenEnv),
		OpenCost:           openCostSpecs(cmd),
		ObservationSources: app.TraceFileSources(traceFiles),
		OCIRefs:            ociRefs,
		IncludeCache:       includeCache && !noCache,
		IncludeK8s:         includeK8s,
		K8sContexts:        contextNames(contexts),
		K8sNamespaces:      flagNamespaces(cmd),
		FreshnessWindow:    freshness,
		AdapterSilence:     silence,
		ExternalCatalogRef: externalCatalog,
		Detected:           detected,
		Fingerprints:       fingerprints,
		TargetSnapshot:     targetSnapshotRefs(snapshots),
		// --trust where a command declares it (pacto delivery), else --delivery-trust.
		TargetSnapshotTrustFile: trustPath(cmd),
		Provenance:              prov,
		RegistryProbe:           app.NewRegistryProbe(),
		Now:                     fleetNow,
		Index:                   index,
		ClusterJoins:            fleetJoins(cmd, fleetDeps(), includeK8s, detected),
		ReadIndex:               readIndex(index),
		Discover:                discover,
	}
}

// fleetJoins reads the members this cluster approved as a hub when the
// command reads the current cluster (--k8s) and what its operator detected
// (--detected k8s:), from the registry the operator advertises, with the
// approver signers in --delivery-namespace where the command has it; nil
// otherwise.
func fleetJoins(cmd *cobra.Command, d deps, includeK8s bool, detected string) *app.JoinOptions {
	if !includeK8s || !strings.HasPrefix(detected, "k8s:") || !hasClusterConfig(d) {
		return nil
	}
	ns, _ := cmd.Flags().GetString("delivery-namespace")
	// Resolved at each read, so a long-running reader follows the detection.
	return &app.JoinOptions{Resolve: func(ctx context.Context) (app.JoinOptions, error) {
		_, opts, err := hubJoins(ctx, d, "", "", detected, ns)
		return opts, err
	}}
}

// readIndex is the repository whose every listed service a fleet reader
// reads: index unless it is empty or none.
func readIndex(index string) string {
	if index == app.IndexNone {
		return ""
	}
	return index
}

// targetSnapshotRefs drops auto and off from the --target-snapshot values:
// pacto impact and pacto ci derive the snapshot themselves, and every other command reads one
// only when given a ref.
func targetSnapshotRefs(values []string) []string {
	var out []string
	for _, v := range values {
		if v != "auto" && v != "off" && v != "" {
			out = append(out, v)
		}
	}
	return out
}

// contextNames is the --context list: trimmed, empty entries and repeated
// names dropped, order kept.
func contextNames(values []string) []string {
	var out []string
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// flagNamespaces is the --namespace list of cmd; empty when unset or
// undeclared.
func flagNamespaces(cmd *cobra.Command) []string {
	ns, _ := cmd.Flags().GetString("namespace")
	return splitNamespaces(ns)
}

// splitNamespaces reads a comma-separated namespace list: trimmed, sorted,
// deduplicated, empty entries dropped. One value is a list of one.
func splitNamespaces(s string) []string {
	var out []string
	for ns := range strings.SplitSeq(s, ",") {
		if ns = strings.TrimSpace(ns); ns != "" {
			out = append(out, ns)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// deliveryNarrowing is the namespace delivery reads are narrowed to: the one
// namespace of list, or "" (every namespace) for none or several. Delivery
// reads list one namespace or all of them, and always run with the reader's
// own token, so this is a convenience and never an authorization boundary:
// a list of several namespaces reads delivery everywhere the reader may.
// --delivery-namespace names where the identity policy is published and never
// narrows them.
func deliveryNarrowing(list []string) string {
	if len(list) == 1 {
		return list[0]
	}
	return ""
}

// buildQuery assembles the snapshot and returns a pure query over it. A var
// so the budget test (TestAgentBudgetCLI) times each command over one
// generated snapshot, its build excluded.
var buildQuery = func(cmd *cobra.Command, svc *app.Service) (*fleet.Query, error) {
	snap, err := fleetSnapshot(cmd, svc)
	if err != nil {
		return nil, err
	}
	return fleet.NewQuery(snap), nil
}

// fleetSnapshot is the snapshot every fleet read builds from the source
// flags, refused at once when they name no source (requireFleetSource).
func fleetSnapshot(cmd *cobra.Command, svc *app.Service) (*fleet.FleetSnapshot, error) {
	if err := requireFleetSource(cmd, cmd.CommandPath()); err != nil {
		return nil, err
	}
	return svc.Fleet(cmd.Context(), fleetOptions(cmd))
}

// fleetModifiers are the shared fleet flags that shape how the sources are
// read and name none; --local counts only when a folder it names holds a
// pacto.yaml.
var fleetModifiers = []string{"local", "namespace", "freshness", "adapter-silence", "external-catalog", "fingerprints", "delivery-trust", "trusted-root", "check-budget"}

// fleetSources are the flags that each name a fleet source: every shared
// fleet flag that is no modifier, so a new source flag counts as one, and
// --registry, which reads <registry>/pacto-index.
func fleetSources() []string {
	out := []string{"registry"}
	for _, n := range fleetFlagNames() {
		if !slices.Contains(fleetModifiers, n) {
			out = append(out, n)
		}
	}
	return out
}

// requireFleetSource refuses NoSource when cmd's flags and environment name
// no source of a fleet (product review #706, C6): an answer read from none
// would only say it read nothing, an empty list a reader takes for an
// empty fleet. path is the call its next step names.
func requireFleetSource(cmd *cobra.Command, path string) error {
	f := cmd.Flags()
	// a malformed flag is the caller's error, said before a missing source
	if ec := f.Lookup("external-catalog"); ec != nil {
		if err := app.CheckExternalCatalogRef(ec.Value.String()); err != nil {
			return err
		}
	}
	for _, n := range fleetSources() {
		if fl := f.Lookup(n); fl != nil && fl.Changed {
			return nil
		}
	}
	if os.Getenv("PACTO_REGISTRY") != "" || os.Getenv(app.EvidenceSourceEnv) != "" {
		return nil
	}
	locals, _ := f.GetStringArray("local")
	for _, dir := range locals {
		if dir != "" && holdsContract(dir) {
			return nil
		}
	}
	return refusal.New(refusal.NoSource, "--local", "No source is configured: no --local folder holds a pacto.yaml, and no other source flag is set.").
		WithCLI(path + " --local <dir>")
}

// holdsContract is whether dir or a folder under it holds a pacto.yaml.
// ponytail: stops after maxContractScan entries and then answers yes, so a
// huge tree is never refused on a guess.
func holdsContract(dir string) bool {
	const maxContractScan = 20000
	seen, found := 0, false
	_ = filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		seen++
		switch {
		case err != nil:
			return nil
		case e.Name() == app.DefaultContractPath && !e.IsDir(), seen > maxContractScan:
			found = true
			return filepath.SkipAll
		case e.IsDir() && path != dir && (strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules"):
			return filepath.SkipDir
		}
		return nil
	})
	return found
}

// warnPartial prints a completeness warning and each limitation to stderr for
// text output, so a partial answer is never silently presented as complete.
//
// A complete answer prints nothing, except a note when freshness was not
// checked: that limitation never makes an answer partial, yet a stale count of
// zero must not read as "nothing is stale". So does a Backstage catalog that
// was not fully read: it is advisory, yet a missing inferred owner must not
// read as "Backstage has none".
func warnPartial(cmd *cobra.Command, m fleet.Meta) {
	if m.Completeness == fleet.CompletenessComplete {
		for _, l := range m.Limitations {
			if l.Code == fleet.LimitationFreshnessNotEvaluated {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "note: [%s] %s\n", l.Code, l.Message)
			}
		}
		noteCatalogSources(cmd, m)
		return
	}
	w := cmd.ErrOrStderr()
	_, _ = fmt.Fprintf(w, "warning: answer is %s (as of %s)\n", m.Completeness, m.AsOf.Format(time.RFC3339))
	// Text drops the per-source split, so two sources reporting one problem
	// (a name collision across two --local roots) would print it twice.
	seen := map[string]bool{}
	for _, l := range m.Limitations {
		line := fmt.Sprintf("  - [%s] %s\n", l.Code, l.Message)
		if !seen[line] {
			seen[line] = true
			_, _ = fmt.Fprint(w, line)
		}
	}
}

// noteCatalogSources prints a note for each Backstage catalog source that is
// not available, with its error or limitations, so an inferred value it
// could not read is never absence.
func noteCatalogSources(cmd *cobra.Command, m fleet.Meta) {
	for _, st := range m.Sources {
		if st.Kind != backstage.SourceKind || st.Status == fleet.SourceAvailable {
			continue
		}
		why := ""
		if st.Error != nil {
			why = ": " + st.Error.Message
		}
		for _, l := range m.Limitations {
			if l.Source == st.ID {
				why += ": " + l.Message
			}
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "note: source %s is %s%s; an inferred owner, domain or dependency may be missing\n", st.ID, st.Status, why)
	}
}

func newFleetSearchCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "search [text]",
		Short: "Search logical services in the fleet",
		Long: "Search logical services in the fleet. A search on text alone, first page, also " +
			"lists up to 20 external systems whose identity, label or alias holds the text; " +
			"any other filter or --offset lists none.",
		Args: cobra.MaximumNArgs(1),
		// Free text matched against the fleet, never a path — the same reason its
		// three siblings give. Without this the shell falls back to filenames and
		// offers the working directory as if it were a search term.
		ValidArgsFunction: noCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			f, err := searchFilterFromCmd(cmd, templateText(cmd, optionalArg(args)))
			if err != nil {
				return err
			}
			format := v.GetString(outputFormatKey)
			if inst, _ := cmd.Flags().GetString("installation"); inst != "" {
				return fleetInstallation(cmd, q, fleet.InstallationQuery{Installation: inst, Text: f.Text, Offset: f.Offset, Limit: f.Limit}, false, format)
			}
			key := f
			key.Limit, key.Offset = 0, 0
			p, offset, limit, err := cliPage(cmd, q, key, f.Offset, f.Limit)
			if err != nil {
				return err
			}
			f.Offset, f.Limit = offset, limit
			res, err := q.Search(f)
			if err != nil {
				return err
			}
			if format == "json" {
				next := f.Offset + res.Count
				return printJSON(cmd, p.answer(res, next, next < res.Total))
			}
			return printFleetSearch(cmd, res, format)
		},
	}
	cmd.Flags().String("owner", "", "filter by owner (team, DRI or contact)")
	cmd.Flags().String("business-domain", "", "filter by business domain, "+fleet.NoBusinessDomain+" for none or "+fleet.UnknownBusinessDomain+" for unknown")
	cmd.Flags().String("offering", "", "filter by the offering a service provides (service.offering)")
	// Same reason as the MCP enum: the vocabulary is read from the fleet, so the
	// help text can never advertise fewer statuses than the filter accepts.
	cmd.Flags().String("status", "", "filter by aggregate status ("+strings.Join(fleet.CanonicalStatuses(), ", ")+")")
	cmd.Flags().String("compliance", "", "filter to services with a target of this compliance")
	cmd.Flags().String("source", "", "filter by observing source")
	cmd.Flags().String("workload", "", "filter by workload (service, job, scheduled)")
	cmd.Flags().StringArray("label", nil, "filter by label key=value (repeatable)")
	// "Ready" here is the contract's own declared readiness gate passing (score >=
	// minScore, assessment not expired) -- not a Kubernetes readiness probe and not
	// compliance. Spelled out because three unrelated things in this product are
	// called readiness.
	cmd.Flags().Bool("ready", false, "only services whose readiness gate passes (score >= minScore, not expired)")
	cmd.Flags().Bool("not-ready", false, "only services whose readiness gate does not pass (below minScore, expired or undeclared)")
	cmd.Flags().Bool("has-capability", false, "only services declaring a capability")
	cmd.Flags().Bool("has-dependency", false, "only services declaring a dependency")
	cmd.Flags().String("scope", "", "correlate to a target with this scope")
	addTemplateFlag(cmd.Flags())
	addDeclarationFlag(cmd)
	cmd.Flags().Int("limit", 0, fmt.Sprintf("maximum results (0 = %d, capped at %d)", fleet.DefaultSearchLimit, fleet.MaxSearchLimit))
	cmd.Flags().Int("offset", 0, "result offset for paging")
	cmd.Flags().String("installation", "", installationFlagHelp+"; the text matches a child service's name or domain and the other filters do not apply")
	addPageFlags(cmd)

	// Three closed vocabularies the code already owns, so declaring them costs
	// nothing at runtime and turns empty completion into real completion. The
	// remaining string filters (--owner, --source, --scope, --label) take values
	// that come from the fleet data, not from a vocabulary, so guessing at them
	// would be worse than offering nothing.
	_ = cmd.RegisterFlagCompletionFunc("status", staticCompletions(fleet.CanonicalStatuses()...))
	_ = cmd.RegisterFlagCompletionFunc("compliance", staticCompletions(fleet.CanonicalStatuses()...))
	_ = cmd.RegisterFlagCompletionFunc("workload", staticCompletions(
		contract.WorkloadService, contract.WorkloadJob, contract.WorkloadScheduled))
	return cmd
}

func searchFilterFromCmd(cmd *cobra.Command, text string) (fleet.SearchFilter, error) {
	f := fleet.SearchFilter{Text: text}
	bindFilterFlags(cmd, &f)
	labels, _ := cmd.Flags().GetStringArray("label")
	parsed, err := fleet.ParseLabels(labels)
	f.Labels = parsed
	return f, err
}

// bindFilterFlags sets each field of the filter f points to from the flag
// its json name, dashed, names, when cmd has that flag: the filter's json
// tags are the one table pacto_fleet_search and pacto_fleet_attention {by_category: true} decode
// their arguments with and the CLI binds its flags from.
func bindFilterFlags(cmd *cobra.Command, f any) {
	v := reflect.ValueOf(f).Elem()
	for i := range v.NumField() {
		name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
		flag := cmd.Flags().Lookup(strings.ReplaceAll(name, "_", "-"))
		if name == "" || name == "-" || flag == nil {
			continue
		}
		switch field := v.Field(i); field.Kind() {
		case reflect.String:
			field.SetString(flag.Value.String())
		case reflect.Bool:
			b, _ := cmd.Flags().GetBool(flag.Name)
			field.SetBool(b)
		case reflect.Int:
			n, _ := cmd.Flags().GetInt(flag.Name)
			field.SetInt(int64(n))
		}
	}
}

func newFleetGetCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "get [service]",
		Short: "Inspect a logical service, an external system or an operational target",
		Long: "Inspect a logical service by name, an external system by external:<identity> " +
			"(a vendor, managed service or legacy host no Pacto contract describes) or an operational target with --target.",
		Args: cobra.MaximumNArgs(1),
		// A service key comes from the snapshot, and building one at tab time would
		// reach k8s, a registry or the disk cache while the reader holds tab. No
		// candidates is the honest answer; falling back to filenames is not, because
		// this positional is never a path.
		ValidArgsFunction: noCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			target, _ := cmd.Flags().GetString("target")
			if inst, _ := cmd.Flags().GetString("installation"); inst != "" {
				if optionalArg(args) == "" {
					return fmt.Errorf("provide the child service name with --installation")
				}
				return fleetInstallation(cmd, q, fleet.InstallationQuery{Installation: inst, Service: optionalArg(args)}, false, v.GetString(outputFormatKey))
			}
			if env, _ := cmd.Flags().GetString("environment"); env != "" {
				st, err := q.PreviewState(env, time.Now())
				return printPreviewState(cmd, st, err, v.GetString(outputFormatKey))
			}
			if target != "" {
				tv, err := q.GetTarget(target)
				if err != nil {
					return err
				}
				return printFleetTarget(cmd, tv, v.GetString(outputFormatKey))
			}
			name := optionalArg(args)
			if name == "" {
				return fmt.Errorf("provide a service name, external:<identity> or --target")
			}
			if _, ok := fleet.ParseExternalSubject(name); ok {
				ev, err := q.GetExternal(name)
				if err != nil {
					return err
				}
				return printFleetExternal(cmd, ev, v.GetString(outputFormatKey))
			}
			sv, err := q.GetService(name)
			if err != nil {
				return err
			}
			if eb, _ := cmd.Flags().GetBool("error-budget"); eb {
				b := stageErrorBudgets(d)(cmd.Context(), sv.Service.Key)
				sv.ErrorBudgets = &b
			}
			return printFleetService(cmd, sv, v.GetString(outputFormatKey))
		},
	}
	cmd.Flags().Bool("error-budget", false, "also read, with your cluster credentials, the error budget the delivery promoter last read on each Stage of the service")
	cmd.Flags().String("target", "", "inspect an operational target by key or name")
	cmd.Flags().String("environment", "", "inspect a preview's environment, preview-<id>: its owner, expires, whether it is ready and each box's state, as pacto_fleet_get environment answers it")
	cmd.Flags().String("installation", "", installationFlagHelp+"; the service is the child service's name or domain/name")
	return cmd
}

// printPreviewState prints a preview's environment: JSON as pacto_fleet_get
// environment answers it, else one line for the environment and one per
// box; err, the read's, is answered instead.
func printPreviewState(cmd *cobra.Command, st *fleet.PreviewState, err error, format string) error {
	if err != nil {
		return err
	}
	if format == "json" {
		return printJSON(cmd, st)
	}
	w := cmd.OutOrStdout()
	ready := "not ready"
	if st.Ready {
		ready = "ready"
	}
	_, _ = fmt.Fprintf(w, "%s: %s, owner %s, expires %s\n", st.Environment, ready, cmp.Or(st.Owner, "unknown"), cmp.Or(st.Expires, "unknown"))
	for _, b := range st.Boxes {
		name := b.Service
		if b.Configuration != "" {
			name += "/" + b.Configuration
		}
		_, _ = fmt.Fprintln(w, "  "+strings.Join(slices.DeleteFunc([]string{name, b.State, b.URL, b.Why}, func(s string) bool { return s == "" }), " "))
	}
	if st.Unread != "" {
		_, _ = fmt.Fprintf(w, "partial: %s\n", st.Unread)
	}
	return nil
}

func newFleetGraphCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "graph <service>",
		Short: "Traverse fleet dependencies or dependents",
		Long: "Traverse the operational graph from an explicit root. Give a service " +
			"name to aggregate across its revisions, or --revision/--target to root " +
			"an exact revision (never 'latest'). The walk also follows observed " +
			"runtime calls, so services no contract connects appear too; each node " +
			"reports its provenance (declared, observed or declared+observed, or " +
			"inferred for an external system's consumer known only from its configuration " +
			"or a runtime call one of whose ends no contract describes). Those inferred calls " +
			"are listed after the nodes with the sources that saw them, and a service asked " +
			"for by the key of an inferred service it replaced says so first. Give " +
			"external:<identity> to list the consumers of an external system (its only direction is dependents).",
		Args: cobra.MaximumNArgs(1),
		// Same as `fleet get`: the candidates live in a snapshot too expensive to
		// build at the prompt, and this positional is never a path.
		ValidArgsFunction: noCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			if inst, _ := cmd.Flags().GetString("installation"); inst != "" {
				return fleetInstallation(cmd, q, fleet.InstallationQuery{Installation: inst, Service: optionalArg(args)}, true, v.GetString(outputFormatKey))
			}
			direction, _ := cmd.Flags().GetString("direction")
			transitive, _ := cmd.Flags().GetBool("transitive")
			maxDepth, _ := cmd.Flags().GetInt("max-depth")
			revision, _ := cmd.Flags().GetString("revision")
			target, _ := cmd.Flags().GetString("target")
			res, err := q.Graph(fleet.GraphQuery{
				Service: optionalArg(args), Revision: fleet.RevisionKey(revision), Target: target,
				Direction: fleet.Direction(direction), Transitive: transitive, MaxDepth: maxDepth,
				IncludeObserved: true,
			})
			if err != nil {
				return err
			}
			return printFleetGraph(cmd, res, v.GetString(outputFormatKey))
		},
	}
	cmd.Flags().String("direction", "", "traversal direction (dependencies, dependents); unset means dependencies, or dependents for an external: root")
	cmd.Flags().Bool("transitive", false, "traverse transitively (cycle-safe)")
	cmd.Flags().Int("max-depth", 0, "maximum transitive depth (0 = unlimited)")
	cmd.Flags().String("revision", "", "root an exact contract revision key")
	cmd.Flags().String("target", "", "root the revision linked to this target key or name")
	cmd.Flags().String("installation", "", installationFlagHelp+"; partial: the child answers its own edges")

	// fleet.DirectionBoth exists but validateDirection rejects it, so offering it
	// would complete to a value the query errors on.
	_ = cmd.RegisterFlagCompletionFunc("direction", staticCompletions(
		string(fleet.DirectionDependencies), string(fleet.DirectionDependents)))
	return cmd
}

func newFleetStatusCommand(svc *app.Service, v *viper.Viper, rec *runRecorder) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Report services and targets needing attention",
		Long: "Reports what needs attention: non-compliant, unknown, invalid and stale targets, " +
			"revisions without readiness, unresolved dependencies, dependencies whose provider " +
			"version is outside the declared range, services that use a deprecated or past-sunset provider, " +
			"services and external systems with no owner and undeclared " +
			"runtime dependencies. With no category flag it reports every category.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			sq := statusQueryFromCmd(cmd)
			key := sq
			key.Limit = 0
			p, offset, limit, err := cliPage(cmd, q, key, 0, sq.Limit)
			if err != nil {
				return err
			}
			sq.Offset, sq.Limit = offset, limit
			res := q.Status(sq)
			// The print result is the exit code; the coverage record never is.
			if agentPromptAsked(cmd) {
				err = printAgentPrompts(cmd, statusAsks(res))
			} else if format := v.GetString(outputFormatKey); format == "json" {
				err = printJSON(cmd, p.answer(res, offset+len(res.Items), res.Truncated))
			} else {
				err = printFleetStatus(cmd, res, format)
			}
			recordCoverage(cmd, rec, q)
			return err
		},
	}
	addCoverageFlags(cmd)
	cmd.Flags().Bool("needs-attention", false, "report every attention category")
	cmd.Flags().Bool("non-compliant", false, "report non-compliant targets")
	cmd.Flags().Bool("unknown", false, "report targets with unknown compliance")
	cmd.Flags().Bool("invalid", false, "report structurally invalid contracts")
	cmd.Flags().Bool("stale", false, "report targets with stale evidence")
	cmd.Flags().Bool("missing-readiness", false, "report revisions without a readiness assessment")
	cmd.Flags().Bool("unresolved-deps", false, "report unresolved declared dependencies")
	cmd.Flags().Bool("unsatisfied-ranges", false, "report dependencies whose provider version is outside the declared range (DEPENDENCY_RANGE_UNSATISFIED)")
	cmd.Flags().Bool("lifecycle", false, "report services that use a deprecated or past-sunset provider (DEPENDENCY_SERVICE_DEPRECATED, DEPENDENCY_SERVICE_SUNSET, SUCCESSOR_OUT_OF_RANGE)")
	cmd.Flags().Bool("unowned", false, "report services and external systems with no owner")
	cmd.Flags().Bool("undeclared", false, "report runtime calls no contract declares and callers with no contract")
	cmd.Flags().Bool("golden-path-deployed", false, "report running services that declare service.template (GOLDEN_PATH_DEPLOYED)")
	cmd.Flags().Int("limit", 0, fmt.Sprintf("maximum results (0 = %d)", fleet.DefaultStatusLimit))
	addPageFlags(cmd)
	addAgentPromptFlag(cmd)
	return cmd
}

func statusQueryFromCmd(cmd *cobra.Command) fleet.StatusQuery {
	// With no category selected the query reports every category; the rule
	// lives in fleet.Query.Status so the MCP tool and the CLI agree.
	var q fleet.StatusQuery
	bindFilterFlags(cmd, &q)
	return q
}

func newFleetSnapshotCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	return &cobra.Command{
		Use:   "snapshot",
		Short: "Emit the whole fleet snapshot",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			snap, err := fleetSnapshot(cmd, svc)
			if err != nil {
				return err
			}
			return printFleetSnapshot(cmd, snap, v.GetString(outputFormatKey))
		},
	}
}

func newFleetExplainCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "explain <subject>",
		Short: "Explain the deterministic reasons for a service or target state",
		Long: "Explain the deterministic reasons for a service or target state, with everything related to it: " +
			"owner, domain, consumers, dependencies, offerings, environments, pending changes, evidence sources and attention, " +
			"each problem with where it came from (drill in) and the pacto impact command that shows who it reaches (drill out). " +
			"Give external:<identity> to list the sources that declare an external system and the catalog entry that classified it, " +
			"--kind repository with a repository key to say what calls Pacto in its CI, its adoption gaps, services and owners, " +
			"or environment/<name> for an environment: what declares it, its offering, provisioning, produced cluster, join and readiness for deliveries.",
		Args: cobra.ExactArgs(1),
		// Same as `fleet get`: the subject resolves to a service or a target, both
		// of which only a snapshot knows, and neither of which is ever a path.
		ValidArgsFunction: noCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			if inst, _ := cmd.Flags().GetString("installation"); inst != "" {
				return fleetInstallation(cmd, q, fleet.InstallationQuery{Installation: inst, Service: args[0]}, true, v.GetString(outputFormatKey))
			}
			kind, _ := cmd.Flags().GetString("kind")
			list, _ := cmd.Flags().GetString("list")
			detail, _ := cmd.Flags().GetString("detail")
			if detail != "" && detail != "summary" && detail != "full" {
				return refusal.New(refusal.ArgumentInvalid, "--detail", "pass summary or full")
			}
			p, offset, limit, err := cliPage(cmd, q, explainKey{Subject: args[0], Kind: kind, List: list}, 0, 0)
			if err != nil {
				return err
			}
			res, err := q.ExplainWith(args[0], fleet.EntityKind(kind), &fleet.RelatedQuery{List: list, Offset: offset, Limit: limit, Full: detail == "full"})
			if err != nil {
				return err
			}
			pactomcp.ExplainReadinessCode(res)
			if agentPromptAsked(cmd) {
				return printAgentPrompts(cmd, explainAsks(res))
			}
			if format := v.GetString(outputFormatKey); format == "json" {
				next := res.Related.Lists[list].NextOffset
				return printJSON(cmd, p.answer(res, next, list != "" && next > 0))
			}
			return printFleetExplain(cmd, res, v.GetString(outputFormatKey))
		},
	}
	f := cmd.Flags()
	f.String("kind", "", "resolve the subject as this kind: service, target, owner, domain, offering, external, repository or environment")
	f.String("list", "", "page this one related list alone, with --page-size and --cursor")
	f.String("detail", "", "summary (the default) prints 5 items a list; full prints a page of --page-size items a list")
	f.String("installation", "", installationFlagHelp+"; partial: the child answers its own reasons")
	addPageFlags(cmd)
	addAgentPromptFlag(cmd)
	_ = cmd.RegisterFlagCompletionFunc("kind", staticCompletions("service", "target", "owner", "domain", "offering", "external", "repository", "environment"))
	_ = cmd.RegisterFlagCompletionFunc("detail", staticCompletions("summary", "full"))
	return cmd
}

// explainKey is what a fleet explain cursor's digest covers: the subject and
// the list, never the page.
type explainKey struct {
	Subject string `json:"subject"`
	Kind    string `json:"kind"`
	List    string `json:"list"`
}
