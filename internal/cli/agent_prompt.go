package cli

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// promptAsk is one shared agent prompt a command's answer asks for.
type promptAsk struct {
	name string
	args map[string]string
}

// addAgentPromptFlag adds --agent-prompt, which prints the shared agent
// prompts for what the command reports instead of its answer.
func addAgentPromptFlag(cmd *cobra.Command) {
	cmd.Flags().Bool("agent-prompt", false, "print a copy-ready agent prompt for each problem this command reports, the task alone (the MCP prompts pacto_fix_problem, pacto_fix_all_in_scope and pacto_prepare_decision), instead of the answer")
}

func agentPromptAsked(cmd *cobra.Command) bool {
	asked, _ := cmd.Flags().GetBool("agent-prompt")
	return asked
}

// printAgentPrompts prints each ask's prompt, one rule between two; with
// none it says nothing needs a fix.
func printAgentPrompts(cmd *cobra.Command, asks []promptAsk) error {
	w := cmd.OutOrStdout()
	if len(asks) == 0 {
		_, _ = fmt.Fprintln(w, "Nothing here needs a fix.")
		return nil
	}
	for i, a := range asks {
		text, err := pactomcp.PromptText(a.name, a.args)
		if err != nil {
			return err
		}
		if i > 0 {
			_, _ = fmt.Fprint(w, "\n---\n\n")
		}
		_, _ = fmt.Fprintln(w, text)
	}
	return nil
}

// evidenceArgs are the asOf and completeness every prompt states.
func evidenceArgs(m fleet.Meta, args map[string]string) map[string]string {
	args["as_of"], args["completeness"] = m.AsOf.UTC().Format(time.RFC3339), string(m.Completeness)
	return args
}

// statusAsks is one pacto_fix_problem prompt per attention item of res.
func statusAsks(res *fleet.StatusResult) []promptAsk {
	asks := make([]promptAsk, 0, len(res.Items))
	for _, it := range res.Items {
		asks = append(asks, promptAsk{"pacto_fix_problem", evidenceArgs(res.Meta, map[string]string{"code": it.Code, "subject": it.Kind + "/" + it.Name, "message": it.Reason})})
	}
	return asks
}

// explainScopes are the explained kinds an agent fixes as a whole scope,
// with the scope pacto_fix_all_in_scope names.
var explainScopes = map[string]string{"service": "service", "owner": "owner", "domain": "domain"}

// explainAsks fixes every problem of a service, owner or domain as one
// scope, and each coded reason of any other subject on its own.
func explainAsks(res *fleet.ExplainResult) []promptAsk {
	if scope, ok := explainScopes[res.Kind]; ok {
		return []promptAsk{{"pacto_fix_all_in_scope", evidenceArgs(res.Meta, map[string]string{"scope": scope, "key": res.Subject})}}
	}
	var asks []promptAsk
	for _, r := range res.Reasons {
		if r.Code != "" && !slices.ContainsFunc(asks, func(a promptAsk) bool { return a.args["code"] == r.Code }) {
			asks = append(asks, promptAsk{"pacto_fix_problem", evidenceArgs(res.Meta, map[string]string{"code": r.Code, "subject": res.Kind + "/" + res.Subject, "message": r.Message})})
		}
	}
	return asks
}

// validateAsks is one pacto_fix_problem prompt per error and warning of a
// validate run, each with the run's next step. A local check reads no fleet,
// so its prompts state no asOf or completeness.
func validateAsks(res *app.ValidateResult) []promptAsk {
	subject := "contract " + res.Path
	asks := make([]promptAsk, 0, len(res.Errors)+len(res.Warnings))
	add := func(code, field, message string) {
		asks = append(asks, promptAsk{"pacto_fix_problem", map[string]string{"code": code, "subject": subject, "field": field, "message": message, "next": res.Next}})
	}
	for _, e := range res.Errors {
		add(e.Code, e.Path, e.Message)
	}
	for _, w := range res.Warnings {
		add(w.Code, w.Path, w.Message)
	}
	return asks
}

// refusalsView is what --agent-prompt reads of the refusals view.
type refusalsView struct {
	AsOf         string `json:"asOf"`
	Completeness string `json:"completeness"`
	Refusals     []struct {
		Service, Namespace, Stage, Cluster string
		Code                               string `json:"code"`
		CLI                                string `json:"cli"`
		Reason                             string `json:"reason"`
	} `json:"refusals"`
	Provision []struct {
		Service          struct{ Name string } `json:"service"`
		Namespace, Stage string
		Codes            []string `json:"codes"`
		Next             string   `json:"next"`
		Message          string   `json:"message"`
	} `json:"provision"`
}

// refusalAsks is one pacto_fix_problem prompt per coded refusal of the refusals
// view body, and one per code of each refused provision, with the view's
// asOf and completeness. A refusal with no code is left out: there is no
// catalog entry to fix it by.
func refusalAsks(body []byte) ([]promptAsk, error) {
	var v refusalsView
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, err
	}
	ask := func(code, subject, message, next string) promptAsk {
		return promptAsk{"pacto_fix_problem", map[string]string{"code": code, "subject": subject, "message": message, "next": next,
			"as_of": v.AsOf, "completeness": v.Completeness}}
	}
	var asks []promptAsk
	for _, r := range v.Refusals {
		if r.Code != "" {
			asks = append(asks, ask(r.Code, refusalSubject(r.Service, r.Namespace, r.Stage, r.Cluster), r.Reason, r.CLI))
		}
	}
	for _, p := range v.Provision {
		for _, c := range p.Codes {
			asks = append(asks, ask(c, refusalSubject(p.Service.Name, p.Namespace, p.Stage, ""), p.Message, p.Next))
		}
	}
	return asks, nil
}

// refusalSubject names what a refusal is about: the Stage when it names
// one, else the service, on the member that refused it.
func refusalSubject(service, namespace, stage, cluster string) string {
	s := "service/" + service
	if stage != "" {
		s = "stage/" + namespace + "/" + stage
	}
	if cluster != "" {
		s += " on member " + cluster
	}
	return s
}
