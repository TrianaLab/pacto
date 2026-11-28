package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/internal/ci"
)

// newCICommentCommand builds `pacto ci comment <plan.json>`: render the pull
// request comment from a plan pacto ci wrote with --output-format json.
func newCICommentCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "comment <plan.json>",
		Short: "Render the pull request comment from a pacto ci plan",
		Long: "Reads the plan pacto ci --output-format json wrote and prints the pull request comment: the verdict, " +
			"who the change affects, an impact diagram, what changed in the contract, readiness and compliance, refusals, " +
			"an agent prompt and links to the dashboard and the run. It reads only the plan, never the pull request.\n\n" +
			"--mode auto (the default) prints nothing when no contract changed and one line when the change is safe and affects no consumer; " +
			"always prints the whole comment; off prints nothing. Every text a pull request can shape is printed as code, " +
			"and the comment stays under 65 000 characters, dropping detail sections first.",
		Example: `  # Render the comment for a plan
  pacto ci --output-format json > plan.json
  pacto ci comment plan.json --dashboard-url https://pacto.acme.io --commit "$GITHUB_SHA"`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mode, _ := cmd.Flags().GetString("mode")
			if !slices.Contains(ci.CommentModes, mode) {
				return fmt.Errorf("--mode %s: want %s", mode, strings.Join(ci.CommentModes, ", "))
			}
			data, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			var p ci.Plan
			if err := json.Unmarshal(data, &p); err != nil {
				return fmt.Errorf("%s: not a pacto ci plan: %w", args[0], err)
			}
			o := ci.CommentOptions{Mode: mode}
			o.DashboardURL, _ = cmd.Flags().GetString("dashboard-url")
			o.Commit, _ = cmd.Flags().GetString("commit")
			o.RunURL, _ = cmd.Flags().GetString("run-url")
			if c := ci.RenderComment(&p, o); !c.Quiet {
				_, _ = fmt.Fprint(cmd.OutOrStdout(), c.Body)
			}
			return nil
		},
	}
	cmd.Flags().String("mode", ci.CommentAuto, "how much to print: auto, always or off")
	cmd.Flags().String("dashboard-url", "", "the Pacto dashboard URL the comment links to and the agent prompt connects to over MCP")
	cmd.Flags().String("commit", "", "the commit the plan checked, printed as its first 7 characters")
	cmd.Flags().String("run-url", "", "the CI run that holds the plan artifact")
	return cmd
}
