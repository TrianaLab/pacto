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
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// blockArgs are the flags pacto block plan and pacto block publish share:
// the change (start, values) and the caller (registry, cluster, signer).
type blockArgs struct {
	start, values, valuesJSON, output string
	language                          string
	envValues                         []string
	upgrade                           bool
	req                               app.DeclareRequest
	catalog                           app.CatalogSource
}

// register adds the shared flags to f.
func (a *blockArgs) register(f *pflag.FlagSet) {
	f.StringVar(&a.start, "start", "", "where the draft starts: scratch, workload:<name>, inferred:<ref>, wrap:<file>, golden-path:<ref>, external:<identity>, catalog:<ref>, import:<ref>, upgrade-origin:<ref> or revision:<digest>")
	f.StringVar(&a.values, "values", "", "a YAML or JSON file of the values the change sets (with golden-path: offering -> values)")
	f.StringVar(&a.valuesJSON, "values-json", "", "the values the change sets, as one JSON object")
	f.StringArrayVar(&a.envValues, "environment-values", nil, "an environment's values as <environment>=<file>; repeat it for more")
	f.StringVarP(&a.output, "output", "o", "text", "output: text, yaml (the declarations alone) or json")
	f.StringVar(&a.req.Registry, "registry", "", "the registry the block is published to, as host/path")
	f.StringVar(&a.req.Namespace, "namespace", "", "with workload:, the namespace of the workload")
	f.StringVar(&a.req.Dir, "dir", "", "with workload: or inferred: on an offering, a folder to declare instead of a new draft; with upgrade-origin:, the service's working tree (default: the current folder)")
	f.StringVar(&a.language, "language", "", "with golden-path:, the skeleton the service starts from, one of the ids the golden path's service.template.skeletons lists")
	f.BoolVar(&a.upgrade, "upgrade-origin", false, "move the service in --dir to the newest revision of the golden path its service.origin names: --start upgrade-origin: with no ref")
	f.StringVar(&a.req.Version, "version", "", "the version a person publishes (MAJOR.MINOR.PATCH, above the newest)")
	f.StringVar(&a.req.Owner, "owner", "", "the team that owns the block; required on an offering's first acceptance and on a claim")
	f.StringVar(&a.req.Offering, "offering", "", "with external:, the platform offering the external system joins")
	f.StringVar(&a.req.Detected, "detected", "", "with inferred: on an offering, the detection whose installation key verifies the ref; with golden-path, the detection whose allowed lists the values are checked against: k8s:<namespace>/<name> or a file")
	f.StringVar(&a.req.ContributionTrust, "contribution-trust", "", "with inferred: on an offering, a contribution trust config whose grant to a third-party producer verifies the ref")
	f.StringVar(&a.req.BackstageURL, "backstage-url", "", "with inferred: on a golden path, the Backstage catalog the template <namespace>/<name> is read from; the token comes from "+backstageTokenEnv)
	f.StringVar(&a.req.FromDraft, "from-draft", "", "accept this draft-<n> tag, signed by you")
	f.StringVar(&a.catalog.Signer, "signer", "", "with catalog:, the keyless identity the catalog must be signed by (default: the Pacto release workflow)")
	f.StringVar(&a.catalog.Issuer, "issuer", "", "with catalog:, the OIDC issuer of --signer (default: GitHub Actions)")
	f.StringVar(&a.catalog.Trust, "trust", "", "with catalog:, a PEM public key or trust config the catalog must be signed with, in place of --signer; with golden-path:, the template key or trust config the golden path is verified with (default $"+app.TrustEnv+")")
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
		return &block.Start{Workload: &ref}, nil
	case "inferred":
		return &block.Start{Inferred: &r}, nil
	case "golden-path":
		return &block.Start{GoldenPath: &r}, nil
	case "catalog":
		return &block.Start{Catalog: &r}, nil
	case "import":
		return &block.Start{Import: &r}, nil
	case "upgrade-origin":
		return &block.Start{UpgradeOrigin: &r}, nil
	case "revision":
		return &block.Start{Revision: &block.Ref{Repo: repo, Digest: ref}}, nil
	case "external":
		return &block.Start{External: &block.ExternalRef{Identity: ref, Offering: offering}}, nil
	case "wrap":
		var w block.WrapSource
		if err := readValues(ref, &w); err != nil {
			return nil, refusal.New(refusal.ArgumentInvalid, "--start", "reading the wrap source "+ref+": "+err.Error())
		}
		return &block.Start{Wrap: &w}, nil
	case "":
		return nil, nil
	}
	return nil, refusal.New(refusal.ArgumentInvalid, "--start", "no start "+name+": use scratch, workload:, inferred:, wrap:, golden-path:, external:, catalog:, import:, upgrade-origin: or revision:")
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
	c := block.Change{Kind: block.Kind(kind), Name: name, Registry: a.req.Registry, Version: a.req.Version, Owner: a.req.Owner}
	switch {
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
	if a.language != "" {
		if start.Name() != "golden-path" {
			return c, refusal.New(refusal.ArgumentInvalid, "--language", "--language picks a golden path's skeleton: it goes with --start golden-path:<ref>")
		}
		start.Skeleton = a.language
	}
	edit, err := a.edit()
	if edit != nil && start.Name() != "golden-path" {
		return c, refusal.New(refusal.ArgumentInvalid, "--values", "only a golden-path start sets values here: the other starts read theirs from the cluster or the ref")
	}
	c.Edit = edit
	return c, err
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
	if e.Values == nil && e.Environments == nil {
		return nil, nil
	}
	return &e, nil
}

