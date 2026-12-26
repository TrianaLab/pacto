package cli_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// glossaryRules are the rules of the dashboard's one glossary record
// (kit/vocab.ts BANNED) that the agent surfaces keep too (unified audit
// R14-21, RC42): one name per action, Emergency access never break-glass,
// Take ownership never claiming an external system, gate never release
// check. A wire value is no prose: the operation type
// delivery.pacto.trianalab.io/break-glass, the actor class read as
// "break-glass", an operation type a list or --type names and a fact key
// are left out.
func glossaryRules(t *testing.T, root string) map[string]*regexp.Regexp {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "pkg/dashboard/frontend/src/app/kit/vocab.ts"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*regexp.Regexp{}
	for _, m := range regexp.MustCompile(`\['(break-glass|take-ownership|release-path)', /(.+?)/(i?)\]`).FindAllStringSubmatch(string(raw), -1) {
		flags := ""
		if m[3] == "i" {
			flags = "(?i)"
		}
		out[m[1]] = regexp.MustCompile(flags + m[2])
	}
	if len(out) != 3 {
		t.Fatalf("the glossary's rules moved: %v", out)
	}
	return out
}

var wireValues = strings.NewReplacer("trianalab.io/break-glass", "", `"break-glass"`, "", "--type break-glass", "", "type: break-glass", "", ", break-glass,", ",", "externals.unclaimed", "")

// glossaryMisses are the rules text breaks, by rule name.
func glossaryMisses(rules map[string]*regexp.Regexp, text string) []string {
	text = wireValues.Replace(text)
	var out []string
	for name, re := range rules {
		if m := re.FindString(text); m != "" {
			out = append(out, name+": "+m)
		}
	}
	return out
}

// TestCLIAndRefusalsUseTheGlossary: every command's help (short, long,
// examples and flags) and every refusal's meaning, next step and sentence
// keep the glossary's names, as the dashboard does.
func TestCLIAndRefusalsUseTheGlossary(t *testing.T) {
	rules := glossaryRules(t, "../..")
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		text := c.Short + "\n" + c.Long + "\n" + c.Example
		c.Flags().VisitAll(func(f *pflag.Flag) { text += "\n" + f.Usage })
		for _, m := range glossaryMisses(rules, text) {
			t.Errorf("%s: %s", c.CommandPath(), m)
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"}))
	// the next step the operator chart renders into its admission messages is the chart's wire text, pinned by its own
	// golden render and changed with it (charts/pacto-operator/templates/delivery/_refusal-messages.tpl)
	tpl, err := os.ReadFile("../../integrations/kubernetes/charts/pacto-operator/templates/delivery/_refusal-messages.tpl")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range refusal.Catalog() {
		next := e.Next
		if strings.Contains(string(tpl), `define "pacto-operator.refusal.`+string(e.Code)+`"`) {
			next = ""
		}
		for _, m := range glossaryMisses(rules, e.Meaning+"\n"+next+"\n"+e.Sentence) {
			t.Errorf("refusal %s: %s", e.Code, m)
		}
	}
}
