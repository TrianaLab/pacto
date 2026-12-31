package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
--from call the same kernel.

What you can build:
` + block.TaskIndexCLI(),
	}
	cmd.AddCommand(newBlockListCommand(svc, v, d), newBlockGetCommand(svc, v, d), newBlockCheckCommand(svc, v),
		newBlockPlanCommand(svc, v, d), newBlockPublishCommand(svc, v, d), newBlockPreviewCommand(svc, v, d), newBlockTestCommand(svc, v, d), newBlockDraftsCommand(v, d), newBlockStarterCommand(svc, v, d))
	return cmd
}

// blockView is a block as pacto block prints it: the one view both
// surfaces answer (app.BlockView).
type blockView = app.BlockView

// blockJSON says the caller asked for JSON, with -o or --output-format.
func blockJSON(v *viper.Viper, output string) bool {
	return output == "json" || v.GetString(outputFormatKey) == "json"
}

func newBlockListCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var q block.ListQuery
	var kind, relation, state, source, output, trustFile, trustedRoot string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the blocks a registry's organization index or the installation's catalogs hold, one page at a time",
		Long: `Lists the blocks a registry's organization index holds, one page at a time.
` + wrapHelp(block.ListPaging) + `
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

  # Where each environment runs, an environment offering target included
  pacto block list --registry ghcr.io/acme --kind placement -o json

  # The objects Pacto manages, before an operator upgrade relabels them
  pacto block list --touched --relation managed -o json

  # The objects Pacto touches in production whose name holds orders
  pacto block list --touched --environment production --q orders`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			q.Kind, q.Relation, q.State, q.Source = block.Kind(kind), block.Relation(relation), block.State(state), block.ListSource(source)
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
				return refusal.New(refusal.ArgumentInvalid, "--relation", "The flag --relation filters --touched: add --touched")
			}
			page, err := d.blockKernel(svc).List(cmd.Context(), q)
			if err != nil {
				return err
			}
			views := make([]blockView, len(page.Blocks))
			for i, b := range page.Blocks {
				views[i] = app.BlockRow(b)
			}
			pending := pendingMatching(cmd, q)
			if blockJSON(v, output) {
				return printJSON(cmd, struct {
					Blocks      []blockView    `json:"blocks"`
					Pending     []pendingMatch `json:"pending,omitempty"`
					Next        string         `json:"next,omitempty"`
					Partial     string         `json:"partial,omitempty"`
					AsOf        string         `json:"asOf,omitempty"`
					Limitations []string       `json:"limitations,omitempty"`
				}{views, pending, page.Next, page.Partial, page.AsOf, page.Limitations})
			}
			printBlockPage(cmd.OutOrStdout(), views, pending, page)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&q.Registry, "registry", "", "the registry whose organization index is listed, as host/path")
	f.StringVar(&kind, "kind", "", "list only blocks of this kind: "+blockKindNames()+" (source lists the data source instances of --registry, placement where each environment of --registry runs, with its target)")
	f.StringVar(&state, "state", "", "list only blocks in this state: built, draft or inferred")
	f.StringVar(&source, "source", "", "list only blocks from this source: installation (the organization index) or catalogs (the catalogs the installation reads)")
	f.BoolVar(&q.Consumable, "consumable", false, "list only the offerings you may consume (implies --kind offering)")
	f.StringVar(&q.Cursor, "cursor", "", "the cursor the previous page printed")
	f.IntVar(&q.Limit, "limit", 0, fmt.Sprintf("the most blocks on one page (at most %d)", block.MaxListPage))
	f.BoolVar(&q.Touched, "touched", false, "list the objects Pacto touches instead of blocks")
	f.StringVar(&relation, "relation", "", "with --touched, list only this relation: managed, adopted, wrapped or observed")
	f.StringVar(&q.Q, "q", "", "keep only the blocks or objects whose name holds this text, ignoring case; with --registry, the pending drafts whose name holds it are listed too")
	f.StringVar(&q.Environment, "environment", "", "with --touched, keep only the objects of this environment")
	f.StringVar(&q.Installation, "installation", "", "with --touched, list the objects of this installation; another installation's objects are not read yet, which the page says as partial")
	f.StringVarP(&output, "output", "o", "text", "output: text or json")
	trustFileFlag(f, &trustFile)
	f.StringVar(&trustedRoot, "trusted-root", "", "with --source catalogs, the Sigstore trusted root JSON keyless catalog and publisher signatures are verified with (default: public-good Sigstore)")
	return cmd
}

// printBlockPage prints one page of blocks as text: each block, the pending drafts that match, the page's limitations,
// a word when nothing matched and the next page's cursor.
func printBlockPage(w io.Writer, views []blockView, pending []pendingMatch, page block.ListPage) {
	for _, b := range views {
		line := fmt.Sprintf("%s\t%s\t%s", b.Kind, b.Name, b.Ref)
		if b.Catalog != "" {
			line += "\tcatalog " + b.Catalog + "\t" + b.Trust
		}
		_, _ = fmt.Fprintln(w, line)
	}
	for _, p := range pending {
		_, _ = fmt.Fprintf(w, "%s\t%s\tpending draft %s\t%s\n", p.Kind, p.Name, p.ID, p.AcceptCommand)
	}
	for _, l := range page.Limitations {
		_, _ = fmt.Fprintf(w, "limitation: %s\n", l)
	}
	if page.Partial != "" {
		_, _ = fmt.Fprintf(w, "partial: %s\n", page.Partial)
	}
	switch {
	case len(views) == 0 && len(pending) > 0:
		_, _ = fmt.Fprintln(w, "no published block matched on this page; the pending drafts above match, each waiting for a person")
	case len(views) == 0 && page.Next != "":
		// A page reads a bounded number of entries, matching or not (cold test r13 M18).
		_, _ = fmt.Fprintln(w, "no block matched on this page; the index holds more entries, which the next page reads")
	case len(views) == 0:
		_, _ = fmt.Fprintln(w, "no block matches")
	}
	if page.Next != "" {
		_, _ = fmt.Fprintf(w, "next page: --cursor %s\n", page.Next)
	}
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

// blockSchemaDetail explains the fields of the block ref pins through the
// service's kernel: `pacto block get --detail schema` and `pacto block plan --explain`.
func blockSchemaDetail(svc *app.Service, ctx context.Context, ref, path, cursor string, limit int) (block.SchemaDetail, error) {
	return svc.BlockKernel().SchemaDetail(ctx, block.ParseRef(ref), path, block.Page{Cursor: cursor, Limit: limit}, time.Now())
}

// producerInstallDetail reads what installing the producer ref takes per
// member through the service's kernel: `pacto block get --detail install`.
func producerInstallDetail(svc *app.Service, ctx context.Context, ref, cluster string) (block.InstallDetail, error) {
	return svc.BlockKernel().Install(ctx, block.ParseRef(ref), cluster, time.Now())
}

// getInstallDetail prints what installing the producer ref takes per
// member, only cluster when set.
func getInstallDetail(cmd *cobra.Command, v *viper.Viper, svc *app.Service, d deps, output, ref, cluster string) error {
	in, err := d.producerInstall(svc, cmd.Context(), ref, cluster)
	if err != nil {
		return err
	}
	return printInstallDetail(cmd, v, output, in)
}

// blockGetFlags are the flags of pacto block get that pick and page a
// detail.
type blockGetFlags struct {
	output, detail, field, cursor, cluster string
	limit                                  int
}

// readDetail prints the detail g names of the block ref pins, or refuses
// a flag that narrows another detail; done is false for the block itself.
func (g *blockGetFlags) readDetail(cmd *cobra.Command, v *viper.Viper, svc *app.Service, d deps, ref string) (done bool, err error) {
	switch {
	case g.cluster != "" && g.detail != blockDetailInstall:
		return true, refusal.New(refusal.ArgumentInvalid, "--cluster", "The flag --cluster narrows --detail "+blockDetailInstall)
	case g.detail == blockDetailInstall:
		return true, getInstallDetail(cmd, v, svc, d, g.output, ref, g.cluster)
	case g.field != "" && g.detail != blockDetailSchema && g.detail != blockDetailBlock:
		return true, refusal.New(refusal.ArgumentInvalid, "--path", "The flag --path narrows --detail "+blockDetailSchema)
	case g.detail == blockDetailConsumers || g.detail == blockDetailHistory:
		return true, getPagedDetail(cmd, v, d.blockKernel(svc), g.output, ref, g.detail, block.Page{Cursor: g.cursor, Limit: g.limit})
	case g.detail == blockDetailSchema:
		page, err := d.blockSchema(svc, cmd.Context(), ref, g.field, g.cursor, g.limit)
		if err != nil {
			return true, err
		}
		return true, printBlockSchema(cmd, v, g.output, page, "--cursor ")
	case !slices.Contains([]string{blockDetailBlock, blockDetailInput}, g.detail):
		return true, refusal.New(refusal.ArgumentInvalid, "--detail", "no detail "+g.detail+": use "+strings.Join([]string{blockDetailBlock, blockDetailSchema,
			blockDetailInput, blockDetailInstall, blockDetailConsumers}, ", ")+" or "+blockDetailHistory)
	case g.field != "" || g.cursor != "" || g.limit != 0:
		return true, refusal.New(refusal.ArgumentInvalid, "--path", "The flags --path, --cursor and --limit page --detail "+blockDetailSchema+", "+blockDetailConsumers+" and "+blockDetailHistory)
	}
	return false, nil
}

func newBlockGetCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var provider, registry string
	var g blockGetFlags
	cmd := &cobra.Command{
		Use:   "get <oci://repo:version@digest | kind/name>",
		Short: "Read one published block: its kind, parameters, outputs, requirements, setup steps, needs and serves",
		Long: `Reads one published block: its kind, parameters, outputs, requirements and
