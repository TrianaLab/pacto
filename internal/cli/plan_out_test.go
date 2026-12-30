package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// redirectedJSON is JSON saved through a shell redirect, the idiom --out
// replaces for a plan.
var redirectedJSON = regexp.MustCompile(`(-o|--output|--output-format) json >`)

// plans is a command that plans: named plan, or taking --plan as a switch
// (--plan <file> reads a saved plan).
func plans(c *cobra.Command) bool {
	p := c.Flags().Lookup("plan")
	return c.Name() == "plan" || p != nil && p.Value.Type() == "bool"
}

// savesPlan is a command whose --out saves the plan it prints: the one
// usage addPlanOut registers, which a command may extend.
func savesPlan(c *cobra.Command) bool {
	f := c.Flags().Lookup("out")
	return f != nil && strings.Contains(f.Usage, planOutUsage)
}

// TestEveryPlanCommandSavesWithOut (product review #706, M1): every
// command that plans saves the plan with --out (planOutUsage, not another
// --out of the same name), and no planning command's help text or plan
// refusal step saves one through a shell redirect.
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
		if !plans(c) {
			return
		}
		if !savesPlan(c) {
			t.Errorf("%s plans and takes no --out that saves the plan (planOutUsage)", c.CommandPath())
		}
		texts := []string{c.Use, c.Short, c.Long, c.Example}
		c.Flags().VisitAll(func(f *pflag.Flag) { texts = append(texts, f.Usage) })
		for _, s := range texts {
			if redirectedJSON.MatchString(s) {
				t.Errorf("%s saves a plan through a redirect: %s", c.CommandPath(), redirectedJSON.FindString(s))
			}
		}
	}
	walk(root)
	for _, e := range refusal.Catalog() {
		if strings.Contains(e.Next, "plan") && redirectedJSON.MatchString(e.Next) {
			t.Errorf("%s's next step saves a plan through a redirect: %s", e.Code, e.Next)
		}
	}
}

// planFixtures run every command addPlanOut covers over a fixture: its
// deps and its arguments, the --out file added by the test.
func planFixtures(t *testing.T) map[string]func() (deps, []string) {
	var got app.PublishOptions
	return map[string]func() (deps, []string){
		"pacto ci": func() (deps, []string) {
			return defaultDeps(), []string{"ci", ciRepo(t), "--registry", "127.0.0.1:1/acme"}
		},
		"pacto publish": func() (deps, []string) {
			return publishDeps(&publish.Result{Plan: publishPlan(true)}, nil, &got), []string{"publish", "--plan", "--revision", "r", "-p", "svc"}
		},
		"pacto delivery plan": func() (deps, []string) {
			return deliveryDeps("alice", nil), []string{"delivery", "plan", "-n", "prod", "--stage", "payments-prod", "--to", cliB}
		},
		"pacto delivery undo": func() (deps, []string) {
			return deliveryDeps("alice", nil), []string{"delivery", "undo", "-n", "prod", "held"}
		},
		"pacto block plan": func() (deps, []string) {
			noKube(t)
			return (&blockWorld{}).deps(), []string{"block", "plan", "offering/pg", "--start", "inferred:r/x:1"}
		},
		"pacto init": func() (deps, []string) {
			return defaultDeps(), []string{"init", t.TempDir(), "--plan", "--owner", "billing"}
		},
	}
}

// TestEveryPlanPrintsChanges (product review #706, M1): every command that
// saves a plan with --out, run over a fixture, prints a changes: line in
// text and writes the plan it printed as JSON to the --out file.
func TestEveryPlanPrintsChanges(t *testing.T) {
	ciEnvOff(t)
	statsOff(t)
	fixtures := planFixtures(t)
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			walk(sub)
		}
		if !savesPlan(c) {
			return
		}
		fixture, ok := fixtures[c.CommandPath()]
		if !ok {
			t.Errorf("%s saves a plan with --out and has no fixture in planFixtures", c.CommandPath())
			return
		}
		delete(fixtures, c.CommandPath())
		d, args := fixture()
		file := filepath.Join(t.TempDir(), "plan.json")
		out, _, _ := runRoot(t, d, nil, append(args, "--out", file)...)
		if !strings.Contains(out, "changes: ") {
			t.Errorf("%s prints no changes: line:\n%s", c.CommandPath(), out)
		}
		var saved map[string]any
		if b, err := os.ReadFile(file); err != nil || json.Unmarshal(b, &saved) != nil || len(saved) == 0 {
			t.Errorf("%s --out wrote no plan: %v %q", c.CommandPath(), err, b)
		}
	}
	walk(root)
	for path := range fixtures {
		t.Errorf("planFixtures names %s, which takes no --out", path)
	}
}

// TestPlanChangesSayNone: a plan that changes nothing says so.
func TestPlanChangesSayNone(t *testing.T) {
	var b strings.Builder
	printPlanChanges(&b, versionChange("version", "1.0.0", "1.0.0"))
	printPlanChanges(&b, versionChange("version", "", "1.0.0"))
	if b.String() != "changes: none\nchanges: version: (not set) -> 1.0.0\n" {
		t.Errorf("%q", b.String())
	}
}
