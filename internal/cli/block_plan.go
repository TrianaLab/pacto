package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/k8sclient"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// blockArgs are the flags pacto block plan and pacto block publish share:
// the change (start, values) and the caller (registry, cluster, signer).
type blockArgs struct {
	start, values, valuesJSON, output string
	// trustFile is the trust list --trust-file names.
	trustFile string
	// block is the reference of the block an edit's values fill, action
	// what the change does to the block.
	block, action string
	language      string
	variables     string
	envValues     []string
	// accept names, with a workload start, the dependencies whose proposed
	// range is accepted, else the proposed fields an accept edit accepts.
	accept []string
	// set and reset are the document paths an edit sets (path=value) and
	// the keys it resets to their defaults.
	set, reset []string
	// implements is the interface an offering implements (--implements).
	implements string
	proposed   bool
	upgrade    bool
	// vuln is the vulnerability an accept edit accepts, its until date and why.
	vuln block.AcceptVulnerability
	req  app.DeclareRequest
	acc  app.AcceptOptions
	// published, when set, runs once publish wrote r (or found the
	// declaration unchanged), before it prints: --pending closes the draft.
	published func(r block.Ref) error
	// runTrust is whom the person trusts for this run on an import or a
	// catalog start; its key is also the golden-path start's template keys.
	runTrust app.RunTrust
	// acceptUnsigned is the digests of unsigned producer packages the
	// person accepts on a catalog start.
	acceptUnsigned []string
	// overlay is the file of the overlay an import start narrows with.
	overlay string
	// adopt are the adoption plan's flags, registered on pacto block plan.
	adopt adoptArgs
	// interfaces are the interfaces a scratch or external start names
	// inline, as <name>:<port>/<protocol>.
	interfaces []string
}

// register adds the shared flags to f.
func (a *blockArgs) register(f *pflag.FlagSet) {
	f.StringVar(&a.start, "start", "", "where the draft starts: scratch, workload:<name>, inferred:<ref>, wrap:<file>, golden-path:<ref>, external:<identity>, catalog:<ref>, import:<ref> or import:<catalog>/<entry>, upgrade-origin:<ref>, revision:<digest> or adopt-live")
	f.StringVar(&a.block, "block", "", "the reference of the block the values fill, oci://repo:version@digest: the values are checked against its parameters")
	f.StringVar(&a.action, "action", "", "what the change does to the block: edit (the default), delete or retire")
	f.StringVar(&a.values, "values", "", "a YAML or JSON file of the values the change sets (with golden-path: offering -> values)")
	f.StringVar(&a.valuesJSON, "values-json", "", "the values the change sets, as one JSON object")
	f.StringArrayVar(&a.envValues, "environment-values", nil, "an environment's values as <environment>=<file>; repeat it for more")
	f.StringVarP(&a.output, "output", "o", "text", "output: text, yaml (the declarations alone) or json")
	f.StringVar(&a.req.Registry, "registry", "", "the registry the block is published to, as host/path")
	f.StringVarP(&a.req.Namespace, "namespace", "n", "", "with workload:, the namespace of the workload (default: every namespace the name is found in)")
	f.StringVar(&a.req.Dir, "dir", "", "with workload: or inferred: on an offering, a folder to declare instead of a new draft; with upgrade-origin:, the service's working tree (default: the current folder)")
	f.StringVar(&a.variables, "variables", "", "with golden-path:, a YAML or JSON file of the golden path's template variables, checked against its template/variables.schema.json")
	f.StringVar(&a.language, "language", "", "with golden-path:, the skeleton the service starts from, one of the ids the golden path's service.template.skeletons lists")
	f.BoolVar(&a.upgrade, "upgrade-origin", false, "move the service in --dir to the newest revision of the golden path its service.origin names: --start upgrade-origin: with no ref")
	f.StringVar(&a.req.Version, "version", "", "the version a person publishes (MAJOR.MINOR.PATCH, above the newest)")
	f.StringVar(&a.req.Owner, "owner", "", "the team that owns the block; required on an offering's first acceptance and on a claim")
	f.StringVar(&a.req.Offering, "offering", "", "with external:, the platform offering the external system joins")
	f.StringVar(&a.req.Detected, "detected", "", "with inferred: on an offering, the detection whose installation key verifies the ref; with golden-path, the detection whose allowed lists the values are checked against; with environment-offering, the detection whose ProviderConfigs judge the targets; with settings, the detection whose operator Deployment tells whether a GitOps tool applies the release: k8s:<namespace>/<name> or a file")
	f.BoolVar(&a.req.Orphan, "orphan", false, "with settings, confirm that lowering profile leaves what Pacto still manages, or could not list, to its GitOps tool unmanaged instead of handing it over first; the plan lists it and only a person publishes it")
	f.StringVar(&a.req.ContributionTrust, "contribution-trust", "", "with inferred: on an offering, a contribution trust config whose grant to a third-party producer verifies the ref")
	f.StringVar(&a.req.BackstageURL, "backstage-url", "", "with inferred: on a golden path, the Backstage catalog the template <namespace>/<name> is read from; the token comes from "+backstageTokenEnv)
	f.StringVar(&a.req.FromDraft, "from-draft", "", "accept this draft, signed by you: a draft-<n> tag with a start, else an acceptance draft <repo>:pacto-accept-draft-<n>")
	f.StringArrayVar(&a.accept, "accept", nil, "with workload:, a dependency whose proposed range you accept as declared; with no start, a proposed field you accept, as <key> or <key>=<range>; repeat it for more")
	f.StringArrayVar(&a.set, "set", nil, "a field of the kind's document set by dotted path, as <path>=<value> (the value read as JSON, else as a string), such as a ladder's environments.<env>.offerings; repeat it for more")
	f.StringVar(&a.implements, "implements", "", "with offering/<name>, the interface the offering implements, pinned by digest: a new offering's core is copied from it; the binding is set with --set adapter=<ref>, --set adapters.<env>.ref=<ref> and the other binding paths. With adapter/<name> --start inferred:<ref>, the interface the platform's XRD is drafted as an adapter of")
	f.StringArrayVar(&a.reset, "reset", nil, "a key dropped back to its default, on a kind that reads what runs (settings); repeat it for more")
	f.BoolVar(&a.proposed, "proposed", false, "with no start, accept every dependency range the service's newest published version proposes")
	f.StringVar(&a.acc.Break, "break", "", "with no start, accept the break this provider version announces, as <provider>@<version>")
	f.StringVar(&a.vuln.ID, "accept-vulnerability", "", "with no start, accept this vulnerability (CVE-2026-0001) in the newest published version, as its owner, until --until and for --reason")
	f.StringVar(&a.vuln.Until, "until", "", "with --accept-vulnerability, the last day the exception covers, YYYY-MM-DD, at most 30 days ahead")
	f.StringVar(&a.vuln.Reason, "reason", "", "with --accept-vulnerability, why the vulnerability is accepted (1 to 500 characters)")
	f.StringVar(&a.acc.From, "from", "", "with --break, the provider's checkout or oci:// ref to read an unpublished break from")
	f.IntVar(&a.req.MaxItems, "max-items", 0, "with workload:, the most items read per kind of object; a kind cut short reads as partial (default 10000)")
	f.DurationVar(&a.req.CallWindow, "call-window", 0, "with workload:, how far back a call counts as a dependency (at least 1m, default 24h)")
	f.BoolVar(&a.req.PR, "pr", false, "with workload:, open a pull request with your own Git token after the bundle is written")
	f.StringVar(&a.req.Repository, "repository", "", "with workload:, the service's source repository URL, used over every source Pacto reads; confirms an image label for --pr")
	f.StringVar(&a.req.Folder, "folder", "", "with workload:, the folder of the repository the contract lives in (default: the folder a source names, else the root)")
	f.StringVar(&a.req.RepoMap, "repo-map", "", "with --pr, a YAML file mapping service names to {repository, folder}")
	f.StringVar(&a.req.GitHost, "git-host", "", "with --pr, the Git host API that serves the repository, when its URL does not say: github, gitlab, bitbucket (Cloud) or gitea (Forgejo too)")
	signerFlags(f, &a.req)
	trustFileFlag(f, &a.trustFile)
	f.StringVar(&a.runTrust.Publisher, "trust-publisher", "", "with import: or catalog:, a keyless publisher you trust for this run, beside blocks.publishers (with catalog:, default the Pacto release workflow)")
	f.StringVar(&a.runTrust.Issuer, "trust-issuer", "", "the OIDC issuer of --trust-publisher (with catalog:, default GitHub Actions)")
	f.StringVar(&a.runTrust.Key, "trust-key", "", "with import: or catalog:, a PEM public key or trust config you trust for this run, in place of --trust-publisher; with golden-path:, the template key or trust config the golden path is verified with (default $"+app.TrustEnv+")")
	f.BoolVar(&a.req.RequirePostQuantum, "require-post-quantum", false, "with import:, catalog: or inferred: on an offering, accept only ML-DSA signatures by the publisher, catalog or producer, as blocks.requirePostQuantum does: a classical key or a keyless identity is refused (PostQuantumSignatureRequired)")
	f.StringArrayVar(&a.acceptUnsigned, "accept-unsigned", nil, "with catalog:, the digest of an unsigned producer package you accept; publishing records your acceptance, so later runs need it no more; repeat it for more")
	f.StringVar(&a.overlay, "overlay", "", "with import:, a JSON Schema file that narrows the imported block's parameters; it may only refuse more")
	f.StringArrayVar(&a.interfaces, "interface", nil, "with scratch (no folder) or external:, an interface the service exposes, as <name>:<port>/<protocol> (http or grpc); repeat it for more")
}

