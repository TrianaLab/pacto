package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// errPendingAndDraft refuses publishing a pending draft as another draft:
// a person publishes it with their own signature.
var errPendingAndDraft = refusal.New(refusal.ArgumentInvalid, "--pending", "a pending draft is published with your own signature: drop --draft")

// openDrafts opens the drafts repository under registry with this
// machine's registry credentials.
func openDrafts(registry string) (*draftstore.Store, error) {
	if registry == "" {
		return nil, refusal.New(refusal.ArgumentInvalid, "--registry", "name the registry the drafts are stored under, as host/path")
	}
	return draftstore.Open(registry, oci.NewKeychain(oci.EnvCredentialOptions()), oci.EnvInsecureRegistries())
}

// draftCaller is who runs a withdraw (app.CLIWriteIdentity): who the
// apiserver says through the kubeconfig (a SelfSubjectReview), an agent
// when the delivery identity policy classes them so or PACTO_AGENT marks
// the run; with no cluster to say it, the local caller, the author every
// local draft records, as a stdio MCP server names its caller (unified
// audit R13-35, RC89).
func draftCaller(cmd *cobra.Command, d deps) app.WriteIdentity {
	c, _, err := deliveryClient(cmd, d)
	var who delivery.Caller
	if err == nil {
		who, err = c.WhoAmI(cmd.Context())
	}
	agent, _ := pactoAgent()
	return app.CLIWriteIdentity(who.User, who.Class == delivery.ClassAgent, err, agent)
}

func newBlockDraftsCommand(v *viper.Viper, d deps) *cobra.Command {
	var registry, output, withdraw string
	cmd := &cobra.Command{
		Use:   "drafts",
		Short: "List the pending agent drafts, or withdraw one",
		Long: `Lists the pending drafts agents wrote (the dashboard's /mcp, pacto mcp
--transport http with --drafts-registry, pacto mcp --registry over stdio,
or pacto block publish and preview --draft), newest first: each unsigned,
written by its author as an agent, never applied, and each naming the one
command a person accepts it with (accept): ` + blockdraft.AcceptCommand("<registry>", blockdraft.Draft{ID: "<id>"}) + `,
or for a preview ` + blockdraft.AcceptCommand("<registry>", blockdraft.Draft{ID: "<id>", Preview: "preview-<id>"}) + `
with the preview's own flags. A draft stays pending until a person accepts
it, signed as them, its author or a person withdraws it (--withdraw <id>),
or it expires.

A withdraw records who you are as the apiserver says it through your
kubeconfig: a person withdraws any draft, and an agent (classed so by the
delivery identity policy, or a run PACTO_AGENT marks) only its own. With no
cluster to say it you are the local caller, the author your own --draft
records, and withdraw only your own drafts, as pacto_block_withdraw does.`,
		Example: `  # List the pending drafts
  pacto block drafts --registry ghcr.io/acme

  # Withdraw one
  pacto block drafts --registry ghcr.io/acme --withdraw 1765447200-0123456789abcdef`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := openDrafts(registry)
			if err != nil {
				return err
			}
			if withdraw != "" {
				return withdrawDraft(cmd, v, d, output, s, withdraw)
			}
			ds, err := s.List(cmd.Context())
			if err != nil {
				return err
			}
			return printDrafts(cmd, v, output, registry, s.Repository, ds)
		},
	}
	f := cmd.Flags()
	f.StringVar(&registry, "registry", "", "the registry the drafts are stored under, as host/path")
	f.StringVar(&withdraw, "withdraw", "", "withdraw this pending draft, so no person publishes it")
	f.StringVarP(&output, "output", "o", "", "output format: json")
	return readsSourceWhen(cmd, sourceCluster) // who withdraws: the cluster says it when there is one
}

// withdrawDraft withdraws draft id as the caller the apiserver names: a
// person withdraws any draft, an agent only its own.
func withdrawDraft(cmd *cobra.Command, v *viper.Viper, d deps, output string, s *draftstore.Store, id string) error {
	caller := draftCaller(cmd, d)
	who := caller.User
	dr, err := s.Get(cmd.Context(), id)
	if err == nil {
		err = caller.MayWithdraw(dr) // the one rule pacto_block_withdraw reads too
	}
	if r, ok := refusal.As(err); ok && r.Path == "id" {
		r.Path = "--withdraw"
	}
	if err == nil {
		err = s.Close(cmd.Context(), id, blockdraft.StateWithdrawn, who, "")
	}
	if blockJSON(v, output) {
		rf, _ := refusal.As(err)
		return printJSONExit(cmd, struct {
			ID        string           `json:"id"`
			Withdrawn bool             `json:"withdrawn"`
			By        string           `json:"by,omitempty"`
			Refusal   *refusal.Refusal `json:"refusal,omitempty"`
		}{id, err == nil, who, rf}, err)
	}
	if err == nil {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "withdrew %s as %s\n", id, who)
	}
	return err
}

