package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v4/internal/k8sclient"
	"github.com/trianalab/pacto/v4/internal/pactify"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// --- pacto_create ---

func createTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name:        "pacto_create",
		Annotations: writes(false, false, true),
		Description: "Creates a new Pacto service contract from structured inputs. " +
			"Translates user intent (stores_data, data_survives_restart, etc.) into " +
			"correct contract primitives. Scaffolds pacto.yaml plus interface and " +
			"config files. Supports dry_run mode. With pactify it does what `pacto init` does " +
			"to an existing service folder at path: reads its Dockerfile, Kubernetes manifests, Helm charts (statically: no template is rendered and no dependency downloaded), " +
			"Kustomize overlays, Compose files, OpenAPI, AsyncAPI and proto files at any path, catalog-info.yaml and in-repo Argo CD or Flux objects, " +
			"and .github/CODEOWNERS, CODEOWNERS or docs/CODEOWNERS at the root of the enclosing Git repository, above path " +
			"(see 'What Pacto reads from your folder' in the pactify docs) " +
			"(the environment and ConfigMaps become a configuration schema of keys and types with no values, sensitive keys marked writeOnly; " +
			"service URLs become dependencies, " +
			"probes become a health check), plans the contract and, with delivery, the cluster pieces, " +
			"and returns what it found, the dependencies and consumers found, what is Unknown and what to do next. " +
			"The vendors, managed services and legacy hosts the folder names (the environment and ConfigMaps, Helm values*.yaml, Compose environment, " +
			"Kustomize configMapGenerator, SDK manifests and lockfiles, Terraform resources and Crossplane objects) come back in 'externals', " +
			"one row per source (identity, class, confidence, where, kind, path, line, key, origin, host and port only, never a value). " +
			"They are inferred proposals, recorded only in 'inferred' as dependencies[<name>] fields (pacto.inferred.yaml at pack), never in pacto.yaml; " +
			"an SDK, Terraform or key-name source is possible only. 'externalSummary' is the plan line. " +
			"'catalog' names each catalog that classified as '<origin> <digest>' (the same list as inferred.inputs.catalog), " +
			"suffixed ' (embedded)' only when the server assembled no catalog. " +
			"The contract has no publish section and no service.version: pacto ci --publish derives both. " +
			"describe_only changes only the Next lines, which then say how to validate the contract instead of how to publish it: " +
			"set it when you are asked to describe or document a service. " +
			"pactify returns in 'inferred' what the folder shows beyond pacto.yaml, each field with its source, confidence (likely: a file states it; possible: a naming convention) " +
			"and the sources it outranks (keys and types only, never a value), and in 'inferred.findings' what discovery could not read or choose " +
			"(codes DISCOVERY_UNSUPPORTED_FILE, DISCOVERY_AMBIGUOUS, DISCOVERY_CHART_DEPENDENCY_UNLOCKED, DISCOVERY_UNREADABLE, DISCOVERY_UNRESOLVED, DISCOVERY_TRUNCATED, each with its source and message). " +
			"On a folder that already holds pacto.yaml, pactify completes it without changing it; for a new contract 'inferred' is what the pacto.yaml it plans leaves out. " +
			"pacto pack and pacto publish put 'inferred' in the bundle as pacto.inferred.yaml only when pacto.yaml declares pactoVersion 2.5: " +
			"a new contract below 2.5 says so in Next. Completion needs pactoVersion 2.5 (or none): an existing contract below 2.5 keeps mode 'pactify' with no 'inferred' " +
			"and a Next step, so no 'inferred' there means not completed, never nothing to add. " +
			"With cluster each draft is completed too and writes its 'inferred' as pacto.inferred.yaml: cluster fields carry asOf, runtime and fleet fields a completeness, " +
			"a proposed range is 'proposed', never declared, and the result's 'coverage' says which sources the read saw whole. " +
			"max_items bounds each source (a source cut short reads partial). Only a read max_items stopped while listing workloads returns 'continue', which the next call passes back as continue; " +
			"any other source cut short stays partial, with no 'continue', and a resumed read lists it again in full up to max_items. " +
			"It only adds files; dry_run plans and writes nothing. For an AI agent, see pacto_schema. " +
			"With from it creates the service from a golden path like `pacto init --from` (over stdio only): " +
			"golden paths are listed by pacto mcp --fleet (pacto_fleet_entities template=only) or pacto fleet entities --template. " +
			"The result lists each step, such as the signature check and the plugins the path names; a step Pacto cannot confirm says unknown.",
		InputSchema: inputSchema(map[string]property{
			"name":                         {Type: "string", Description: "Service name (DNS-compatible, e.g. 'payment-api')"},
			"description":                  {Type: "string", Description: "Natural-language description; infers interfaces and workload only, never state (set stores_data and friends explicitly)"},
			"path":                         {Type: "string", Description: "Output directory (defaults to service name)"},
			"version":                      {Type: "string", Description: "Service version; leave it empty to let pacto ci --publish derive it"},
			"owner":                        {Type: "string", Description: "The team that owns the service, as a bare team name such as 'billing': usually the team label on its workloads. With pactify it defaults to that label"},
			"domain":                       {Type: "string", Description: "Business domain (service.domain), such as payments; raises pactoVersion to 2.4"},
			"interfaces":                   {Type: "string", Description: "JSON array of interfaces: [{name, type, visibility?}]"},
			"dependencies":                 {Type: "string", Description: "JSON array of dependencies: [{name, ref, required?, compatibility?}] (name is derived from ref when omitted). For a service your company runs with Pacto whose contract is not published yet, give ref as the OCI repository its contract will be published at and compatibility as the versions you accept: Pacto reports it as unresolved until it is published. A dependency this Pacto system does not deliver adds external: true; with no contract to point at, give {name, external: true, version} instead of ref, and its compatibility stays Unknown. Add identity (for example stripe or host/corp-legacy.example) to name the external system it is when its name is not an alias the external catalog knows; it needs pactoVersion 2.5. Leave compatibility out when the versions it accepts are not known: it is written as unknown, impact cannot tell whether a change to that dependency breaks this service, and a BREAKING change to it stays unverified."},
			"workload":                     {Type: "string", Description: "Workload type", Enum: []string{"service", "job", "scheduled"}},
			"stores_data":                  {Type: "boolean", Description: "Whether the service stores data (drives state model; never inferred from the description, unset means stateless)"},
			"data_survives_restart":        {Type: "boolean", Description: "Whether data must survive pod restarts"},
			"data_shared_across_instances": {Type: "boolean", Description: "Whether data is shared across instances"},
			"data_loss_impact":             {Type: "string", Description: "Impact of data loss", Enum: []string{"low", "medium", "high"}},
			"config_properties":            {Type: "string", Description: "JSON array of config properties: [{name, type?, required?}]"},
			"metadata":                     {Type: "string", Description: "JSON object of metadata key-value pairs"},
			"dry_run":                      {Type: "boolean", Description: "If true, validate and return result without writing files"},
			"pactify":                      {Type: "boolean", Description: "Read the existing service folder at path (Dockerfile, Kubernetes manifests, Helm charts, Kustomize, Compose, interface specs, catalog-info.yaml, GitOps objects, and CODEOWNERS from the enclosing repository root) and plan its contract like `pacto init`; uses name, owner, path and dry_run, and ignores the intent arguments"},
			"describe_only":                {Type: "boolean", Description: "With pactify: the Next lines say how to validate the contract, never how to publish it, and delivery is refused. Use it when you are asked to describe or document a service"},
			"delivery":                     {Type: "boolean", Description: "With pactify or from: also plan, for a manifests deploy, delivery/pacto.yaml, the Pacto resource that ships inside every version (Pacto creates each environment's Stage once delivery is on); for a chart deploy nothing, and the Next line names the Stage spec.applyRef (not with describe_only; with pactify the deploy artifact is the one pacto ci --publish assembles from the folder; with from, the golden path must publish a manifests or chart artifact under publish.deploy)"},
			"registry":                     {Type: "string", Description: "With pactify: where to publish, as host/path (default: read from the workload's image)"},
			"no_transparency_log":          {Type: "boolean", Description: "With from only: write transparencyLog: false under the golden path's publish.sign"},
			"insecure_registry":            {Type: "boolean", Description: "With delivery: the registry speaks plain HTTP, so the Next lines say how the Pacto resource reads its contract over plain HTTP (a local registry only)"},
			"registry_secret":              {Type: "string", Description: "With delivery: the docker-registry Secret, in the namespace of delivery/pacto.yaml, that the Pacto resource logs in to a private registry with"},
			"fleet_roots":                  {Type: "string", Description: "With pactify: JSON array of folders of other services' contracts, searched for the services that use this one"},
			"paths":                        {Type: "string", Description: "With pactify: JSON array of service folders, each planned like path and named after its folder (name is ignored); dry_run defaults to true"},
			"cluster":                      {Type: "boolean", Description: "With pactify: draft a contract for every workload in the current kubeconfig context that no Pacto describes, into path/<namespace>/<name>, with each service it was seen calling as a dependency with compatibility unknown and a proposed range, in a comment, from the lowest version the Pactos describing it report when they agree on one contract; dry_run defaults to true"},
			"namespaces":                   {Type: "string", Description: "With cluster: JSON array of namespaces to read (default: every namespace)"},
			"max_items":                    {Type: "integer", Description: "With cluster: the most items read per kind of object; a kind cut short reads as partial (default 10000)"},
			"call_window":                  {Type: "string", Description: "With cluster: how far back a call counts as a dependency, as a Go duration such as 24h (at least 1m, default 24h)"},
			"continue":                     {Type: "string", Description: "With cluster: the 'continue' token a read max_items stopped while listing workloads returned; resumes the read where it left off"},
			"from":                         {Type: "string", Description: "A golden path to create the service from: an oci:// reference or a directory. Takes name, owner (required), domain, path, registry, values, set, run_plugins, describe_only, delivery and its options, and dry_run"},
			"values":                       {Type: "string", Description: "With from: JSON object merged over the golden path's contract, such as {\"service\": {\"summary\": \"Gift card balances\"}}; a null removes a field"},
			"set":                          {Type: "string", Description: "With from: JSON array of key=value strings applied after values, such as [\"service.summary=Gift card balances\"]"},
			"run_plugins":                  {Type: "string", Description: "With from: JSON array of the plugins the golden path names to run, by name. Plan with dry_run first: its plugin steps list each plugin and the binary it runs. Nothing runs that is not named here"},
			"language":                     {Type: "string", Description: "With from: the skeleton the service starts from, one of the ids the golden path's service.template.skeletons lists (go, python, java, node or dotnet in the starter catalog); default its only one"},
			"variables":                    {Type: "string", Description: "With from: JSON object of the golden path's template variables, checked against its template/variables.schema.json (a value outside one is ParameterOutOfRange). A golden path that writes CI, code owners, a Dockerfile or a secret reference lists them under sensitive with dry_run and refuses the write (TemplateFileSensitive): a person runs pacto init --from --confirm-sensitive"},
		}, []string{"name"}),
	}
}

