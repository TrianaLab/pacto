package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/internal/ci"
)

// capabilitiesClient asks the dashboard what it serves; a dashboard the run
// cannot reach answers nothing within the timeout.
var capabilitiesClient = &http.Client{Timeout: 3 * time.Second}

// newCICommentCommand builds `pacto ci comment <plan.json>`: render the pull
// request comment from a plan pacto ci wrote with --output-format json.
func newCICommentCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "comment <plan.json>",
		Short: "Render the pull request comment from a pacto ci plan",
		Long: "Reads the plan pacto ci --output-format json wrote and prints the pull request comment: the verdict, " +
			"who the change affects, an impact diagram, what changed in the contract, readiness and compliance, refusals, " +
			"an agent prompt and links to the dashboard, its Audit log when the dashboard serves one, and the run. It reads only the plan, never the pull request.\n\n" +
			"--mode auto (the default) prints nothing when no contract changed and one line when the change is safe and affects no consumer; " +
			"always prints the whole comment; off prints nothing. Every text a pull request can shape is printed as code, " +
			"and the comment stays under 65 000 characters, dropping detail sections first.\n\n" +
			"--post shows it on the pull request instead of printing it: one sticky comment updated in place on every push, " +
			"inline suggestions on the pacto.yaml lines the pull request changed, a check run named Pacto with an annotation per suggestion " +
			"and refusal, and the step summary. It reads GITHUB_REPOSITORY, GITHUB_EVENT_PATH and GH_TOKEN or GITHUB_TOKEN, " +
			"edits only comments --author wrote, and on a fork pull request writes the summary and workflow-command annotations only. " +
			"An API error is reported and never fails the step: the gate decides the job.",

		Example: `  # Render the comment for a plan
  pacto ci --output-format json > plan.json
  pacto ci comment plan.json --dashboard-url https://pacto.acme.io --commit "$GITHUB_SHA"

  # Post it on the pull request from a GitHub Actions job
  pacto ci comment plan.json --post --path services`,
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
			o.AuditLog = ci.AuditLogServed(cmd.Context(), capabilitiesClient, o.DashboardURL)
			if post, _ := cmd.Flags().GetBool("post"); post {
				return postComment(cmd, &p, o)
			}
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
	cmd.Flags().Bool("post", false, "post the comment, inline suggestions and the Pacto check run to the pull request of the GitHub Actions run")
	cmd.Flags().String("author", ci.DefaultAuthor, "with --post, the login whose comments Pacto updates and deletes")
	cmd.Flags().String("path", "", "with --post, the folder pacto ci ran over, relative to the repository root")
	return cmd
}

// postComment renders p for the run's pull request, writes the step summary
// and posts through the GitHub API; the commit defaults to the pull
// request's head. Only a missing environment fails: the report names every
// API error.
func postComment(cmd *cobra.Command, p *ci.Plan, o ci.CommentOptions) error {
	g, ev, err := ci.GitHubFromEnv(os.Getenv, os.ReadFile)
	if err != nil {
		return fmt.Errorf("--post: %w", err)
	}
	g.Author, _ = cmd.Flags().GetString("author")
	g.Root, _ = cmd.Flags().GetString("path")
	o.Commit = cmp.Or(o.Commit, ev.HeadSHA)
	c := ci.RenderComment(p, o)
	if s := os.Getenv("GITHUB_STEP_SUMMARY"); s != "" {
		warnIf(cmd, "step summary", appendFile(s, c.Summary))
	}
	r := g.Post(cmd.Context(), ev, c, p.Gate)
	out := cmd.OutOrStdout()
	for _, l := range r.Commands {
		_, _ = fmt.Fprintln(out, l)
	}
	for _, l := range r.Done {
		_, _ = fmt.Fprintln(out, "pacto: "+l)
	}
	for _, l := range r.Skipped {
		_, _ = fmt.Fprintln(out, "pacto: skipped "+l)
	}
	return nil
}