// inlineInterfaces sets the interfaces --interface names on start, a
// scratch or external start; any other start refuses them.
func (a *blockArgs) inlineInterfaces(start *block.Start) error {
	if len(a.interfaces) == 0 {
		return nil
	}
	var list *[]block.InlineInterface
	switch start.Name() {
	case "scratch":
		list = &start.Scratch.Interfaces
	case "external":
		list = &start.External.Interfaces
	default:
		return refusal.New(refusal.ArgumentInvalid, "--interface", "--interface names an interface of a new service: it goes with --start scratch or --start external:<identity>")
	}
	for _, f := range a.interfaces {
		name, rest, _ := strings.Cut(f, ":")
		port, protocol, _ := strings.Cut(rest, "/")
		n, err := strconv.Atoi(port)
		if err != nil {
			return refusal.New(refusal.ArgumentInvalid, "--interface", "--interface "+f+" is no <name>:<port>/<protocol>, such as api:8080/http")
		}
		*list = append(*list, block.InlineInterface{Name: name, Port: n, Protocol: protocol})
	}
	return nil
}

// parseBlockStart reads --start: <start>[:<ref>]. A wrap start reads the
// running workload, as read, from a YAML or JSON file; a revision start
// pins a digest of repo, the subject's repository.
func parseBlockStart(s, offering, repo string) (*block.Start, error) {
	name, ref, _ := strings.Cut(s, ":")
	r := block.ParseRef(ref)
	switch name {
	case "scratch":
		return &block.Start{Scratch: &block.Scratch{Dir: ref}}, nil
	case "workload":
		ref = strings.TrimPrefix(ref, "k8s:")
		return &block.Start{Workload: &ref}, nil
	case "inferred":
		return &block.Start{Inferred: &r}, nil
	case "golden-path":
		return &block.Start{GoldenPath: &r}, nil
	case "catalog":
		return &block.Start{Catalog: &r}, nil
	case "import":
		return &block.Start{Import: &r}, nil
	case "external":
		return &block.Start{External: &block.ExternalRef{Identity: ref, Offering: offering}}, nil
	case "upgrade-origin":
		return &block.Start{UpgradeOrigin: &r}, nil
	case "revision":
		return &block.Start{Revision: &block.Ref{Repo: repo, Digest: ref}}, nil
	case "wrap":
		var w block.WrapSource
		if err := readValues(ref, &w); err != nil {
			return nil, refusal.New(refusal.ArgumentInvalid, "--start", "reading the wrap source "+ref+": "+err.Error())
		}
		return &block.Start{Wrap: &w}, nil
	case "adopt-live":
		return &block.Start{AdoptLive: true}, nil
	case "":
		return nil, nil
	}
	return nil, refusal.New(refusal.ArgumentInvalid, "--start", "no start "+name+": use scratch, workload:, inferred:, wrap:, golden-path:, external:, catalog:, import:, upgrade-origin:, revision: or adopt-live")
}

// readValues decodes a YAML or JSON file into out, through JSON so numbers
// read as an MCP caller's do.
func readValues(path string, out any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return err
	}
	j, _ := json.Marshal(doc) // ponytail: a decoded YAML document always marshals
	return json.Unmarshal(j, out)
}

// change is the kernel change the subject <kind>[/<name>] and the flags
// name.
func (a *blockArgs) change(subject string) (block.Change, error) {
	kind, name, _ := strings.Cut(subject, "/")
	c := block.Change{Kind: block.Kind(kind), Name: name, Registry: a.req.Registry, Version: a.req.Version, Owner: a.req.Owner, Action: block.Action(a.action)}
	switch {
	case !slices.Contains([]block.Action{"", block.ActionEdit, block.ActionDelete, block.ActionRetire}, c.Action):
		return c, refusal.New(refusal.ArgumentInvalid, "--action", "no action "+a.action+": use edit, delete or retire")
	case a.upgrade && a.start != "":
		return c, refusal.New(refusal.ArgumentInvalid, "--upgrade-origin", "--upgrade-origin is --start upgrade-origin: with no ref: pass one of them")
	case a.upgrade:
		a.start = "upgrade-origin:"
	}
	start, err := parseBlockStart(a.start, a.req.Offering, path.Join(c.Registry, name))
	if err != nil {
		return c, err
	}
	c.Start = start
	if err := cmp.Or(a.goldenPathOptions(start), a.inlineInterfaces(start)); err != nil {
		return c, err
	}
	if c.Kind == block.KindAdoption {
		c.Edit = a.adopt.edit(a.req.Namespace)
		return c, nil
	}
	edit, err := a.edit()
	if !valuesFillHere(edit, start, c.Kind) {
		return c, refusal.New(refusal.ArgumentInvalid, "--values", "values fill a block: name it with --block, or start from a golden path or plan a producer; the other starts read theirs from the cluster or the ref")
	}
	c.Edit = edit
	err = cmp.Or(err, a.paths(&c))
	if start == nil && a.accepting() {
		a.accepts(&c) // no start: the change accepts on the service the name names
	}
	return c, err
}

// valuesFillHere says the values of e fill something here: no values (an
// import's overlay alone sets none), a block --block names, a golden-path
// start, a producer, an environment, a source or a kind whose values are
// its whole document (block.WholeDocumentKinds).
func valuesFillHere(e *block.Edit, start *block.Start, k block.Kind) bool {
	return e == nil || e.Values == nil && e.Environments == nil || e.Block != nil || start.Name() == "golden-path" ||
		k == block.KindProducer || k == block.KindEnvironmentOffering || k == block.KindSource || slices.Contains(block.WholeDocumentKinds, k)
}

// goldenPathOptions sets the skeleton (--language) and the template
// variables (--variables) a golden-path start creates with; either one on
// another start is ArgumentInvalid.
func (a *blockArgs) goldenPathOptions(start *block.Start) error {
	if a.language != "" {
		if start.Name() != "golden-path" {
			return refusal.New(refusal.ArgumentInvalid, "--language", "--language picks a golden path's skeleton: it goes with --start golden-path:<ref>")
		}
		start.Skeleton = a.language
	}
	if a.variables == "" {
		return nil
	}
	if start.Name() != "golden-path" {
		return refusal.New(refusal.ArgumentInvalid, "--variables", "--variables sets a golden path's template variables: it goes with --start golden-path:<ref>")
	}
	if err := readValues(a.variables, &start.Variables); err != nil {
		return refusal.New(refusal.ArgumentInvalid, "--variables", "reading "+a.variables+": "+err.Error())
	}
	return nil
}

