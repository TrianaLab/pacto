package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/recipe"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// recipeSchema is the file of a recipe block that names its inputs.
const recipeSchema = "configuration/extensions.schema.json"

// bootstrapPlan is the plan file pacto bootstrap --plan writes and --apply
// runs: the reviewed plan, pinned to its recipe's digest, and the inputs the
// person gave, which --apply plans again from the verified recipe.
type bootstrapPlan struct {
	recipe.Plan
	Given map[string]string `json:"given,omitempty"`
}

// bootstrapTarget is one target pacto bootstrap lists with no target: a
// setup file of the recipe and its risks.
type bootstrapTarget struct {
	Target string   `json:"target"`
	Risks  []string `json:"risks,omitempty"`
}

// bootstrapArgs are the flags of pacto bootstrap.
type bootstrapArgs struct {
	plan, apply, ref, output string
	from                     int
	inputs                   []string
	run                      app.RunTrust
	trustedRoot              string
}

func newBootstrapCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var a bootstrapArgs
	cmd := &cobra.Command{
		Use:   "bootstrap [target]",
		Short: "Start from nothing: plan, review and run a signed recipe that creates an installation",
		Long: `Takes you from nothing to a Pacto installation. A target is where the
installation runs (generic is a Linux host you already have, or your current
kube context). The steps come from a signed recipe block in the catalog,
which runs each provider's own command line tool: Pacto holds no provider
code.

With no target, lists the recipe's targets and their risks. With a target and
--plan, writes the plan (JSON) and runs nothing: an agent stops here. --apply
prints the plan, verifies the recipe again, and asks "Create these resources?
[y/N]" at a terminal before it runs a step; with no terminal it is refused
(ExecuteNeedsStdio), so only a person creates resources. A step that fails
stops the run, names the steps already done and the --from that resumes it.

Secrets are never inputs: a recipe reads them from the environment when it
runs.`,
		Example: `  # Where can Pacto run, and what are the risks of each target?
  pacto bootstrap

  # Plan an installation on a Linux host you already have
  pacto bootstrap generic --input domain=pacto.example.com --plan plan.json

  # Review the plan and run it
  pacto bootstrap --apply plan.json

  # Resume a run that stopped at step 4
  pacto bootstrap --apply plan.json --from 4`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target := ""
			if len(args) == 1 {
				target = args[0]
			}
			if err := a.check(target); err != nil {
				return err
			}
			bc := app.BlockCaller{RunTrust: a.run}
			bc.Declare.Signing.TrustedRoot = a.trustedRoot
			ctx := app.WithBlockCaller(cmd.Context(), bc)
			read := func(ref string) (block.Block, error) { return d.bootstrapRecipe(svc, ctx, ref) }
			switch {
			case a.apply != "":
				return applyBootstrap(cmd, ctx, d, read, a)
			case target == "":
				return listBootstrapTargets(cmd, v, read, a)
			}
			p, err := planBootstrap(read, a.ref, target, a.given())
			if err != nil {
				return err
			}
			return writeBootstrapPlan(cmd, v, p, a)
		},
	}
	f := cmd.Flags()
	f.StringVar(&a.plan, "plan", "", "write the plan to this file (JSON) and exit; nothing runs")
	f.StringVar(&a.apply, "apply", "", "run the plan in this file, once you confirm at a terminal")
	f.IntVar(&a.from, "from", 1, "with --apply, the step to start from, to resume a run that stopped")
	f.StringArrayVar(&a.inputs, "input", nil, "a recipe input, as name=value (repeatable)")
	f.StringVar(&a.ref, "recipe", "", "the recipe block, as <repository>:<version>@sha256:... (default: the starter catalog's "+app.StarterRecipe+" adapter at this version)")
	f.StringVarP(&a.output, "output", "o", "text", "output: text or json")
	f.StringVar(&a.run.Key, "trust-key", "", "a PEM public key or trust config the recipe is signed with, in place of the Pacto release workflow")
	f.StringVar(&a.run.Publisher, "trust-publisher", "", "a keyless identity the recipe is signed by (default the Pacto release workflow)")
	f.StringVar(&a.run.Issuer, "trust-issuer", "", "the OIDC issuer of --trust-publisher (default GitHub Actions)")
	f.StringVar(&a.trustedRoot, "trusted-root", "", "Sigstore trusted root JSON the recipe's keyless signature is verified with (default: public-good Sigstore)")
	return cmd
}

