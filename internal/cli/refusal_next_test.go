package cli_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/internal/cli"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// nextCommand matches one `pacto ...` command inside a catalog Next text, up
// to the punctuation or joining word that ends it.
var nextCommand = regexp.MustCompile(`pacto [^,;()]*`)

// TestCatalogNextCommandsExist resolves every `pacto` command a catalog
// entry's Next names against the real command tree: the subcommand path
// exists and every --flag it passes is a flag of that command. A Next step
// that names a command Pacto does not have sends a reader nowhere.
func TestCatalogNextCommandsExist(t *testing.T) {
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"})
	for _, e := range refusal.Catalog() {
		for _, m := range nextCommand.FindAllString(e.Next, -1) {
			for _, cmdText := range regexp.MustCompile(` (?:then|or|and) `).Split(m, -1) {
				if !strings.HasPrefix(cmdText, "pacto ") {
					continue
				}
				if err := checkNextCommand(root, cmdText); err != "" {
					t.Errorf("%s: Next %q: %s", e.Code, cmdText, err)
				}
			}
		}
	}
}

func checkNextCommand(root *cobra.Command, text string) string {
	fields := strings.Fields(strings.TrimPrefix(text, "pacto "))
	var words []string
	for _, f := range fields {
		if !regexp.MustCompile(`^[a-z][a-z0-9-]*$`).MatchString(f) {
			break
		}
		words = append(words, f)
	}
	cmd, rest, err := root.Find(words)
	if err != nil {
		return err.Error()
	}
	if len(rest) > 0 && cmd.HasSubCommands() && cmd.Args == nil {
		return "no subcommand " + rest[0] + " under " + cmd.CommandPath()
	}
	for _, f := range fields {
		if !strings.HasPrefix(f, "--") {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(f, "--"), "=")
		if cmd.Flags().Lookup(name) == nil && cmd.InheritedFlags().Lookup(name) == nil {
			return "no flag --" + name + " on " + cmd.CommandPath()
		}
	}
	return ""
}