// createArgs is the wire shape of pacto_create. The three intent booleans are
// pointers so an omitted argument reads as false; the description never
// infers them.
type createArgs struct {
	Name                      string `json:"name"`
	Description               string `json:"description"`
	Path                      string `json:"path"`
	Version                   string `json:"version"`
	Owner                     string `json:"owner"`
	Domain                    string `json:"domain"`
	Interfaces                string `json:"interfaces"`
	Dependencies              string `json:"dependencies"`
	Workload                  string `json:"workload"`
	StoresData                *bool  `json:"stores_data"`
	DataSurvivesRestart       *bool  `json:"data_survives_restart"`
	DataSharedAcrossInstances *bool  `json:"data_shared_across_instances"`
	DataLossImpact            string `json:"data_loss_impact"`
	ConfigProperties          string `json:"config_properties"`
	Metadata                  string `json:"metadata"`
	DryRun                    *bool  `json:"dry_run"`
	Pactify                   bool   `json:"pactify"`
	DescribeOnly              bool   `json:"describe_only"`
	Delivery                  bool   `json:"delivery"`
	Registry                  string `json:"registry"`
	FleetRoots                string `json:"fleet_roots"`
	NoTransparencyLog         bool   `json:"no_transparency_log"`
	InsecureRegistry          bool   `json:"insecure_registry"`
	RegistrySecret            string `json:"registry_secret"`
	Paths                     string `json:"paths"`
	Cluster                   bool   `json:"cluster"`
	Namespaces                string `json:"namespaces"`
	MaxItems                  int    `json:"max_items"`
	CallWindow                string `json:"call_window"`
	Continue                  string `json:"continue"`
	From                      string `json:"from"`
	Values                    string `json:"values"`
	Set                       string `json:"set"`
	RunPlugins                string `json:"run_plugins"`
	Variables                 string `json:"variables"`
	Language                  string `json:"language"`
}

