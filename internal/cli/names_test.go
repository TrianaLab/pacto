package cli_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/pkg/glossary"
)

// TestEveryCommandIsNamed: every command a person can see is some glossary
// row's cli name (pkg/glossary/names.yaml), so a new command names its
// concept before it ships (product review #706, C1), and every row's cli name
// is a command a person can see, so a rename or a merge that hides the old
// name takes it out of its row (and out of its owed entry, pkg/glossary
// TestOwedNamesAreTheRowsOwn).
func TestEveryCommandIsNamed(t *testing.T) {
	named := glossary.Names(func(r glossary.Row) []string { return r.CLI })
	seen := map[string]bool{}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			if sub.Hidden || sub.Name() == "help" {
				continue
			}
			path := strings.TrimPrefix(sub.CommandPath(), "pacto ")
			seen[path] = true
			if !named[path] {
				t.Errorf("%q is no glossary row's cli name (pkg/glossary/names.yaml)", path)
			}
			walk(sub)
		}
	}
	walk(cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"}))
	for n := range named {
		if !seen[n] {
			t.Errorf("glossary cli name %q is no command a person can see: delete it from its row (pkg/glossary/names.yaml)", n)
		}
	}
}
