package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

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

// draftCaller is who runs a withdraw, as the apiserver says through the
// kubeconfig (a SelfSubjectReview), and whether they withdraw as an agent:
// the delivery identity policy classes them so, or PACTO_AGENT marks the
// run. With no cluster to say it the withdraw is refused: a draft's record
// names a verified identity, never $USER.
func draftCaller(cmd *cobra.Command, d deps) (string, bool, error) {
	c, _, err := deliveryClient(cmd, d)
	var who delivery.Caller
	if err == nil {
		who, err = c.WhoAmI(cmd.Context())
	}
	if err != nil {
		return "", false, refusal.New(refusal.NotAllowed, "--withdraw", "a withdraw records who you are as the apiserver says it through your kubeconfig, and it could not: "+err.Error()).
			WithCLI("kubectl auth whoami")
	}
	agent, _ := pactoAgent()
	return who.User, who.Class == delivery.ClassAgent || agent != "", nil
}

func newBlockDraftsCommand(v *viper.Viper, d deps) *cobra.Command {
	var registry, output, withdraw string
	cmd := &cobra.Command{
		Use:   "drafts",
		Short: "List the pending agent drafts, or withdraw one",
		Long: `Lists the pending drafts agents wrote (the dashboard's /mcp, pacto mcp
--transport http with --drafts-registry, or pacto mcp --registry over stdio),
newest first: each unsigned, written by its author as an agent, never
applied. A draft stays pending until a person publishes it with their own
signature (pacto block publish --pending <id>, or pacto block preview
--pending <id> for a preview), its author or a person withdraws it
(--withdraw <id>), or it expires.

A withdraw records who you are as the apiserver says it through your
kubeconfig, never a local user name: a person withdraws any draft, and an
agent (classed so by the delivery identity policy, or a run PACTO_AGENT
marks) only its own.`,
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
			return printDrafts(cmd, v, output, s.Repository, ds)
		},
	}
	f := cmd.Flags()
	f.StringVar(&registry, "registry", "", "the registry the drafts are stored under, as host/path")
	f.StringVar(&withdraw, "withdraw", "", "withdraw this pending draft, so no person publishes it")
	f.StringVarP(&output, "output", "o", "", "output format: json")
	return cmd
}

// withdrawDraft withdraws draft id as the caller the apiserver names: a
// person withdraws any draft, an agent only its own.
func withdrawDraft(cmd *cobra.Command, v *viper.Viper, d deps, output string, s *draftstore.Store, id string) error {
	who, agent, err := draftCaller(cmd, d)
	if err == nil && agent {
		var dr blockdraft.Draft
		if dr, err = s.Get(cmd.Context(), id); err == nil && dr.Author != who {
			err = refusal.New(refusal.NotAllowed, "--withdraw", "an agent withdraws only its own draft, and "+id+" is "+dr.Author+"'s, not "+who+"'s: a person withdraws it")
		}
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

// printDrafts prints the pending drafts of repo.
func printDrafts(cmd *cobra.Command, v *viper.Viper, output, repo string, ds []blockdraft.Draft) error {
	if blockJSON(v, output) {
		return printJSON(cmd, struct {
			Repository string             `json:"repository"`
			AsOf       time.Time          `json:"asOf"`
			Drafts     []blockdraft.Draft `json:"drafts"`
		}{repo, time.Now().UTC(), append([]blockdraft.Draft{}, ds...)})
	}
	w := cmd.OutOrStdout()
	if len(ds) == 0 {
		_, _ = fmt.Fprintf(w, "no pending drafts in %s\n", repo)
		return nil
	}
	for _, d := range ds {
		what := string(d.Kind) + "/" + d.Name
		if d.Preview != "" {
			what += " (preview " + d.Preview + ": pacto block preview --pending " + d.ID + ")"
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\tby %s (%s)\texpires %s\n", d.ID, what, d.Author, d.ActorClass, d.ExpiresAt.Format(time.RFC3339))
	}
	return nil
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
		err = refusal.New(refusal.ArgumentInvalid, "--pending", id+" is a draft a person publishes, not a preview: pacto block publish --pending "+id+" --registry "+registry)
	}
	return block.Plan{Kind: d.Kind, Name: d.Name, Change: d.Change, IntentDigest: d.IntentDigest}, s, err
}