func createHandler(a Authoring, served func(string) bool, version string) mcpsdk.ToolHandlerFor[createArgs, any] {
	base := pactify.Options{PactoVersion: version, Catalog: a.Catalog, CatalogUnavailable: a.CatalogUnavailable}
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, args createArgs) (*mcpsdk.CallToolResult, any, error) {
		if args.From != "" {
			return createFromPath(ctx, args, a.Init)
		}
		if err := fromOnlyArgs(args); err != nil {
			return nil, nil, err
		}
		if args.Pactify {
			return pactifyFolder(ctx, args, base)
		}
		if args.Cluster || args.Namespaces != "" || args.MaxItems != 0 || args.CallWindow != "" || args.Continue != "" {
			return nil, nil, refusal.New(refusal.ArgumentInvalid, "pactify", "cluster, namespaces, max_items, call_window and continue go with pactify")
		}
		input := CreateInput{
			Name:                      args.Name,
			Description:               args.Description,
			Path:                      args.Path,
			Version:                   args.Version,
			Owner:                     args.Owner,
			Domain:                    args.Domain,
			Workload:                  args.Workload,
			StoresData:                args.StoresData,
			DataSurvivesRestart:       args.DataSurvivesRestart,
			DataSharedAcrossInstances: args.DataSharedAcrossInstances,
			DataLossImpact:            args.DataLossImpact,
			DryRun:                    args.DryRun != nil && *args.DryRun,
		}

		if err := unmarshalFields([]jsonField{
			{"interfaces", args.Interfaces, &input.Interfaces},
			{"dependencies", args.Dependencies, &input.Dependencies},
			{"config_properties", args.ConfigProperties, &input.ConfigProperties},
			{"metadata", args.Metadata, &input.Metadata},
		}); err != nil {
			return nil, nil, err
		}

		result, err := Create(input)
		if err != nil {
			return nil, nil, err
		}
		result.Chain = promoteChain(result.Summary.Name, result.Summary.Version, filepath.Dir(result.Path), served)
		res, err := jsonResult(result)
		return res, nil, err
	}
}

// fromOnlyArgs refuses the arguments that only make sense with from.
func fromOnlyArgs(args createArgs) error {
	if args.Values != "" || args.Set != "" || args.RunPlugins != "" || args.Variables != "" || args.Language != "" {
		return refusal.New(refusal.ArgumentInvalid, "from", "values, set, run_plugins, variables and language go with from")
	}
	return nil
}

