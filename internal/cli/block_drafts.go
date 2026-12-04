package cli

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/blockdraft"
	draftstore "github.com/trianalab/pacto/v4/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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

// cliPerson names who runs this command for a draft's record: the agent
// PACTO_AGENT names, else the local user. A label only.
func cliPerson() string {
	if agent, _ := pactoAgent(); agent != "" {
		return "agent:" + agent
	}
	return cmp.Or(os.Getenv("USER"), "unknown")
}

func newBlockDraftsCommand(v *viper.Viper) *cobra.Command {
	var registry, output, withdraw string
	cmd := &cobra.Command{
		Use:   "drafts",
		Short: "List the pending agent drafts, or withdraw one",
		Long: `Lists the pending drafts agents planned over HTTP (the dashboard's /mcp or
pacto mcp --transport http), newest first: each unsigned, written by its
author as an agent, never applied. A draft stays pending until a person
publishes it with their own signature (pacto block publish --pending <id>),
its author or a person withdraws it (--withdraw <id>), or it expires.`,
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
				return withdrawDraft(cmd, v, output, s, withdraw)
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

// withdrawDraft withdraws draft id as the person running the command; an
// agent the run is marked for withdraws over MCP, only its own.
func withdrawDraft(cmd *cobra.Command, v *viper.Viper, output string, s *draftstore.Store, id string) error {
	if agent, _ := pactoAgent(); agent != "" {
		return refusal.New(refusal.NotAllowed, "--withdraw", "a person withdraws any draft here, and this run is marked for the agent "+agent+
			": an agent withdraws only its own draft, with pacto_block_withdraw")
	}
	err := s.Close(cmd.Context(), id, blockdraft.StateWithdrawn, cliPerson(), "")
	if blockJSON(v, output) {
		rf, _ := refusal.As(err)
		return printJSONExit(cmd, struct {
			ID        string           `json:"id"`
			Withdrawn bool             `json:"withdrawn"`
			Refusal   *refusal.Refusal `json:"refusal,omitempty"`
		}{id, err == nil, rf}, err)
	}
	if err == nil {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "withdrew %s\n", id)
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
		_, _ = fmt.Fprintf(w, "%s\t%s/%s\tby %s (%s)\texpires %s\n", d.ID, d.Kind, d.Name, d.Author, d.ActorClass, d.ExpiresAt.Format(time.RFC3339))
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
