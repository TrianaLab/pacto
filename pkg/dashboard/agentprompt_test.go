package dashboard

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestAgentPromptRoute: the route hands every argument to the shared
// templates and answers their text; a refused argument is a 422 with its
// code, and no templates register no route.
func TestAgentPromptRoute(t *testing.T) {
	expectStatus(t, mapServer(t, Options{})+"/api/agent-prompt?name=pacto_fix_problem", http.StatusNotFound)
	var got map[string]string
	base := mapServer(t, Options{AgentPrompt: func(name string, args map[string]string) (string, error) {
		got = args
		if args["scope"] == "owner" && args["key"] == "" {
			return "", refusal.New(refusal.ArgumentInvalid, "key", "key is required")
		}
		return name + " for " + args["code"], nil
	}})
	q := url.Values{"name": {"pacto_fix_problem"}, "code": {"PlanStale"}, "subject": {"service/payments"}, "field": {"f"}, "message": {"m"}, "next": {"n"},
		"asOf": {"t"}, "completeness": {"partial"}}
	var answer AgentPromptAnswer
	getJSON(t, base+"/api/agent-prompt?"+q.Encode(), http.StatusOK, &answer)
	if answer.Name != "pacto_fix_problem" || answer.Prompt != "pacto_fix_problem for PlanStale" || got["as_of"] != "t" || got["completeness"] != "partial" || got["subject"] != "service/payments" {
		t.Fatalf("answer = %+v, args = %v", answer, got)
	}
	expectStatus(t, base+"/api/agent-prompt?name=pacto_fix_all_in_scope&scope=owner", http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/agent-prompt?name=deploy", http.StatusUnprocessableEntity)
}

// TestAgentToolsRoute: the Agents panel reads the tools this version
// registers from the server, the list an agent-access grant binds to.
func TestAgentToolsRoute(t *testing.T) {
	var answer AgentToolsAnswer
	getJSON(t, mapServer(t, Options{})+"/api/agent-tools", http.StatusOK, &answer)
	if !slices.Equal(answer.Tools, block.AgentTools()) || len(answer.Tools) == 0 {
		t.Fatalf("tools = %v", answer.Tools)
	}
}
