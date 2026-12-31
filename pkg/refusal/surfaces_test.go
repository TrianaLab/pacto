package refusal

import (
	"regexp"
	"testing"
)

// TestPlaceholdersNameNobody: every placeholder a next step or recipe shows
// is refused as a value, and a real name is not.
func TestPlaceholdersNameNobody(t *testing.T) {
	for _, v := range []string{AskPerson, RegistryPlaceholder, "<service>", " <x> ", "Ask the person", ""} {
		if PersonNamed(v) {
			t.Errorf("%q names someone", v)
		}
	}
	for _, v := range []string{"dana", "oidc:dana@example.com", "a<b"} {
		if !PersonNamed(v) {
			t.Errorf("%q names nobody", v)
		}
	}
}

// uiControl is a control a page draws: a quoted label a person clicks
// ("Ask for access"), or a click, tap, button or tab.
var uiControl = regexp.MustCompile(`"[A-Z][^"]*"|\b(?i:click|tap|button|tab)\b`)

// TestCLIAndMCPNextNameNoUIControl: a catalog code's CLI next and MCP
// next are steps on those surfaces, so neither names a dashboard control:
// a person reads the dashboard's step in Sentence and the person words
// (PersonOf), and a CLI user has no "Ask for access" to press.
func TestCLIAndMCPNextNameNoUIControl(t *testing.T) {
	for _, e := range Catalog() {
		for surface, next := range map[string]string{"CLI": e.Next, "MCP": e.MCP, "agent": e.Agent} {
			if m := uiControl.FindString(next); m != "" {
				t.Errorf("%s: the %s next names the dashboard control %s: %q", e.Code, surface, m, next)
			}
		}
	}
}