// accepting says the flags name something an accept edit accepts.
func (a *blockArgs) accepting() bool {
	return a.proposed || len(a.accept) > 0 || a.acc.Break != "" || a.req.FromDraft != "" || a.vuln != (block.AcceptVulnerability{})
}

// accepts makes c an accept edit of the ranges --proposed and --accept
// name, or of the vulnerability --accept-vulnerability names.
func (a *blockArgs) accepts(c *block.Change) {
	if c.Edit == nil {
		c.Edit = &block.Edit{}
	}
	if a.vuln != (block.AcceptVulnerability{}) {
		v := a.vuln
		c.Edit.Vulnerability = &v
		if !a.proposed && len(a.accept) == 0 {
			return // the vulnerability alone: no ranges, as pacto_block_plan sends it
		}
	}
	c.Edit.Accept = []block.AcceptRange{}
	if a.proposed {
		c.Edit.Accept = append(c.Edit.Accept, block.AcceptRange{})
	}
	for _, f := range a.accept {
		field, rng, _ := strings.Cut(f, "=")
		c.Edit.Accept = append(c.Edit.Accept, block.AcceptRange{Field: field, Range: rng})
	}
}

// accepting says c is an accept edit.
func accepting(c block.Change) bool {
	return c.Edit != nil && (c.Edit.Accept != nil || c.Edit.Vulnerability != nil)
}

// edit is the values the flags set, nil when they set none.
func (a *blockArgs) edit() (*block.Edit, error) {
	var e block.Edit
	switch {
	case a.values != "" && a.valuesJSON != "":
		return nil, refusal.New(refusal.ArgumentInvalid, "--values", "--values and --values-json both set the values: pass one of them")
	case a.values != "":
		if err := readValues(a.values, &e.Values); err != nil {
			return nil, refusal.New(refusal.ArgumentInvalid, "--values", "reading "+a.values+": "+err.Error())
		}
	case a.valuesJSON != "":
		if err := json.Unmarshal([]byte(a.valuesJSON), &e.Values); err != nil {
			return nil, refusal.New(refusal.ArgumentInvalid, "--values-json", "the values are one JSON object: "+err.Error())
		}
	}
	for _, ev := range a.envValues {
		env, file, ok := strings.Cut(ev, "=")
		var vals map[string]any
		if !ok || env == "" {
			return nil, refusal.New(refusal.ArgumentInvalid, "--environment-values", ev+" is no <environment>=<file>")
		}
		if err := readValues(file, &vals); err != nil {
			return nil, refusal.New(refusal.ArgumentInvalid, "--environment-values", "reading "+file+": "+err.Error())
		}
		if e.Environments == nil {
			e.Environments = map[string]map[string]any{}
		}
		e.Environments[env] = vals
	}
	return a.filling(e)
}

// paths adds to c's edit the document paths --set sets and the keys
// --reset resets.
func (a *blockArgs) paths(c *block.Change) error {
	if a.implements != "" {
		a.set = append(a.set, "implements="+a.implements) // pacto_block_plan sends it as edit.implements
	}
	if len(a.set) == 0 && len(a.reset) == 0 {
		return nil
	}
	if c.Edit == nil {
		c.Edit = &block.Edit{}
	}
	c.Edit.Reset = a.reset
	for _, kv := range a.set {
		key, raw, ok := strings.Cut(kv, "=")
		if !ok || key == "" {
			return refusal.New(refusal.ArgumentInvalid, "--set", kv+" is no <path>=<value>")
		}
		var v any = raw
		_ = json.Unmarshal([]byte(raw), &v) // ponytail: a value that is no JSON is the string as typed
		if c.Edit.Set == nil {
			c.Edit.Set = map[string]any{}
		}
		c.Edit.Set[key] = v
	}
	return nil
}

// filling is e filling the block --block names, with the overlay --overlay
// names, nil when e sets nothing.
func (a *blockArgs) filling(e block.Edit) (*block.Edit, error) {
	if a.block != "" {
		r := block.ParseRef(a.block)
		e.Block = &r
	}
	if a.overlay != "" {
		var doc map[string]any
		if err := readValues(a.overlay, &doc); err != nil {
			return nil, refusal.New(refusal.ArgumentInvalid, "--overlay", "reading "+a.overlay+": "+err.Error())
		}
		e.Overlay, _ = json.Marshal(doc) // decoded from JSON, so it marshals
	}
	if e.Values == nil && e.Environments == nil && e.Block == nil && e.Overlay == nil {
		return nil, nil
	}
	return &e, nil
}

// signingReq is the declare request the flags name, whose login prompts on
// stderr.
func (a *blockArgs) signingReq(cmd *cobra.Command, d deps) app.DeclareRequest {
	req := a.req
	req.Signing.Prompt = func(s string) { _, _ = fmt.Fprintln(cmd.ErrOrStderr(), s) }
	req.Signing.FreshLogin = d.freshLogin
	return req
}

// caller is the BlockCaller the change runs with: the flags' declare
// request, signing with a person's login prompted on stderr.
func (a *blockArgs) caller(cmd *cobra.Command, svc *app.Service, d deps, c block.Change) (app.BlockCaller, error) {
	req := a.signingReq(cmd, d)
	if c.Start.Name() == "workload" {
		req.Accept = a.accept
	}
	bc, err := blockCallerFor(cmd.Context(), svc, req, c, a.runTrust, cmd.ErrOrStderr())
	if err == nil && c.Kind == block.KindAdoption {
		bc.Delivery, _, err = deliveryClient(cmd, d)
	}
	if err != nil {
		return bc, err
	}
	bc.AcceptUnsigned = a.acceptUnsigned
	if a.trustFile != "" { // else blockCallerFor read the installation --detected names
		if bc.Facts, err = trustFacts(a.trustFile); err != nil {
			return app.BlockCaller{}, err
		}
	}
	if !accepting(c) {
		return bc, nil
	}
	acc := a.acc
	acc.Draft, acc.Signing = a.req.FromDraft, req.Signing
	acc.Trust, acc.Getenv = publisherTrust(cmd, d, ""), os.Getenv
	if info, statErr := os.Stat(c.Name); statErr == nil && info.IsDir() {
		acc.Dir = c.Name // the service's checkout, whose publish.bundle names it
	}
	bc.Accept = acc
	return bc, nil
}

// trustFileFlag registers --trust-file on f, into *path.
func trustFileFlag(f *pflag.FlagSet, path *string) {
	f.StringVar(path, "trust-file", "", "a YAML file of the publishers and catalogs this installation trusts ({publishers, catalogs}, the chart's blocks values) and its data source hosts (sources.allowedHosts, the chart's sources values), for use without a cluster")
}

// trustFacts are the facts --trust-file gives: the list, read whole, or
// none when no file is named.
func trustFacts(path string) (block.Facts, error) {
	if path == "" {
		return block.Facts{}, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return block.Facts{}, refusal.New(refusal.ArgumentInvalid, "--trust-file", err.Error())
	}
	t, err := block.ParseTrust(raw)
	if err != nil {
		return block.Facts{}, refusal.New(refusal.ArgumentInvalid, "--trust-file", err.Error())
	}
	return block.Facts{Read: true, Trust: &t}, nil
}

// facts are the installation facts the change is judged with: the trust
// list --trust-file names, else the advertisement of the installation
// --detected names (unread when it is not read whole), else none.
func (a *blockArgs) facts(ctx context.Context, svc *app.Service) (block.Facts, error) {
	if a.trustFile != "" || a.req.Detected == "" {
		return trustFacts(a.trustFile)
	}
	return app.InstallationFacts(svc.InstallationConfig(a.req.Detected)(ctx)), nil
}