// pactifyFolder is pacto_create with pactify: `pacto init` for an agent.
// Several folders or a whole cluster only plan unless dry_run is false. A
// completed folder's record names version and no commit: the server may run
// outside a checkout. base holds the Pacto version and the server's catalog.
func pactifyFolder(ctx context.Context, args createArgs, base pactify.Options) (*mcpsdk.CallToolResult, any, error) {
	cluster, err := clusterArgs(args)
	if err != nil {
		return nil, nil, err
	}
	plan := args.Paths != "" || args.Cluster
	if args.DryRun != nil {
		plan = *args.DryRun
	}
	opts := pactify.Options{Dir: args.Path, Name: args.Name, Owner: args.Owner, Domain: args.Domain, Registry: args.Registry,
		Delivery: args.Delivery, DescribeOnly: args.DescribeOnly, Plan: plan, NoTransparencyLog: args.NoTransparencyLog,
		InsecureRegistry: args.InsecureRegistry, RegistrySecret: args.RegistrySecret, PactoVersion: base.PactoVersion,
		Catalog: base.Catalog, CatalogUnavailable: base.CatalogUnavailable}
	var paths []string
	if err := unmarshalFields([]jsonField{
		{"fleet_roots", args.FleetRoots, &opts.FleetRoots},
		{"paths", args.Paths, &paths},
		{"namespaces", args.Namespaces, &cluster.Namespaces},
	}); err != nil {
		return nil, nil, err
	}
	if args.Cluster || args.Paths != "" {
		opts.Dir, opts.Name = "", "" // each service is named after its folder or workload
	}
	var b *pactify.Bulk
	switch {
	case args.Cluster:
		var dyn dynamic.Interface
		if dyn, err = newDynamic(); err == nil {
			b, err = pactifyCluster(ctx, dyn, opts, cluster, os.WriteFile)
		}
	case args.Paths != "":
		b, err = pactify.Many(ctx, opts, paths, os.WriteFile)
	default:
		r, err := pactify.Init(ctx, opts, os.WriteFile)
		if err != nil {
			return nil, nil, err
		}
		res, err := jsonResult(r)
		return res, nil, err
	}
	if b == nil {
		return nil, nil, err
	}
	// A folder or draft that failed does not hide the ones already written:
	// the results come first and the error after, as the CLI prints them.
	if err == nil {
		res, jerr := jsonResult(b)
		return res, nil, jerr
	}
	return refusedWith(failed("pacto_create", err.Error()), "written", b, b)
}

// clusterArgs is the cluster read pacto_create asks for, written at path;
// the namespaces, bound, window and resume token go only with cluster, and
// are refused here in the words of the tool's arguments.
func clusterArgs(args createArgs) (pactify.ClusterOptions, error) {
	c := pactify.ClusterOptions{Out: args.Path, MaxItems: args.MaxItems, Continue: args.Continue}
	switch {
	case !args.Cluster && (args.Namespaces != "" || args.MaxItems != 0 || args.CallWindow != "" || args.Continue != ""):
		return c, refusal.New(refusal.ArgumentInvalid, "cluster", "namespaces, max_items, call_window and continue go with cluster")
	case args.MaxItems < 0:
		return c, refusal.New(refusal.ArgumentInvalid, "max_items", "max_items must not be negative")
	case args.CallWindow == "":
		return c, nil
	}
	d, err := time.ParseDuration(args.CallWindow)
	switch {
	case err != nil:
		return c, refusal.New(refusal.ArgumentInvalid, "call_window", fmt.Sprintf("call_window %q is not a duration such as 24h", args.CallWindow))
	case d < time.Minute:
		return c, refusal.New(refusal.ArgumentInvalid, "call_window", fmt.Sprintf("call_window %q is shorter than the 1m minimum", args.CallWindow))
	}
	c.CallWindow = d
	return c, nil
}

// errFromOverHTTP refuses pacto_create from on a server with no Initializer:
// the command layer passes none over HTTP. Nothing was read or written, so
// it is no CallFailed, and its next step is the CLI or a stdio server.
func errFromOverHTTP() *refusal.Refusal {
	r := refusal.New(refusal.ExecuteNeedsStdio, "from", "creating from a golden path serves stdio only: over HTTP every caller would pull with this "+
		"process's registry credentials; run pacto mcp over stdio beside the agent").WithCLI("pacto init --from <ref>")
	r.MCP = "" // no tool on this server creates from a golden path
	return r
}

