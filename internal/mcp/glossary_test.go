package mcp

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestToolsUseTheGlossary (unified audit R14-21, RC42): every tool of
// every server variant says its description and its arguments in the
// dashboard's one glossary record (kit/vocab.ts BANNED): Emergency access
// never break-glass, Take ownership never claiming an external system,
// gate never release check, as pacto's help and refusals do
// (internal/cli TestCLIAndRefusalsUseTheGlossary). A wire value (the
// operation type, the actor class read as "break-glass") is no prose.
func TestToolsUseTheGlossary(t *testing.T) {
	raw, err := os.ReadFile("../../pkg/dashboard/frontend/src/app/kit/vocab.ts")
	if err != nil {
		t.Fatal(err)
	}
	rules := map[string]*regexp.Regexp{}
	for _, m := range regexp.MustCompile(`\['(break-glass|take-ownership|release-path)', /(.+?)/(i?)\]`).FindAllStringSubmatch(string(raw), -1) {
		flags := ""
		if m[3] == "i" {
			flags = "(?i)"
		}
		rules[m[1]] = regexp.MustCompile(flags + m[2])
	}
	if len(rules) != 3 {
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
