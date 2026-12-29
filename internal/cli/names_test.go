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
// concept before it ships (product review #706, C1).
func TestEveryCommandIsNamed(t *testing.T) {
	named := glossary.Names(func(r glossary.Row) []string { return r.CLI })
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			if sub.Hidden || sub.Name() == "help" {
				continue
			}
			if path := strings.TrimPrefix(sub.CommandPath(), "pacto "); !named[path] {
				t.Errorf("%q is no glossary row's cli name (pkg/glossary/names.yaml)", path)
			}
			walk(sub)
		}
	}
	walk(cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"}))
}