// createFromPath is pacto_create with from: `pacto init --from` for an agent.
// A nil init refuses before anything is read, pulled or written.
func createFromPath(ctx context.Context, args createArgs, init Initializer) (*mcpsdk.CallToolResult, any, error) {
	if init == nil {
		return nil, nil, errFromOverHTTP()
	}
	if bad := fromConflicts(args); len(bad) > 0 {
		return nil, nil, refusal.New(refusal.ArgumentInvalid, "from", fmt.Sprintf("from creates the service from a golden path, so it does not take %s: "+
			"change the path's contract with values or set", strings.Join(bad, ", ")))
	}
	opts := pactify.Options{Dir: args.Path, Name: args.Name, Owner: args.Owner, Domain: args.Domain, Registry: args.Registry,
		DescribeOnly: args.DescribeOnly, Plan: args.DryRun != nil && *args.DryRun, NoTransparencyLog: args.NoTransparencyLog,
		Delivery: args.Delivery, InsecureRegistry: args.InsecureRegistry, RegistrySecret: args.RegistrySecret}
	req := FromRequest{Ref: args.From, Language: args.Language}
	if err := unmarshalFields([]jsonField{
		{"values", args.Values, &req.Values},
		{"set", args.Set, &req.Set},
		{"run_plugins", args.RunPlugins, &req.RunPlugins},
		{"variables", args.Variables, &req.Variables},
	}); err != nil {
		return nil, nil, err
	}
	r, err := init(ctx, opts, req)
	if err != nil {
		return nil, nil, err
	}
	res, err := jsonResult(r)
	return res, nil, err
}

// fromConflicts names the arguments sent with from that it does not take:
// the intent arguments describe a new contract, and the pactify ones read a
// folder or a cluster.
func fromConflicts(args createArgs) []string {
	var bad []string
	for _, a := range []struct {
		name string
		set  bool
	}{
		{"description", args.Description != ""}, {"version", args.Version != ""},
		{"interfaces", args.Interfaces != ""}, {"dependencies", args.Dependencies != ""},
		{"workload", args.Workload != ""}, {"stores_data", args.StoresData != nil},
		{"data_survives_restart", args.DataSurvivesRestart != nil},
		{"data_shared_across_instances", args.DataSharedAcrossInstances != nil},
		{"data_loss_impact", args.DataLossImpact != ""}, {"config_properties", args.ConfigProperties != ""},
		{"metadata", args.Metadata != ""}, {"pactify", args.Pactify}, {"paths", args.Paths != ""},
		{"cluster", args.Cluster}, {"namespaces", args.Namespaces != ""}, {"fleet_roots", args.FleetRoots != ""},
		{"max_items", args.MaxItems != 0}, {"call_window", args.CallWindow != ""}, {"continue", args.Continue != ""},
	} {
		if a.set {
			bad = append(bad, a.name)
		}
	}
	return bad
}

// newDynamic is the cluster client the cluster argument reads with.
var newDynamic = k8sclient.NewDynamic

// pactifyCluster drafts the cluster's workloads; a package variable so tests
// read the options it is given.
var pactifyCluster = pactify.Cluster

// --- pacto_edit ---

func editTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name:        "pacto_edit",
		Annotations: writes(true, false, true),
		Description: "Edits an existing Pacto contract. Supports adding/removing interfaces, " +
			"dependencies and configuration references, environments and their values, the service lifecycle, " +
			"the golden path template, workload and state semantics, metadata and more. " +
			"A field that needs a newer pactoVersion (each says which) raises an older declared one only when the contract already passes validation and validation at the new version finds nothing new; otherwise the edit fails naming the finding the raise would add, or what already fails (run pacto_check). A 1.x or unknown pactoVersion is never raised. " +
			"Validates the result before writing; when the edit adds configuration references or environments or sets environment values, " +
			"the edited bundle must pass the same check as pacto_check, so values are checked against the referenced contract's configuration schema, " +
			"and a reference the service depends on (values for it, a 2.4 contract or a ranged dependency on the same repository) that cannot be resolved fails the edit; any other unresolvable reference is a warning. Nothing is written unless the check passes; then every file is written together. Supports dry_run mode. " +
			"The result lists the changes made and warnings, such as an owner that is not a bare team name. " +
			"Dry run or not, it also carries impact (who the edit affects, from the fleet snapshot, absent when this session has none), " +
			"chain (the steps that carry the edit to running: publish, then a promote on each Stage, naming a tool only when this session serves it) and executor (who acts on the published revision).",
		InputSchema: inputSchema(map[string]property{
			"path":                         {Type: "string", Description: "Path to directory containing pacto.yaml (defaults to '.')"},
			"name":                         {Type: "string", Description: "New service name"},
			"version":                      {Type: "string", Description: "New service version"},
			"owner":                        {Type: "string", Description: "The team that owns the service, as a bare team name such as 'billing': usually the team label on its workloads"},
			"domain":                       {Type: "string", Description: "The business domain the service belongs to, as a lowercase slug such as 'payments'. Sets service.domain; needs pactoVersion 2.4"},
			"offering":                     {Type: "string", Description: "The kind of platform offering the service provides to other teams, as a lowercase slug such as 'postgresql' or 'shared-config'. Sets service.offering; needs pactoVersion 2.4"},
			"summary":                      {Type: "string", Description: "One line that says what the service is for. Sets service.summary; needs pactoVersion 2.4"},
			"add_interfaces":               {Type: "string", Description: "JSON array of interfaces to add: [{name, type, visibility?}]"},
			"remove_interfaces":            {Type: "string", Description: "JSON array of interface names to remove: [\"name1\", \"name2\"]"},
			"add_dependencies":             {Type: "string", Description: "JSON array of dependencies to add: [{name, ref, required?, compatibility?}] (name is derived from ref when omitted). For a service your company runs with Pacto whose contract is not published yet, give ref as the OCI repository its contract will be published at and compatibility as the versions you accept: Pacto reports it as unresolved until it is published. A dependency this Pacto system does not deliver adds external: true; with no contract to point at, give {name, external: true, version} instead of ref, and its compatibility stays Unknown. Add identity (for example stripe or host/corp-legacy.example) to name the external system it is when its name is not an alias the external catalog knows; it needs pactoVersion 2.5. Leave compatibility out when the versions it accepts are not known: it is written as unknown, impact cannot tell whether a change to that dependency breaks this service, and a BREAKING change to it stays unverified."},
			"add_configuration_refs":       {Type: "string", Description: "JSON array of configuration references to add: [{name?, ref, required?, configuration?, values?}], each pointing at a published contract whose configuration this service takes, such as a platform offering's. configuration names which of the referenced contract's configurations it takes (needed when it declares more than one) and values are this service's values for it. Before anything is written the edited bundle gets the check pacto_check runs: the referenced contract must resolve when the service depends on it, and every value given inline or in an environment file must match its selected configuration schema. configuration or values need pactoVersion 2.4"},
			"remove_configuration_refs":    {Type: "string", Description: "JSON array of configuration references to remove, each by name or ref: [\"db\"]. Their values are removed from every environment file"},
			"add_environments":             {Type: "string", Description: "JSON array of environments to add: [{name, file?, noFile?, lifetime?, expires?, owner?}]. file defaults to environments/<name>.yaml unless noFile is true, and is created holding {} when it does not exist; noFile declares the environment with no values file, so each configuration runs on its defaults, and needs pactoVersion 2.6. Values an existing file already holds are checked like set_environment_values before anything is written. lifetime is temporary or persistent; expires is an RFC 3339 time and needs lifetime temporary; owner is {team, dri?, contacts?} when the environment's owner is not the service owner. Needs pactoVersion 2.3, or 2.4 with lifetime, expires or owner"},
			"remove_environments":          {Type: "string", Description: "JSON array of environment names to remove: [\"pr-482\"]. Each file no other environment names is deleted. Checked like every edit before anything is written; nothing in a cluster changes"},
			"set_environment_values":       {Type: "string", Description: "JSON array of values to merge into environment files: [{environment, configuration, values}]. The environment and configuration must be declared, by the contract or this edit. Objects merge key by key and a null removes its key. The merged values are checked against the configuration's schema, a referenced contract's included, before anything is written"},
			"lifecycle":                    {Type: "string", Description: "JSON object that sets service.lifecycle: {deprecated, sunset?, successor?}, dates as YYYY-MM-DD and successor as an absolute URL such as the oci:// reference of the service that replaces this one; {clear: true} removes it. Setting it needs pactoVersion 2.4"},
			"template":                     {Type: "string", Description: "JSON object that sets service.template, which makes the contract a golden path other services are created from: {plugins?: [{name, description?, options?}]}, each plugin a generate plugin the path offers to run; {clear: true} removes it. Setting it needs pactoVersion 2.4. service.origin has no setter: only pacto_create from and pacto init --from write it"},
			"add_policy_refs":              {Type: "string", Description: "JSON array of policy references to add: [{name?, ref}]"},
			"remove_dependencies":          {Type: "string", Description: "JSON array of dependency refs to remove: [\"ref1\", \"ref2\"]; an external dependency with no ref is removed by name"},
			"workload":                     {Type: "string", Description: "New workload type", Enum: []string{"service", "job", "scheduled"}},
			"stores_data":                  {Type: "boolean", Description: "Whether the service stores data"},
			"data_survives_restart":        {Type: "boolean", Description: "Whether data must survive pod restarts"},
			"data_shared_across_instances": {Type: "boolean", Description: "Whether data is shared across instances"},
			"data_loss_impact":             {Type: "string", Description: "Impact of data loss", Enum: []string{"low", "medium", "high"}},
			"add_config_properties":        {Type: "string", Description: "JSON array of config properties to add: [{name, type?, required?}]"},
			"set_metadata":                 {Type: "string", Description: "JSON object of metadata to set"},
			"remove_metadata":              {Type: "string", Description: "JSON array of metadata keys to remove"},
			"dry_run":                      {Type: "boolean", Description: "If true, validate and return result without writing"},
		}, nil),
	}
}

