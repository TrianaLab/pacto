package cli

import (
	"encoding/json"
	"io"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
)

// newSkillsCommand prints the agent context: the text docs/agent-context.txt holds
// and an MCP server serves as pacto://agent-context; with -o json, the
// same text as one document.
func newSkillsCommand(v *viper.Viper) *cobra.Command {
	var transport string
	cmd := &cobra.Command{
		Use:   "skills",
		Short: "Print what an agent needs to know to work with Pacto",
		Long: "Prints the agent context: the model, the rules every answer follows, the MCP tools, prompts and resources, " +
			"small answers, the write pattern and the refusal codes. The docs site hosts the same text as agent-context.txt, and an MCP " +
			"server serves it for its own tools as the resource pacto://agent-context.",
		Example: "  pacto skills\n  pacto skills --for http > AGENTS.md",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			served, err := pactomcp.ServedOver(transport)
			if err != nil {
				return err
			}
			text := pactomcp.AgentContext(served)
			if v.GetString(outputFormatKey) == "json" {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]string{"agentContext": text})
			}
			_, err = io.WriteString(cmd.OutOrStdout(), text)
			return err
		},
	}
	cmd.Flags().StringVar(&transport, "for", "stdio", "the server the context describes: stdio (every tool) or http (the tools a server over HTTP serves)")
	return cmd
}
