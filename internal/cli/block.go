package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// newBlockCommand is pacto block: the one CLI path to every building block,
// each subcommand a call of the kernel.
func newBlockCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "block",
		Short: "List, read, check, plan, publish and test building blocks",
		Long: `Every building block (a service, an offering, a golden path) goes through
one kernel: pacto block lists and reads published blocks, checks a block's
document, plans a change from a start or an edit, publishes the plan a person
reviewed and runs a block's conformance suite. pacto validate and pacto init
--from call the same kernel.`,
	}
	cmd.AddCommand(newBlockListCommand(svc, v, d), newBlockGetCommand(svc, v, d), newBlockCheckCommand(svc, v),
		newBlockPlanCommand(svc, v, d), newBlockPublishCommand(svc, v, d), newBlockTestCommand(svc, v, d))
	return cmd
}

// blockView is a block as pacto block prints it.
type blockView struct {
	Kind   block.Kind   `json:"kind"`
	Name   string       `json:"name"`
	Ref    string       `json:"ref"`
	Origin block.Origin `json:"origin,omitempty"`
	Signer string       `json:"signer,omitempty"`
	// Catalog, Publisher, Trust and Verdict say, for a catalog entry, the
	// catalog it is listed in, who signed it, how this installation judges
	// that publisher and the publisher's own suite verdict.
	Catalog   string              `json:"catalog,omitempty"`
	Publisher string              `json:"publisher,omitempty"`
	Trust     string              `json:"trust,omitempty"`
	Verdict   string              `json:"publisherVerdict,omitempty"`
	Params    map[string]any      `json:"params,omitempty"`
	Produces  []block.Output      `json:"produces,omitempty"`
	Requires  []block.Requirement `json:"requires,omitempty"`
	Setup     []string            `json:"setup,omitempty"`
	// InputSchema is the JSON Schema of the values a consumer gives the
	// block, with every sensitive value a Secret reference (pacto block get).
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

// viewOf is b as pacto block prints it.
func viewOf(b block.Block) blockView {
	p := b.Provenance
	return blockView{Kind: b.Kind, Name: b.Name, Ref: b.Ref.String(), Origin: p.Origin, Signer: p.Signer,
		Catalog: p.Catalog, Publisher: p.Publisher, Trust: p.Trust, Verdict: p.Verdict, Params: b.Params, Produces: b.Produces, Requires: b.Requires}
}

// blockJSON says the caller asked for JSON, with -o or --output-format.
func blockJSON(v *viper.Viper, output string) bool {
	return output == "json" || v.GetString(outputFormatKey) == "json"
}

func newBlockListCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var q block.ListQuery
	var kind, relation, state, output, trustFile, trustedRoot string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the blocks a registry's organization index or the installation's catalogs hold, one page at a time",
		Long: `Lists the blocks a registry's organization index holds, one page at a time.
--source catalogs lists instead the offerings and golden paths of every
catalog the installation reads (blocks.catalogs), each catalog read only once
its signature verifies, and each entry with its publisher and whether
blocks.publishers trusts it: a catalog never vouches for a block. A catalog
that cannot be read or does not verify is named and the page is partial.
--touched lists instead every object Pacto touches, by relation: managed
(Pacto wrote it), adopted or wrapped (ownership moved to Pacto) and observed
(Pacto only reads it). A managed object still labelled with the old
managed-by value pacto-operator shows legacy until the operator relabels it.`,
		Example: `  # The offerings ghcr.io/acme publishes
  pacto block list --registry ghcr.io/acme --kind offering

  # The offerings you may consume
  pacto block list --kind offering --consumable

  # The blocks of the catalogs the installation's trust file lists
  pacto block list --source catalogs --trust-file blocks.yaml

  # The objects Pacto manages, before an operator upgrade relabels them
  pacto block list --touched --relation managed -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			q.Kind, q.Relation, q.State = block.Kind(kind), block.Relation(relation), block.State(state)
			facts, err := trustFacts(trustFile)
			if err != nil {
				return err
			}
			caller := app.BlockCaller{Facts: facts}
			caller.Declare.Signing.TrustedRoot = trustedRoot
			cmd.SetContext(app.WithBlockCaller(cmd.Context(), caller))
			if q.Touched {
				return listTouched(cmd, v, output, d.blockKernel(svc), q)
			}
			if relation != "" {
				return refusal.New(refusal.ArgumentInvalid, "--relation", "--relation filters --touched: add --touched")
			}
			page, err := d.blockKernel(svc).List(cmd.Context(), q)
			if err != nil {
				return err
			}
			views := make([]blockView, len(page.Blocks))
			for i, b := range page.Blocks {
				views[i] = viewOf(b)
			}
			if blockJSON(v, output) {
				return printJSON(cmd, struct {
					Blocks      []blockView `json:"blocks"`
					Next        string      `json:"next,omitempty"`
					Partial     string      `json:"partial,omitempty"`
					AsOf        string      `json:"asOf,omitempty"`
					Limitations []string    `json:"limitations,omitempty"`
				}{views, page.Next, page.Partial, page.AsOf, page.Limitations})
			}
			w := cmd.OutOrStdout()
			for _, b := range views {
				line := fmt.Sprintf("%s\t%s\t%s", b.Kind, b.Name, b.Ref)
				if b.Catalog != "" {
					line += "\tcatalog " + b.Catalog + "\t" + b.Trust
				}
				_, _ = fmt.Fprintln(w, line)
			}
			for _, l := range page.Limitations {
				_, _ = fmt.Fprintf(w, "limitation: %s\n", l)
			}
			if page.Partial != "" {
				_, _ = fmt.Fprintf(w, "partial: %s\n", page.Partial)
			}
			if page.Next != "" {
				_, _ = fmt.Fprintf(w, "next page: --cursor %s\n", page.Next)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&q.Registry, "registry", "", "the registry whose organization index is listed, as host/path")
	f.StringVar(&kind, "kind", "", "list only blocks of this kind (service, offering, golden-path, or source for the data source instances of --registry)")
	f.StringVar(&state, "state", "", "list only blocks in this state: built, draft or inferred")
	f.StringVar(&q.Source, "source", block.SourceIndex, "where to list from: "+block.SourceIndex+" (the organization index) or "+block.SourceCatalogs+" (the catalogs the installation reads)")
	f.BoolVar(&q.Consumable, "consumable", false, "list only the offerings you may consume (implies --kind offering)")
	f.StringVar(&q.Cursor, "cursor", "", "the cursor the previous page printed")
	f.IntVar(&q.Limit, "limit", 0, fmt.Sprintf("the most blocks on one page (at most %d)", block.MaxListPage))
	f.BoolVar(&q.Touched, "touched", false, "list the objects Pacto touches instead of blocks")
	f.StringVar(&relation, "relation", "", "with --touched, list only this relation: managed, adopted, wrapped or observed")
	f.StringVarP(&output, "output", "o", "text", "output: text or json")
	trustFileFlag(f, &trustFile)
	f.StringVar(&trustedRoot, "trusted-root", "", "with --source catalogs, the Sigstore trusted root JSON keyless catalog and publisher signatures are verified with (default: public-good Sigstore)")
	return cmd
}

// listTouched prints one page of the objects Pacto touches.
func listTouched(cmd *cobra.Command, v *viper.Viper, output string, k *block.Kernel, q block.ListQuery) error {
	page, err := k.Touched(cmd.Context(), q)
	if err != nil {
		return err
	}
	if blockJSON(v, output) {
		if page.Objects == nil {
			page.Objects = []block.TouchedObject{}
		}
		return printJSON(cmd, page)
	}
	w := cmd.OutOrStdout()
	for _, o := range page.Objects {
		legacy := ""
		if o.Legacy {
			legacy = "\tlegacy"
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s/%s\t%s%s\n", o.Relation, o.GVK.Kind, o.Namespace, o.Name, o.Block, legacy)
	}
	if page.Partial != "" {
		_, _ = fmt.Fprintf(w, "partial: %s\n", page.Partial)
	}
	if page.Next != "" {
		_, _ = fmt.Fprintf(w, "next page: --cursor %s\n", page.Next)
	}
	return nil
}

func newBlockGetCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var output, detail, field, cursor, provider, registry string
	var limit int
	cmd := &cobra.Command{
		Use:   "get <oci://repo:version@digest | kind/name>",
		Short: "Read one published block: its kind, parameters, outputs, requirements and setup steps",
		Long: `Reads one published block. --detail schema explains its fields instead, from
its kind's schema at the block's exact version: each field's type, enum,
bounds, default, description, deprecation, whether it is required, the field
a parameter binds to and the reference page its schema source declares
(none when it declares none). --path narrows the answer to one field and
the fields under it.`,
		Example: `  # Explain the storageGi parameter of an offering
  pacto block get oci://ghcr.io/acme/offerings/postgresql:1.0.0@sha256:... --detail schema --path storageGi -o json

  # The setup steps of the dns-record offering on AWS
  pacto block get offering/dns-record --registry ghcr.io/acme --setup aws`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case detail == blockDetailSchema:
				page, err := d.blockSchema(svc, cmd.Context(), args[0], field, cursor, limit)
				if err != nil {
					return err
				}
				return printBlockSchema(cmd, v, output, page, "--cursor ")
			case detail != blockDetailBlock:
				return refusal.New(refusal.ArgumentInvalid, "--detail", "no detail "+detail+": use "+blockDetailBlock+" or "+blockDetailSchema)
			case field != "" || cursor != "" || limit != 0:
				return refusal.New(refusal.ArgumentInvalid, "--path", "--path, --cursor and --limit page the fields of --detail "+blockDetailSchema)
			}
			k := d.blockKernel(svc)
			r, err := blockRefArg(cmd.Context(), k, registry, args[0])
			if err != nil {
				return err
			}
			b, idx, err := k.Get(cmd.Context(), r)
			if err != nil {
				return err
			}
			if provider != "" {
				return printSetup(cmd, v, output, b, provider)
			}
			view := viewOf(b)
			view.Setup = idx.Providers
			if len(b.Params) > 0 {
				view.InputSchema = block.InputSchema(b)
			}
			if blockJSON(v, output) {
				return printJSON(cmd, view)
			}
			printBlock(cmd.OutOrStdout(), view)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVarP(&output, "output", "o", "text", "output: text or json; with --detail schema also yaml")
	f.StringVar(&detail, "detail", blockDetailBlock, "what to read: "+blockDetailBlock+" (the block) or "+blockDetailSchema+" (its fields, explained)")
	f.StringVar(&field, "path", "", "with --detail schema, the field to explain and the fields under it")
	f.StringVar(&cursor, "cursor", "", "with --detail schema, the cursor the previous page printed")
	f.IntVar(&limit, "limit", 0, fmt.Sprintf("with --detail schema, the most fields on one page (at most %d)", block.MaxListPage))
	f.StringVar(&provider, "setup", "", "print the block's setup steps for this provider ("+strings.Join(block.SetupProviders, ", ")+")")
	f.StringVar(&registry, "registry", "", "the registry whose organization index a kind/name is looked up in, as host/path")
	return cmd
}

// The values of pacto block get --detail.
const (
	blockDetailBlock  = "block"
	blockDetailSchema = "schema"
)

// printBlockSchema prints a page of field details: as JSON, as YAML or one
// field per paragraph, ending with next, the arguments that read the next
// page, followed by its cursor.
func printBlockSchema(cmd *cobra.Command, v *viper.Viper, output string, page app.BlockSchemaPage, next string) error {
	if blockJSON(v, output) {
		return printJSON(cmd, page)
	}
	w := cmd.OutOrStdout()
	if output == "yaml" {
		raw, _ := json.Marshal(page) // ponytail: a page of decoded JSON always marshals
		var doc any
		_ = json.Unmarshal(raw, &doc)
		return yaml.NewEncoder(w).Encode(doc)
	}
	for _, f := range page.Fields {
		printField(w, f)
	}
	if page.Partial != "" {
		_, _ = fmt.Fprintf(w, "partial: %s\n", page.Partial)
	}
	if page.Next != "" {
		_, _ = fmt.Fprintf(w, "next page: %s%s\n", next, page.Next)
	}
	return nil
}

// blockRefArg is the block arg names: a pinned reference as given, or
// kind/name looked up page by page in the registry's organization index.
func blockRefArg(ctx context.Context, k *block.Kernel, registry, arg string) (block.Ref, error) {
	kind, name, ok := strings.Cut(arg, "/")
	if !ok || !slices.ContainsFunc(block.Kinds(), func(s block.KindSpec) bool { return string(s.Kind) == kind }) {
		return block.ParseRef(arg), nil
	}
	q := block.ListQuery{Kind: block.Kind(kind), Registry: registry}
	for {
		page, err := k.List(ctx, q)
		if err != nil {
			return block.Ref{}, err
		}
		for _, b := range page.Blocks {
			if b.Name == name {
				return b.Ref, nil
			}
		}
		if page.Next == "" {
			msg := "no " + kind + " named " + name + " is in the organization index of " + cmp.Or(registry, "the configured registry")
			if page.Partial != "" {
				msg += " (read in part: " + page.Partial + ")"
			}
			return block.Ref{}, refusal.New(refusal.NotFound, arg, msg)
		}
		q.Cursor = page.Next
	}
}

// printSetup prints b's setup steps for provider: the steps as the bundle
// holds them, then the agent prompt and the readiness claims that check
// the setup.
func printSetup(cmd *cobra.Command, v *viper.Viper, output string, b block.Block, provider string) error {
	doc, err := block.Setup(b, provider)
	if err != nil {
		return err
	}
	if blockJSON(v, output) {
		return printJSON(cmd, doc)
	}
	w := cmd.OutOrStdout()
	_, _ = io.WriteString(w, doc.Steps)
	if doc.AgentPrompt != "" {
		_, _ = fmt.Fprintf(w, "\nAgent prompt:\n%s", doc.AgentPrompt)
	}
	if len(doc.Readiness) > 0 {
		_, _ = fmt.Fprintf(w, "\nPost-setup check: readiness %s\n", strings.Join(doc.Readiness, ", "))
	}
	return nil
}

// printField prints one field's detail as text.
func printField(w io.Writer, f block.FieldDetail) {
	line := []string{f.Path, f.Type}
	if f.Required {
		line = append(line, "required")
	}
	if f.Deprecated {
		line = append(line, "deprecated")
	}
	if len(f.Enum) > 0 {
		line = append(line, fmt.Sprintf("enum %v", f.Enum))
	}
	if f.Minimum != nil {
		line = append(line, fmt.Sprintf("minimum %v", *f.Minimum))
	}
	if f.Maximum != nil {
		line = append(line, fmt.Sprintf("maximum %v", *f.Maximum))
	}
	if f.Default != nil {
		line = append(line, fmt.Sprintf("default %v", f.Default))
	}
	_, _ = fmt.Fprintln(w, strings.Join(slices.DeleteFunc(line, func(s string) bool { return s == "" }), "  "))
	if f.Description != "" {
		_, _ = fmt.Fprintf(w, "  %s\n", f.Description)
	}
	if f.Binding != "" {
		_, _ = fmt.Fprintf(w, "  binds to: %s\n", f.Binding)
	}
	_, _ = fmt.Fprintf(w, "  reference: %s\n", f.Reference)
}

// printBlock prints one block's view as text.
func printBlock(w io.Writer, b blockView) {
	_, _ = fmt.Fprintf(w, "%s %s\n  ref: %s\n", b.Kind, b.Name, b.Ref)
	if b.Signer != "" {
		_, _ = fmt.Fprintf(w, "  signer: %s\n", b.Signer)
	}
	for _, o := range b.Produces {
		_, _ = fmt.Fprintf(w, "  produces %s %s\n", o.Kind, o.Name)
	}
	for _, r := range b.Requires {
		_, _ = fmt.Fprintln(w, strings.TrimRight(fmt.Sprintf("  requires %s %s %s", r.Kind, r.Name, r.Ref), " "))
	}
	if len(b.Setup) > 0 {
		_, _ = fmt.Fprintf(w, "  setup steps: %s\n", strings.Join(b.Setup, ", "))
	}
}

// newBlockCheckCommand is pacto block check: every block is described by a
// contract, so checking one runs the checks pacto validate runs, offering
// values through block.Check.
func newBlockCheckCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := newValidateCommand(svc, v)
	cmd.Use = "check [dir | oci://ref]"
	cmd.Short = "Check a block's document and the values it sets, as pacto validate does"
	cmd.Example = `  # Check the block in the current folder
  pacto block check

  # Check a published block
  pacto block check oci://ghcr.io/acme/offerings/postgresql:1.0.0`
	return cmd
}

func newBlockTestCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var a blockArgs
	var planFile, stage, class string
	var opts block.TestOptions
	var attach bool
	cmd := &cobra.Command{
		Use:   "test <oci://repo:version@digest> | <kind>[/<name>] --intent <digest>",
		Short: "Run a published block's conformance suite, or a reviewed plan's",
		Long: `Runs the conformance suite on the block the reference pins: its identity and
signature, a closed and bounded parameter space, tiers, defaults, sensitive
values, outputs and requirements, composition and that the files of the
block's own checks are in the bundle (Pacto never runs them). Then it
renders the block's fixtures against the golden render committed beside it,
renders every parameter at its minimum, default and maximum, re-applies and
rolls back the render as a dry run and checks every object carries the
block's labels; without a renderer or an applier those checks do not run,
and a kind no adapter applies has no render, re-apply or rollback (n/a).

With --intent (or --plan) and the arguments of pacto block plan, it tests
the draft that plan would publish, refused when the plan moved since you
reviewed it. --sandbox --stage <namespace>/<name> also starts a test instance
of a published offering on that Stage, never in production: a provision
operation, proposed with your identity, that the adapter deletes once it
expires.

A check that does not run, or cannot be judged on what was read (a signature
nobody verified), keeps the verdict incomplete, never passed. A failed check
exits 1.

--attach signs the report of a published block with your signer and attaches
it to the block's digest as a referrer. An installation that imports the
block shows that verdict beside its own and never uses it.`,
		Example: `  # Test a published block
  pacto block test oci://ghcr.io/acme/offerings/postgresql:1.0.0@sha256:...

  # Test a published offering and start a sandbox instance of it on a Stage
  pacto block test oci://ghcr.io/acme/offerings/postgresql:1.0.0@sha256:... --sandbox --stage team-a/payments-dev --class small

  # Test it and publish the signed verdict for the installations that import it
  pacto block test oci://ghcr.io/acme/offerings/postgresql:1.0.0@sha256:... --attach --sign-key cosign.key

  # Test the plan you reviewed
  pacto block test offering/postgresql --start inferred:ghcr.io/acme/pacto-inferred/xrd/services:g1 --registry ghcr.io/acme/offerings --version 1.0.0 --intent sha256:...`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sb, err := blockSandboxOn(cmd, d, opts.Sandbox, stage)
			if err != nil {
				return err
			}
			sb.Class = class
			var rep block.Report
			if planFile == "" && a.req.IntentDigest == "" {
				if len(args) == 0 {
					return refusal.New(refusal.ArgumentInvalid, "<ref>", "name the block to test by its pinned reference, or a plan with --intent or --plan")
				}
				if rep, err = a.testRef(cmd, svc, d, block.ParseRef(args[0]), opts, sb, attach); err != nil {
					return err
				}
			} else {
				if attach {
					return refusal.New(refusal.ArgumentInvalid, "--attach", "only a published block's verdict is attached: test it by its pinned reference")
				}
				p, err := a.publishPlan(planFile, args)
				if err != nil {
					return err
				}
				bc, err := a.caller(cmd, svc, d, p.Change)
				if err != nil {
					return err
				}
				bc.Sandbox = sb
				rep = d.blockKernel(svc).TestPlan(app.WithBlockCaller(cmd.Context(), bc), p, opts)
			}
			return printBlockTest(cmd, v, a.output, rep)
		},
	}
	a.register(cmd.Flags())
	f := cmd.Flags()
	f.Lookup("output").Usage = "output: text or json"
	f.StringVar(&planFile, "plan", "", "the plan pacto block plan -o json printed, to test its draft")
	f.StringVar(&a.req.IntentDigest, "intent", "", "the intent digest of the plan you reviewed, to test its draft: a plan that moved is refused")
	f.BoolVar(&opts.Sandbox, "sandbox", false, "also start a test instance of the offering that expires on its own, on the Stage --stage names")
	f.StringVar(&stage, "stage", "", "with --sandbox, the Stage <namespace>/<name> the test instance runs on; never a production one")
	f.StringVar(&class, "class", "", "with --sandbox, the class the test instance asks for; needed when the offering declares no default class")
	f.BoolVar(&attach, "attach", false, "sign the report with your signer and attach it to the block's digest, for consumers to show beside their own verdict")
	return cmd
}

