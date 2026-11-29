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
reviewed and runs a block's conformance suite. pacto declare, pacto accept and
pacto validate call the same kernel.`,
	}
	cmd.AddCommand(newBlockListCommand(svc, v, d), newBlockGetCommand(svc, v, d), newBlockCheckCommand(svc, v),
		newBlockPlanCommand(svc, v, d), newBlockPublishCommand(svc, v, d), newBlockTestCommand(svc, v, d))
	return cmd
}

// blockView is a block as pacto block prints it.
type blockView struct {
	Kind     block.Kind          `json:"kind"`
	Name     string              `json:"name"`
	Ref      string              `json:"ref"`
	Origin   block.Origin        `json:"origin,omitempty"`
	Signer   string              `json:"signer,omitempty"`
	Params   map[string]any      `json:"params,omitempty"`
	Produces []block.Output      `json:"produces,omitempty"`
	Requires []block.Requirement `json:"requires,omitempty"`
	Setup    []string            `json:"setup,omitempty"`
	// InputSchema is the JSON Schema of the values a consumer gives the
	// block, with every sensitive value a Secret reference (pacto block get).
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

// viewOf is b as pacto block prints it.
func viewOf(b block.Block) blockView {
	return blockView{Kind: b.Kind, Name: b.Name, Ref: b.Ref.String(), Origin: b.Provenance.Origin, Signer: b.Provenance.Signer,
		Params: b.Params, Produces: b.Produces, Requires: b.Requires}
}

// blockJSON says the caller asked for JSON, with -o or --output-format.
func blockJSON(v *viper.Viper, output string) bool {
	return output == "json" || v.GetString(outputFormatKey) == "json"
}

func newBlockListCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var q block.ListQuery
	var kind, output string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the blocks a registry's organization index holds, one page at a time",
		Example: `  # The offerings ghcr.io/acme publishes
  pacto block list --registry ghcr.io/acme --kind offering`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			q.Kind = block.Kind(kind)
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
					Blocks  []blockView `json:"blocks"`
					Next    string      `json:"next,omitempty"`
					Partial string      `json:"partial,omitempty"`
				}{views, page.Next, page.Partial})
			}
			w := cmd.OutOrStdout()
			for _, b := range views {
				_, _ = fmt.Fprintf(w, "%s\t%s\t%s\n", b.Kind, b.Name, b.Ref)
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
	f.StringVar(&kind, "kind", "", "list only blocks of this kind (service, offering, golden-path)")
	f.StringVar(&q.Cursor, "cursor", "", "the cursor the previous page printed")
	f.IntVar(&q.Limit, "limit", 0, fmt.Sprintf("the most blocks on one page (at most %d)", block.MaxListPage))
	f.StringVarP(&output, "output", "o", "text", "output: text or json")
	return cmd
}

func newBlockGetCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var output, provider, registry string
	cmd := &cobra.Command{
		Use:   "get <oci://repo:version@digest | kind/name>",
		Short: "Read one published block: its kind, parameters, outputs, requirements and setup steps",
		Example: `  # The setup steps of the dns-record offering on AWS
  pacto block get offering/dns-record --registry ghcr.io/acme --setup aws`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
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
	f.StringVarP(&output, "output", "o", "text", "output: text or json")
	f.StringVar(&provider, "setup", "", "print the block's setup steps for this provider ("+strings.Join(block.SetupProviders, ", ")+")")
	f.StringVar(&registry, "registry", "", "the registry whose organization index a kind/name is looked up in, as host/path")
	return cmd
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
	var output string
	cmd := &cobra.Command{
		Use:   "test <oci://repo:version@digest>",
		Short: "Run a published block's conformance suite",
		Long: `Runs the conformance suite on the block the reference pins: its identity and
signature, a closed and bounded parameter space, tiers, defaults, sensitive
values, outputs and requirements, composition and that the files of the
block's own checks are in the bundle (Pacto never runs them). A check that
does not run, or cannot be judged on what was read (a signature nobody
verified), keeps the verdict incomplete, never passed. A failed check exits 1.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			rep := d.blockKernel(svc).Test(cmd.Context(), block.ParseRef(args[0]))
			var failed error
			for _, c := range rep.Checks {
				if c.Verdict == block.VerdictFailed {
					failed = &c.Refusals[0] // a failed check carries its refusals
					break
				}
			}
			if blockJSON(v, output) {
				return printJSONExit(cmd, rep, failed)
			}
			w := cmd.OutOrStdout()
			_, _ = fmt.Fprintf(w, "%s: %s\n", rep.Ref.String(), rep.Verdict)
			for _, c := range rep.Checks {
				_, _ = fmt.Fprintf(w, "  %2d %-12s %s\n", c.Check, c.Name, c.Verdict)
				for _, r := range c.Refusals {
					_, _ = fmt.Fprintf(w, "     %s %s: %s\n", r.Code, r.Path, r.Message)
				}
			}
			return failed
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "text", "output: text or json")
	return cmd
}
