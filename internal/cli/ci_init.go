package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/ci"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// newCIInitCommand builds `pacto ci init [dir]`: write the CI caller that runs
// pacto ci into a repository's working tree.
func newCIInitCommand(v *viper.Viper, b ci.Build) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init [dir]",
		Short: "Write the CI caller that runs pacto ci",
		Long: "Writes the CI caller that runs pacto ci into the repository at dir (default .). " +
			"With a .github folder it writes .github/workflows/pacto.yml, fifteen lines that call trianalab/pacto, pinned by commit: " +
			"a plan job on pull requests that can comment and write a check run, and a publish job on the default branch, " +
			"the only one that can push to the registry and sign. A release of pacto pins the action of its own release; " +
			"any other build pins the action's major tag. " +
			"With .gitlab-ci.yml it adds the trianalab/pacto GitLab template (integrations/gitlab/pacto.yml), pinned the same way, to its include list, " +
			"or moves the pin of the entry already there, a retired pacto-actions one included, and leaves every other byte of the file as it was. " +
			"--platform picks one when the repository has both or neither.\n\n" +
			"pacto ci init writes into the working tree only: you review and commit the file. " +
			"An existing GitHub caller with other content is replaced only with --force. " +
			"With --output-format json, content is the whole file written or to write and lines counts the lines of the caller it adds.\n\n" +
			"To plan a folder named init, run pacto ci ./init.",
		Example: `  # Write the caller for the CI platform this repository uses
  pacto ci init

  # Print the GitHub caller without writing it
  pacto ci init --platform github --dry-run`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			res, err := runCIInit(cmd, dir, b)
			if err != nil {
				return err
			}
			return formatResult(cmd, v.GetString(outputFormatKey), res, func() error { printCIInit(cmd, res, b); return nil }, nil)
		},
	}
	cmd.Flags().String("platform", "", "the CI platform to write the caller for, github or gitlab; default from the .github folder or .gitlab-ci.yml")
	cmd.Flags().Bool("dry-run", false, "print the caller without writing it")
	cmd.Flags().Bool("force", false, "replace a GitHub caller that has other content")
	return cmd
}

// runCIInit runs ci.Init with the command's flags.
func runCIInit(cmd *cobra.Command, dir string, b ci.Build) (*ci.InitResult, error) {
	var o ci.InitOptions
	o.Platform, _ = cmd.Flags().GetString("platform")
	o.DryRun, _ = cmd.Flags().GetBool("dry-run")
	o.Force, _ = cmd.Flags().GetBool("force")
	return ci.Init(dir, o, b)
}

// printCIInit writes what runCIInit did as text.
func printCIInit(cmd *cobra.Command, res *ci.InitResult, b ci.Build) {
	w := cmd.OutOrStdout()
	dry, _ := cmd.Flags().GetBool("dry-run")
	if !res.Written && !dry {
		_, _ = fmt.Fprintf(w, "%s is up to date\n", res.Path)
		return
	}
	if res.Platform == "gitlab" {
		// The rest of the file is the user's own: show only the entry.
		_, entry := ci.Caller("gitlab", b)
		verb := map[bool]string{false: "added", true: "would add"}[dry]
		_, _ = fmt.Fprintf(w, "%s the Pacto GitLab include entry to %s (%s):\n%s", verb, res.Path, words.Count(res.Lines, "line", "lines"), entry)
		return
	}
	verb := map[bool]string{false: "wrote", true: "would write"}[dry]
	_, _ = fmt.Fprintf(w, "%s %s (%s):\n%s", verb, res.Path, words.Count(res.Lines, "line", "lines"), res.Content)
	for _, n := range res.Notes {
		_, _ = fmt.Fprintln(w, n)
	}
}