// caller is the BlockCaller the change runs with: the flags' declare
// request with the cluster client and, for a template accepted as a golden
// path, the template read from its catalog.
func (a *blockArgs) caller(cmd *cobra.Command, svc *app.Service, d deps, c block.Change) (app.BlockCaller, error) {
	req := a.req
	req.Signing.Prompt = func(s string) { _, _ = fmt.Fprintln(cmd.ErrOrStderr(), s) }
	req.Signing.FreshLogin = d.freshLogin
	need := ""
	switch {
	case c.Start.Name() == "workload" && req.Dir == "":
		need = "planning a workload"
	case c.Start.Name() == "inferred" && strings.HasPrefix(req.Detected, "k8s:"):
		need = "reading the detection " + req.Detected
	}
	dyn, err := clusterDynamic(req.Registry, need)
	if err != nil {
		return app.BlockCaller{}, err
	}
	req.Dynamic = dyn
	if n := c.Start.Name(); n == "golden-path" || n == "upgrade-origin" {
		if req.Create, err = a.goldenPathCreate(cmd, svc); err != nil {
			return app.BlockCaller{}, err
		}
	}
	if c.Kind == block.KindGoldenPath && c.Start.Name() == "inferred" && req.Registry != "" {
		subject := "template:" + c.Start.Inferred.Repo
		if req.Template, err = svc.InferredTemplate(cmd.Context(), req.BackstageURL, os.Getenv(backstageTokenEnv), subject); err != nil {
			return app.BlockCaller{}, err
		}
	}
	return app.BlockCaller{Declare: req, Catalog: a.catalog, Seen: &app.BlockSeen{}}, nil
}

