package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// redirectedPlan is a plan saved through a shell redirect, the idiom --out
// replaces.
var redirectedPlan = regexp.MustCompile(`(-o|--output|--output-format) json > \S*plan`)

// TestEveryPlanCommandSavesWithOut (product review #706, M1): every
// command that plans (named plan, or taking --plan as a switch) saves the plan with
// --out, and no help text or refusal step saves one through a shell
// redirect.
func TestEveryPlanCommandSavesWithOut(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			walk(sub)
		}
		if c.Hidden {
			return
		}
		// --plan as a switch plans; --plan <file> reads a saved plan
		p := c.Flags().Lookup("plan")
		if (c.Name() == "plan" || p != nil && p.Value.Type() == "bool") && c.Flags().Lookup("out") == nil {
			t.Errorf("%s plans and takes no --out", c.CommandPath())
		}
		texts := []string{c.Use, c.Short, c.Long, c.Example}
		c.Flags().VisitAll(func(f *pflag.Flag) { texts = append(texts, f.Usage) })
		for _, s := range texts {
			if redirectedPlan.MatchString(s) {
				t.Errorf("%s saves a plan through a redirect: %s", c.CommandPath(), redirectedPlan.FindString(s))
			}
		}
	}
	walk(root)
	for _, e := range refusal.Catalog() {
		if redirectedPlan.MatchString(e.Next) {
			t.Errorf("%s's next step saves a plan through a redirect: %s", e.Code, e.Next)
		}
	}
}

// TestPlanOutWritesTheJSONAnswer: --out holds the plan as --output-format
// json prints it, and the command still prints its text view.
func TestPlanOutWritesTheJSONAnswer(t *testing.T) {
	file := filepath.Join(t.TempDir(), "plan.json")
	cmd := &cobra.Command{Use: "plan"}
	addPlanOut(cmd)
	var errOut strings.Builder
	cmd.SetErr(&errOut)
	if err := cmd.Flags().Set("out", file); err != nil {
		t.Fatal(err)
	}
	if err := writePlanOut(cmd, map[string]int{"rows": 2}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != "{\n  \"rows\": 2\n}\n" || errOut.String() != "wrote "+file+"\n" {
		t.Errorf("wrote %q, said %q", b, errOut.String())
	}
}
