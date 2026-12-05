package agentmcp

// Refusal is a catalog refusal as an MCP answer carries it: the structured
// content's "refusal" object (pkg/refusal's shape, decoded here so the agent
// imports nothing of the server).
type Refusal struct {
	Code    string `json:"code"`
	Subject string `json:"subject,omitempty"`
	Path    string `json:"path"`
	Message string `json:"message"`
	Closest string `json:"closest,omitempty"`
	CLI     string `json:"cli"`
	MCP     string `json:"mcp,omitempty"`
}

// HasNext reports whether the refusal names its next step. Every catalog
// entry has a CLI step; only some have an MCP one, so callers assert MCP
// themselves for the codes that carry it.
func (r Refusal) HasNext() bool { return r.CLI != "" }
