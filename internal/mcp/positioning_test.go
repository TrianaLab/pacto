package mcp

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/positioning"
)

// TestInstructionsOpenWithThePromise: every server shape's instructions
// open with the promise block (product review #706, section 2).
func TestInstructionsOpenWithThePromise(t *testing.T) {
	for name, server := range everyShape(t) {
		if instr := catalogSession(t, server).InitializeResult().Instructions; !strings.HasPrefix(instr, positioning.Text()+"\n\n") {
			t.Errorf("%s: instructions open %q", name, instr[:min(80, len(instr))])
		}
	}
}

var namesTheProduct = regexp.MustCompile(`(?i)\bPacto (is|tells|lets|helps)\b`)

// TestToolDescriptionsNamingPactoUseTheTagline: a tool description that
// says what Pacto is says it with the Tagline, never its own sentence;
// pacto_schema, the one tool every authoring server serves, leads with it
// (a stub of it on the catalog server says where it is served).
func TestToolDescriptionsNamingPactoUseTheTagline(t *testing.T) {
	for name, server := range instructionCombos(t) {
		session := catalogSession(t, server)
		res, err := session.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range res.Tools {
			if namesTheProduct.MatchString(tool.Description) && !strings.Contains(tool.Description, positioning.Tagline) {
				t.Errorf("%s: %s says what Pacto is in its own words: %q", name, tool.Name, tool.Description)
			}
			if tool.Name == "pacto_schema" && !IsStub(tool) && !strings.Contains(tool.Description, positioning.Tagline) {
				t.Errorf("%s: pacto_schema lacks the Tagline: %q", name, tool.Description)
			}
		}
	}
}

// TestAgentContextOpensWithThePromise: pacto skills, docs/llms.txt and
// pacto://agent-context open, under their title, with the promise block.
func TestAgentContextOpensWithThePromise(t *testing.T) {
	got := AgentContext(func(string) bool { return true })
	if !strings.HasPrefix(got, "# Pacto for agents\n\n"+positioning.Text()+"\n") {
		t.Errorf("the agent context opens %q", got[:min(120, len(got))])
	}
}