// blockCallerFor is the BlockCaller change c runs with: req with the
// cluster client and, for a template accepted as a golden path, the
// template read from its catalog; a golden-path start creates with the
// keys run.Key names (else req.DeliveryTrust's, the trust config the
// surface was started with) and the allowed lists of req.Detected, a detection
// not read whole said on warn, and the facts of the installation --detected
// names. pacto block, pacto_block_plan and the local dashboard share it.
func blockCallerFor(ctx context.Context, svc *app.Service, req app.DeclareRequest, c block.Change, run app.RunTrust, warn io.Writer) (app.BlockCaller, error) {
	dyn, err := clusterDynamic(req.Registry, clusterNeed(c, req))
	if err != nil {
		return app.BlockCaller{}, err
	}
	return blockCallerOn(ctx, svc, req, c, run, warn, dyn)
}

// blockCallerOn is blockCallerFor reading the cluster through dyn (nil
// reads none): the ambient one on this machine, or an HTTP caller's own.
func blockCallerOn(ctx context.Context, svc *app.Service, req app.DeclareRequest, c block.Change, run app.RunTrust, warn io.Writer, dyn dynamic.Interface) (app.BlockCaller, error) {
	var err error
	req.Dynamic = dyn
	joins := producerJoins(c, dyn, req.Registry)
	if n := c.Start.Name(); n == "golden-path" || n == "upgrade-origin" {
		if req.Create, err = goldenPathCreate(ctx, warn, svc, cmp.Or(run.Key, req.DeliveryTrust), req.Detected); err != nil {
			return app.BlockCaller{}, err
		}
	}
	if c.Kind == block.KindGoldenPath && c.Start.Name() == "inferred" && req.Registry != "" {
		subject := "template:" + c.Start.Inferred.Repo
		if req.Template, err = svc.InferredTemplate(ctx, req.BackstageURL, os.Getenv(backstageTokenEnv), subject); err != nil {
			return app.BlockCaller{}, err
		}
	}
	bc := app.BlockCaller{Declare: req, RunTrust: run, Seen: &app.BlockSeen{}, Joins: joins, EditContract: revisionEditor(svc)}
	if req.Detected != "" {
		// The trust list the import and catalog starts judge publishers by,
		// read the same on every surface.
		bc.Facts = app.InstallationFacts(svc.InstallationConfig(req.Detected)(ctx))
	}
	if c.Kind == block.KindEnvironmentOffering && dyn != nil {
		// ponytail: the default delivery namespace; take --delivery-namespace when a hub moves it.
		// Its trust judges the revisions the plan reads as the promoter does: under
		// the installation's publisher config, verified with --trusted-root.
		bc.Delivery = &app.Delivery{Dynamic: dyn, PolicyNamespace: delivery.PolicyNamespace, Policy: delivery.DefaultClassPolicy(),
			Detected: req.Detected, TrustedRoot: req.Signing.TrustedRoot, Now: time.Now}
	}
	if c.Kind == block.KindSettings {
		return bc, settingsCaller(ctx, svc, req, &bc)
	}
	if c.Kind == block.KindStage {
		bc.Objects = dyn // whether a Stage of this name was written by hand
	}
	return bc, installedPlatform(ctx, svc, c, &bc)
}

// revisionEditor is pacto_edit's engine over svc, which a service change
// that edits a published revision plans with: checked as pacto_check checks,
// its impact analysed over the caller's fleet view when the caller has one.
func revisionEditor(svc *app.Service) app.ContractEditor {
	return pactomcp.RevisionEditor(svc.ValidationReport, func(ctx context.Context, snap *fleet.FleetSnapshot, req pactomcp.ImpactRequest) (*impact.Result, error) {
		opts := app.ImpactOptions{OldPath: req.OldRef, NewPath: req.NewRef, Domain: req.Domain, NewDirName: req.NewDirName}
		return svc.ImpactWithSnapshot(ctx, opts, snap)
	})
}

// clusterNeed is why change c reads the ambient cluster, "" when it reads
// none.
func clusterNeed(c block.Change, req app.DeclareRequest) string {
	switch {
	case c.Start.Name() == "workload" && req.Dir == "":
		return "planning a workload"
	case c.Start.Name() == "inferred" && strings.HasPrefix(req.Detected, "k8s:"):
		return "reading the detection " + req.Detected
	case c.Kind == block.KindProducer:
		return "resolving the producer's members"
	case c.Kind == block.KindSettings && strings.HasPrefix(req.Detected, "k8s:"):
		return "reading who applies the release of " + req.Detected
	case c.Kind == block.KindClusterMember:
		return "reading the hub's members"
	}
	return ""
}

// producerJoins is how a producer or cluster-member change c reads the
// hub's members through dyn, nil for any other change or with no cluster.
func producerJoins(c block.Change, dyn dynamic.Interface, registry string) *app.JoinOptions {
	if c.Kind != block.KindProducer && c.Kind != block.KindClusterMember || dyn == nil {
		return nil
	}
	return &app.JoinOptions{Resolve: func(ctx context.Context) (app.JoinOptions, error) {
		return joinsOn(ctx, dyn, registry, "", delivery.PolicyNamespace)
	}}
}

// settingsCaller fills bc for a settings plan: a lowering of the write
// scale hands what Pacto manages over first (the kernel's inventory says
// what that is, or that it cannot tell), and a detected release adds its
// live values for the declared-versus-live drift.
func settingsCaller(ctx context.Context, svc *app.Service, req app.DeclareRequest, bc *app.BlockCaller) error {
	k := svc.BlockKernel()
	bc.Managed = func(ctx context.Context) (block.TouchedPage, error) {
		return k.Touched(ctx, block.ListQuery{Relation: block.RelationManaged})
	}
	if !strings.HasPrefix(req.Detected, "k8s:") || req.Dynamic == nil {
		return nil
	}
	var err error
	if bc.Release, err = app.PactoRelease(ctx, req.Dynamic, req.Detected); err == nil {
		if rel := bc.Release.Labels["app.kubernetes.io/instance"]; rel != "" {
			// ponytail: a release Pacto cannot read (no rights on its
			// Secrets) shows no drift rather than refusing the plan.
			bc.Live, _ = app.ReadLiveValues(ctx, req.Dynamic, bc.Release.Namespace, rel)
		}
	}
	return err
}

// installedPlatform fills bc with what the installation published under
// c's registry that a ladder or gate plan is checked against: the platform
// map and the gate types, and for a service the map its NetworkPolicies
// render by. Nothing is read without a registry.
// ponytail: an offering plan still reads no map (its availability per
// environment stays unjudged); read it here once offering plans run
// against a reachable registry everywhere.
func installedPlatform(ctx context.Context, svc *app.Service, c block.Change, bc *app.BlockCaller) error {
	if c.Kind == block.KindPlacement {
		bc.OpenAPI, bc.Objects = placementOpenAPI(placementCluster(c)), placementObjects(placementCluster(c))
	}
	if c.Kind == block.KindService {
		serviceMap(ctx, svc, c, bc)
		return nil
	}
	namesLadder := c.Kind == block.KindGoldenPath && c.Edit != nil && c.Edit.Values["ladder"] != nil
	if c.Registry == "" || (c.Kind != block.KindLadder && c.Kind != block.KindPolicy && c.Kind != block.KindPlacement && !namesLadder) {
		return nil
	}
	var err error
	if bc.Map, bc.MapBase, err = svc.InstalledMap(ctx, c.Registry); err == nil {
		bc.Gates, err = svc.InstalledGates(ctx, c.Registry)
	}
	if err == nil && bc.Map == nil && c.Kind == block.KindPolicy {
		bc.Map = &block.PlatformMap{} // none published: no ladder step references the gate
	}
	return err
}

