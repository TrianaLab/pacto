package dashboard

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/block"
)

type agentPromptInput struct {
	Name         string `query:"name" enum:"pacto_fix_problem,pacto_fix_all_in_scope,pacto_prepare_decision" required:"true" doc:"The prompt: pacto_fix_problem for one finding, refusal, attention item or next step; pacto_fix_all_in_scope for every problem in a scope; pacto_prepare_decision for what only a person decides"`
	Code         string `query:"code" maxLength:"128" doc:"The code Pacto reported (pacto_fix_problem, pacto_prepare_decision)"`
	Subject      string `query:"subject" maxLength:"512" doc:"The entity or operation it is about, such as service/payments"`
	Field        string `query:"field" maxLength:"512" doc:"The field or path it names"`
	Message      string `query:"message" maxLength:"1024" doc:"What Pacto said"`
	Next         string `query:"next" maxLength:"1024" doc:"The exact next step Pacto gave"`
	AsOf         string `query:"asOf" maxLength:"64" doc:"When Pacto observed it"`
	Completeness string `query:"completeness" enum:"complete,partial," doc:"How complete the evidence was"`
	Scope        string `query:"scope" enum:"owner,domain,service," doc:"The scope of pacto_fix_all_in_scope"`
	Key          string `query:"key" maxLength:"512" doc:"The owner key, business domain or service name of the scope"`
}

// AgentPromptAnswer is a copy-ready agent prompt: the task alone, never how
// an agent connects.
type AgentPromptAnswer struct {
	Name   string `json:"name" doc:"The prompt it is, the MCP prompt of the same name"`
	Prompt string `json:"prompt" doc:"The prompt text an agent is given"`
}

type agentPromptOutput struct{ Body AgentPromptAnswer }

// registerAgentPromptOperation registers GET /api/agent-prompt over the
// shared agent prompt templates, the same text the MCP prompts and the
// CLI's --agent-prompt give.
func (s *Server) registerAgentPromptOperation(api huma.API) {
	text := s.opts.AgentPrompt
	if text == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "agent-prompt", Method: http.MethodGet, Path: "/api/agent-prompt", Tags: []string{"Agents"},
		Summary:     "Build an agent prompt",
		Description: "Builds the copy-ready prompt for a problem, a scope or a decision only a person takes: the task alone, never the MCP server or a token. A code only a person clears always becomes a decision to prepare.",
	}, func(_ context.Context, in *agentPromptInput) (*agentPromptOutput, error) {
		p, err := text(in.Name, map[string]string{"code": in.Code, "subject": in.Subject, "field": in.Field, "message": in.Message, "next": in.Next,
			"as_of": in.AsOf, "completeness": in.Completeness, "scope": in.Scope, "key": in.Key})
		if err != nil {
			return nil, blockError(err)
		}
		return &agentPromptOutput{Body: AgentPromptAnswer{Name: in.Name, Prompt: p}}, nil
	})
}

// AgentToolsAnswer is every tool a Pacto MCP server registers at this
// version, the names an agent-access grant binds to.
type AgentToolsAnswer struct {
	Tools []string `json:"tools" doc:"The registered MCP tool names, sorted"`
}

type agentToolsOutput struct{ Body AgentToolsAnswer }

// registerAgentToolsOperation registers GET /api/agent-tools, which the
// Agents panel reads instead of a list of its own.
func (s *Server) registerAgentToolsOperation(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "agent-tools", Method: http.MethodGet, Path: "/api/agent-tools", Tags: []string{"Agents"},
		Summary:     "List the agent tools",
		Description: "Lists every MCP tool this Pacto version registers over its widest composition: the names an agent-access grant binds to.",
	}, func(context.Context, *struct{}) (*agentToolsOutput, error) {
		return &agentToolsOutput{Body: AgentToolsAnswer{Tools: block.AgentTools()}}, nil
	})
}