// check refuses flags that do not go together.
func (a bootstrapArgs) check(target string) error {
	switch {
	case a.apply != "" && (target != "" || a.plan != "" || len(a.inputs) > 0 || a.ref != ""):
		return refusal.New(refusal.ArgumentInvalid, "--apply", "--apply runs the plan file as it was written: pass no target, --plan, --input or --recipe beside it")
	case a.apply == "" && a.from != 1:
		return refusal.New(refusal.ArgumentInvalid, "--from", "--from resumes a run: pass it with --apply <file>")
	case target == "" && a.plan != "":
		return refusal.New(refusal.ArgumentInvalid, "--plan", "name the target to plan: pacto bootstrap <target> --plan "+a.plan)
	}
	for _, in := range a.inputs {
		if name, _, ok := strings.Cut(in, "="); !ok || name == "" {
			return refusal.New(refusal.ArgumentInvalid, "--input", "--input "+in+" is no name=value")
		}
	}
	return nil
}

// given is the --input values by name.
func (a bootstrapArgs) given() map[string]string {
	out := map[string]string{}
	for _, in := range a.inputs {
		name, value, _ := strings.Cut(in, "=")
		out[name] = value
	}
	return out
}

// planBootstrap reads the recipe ref names, verified, and plans target's
// setup steps with the inputs given.
func planBootstrap(read func(string) (block.Block, error), ref, target string, given map[string]string) (bootstrapPlan, error) {
	b, err := read(ref)
	if err != nil {
		return bootstrapPlan{}, err
	}
	doc, err := block.Setup(b, target)
	if err != nil {
		return bootstrapPlan{}, err
	}
	p, err := recipe.Parse(doc, b.Files[recipeSchema], given)
	if err != nil {
		return bootstrapPlan{}, err
	}
	pinned := b.Ref
	pinned.Digest = ""
	p.Block, p.Digest = pinned.String(), b.Ref.Digest
	p.Estimate = targetEstimate(b, target, time.Now())
	return bootstrapPlan{Plan: p, Given: given}, nil
}

// bootstrapCurrency is the currency of the solo profile's budget, the one
// a fresh installation's ceiling is in.
const bootstrapCurrency = "USD"

// targetEstimate is what the host target creates costs a month, by the
// recipe's cost.targets: a recipe that prices nothing, or not target, is
// an unknown cost, never 0.
func targetEstimate(b block.Block, target string, today time.Time) *block.Estimate {
	var cost producer.Cost
	if bind, err := producer.ParseBinding(b.Files[producer.OfferingFile]); err == nil {
		cost.Classes = bind.Cost.Targets
	}
	e := block.EstimateClaims([]block.Claim{{Adapter: b.Name, Class: target, Cost: cost}}, bootstrapCurrency, today)
	return &e
}

// writeBootstrapPlan prints the plan, and writes it to --plan when named.
func writeBootstrapPlan(cmd *cobra.Command, v *viper.Viper, p bootstrapPlan, a bootstrapArgs) error {
	if a.plan != "" {
		raw, _ := json.MarshalIndent(p, "", "  ") // plain data; encoding cannot fail
		if err := os.WriteFile(a.plan, append(raw, '\n'), 0o600); err != nil {
			return err
		}
	}
	if blockJSON(v, a.output) {
		return printJSON(cmd, p)
	}
	w := cmd.OutOrStdout()
	p.Render(w)
	next := "write it with --plan plan.json, then run: pacto bootstrap --apply plan.json"
	if a.plan != "" {
		next = "plan written to " + a.plan + ". Nothing ran. Review it, then run: pacto bootstrap --apply " + a.plan
	}
	_, _ = fmt.Fprintf(w, "\n%s\n", next)
	return nil
}