// serviceMap fills bc with the platform map published under c's registry
// (the caller's when c names none), the environments a service's
// NetworkPolicies render in: a map that does not read leaves every
// environment allowing all, as with none.
func serviceMap(ctx context.Context, svc *app.Service, c block.Change, bc *app.BlockCaller) {
	if reg := cmp.Or(c.Registry, bc.Declare.Registry); reg != "" && svc != nil { // a dashboard test runs with no service
		bc.Map, bc.MapBase, _ = svc.InstalledMap(ctx, reg)
	}
}

// goldenPathCreate is what a golden-path start creates with: the template
// keys --trust-key (or $PACTO_DELIVERY_TRUST) names, as pacto init --from reads
// them, and the allowed lists of the detection --detected names.
func goldenPathCreate(ctx context.Context, warn io.Writer, svc *app.Service, trustRef, detected string) (*app.CreateFrom, error) {
	trust, err := templateTrust(trustRef)
	if err != nil {
		return nil, refusal.New(refusal.ArgumentInvalid, "--trust-key", err.Error())
	}
	create := &app.CreateFrom{Trust: trust}
	if detected != "" {
		create.AllowedFor = detectedAllowed(ctx, warn, detected, svc.InstallationConfig(detected))
	}
	return create, nil
}

// detectedAllowed is, for every environment, the allowed lists of the one
// installation the detection cfg reads: nil when it is not read whole or
// advertises none, so the gate checks the values at plan. A detection not
// read whole is said on w, with why: the person named it.
func detectedAllowed(ctx context.Context, w io.Writer, ref string, cfg func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState)) func(string) *validation.AllowedLists {
	var lists *validation.AllowedLists
	d, st := cfg(ctx)
	if d != nil && st.Status == fleet.SourceAvailable {
		lists = d.Allowed
	} else {
		why := string(st.Status)
		if st.Error != nil {
			why += ": " + st.Error.Message
		}
		_, _ = fmt.Fprintf(w, "--detected %s was not read whole (%s): its allowed lists are unchecked here and checked at plan\n", ref, cmp.Or(why, "nothing read"))
	}
	return func(string) *validation.AllowedLists { return lists }
}

func newBlockPlanCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var a blockArgs
	var explain string
	cmd := &cobra.Command{
		Use:   "plan <kind>[/<name>]",
		Short: "Plan a change to a block: the exact declarations it would publish, writing nothing",
		Long: `Plans one change of a block through the kernel and writes nothing: the
declarations it would publish, the codes that need a person and the intent
digest pacto block publish binds to. The kind is service, offering,
golden-path, producer, environment-offering or adoption; the name is the
block's.

A service plan also names the parts of each head (the configurations a head
needs, folded under it) and each required need a configuration leaves empty,
with the call that fills it: the configuration to add (name=ref) and the
value to set (configuration.path=name).

A producer takes its spec fields as values (type, package pinned by digest,
dependencies, install, identity, hosted) and resolves each member it installs
on to that member's installation key on the hub the current context reaches.

environment-offering/<name> plans the environment a service's newest
accepted revision declares on an offering that produces a cluster (or a
ladder rung declares): one provision operation with no Stage, its gates and
who approves it. Values that differ from the declaration (--values) are a
what-if with no intent digest; declare them first. publish proposes the
operation on the hub of your kubeconfig.

adoption/<name> plans one adoption step of an Argo CD Application, a Flux
Kustomization or a Flux HelmRelease (--kind, -n): the step --step names (gate,
oci or revert; default the next one) and the plan it produces: the source
switch, the objects diff, who approves and how to revert. A person publishes
the step, signed, to <registry>/pacto-adoptions and the operator applies its
annotations to the object; Git holds no declaration. -o patch prints the
annotation patch the operator applies and --out writes it to a file.

Starts: workload:<name> declares a workload the cluster runs (name,
namespace/name, namespace/Kind/name or k8s:namespace/Kind/name), drafted from
the cluster with your kubeconfig credentials, or read from --dir, a folder
pacto init --cluster wrote. Its plan names the version (0.1.0 for a first
declaration, else the published baseline raised by the change), every
dependency range and who signs; a proposed range stays unknown unless you
name the dependency with --accept. external:<identity> claims an external
system for --owner, published under the block's name (default: the
identity's last segment). inferred:<ref> accepts an inferred offering (its
contribution ref) or a golden path from a Backstage template
(<namespace>/<name>), wrap:<file> drafts an offering from a running workload
read into a file, golden-path:<ref> creates a service from a golden path,
catalog:<ref> copies a signed catalog of offerings and golden paths into
--registry (never over a repository that holds a tag).

With no start, the change accepts on the service the name names (its bundle
repository oci://host/path, or its checkout): --proposed every range its
newest published version proposes, --accept a field as <key> or
<key>=<range>, --break <provider>@<version> a break the provider announces
(read from --from before it is published), --accept-vulnerability <id> with
--until and --reason an exception the vulnerability gate reads and
--from-draft an acceptance draft an agent wrote.

Setting, changing or removing service.owner takes a person who belongs to the
current owner, declared or attested, or a default approver of the
installation's owner policy, read from the signed target snapshots in
<registry>/pacto-targets and verified with --delivery-trust. Values are
typed: a file or a JSON object, never key=value.

upgrade-origin:<ref> (or --upgrade-origin, the newest revision) moves the
service in --dir to a newer revision of the golden path its service.origin
names: the path's change since the recorded revision is merged over the
service's files and contract, and service.origin moves to the new digest. A
file both changed in the same lines, a sensitive file (CI, code owners, a
Dockerfile or a secret reference) and an offering the new revision drops
that the service still claims are listed as OriginUpgradeConflict and left
as they are. pacto block publish writes the change into the working tree;
Pacto never pushes it.

catalog:<ref> copies a signed catalog of offerings and golden paths into
--registry (never over a repository that holds a tag). import:<ref> copies
a block another installation published into --registry by digest, after
its signer is judged against blocks.publishers and the conformance suite
runs here; --overlay narrows its parameters. import:<catalog>/<entry> names
an entry of a catalog the installation reads (pacto block list --source
catalogs). Each catalog entry is judged the same way. On
environment-offering, import:<ref> takes an offering that produces a
cluster; on policy, import:<registry>/pacto-gates:<gate>-<n> reads a gate
another installation signed, judged the same way, as a template your
own gate is planned from. --trust-publisher and --trust-issuer, or --trust-key, trust a
publisher for this run only.

--explain <path> plans nothing: it explains the field at the path of the
published block a golden-path:, catalog: or import: start pins, as pacto
block get --detail schema --path does.`,
		Example: `  # What declaring the workload invoices would publish
  pacto block plan service --start workload:billing/invoices --registry ghcr.io/acme

  # What claiming stripe for team-platform would publish
  pacto block plan service --start external:stripe --owner team-platform --registry ghcr.io/acme

  # Plan accepting every proposed range of reports
  pacto block plan service/oci://ghcr.io/acme/reports --proposed

  # Plan accepting the break ledger 3.0.0 announces, before it is published
  pacto block plan service/./reports --break ledger@3.0.0 --from ../ledger

  # Plan accepting CVE-2026-0001 in the newest version of reports until a day at most 30 days ahead
  pacto block plan service/oci://ghcr.io/acme/reports --accept-vulnerability CVE-2026-0001 --until YYYY-MM-DD --reason 'not reachable'

  # Plan accepting the inferred offering postgresql
  pacto block plan offering/postgresql --start inferred:ghcr.io/acme/pacto-inferred/xrd/services:g1 --registry ghcr.io/acme/offerings --version 1.0.0 --owner team-platform

  # Plan drafting the platform's XRD behind the inferred offering xpostgres as an adapter of the postgresql interface
  pacto block plan adapter/acme-xpostgres --start inferred:ghcr.io/acme/pacto-inferred/xrd/services:g1 --implements ghcr.io/trianalab/pacto/catalog/interfaces/postgresql@sha256:... --registry ghcr.io/acme/adapters --version 0.1.0 --owner team-platform

  # Plan creating invoices from a golden path, with its offering values
  pacto block plan golden-path/invoices --start golden-path:ghcr.io/acme/paths/http:1.0.0@sha256:... --registry ghcr.io/acme --values values.yaml

  # Plan the preview environment pr-482 payments declares
  pacto block plan environment-offering/pr-482 --registry ghcr.io/acme

  # Plan a change to Pacto's own settings, the whole values document
  pacto block plan settings --values settings.yaml --registry ghcr.io/acme --detected k8s:pacto-system/pacto-operator-detected

  # Preview moving the Application payments to its signed OCI bundle
  pacto block plan adoption/payments -n payments --step oci

  # Write the patch that declares the impact gate, to commit next to the Application
  pacto block plan adoption/payments -n payments --step gate --out payments-gate.yaml

  # The declarations alone
  pacto block plan service --start workload:billing/invoices --registry ghcr.io/acme -o yaml

  # Plan installing provider-aws on the member eu-prod
  pacto block plan producer/provider-aws --registry ghcr.io/acme --values-json '{"package":"ghcr.io/acme/packages/provider-aws:v1.14.0@sha256:...","install":[{"member":"eu-prod"}]}'

  # Plan moving the service in this folder to the newest revision of its golden path
  pacto block plan golden-path --upgrade-origin --dir .

  # Plan copying a signed catalog into your registry
  pacto block plan offering --start catalog:oci://ghcr.io/acme/catalogs/platform:1.0.0 --registry ghcr.io/acme/pacto --trust-key platform.pub -o json > plan.json

  # Plan importing another installation's postgresql offering, narrowed
  pacto block plan offering/postgresql --start import:ghcr.io/platform-a/offerings/postgresql:1.0.0 --registry ghcr.io/acme/offerings --overlay narrow.json

  # Explain the storageGi parameter of the offering a catalog start pins, planning nothing
  pacto block plan offering/postgresql --start catalog:ghcr.io/acme/catalog/postgresql:1.0.0@sha256:... --explain storageGi`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.change(args[0])
			if err == nil {
				err = a.adopt.check(c, a.output)
			}
			if err != nil {
				return err
			}
			if explain != "" {
				return explainBlock(cmd, svc, v, d, &a, c, explain)
			}
			bc, err := a.caller(cmd, svc, d, c)
			if err != nil {
				return err
			}
			p, err := d.blockKernel(svc).PlanChange(app.WithBlockCaller(cmd.Context(), bc), c)
			if dp := bc.Seen.DeclarePlan; err == nil && bc.Declare.PR && dp != nil {
				err = (&exportPR{d: d, req: bc.Declare, gitHost: bc.Declare.GitHost}).resolve(cmd.Context(), dp)
			}
			return a.adopt.write(cmd, p, printBlockPlan(cmd, v, a.output, p, bc.Seen, err))
		},
	}
	a.register(cmd.Flags())
	a.adopt.register(cmd.Flags())
	cmd.Flags().Lookup("output").Usage = "output: text, yaml (the declarations alone), json, or patch (with adoption/<name>: the annotation patch the operator applies)"
	cmd.Flags().StringVar(&explain, "explain", "", "explain the field at this path of the block the start pins, planning nothing")
	return cmd
}

