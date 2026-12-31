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
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/door"
	"github.com/trianalab/pacto/v5/pkg/recipe"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// bootstrapPlan is the plan file pacto bootstrap --plan writes and --apply
// runs: the reviewed plan, pinned to its recipe's digest, and the inputs the
// person gave, which --apply plans again from the verified recipe.
type bootstrapPlan struct {
	recipe.Plan
	Given map[string]string `json:"given,omitempty"`
}

// bootstrapArgs are the flags of pacto bootstrap.
type bootstrapArgs struct {
	plan, apply, ref, output string
	where                    string
	budget                   float64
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

With no target, answers "I have nothing yet": for each place to run (laptop,
free-cloud or credits, or the one --where names) under a monthly --budget in
USD (0 when left out), the starting point, the recipe, the monthly estimate,
the risks and the one command to start with. free-cloud lists the hosts that
cost nothing and credits the hosts that cost money, then graduating to a
managed cluster. An unknown cost is a cost, so a target whose estimate
passes the budget, or is unknown, is left out. Each way in names its needs:
the inputs its plan asks for.

With a target and --plan, writes the plan (JSON) and runs nothing: an agent
stops here. The plan ends with the setup check, which prints the
dashboard's address and a sign-in link; --apply prints it again once the
last step is done. --apply prints the plan, verifies the recipe again, and
asks "Create these resources? [y/N]" at a terminal before it runs a step;
with no terminal it is refused (ExecuteNeedsStdio), so only a person
creates resources. A step that fails stops the run, names the steps already
done and the --from that resumes it.

oracle, the free way in, needs --input region= (your home region: Always
Free A1 runs only there) and --input compartment= (a compartment OCID; the
root compartment's is your tenancy OCID). Each step that creates something
first checks it stays inside Always Free. The Always Free Network Load
Balancer is the host's only public entry, on 443, named after its IP
through sslip.io, and admin goes through OCI Bastion; with --input domain=
there is no public entry and people reach it through Cloudflare Tunnel.

Secrets are never inputs: a recipe reads them from the environment when it
runs.`,
		Example: `  # Where can Pacto run for 0 USD a month, and what are the risks?
  pacto bootstrap

  # The ways in on cloud credits, up to 50 USD a month
  pacto bootstrap --where credits --budget 50

  # Plan an installation on Oracle Cloud Always Free: no domain needed
  pacto bootstrap oracle --input region=eu-madrid-1 --input compartment=<ocid> --plan plan.json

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
				return printDoor(cmd, v, read, a)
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
	f.StringVar(&a.where, "where", "", "with no target, where you want to run: laptop, free-cloud or credits (default: each one)")
	f.Float64Var(&a.budget, "budget", 0, "with no target, the monthly budget in USD the ways in must fit")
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
	if (a.where != "" || a.budget != 0) && (target != "" || a.apply != "") {
		return refusal.New(refusal.ArgumentInvalid, "--where", "The flags --where and --budget pick a way in: pass them with no target and no --apply")
	}
	return a.checkRun(target)
}

// checkRun refuses plan and apply flags that do not go together.
func (a bootstrapArgs) checkRun(target string) error {
	switch {
	case a.apply != "" && (target != "" || a.plan != "" || len(a.inputs) > 0 || a.ref != ""):
		return refusal.New(refusal.ArgumentInvalid, "--apply", "The flag --apply runs the plan file as it was written: pass no target, --plan, --input or --recipe beside it")
	case a.apply == "" && a.from != 1:
		return refusal.New(refusal.ArgumentInvalid, "--from", "The flag --from resumes a run: pass it with --apply <file>")
	case target == "" && a.plan != "":
		return refusal.New(refusal.ArgumentInvalid, "--plan", "name the target to plan: "+a.suggest("pacto bootstrap <target> --plan "+a.plan))
	}
	for _, in := range a.inputs {
		if name, _, ok := strings.Cut(in, "="); !ok || name == "" {
			return refusal.New(refusal.ArgumentInvalid, "--input", "The flag --input "+in+" is no name=value")
		}
	}
	return nil
}

// suggest is cmd, a pacto bootstrap command printed for the person to run
// next, with the flags of this invocation the next command reads the same
// way: the trust flags always, and --recipe unless cmd applies a plan file,
// which names its recipe itself. It is the one rule every suggested command
// goes through, so copying one never repeats the refusal the person
// already got past (cold test W14).
func (a bootstrapArgs) suggest(cmd string) string {
	flags := [][2]string{{"--recipe", a.ref}, {"--trust-key", a.run.Key}, {"--trust-publisher", a.run.Publisher}, {"--trust-issuer", a.run.Issuer}, {"--trusted-root", a.trustedRoot}}
	if !strings.HasPrefix(cmd, "pacto bootstrap ") {
		return cmd
	}
	if strings.Contains(cmd, " --apply ") {
		flags = flags[1:]
	}
	for _, f := range flags {
		if f[1] != "" {
			cmd += " " + f[0] + " " + refusal.ShellQuote(f[1])
		}
	}
	return cmd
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
	p, err := recipe.Parse(doc, b.Files[recipe.SchemaFile], given)
	if err != nil {
		return bootstrapPlan{}, err
	}
	pinned := b.Ref
	pinned.Digest = ""
	p.Block, p.Digest = pinned.String(), b.Ref.Digest
	e := door.TargetEstimate(b, target, door.Currency, time.Now())
	p.Estimate = &e
	return bootstrapPlan{Plan: p, Given: given}, nil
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
	next := "write it with --plan plan.json, then run: " + a.suggest("pacto bootstrap --apply plan.json")
	if a.plan != "" {
		next = "plan written to " + a.plan + ". Nothing ran. Review it, then run: " + a.suggest("pacto bootstrap --apply "+a.plan)
	}
	_, _ = fmt.Fprintf(w, "\n%s\n", next)
	return nil
}

// printDoor prints door.Answers for --where and --budget: the ways in,
// the primary first, each with its estimate, risks and command.
func printDoor(cmd *cobra.Command, v *viper.Viper, read func(string) (block.Block, error), a bootstrapArgs) error {
	answers, err := door.Answers(door.Where(a.where), a.budget, door.Currency, func() ([]block.Block, error) {
		b, err := read(a.ref)
		return []block.Block{b}, err
	}, time.Now())
	if err != nil {
		return err
	}
	if blockJSON(v, a.output) {
		return printJSON(cmd, answers)
	}
	w := cmd.OutOrStdout()
	pf := printer(w)
	for _, an := range answers {
		pf("%s, up to %s %s a month:\n", an.Where, strconv.FormatFloat(an.Budget, 'f', -1, 64), an.Currency)
		if len(an.Doors) == 0 {
			pf("  no way in fits this budget: raise --budget\n")
		}
		for _, d := range an.Doors {
			pf("  %s: %s\n", d.Start, a.suggest(d.Primary))
			if d.Recipe != "" {
				pf("    recipe %s\n", d.Recipe)
			}
			if len(d.Needs) > 0 {
				pf("    needs: %s\n", strings.Join(d.Needs, ", "))
			}
			recipe.RenderEstimate(w, "    ", d.Estimate)
			for _, r := range d.Risks {
				pf("    %s\n", r)
			}
		}
		if an.Graduate != "" {
			pf("  then graduate to a managed cluster: %s (its provider prices the cluster)\n", an.Graduate)
		}
		pf("\n")
	}
	pf("The first way in under each is the one to start with.\n")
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
			"an agent writes the plan with --plan and hands it to a person").WithCLI(a.suggest("pacto bootstrap --apply "+a.apply) + " (run by a person, at a terminal)")
	}
	raw, err := os.ReadFile(a.apply)
	var file bootstrapPlan
	if err == nil {
		err = json.Unmarshal(raw, &file)
	}
	if err != nil {
		return refusal.New(refusal.ArgumentInvalid, "--apply", "The file "+a.apply+" is no plan pacto bootstrap --plan wrote: "+err.Error())
	}
	p, err := planBootstrap(read, file.Block+"@"+file.Digest, file.Provider, file.Given)
	if err != nil {
		return err
	}
	if p.Digest != file.Digest || !reflect.DeepEqual(p.Steps, file.Steps) {
		again := a
		again.ref = file.Block + "@" + file.Digest
		return refusal.New(refusal.ArgumentInvalid, "--apply", "The file "+a.apply+" no longer matches the recipe it names: plan again with "+again.suggest("pacto bootstrap "+file.Provider+" --plan "+a.apply))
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
		for _, s := range p.Steps {
			if s.N > done && s.N >= a.from {
				return fmt.Errorf("%w: %s", err, a.suggest("pacto bootstrap --apply "+a.apply+" --from "+strconv.Itoa(s.N)))
			}
		}
		return err
	}
	pf("Done: the recipe ran to step %d.\n", done)
	p.RenderCheck(w)
	return nil
}

// runShell runs one recipe step as a bash script that stops at its first
// failing command.
func runShell(ctx context.Context, shell string, out, errOut io.Writer) error {
	c := exec.CommandContext(ctx, "bash", "-euo", "pipefail", "-c", shell) //nolint:gosec // the step of a signed recipe a person confirmed
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, out, errOut
	return c.Run()
}

// doorRecipes reads the recipe pacto bootstrap runs by default, the one
// the door recommends from on MCP and the dashboard.
// ponytail: read and verified on every call (the bundle store caches the
// blob); keep the verified block for the process if the door gets hot.
func doorRecipes(svc *app.Service, d deps) func(context.Context) ([]block.Block, error) {
	return func(ctx context.Context) ([]block.Block, error) {
		b, err := d.bootstrapRecipe(svc, ctx, "")
		if err != nil {
			return nil, err
		}
		return []block.Block{b}, nil
	}
}
