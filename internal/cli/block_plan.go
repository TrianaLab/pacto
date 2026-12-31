package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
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
	without       []string
	envValues     []string
	// accept names, with a workload start, the dependencies whose proposed
	// range is accepted, else the proposed fields an accept edit accepts.
	accept []string
	// set and reset are the document paths an edit sets (path=value) and
	// the keys it resets to their defaults.
	set, reset []string
	// implements is the interface an offering implements (--implements).
	implements string
	// attach are the attachments a service edit makes, as
	// <attachable>=<target> (--attach).
	attach   []string
	proposed bool
	upgrade  bool
	// vuln is the vulnerability an accept edit accepts, its until date and why.
	vuln block.AcceptVulnerability
	// withdrawVuln is the vulnerability whose exception a withdraw edit ends.
	withdrawVuln string
	req          app.DeclareRequest
	acc          app.AcceptOptions
	// published, when set, runs once publish wrote r (or found the
	// declaration unchanged), before it prints: --pending closes the draft.
	published func(r block.Ref) error
	// pending, with --pending, is the draft published: a write that only
	// drafts again leaves it pending, its accept command unchanged.
	pending *blockdraft.Draft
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
// planFileUsage is what every --plan flag takes: a file path (cold test r3
// M26).
const planFileUsage = "a file path: the plan pacto block plan -o json printed, saved with pacto block plan ... -o json > plan.json"

