package mcp

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/glossary"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// TestEveryToolAndPromptIsNamed: every tool any server registers and every
// prompt is some glossary row's mcp name (pkg/glossary/names.yaml), so a new
// tool or prompt names its concept before it ships (product review #706, C1),
// and every row's mcp name is a tool or prompt, so a rename takes the old
// name out of its row (and out of its owed entry, pkg/glossary
// TestOwedNamesAreTheRowsOwn).
func TestEveryToolAndPromptIsNamed(t *testing.T) {
	named := glossary.Names(func(r glossary.Row) []string { return r.MCP })
	var names []string
	for _, f := range tasks.Families {
		names = append(names, f.Tools...)
	}
	seen := map[string]bool{}
	for _, n := range append(names, promptNamesOf()...) {
		seen[n] = true
		if !named[n] {
			t.Errorf("%s is no glossary row's mcp name (pkg/glossary/names.yaml)", n)
		}
	}
	for n := range named {
		if !seen[n] {
			t.Errorf("glossary mcp name %s is no tool or prompt: delete it from its row (pkg/glossary/names.yaml)", n)
		}
	}
}