// editArgs is the wire shape of pacto_edit. Every optional scalar is a pointer,
// so an argument the caller never sent leaves the contract's current value alone.
type editArgs struct {
	Path                      string  `json:"path"`
	Name                      *string `json:"name"`
	Version                   *string `json:"version"`
	Owner                     *string `json:"owner"`
	Domain                    *string `json:"domain"`
	Offering                  *string `json:"offering"`
	Summary                   *string `json:"summary"`
	AddConfigurationRefs      string  `json:"add_configuration_refs"`
	RemoveConfigurationRefs   string  `json:"remove_configuration_refs"`
	AddEnvironments           string  `json:"add_environments"`
	RemoveEnvironments        string  `json:"remove_environments"`
	SetEnvironmentValues      string  `json:"set_environment_values"`
	Lifecycle                 string  `json:"lifecycle"`
	Template                  string  `json:"template"`
	AddPolicyRefs             string  `json:"add_policy_refs"`
	AddInterfaces             string  `json:"add_interfaces"`
	RemoveInterfaces          string  `json:"remove_interfaces"`
	AddDependencies           string  `json:"add_dependencies"`
	RemoveDependencies        string  `json:"remove_dependencies"`
	Workload                  *string `json:"workload"`
	StoresData                *bool   `json:"stores_data"`
	DataSurvivesRestart       *bool   `json:"data_survives_restart"`
	DataSharedAcrossInstances *bool   `json:"data_shared_across_instances"`
	DataLossImpact            *string `json:"data_loss_impact"`
	AddConfigProperties       string  `json:"add_config_properties"`
	SetMetadata               string  `json:"set_metadata"`
	RemoveMetadata            string  `json:"remove_metadata"`
	DryRun                    bool    `json:"dry_run"`
}

func editHandler(validate Validator, opts EditOptions) mcpsdk.ToolHandlerFor[editArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, args editArgs) (*mcpsdk.CallToolResult, any, error) {
		input := EditInput{
			Path:                      args.Path,
			Name:                      args.Name,
			Version:                   args.Version,
			Owner:                     args.Owner,
			Domain:                    args.Domain,
			Offering:                  args.Offering,
			Summary:                   args.Summary,
			Workload:                  args.Workload,
			StoresData:                args.StoresData,
			DataSurvivesRestart:       args.DataSurvivesRestart,
			DataSharedAcrossInstances: args.DataSharedAcrossInstances,
			DataLossImpact:            args.DataLossImpact,
			DryRun:                    args.DryRun,
		}

		if err := unmarshalFields([]jsonField{
			{"add_interfaces", args.AddInterfaces, &input.AddInterfaces},
			{"remove_interfaces", args.RemoveInterfaces, &input.RemoveInterfaces},
			{"add_dependencies", args.AddDependencies, &input.AddDependencies},
			{"remove_dependencies", args.RemoveDependencies, &input.RemoveDeps},
			{"add_configuration_refs", args.AddConfigurationRefs, &input.AddConfigurationRefs},
			{"remove_configuration_refs", args.RemoveConfigurationRefs, &input.RemoveConfigurationRefs},
			{"add_environments", args.AddEnvironments, &input.AddEnvironments},
			{"remove_environments", args.RemoveEnvironments, &input.RemoveEnvironments},
			{"set_environment_values", args.SetEnvironmentValues, &input.SetEnvironmentValues},
			{"lifecycle", args.Lifecycle, &input.Lifecycle},
			{"template", args.Template, &input.Template},
			{"add_policy_refs", args.AddPolicyRefs, &input.AddPolicyRefs},
			{"add_config_properties", args.AddConfigProperties, &input.AddConfigProperties},
			{"set_metadata", args.SetMetadata, &input.SetMetadata},
			{"remove_metadata", args.RemoveMetadata, &input.RemoveMetadata},
		}); err != nil {
			return nil, nil, err
		}

		result, err := Edit(ctx, validate, opts, input)
		if err != nil {
			return nil, nil, err
		}
		res, err := jsonResult(result)
		return res, nil, err
	}
}

// --- pacto_check ---

func checkTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name:        "pacto_check",
		Annotations: readOnly(true),
		Description: "Validates a Pacto contract the way `pacto validate` and CI do, and returns structured results including " +
			"each stage's status, located errors, warnings, next (the one command to run now), a contract summary, " +
			"how complete the contract is section by section with the YAML that declares each gap (contractCompleteness) and actionable suggestions for " +
			"improvement with ready-to-use pacto_edit tool calls, such as an owner that is not a bare team name " +
			"or an external dependency whose compatibility can never be confirmed. " +
			"Environment values for an offering may change only its tunable fields (codes TierNotTunable, ParameterOutOfRange, ParameterNotDeclared and ClassNotOffered); each finding ends with the next step.",
		InputSchema: inputSchema(map[string]property{
			"path":         {Type: "string", Description: "Path to directory containing pacto.yaml (defaults to '.')"},
			"environments": {Type: "string", Description: "Comma-separated names of two or more distinct environments, such as test,production: the result lists the environments compared in comparedEnvironments and the configuration values that differ between them in environmentDifferences, absent when they agree (all declared environments when empty and the contract declares two or more)"},
		}, nil),
	}
}

type checkArgs struct {
	Path         string `json:"path"`
	Environments string `json:"environments"`
}

// environmentNames splits a comma-separated list of environment names; an
// empty list is none and an empty name is an error.
func environmentNames(list string) ([]string, error) {
	if strings.TrimSpace(list) == "" {
		return nil, nil
	}
	names := strings.Split(list, ",")
	for i, name := range names {
		if names[i] = strings.TrimSpace(name); names[i] == "" {
			return nil, fmt.Errorf("environments %q holds an empty name; separate names with one comma, as in test,production", list)
		}
	}
	return names, nil
}