// goldenPathCreate is what a golden-path start creates with: the template
// keys --trust (or $PACTO_DELIVERY_TRUST) names, as pacto init --from reads
// them, and the allowed lists of the detection --detected names.
func (a *blockArgs) goldenPathCreate(cmd *cobra.Command, svc *app.Service) (*app.CreateFrom, error) {
	trust, err := templateTrust(a.catalog.Trust)
	if err != nil {
		return nil, refusal.New(refusal.ArgumentInvalid, "--trust", err.Error())
	}
	create := &app.CreateFrom{Trust: trust}
	if a.req.Detected != "" {
		create.AllowedFor = detectedAllowed(cmd.Context(), cmd.ErrOrStderr(), a.req.Detected, svc.InstallationConfig(a.req.Detected))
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

// blockPlanView is a plan as pacto block plan prints it under -o json; the
// change and intent digest are what pacto block publish --plan reads.
type blockPlanView struct {
	Kind         block.Kind        `json:"kind"`
	Name         string            `json:"name,omitempty"`
	Change       block.Change      `json:"change"`
	Declarations string            `json:"declarations,omitempty"`
	Files        map[string]string `json:"files,omitempty"`
	NeedsPerson  []refusal.Code    `json:"needsPerson,omitempty"`
	Notes        []block.Note      `json:"notes,omitempty"`
	IntentDigest string            `json:"intentDigest,omitempty"`
	Refusals     []refusal.Refusal `json:"refusals,omitempty"`
}

// viewOfPlan is p as pacto block plan prints it.
func viewOfPlan(p block.Plan) blockPlanView {
	v := blockPlanView{Kind: p.Kind, Name: p.Name, Change: p.Change, Declarations: string(p.Declarations), NeedsPerson: p.NeedsPerson,
		Notes: p.Notes, IntentDigest: p.IntentDigest, Refusals: p.Refusals}
	for name, data := range p.Files {
		if v.Files == nil {
			v.Files = map[string]string{}
		}
		v.Files[name] = string(data)
	}
	return v
}

func newBlockPlanCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var a blockArgs
	var explain string
	cmd := &cobra.Command{
		Use:   "plan <kind>[/<name>]",
		Short: "Plan a change to a block: the exact declarations it would publish, writing nothing",
		Long: `Plans one change of a block through the kernel and writes nothing: the
declarations it would publish, the codes that need a person and the intent
digest pacto block publish binds to. The kind is service, offering or
golden-path; the name is the block's.

Starts: workload:<name> declares a workload the cluster runs (as pacto
declare does), external:<identity> claims an external system, inferred:<ref>
accepts an inferred offering (its contribution ref) or a golden path from a
Backstage template (<namespace>/<name>), wrap:<file> drafts an offering from
a running workload read into a file, golden-path:<ref> creates a service from
a golden path, catalog:<ref> copies a signed catalog of offerings and golden
paths into --registry (never over a repository that holds a tag). Values are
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

--explain <path> plans nothing: it explains the field at the path of the
published block a golden-path:, catalog: or import: start pins, as pacto
block get --detail schema --path does.`,
		Example: `  # Plan accepting the inferred offering postgresql
  pacto block plan offering/postgresql --start inferred:ghcr.io/acme/pacto-inferred/xrd/services:g1 --registry ghcr.io/acme/offerings --version 1.0.0 --owner team-platform

  # Plan creating invoices from a golden path, with its offering values
  pacto block plan golden-path/invoices --start golden-path:ghcr.io/acme/paths/http:1.0.0@sha256:... --registry ghcr.io/acme --values values.yaml

  # The declarations alone
  pacto block plan service --start workload:billing/invoices --registry ghcr.io/acme -o yaml

  # Plan moving the service in this folder to the newest revision of its golden path
  pacto block plan golden-path --upgrade-origin --dir .

  # Plan copying a signed catalog into your registry
  pacto block plan offering --start catalog:oci://ghcr.io/acme/catalogs/platform:1.0.0 --registry ghcr.io/acme/pacto --trust platform.pub -o json > plan.json

  # Explain the storageGi parameter of the offering a catalog start pins, planning nothing
  pacto block plan offering/postgresql --start catalog:ghcr.io/acme/catalog/postgresql:1.0.0@sha256:... --explain storageGi`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.change(args[0])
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
			return printBlockPlan(cmd, v, a.output, p, err)
		},
	}
	a.register(cmd.Flags())
	cmd.Flags().StringVar(&explain, "explain", "", "explain the field at this path of the block the start pins, planning nothing")
	cmd.Flags().StringVar(&a.req.Signing.TrustedRoot, "trusted-root", "", "with catalog:, the Sigstore trusted root JSON the catalog's keyless signature is verified with (default: public-good Sigstore)")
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
// one document (json) or as text ending with the publish step.
func printBlockPlan(cmd *cobra.Command, v *viper.Viper, output string, p block.Plan, err error) error {
	w := cmd.OutOrStdout()
	switch {
	case blockJSON(v, output):
		return printJSONExit(cmd, viewOfPlan(p), err)
	case output == "yaml":
		_, _ = w.Write(p.Declarations)
		if p.IntentDigest != "" {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "intent: %s\n", p.IntentDigest)
		}
		return err
	}
	if len(p.Declarations) > 0 {
		_, _ = fmt.Fprintf(w, "plan: %s %s\n%s", p.Kind, p.Name, p.Declarations)
	}
	if p.Change.Start.Name() == "upgrade-origin" {
		for _, name := range slices.Sorted(maps.Keys(p.Files)) {
			_, _ = fmt.Fprintf(w, "writes: %s\n", name)
		}
	}
	for _, code := range p.NeedsPerson {
		_, _ = fmt.Fprintf(w, "needs a person: %s\n", code)
	}
	for _, n := range p.Notes {
		_, _ = fmt.Fprintf(w, "  %s: %s\n", cmp.Or(n.Path, "(root)"), n.Message)
	}
	if err == nil && p.IntentDigest != "" {
		_, _ = fmt.Fprintf(w, "intent: %s\nnothing was written: run pacto block publish with the same arguments and --intent %s\n", p.IntentDigest, p.IntentDigest)
	}
	return err
}

func newBlockPublishCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var a blockArgs
	var planFile string
	var approval block.Approval
	cmd := &cobra.Command{
		Use:   "publish [<kind>[/<name>]]",
		Short: "Publish the plan a person reviewed, bound to its intent digest",
		Long: `Publishes the plan pacto block plan printed: --plan reads its JSON (-o json),
or the same arguments with --intent name it. The engine plans again and
refuses a plan that moved since it was reviewed. Only a person's interactive
Sigstore login signs a published version; a key, an ambient OIDC token or
--draft writes a draft a person accepts.`,
		Example: `  # Publish the plan you reviewed
  pacto block publish offering/postgresql --start inferred:ghcr.io/acme/pacto-inferred/xrd/services:g1 --registry ghcr.io/acme/offerings --version 1.0.0 --owner team-platform --intent sha256:...

  # Publish a plan saved with -o json
  pacto block publish --plan plan.json --registry ghcr.io/acme/offerings`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.publishPlan(planFile, args)
			if err != nil {
				return err
			}
			bc, err := a.caller(cmd, svc, d, p.Change)
			if err != nil {
				return err
			}
			if approval.Agent {
				bc.Declare.Draft = true
			}
			r, err := d.blockKernel(svc).Publish(app.WithBlockCaller(cmd.Context(), bc), p, approval)
			return printBlockPublished(cmd, v, a.output, r, bc.Seen, err)
		},
	}
	a.register(cmd.Flags())
	f := cmd.Flags()
	f.StringVar(&planFile, "plan", "", "the plan pacto block plan -o json printed")
	f.StringVar(&a.req.IntentDigest, "intent", "", "the intent digest of the plan you reviewed: a different plan is refused")
	f.BoolVar(&approval.Agent, "draft", false, "write a draft a person accepts later, without a person's login")
	f.StringVar(&approval.OnBehalfOf, "on-behalf-of", "", "with --draft, the person the draft is written for")
	signerFlags(f, &a.req)
	return cmd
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
	var v blockPlanView
	if err := readValues(planFile, &v); err != nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "--plan", "reading "+planFile+": "+err.Error())
	}
	return block.Plan{Kind: v.Kind, Name: v.Name, Change: v.Change, IntentDigest: v.IntentDigest}, nil
}

// printBlockPublished prints what was written: the engine's own result
// (the published version, or the draft and the command a person accepts it
// with), else the reference.
func printBlockPublished(cmd *cobra.Command, v *viper.Viper, output string, r block.Ref, seen *app.BlockSeen, err error) error {
	res := seen.Declared
	if blockJSON(v, output) {
		return printJSONExit(cmd, struct {
			Ref     string                 `json:"ref,omitempty"`
			Result  *app.DeclareResult     `json:"result,omitempty"`
			Catalog []app.CatalogPublished `json:"catalog,omitempty"`
		}{refText(r), res, seen.Catalog}, err)
	}
	for _, c := range seen.Catalog {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s %s: %s\n", c.Action, c.Name, c.Target)
		if c.Index != "" {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  %s\n", c.Index)
		}
	}
	switch {
	case err != nil:
	case res != nil:
		printDeclareResult(cmd.OutOrStdout(), res)
	case seen.Catalog != nil:
	default:
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "published %s\n", refText(r))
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
