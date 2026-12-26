package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/trianalab/pacto/v5/internal/app"
)

// TestEveryFlagPlaceholderIsOneWord (unified audit R5-38, RC19): cobra
// prints the backticked text of a flag's usage as its placeholder, so a
// backticked command in a usage line reads as --cause-verdict pacto
// delivery explain ...; every flag of every command shows a one-word
// placeholder.
func TestEveryFlagPlaceholderIsOneWord(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		visit := func(f *pflag.Flag) {
			if name, _ := pflag.UnquoteUsage(f); strings.ContainsAny(name, " -") {
				t.Errorf("%s --%s: placeholder %q is not one word", c.CommandPath(), f.Name, name)
			}
		}
		c.LocalFlags().VisitAll(visit)
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}