// printDrafts prints the pending drafts of repo, stored under registry,
// each with the one command a person accepts it with
// (blockdraft.AcceptCommand): a preview's drafts start together.
func printDrafts(cmd *cobra.Command, v *viper.Viper, output, registry, repo string, ds []blockdraft.Draft) error {
	type row struct {
		blockdraft.Draft
		AcceptCommand string `json:"acceptCommand"`
	}
	rows := make([]row, len(ds))
	for i, d := range ds {
		rows[i] = row{d, blockdraft.AcceptCommandOf(registry, d, ds)}
	}
	if blockJSON(v, output) {
		return printJSON(cmd, struct {
			Repository string    `json:"repository"`
			AsOf       time.Time `json:"asOf"`
			Drafts     []row     `json:"drafts"`
		}{repo, time.Now().UTC(), rows})
	}
	w := cmd.OutOrStdout()
	if len(ds) == 0 {
		_, _ = fmt.Fprintf(w, "no pending drafts in %s\n", repo)
		return nil
	}
	for _, r := range rows {
		what := string(r.Kind) + "/" + r.Name
		if r.Preview != "" {
			what += " (preview " + r.Preview + ")"
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\tby %s\texpires %s\n  accept: %s\n", r.ID, what, blockdraft.Byline(r.Draft), r.ExpiresAt.Format(time.RFC3339), r.AcceptCommand)
	}
	return nil
}

// pendingKept is what an agent's draft write kept in the pending-draft
// store: the drafts and the one command a person accepts them with
// (blockdraft.AcceptCommand), or why none was kept (Unstored).
type pendingKept struct {
	Drafts   []blockdraft.Draft
	Command  string
	Unstored string
}

// keepPending keeps plans ps, which an agent's write (--draft) drafted, as
// pending drafts under registry, the same store pacto mcp keeps its drafts
// in (cold test r17 C21): pacto block drafts lists them, --withdraw removes
// them and each names its one accept command. preview and flags make them
// the drafts of that preview (blockdraft.PreviewFlags), written for the
// person onBehalfOf (R14-32, RC89). A store that cannot keep them says why
// and keeps none.
func keepPending(ctx context.Context, registry string, ps []block.Plan, preview, flags, onBehalfOf string) pendingKept {
	s, err := openDrafts(registry)
	if err != nil {
		return pendingKept{Unstored: err.Error()}
	}
	agent, _ := pactoAgent()
	ds := make([]blockdraft.Draft, 0, len(ps))
	for _, p := range ps {
		d, err := s.Put(ctx, blockdraft.Draft{Kind: p.Kind, Name: p.Name, Change: p.Change, IntentDigest: p.IntentDigest,
			Author: app.LocalAuthor(agent), AuthorSource: app.IdentityLocal, ActorClass: pactomcp.ActorAgent, OnBehalfOf: onBehalfOf, Preview: preview, PreviewFlags: flags})
		if err != nil {
			return pendingKept{Unstored: err.Error()}
		}
		ds = append(ds, d)
	}
	return pendingKept{Drafts: ds, Command: blockdraft.AcceptCommand(registry, ds...)}
}

// ids are the ids of the drafts k kept.
func (k pendingKept) ids() []string {
	out := make([]string, len(k.Drafts))
	for i, d := range k.Drafts {
		out[i] = d.ID
	}
	return out
}

// next is the line a draft write prints after what it wrote: the command
// that accepts the kept drafts, else the plan files and why none was kept.
func (k pendingKept) next(files string) string {
	if k.Command != "" {
		return "kept pending as " + strings.Join(k.ids(), ", ") + " (pacto block drafts lists it)\n  Next: a person runs " + k.Command
	}
	why := ""
	if k.Unstored != "" {
		why = " (not kept as a pending draft: " + k.Unstored + ")"
	}
	return "  Next: a person runs the same plan signed as them: " + files + why
}

// pendingPlan is the plan of the pending draft id stored under registry,
// as the agent planned it: publish plans it again and refuses one that
// moved.
func pendingPlan(ctx context.Context, registry, id string) (block.Plan, *draftstore.Store, error) {
	s, err := openDrafts(registry)
	if err != nil {
		return block.Plan{}, nil, err
	}
	d, err := s.Get(ctx, id)
	if err == nil && d.Preview != "" {
		// A preview draft starts with pacto block preview, never publish
		// (cold test r18 R18-7): the next step is its own accept command.
		all, _ := s.List(ctx)
		accept := blockdraft.AcceptCommandOf(registry, d, all)
		err = refusal.New(refusal.ArgumentInvalid, "--pending", id+" is a preview draft: a person starts it with pacto block preview --pending, not publish").WithCLI(accept)
	}
	return block.Plan{Kind: d.Kind, Name: d.Name, Change: d.Change, IntentDigest: d.IntentDigest}, s, err
}

// pendingPreview is the reviewed plan of the pending preview draft id,
// with what pendingPlan answers; a draft of no preview is refused, since a
// person publishes it (pacto block publish --pending).
func pendingPreview(ctx context.Context, registry, id string) (block.Plan, *draftstore.Store, error) {
	s, err := openDrafts(registry)
	if err != nil {
		return block.Plan{}, nil, err
	}
	d, err := s.Get(ctx, id)
	if err == nil && d.Preview == "" {
		err = refusal.New(refusal.ArgumentInvalid, "--pending", id+" is a draft a person publishes, not a preview").WithCLI(blockdraft.AcceptCommand(registry, d))
	}
	return block.Plan{Kind: d.Kind, Name: d.Name, Change: d.Change, IntentDigest: d.IntentDigest}, s, err
}
