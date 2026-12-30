package cli

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/k8sclient"
	"github.com/trianalab/pacto/v5/internal/pactify"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/override"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
	"golang.org/x/term"
)

// initDynamic is the cluster client pacto init --cluster reads with.
// ponytail: a package variable so tests swap it; move it into deps when root.go next changes.
var initDynamic = k8sclient.NewDynamic

// initCluster drafts the cluster's workloads; a package variable so tests
// read the options it is given.
var initCluster = pactify.Cluster

func newInitCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	var opts app.InitOptions
	var cluster pactify.ClusterOptions
	var fromCluster bool
	var from, trust, variables, language string
	var without []string
	var runPlugins []string
	var confirm bool
	cmd := &cobra.Command{
		Use:   "init [dir...]",
		Short: "Pactify a service: write its contract, or a blank one",
		Long: `Writes the contract for the service in dir (default: the current folder).

An empty or new folder gets a blank contract with the bundle structure
(interfaces/, configuration/) and the owner and domain you pass; with no
--owner the owner is a commented placeholder that Unknown names. A folder that
already holds a service gets a contract read from its Dockerfile and
Kubernetes manifests, and a list of what Pacto found and what it could not
tell (Unknown). The workload's environment, including the ConfigMaps it reads,
becomes a configuration schema of keys and types, with no values: a key read
from a Secret, named like a password, secret, token, key, credential, private
key or DSN, or holding a URL with credentials is marked writeOnly, and a
literal value for one is named under next steps. A URL in the environment
that names another service in the cluster becomes a dependency with
compatibility unknown: with that service's contract in --fleet, its bundle and
a proposed range from its version in a comment; without it, the comment says
no range was proposed. Vendors, managed services and legacy hosts that the
folder names (the environment, Helm values files, Compose, Kustomize
generators, SDK manifests and lockfiles, Terraform resources and Crossplane
objects) are classified with the external catalog and listed under External
dependencies as inferred: they go in pacto.inferred.yaml, never in pacto.yaml.
--external-catalog merges an organization catalog, pinned by digest, over the
default. Only their host and port are shown; a Secret gives its name and key
names, never a value. A
readiness, liveness or startup probe becomes a health check. A folder that
already holds pacto.yaml at pactoVersion 2.5 (or none) is completed, never
with --cluster: Pacto never changes it and lists what the folder adds, which
pacto publish --archive and pacto publish put in pacto.inferred.yaml. An older pacto.yaml
is not completed, and the plan says to raise its pactoVersion.

Neither contract has a publish section or a service.version: pacto ci
--publish derives both, and the image tag is named under Found as the version
to declare for a first publish. --describe-only changes only the next steps,
which say how to validate the contract instead of how to publish it.
--delivery also writes the cluster pieces, reading the repositories pacto ci
--publish publishes to under --registry (default: the workload's image
registry, else the registry.example placeholder): the Pacto resource that
checks the running service. It writes no Stage: Pacto creates each
environment's Stage from the installation ladder once delivery is on, and a
Stage you shape yourself is a Stage block (pacto block plan stage/<name>, then
Review and publish) the promoter applies from OCI.

--owner is the team's bare name, such as billing: usually the team label on
the workload. --domain is the business domain, such as payments. An AI agent
is a service too: its tools are an mcp interface, the model it calls is a
dependency and its eval suite is a checks entry; see
https://pacto.run/latest/contract-reference/#an-agent-is-a-service.

Several folders are each pactified, with a summary at the end. --cluster
drafts a contract for every workload in the namespaces that no Pacto
describes yet, in <out>/<namespace>/<name>: its manifests are read from the
cluster, and the services its pods were seen calling become dependencies with
compatibility unknown and a proposed range, in a comment, from the lowest
version the Pactos describing each one report, when they agree on one
contract. Ranges are proposed, never declared: declare each one. Each draft also gets
pacto.inferred.yaml, completed by the engine pacto ci uses, with when each
cluster fact was read and whether every node was observed. --max-items bounds
each kind of object read; a kind cut short is listed under Coverage, and a run
it stopped while listing workloads prints the command that resumes with
--continue. Drafts are only
written, never published, and a draft that is not valid fails the command.

With --from the service is created from a golden path: an oci:// reference,
a directory whose contract declares service.template, or the name of a
starter catalog golden path (http-postgres) that names no folder here, read
from the starter catalog at this version. The path's contract is
copied with its identity reset: the name, version 0.1.0, --owner (required)
and --domain, with --values and --set applied over any field and
service.origin recording the path it came from. A path read from a registry
is pulled by digest; when the trust config (--trust, else
$PACTO_DELIVERY_TRUST) names a template key, the path must be signed by one
or nothing is created, and otherwise the signature is reported Unknown. The
created contract is validated with its references resolved before anything is
written, and the Status block says what was checked and what Pacto cannot
tell yet. Each plugin the path names is listed with the binary it resolves
to; only the ones you name with --run-plugins run, never with --plan, and
the files they return are added like the path's own. --variables sets the
path's template variables, checked against its template/variables.schema.json
(a value outside a variable is ParameterOutOfRange) and rendered into the
files each one names. --language picks the skeleton the service starts from
among the ids the path's service.template.skeletons lists (go, python, java,
node or dotnet in the starter catalog): its files are copied into the service
and service.origin.skeleton records it. --without leaves out an offering the
path requests (its dependency, configurations and environment values); one
the path does not request is refused. A file that changes CI, code owners, a Dockerfile or a
secret reference is listed under Sensitive. When a template key of --trust verified the path's
signature, the path's own files are written with no prompt; otherwise, and for a file a plugin
returns, it is written only once you confirm it at the prompt or pass --confirm-sensitive
(TemplateFileSensitive). --delivery plans the
Pacto resource from the created contract when the path publishes manifests
under publish.deploy; otherwise the delivery step says why none was planned.

It only adds files and missing .pactoignore lines; any other file already
there is yours and is left as it is, so running it twice is safe. --plan shows exactly what would be added and
changes nothing.`,
		Example: `  pacto init my-service
  pacto init my-service --owner billing --domain payments --registry ghcr.io/acme
  pacto init --plan
  pacto init --describe-only --owner billing
  pacto init --delivery --owner payments --fleet ../contracts
  pacto init --delivery --insecure-registry
  pacto init --delivery --registry-secret registry-creds
  pacto init services/checkout services/payments --plan
  pacto init --cluster --namespace shop --out drafts
  pacto init gift-cards --from oci://ghcr.io/acme/paths/http-service:1.0.0 --owner checkout --domain commerce
  pacto init orders --from oci://ghcr.io/acme/paths/http-postgres:1.0.0 --language python --owner checkout`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.CheckExternalCatalogRef(svc.ExternalCatalogRef); err != nil {
				return err
			}
			format := v.GetString(outputFormatKey)
			overrides := getOverrides(cmd)
			if err := fromChecks(from, trust, runPlugins, fromCluster, len(args), overrides); err != nil {
				return err
			}
			if from == "" && fromOnly(variables, language, confirm, without) {
				return errors.New("--variables, --language, --without and --confirm-sensitive go with --from")
			}
			if err := clusterChecks(fromCluster, opts.Plan, len(args), cluster); err != nil {
				return err
			}
			switch {
			case fromCluster:
				dyn, err := initDynamic()
				if err != nil {
					return err
				}
				_ = svc.InitCatalog(cmd.Context(), &opts) // ponytail: the ref was checked above, so it cannot fail
				b, err := initCluster(cmd.Context(), dyn, opts, cluster, os.WriteFile)
				return printBulk(cmd, b, err, format)
			case len(args) > 1:
				opts.PactoVersion = cmp.Or(svc.Version, "dev") // ponytail: no commit per folder; app.Init names one for a single folder
				_ = svc.InitCatalog(cmd.Context(), &opts)      // ponytail: the ref was checked above, so it cannot fail
				b, err := pactify.Many(cmd.Context(), opts, args, os.WriteFile)
				if opts.Plan && b != nil {
					if err := emitPlan(cmd, format, b, initChanges(b.Results...)); err != nil {
						return err
					}
				}
				return printBulk(cmd, b, err, format)
			}
			opts.Dir = "."
			if len(args) == 1 {
				opts.Dir = args[0]
			}
			in := app.InitFrom{From: from, Overrides: overrides, RunPlugins: runPlugins, ConfirmSensitive: confirmSensitive(cmd, confirm), Skeleton: language, Without: without}
			if variables != "" {
				if err := readValues(variables, &in.Variables); err != nil {
					return refusal.New(refusal.ArgumentInvalid, "--variables", "reading "+variables+": "+err.Error())
				}
			}
			result, err := initOne(cmd, svc, opts, in, trust)
			if err != nil {
				return err
			}
			if opts.Plan {
				if err := emitPlan(cmd, format, result, initChanges(result)); err != nil {
					return err
				}
			}
			return printInitResult(cmd, result, format)
		},
	}
	f := cmd.Flags()
	f.BoolVar(&opts.Plan, "plan", false, "show what would be added and change nothing")
	f.BoolVar(&opts.DescribeOnly, "describe-only", false, "write a contract that only describes the service: its next steps say how to validate it, never how to publish it")
	f.BoolVar(&opts.Delivery, "delivery", false, "also writes delivery/pacto.yaml, the Pacto resource that ships inside every version of a manifests deploy; Pacto creates each environment's Stage once delivery is on")
	f.StringVar(&opts.Name, "name", "", "service name (default: the workload's name, then the folder's)")
	f.StringVar(&opts.Owner, "owner", "", "the team that owns the service, as a bare name such as billing (default: the workload's team label)")
	f.StringVar(&opts.Domain, "domain", "", "business domain, such as payments")
	f.StringVar(&opts.Registry, "registry", "", "where to publish, as host/path (default: read from the workload's image)")
	f.StringSlice("env", nil, "ignored: Pacto creates environments from the installation ladder")
	_ = f.MarkDeprecated("env", "Pacto creates environments from the installation ladder: see Delivery reference: environments")
	f.BoolVar(&opts.NoTransparencyLog, "no-transparency-log", false, "with --from: write transparencyLog: false under the golden path's publish.sign")
	f.BoolVar(&opts.InsecureRegistry, "insecure-registry", false, "with --delivery: the registry speaks plain HTTP, so the next steps say how the Pacto resource reads its contract over plain HTTP (a local registry only)")
	f.StringVar(&opts.RegistrySecret, "registry-secret", "", "with --delivery: the docker-registry Secret, in the namespace of delivery/pacto.yaml, that the Pacto resource logs in to a private registry with")
	f.StringSliceVar(&opts.FleetRoots, "fleet", nil, "folders of other services' contracts to find the services that use this one")
	f.BoolVar(&fromCluster, "cluster", false, "draft a contract for every workload in the cluster that no Pacto describes, reading the current kubeconfig context")
	f.StringSliceVar(&cluster.Namespaces, "namespace", nil, "with --cluster: a namespace to read; repeat it for more (default: every namespace)")
	f.StringVar(&cluster.Out, "out", "", "with --plan: "+planOutUsage+"; with --cluster, --plan included: the folder the drafts go in, one <namespace>/<name> folder each")
	f.IntVar(&cluster.MaxItems, "max-items", 0, "with --cluster: the most items read per kind of object; a kind cut short reads as partial (default 10000)")
	f.DurationVar(&cluster.CallWindow, "call-window", 0, "with --cluster: how far back a call counts as a dependency (at least 1m, default 24h)")
	f.StringVar(&cluster.Continue, "continue", "", "with --cluster: resume the read where a run --max-items stopped while listing workloads left off")
	f.StringVar(&from, "from", "", "a golden path to create the service from: an oci:// reference, a directory or a starter catalog golden path's name, such as http-postgres")
	f.StringVar(&trust, "trust", "", "the trust config the golden path's signature is verified with: a PEM public key or a trust config file (default $PACTO_DELIVERY_TRUST)")
	f.StringVar(&variables, "variables", "", "with --from: a YAML or JSON file of the golden path's template variables, checked against its template/variables.schema.json")
	f.StringVar(&language, "language", "", "with --from: the skeleton the service starts from, one of the ids the golden path's service.template.skeletons lists (default: its only one)")
	f.StringSliceVar(&without, "without", nil, "with --from: an offering the golden path requests that the service leaves out, such as postgresql; repeat it for more")
	f.BoolVar(&confirm, "confirm-sensitive", false, "with --from: write the sensitive files an unverified golden path or a plugin gives (CI, code owners, a Dockerfile or a secret reference) without asking")
	f.StringSliceVar(&runPlugins, "run-plugins", nil, "run these plugins the golden path names, by name (see the plan's plugin steps); each step prints the binary it runs")
	f.String("external-catalog", "", "organization external catalog to merge over the default, as oci://REPOSITORY@sha256:DIGEST; a tag is refused (also PACTO_EXTERNAL_CATALOG)")
	_ = v.BindPFlag(externalCatalogKey, f.Lookup("external-catalog"))
	addOverrideFlags(cmd)
	return cmd
}

