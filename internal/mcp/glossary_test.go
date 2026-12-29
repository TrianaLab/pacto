package mcp

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/glossary"
)

// TestToolsUseTheGlossary (unified audit R14-21, RC42): every tool of
// every server variant says its description and its arguments in the
// glossary's names (pkg/glossary, the words the dashboard's copy checks hold too): Emergency access
// never break-glass, Take ownership never claiming an external system,
// gate never release check, as pacto's help and refusals do
// (internal/cli TestCLIAndRefusalsUseTheGlossary). A wire value (the
// operation type, the actor class read as "break-glass") is no prose.
func TestToolsUseTheGlossary(t *testing.T) {
	rules := map[string]*regexp.Regexp{}
	for _, r := range glossary.Rows() {
		for _, w := range r.Retired {
			if slices.Contains([]string{"break-glass", "take-ownership", "release-path", "release-check"}, w.ID) {
				rules[w.ID] = w.Regexp()
			}
		}
	}
	if len(rules) != 4 {
		t.Fatalf("the glossary's rules moved: %v", rules)
	}
	wire := strings.NewReplacer("trianalab.io/break-glass", "", `\"break-glass\"`, "", `"break-glass"`, "", "type: break-glass", "", ", break-glass,", ",", "externals.unclaimed", "")
	for variant, build := range serverVariants(t) {
		for name, tl := range listTools(t, build()) {
			schema, _ := json.Marshal(tl.InputSchema)
			text := wire.Replace(tl.Description + "\n" + string(schema))
			for rule, re := range rules {
				if m := re.FindString(text); m != "" {
					t.Errorf("%s %s: %s: %q", variant, name, rule, m)
				}
			}
		}
	}
}