// explainBlock prints the detail of the field at path of the published
// block c's start pins (golden-path:, catalog: or import:), planning
// nothing. An inferred: start names a contribution or a Backstage template,
// never a published block, so it pins nothing to explain. A page with more
// fields names the pacto block get command that reads the next.
func explainBlock(cmd *cobra.Command, svc *app.Service, v *viper.Viper, d deps, a *blockArgs, c block.Change, path string) error {
	_, ref, _ := strings.Cut(a.start, ":")
	switch c.Start.Name() {
	case "golden-path", "catalog", "import":
	default:
		return refusal.New(refusal.ArgumentInvalid, "--explain", "--explain reads the published block a start pins: golden-path:, catalog: or import: <ref>; "+
			"an inferred: start pins none, so explain its fields after accepting it with pacto block get <ref> --detail schema")
	}
	page, err := d.blockSchema(svc, cmd.Context(), ref, path, "", 0)
	if err != nil {
		return err
	}
	return printBlockSchema(cmd, v, a.output, page, "pacto block get "+ref+" --detail schema --path "+path+" --cursor ")
}

// printBlockPlan prints p: its declarations alone (-o yaml), the plan as
// one document (json) or as text, the engine's own plan when it drafted
// one, ending with the publish step.
func printBlockPlan(cmd *cobra.Command, v *viper.Viper, output string, p block.Plan, seen *app.BlockSeen, err error) error {
	w := cmd.OutOrStdout()
	switch {
	case blockJSON(v, output):
		view := app.BlockPlanView(p, seen)
		view.Refusal, _ = refusal.As(err)
		return printJSONExit(cmd, view, err)
	case output == "patch":
		_, _ = io.WriteString(w, adoptionPatch(p))
		return err
	case output == "yaml":
		_, _ = w.Write(p.Declarations)
		if p.IntentDigest != "" {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "intent: %s\n", p.IntentDigest)
		}
		return err
	}
	printEnginePlan(w, p, seen)
	printRender(w, p.Render)
	if err == nil && p.IntentDigest != "" && (seen.DeclarePlan == nil || seen.DeclarePlan.Unchanged == "") {
		_, _ = fmt.Fprintf(w, "nothing was written: run pacto block publish with the same arguments and --intent %s\n", p.IntentDigest)
	}
	return err
}

// printEnginePlan prints the plan as text: the engine's own plan when it
// drafted one (it ends with the intent), else the declarations, the codes
// that need a person and the intent.
func printEnginePlan(w io.Writer, p block.Plan, seen *app.BlockSeen) {
	switch {
	case seen.DeclarePlan != nil && seen.DeclarePlan.Service != "":
		printDeclarePlan(w, seen.DeclarePlan)
		return
	case seen.AcceptPlan != nil:
		printAcceptPlan(w, seen.AcceptPlan)
		return
	case seen.Environment != nil:
		printPlanEnvironment(w, seen.Environment)
		return
	}
	if ap, ok := p.Detail.(*delivery.AdoptionPlan); ok {
		printAdoptionPlan(w, ap)
		return
	}
	if len(p.Declarations) > 0 {
		_, _ = fmt.Fprintf(w, "plan: %s %s\n%s", p.Kind, p.Name, p.Declarations)
	}
	if p.Change.Start.Name() == "upgrade-origin" {
		for _, name := range slices.Sorted(maps.Keys(p.Files)) {
			_, _ = fmt.Fprintf(w, "writes: %s\n", name)
		}
	}
	if g := p.Grade(); g != "" {
		_, _ = fmt.Fprintf(w, "grade: %s\n", g)
	}
	for _, code := range p.NeedsPerson {
		_, _ = fmt.Fprintf(w, "needs a person: %s\n", code)
	}
	for _, n := range p.Notes {
		_, _ = fmt.Fprintf(w, "  %s: %s\n", cmp.Or(n.Path, "(root)"), n.Message)
	}
	for _, a := range p.Impact {
		_, _ = fmt.Fprintf(w, "reaches: %s: %s\n", a.Service, a.Why)
	}
	if r := p.RemoveParts; r != nil {
		_, _ = fmt.Fprintf(w, "proposes: %s: %s (plan again without them to remove them)\n", r.Heading, strings.Join(r.Configurations, ", "))
	}
	printSlots(w, p)
	if p.IntentDigest != "" {
		_, _ = fmt.Fprintf(w, "intent: %s\n", p.IntentDigest)
	}
}