// blockSandboxOn is where --sandbox lands: the Stage namespace/name stage
// names, through the delivery client of the ambient cluster. With no
// --stage it is none, and the test says no sandbox started and why;
// --stage without --sandbox is refused.
func blockSandboxOn(cmd *cobra.Command, d deps, sandbox bool, stage string) (app.BlockSandbox, error) {
	switch {
	case !sandbox && stage != "":
		return app.BlockSandbox{}, refusal.New(refusal.ArgumentInvalid, "--stage", "--stage names where a sandbox runs: add --sandbox")
	case !sandbox || stage == "":
		return app.BlockSandbox{}, nil
	}
	ns, name, ok := strings.Cut(stage, "/")
	if !ok || ns == "" || name == "" || strings.Contains(name, "/") {
		return app.BlockSandbox{}, refusal.New(refusal.ArgumentInvalid, "--stage", "name the Stage the sandbox runs on as <namespace>/<name>")
	}
	c, _, err := deliveryClient(cmd, d)
	if err != nil {
		return app.BlockSandbox{}, err
	}
	return app.BlockSandbox{Delivery: c, Namespace: ns, Stage: name}, nil
}

// testRef tests the published block r, starting the sandbox sb names, and,
// with attach, attaches the signed report to its digest.
func (a *blockArgs) testRef(cmd *cobra.Command, svc *app.Service, d deps, r block.Ref, opts block.TestOptions, sb app.BlockSandbox, attach bool) (block.Report, error) {
	facts, err := a.facts(cmd.Context(), svc)
	if err != nil {
		return block.Report{}, err
	}
	ctx := app.WithBlockCaller(cmd.Context(), app.BlockCaller{Facts: facts, Declare: a.signingReq(cmd, d), Sandbox: sb})
	rep := d.blockKernel(svc).Test(ctx, r, opts)
	if !attach {
		return rep, nil
	}
	digest, err := d.attachBlockTest(svc, ctx, rep)
	if err != nil {
		return rep, err
	}
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "attached the signed verdict %s to %s\n", digest, rep.Ref.String())
	return rep, nil
}