setup steps, the needs of its schema (each sibling configuration it needs, by
path and offering) and what its interface serves (each name with its protocol,
port, the need that routes it and the path of its allow list). For an
offering or an adapter it also answers what one instance costs per
environment (cost): whether it runs on the installation's own nodes or is
billed by a provider, whether it fits a free tier (yes, no or unknown) and
each class's monthly price or free allowance with the provider page it was
read from and the day it was checked. --detail schema
explains its fields instead, from
its kind's schema at the block's exact version: each field's type, enum,
bounds, default, description, deprecation, whether it is required, the field
a parameter binds to and the reference page its schema source declares
(none when it declares none). --path narrows the answer to one field and
the fields under it. --detail install, for a producer, answers per member it
installs on (--cluster narrows to one) whether the member holds it, the
manifests the installer applies there and the cloud identity it runs under,
never a credential. --detail consumers pages who uses any revision of the
block, each with the revision it was made from; --detail history pages its
published versions with their digests, newest first. The bare name of a
whole-document kind (` + block.WholeDocumentKindList() + `) reads that
kind's schema: the fields its document takes, with their tiers, read with
no registry, the same on pacto_block_get.`,
		Example: `  # Explain the storageGi parameter of an offering
  pacto block get oci://ghcr.io/acme/offerings/postgresql:1.0.0@sha256:... --detail schema --path storageGi -o json

  # The setup steps of the dns-record offering on AWS
  pacto block get offering/dns-record --registry ghcr.io/acme --setup aws

  # Read what installing a producer takes on one member
  pacto block get oci://ghcr.io/acme/platform/producers/provider-aws:1.14.0@sha256:... --detail install --cluster eu-prod -o yaml

  # Every installation setting, its type and its tier
  pacto block get settings --detail schema`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			k := d.blockKernel(svc)
			// kind/name reads its newest published version for every detail,
			// as pacto_block_get does, with or without --registry (unified
			// audit V20, W24 level 5): a lookup that fails is its own refusal.
			r, err := k.RefOf(cmd.Context(), registry, args[0])
			if err != nil {
				return err
			}
			ref := args[0]
			if r.Digest != "" {
				ref = r.String()
			}
			if g.detail == blockDetailBlock && block.KindSchemaRef(block.ParseRef(ref)) != nil {
				// the bare name of a whole-document kind reads its schema, as the help says (unified audit R9-33)
				g.detail = blockDetailSchema
			}
			if err := blockGetOutput(ref, g.output, g.detail); err != nil {
				return err
			}
			if done, err := g.readDetail(cmd, v, svc, d, ref); done || err != nil {
				return err
			}
			b, idx, err := k.Get(cmd.Context(), r)
			if err != nil {
				return err
			}
			if provider != "" {
				return printSetup(cmd, v, g.output, b, provider)
			}
			if g.detail == blockDetailInput { // the JSON Schema pacto_block_get detail input_schema answers
				_, err := fmt.Fprintln(cmd.OutOrStdout(), string(block.InputSchema(b)))
				return err
			}
			view := app.BlockDetail(b, idx.Providers).WithSummary(k.Summary(cmd.Context(), b))
			if blockJSON(v, g.output) {
				return printJSON(cmd, view)
			}
			printBlock(cmd.OutOrStdout(), view)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVarP(&g.output, "output", "o", "text", "output: text or json; with --detail schema or install also yaml")
	f.StringVar(&g.detail, "detail", blockDetailBlock, "what to read: "+blockDetailBlock+" (the block), "+blockDetailSchema+" (its fields, explained), "+blockDetailInput+" (the JSON Schema of the values a consumer sends), "+
		blockDetailInstall+" (for a producer, what installing it takes per member), "+blockDetailConsumers+" (who uses any revision of it) or "+
		blockDetailHistory+" (its published versions)")
	f.StringVar(&g.cluster, "cluster", "", "with --detail install, the one member to read")
	f.StringVar(&g.field, "path", "", "with --detail schema, the field to explain and the fields under it")
	f.StringVar(&g.cursor, "cursor", "", "with --detail schema, consumers or history, the cursor the previous page printed")
	f.IntVar(&g.limit, "limit", 0, fmt.Sprintf("with --detail schema, consumers or history, the most entries on one page (at most %d)", block.MaxListPage))
	f.StringVar(&provider, "setup", "", "print the block's setup steps for this provider ("+strings.Join(block.SetupProviders, ", ")+")")
	f.StringVar(&registry, "registry", "", "the registry whose organization index a kind/name is looked up in, as host/path")
	return cmd
}

// blockGetOutput refuses an -o that pacto block get --detail detail does
// not print, naming the one it does, never printing text for it (unified
// audit R14-30, RC18): text and json for every detail, yaml only for
// schema and install.
func blockGetOutput(ref, output, detail string) error {
	switch {
	case output == "" || output == "text" || output == "json",
		output == "yaml" && (detail == blockDetailSchema || detail == blockDetailInstall):
		return nil
	}
	return refusal.New(refusal.ArgumentInvalid, "-o", "pacto block get --detail "+detail+" prints text or json, not "+output+"; yaml is for --detail "+blockDetailSchema+" and "+blockDetailInstall).
		WithCLI("pacto block get " + ref + " --detail " + detail + " -o json")
}

// The values of pacto block get --detail.
const (
	blockDetailBlock     = "block"
	blockDetailSchema    = "schema"
	blockDetailInput     = "input_schema"
	blockDetailInstall   = "install"
	blockDetailConsumers = "consumers"
	blockDetailHistory   = "history"
)

// getPagedDetail prints one page of the consumers or the history of the
// block ref pins.
func getPagedDetail(cmd *cobra.Command, v *viper.Viper, k *block.Kernel, output, ref, detail string, p block.Page) error {
	var page any
	var rows []string
	var partial, next string
	if detail == blockDetailHistory {
		h, err := k.History(cmd.Context(), block.ParseRef(ref), p, time.Now())
		if err != nil {
			return err
		}
		for _, x := range h.Versions {
			rows = append(rows, x.Version+"\t"+x.Digest)
		}
		page, partial, next = h, h.Partial, h.Next
	} else {
		c, err := k.Consumers(cmd.Context(), block.ParseRef(ref), p, nil, time.Now())
		if err != nil {
			return err
		}
		for _, x := range c.Consumers {
			row := cmp.Or(x.Service, x.Place) + "\t" + x.Environment + "\t" + x.Revision
			if x.Behind {
				row += "\tbehind"
			}
			rows = append(rows, row)
		}
		if c.Hidden > 0 {
			rows = append(rows, fmt.Sprintf("%d you cannot see", c.Hidden))
		}
		page, partial, next = c, c.Partial, c.Next
	}
	if blockJSON(v, output) {
		return printJSON(cmd, page)
	}
	w := cmd.OutOrStdout()
	for _, r := range rows {
		_, _ = fmt.Fprintln(w, r)
	}
	if partial != "" {
		_, _ = fmt.Fprintf(w, "partial: %s\n", partial)
	}
	if next != "" {
		_, _ = fmt.Fprintf(w, "next page: --cursor %s\n", next)
	}
	return nil
}

// printInstallDetail prints a producer's install detail: as JSON, as YAML
// or, per member, its state and the manifests to apply.
func printInstallDetail(cmd *cobra.Command, v *viper.Viper, output string, in block.InstallDetail) error {
	if blockJSON(v, output) {
		return printJSON(cmd, in)
	}
	w := cmd.OutOrStdout()
	if output == "yaml" {
		raw, _ := json.Marshal(in) // ponytail: strings only, always marshals
		var doc any
		_ = json.Unmarshal(raw, &doc)
		return yaml.NewEncoder(w).Encode(doc)
	}
	_, _ = fmt.Fprintf(w, "# %s %s at the %s level\n", in.Name, in.Version, in.Level)
	for _, c := range in.Clusters {
		_, _ = fmt.Fprintf(w, "# %s: %s %s\n", c.Member, c.State, c.Code)
		if id := c.Identity; id != nil {
			_, _ = fmt.Fprintf(w, "# cloud identity: %s %s %s\n", id.Cloud, id.Source, id.Principal)
		}
		_, _ = fmt.Fprintf(w, "# %s\n", c.Prompt)
		_, _ = fmt.Fprint(w, c.Manifests)
	}
	return nil
}

// printBlockSchema prints a page of field details: as JSON, as YAML or one
// field per paragraph, ending with next, the arguments that read the next
// page, followed by its cursor.
func printBlockSchema(cmd *cobra.Command, v *viper.Viper, output string, page block.SchemaDetail, next string) error {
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
	if f.Owner != "" {
		line = append(line, "set by "+f.Owner)
	}
	if f.Tier != "" {
		line = append(line, "tier "+f.Tier)
	}
	if f.When != "" {
		line = append(line, "when "+f.When)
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
	for _, k := range slices.Sorted(maps.Keys(f.Constraints)) {
		line = append(line, fmt.Sprintf("%s %v", k, f.Constraints[k]))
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
	for _, n := range b.Needs {
		_, _ = fmt.Fprintf(w, "  needs %s at %s\n", n.Offering, n.Path)
	}
	for _, sv := range b.Serves {
		_, _ = fmt.Fprintf(w, "  serves %s (%s %d)\n", sv.Name, cmp.Or(sv.Protocol, "tcp"), sv.Port)
	}
	// the price, as every surface says it (producer.CostSummary's Said and each class's Price), the default last
	envs := slices.Sorted(maps.Keys(b.Cost))
	if i := slices.Index(envs, block.AnyEnvironment); i >= 0 {
		envs = append(slices.Delete(envs, i, i+1), block.AnyEnvironment)
	}
	for _, env := range envs {
		s := b.Cost[env]
		where := "in " + env
		if env == block.AnyEnvironment {
			where = "by default"
		}
		_, _ = fmt.Fprintf(w, "  price %s: %s\n", where, s.Said)
		for _, c := range s.Classes {
			_, _ = fmt.Fprintf(w, "    class %s: %s\n", c.Class, c.Price)
		}
	}
	// R17-30 (RC80): the document itself, so a text get shows what an edit of it must restate (a ladder's environments,
	// offerings, upstreams and gates; a declaration's values), as -o json does; an offering's parameters are --detail schema
	printDoc(w, "values", b.Values)
}

// printDoc prints doc under name as indented YAML; nothing when it is empty.
func printDoc(w io.Writer, name string, doc map[string]any) {
	if len(doc) == 0 {
		return
	}
	out, _ := yaml.Marshal(doc) // ponytail: a decoded JSON document always marshals
	_, _ = fmt.Fprintf(w, "  %s:\n", name)
	for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		_, _ = fmt.Fprintf(w, "    %s\n", l)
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
	var attached, cluster, binding string
	var attach, live bool
	cmd := &cobra.Command{
		Use:   "test <oci://repo:version@digest> | <kind>/<name> | <kind>[/<name>] --intent <digest>",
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

With --attached-policy and --cluster, it checks a producer's cloud policy
instead: the policy you exported, with your own cloud tools, from the identity
the producer runs under on that member, against the least-privilege policy
Pacto generates from the offerings that use it. An action beyond it fails the
check; one it lacks is reported. Pacto never reads your cloud account.

A check that does not run, or cannot be judged on what was read (a signature
nobody verified), keeps the verdict incomplete, never passed. A failed check
exits 1.

--attach signs the report of a published block with your signer and attaches
it to the block's digest as a referrer. An installation that imports the
block shows that verdict beside its own and never uses it.

--live runs a published adapter's live leg with your own kube credentials:
for each class it serves it creates the target composite with the
interface's core values and the platform values of --binding
<offering>@<environment> (or --values <file>), in --namespace, waits for it
to read Ready, checks the connection Secret's key names (never its values),
the status paths and the composed kinds, and deletes it. For a brownfield
adapter it records the hashes of the target XRD and of each class
Composition and the cluster's identity. With --attach the conformance proof
is signed with your signer and attached to the adapter's digest. The
dashboard and the shared HTTP /mcp never run it
(LiveTestNeedsLocalCredentials).

Each composite it creates is in the live test scope: named pacto-live-<class>,
labelled pacto.trianalab.io/live-test and pacto.trianalab.io/expires (an
hour on) and annotated pacto.trianalab.io/live-tester with the username the
cluster knows you by. Under profile platform the chart admits a Pacto
catalog composite in that scope from a person in
crossplane.adapter.liveTestGroups (pacto:live-testers by default), never an
agent, who deletes only their own; anyone else is WrittenOutsideBlock. The
Crossplane provider adapter deletes one the run left behind once it
expires.`,
		Example: `  # Test a published block
  pacto block test oci://ghcr.io/acme/offerings/postgresql:1.0.0@sha256:...

  # Test the newest published version of a block named by kind and name
  pacto block test adapter/acme-xpostgres --registry ghcr.io/acme

  # Test a published offering and start a sandbox instance of it on a Stage
  pacto block test oci://ghcr.io/acme/offerings/postgresql:1.0.0@sha256:... --sandbox --stage team-a/payments-dev --class small

  # Test the plan you reviewed
  pacto block test offering/postgresql --start inferred:ghcr.io/acme/pacto-inferred/xrd/services:g1 --registry ghcr.io/acme/offerings --version 1.0.0 --intent sha256:...

  # Check the policy attached to provider-aws's identity on eu-prod
  pacto block test producer/provider-aws --registry ghcr.io/acme --cluster eu-prod --attached-policy attached.json


  # Test a brownfield adapter on your cluster with the staging platform values and attach its conformance proof
  pacto block test oci://ghcr.io/acme/adapters/acme-xpostgres:0.1.0@sha256:... --live --binding postgresql@staging --registry ghcr.io/acme/offerings --namespace team-shop --attach --sign-key cosign.key

  # Test it and publish the signed verdict for the installations that import it
  pacto block test oci://ghcr.io/acme/offerings/postgresql:1.0.0@sha256:... --attach --sign-key cosign.key`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if attached != "" {
				return testAttachedPolicy(cmd, v, d.blockKernel(svc), a, args, cluster, attached)
			}
			sb, err := blockSandboxOn(cmd, d, opts.Sandbox, stage)
			if err != nil {
				return err
			}
			sb.Class = class
			var rep block.Report
			if planFile == "" && a.req.IntentDigest == "" && len(args) > 0 && len(a.set)+len(a.reset) > 0 {
				return a.testSetPlan(cmd, svc, v, d, args, sb, opts)
			}
			if planFile == "" && a.req.IntentDigest == "" {
				if len(args) == 0 {
					return refusal.New(refusal.ArgumentInvalid, "<ref>", "name the block to test by its pinned reference, or a plan with --intent or --plan")
				}
				var err error
				if opts.Live, err = a.liveTest(live, binding); err != nil {
					return err
				}
				// kind/name tests its newest published version, as pacto block get
				// reads it (R10-31: the help recipe pacto block test adapter/<name>)
				r, err := d.blockKernel(svc).RefOf(cmd.Context(), a.req.Registry, args[0])
				if err != nil {
					return err
				}
				if rep, err = a.testRef(cmd, svc, d, r, opts, attach, sb); err != nil {
					return err
				}
			} else if rep, err = a.testPlanFile(cmd, svc, d, planFile, args, attach, sb, opts); err != nil {
				return err
			}
			return printBlockTest(cmd, v, a.output, rep)
		},
	}
	a.register(cmd.Flags())
	f := cmd.Flags()
	f.Lookup("output").Usage = "output: text or json"
	f.StringVar(&planFile, "plan", "", planFileUsage+", to test its draft")
	f.StringVar(&a.req.IntentDigest, "intent", "", "the intent digest of the plan you reviewed, to test its draft: a plan that moved is refused")
	f.BoolVar(&opts.Sandbox, "sandbox", false, "also start a test instance of the offering that expires on its own, on the Stage --stage names")
	f.StringVar(&stage, "stage", "", "with --sandbox, the Stage <namespace>/<name> the test instance runs on; never a production one")
	f.StringVar(&class, "class", "", "with --sandbox, the class the test instance asks for; needed when the offering declares no default class")
	f.StringVar(&attached, "attached-policy", "", "a producer's cloud policy you exported from its identity, to check against the generated one")
	f.StringVar(&cluster, "cluster", "", "with --attached-policy, the member whose identity the policy is attached to")
	f.BoolVar(&attach, "attach", false, "sign the report with your signer and attach it to the block's digest, for consumers to show beside their own verdict")
	f.BoolVar(&live, "live", false, "run a published adapter's live leg on the cluster your kubeconfig reaches; with --attach, attach its signed conformance proof")
	f.StringVar(&binding, "binding", "", "with --live, the binding <offering>@<environment> whose platform values the live leg provisions with (an offering name reads under --registry)")
	return cmd
}