// printSlots prints a service plan's parts by head and each empty slot
// with the call that fills it.
func printSlots(w io.Writer, p block.Plan) {
	for _, head := range slices.Sorted(maps.Keys(p.Parts)) {
		_, _ = fmt.Fprintf(w, "parts of %s: %s\n", head, strings.Join(p.Parts[head], ", "))
	}
	for _, s := range p.Slots {
		_, _ = fmt.Fprintf(w, "empty slot: %s.%s needs a %s", s.Configuration, s.Path, s.Needs)
		if n := s.Next; n != nil && n.AddConfigurationRefs != "" {
			_, _ = fmt.Fprintf(w, "; add %s", n.AddConfigurationRefs)
		}
		if n := s.Next; n != nil {
			_, _ = fmt.Fprintf(w, "; set %s", n.Set)
		}
		_, _ = fmt.Fprintln(w)
	}
}

// printRender prints the objects the draft writes at its defaults, one
// line each.
func printRender(w io.Writer, objs []block.Object) {
	for _, o := range objs {
		meta, _ := o["metadata"].(map[string]any)
		name, _ := meta["name"].(string)
		if ns, _ := meta["namespace"].(string); ns != "" {
			name = ns + "/" + name
		}
		_, _ = fmt.Fprintf(w, "renders: %v %s\n", o["kind"], name)
	}
}

func newBlockPublishCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var a blockArgs
	var pending string
	var planFiles []string
	var resumeFrom int
	var approval block.Approval
	cmd := &cobra.Command{
		Use:   "publish [<kind>[/<name>]]",
		Short: "Publish the plan a person reviewed, bound to its intent digest",
		Long: `Publishes the plan pacto block plan printed: --plan reads its JSON (-o json),
or the same arguments with --intent name it. The engine plans again and
refuses a plan that moved since it was reviewed. Without --intent or --plan
it prints the plan, then publishes it. Only a person's interactive Sigstore
login (a browser, or a device code with --device) signs a published version
or an acceptance record; a key, an ambient OIDC token or --draft writes a
draft a person accepts with --from-draft. No Git access is needed; --pr
opens a pull request with your own Git token after the bundle is written.

With no start, the change accepts on the service the name names (its bundle
repository oci://host/path, or its checkout): --proposed accepts every range
the newest published version proposes, --accept one field, --break a break a
provider announces, --accept-vulnerability an exception for one vulnerability
until --until and --from-draft an acceptance draft an agent wrote.

--pending publishes a pending draft an agent planned over HTTP (pacto block
drafts lists them), signed by you; once written, the draft leaves the
pending list.`,
		Example: `  # Publish the plan you reviewed
  pacto block publish offering/postgresql --start inferred:ghcr.io/acme/pacto-inferred/xrd/services:g1 --registry ghcr.io/acme/offerings --version 1.0.0 --owner team-platform --intent sha256:...

  # Declare a running workload, accepting the proposed range of ledger, signed by you
  pacto block publish service --start workload:billing/invoices --registry ghcr.io/acme --accept ledger

  # Publish the settings plan an agent prepared, signed by you
  pacto block publish settings --values settings.yaml --registry ghcr.io/acme --intent sha256:...

  # Accept a draft an agent wrote for a workload
  pacto block publish service --start workload:invoices --registry ghcr.io/acme --from-draft draft-3

  # Claim the external system stripe for team-platform
  pacto block publish service --start external:stripe --owner team-platform --registry ghcr.io/acme

  # Accept every proposed range of reports, as the plan you reviewed
  pacto block publish service/oci://ghcr.io/acme/reports --proposed --intent sha256:...

  # Publish the adoption step a person reviewed, for the operator to apply
  pacto block publish adoption/payments -n payments --step gate --registry ghcr.io/acme --intent sha256:...

  # Publish a plan saved with -o json
  pacto block publish --plan plan.json --registry ghcr.io/acme/offerings

  # Publish a pending draft an agent planned, signed by you
  pacto block publish --pending 1765447200-0123456789abcdef --registry ghcr.io/acme`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if pending != "" {
				return a.publishPending(cmd, svc, v, d, pending, approval)
			}
			if len(planFiles) > 1 || resumeFrom != 0 {
				return a.publishSet(cmd, svc, v, d, planFiles, resumeFrom, approval)
			}
			p, err := a.publishPlan(strings.Join(planFiles, ""), args) // ponytail: one --plan or none here
			if err != nil {
				return err
			}
			if approval.Agent && a.req.FromDraft != "" {
				return errDraftAndFromDraft
			}
			return a.publish(cmd, svc, v, d, p, approval)
		},
	}
	a.register(cmd.Flags())
	f := cmd.Flags()
	f.StringArrayVar(&planFiles, "plan", nil, "the plan pacto block plan -o json printed; repeat it to publish several in dependency order under one --change-set")
	f.IntVar(&resumeFrom, "resume-from", 0, "with several --plan, the step to resume from: the failed step of the previous run")
	f.StringVar(&approval.ChangeSet, "change-set", "", "the change set the publish belongs to, named in its audit record; with several --plan, a fresh one when unset")
	f.StringVar(&pending, "pending", "", "the id of a pending draft an agent planned (pacto block drafts), stored under --registry")
	f.StringVar(&a.req.IntentDigest, "intent", "", "the intent digest of the plan you reviewed: a different plan is refused")
	f.StringVar(&a.adopt.kind, "kind", "", "with adoption/<name>: the kind of the object, as the plan named it")
	f.StringVar(&a.adopt.step, "step", "", "with adoption/<name>: the step, as the plan named it")
	f.BoolVar(&approval.Agent, "draft", false, "write a draft a person accepts later, without a person's login: signed only by --sign-key or an ambient OIDC token when one is set")
	f.StringVar(&approval.OnBehalfOf, "on-behalf-of", "", "with --draft, the person the draft is written for")
	return cmd
}

// publish publishes p, the plan a person reviewed: with no intent named it
// plans the change, prints the plan, then publishes it. An unchanged
// declaration publishes nothing, and --pr opens the pull request after the
// write.
func (a *blockArgs) publish(cmd *cobra.Command, svc *app.Service, v *viper.Viper, d deps, p block.Plan, approval block.Approval) error {
	bc, err := a.caller(cmd, svc, d, p.Change)
	if err != nil {
		return err
	}
	bc.Declare.Draft = bc.Declare.Draft || approval.Agent
	pr := &exportPR{d: d, req: bc.Declare, gitHost: bc.Declare.GitHost}
	if bc.Declare.PR {
		bc.Declare.OnPlan = func(dp *app.DeclarePlan) error { return pr.resolve(cmd.Context(), dp) }
	}
	ctx, k := app.WithBlockCaller(cmd.Context(), bc), d.blockKernel(svc)
	if p.IntentDigest == "" {
		if p, err = k.PlanChange(ctx, p.Change); err != nil {
			return printBlockPlan(cmd, v, a.output, p, bc.Seen, err)
		}
		if dp := bc.Seen.DeclarePlan; !blockJSON(v, a.output) && (dp == nil || dp.Unchanged == "") {
			printEnginePlan(cmd.OutOrStdout(), p, bc.Seen)
		}
	}
	var r block.Ref
	if dp := bc.Seen.DeclarePlan; dp == nil || dp.Unchanged == "" {
		r, err = k.Publish(ctx, p, approval)
		auditChangeSet(ctx, p, r, approval, err)
	}
	if err == nil {
		err = a.afterPublish(cmd.Context(), pr, bc, r)
	}
	return printBlockPublished(cmd, v, a.output, r, bc.Seen, err)
}

// auditChangeSet writes the audit record of a publish that names a change
// set, once it wrote r: a person who groups a terminal publish with others
// asks for the record the dashboard and MCP write of every publish.
func auditChangeSet(ctx context.Context, p block.Plan, r block.Ref, approval block.Approval, err error) {
	if err == nil && approval.ChangeSet != "" {
		auditBlock(ctx, "cli", approval.OnBehalfOf, p.Change, r, approval.ChangeSet)
	}
}