func (a *blockArgs) register(f *pflag.FlagSet) {
	f.StringVar(&a.start, "start", "", "where the draft starts: scratch (a blank contract), scratch:<folder> (an existing service folder, read as pacto init reads it), workload:<name>, inferred:<ref>, wrap:<file>, golden-path:<ref>, external:<identity>, catalog:<ref>, import:<ref> or import:<catalog>/<entry>, upgrade-origin:<ref>, revision:<digest> or adopt-live")
	f.StringVar(&a.block, "block", "", "the reference of the block the values fill, oci://repo:version@digest: the values are checked against its parameters")
	f.StringVar(&a.action, "action", "", "what the change does to the block: edit (the default), create (a new block: a data source whose name another holds is refused), delete or retire")
	f.StringVar(&a.values, "values", "", "a YAML or JSON file of the values the change sets (with golden-path: offering -> values)")
	f.StringVar(&a.valuesJSON, "values-json", "", "the values the change sets, as one JSON object")
	_ = f.SetAnnotation("values", inlineTwin, []string{"values-json"}) // --values reads a file: a corrected call gives values inline
	f.StringArrayVar(&a.envValues, "environment-values", nil, "an environment's values as <environment>=<file>; repeat it for more")
	f.StringVarP(&a.output, "output", "o", "text", "output: text, yaml (the declarations alone) or json")
	f.StringVar(&a.req.Registry, "registry", "", "the registry the block is published to, as host/path")
	f.StringVarP(&a.req.Namespace, "namespace", "n", "", "with workload:, the namespace of the workload (default: every namespace the name is found in)")
	f.StringVar(&a.req.Dir, "dir", "", "with workload: or inferred: on an offering, a folder to declare instead of a new draft; with upgrade-origin:, the service's working tree (default: the current folder)")
	f.StringVar(&a.variables, "variables", "", "with golden-path:, a YAML or JSON file of the golden path's template variables, checked against its template/variables.schema.json")
	f.StringVar(&a.language, "language", "", "with golden-path:, the skeleton the service starts from, one of the ids the golden path's service.template.skeletons lists")
	f.StringSliceVar(&a.without, "without", nil, "with golden-path:, an offering the golden path requests that the service leaves out, such as postgresql; repeat it for more")
	f.BoolVar(&a.upgrade, "upgrade-origin", false, "move the service in --dir to the newest revision of the golden path its service.origin names: --start upgrade-origin: with no ref")
	f.StringVar(&a.req.Version, "version", "", "the version a person publishes (MAJOR.MINOR.PATCH, above the newest)")
	f.StringVar(&a.req.Owner, "owner", "", "the team that owns the block; required on an offering's first acceptance and on a claim")
	f.StringVar(&a.req.Offering, "offering", "", "with external:, the platform offering the external system joins")
	f.StringVar(&a.req.Detected, "detected", "", "with inferred: on an offering, the detection whose installation key verifies the ref; with golden-path, the detection whose allowed lists the values are checked against; with environment-offering, the detection whose ProviderConfigs judge the targets; with settings, the detection whose operator Deployment tells whether a GitOps tool applies the release: k8s:<namespace>/<name> or a file")
	f.BoolVar(&a.req.Orphan, "orphan", false, "with settings, confirm that lowering profile leaves what Pacto still manages, or could not list, to its GitOps tool unmanaged instead of handing it over first; the plan lists it and only a person publishes it")
	f.StringVar(&a.req.ContributionTrust, "contribution-trust", "", "with inferred: on an offering, a contribution trust config whose grant to a third-party producer verifies the ref")
	f.StringVar(&a.req.BackstageURL, "backstage-url", "", "with inferred: on a golden path, the Backstage catalog the template <namespace>/<name> is read from; with workload:, the catalog whose owner and domain the declaration proposes; the token comes from "+backstageTokenEnv)
	f.StringVar(&a.req.FromDraft, "from-draft", "", "accept this draft, signed by you: a draft-<n> tag with a start, else an acceptance draft <repo>:pacto-accept-draft-<n>")
	f.StringArrayVar(&a.accept, "accept", nil, "with workload:, a dependency whose proposed range you accept as declared, or service.owner or service.domain for the owner and domain its team label or catalog proposes; with no start, a proposed field you accept, as <key> or <key>=<range>; repeat it for more")
	f.StringArrayVar(&a.set, "set", nil, "a field of the kind's document set by dotted path, as <path>=<value> (the value read as JSON, else as a string), such as a ladder's environments.<env>.offerings, a service's service.lifecycle.deprecated or one of pacto_edit's fields, add_configuration_refs='[...]' (null drops a path, or a service's dependencies.<name>); repeat it for more")
	f.StringVar(&a.implements, "implements", "", "with offering/<name>, the interface the offering implements, pinned by digest: a new offering's core is copied from it; the binding is set with --set adapter=<ref>, --set adapters.<env>.ref=<ref> and the other binding paths. With adapter/<name> --start inferred:<ref>, the interface the platform's XRD is drafted as an adapter of")
	f.StringArrayVar(&a.reset, "reset", nil, "a key dropped back to its default, on a kind that reads what runs (settings); repeat it for more")
	f.BoolVar(&a.proposed, "proposed", false, "with no start, accept every dependency range the service's newest published version proposes")
	f.StringVar(&a.acc.Break, "break", "", "with no start, accept the break this provider version announces, as <provider>@<version>")
	f.StringVar(&a.vuln.ID, "accept-vulnerability", "", "with no start, accept this vulnerability (CVE-2026-0001) in the newest published version, as its owner, until --until and for --reason")
	f.StringVar(&a.vuln.Until, "until", "", "with --accept-vulnerability, the last day the exception covers, YYYY-MM-DD, at most 30 days ahead")
	f.StringVar(&a.vuln.Reason, "reason", "", "with --accept-vulnerability or --withdraw-vulnerability, why (1 to 500 characters)")
	f.StringVar(&a.withdrawVuln, "withdraw-vulnerability", "", "with no start, withdraw the exception the newest published version holds for this vulnerability, for --reason: the newest record wins")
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

// registerAttach adds --attach to f, on pacto block plan and publish
// (pacto block test's --attach attaches its report).
func (a *blockArgs) registerAttach(f *pflag.FlagSet) {
	f.StringArrayVar(&a.attach, "attach", nil, "with service/<name>, attach a configuration of the service that claims an attachable offering (a certificate, a DNS record) to the configuration whose input takes it, as <attachable>=<target>; <attachable>= attaches it to the service itself. A target that does not take it is refused AttachmentNotAccepted; repeat it for more")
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
		return refusal.New(refusal.ArgumentInvalid, "--interface", "The flag --interface names an interface of a new service: it goes with --start scratch or --start external:<identity>")
	}
	for _, f := range a.interfaces {
		name, rest, _ := strings.Cut(f, ":")
		port, protocol, _ := strings.Cut(rest, "/")
		n, err := strconv.Atoi(port)
		if err != nil {
			return refusal.New(refusal.ArgumentInvalid, "--interface", "The flag --interface "+f+" is no <name>:<port>/<protocol>, such as api:8080/http")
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
// read as an MCP caller's do. An argument that is one JSON object (it starts
// with {) is read as it is, as the help says --values takes one (unified
// audit R14-30, RC18: a refusal's --values '{...}' next step works).
func readValues(path string, out any) error {
	raw, err := os.ReadFile(path)
	if t := strings.TrimSpace(path); err != nil && strings.HasPrefix(t, "{") {
		raw, err = []byte(t), nil
	}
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
	case !slices.Contains([]block.Action{"", block.ActionCreate, block.ActionEdit, block.ActionDelete, block.ActionRetire}, c.Action):
		return c, refusal.New(refusal.ArgumentInvalid, "--action", "no action "+a.action+": use create, edit, delete or retire")
	case a.upgrade && a.start != "":
		return c, refusal.New(refusal.ArgumentInvalid, "--upgrade-origin", "The flag --upgrade-origin is --start upgrade-origin: with no ref: pass one of them")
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
		// the caller's own call with the block the values fill, which only
		// the person names (unified audit R16-13): never the flag it passed
		// asked for again
		again := c
		e := *edit
		e.Block = &block.Ref{Repo: refusal.AskPerson}
		again.Edit = &e
		call := block.CallOf(again, nil)
		return c, refusal.New(refusal.ArgumentInvalid, "--block", "values fill a block: name it with --block, or start from a golden path or plan a producer; the other starts read theirs from the cluster or the ref").Corrects(call.CLI, call.MCP)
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

// goldenPathOptions sets the skeleton (--language), the template
// variables (--variables) and the offerings left out (--without) a
// golden-path start creates with; any of them on another start is
// ArgumentInvalid.
func (a *blockArgs) goldenPathOptions(start *block.Start) error {
	if len(a.without) > 0 {
		if start.Name() != "golden-path" {
			return refusal.New(refusal.ArgumentInvalid, "--without", "The flag --without leaves out what a golden path requests: it goes with --start golden-path:<ref>")
		}
		start.Without = a.without
	}
	if a.language != "" {
		if start.Name() != "golden-path" {
			return refusal.New(refusal.ArgumentInvalid, "--language", "The flag --language picks a golden path's skeleton: it goes with --start golden-path:<ref>")
		}
		start.Skeleton = a.language
	}
	if a.variables == "" {
		return nil
	}
	if start.Name() != "golden-path" {
		return refusal.New(refusal.ArgumentInvalid, "--variables", "The flag --variables sets a golden path's template variables: it goes with --start golden-path:<ref>")
	}
	if err := readValues(a.variables, &start.Variables); err != nil {
		return refusal.New(refusal.ArgumentInvalid, "--variables", "reading "+a.variables+": "+err.Error())
	}
	return nil
}

// accepting says the flags name something an accept edit accepts.
func (a *blockArgs) accepting() bool {
	return a.proposed || len(a.accept) > 0 || a.acc.Break != "" || a.req.FromDraft != "" || a.vuln != (block.AcceptVulnerability{}) || a.withdrawVuln != ""
}

// accepts makes c an accept edit of the ranges --proposed and --accept
// name, or of the vulnerability --accept-vulnerability names.
func (a *blockArgs) accepts(c *block.Change) {
	if c.Edit == nil {
		c.Edit = &block.Edit{}
	}
	if a.withdrawVuln != "" {
		// Both flags join into an id no vulnerability has, so the plan refuses it.
		a.vuln.ID, a.vuln.Withdraw = strings.TrimSpace(a.vuln.ID+" "+a.withdrawVuln), true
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
		return nil, refusal.New(refusal.ArgumentInvalid, "--values", "The flags --values and --values-json both set the values: pass one of them")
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
			return nil, refusal.New(refusal.ArgumentInvalid, "--environment-values", "The value "+ev+" is no <environment>=<file>")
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
	if len(a.set) == 0 && len(a.reset) == 0 && len(a.attach) == 0 {
		return nil
	}
	if c.Edit == nil {
		c.Edit = &block.Edit{}
	}
	c.Edit.Reset = a.reset
	var attach []any
	for _, kv := range a.attach {
		attachable, target, ok := strings.Cut(kv, "=")
		if !ok || attachable == "" {
			return refusal.New(refusal.ArgumentInvalid, "--attach", "The value "+kv+" is no <attachable>=<target>")
		}
		attach = append(attach, map[string]any{"attachable": attachable, "target": target}) // pacto_block_plan sends it as edit.attach
	}
	if attach != nil {
		c.Edit.Set = map[string]any{block.AttachPath: attach}
	}
	for _, kv := range a.set {
		key, raw, ok := strings.Cut(kv, "=")
		if !ok || key == "" {
			return refusal.New(refusal.ArgumentInvalid, "--set", "The value "+kv+" is no <path>=<value>")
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
	req.KeyTransparency(cmd.Flags().Changed("rekor-url"))
	return req
}

// caller is the BlockCaller the change runs with: the flags' declare
// request, signing with a person's login prompted on stderr.
func (a *blockArgs) caller(cmd *cobra.Command, svc *app.Service, d deps, c block.Change) (app.BlockCaller, error) {
	req := a.signingReq(cmd, d)
	if c.Start.Name() == "workload" {
		req.Accept = a.accept
	}
	req.Fleet = registryFleet(cmd.Context(), svc, c, req.Registry)
	bc, err := blockCallerFor(cmd.Context(), svc, req, c, a.runTrust, cmd.ErrOrStderr())
	if err == nil && c.Kind == block.KindAdoption {
		if bc.Delivery, _, err = deliveryClient(cmd, d); err != nil {
			// an adoption reads the cluster, so with no context reaching one
			// it is refused with the step that fixes it, never a bare error
			// (unified audit R16-13)
			err = refusal.New(refusal.ClusterUnreachable, "kubeconfig", "an adoption reads the cluster, and no kubeconfig context reaches one").WithCause(err).WithCLI(ClusterContextNext)
		}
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

// registryFleet is the fleet an edit of a published service reads its
// impact from, and a claim of an outside system the contract already
// standing for it (which the claim continues): the organization index of
// the registry it is published to, as pacto mcp --fleet --index
// <registry>/pacto-index reads it, so the CLI and pacto_block_plan answer
// one impact (unified audit V21) and one claim. nil for any other change,
// with no registry, or when the index does not read (the impact is then
// unknown, and the plan says which command answers it; a claim then knows
// no standing contract).
func registryFleet(ctx context.Context, svc *app.Service, c block.Change, registry string) *fleet.FleetSnapshot {
	if c.Kind != block.KindService || c.Start != nil && c.Start.Name() != "external" || registry == "" || svc.BundleStore == nil {
		return nil
	}
	snap, err := svc.Fleet(ctx, app.FleetOptions{ReadIndex: pactomcp.IndexOf(registry)})
	if err != nil {
		return nil
	}
	return snap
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

// blockCallerFor is app.NewBlockCaller reading the ambient cluster of this
// machine when change c needs it.
func blockCallerFor(ctx context.Context, svc *app.Service, req app.DeclareRequest, c block.Change, run app.RunTrust, warn io.Writer) (app.BlockCaller, error) {
	dyn, err := clusterDynamic(req.Registry, app.ClusterNeed(c, req))
	if err != nil {
		return app.BlockCaller{}, err
	}
	return blockCallerOn(ctx, svc, req, c, run, warn, dyn)
}

// blockCallerOn is app.NewBlockCaller with pacto_edit's engine, which a
// service change that edits a published revision plans with (revisionEditor):
// internal/app cannot hold it, since internal/mcp imports app.
func blockCallerOn(ctx context.Context, svc *app.Service, req app.DeclareRequest, c block.Change, run app.RunTrust, warn io.Writer, dyn dynamic.Interface) (app.BlockCaller, error) {
	bc, err := app.NewBlockCaller(ctx, svc, req, c, run, warn, dyn)
	bc.EditContract = revisionEditor(svc)
	return bc, err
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

// checkoutPlanExample and checkoutPublishExample are the help's checkout
// edit, run as they are by TestBlockPlanCheckout (cold test r12 B7).
const (
	checkoutPlanExample    = `pacto block plan service/./svc --set 'summary="Bills every order"' -o json > plan.json`
	checkoutPublishExample = `pacto block publish --plan plan.json`
)

func newBlockPlanCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var a blockArgs
	var explain string
	cmd := &cobra.Command{
		Use:   "plan <kind>[/<name>]",
		Short: "Plan a change to a block: the exact declarations it would publish, writing nothing",
		Long: `Plans one change of a block through the kernel and writes nothing: the
declarations it would publish, the codes that need a person and the intent
digest pacto block publish binds to. The kind is ` + blockKindNames() + `;
the name is the block's.

A plan that claims an offering estimates what each claimed class costs a
month, from the cost its adapter declares (pacto block get offering/<name>
shows it). Under an installation's spending budget, a plan whose estimate
passes the budget or holds an unknown cost answers BudgetExceeded, which a
person confirms under budget mode warn and which mode refuse refuses; a
plan that draws more of a provider's free allowance than its limit answers
AllowanceExceeded, which a person confirms. An agent confirms neither. A
class with no checked price counts as unknown.

A service plan also names the parts of each head (the configurations a head
needs, folded under it) and each required need a configuration leaves empty,
with the call that fills it: the configuration to add (name=ref) and the
value to set (configuration.path=name).

A producer (level 5, producer) takes its spec fields as values (type, package
pinned by digest, dependencies, install, identity, hosted), the fields pacto
block get producer --detail input_schema lists, and resolves each member it
installs on to that member's installation key on the hub the current context
reaches: with no context reaching one it is refused ClusterUnreachable.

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
contract that already stands for the system, whose version series the claim
continues, else the identity's last segment). inferred:<ref> accepts an inferred offering (its
contribution ref) or a golden path from a Backstage template
(<namespace>/<name>), wrap:<file> drafts an offering from a running workload
read into a file, golden-path:<ref> creates a service from a golden path
with kind golden-path (golden-path/<service> --start golden-path:<ref>,
the ref pinned by digest as pacto block list --kind golden-path answers it),
catalog:<ref> copies a signed catalog of offerings and golden paths into
--registry (never over a repository that holds a tag).

With no start, the change accepts on the service the name names (its bundle
repository oci://host/path, or its checkout): --proposed every range its
newest published version proposes, --accept a field as <key> or
<key>=<range>, --break <provider>@<version> a break the provider announces
(read from --from before it is published), --accept-vulnerability <id> with
--until and --reason an exception the vulnerability gate reads (the newest
record per id wins, so a new --until supersedes it and
--withdraw-vulnerability <id> with --reason withdraws it) and
--from-draft an acceptance draft an agent wrote.

Setting, changing or removing service.owner takes a person who belongs to the
current owner, declared or attested, or a default approver of the
installation's owner policy, read from the signed target snapshots in
<registry>/pacto-targets and verified with --delivery-trust.

` + wrapHelp(block.RuleValues) + `

` + wrapHelp(block.RuleBackup+" "+block.RuleAttach+" "+block.RuleGateway+" "+block.RuleOfferingsCLI) + `

` + wrapHelp(block.RuleFieldOwners) + `

` + wrapHelp("The example below is the one pacto_block_plan shows. "+block.RuleExampleTiers+" "+block.RuleSharedTLS) + `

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
block get --detail schema --path does.

` + blockFlowGuide,
		Example: `  # Add a PostgreSQL database with a nightly backup and a route through the shared gateway to a published service
  ` + block.ServiceEditCLIExample + `

  # What declaring the workload invoices would publish
  pacto block plan service --start workload:billing/invoices --registry ghcr.io/acme

  # What claiming stripe for team-platform would publish
  pacto block plan service --start external:stripe --owner team-platform --registry ghcr.io/acme

  # Plan accepting every proposed range of reports
  pacto block plan service/oci://ghcr.io/acme/reports --proposed

  # Plan an edit of the checkout pacto init wrote, then write it into the folder (pacto publish pushes it)
  ` + checkoutPlanExample + `
  ` + checkoutPublishExample + `

  # Plan accepting the break ledger 3.0.0 announces, before it is published
  pacto block plan service/./reports --break ledger@3.0.0 --from ../ledger

  # Plan accepting CVE-2026-0001 in the newest version of reports until a day at most 30 days ahead
  pacto block plan service/oci://ghcr.io/acme/reports --accept-vulnerability CVE-2026-0001 --until YYYY-MM-DD --reason 'not reachable'

  # Plan withdrawing that exception once the fix ships (a new --until supersedes it instead)
  pacto block plan service/oci://ghcr.io/acme/reports --withdraw-vulnerability CVE-2026-0001 --reason 'fixed in 1.6.1'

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
			keepJudgingFlags(cmd, &p, err)
			if dp := bc.Seen.DeclarePlan; err == nil && bc.Declare.PR && dp != nil {
				err = (&exportPR{d: d, req: bc.Declare, gitHost: bc.Declare.GitHost}).resolve(cmd.Context(), dp)
			}
			return a.adopt.write(cmd, p, bc.Seen, printBlockPlan(cmd, v, a.output, p, bc.Seen, refusal.Next{PlanFile: a.adopt.out}, err))
		},
	}
	a.register(cmd.Flags())
	a.registerAttach(cmd.Flags())
	a.adopt.register(cmd.Flags())
	cmd.Flags().Lookup("output").Usage = "output: text, yaml (the declarations alone), json, or patch (with adoption/<name>: the annotation patch the operator applies)"
	cmd.Flags().StringVar(&explain, "explain", "", "explain the field at this path of the block the start pins, planning nothing")
	return cmd
}

// judgingFlags are the flags of pacto block plan that change how a plan
// is judged and that the change itself does not carry, so a corrected
// call built from the change (block.CallOf) would drop them.
var judgingFlags = []string{"trust-file", "detected", "trusted-root", "delivery-trust"}

// keepJudgingFlags adds the judging flags the caller passed to every
// corrected pacto block plan next step of p and err (unified audit W24): a
// ParameterRequired or ParameterOutOfRange call run as written is judged
// as the call that was refused, --trust-file included.
func keepJudgingFlags(cmd *cobra.Command, p *block.Plan, err error) {
	var extra string
	for _, name := range judgingFlags {
		if f := cmd.Flags().Lookup(name); f != nil && f.Changed {
			extra += " --" + name + " " + block.ShellQuote(f.Value.String())
		}
	}
	if extra == "" {
		return
	}
	fix := func(r *refusal.Refusal) {
		if r.Corrected && strings.HasPrefix(r.CLI, "pacto block plan ") {
			r.CLI += extra
		}
	}
	for i := range p.Refusals {
		fix(&p.Refusals[i])
	}
	if r, ok := refusal.As(err); ok && (len(p.Refusals) == 0 || r != &p.Refusals[0]) {
		fix(r)
	}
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
		return refusal.New(refusal.ArgumentInvalid, "--explain", "The flag --explain reads the published block a start pins: golden-path:, catalog: or import: <ref>; "+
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
func printBlockPlan(cmd *cobra.Command, v *viper.Viper, output string, p block.Plan, seen *app.BlockSeen, n refusal.Next, err error) error {
	w := cmd.OutOrStdout()
	// every next step the plan prints is built from the caller's call
	// (unified audit R16-13): its refusals', its notes' and its error's
	p.Refusals, p.Notes = slices.Clone(p.Refusals), slices.Clone(p.Notes)
	for i := range p.Refusals {
		forCaller(cmd, &p.Refusals[i])
	}
	for i := range p.Notes {
		noteForCaller(cmd, &p.Notes[i])
	}
	if r, ok := refusal.As(err); ok {
		forCaller(cmd, r)
	}
	switch {
	case blockJSON(v, output):
		view := app.BlockPlanView(p, seen)
		view.Refusal, _ = refusal.As(err)
		view.Next = app.FillNext(view.Next, n)
		if err != nil {
			view.Next = nil // a refused plan's next step is its refusal's
		}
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
	return printBlockPlanText(w, p, seen, n, err)
}

// printBlockPlanText prints p as text: nothing before the refusal of a plan
// refused before it drafted anything, what a refused plan drafted and its
// refusal, else the plan, its render and the publish step.
func printBlockPlanText(w io.Writer, p block.Plan, seen *app.BlockSeen, n refusal.Next, err error) error {
	if err != nil && len(p.Declarations) == 0 && p.IntentDigest == "" && len(p.NeedsPerson) == 0 && seen.AcceptPlan == nil {
		return err // a plan refused before it drafted anything prints nothing before its refusal: no half header (unified audit R12-34)
	}
	if p = app.ShownPlan(p); len(p.Refusals) > 0 {
		// the one output gate (unified audit R13-33, RC80): a refused plan
		// prints what it drafted and its refusal, nothing to publish or reach
		printEnginePlan(w, p, &app.BlockSeen{})
		return err
	}
	printEnginePlan(w, p, seen)
	printRender(w, p.Render)
	if err == nil && p.IntentDigest != "" && (seen.DeclarePlan == nil || seen.DeclarePlan.Unchanged == "") {
		printPlanNext(w, p, n)
	}
	return err
}

// printPlanNext prints what follows plan p in text, from the one record
// every surface reads (app.BlockPlanNext): the person's command and the
// agent's beside it, never a command that opens a person's login for an
// agent, and a plan only a person publishes ends handing it to a person
// (unified audit R6-17).
func printPlanNext(w io.Writer, p block.Plan, n refusal.Next) {
	steps := app.FillNext(app.BlockPlanNext(p), n)
	if n.PlanFile != "" { // the caller saved it with --out: name that file (unified audit R8-32)
		_, _ = fmt.Fprintf(w, "nothing was published: the plan is saved to %s, and a person runs %s\n", n.PlanFile, steps[0].Command)
	} else {
		_, _ = fmt.Fprintf(w, "nothing was written: save the plan with --out plan.json (the same arguments), then a person runs %s\n", steps[0].Command)
	}
	_, _ = fmt.Fprintf(w, "  an agent runs %s, which writes a draft the person accepts\n", steps[0].Agent)
	for _, s := range steps[1:] {
		_, _ = fmt.Fprintf(w, "or try it first in a temporary environment: run %s\n", s.Command)
		_, _ = fmt.Fprintf(w, "  an agent runs %s\n", s.Agent)
	}
	if len(p.NeedsPerson) > 0 {
		_, _ = fmt.Fprintf(w, "only a person publishes it: %s\n", refusal.HandToPerson)
	}
}

// printEnginePlan prints the plan as text: the engine's own plan when it
// drafted one (it ends with the intent), else the declarations, the codes
// that need a person and the intent.
func printEnginePlan(w io.Writer, p block.Plan, seen *app.BlockSeen) {
	if printSeenPlan(w, p, seen) {
		return
	}
	if len(p.Declarations) > 0 {
		_, _ = fmt.Fprintf(w, "plan: %s %s\n%s", p.Kind, p.Name, p.Declarations)
	}
	if core := interfaceCore(p); core != "" { // the core it would publish, as pacto_block_plan's files carry it (unified audit W27)
		_, _ = fmt.Fprintf(w, "core schema %s:\n%s\n", core, bytes.TrimRight(p.Files[core], "\n"))
	}
	printPlanWrites(w, p)
	if g := p.Grade(); g != "" {
		_, _ = fmt.Fprintf(w, "grade: %s\n", g)
		for _, why := range p.GradeWhy() {
			_, _ = fmt.Fprintf(w, "  because %s\n", why)
		}
	}
	for _, code := range p.NeedsPerson {
		_, _ = fmt.Fprintf(w, "needs a person: %s\n", code)
	}
	printNotes(w, p.Notes)
	if rev, ok := p.Detail.(pactomcp.RevisionEdit); ok {
		printEditImpact(w, rev)
	}
	for _, a := range p.Impact {
		_, _ = fmt.Fprintf(w, "reaches: %s: %s\n", a.Service, a.Why)
	}
	printSlots(w, p)
	if p.IntentDigest != "" {
		_, _ = fmt.Fprintf(w, "intent: %s\n", p.IntentDigest)
	}
}

// printSlots prints the parts a service plan proposes to remove, its parts
// by head and each empty slot with the call that fills it.
func printSlots(w io.Writer, p block.Plan) {
	if r := p.RemoveParts; r != nil {
		_, _ = fmt.Fprintf(w, "proposes: %s: %s (plan again without them to remove them)\n", r.Heading, strings.Join(r.Configurations, ", "))
	}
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

// printSeenPlan prints the plan an engine drafted itself (a declare,
// accept, environment or adoption plan), and says whether there was one.
func printSeenPlan(w io.Writer, p block.Plan, seen *app.BlockSeen) bool {
	switch {
	case seen.DeclarePlan != nil && seen.DeclarePlan.Service != "" && (seen.DeclarePlan.BundleRepo != "" || seen.DeclarePlan.Unchanged != ""):
		// only a declare plan the engine finished: one refused half way names
		// no repository, and a half header reads as a plan (unified audit R12-34)
		printDeclarePlan(w, seen.DeclarePlan)
		printNotes(w, p.Notes) // the kernel's own notes (a budget held for a person) are not the engine's
	case seen.AcceptPlan != nil:
		printAcceptPlan(w, seen.AcceptPlan)
	case seen.Environment != nil:
		printPlanEnvironment(w, seen.Environment)
	default:
		ap, ok := p.Detail.(*delivery.AdoptionPlan)
		if ok {
			printAdoptionPlan(w, ap)
		}
		return ok
	}
	return true
}

// printPlanWrites prints every reference a document plan adds or removes
// (unified audit W26) and the files an upgrade-origin plan writes.
func printPlanWrites(w io.Writer, p block.Plan) {
	if d, ok := p.Detail.(app.DocumentPlan); ok {
		for _, f := range d.Diff {
			printFieldChange(w, f)
		}
		for _, r := range d.Adds {
			_, _ = fmt.Fprintf(w, "adds: %s %s at %s\n", r.Kind, r.Name, r.At)
		}
		for _, r := range d.Removes {
			_, _ = fmt.Fprintf(w, "removes: %s %s at %s\n", r.Kind, r.Name, r.At)
		}
	}
	if p.Change.Start.Name() == "upgrade-origin" {
		for _, name := range slices.Sorted(maps.Keys(p.Files)) {
			_, _ = fmt.Fprintf(w, "writes: %s\n", name)
		}
	}
}

// printFieldChange prints one changed field before -> after, and the gate it
// weakens on a line of its own (unified audit R7-34).
func printFieldChange(w io.Writer, f block.FieldChange) {
	from, to := cmp.Or(f.From, "(not set)"), cmp.Or(f.To, "(removed)")
	_, _ = fmt.Fprintf(w, "changes: %s: %s -> %s\n", f.Key, from, to)
	if f.Weakens != "" {
		_, _ = fmt.Fprintf(w, "  WEAKENS: %s\n", f.Weakens)
	}
}

// interfaceCore is the path of the core schema an interface plan writes,
// "" for another plan or one that writes no core.
func interfaceCore(p block.Plan) string {
	if p.Kind != block.KindInterface {
		return ""
	}
	c, err := contract.Parse(bytes.NewReader(p.Declarations))
	if err != nil {
		return ""
	}
	if core := c.SchemaOf(contract.CoreConfiguration); p.Files[core] != nil {
		return core
	}
	return ""
}

// printEditImpact prints who an edit of a published service affects, as
// pacto_block_plan answers it in detail.impact, or why that is unknown and
// the command that answers it (unified audit V21).
func printEditImpact(w io.Writer, rev pactomcp.RevisionEdit) {
	if i := rev.Impact; i != nil {
		_, _ = fmt.Fprintf(w, "impact: %s %s -> %s: %s affected (%s answer); gate %s: %s\n", i.Classification, i.OldVersion, i.NewVersion,
			words.Count(i.Affected, "consumer", "consumers"), i.Completeness, i.Gate, i.GateReason)
		for _, l := range i.Limitations {
			_, _ = fmt.Fprintf(w, "  limitation %s\n", l)
		}
		return
	}
	if rev.ImpactUnknown != "" {
		_, _ = fmt.Fprintf(w, "impact unknown: %s\n", rev.ImpactUnknown)
		if rev.ImpactNext != nil {
			_, _ = fmt.Fprintf(w, "  run: %s\n", rev.ImpactNext.CLI)
		}
	}
}

// printNotes prints notes apart from the grade's reasons (cold test r14
// M24): the warnings first, each with its code, field and next step.
func printNotes(w io.Writer, notes []block.Note) {
	sorted := slices.Clone(notes)
	slices.SortStableFunc(sorted, func(a, b block.Note) int {
		return cmp.Compare(b2i(!refusal.Warns(a.Code)), b2i(!refusal.Warns(b.Code)))
	})
	for _, n := range sorted {
		label := "note"
		if refusal.Warns(n.Code) {
			label = "warning"
		}
		_, _ = fmt.Fprintf(w, "%s %s at %s: %s\n", label, n.Code, cmp.Or(n.Path, "(root)"), n.Message)
		if n.Next != "" {
			_, _ = fmt.Fprintf(w, "  next: %s\n", n.Next)
		}
		if n.Command != "" {
			_, _ = fmt.Fprintf(w, "  run: %s\n", n.Command)
		}
		if a := refusal.AgentStep(n.Command); a != "" {
			_, _ = fmt.Fprintf(w, "  an agent: %s\n", a)
		}
	}
}

// b2i is 1 for true, 0 for false.
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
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
draft, keeps it pending under --registry (pacto block drafts lists it) and
prints the one command a person accepts it with: ` + blockdraft.AcceptCommand("<registry>", blockdraft.Draft{ID: "<id>"}) + `.
No Git access is needed; --pr opens a pull request with your own Git token
after the bundle is written.

With no start, the change accepts on the service the name names (its bundle
repository oci://host/path, or its checkout): --proposed accepts every range
the newest published version proposes, --accept one field, --break a break a
provider announces, --accept-vulnerability an exception for one vulnerability
until --until and --from-draft an acceptance draft an agent wrote.

--pending publishes a pending draft, signed by you, whichever surface wrote
it (pacto mcp, the dashboard's /mcp or --draft here); once published, the
draft leaves the pending list. A preview draft is started with pacto block
preview --pending instead, as pacto block drafts prints it; publish refuses
one and names that command.`,
		Example: `  # Publish the plan you reviewed
  pacto block publish offering/postgresql --start inferred:ghcr.io/acme/pacto-inferred/xrd/services:g1 --registry ghcr.io/acme/offerings --version 1.0.0 --owner team-platform --intent sha256:...

  # Declare a running workload, accepting the proposed range of ledger, signed by you
  pacto block publish service --start workload:billing/invoices --registry ghcr.io/acme --accept ledger

  # Publish the settings plan an agent prepared, signed by you
  pacto block publish settings --values settings.yaml --registry ghcr.io/acme --intent sha256:...

  # Accept the acceptance draft an agent wrote for a workload
  pacto block publish service --start workload:invoices --registry ghcr.io/acme --from-draft draft-3

  # Take ownership of the external system stripe for team-platform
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
	a.registerAttach(cmd.Flags())
	f := cmd.Flags()
	f.StringArrayVar(&planFiles, "plan", nil, planFileUsage+"; repeat it to publish several in dependency order under one --change-set")
	f.IntVar(&resumeFrom, "resume-from", 0, "with several --plan, the step to resume from: the failed step of the previous run")
	f.StringVar(&approval.ChangeSet, "change-set", "", "the change set the publish belongs to, named in its audit record; with several --plan, a fresh one when unset")
	f.StringVar(&pending, "pending", "", "the id of a pending draft an agent wrote (pacto block drafts), stored under --registry")
	f.StringVar(&a.req.IntentDigest, "intent", "", "the intent digest of the plan you reviewed: a different plan is refused")
	f.StringVar(&a.adopt.kind, "kind", "", "with adoption/<name>: the kind of the object, as the plan named it")
	f.StringVar(&a.adopt.step, "step", "", "with adoption/<name>: the step, as the plan named it")
	f.BoolVar(&approval.Agent, "draft", false, "write a draft a person accepts later, without a person's login, kept pending under --registry: signed only by --sign-key or an ambient OIDC token when one is set")
	f.StringVar(&approval.OnBehalfOf, "on-behalf-of", "", "with --draft or a --sign-key, the person the draft is written for: required, as pacto_block_publish requires on_behalf_of (a key names no person, so what it signs is a draft for them)")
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
			return printBlockPlan(cmd, v, a.output, p, bc.Seen, refusal.Next{}, err)
		}
		if dp := bc.Seen.DeclarePlan; !blockJSON(v, a.output) && (dp == nil || dp.Unchanged == "") {
			printEnginePlan(cmd.OutOrStdout(), p, bc.Seen)
		}
	}
	var r block.Ref
	if dp := bc.Seen.DeclarePlan; dp == nil || dp.Unchanged == "" {
		r, err = k.Publish(ctx, p, approval)
		auditChangeSet(ctx, p, r, approval, err, blockJSON(v, a.output) || v.GetBool("verbose"))
	}
	if held := (*block.HeldForPerson)(nil); errors.As(err, &held) {
		// held for a person as pacto_block_publish holds it: a pending
		// draft, never a tag (unified audit R9-14)
		return printBlockHeld(cmd, v, a.output, held, a.keptHeld(cmd.Context(), held.Plan, approval.OnBehalfOf), refusal.PersonPublishCommand)
	}
	if err == nil {
		err = a.afterPublish(cmd.Context(), pr, bc, r)
	}
	return printBlockPublished(cmd, v, a.output, r, bc.Seen, a.keptAfter(cmd.Context(), p, r, err, approval.OnBehalfOf), err)
}

// keptAfter is what stays pending once publishing p wrote r: nothing unless
// r is a draft, the --pending draft again when a key or a token drafted it
// once more, else p as a new draft.
func (a *blockArgs) keptAfter(ctx context.Context, p block.Plan, r block.Ref, err error, onBehalfOf string) pendingKept {
	registry := cmp.Or(a.req.Registry, p.Change.Registry)
	switch {
	case err != nil || !strings.HasPrefix(r.Version, publish.DraftPrefix):
		return pendingKept{}
	case a.pending != nil:
		return pendingKept{Drafts: []blockdraft.Draft{*a.pending}, Command: blockdraft.AcceptCommand(registry, *a.pending)}
	}
	return keepPending(ctx, registry, []block.Plan{p}, "", "", onBehalfOf)
}

// keptHeld keeps plan p, held for a person, as a new pending draft: only
// --draft is held, and it never comes from --pending (errPendingAndDraft).
func (a *blockArgs) keptHeld(ctx context.Context, p block.Plan, onBehalfOf string) pendingKept {
	return keepPending(ctx, cmp.Or(a.req.Registry, p.Change.Registry), []block.Plan{p}, "", "", onBehalfOf)
}

// printBlockHeld prints an agent's publish the kernel held for a person:
// nothing written but the pending draft, and the one command a person
// publishes it with (else files, the command over the plan files). It
// exits 0 when the draft was kept, as the MCP answer reports written.
func printBlockHeld(cmd *cobra.Command, v *viper.Viper, output string, held *block.HeldForPerson, kept pendingKept, files string) error {
	var err error
	if kept.Command == "" {
		err = held
	}
	if blockJSON(v, output) {
		return printJSONExit(cmd, struct {
			Written     bool           `json:"written"`
			NeedsPerson []refusal.Code `json:"needsPerson"`
			Pending     []string       `json:"pending,omitempty"`
			Accept      string         `json:"acceptCommand,omitempty"`
			Unstored    string         `json:"pendingUnstored,omitempty"`
		}{kept.Command != "", held.Plan.NeedsPerson, kept.ids(), kept.Command, kept.Unstored}, err)
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "held for a person: nothing is published, only a person publishes this plan (%s)\n%s\n", held.Plan.NeedsPerson[0], kept.next(files))
	return err
}

// auditChangeSet writes the audit record of a publish that names a change
// set, once it wrote r: a person who groups a terminal publish with others
// asks for the record the dashboard and MCP write of every publish. The
// record is a JSON line for a reader of JSON (asJSON, or --verbose); text
// output already names the change set and what was written, so it carries
// no raw JSON line (cold test r16 M18).
func auditChangeSet(ctx context.Context, p block.Plan, r block.Ref, approval block.Approval, err error, asJSON bool) {
	if err == nil && approval.ChangeSet != "" && asJSON {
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
			err = refusal.New(refusal.ArgumentInvalid, "--plan", "The file "+f+" holds no intent digest: save the plan pacto block plan -o json printed")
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
		auditChangeSet(ctx, p, r, approval, err, blockJSON(v, a.output) || v.GetBool("verbose"))
		return r, err
	})
	if err != nil {
		return err
	}
	var kept pendingKept
	if tagged := block.DraftTagged(steps, publish.DraftPrefix); !slices.ContainsFunc(tagged, func(s block.PublishStep) bool { return s.Status != block.StepDrafted }) {
		kept = keepPending(cmd.Context(), cmp.Or(a.req.Registry, plans[0].Change.Registry), plans, "", "", approval.OnBehalfOf)
	}
	return printPublishSet(cmd, v, a.output, approval.ChangeSet, "", steps, kept)
}

// printPublishSet prints each step of an ordered publish, and fails when
// one failed, naming the step a retry resumes from.
func printPublishSet(cmd *cobra.Command, v *viper.Viper, output, changeSet, expires string, steps []block.PublishStep, kept pendingKept) error {
	var err error
	steps = block.DraftTagged(steps, publish.DraftPrefix)
	if i := slices.IndexFunc(steps, func(s block.PublishStep) bool { return s.Status == block.StepFailed }); i >= 0 {
		err = errors.New(block.FailedStepNext(steps, i, "", fmt.Sprintf("retry with --change-set %s --resume-from %d", changeSet, i)))
	}
	if blockJSON(v, output) {
		return printJSONExit(cmd, struct {
			ChangeSet string              `json:"changeSet"`
			Expires   string              `json:"expires,omitempty"`
			Steps     []block.PublishStep `json:"steps"`
			Pending   []string            `json:"pending,omitempty"`
			Accept    string              `json:"acceptCommand,omitempty"`
			Unstored  string              `json:"pendingUnstored,omitempty"`
		}{changeSet, expires, steps, kept.ids(), kept.Command, kept.Unstored}, err)
	}
	w := cmd.OutOrStdout()
	_, _ = fmt.Fprintf(w, "change set %s\n", changeSet)
	if expires != "" {
		_, _ = fmt.Fprintf(w, "preview until %s\n", expires)
	}
	for i, s := range steps {
		_, _ = fmt.Fprintf(w, "%d %s %s/%s %s\n", i, s.Status, s.Kind, s.Name, cmp.Or(s.Ref, s.Error))
	}
	if len(kept.Drafts)+len(kept.Unstored) > 0 {
		_, _ = fmt.Fprintln(w, kept.next("pacto block publish with the same --plan files"))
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
	a.pending = &blockdraft.Draft{ID: id}
	a.published = func(r block.Ref) error {
		if strings.HasPrefix(r.Version, publish.DraftPrefix) {
			return nil // a key or an ambient token drafted it again: it stays pending for a person
		}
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
func printBlockPublished(cmd *cobra.Command, v *viper.Viper, output string, r block.Ref, seen *app.BlockSeen, kept pendingKept, err error) error {
	res, acc := seen.Declared, seen.Accepted
	if blockJSON(v, output) {
		rf, _ := refusal.As(err)
		draft, _ := app.CheckoutDraftOf(r)
		return printJSONExit(cmd, struct {
			Ref      string                 `json:"ref,omitempty"`
			Checkout string                 `json:"checkout,omitempty"`
			Draft    string                 `json:"draft,omitempty"`
			Next     string                 `json:"next,omitempty"`
			Result   *app.DeclareResult     `json:"result,omitempty"`
			Accepted *app.AcceptResult      `json:"accepted,omitempty"`
			Catalog  []app.CatalogPublished `json:"catalog,omitempty"`
			Pending  []string               `json:"pending,omitempty"`
			Accept   string                 `json:"acceptCommand,omitempty"`
			Unstored string                 `json:"pendingUnstored,omitempty"`
			Refusal  *refusal.Refusal       `json:"refusal,omitempty"`
		}{refText(r), checkoutOf(r), draft, checkoutNext(r), res, acc, seen.Catalog, kept.ids(), kept.Command, kept.Unstored, rf}, err)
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
	case err == nil && isCheckoutDraft(r):
		_, _ = fmt.Fprintf(w, "wrote a draft into %s; the checkout is unchanged: a key, an ambient token or --draft names no person\n  Next: %s\n", r.Repo, checkoutNext(r))
	case err == nil && checkoutOf(r) != "":
		_, _ = fmt.Fprintf(w, "wrote the change into %s at version %s; nothing is pushed yet\n  Next: %s\n", r.Repo, r.Version, checkoutNext(r))
	case err == nil && strings.HasPrefix(r.Version, publish.DraftPrefix):
		_, _ = fmt.Fprintf(w, "wrote the draft %s; nothing is published: a key, an ambient token or --draft names no person\n%s\n", refText(r), kept.next("pacto block publish --plan plan.json"))
	case err == nil:
		_, _ = fmt.Fprintf(w, "published %s\n", refText(r))
	}
	return err
}

// refText is r as printed, "" for none or for a checkout, which is no
// registry reference.
func refText(r block.Ref) string {
	if r.Repo == "" || checkoutOf(r) != "" || isCheckoutDraft(r) {
		return ""
	}
	return "oci://" + r.String()
}

// checkoutOf is the folder r names when a publish wrote a checkout (cold
// test r12 B7), else "".
func checkoutOf(r block.Ref) string {
	if dir, ok := app.CheckoutDir(r.Repo); ok && !isCheckoutDraft(r) {
		return dir
	}
	return ""
}

// isCheckoutDraft says a publish wrote the draft of a checkout edit
// (cold test r13 B2), which names neither a checkout nor a registry ref.
func isCheckoutDraft(r block.Ref) bool {
	_, ok := app.CheckoutDraftOf(r)
	return ok
}

// checkoutNext is the command that pushes the checkout r names, "" for
// any other ref.
func checkoutNext(r block.Ref) string {
	if dir, ok := app.CheckoutDraftOf(r); ok {
		return app.CheckoutDraftNext(dir)
	}
	if dir := checkoutOf(r); dir != "" {
		return "pacto publish " + dir
	}
	return ""
}
