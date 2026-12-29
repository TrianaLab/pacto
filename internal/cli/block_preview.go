package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// blockFlowGuide is the plain guidance pacto block plan --help and pacto
// block preview --help share (cold test C11): the three ways to get a
// temporary environment and which fits, the name and registry a plan takes,
// and the chain from a plan to a running change.
var blockFlowGuide = `Temporary environments: there are three ways to get one.
  - pacto block preview --plan (pacto_block_publish with preview over MCP)
    runs planned changes in an environment that ends at --ttl. Use it to
    see a change work before you publish it.
  - An environment the contract declares with lifetime temporary on an
    environment offering (pacto_edit add_environments), planned with
    pacto block plan environment-offering/<name>. Use it when the
    environment belongs to the service, such as one per pull request.
  - pacto block test --sandbox starts a test instance of one offering that
    expires on its own. Use it to try an offering, not a service change.

` + wrapHelp(block.RulePreviewCLI+" "+block.RulePreviewValues+" pacto block get <offering> --detail input_schema lists its parameters.") + `

Name and registry: for kind service the name is the service's bundle
repository (service/oci://host/path), its name under --registry
(service/<name>) or its checkout (service/./dir); with a start it is the
name of the new block. --registry is the registry the block is published
to, as host/path. A new service takes edits once it exists: write its
folder with pacto init <dir> and plan service/./<dir> with --set, or
publish the new service first and plan service/<name>. A preview runs a
revision the registry holds, so a checkout is published before it is
previewed.

` + block.ChangeChain

// previewArgs are pacto block preview's own flags.
type previewArgs struct {
	plans, discard       []string
	pending              []string
	extend               []string
	offering, compatible string
	values, changeSet    string
	onBehalfOf           string
	ttl                  time.Duration
	draft                bool
}

func newBlockPreviewCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var a blockArgs
	var p previewArgs
	cmd := &cobra.Command{
		Use:   "preview",
		Short: "Run reviewed service changes in a temporary environment before they publish",
		Long: `Runs the plans pacto block plan -o json saved (--plan, repeated), each an
edit of a published service or a new service (scratch, workload, external or
golden path), in a temporary environment built from an environment offering:
each change is planned again with the environment added and published,
signed by you, as a prerelease <version>-preview.<id>. The
promoter provisions the environment from that declaration and retires it at
the end of --ttl. The reviewed plans stay as they were: pacto block publish
--plan publishes them unchanged afterwards.

--discard ends a preview early: each revision it published is published
again without the environment.

--extend moves a preview's end to --ttl from now: each revision it published
is published again with the later expires as <version>-preview.<id>.<n>,
which supersedes it, and the environment stays. A later end needs no person.

--draft writes every step as a draft a person accepts, signed by
--sign-key or an ambient OIDC token instead of your login, outside any
checkout, and keeps the preview pending under --registry (pacto block
drafts lists it): nothing provisions until a person runs the one command it
prints, ` + blockdraft.AcceptCommand("<registry>", blockdraft.Draft{ID: "<id>", Preview: "preview-<id>"}) + `
with the preview's flags.

` + blockFlowGuide,
		Example: `  # Preview two reviewed edits on the starter catalog's vcluster for two hours
  pacto block preview --plan payments.json --plan orders.json --registry ghcr.io/acme --ttl 2h --values '{"class":"vcluster-small"}'

  # Read the preview's environment
  pacto fleet get --environment preview-1a2b3c4d

  # Give it two more hours from now
  pacto block preview --extend oci://ghcr.io/acme/payments:1.4.0-preview.1a2b3c4d@sha256:... --ttl 2h

  # Discard it
  pacto block preview --discard oci://ghcr.io/acme/payments:1.4.0-preview.1a2b3c4d.1@sha256:...`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return p.run(cmd, svc, v, d, &a)
		},
	}
	f := cmd.Flags()
	f.StringArrayVar(&p.plans, "plan", nil, planFileUsage+"; repeat it for more")
	f.StringArrayVar(&p.pending, "pending", nil, "the id of a pending preview draft an agent wrote (pacto block drafts), stored under --registry: start it, signed by you; repeat it for more")
	f.StringArrayVar(&p.discard, "discard", nil, "end a preview: a revision it published, oci://repo:version@digest; repeat it for more")
	f.StringArrayVar(&p.extend, "extend", nil, "extend a preview to --ttl from now: a revision it published, oci://repo:version@digest; repeat it for more")
	f.StringVar(&p.offering, "offering", "", "the environment offering, by name in the registry's fleet or as an oci:// reference; vcluster when unset")
	f.StringVar(&p.compatible, "compatibility", "", "with an oci:// --offering, the semver range of its versions the environment accepts")
	f.StringVar(&p.values, "values", "", "the values the environment sets on the offering's parameters, as one JSON object, such as {\"class\":\"vcluster-small\"} for the default vcluster")
	f.DurationVar(&p.ttl, "ttl", block.PreviewDefaultTTL, "how long the preview lives, 15m to 72h; with --extend, from now")
	f.StringVar(&p.changeSet, "change-set", "", "the change set every publish names; a fresh one when unset")
	f.StringVar(&a.req.Registry, "registry", "", "the registry the services are published to, as host/path")
	f.StringVarP(&a.output, "output", "o", "text", "output: text or json")
	trustFileFlag(f, &a.trustFile)
	signerFlags(f, &a.req)
	f.BoolVar(&p.draft, "draft", false, "write each step as a draft a person accepts later, without a person's login: signed only by --sign-key or an ambient OIDC token when one is set")
	f.StringVar(&p.onBehalfOf, "on-behalf-of", "", "with --draft, the person the drafts are written for: required, as pacto block publish --draft requires it")
	return cmd
}