// externalCatalogKey is the viper key of the organization external catalog
// every local completion merges over the default.
const externalCatalogKey = "external-catalog"

// fromOnly says a flag that goes only with --from is set.
func fromOnly(variables, language string, confirm bool, without []string) bool {
	return variables != "" || confirm || language != "" || len(without) > 0
}

// fromChecks refuses what cannot go with --from, and what needs it.
func fromChecks(from, trust string, runPlugins []string, fromCluster bool, folders int, overrides override.Overrides) error {
	switch {
	case from != "" && (fromCluster || folders > 1):
		return errors.New("--from creates one service in one folder: drop --cluster and the extra folders")
	case from == "" && (!overrides.IsEmpty() || trust != "" || len(runPlugins) > 0):
		return errors.New("--values, --set, --trust and --run-plugins go with --from")
	}
	return nil
}

// clusterChecks refuses folders with --cluster, and its options without it.
func clusterChecks(fromCluster, plan bool, folders int, c pactify.ClusterOptions) error {
	switch {
	case fromCluster && folders > 0:
		return errors.New("--cluster reads the cluster, not folders: drop the folders")
	case !fromCluster && !plan && c.Out != "":
		return errors.New("--out goes with --plan or --cluster")
	case !fromCluster && (len(c.Namespaces) > 0 || c.MaxItems != 0 || c.CallWindow != 0 || c.Continue != ""):
		return errors.New("--namespace, --max-items, --call-window and --continue go with --cluster")
	}
	return nil
}

