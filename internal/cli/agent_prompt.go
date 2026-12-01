package cli

import (
	"fmt"
	"slices"
	"time"

	"github.com/spf13/cobra"

	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// promptAsk is one shared agent prompt a command's answer asks for.
type promptAsk struct {
	name string
	args map[string]string
}

// addAgentPromptFlag adds --agent-prompt, which prints the shared agent
// prompts for what the command reports instead of its answer.
func addAgentPromptFlag(cmd *cobra.Command) {
	cmd.Flags().Bool("agent-prompt", false, "print a copy-ready agent prompt for each problem this command reports, the task alone (the MCP prompts fix_problem, fix_all_in_scope and prepare_decision), instead of the answer")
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

// statusAsks is one fix_problem prompt per attention item of res.
func statusAsks(res *fleet.StatusResult) []promptAsk {
	asks := make([]promptAsk, 0, len(res.Items))
	for _, it := range res.Items {
		asks = append(asks, promptAsk{"fix_problem", evidenceArgs(res.Meta, map[string]string{"code": it.Code, "subject": it.Kind + "/" + it.Name, "message": it.Reason})})
	}
	return asks
}

// explainScopes are the explained kinds an agent fixes as a whole scope,
// with the scope fix_all_in_scope names.
var explainScopes = map[string]string{"service": "service", "owner": "owner", "domain": "domain"}

// explainAsks fixes every problem of a service, owner or domain as one
// scope, and each coded reason of any other subject on its own.
func explainAsks(res *fleet.ExplainResult) []promptAsk {
	if scope, ok := explainScopes[res.Kind]; ok {
		return []promptAsk{{"fix_all_in_scope", evidenceArgs(res.Meta, map[string]string{"scope": scope, "key": res.Subject})}}
	}
	var asks []promptAsk
	for _, r := range res.Reasons {
		if r.Code != "" && !slices.ContainsFunc(asks, func(a promptAsk) bool { return a.args["code"] == r.Code }) {
			asks = append(asks, promptAsk{"fix_problem", evidenceArgs(res.Meta, map[string]string{"code": r.Code, "subject": res.Kind + "/" + res.Subject, "message": r.Message})})
		}
	}
	return asks
}