// run starts a preview of the --plan files, or discards the --discard
// revisions, through the kernel, one publish per step.
func (p previewArgs) run(cmd *cobra.Command, svc *app.Service, v *viper.Viper, d deps, a *blockArgs) error {
	if n := min(len(p.plans), 1) + min(len(p.pending), 1) + min(len(p.discard), 1) + min(len(p.extend), 1); n != 1 {
		return refusal.New(refusal.ArgumentInvalid, "--plan", "pass one of the reviewed plans to preview (--plan), the pending preview drafts to start (--pending), the revisions of a preview to discard (--discard) or to extend (--extend)")
	}
	set := cmp.Or(p.changeSet, block.NewChangeSet())
	k := d.blockKernel(svc)
	approval := block.Approval{ChangeSet: set, Agent: p.draft, OnBehalfOf: p.onBehalfOf}
	ctxFor := func(c block.Change) (context.Context, error) {
		bc, err := a.caller(cmd, svc, d, c)
		return app.WithBlockCaller(cmd.Context(), bc), err
	}
	plan := func(c block.Change) (block.Plan, error) {
		ctx, err := ctxFor(c)
		if err != nil {
			return block.Plan{}, err
		}
		return k.PlanChange(ctx, c)
	}
	publish := func(_ int, pl block.Plan) (block.Ref, error) {
		ctx, _ := ctxFor(pl.Change) // plan built the caller of this same change
		r, err := k.Publish(ctx, pl, approval)
		auditChangeSet(ctx, pl, r, approval, err, blockJSON(v, a.output) || v.GetBool("verbose"))
		return r, err
	}
	if len(p.discard) > 0 {
		steps, err := block.DiscardPreview(p.discard, plan, publish)
		if err != nil {
			return err
		}
		return printPublishSet(cmd, v, a.output, set, "", steps, pendingKept{})
	}
	if len(p.extend) > 0 {
		x, err := block.ExtendPreview(p.extend, p.ttl, time.Now(), plan, publish)
		if err != nil {
			return err
		}
		return printPublishSet(cmd, v, a.output, set, x.Expires, x.Steps, pendingKept{})
	}
	reviewed, closeDrafts, err := p.reviewed(cmd.Context(), a)
	if err != nil {
		return err
	}
	if err := block.CheckPreviewable(reviewed); err != nil {
		return err
	}
	ctx, err := ctxFor(reviewed[0].Change)
	if err != nil {
		return err
	}
	o, err := p.environmentOffering(ctx, svc, cmp.Or(reviewed[0].Change.Registry, a.req.Registry))
	if err != nil {
		return err
	}
	registry, flags := cmp.Or(a.req.Registry, reviewed[0].Change.Registry), blockdraft.PreviewFlags(p.offering, p.compatible, o.Values, p.ttl, set)
	pv, err := block.RunPreview(reviewed, o, p.ttl, set, time.Now(), p.heldPlan(plan), publish)
	if held := (*block.HeldForPerson)(nil); errors.As(err, &held) {
		// held for a person as pacto_block_publish holds a preview: the
		// reviewed plans wait as pending preview drafts, nothing is written
		// (unified audit R9-14)
		env := block.PreviewEnvironment(block.PreviewID(reviewed, set))
		return printBlockHeld(cmd, v, a.output, held, p.keptForPerson(cmd.Context(), registry, flags, reviewed, env), "pacto block preview with the same --plan files")
	}
	if err != nil {
		return err
	}
	return printPreview(cmd, v, a.output, pv, p.kept(cmd.Context(), registry, flags, reviewed, pv, closeDrafts))
}