func checkHandler(validate Validator) mcpsdk.ToolHandlerFor[checkArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, args checkArgs) (*mcpsdk.CallToolResult, any, error) {
		envs, err := environmentNames(args.Environments)
		if err != nil {
			return nil, nil, err
		}
		result, err := Check(ctx, validate, args.Path, envs)
		if err != nil {
			return nil, nil, err
		}
		res, err := jsonResult(result)
		return res, nil, err
	}
}

// --- pacto_schema ---

func schemaTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name:        "pacto_schema",
		Annotations: readOnly(false),
		Description: "Returns the Pacto contract JSON Schema, how to describe an AI agent as a service and the documentation link. " +
			"Pacto tells you which services a change breaks before it ships, and checks what is actually running. " +
			"Call this FIRST before creating or editing contracts to understand the format.",
		InputSchema: inputSchema(map[string]property{}, nil),
	}
}

const docsURL = "https://pacto.run/latest/"

// agentGuidance is how to describe an AI agent, inline because an agent
// reads the tool's answer and rarely the page it links.
const agentGuidance = "An AI agent is a service and uses the same sections. The tools it exposes are an interface " +
	"of type mcp whose ref is a tools/list result; removing a tool is breaking, adding one is non-breaking. " +
	"The model it calls is a dependency: one with a contract is compared by its range, one without is " +
	"external: true with its version, so swapping it is potentially breaking. Its eval suite is a checks entry, " +
	"run by an eval runner that signs its result. See " + docsURL + "contract-reference/checks/#an-agent-is-a-service"

type schemaResult struct {
	Description string `json:"description"`
	Agents      string `json:"agents"`
	Docs        string `json:"docs"`
	JSONSchema  string `json:"jsonSchema"`
}

// schemaHandler answers pacto_schema. remote swaps the sentence on the file
// tools for where they run, since an HTTP server does not offer them.
func schemaHandler(remote bool) mcpsdk.ToolHandlerFor[struct{}, any] {
	tools := "Use pacto_create to generate new contracts and pacto_edit to " +
		"modify existing ones. Use pacto_check to validate and get improvement suggestions."
	if remote {
		tools = remoteAuthoringSentence
	}
	return func(_ context.Context, _ *mcpsdk.CallToolRequest, _ struct{}) (*mcpsdk.CallToolResult, any, error) {
		result := schemaResult{
			Description: "Pacto tells you which services a change breaks before it ships, and checks what is actually running. " +
				"A pacto.yaml file describes one service: who owns it (service.owner.team, a bare team name such as billing), " +
				"its interfaces, the services it calls and the versions of each it accepts, its configuration, " +
				"workload and state semantics, health and policies. The publish section is opt-in and only pacto publish reads it. " +
				"Only what you want to pin is required: an empty pacto.yaml is valid, Pacto names the service from its folder, " +
				"and a dependency with compatibility: unknown is never counted as compatible. " +
				tools,
			Agents:     agentGuidance,
			Docs:       docsURL,
			JSONSchema: string(validation.SchemaBytes()),
		}
		res, err := jsonResult(result)
		return res, nil, err
	}
}

// --- schema helpers ---

type property struct {
	Type        string
	Description string
	Enum        []string // optional: closed set of allowed string values
	Items       string   // with Type array: the type of each item
	Pattern     string   // optional: the regular expression a string value matches
}

// inputSchema builds the tool's declared JSON Schema. It is the schema the SDK
// validates every incoming call against, so a property's declared type and enum
// are enforced rather than advisory.
func inputSchema(props map[string]property, required []string) map[string]any {
	isRequired := make(map[string]bool, len(required))
	for _, name := range required {
		isRequired[name] = true
	}
	propMap := make(map[string]any, len(props))
	for name, p := range props {
		entry := map[string]any{
			"type":        any(p.Type),
			"description": p.Description,
		}
		// An LLM caller routinely sends an explicit null for an optional
		// argument it is not using. Rejecting that fails the whole call over the
		// one argument the caller said it did not want — the edit it did ask for
		// never happens — so for an optional argument null is declared valid and
		// decodes to the same zero value an omitted argument does. A required
		// argument keeps rejecting null: there "not provided" is the error.
		optional := !isRequired[name]
		if optional {
			entry["type"] = []string{p.Type, "null"}
		}
		if p.Items != "" {
			entry["items"] = map[string]any{"type": p.Items}
		}
		if p.Pattern != "" {
			entry["pattern"] = p.Pattern
		}
		if len(p.Enum) > 0 {
			vals := make([]any, 0, len(p.Enum)+1)
			for _, v := range p.Enum {
				vals = append(vals, v)
			}
			if optional {
				vals = append(vals, nil)
			}
			entry["enum"] = vals
		}
		propMap[name] = entry
	}
	schema := map[string]any{
		"type":       "object",
		"properties": propMap,
	}
	// An argument nobody declared is a mistake, most often a misremembered name.
	// Accepting it silently drops it and answers as if the caller had never asked
	// for it. A tool that declares no properties has no name to misremember, and
	// real clients send a dummy argument to zero-argument tools, so closing it
	// there rejects every call and buys nothing.
	if len(propMap) > 0 {
		schema["additionalProperties"] = false
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}