// testSetPlan tests a change named with --set as the plan pacto block plan
// answers for the same arguments (R14-34, RC95), through the one resolver
// plan and publish read (an adapter's implements pinned to the digest the
// registry holds, NotPublished before the interface is), never the
// published block with the --set ignored.
func (a *blockArgs) testSetPlan(cmd *cobra.Command, svc *app.Service, v *viper.Viper, d deps, args []string, sb app.BlockSandbox, opts block.TestOptions) error {
	p, err := a.publishPlan("", args)
	if err != nil {
		return err
	}
	bc, err := a.caller(cmd, svc, d, p.Change)
	if err != nil {
		return err
	}
	bc.Sandbox = sb
	ctx, k := app.WithBlockCaller(cmd.Context(), bc), d.blockKernel(svc)
	planned, err := k.PlanChange(ctx, p.Change)
	if err != nil {
		return err
	}
	p.IntentDigest = planned.IntentDigest
	return printBlockTest(cmd, v, a.output, k.TestPlan(ctx, p, opts))
}

// testPlanFile tests the draft a reviewed plan (--plan or --intent) would
// publish; only a published block's verdict is attached.
func (a *blockArgs) testPlanFile(cmd *cobra.Command, svc *app.Service, d deps, planFile string, args []string, attach bool, sb app.BlockSandbox, opts block.TestOptions) (block.Report, error) {
	if attach {
		return block.Report{}, refusal.New(refusal.ArgumentInvalid, "--attach", "only a published block's verdict is attached: test it by its pinned reference")
	}
	p, err := a.publishPlan(planFile, args)
	if err != nil {
		return block.Report{}, err
	}
	bc, err := a.caller(cmd, svc, d, p.Change)
	if err != nil {
		return block.Report{}, err
	}
	bc.Sandbox = sb
	return d.blockKernel(svc).TestPlan(app.WithBlockCaller(cmd.Context(), bc), p, opts), nil
}