// heldPlan is plan for each step of a --draft preview, holding a step only
// a person publishes before any step is written, as the kernel would at
// its publish (pacto_block_publish holds the preview the same way).
func (p previewArgs) heldPlan(plan func(block.Change) (block.Plan, error)) func(int, block.Change) (block.Plan, error) {
	return func(_ int, c block.Change) (block.Plan, error) {
		pl, err := plan(c)
		if err == nil && p.draft && len(pl.NeedsPerson) > 0 {
			err = &block.HeldForPerson{Plan: pl}
		}
		return pl, err
	}
}

// kept is what stays pending once the preview pv started: nothing when a
// person published it (its drafts close), the --pending drafts again when a
// key or a token drafted it once more, else the reviewed plans as new drafts.
func (p previewArgs) kept(ctx context.Context, registry, flags string, reviewed []block.Plan, pv block.Preview, closeDrafts func(context.Context, block.Preview)) pendingKept {
	if !draftedOnly(pv) {
		closeDrafts(ctx, pv)
		return pendingKept{}
	}
	return p.keptForPerson(ctx, registry, flags, reviewed, pv.Environment)
}

// keptForPerson is what waits for a person when a key or a token drafted,
// or the kernel held, the preview env of reviewed: the --pending drafts
// again, else the reviewed plans as new pending drafts.
func (p previewArgs) keptForPerson(ctx context.Context, registry, flags string, reviewed []block.Plan, env string) pendingKept {
	if len(p.pending) == 0 {
		return keepPending(ctx, registry, reviewed, env, flags, p.onBehalfOf)
	}
	var kept pendingKept
	for _, id := range p.pending {
		kept.Drafts = append(kept.Drafts, blockdraft.Draft{ID: id, Preview: env, PreviewFlags: flags})
	}
	kept.Command = blockdraft.AcceptCommand(registry, kept.Drafts...)
	return kept
}

// reviewed are the reviewed plans to preview: the --plan files, or the
// pending preview drafts --pending names, with what closes those drafts
// once the preview started (nothing for files).
func (p previewArgs) reviewed(ctx context.Context, a *blockArgs) ([]block.Plan, func(context.Context, block.Preview), error) {
	none := func(context.Context, block.Preview) {}
	out := make([]block.Plan, 0, len(p.plans)+len(p.pending))
	for _, f := range p.plans {
		pl, err := a.publishPlan(f, nil)
		if err == nil && pl.IntentDigest == "" {
			err = refusal.New(refusal.ArgumentInvalid, "--plan", "The file "+f+" holds no intent digest: save the plan pacto block plan -o json printed")
		}
		if err != nil {
			return nil, none, err
		}
		out = append(out, pl)
	}
	var store *draftstore.Store
	for _, id := range p.pending {
		pl, s, err := pendingPreview(ctx, a.req.Registry, id)
		if err != nil {
			return nil, none, err
		}
		out, store = append(out, pl), s
	}
	if store == nil {
		return out, none, nil
	}
	return out, func(ctx context.Context, pv block.Preview) {
		for _, id := range p.pending {
			// ponytail: the preview already runs; a draft a failed close leaves pending expires on its own
			_ = store.Close(ctx, id, blockdraft.StatePublished, "the person who started preview "+pv.ID, pv.Environment)
		}
	}, nil
}