// publishSet publishes the reviewed plans files hold one by one, in
// dependency order (block.PublishSet) from step from, under one change
// set: every file is read first, and one with no intent digest publishes
// nothing. A failed step fails the command, naming the step to resume from.
func (a *blockArgs) publishSet(cmd *cobra.Command, svc *app.Service, v *viper.Viper, d deps, files []string, from int, approval block.Approval) error {
	approval.ChangeSet = cmp.Or(approval.ChangeSet, block.NewChangeSet())
	plans := make([]block.Plan, len(files))
	for i, f := range files {
		p, err := a.publishPlan(f, nil)
		if err == nil && p.IntentDigest == "" {
			err = refusal.New(refusal.ArgumentInvalid, "--plan", f+" holds no intent digest: save the plan pacto block plan -o json printed")
		}
		if err != nil {
			return err
		}
		plans[i] = p
	}
	k := d.blockKernel(svc)
	steps, err := block.PublishSet(plans, from, func(_ int, p block.Plan) (block.Ref, error) {
		bc, err := a.caller(cmd, svc, d, p.Change)
		if err != nil {
			return block.Ref{}, err
		}
		bc.Declare.Draft = bc.Declare.Draft || approval.Agent
		ctx := app.WithBlockCaller(cmd.Context(), bc)
		r, err := k.Publish(ctx, p, approval)
		auditChangeSet(ctx, p, r, approval, err)
		return r, err
	})
	if err != nil {
		return err
	}
	return printPublishSet(cmd, v, a.output, approval.ChangeSet, steps)
}

// printPublishSet prints each step of an ordered publish, and fails when
// one failed, naming the step a retry resumes from.
func printPublishSet(cmd *cobra.Command, v *viper.Viper, output, changeSet string, steps []block.PublishStep) error {
	var err error
	if i := slices.IndexFunc(steps, func(s block.PublishStep) bool { return s.Status == block.StepFailed }); i >= 0 {
		err = fmt.Errorf("%s/%s failed: %s: retry with --change-set %s --resume-from %d", steps[i].Kind, steps[i].Name, steps[i].Error, changeSet, i)
	}
	if blockJSON(v, output) {
		return printJSONExit(cmd, struct {
			ChangeSet string              `json:"changeSet"`
			Steps     []block.PublishStep `json:"steps"`
		}{changeSet, steps}, err)
	}
	w := cmd.OutOrStdout()
	_, _ = fmt.Fprintf(w, "change set %s\n", changeSet)
	for i, s := range steps {
		_, _ = fmt.Fprintf(w, "%d %s %s/%s %s\n", i, s.Status, s.Kind, s.Name, cmp.Or(s.Ref, s.Error))
	}
	return err
}

// afterPublish runs once publish wrote r: --pr opens the pull request and
// --pending closes the draft.
func (a *blockArgs) afterPublish(ctx context.Context, pr *exportPR, bc app.BlockCaller, r block.Ref) error {
	if res := bc.Seen.Declared; bc.Declare.PR && res != nil {
		if err := pr.export(ctx, res); err != nil {
			return err
		}
	}
	if a.published != nil {
		return a.published(r)
	}
	return nil
}

// publishPending publishes the pending draft id stored under --registry,
// with the arguments' signer, then closes it as published by whoever
// signed what was written: the record names the signed reference, never a
// local user name.
func (a *blockArgs) publishPending(cmd *cobra.Command, svc *app.Service, v *viper.Viper, d deps, id string, approval block.Approval) error {
	if approval.Agent {
		return errPendingAndDraft
	}
	p, s, err := pendingPlan(cmd.Context(), a.req.Registry, id)
	if err != nil {
		return err
	}
	a.published = func(r block.Ref) error {
		return s.Close(cmd.Context(), id, blockdraft.StatePublished, "the signer of "+refText(r), refText(r))
	}
	return a.publish(cmd, svc, v, d, p, approval)
}

// publishPlan is the plan to publish: read from --plan, or the change the
// arguments name bound to --intent.
func (a *blockArgs) publishPlan(planFile string, args []string) (block.Plan, error) {
	if planFile == "" {
		if len(args) == 0 {
			return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "<kind>", "name the block's <kind>[/<name>] with its start, or pass --plan")
		}
		c, err := a.change(args[0])
		return block.Plan{Kind: c.Kind, Name: c.Name, Change: c, IntentDigest: a.req.IntentDigest}, err
	}
	var v app.BlockPlanDoc
	if err := readValues(planFile, &v); err != nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "--plan", "reading "+planFile+": "+err.Error())
	}
	return block.Plan{Kind: v.Kind, Name: v.Name, Change: v.Change, IntentDigest: v.IntentDigest}, nil
}

// printBlockPublished prints what was written: the engine's own result
// (the published version, the acceptance record, or the draft and the
// command a person accepts it with), else the reference.
func printBlockPublished(cmd *cobra.Command, v *viper.Viper, output string, r block.Ref, seen *app.BlockSeen, err error) error {
	res, acc := seen.Declared, seen.Accepted
	if blockJSON(v, output) {
		rf, _ := refusal.As(err)
		return printJSONExit(cmd, struct {
			Ref      string                 `json:"ref,omitempty"`
			Result   *app.DeclareResult     `json:"result,omitempty"`
			Accepted *app.AcceptResult      `json:"accepted,omitempty"`
			Catalog  []app.CatalogPublished `json:"catalog,omitempty"`
			Refusal  *refusal.Refusal       `json:"refusal,omitempty"`
		}{refText(r), res, acc, seen.Catalog, rf}, err)
	}
	w := cmd.OutOrStdout()
	for _, c := range seen.Catalog {
		_, _ = fmt.Fprintf(w, "%s %s: %s\n", c.Action, c.Name, c.Target)
		if c.Index != "" {
			_, _ = fmt.Fprintf(w, "  %s\n", c.Index)
		}
	}
	switch {
	case res != nil:
		printDeclareResult(w, res)
	case acc != nil && acc.Executed:
		_, _ = fmt.Fprintln(w, acceptOutcome(acc))
	case seen.Catalog != nil:
	case err == nil:
		_, _ = fmt.Fprintf(w, "published %s\n", refText(r))
	}
	return err
}

// refText is r as printed, "" for none.
func refText(r block.Ref) string {
	if r.Repo == "" {
		return ""
	}
	return "oci://" + r.String()
}

// placementCluster is the cluster member the placement c plans targets,
// "" when it names none.
func placementCluster(c block.Change) string {
	if c.Edit == nil {
		return ""
	}
	t, _ := c.Edit.Values["target"].(map[string]any)
	s, _ := t["cluster"].(string)
	return s
}

// placementObjects is the dynamic client of the kubeconfig context named
// like the target cluster, which a placement's objects are compared with;
// nil when no such context is configured, which leaves the drift unknown.
func placementObjects(cluster string) dynamic.Interface {
	if cluster == "" {
		return nil
	}
	var dyn *dynamic.DynamicClient
	cfg, err := k8sclient.ConfigFor(cluster)
	if err == nil {
		dyn, err = dynamic.NewForConfig(cfg)
	}
	if err != nil {
		return nil
	}
	return dyn
}

// placementOpenAPI reads the OpenAPI v3 of the kubeconfig context named
// like the target cluster, which a placement's limits are judged against;
// nil when no such context is configured, which leaves them unchecked.
func placementOpenAPI(cluster string) block.OpenAPIReader {
	if cluster == "" {
		return nil
	}
	var dc *discovery.DiscoveryClient
	cfg, err := k8sclient.ConfigFor(cluster)
	if err == nil {
		dc, err = discovery.NewDiscoveryClientForConfig(cfg)
	}
	if err != nil {
		return nil
	}
	return func(_ context.Context, path string) ([]byte, error) {
		paths, err := dc.OpenAPIV3().Paths()
		if err != nil {
			return nil, err
		}
		gv, ok := paths[path]
		if !ok {
			return nil, fmt.Errorf("cluster %s serves no %s", cluster, path)
		}
		return gv.Schema("application/json")
	}
}
