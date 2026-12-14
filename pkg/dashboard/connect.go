package dashboard

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// ConnectSettings is how an MCP client connects to Pacto: the client
// configuration and what the agent is told about acting. It never holds a
// token: the agent signs in with its own identity.
type ConnectSettings struct {
	Client map[string]any `json:"client" doc:"The MCP client configuration to add, the mcpServers entry named pacto"`
	Note   string         `json:"note" doc:"What the agent is told about acting and signing in"`
}

// connectNote is what every connection says, beside the configuration.
const connectNote = "Operate through Pacto; use the cluster directly only for break-glass. No token or secret is included: the agent signs in with its own identity and Pacto records it as the actor."

// ConnectRecipe is the connection settings for the Pacto MCP server at
// base (an http(s) origin, served at base/mcp), or for a stdio pacto mcp
// on this machine when base is empty. scope (read-only or authoring) only
// narrows what the agent's grant allows, and needs base: a stdio server
// runs with the caller's own access.
func ConnectRecipe(base, scope string) (ConnectSettings, error) {
	if scope != "" && scope != "read-only" && scope != "authoring" {
		return ConnectSettings{}, refusal.New(refusal.ArgumentInvalid, "scope", "scope is read-only or authoring, not "+scope)
	}
	server := map[string]any{"command": "pacto", "args": []string{"mcp"}}
	if base != "" {
		url := strings.TrimSuffix(base, "/") + "/mcp"
		if scope != "" {
			url += "?scope=" + scope
		}
		server = map[string]any{"type": "http", "url": url}
	} else if scope != "" {
		return ConnectSettings{}, refusal.New(refusal.ArgumentInvalid, "scope", "scope narrows a served /mcp: name its URL too")
	}
	return ConnectSettings{Client: map[string]any{"mcpServers": map[string]any{"pacto": server}}, Note: connectNote}, nil
}

type connectInput struct {
	Scope string `query:"scope" enum:"read-only,authoring," doc:"Narrows the tools the agent's grant allows: read-only or authoring; empty keeps the grant"`
	base  string
}

// Resolve reads the origin the request reached the dashboard on, the one
// its /mcp is served at.
func (in *connectInput) Resolve(ctx huma.Context) []error {
	scheme := "http"
	if ctx.TLS() != nil || ctx.Header("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	in.base = scheme + "://" + ctx.Host()
	return nil
}

type connectOutput struct {
	Body struct {
		ConnectSettings
		Served bool `json:"served" doc:"This host serves MCP at the URL; false means the configuration names an endpoint nothing answers on yet"`
	}
}

// registerConnectOperation registers GET /api/connect: how an agent
// connects to this host's /mcp, read without MCP.
func (s *Server) registerConnectOperation(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "connect", Method: http.MethodGet, Path: "/api/connect", Tags: []string{"Agents"},
		Summary:     "Connect an agent",
		Description: "The MCP client configuration for this host's /mcp and what the agent is told about acting, the same pacto mcp config --url prints. It never carries a token.",
	}, func(_ context.Context, in *connectInput) (*connectOutput, error) {
		// ponytail: the scope enum refuses any other scope before this runs and
		// base is never empty, so ConnectRecipe cannot refuse here.
		c, _ := ConnectRecipe(in.base, in.Scope)
		out := &connectOutput{}
		out.Body.ConnectSettings, out.Body.Served = c, s.opts.MCPServed
		return out, nil
	})
}