// environmentOffering is the offering --offering names: an oci://
// reference as given, else the one named (vcluster when unset) in the
// caller's fleet, read from registry.
func (p previewArgs) environmentOffering(ctx context.Context, svc *app.Service, registry string) (contract.EnvironmentOffering, error) {
	var values map[string]any
	if p.values != "" {
		if err := json.Unmarshal([]byte(p.values), &values); err != nil {
			return contract.EnvironmentOffering{}, refusal.New(refusal.ArgumentInvalid, "--values", "The flag --values takes one JSON object: "+err.Error())
		}
	}
	o := contract.EnvironmentOffering{Ref: p.offering, Compatibility: p.compatible}
	var err error
	if !strings.HasPrefix(p.offering, contract.OCIScheme) {
		o, err = svc.PreviewOffering(ctx, registry, p.offering)
	}
	o.Values = values
	return o, err
}

// draftedOnly reports whether preview pv only drafted its steps: a key,
// an ambient token or --draft signed them.
func draftedOnly(pv block.Preview) bool {
	pv.Steps = block.DraftTagged(pv.Steps, publish.DraftPrefix)
	return pv.DraftedOnly()
}

// printPreview prints a preview: its environment, its end and each step,
// and fails when a step failed.
func printPreview(cmd *cobra.Command, v *viper.Viper, output string, pv block.Preview, kept pendingKept) error {
	var err error
	pv.Steps = block.DraftTagged(pv.Steps, publish.DraftPrefix)
	if i := slices.IndexFunc(pv.Steps, func(s block.PublishStep) bool { return s.Status == block.StepFailed }); i >= 0 {
		err = errors.New(block.FailedStepNext(pv.Steps, i, "--discard", "preview again"))
	}
	pv = pv.AsAnswered()
	if blockJSON(v, output) {
		return printJSONExit(cmd, struct {
			block.Preview
			Pending  []string `json:"pending,omitempty"`
			Accept   string   `json:"acceptCommand,omitempty"`
			Unstored string   `json:"pendingUnstored,omitempty"`
		}{pv, kept.ids(), kept.Command, kept.Unstored}, err)
	}
	w := cmd.OutOrStdout()
	if pv.DraftedOnly() {
		_, _ = fmt.Fprintf(w, "preview %s: environment %s, change set %s\n", pv.ID, pv.Environment, pv.ChangeSet)
	} else {
		_, _ = fmt.Fprintf(w, "preview %s: environment %s until %s, change set %s\n", pv.ID, pv.Environment, pv.Expires, pv.ChangeSet)
	}
	for i, s := range pv.Steps {
		_, _ = fmt.Fprintf(w, "%d %s %s/%s %s\n", i, s.Status, s.Kind, s.Name, cmp.Or(s.Ref, s.Error))
	}
	if pv.DraftedOnly() {
		_, _ = fmt.Fprintf(w, "%s\n%s\n", block.DraftedPreviewNote(pv), kept.next("pacto block preview with the same --plan files"))
		return err
	}
	_, _ = fmt.Fprintf(w, "read it with: pacto fleet get --environment %s\n", pv.Environment)
	return err
}

// wrapHelp is text wrapped at 76 columns, as the help's own paragraphs
// are, so a rule shared with the MCP tools (block.Rule*) reads as one.
// ponytail: a word longer than a line stays whole.
func wrapHelp(text string) string {
	var lines, words []string
	for _, w := range strings.Fields(text) {
		// A quoted value, such as a cron schedule, stays on one line.
		if n := len(words); n > 0 && strings.Count(words[n-1], `"`)%2 == 1 {
			words[n-1] += " " + w
			continue
		}
		words = append(words, w)
	}
	line := ""
	for _, w := range words {
		if line != "" && len(line)+1+len(w) > 76 {
			lines, line = append(lines, line), ""
		}
		line = strings.TrimSpace(line + " " + w)
	}
	return strings.Join(append(lines, line), "\n")
}