// initChanges are the files an init plan adds or appends to, one change
// line each (printPlanChanges); a file kept as it is changes nothing.
func initChanges(results ...*app.InitResult) []block.FieldChange {
	var out []block.FieldChange
	for _, r := range results {
		if r == nil {
			continue // a folder that failed plans nothing
		}
		for _, f := range r.Files {
			switch f.Action {
			case pactify.Add:
				out = append(out, block.FieldChange{Key: filepath.Join(r.Dir, f.Path), To: "added"})
			case pactify.Append:
				out = append(out, block.FieldChange{Key: filepath.Join(r.Dir, f.Path), From: "present", To: "lines added"})
			}
		}
	}
	return out
}

// initOne pactifies one folder, or creates it from the golden path from.From
// with the trust config the --trust flag or the environment names.
func initOne(cmd *cobra.Command, svc *app.Service, opts app.InitOptions, from app.InitFrom, trust string) (*app.InitResult, error) {
	if from.From == "" {
		return svc.Init(cmd.Context(), opts)
	}
	t, err := app.TemplateTrust(trust)
	if err != nil {
		return nil, err
	}
	from.Trust = t
	return svc.InitFrom(cmd.Context(), opts, from)
}

// printBulk prints each service's plan or result, then a summary table, and
// returns err after, so a failed folder or draft still fails the command.
func printBulk(cmd *cobra.Command, b *pactify.Bulk, err error, format string) error {
	if b == nil {
		return err
	}
	if format == "json" {
		return printJSONExit(cmd, b, err)
	}
	w := cmd.OutOrStdout()
	for _, r := range b.Results {
		if r != nil {
			_ = printInitResult(cmd, r, format) // ponytail: text output never fails
			_, _ = fmt.Fprintln(w)
		}
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "SERVICE\tFOLDER\tADDED\tDEPENDENCIES\tUNKNOWN")
	for _, r := range b.Results {
		if r == nil {
			continue
		}
		added := 0
		for _, f := range r.Files {
			if f.Action != pactify.Keep {
				added++
			}
		}
		deps := "-"
		for i, d := range r.Dependencies {
			if i == 0 {
				deps = d.Name
			} else {
				deps += "," + d.Name
			}
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%d\n", r.Service, r.Dir, added, deps, len(r.Unknown))
	}
	for _, s := range b.Skipped {
		_, _ = fmt.Fprintf(tw, "%s\t\tskipped: a Pacto describes it\t\t\n", s)
	}
	_ = tw.Flush()
	for _, r := range b.Renamed {
		_, _ = fmt.Fprintln(w, "Renamed: "+r)
	}
	printReadCoverage(cmd, b)
	return err
}

// printReadCoverage prints, after the summary, the sources a cluster read did
// not see whole, what the person may not read (counted, never named) and the
// command that resumes a read the item bound stopped.
func printReadCoverage(cmd *cobra.Command, b *pactify.Bulk) {
	w := cmd.OutOrStdout()
	var cut []string
	for _, c := range b.Coverage {
		if c.State != contract.CoverageComplete {
			cut = append(cut, fmt.Sprintf("%s %s (%s)", c.Source, c.State, c.Reason))
		}
	}
	if len(cut) > 0 {
		_, _ = fmt.Fprintln(w, "Coverage: "+strings.Join(cut, ", "))
	}
	var hidden contract.InferredHidden
	for _, r := range b.Results {
		if r != nil && r.Inferred != nil && r.Inferred.Hidden != nil {
			hidden.Callers += r.Inferred.Hidden.Callers
			hidden.Services += r.Inferred.Hidden.Services
		}
	}
	if hidden != (contract.InferredHidden{}) {
		_, _ = fmt.Fprintf(w, "Hidden: %s and %s you may not read\n", words.Count(hidden.Callers, "caller", "callers"), words.Count(hidden.Services, "service", "services"))
	}
	if b.Continue != "" {
		_, _ = fmt.Fprintln(w, "Continue: "+resumeCommand(cmd, b.Continue))
	}
}

// resumeCommand is the pacto init command that ran, with the flags it was
// given and --continue token in place of any it had.
func resumeCommand(cmd *cobra.Command, token string) string {
	parts := []string{"pacto init"}
	cmd.Flags().Visit(func(f *pflag.Flag) {
		switch v := f.Value.(type) {
		case pflag.SliceValue:
			for _, s := range v.GetSlice() {
				parts = append(parts, "--"+f.Name, shellWord(s))
			}
		default:
			switch {
			case f.Name == "continue":
			case f.Value.Type() == "bool" && f.Value.String() == "true":
				parts = append(parts, "--"+f.Name)
			case f.Value.Type() == "bool":
				parts = append(parts, "--"+f.Name+"=false")
			default:
				parts = append(parts, "--"+f.Name, shellWord(f.Value.String()))
			}
		}
	})
	return strings.Join(append(parts, "--continue", token), " ")
}

// shellWord quotes s for a POSIX shell when it holds anything but plain
// path characters.
func shellWord(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./:=,@") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// confirmSensitive is how pacto init --from confirms the sensitive files a
// golden path writes: --confirm-sensitive confirms them, a person at a
// terminal answers the prompt, and anything else confirms nothing.
func confirmSensitive(cmd *cobra.Command, confirmed bool) func([]string) bool {
	return func(files []string) bool {
		in := cmd.InOrStdin()
		if confirmed || !readerIsTerminal(in) {
			return confirmed
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "The golden path writes files only a person approves:\n  %s\nWrite them? [y/N] ", strings.Join(files, "\n  "))
		line, _ := bufio.NewReader(in).ReadString('\n')
		return strings.EqualFold(strings.TrimSpace(line), "y")
	}
}

// readerIsTerminal reports whether r is a terminal: a reader that knows (a
// test's input) says so with an IsTerminal method, a file asks the kernel.
func readerIsTerminal(r io.Reader) bool {
	if t, ok := r.(interface{ IsTerminal() bool }); ok {
		return t.IsTerminal()
	}
	f, ok := r.(interface{ Fd() uintptr })
	return ok && term.IsTerminal(int(f.Fd()))
}