// listBootstrapTargets prints the recipe's targets and their risks.
func listBootstrapTargets(cmd *cobra.Command, v *viper.Viper, read func(string) (block.Block, error), a bootstrapArgs) error {
	b, err := read(a.ref)
	if err != nil {
		return err
	}
	var targets []bootstrapTarget
	for _, provider := range block.SetupProviders {
		doc, err := block.Setup(b, provider)
		if err != nil {
			continue // the recipe ships no steps for this target
		}
		risks, err := recipe.Risks(doc)
		if err != nil {
			return err
		}
		targets = append(targets, bootstrapTarget{Target: provider, Risks: risks})
	}
	if blockJSON(v, a.output) {
		return printJSON(cmd, targets)
	}
	pf := printer(cmd.OutOrStdout())
	pf("Targets of %s:\n", b.Ref.String())
	for _, t := range targets {
		pf("  %s\n", t.Target)
		for _, r := range t.Risks {
			pf("      %s\n", r)
		}
	}
	pf("\nPlan one with: pacto bootstrap <target> --plan plan.json\n")
	return nil
}

// printer writes formatted text to w, dropping a failed write to the
// person's terminal.
func printer(w io.Writer) func(format string, a ...any) {
	return func(format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
}

// applyBootstrap runs the plan file once a person at a terminal confirms.
// The steps that run are planned again from the recipe, verified at the
// plan's digest, so a plan file edited since it was written is refused.
func applyBootstrap(cmd *cobra.Command, ctx context.Context, d deps, read func(string) (block.Block, error), a bootstrapArgs) error {
	in := cmd.InOrStdin()
	if !readerIsTerminal(in) {
		return refusal.New(refusal.ExecuteNeedsStdio, "--apply", "a plan creates resources only once a person confirms it at a terminal, and this run has none: "+
			"an agent writes the plan with --plan and hands it to a person").WithCLI("pacto bootstrap --apply " + a.apply + " (run by a person, at a terminal)")
	}
	raw, err := os.ReadFile(a.apply)
	var file bootstrapPlan
	if err == nil {
		err = json.Unmarshal(raw, &file)
	}
	if err != nil {
		return refusal.New(refusal.ArgumentInvalid, "--apply", a.apply+" is no plan pacto bootstrap --plan wrote: "+err.Error())
	}
	p, err := planBootstrap(read, file.Block+"@"+file.Digest, file.Provider, file.Given)
	if err != nil {
		return err
	}
	if p.Digest != file.Digest || !reflect.DeepEqual(p.Steps, file.Steps) {
		return refusal.New(refusal.ArgumentInvalid, "--apply", a.apply+" no longer matches the recipe it names: plan again with pacto bootstrap "+file.Provider+" --plan "+a.apply)
	}
	w := cmd.OutOrStdout()
	p.Render(w)
	pf := printer(w)
	pf("\nCreate these resources? [y/N] ")
	line, _ := bufio.NewReader(in).ReadString('\n')
	if !strings.EqualFold(strings.TrimSpace(line), "y") {
		pf("Nothing was created.\n")
		return nil
	}
	r := recipe.Runner{Out: w, Exec: func(ctx context.Context, shell string) error { return d.runShell(ctx, shell, w, cmd.ErrOrStderr()) }}
	done, err := r.Run(ctx, p.Plan, a.from)
	if err != nil {
		return err
	}
	pf("Done: the recipe ran to step %d.\n", done)
	return nil
}

// runShell runs one recipe step as a bash script that stops at its first
// failing command.
func runShell(ctx context.Context, shell string, out, errOut io.Writer) error {
	c := exec.CommandContext(ctx, "bash", "-euo", "pipefail", "-c", shell) //nolint:gosec // the step of a signed recipe a person confirmed
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, out, errOut
	return c.Run()
}
