package mcp

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/glossary"
)

// TestEveryToolAndPromptIsNamed: every tool any server registers and every
// prompt is some glossary row's mcp name (pkg/glossary/names.yaml), so a new
// tool or prompt names its concept before it ships (product review #706, C1).
func TestEveryToolAndPromptIsNamed(t *testing.T) {
	named := glossary.Names(func(r glossary.Row) []string { return r.MCP })
	var names []string
	for _, f := range toolFamilies {
		names = append(names, f.tools...)
	}
	for _, n := range append(names, promptNamesOf()...) {
		if !named[n] {
			t.Errorf("%s is no glossary row's mcp name (pkg/glossary/names.yaml)", n)
		}
	}
}