// printBlockTest prints a test report: a failed check, or a refused
// sandbox, exits 1 with its first refusal.
func printBlockTest(cmd *cobra.Command, v *viper.Viper, output string, rep block.Report) error {
	var failed error
	for _, c := range rep.Checks {
		if c.Verdict == block.VerdictFailed {
			failed = &c.Refusals[0] // a failed check carries its refusals
			break
		}
	}
	if sb := rep.Sandbox; failed == nil && sb != nil && len(sb.Refusals) > 0 {
		failed = &sb.Refusals[0]
	}
	if blockJSON(v, output) {
		return printJSONExit(cmd, rep, failed)
	}
	w := cmd.OutOrStdout()
	_, _ = fmt.Fprintf(w, "%s: %s\n", rep.Ref.String(), rep.Verdict)
	for _, c := range rep.Checks {
		_, _ = fmt.Fprintf(w, "  %2d %-12s %s\n", c.Check, c.Name, c.Verdict)
		if c.Why != "" {
			_, _ = fmt.Fprintf(w, "     %s\n", c.Why)
		}
		for _, r := range c.Refusals {
			_, _ = fmt.Fprintf(w, "     %s %s: %s\n", r.Code, r.Path, r.Message)
		}
	}
	if sb := rep.Sandbox; sb != nil {
		switch {
		case sb.Operation != "":
			_, _ = fmt.Fprintf(w, "sandbox: %s, expires %s\n", sb.Operation, sb.Expires)
		case sb.Why != "":
			_, _ = fmt.Fprintf(w, "sandbox: not started: %s\n", sb.Why)
		}
		for _, r := range sb.Refusals {
			_, _ = fmt.Fprintf(w, "sandbox: %s: %s\n", r.Code, r.Message)
		}
	}
	return failed
}
