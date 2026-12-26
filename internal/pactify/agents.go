package pactify

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// AgentsFile is the file the agents working in a folder read first.
const AgentsFile = "AGENTS.md"

// agentsMarker opens the Pacto section of AgentsFile, so init adds it once.
const agentsMarker = "<!-- pacto:agents -->"

// AgentsSection is the Pacto section init adds to AgentsFile: how an agent
// works with the service through Pacto, in the words the agent context and
// the MCP server instructions use.
const AgentsSection = agentsMarker + `
## Pacto

pacto.yaml describes this service. Work with it through Pacto: ` + "`pacto mcp`" + ` serves its
tools to an agent and ` + "`pacto skills`" + ` prints what an agent needs to know.

- Check a change with pacto_check and plan it with pacto_block_plan or
  pacto_delivery_operation_plan before it applies.
- Operate through Pacto; use the cluster directly only under emergency access.
`

// agents plans the Pacto section of AgentsFile: the file when the folder
// has none, the section added at its end when it has one without it, and
// nothing when it already holds it.
func (p *planner) agents() {
	if i := slices.IndexFunc(p.r.Files, func(f File) bool { return strings.EqualFold(f.Path, AgentsFile) }); i >= 0 {
		if f := &p.r.Files[i]; f.Action == Add && !strings.Contains(f.Content, agentsMarker) {
			f.Content = strings.TrimRight(f.Content, "\n") + "\n\n" + AgentsSection
		}
		return
	}
	old, err := os.ReadFile(filepath.Join(p.r.Dir, AgentsFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		p.file(AgentsFile, AgentsSection)
	case err != nil || strings.Contains(string(old), agentsMarker):
		p.r.Files = append(p.r.Files, File{Path: AgentsFile, Action: Keep})
	default:
		p.r.Files = append(p.r.Files, File{Path: AgentsFile, Action: Append, Content: "\n" + AgentsSection})
	}
}