// liveTest is the live leg --live asks for: the platform values of
// binding, or of --values, in --namespace; nil without --live.
func (a *blockArgs) liveTest(live bool, binding string) (*block.LiveTest, error) {
	switch {
	case !live && binding != "":
		return nil, refusal.New(refusal.ArgumentInvalid, "--binding", "The flag --binding names the platform values of a live leg: add --live")
	case !live:
		return nil, nil
	case binding != "" && a.values != "":
		return nil, refusal.New(refusal.ArgumentInvalid, "--binding", "a live leg takes its platform values from --binding or --values, not both")
	}
	t := &block.LiveTest{Binding: binding, Namespace: a.req.Namespace}
	if a.values != "" {
		if err := readValues(a.values, &t.Values); err != nil {
			return nil, refusal.New(refusal.ArgumentInvalid, "--values", "reading "+a.values+": "+err.Error())
		}
	}
	return t, nil
}

// testAttachedPolicy checks the cloud policy in file, exported from the
// identity the producer args names runs under on cluster, against the one
// the kernel generates: the producer by its pinned reference, or as
// producer/<name> under --registry, its newest version.
func testAttachedPolicy(cmd *cobra.Command, v *viper.Viper, k *block.Kernel, a blockArgs, args []string, cluster, file string) error {
	if len(args) == 0 || cluster == "" {
		return refusal.New(refusal.ArgumentInvalid, "attached-policy", "name the producer (its pinned reference, or producer/<name> with --registry) and the member with --cluster")
	}
	ref := block.ParseRef(args[0])
	if name, ok := strings.CutPrefix(args[0], string(block.KindProducer)+"/"); ok {
		ref = block.Ref{Repo: producer.Repository(a.req.Registry, name)}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return refusal.New(refusal.ArgumentInvalid, "attached-policy", err.Error())
	}
	rep, err := k.TestPolicy(cmd.Context(), ref, cluster, data)
	if err != nil {
		return err
	}
	return printBlockTest(cmd, v, a.output, rep)
}

// blockSandboxOn is where --sandbox lands: the Stage namespace/name stage
// names, through the delivery client of the ambient cluster. With no
// --stage it is none, and the test says no sandbox started and why;
// --stage without --sandbox is refused.
func blockSandboxOn(cmd *cobra.Command, d deps, sandbox bool, stage string) (app.BlockSandbox, error) {
	switch {
	case !sandbox && stage != "":
		return app.BlockSandbox{}, refusal.New(refusal.ArgumentInvalid, "--stage", "The flag --stage names where a sandbox runs: add --sandbox")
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
func (a *blockArgs) testRef(cmd *cobra.Command, svc *app.Service, d deps, r block.Ref, opts block.TestOptions, attach bool, sb app.BlockSandbox) (block.Report, error) {
	facts, err := a.facts(cmd.Context(), svc)
	if err != nil {
		return block.Report{}, err
	}
	bc := app.BlockCaller{Facts: facts, Declare: a.signingReq(cmd, d), Sandbox: sb}
	if opts.Live != nil {
		dyn, err := d.newDynamic()
		if err != nil {
			return block.Report{}, fmt.Errorf("the live leg reads your cluster: %w", err)
		}
		bc.LiveCluster = app.NewKubeLive(dyn)
	}
	// One login signs both the conformance proof and the verdict.
	ctx := app.WithLoginMemo(app.WithBlockCaller(cmd.Context(), bc))
	rep := d.blockKernel(svc).Test(ctx, r, opts)
	if !attach {
		return rep, nil
	}
	if opts.Live != nil && rep.Live != nil && rep.Live.Result == adapterkit.ResultPassed {
		if err := d.attachConformance(svc, ctx, rep); err != nil {
			return rep, err
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "attached the signed conformance proof to %s\n", rep.Ref.String())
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
	failed := testFailure(rep)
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
	printLive(w, rep.Live)
	return failed
}

// testFailure is the first refusal of rep's failed check, refused sandbox
// or failed live leg; nil when none failed.
func testFailure(rep block.Report) error {
	for _, c := range rep.Checks {
		if c.Verdict == block.VerdictFailed {
			return &c.Refusals[0] // a failed check carries its refusals
		}
	}
	if sb := rep.Sandbox; sb != nil && len(sb.Refusals) > 0 {
		return &sb.Refusals[0]
	}
	if lv := rep.Live; lv != nil && len(lv.Refusals) > 0 {
		return &lv.Refusals[0]
	}
	return nil
}

// printLive prints an adapter's live leg: its result and what it verified,
// a brownfield target's hashes, and each refusal.
func printLive(w io.Writer, lv *adapterkit.LiveReport) {
	if lv == nil {
		return
	}
	_, _ = fmt.Fprintf(w, "live: %s\n", lv.Result)
	if len(lv.Verified) > 0 {
		_, _ = fmt.Fprintf(w, "  verified: %s\n", strings.Join(lv.Verified, ", "))
	}
	if bf := lv.Brownfield; bf != nil {
		_, _ = fmt.Fprintf(w, "  brownfield: XRD %s, %d Compositions, cluster %s\n", bf.XRD, len(bf.Compositions), bf.Cluster)
	}
	for _, r := range lv.Refusals {
		_, _ = fmt.Fprintf(w, "  %s %s: %s\n", r.Code, r.Path, r.Message)
	}
}

// blockKindNames is every kind Pacto plans, in block.Kinds order, so each
// help names the same list (flow audit M14).
func blockKindNames() string {
	var names []string
	for _, k := range block.Kinds() {
		names = append(names, string(k.Kind))
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// pendingMatch is a pending draft a listing's --q matches, with the command
// a person accepts it with.
type pendingMatch struct {
	ID            string     `json:"id"`
	Kind          block.Kind `json:"kind"`
	Name          string     `json:"name"`
	AcceptCommand string     `json:"acceptCommand"`
}

// pendingMatching is the pending drafts under q's registry whose name holds
// q's text (blockdraft.Matching), read only when the listing searches; a
// store that cannot be read adds none, as a listing never fails on them.
func pendingMatching(cmd *cobra.Command, q block.ListQuery) []pendingMatch {
	if q.Q == "" || q.Registry == "" || q.Cursor != "" {
		return nil
	}
	s, err := openDrafts(q.Registry)
	var ds []blockdraft.Draft
	if err == nil {
		ds, err = s.List(cmd.Context())
	}
	if err != nil {
		return nil
	}
	var out []pendingMatch
	for _, d := range blockdraft.Matching(ds, q.Q) {
		out = append(out, pendingMatch{ID: d.ID, Kind: d.Kind, Name: d.Name, AcceptCommand: blockdraft.AcceptCommandOf(q.Registry, d, ds)})
	}
	return out
}
