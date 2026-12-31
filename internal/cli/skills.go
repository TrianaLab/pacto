package cli

import (
	"encoding/json"
	"io"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
)

// newSkillsCommand prints the agent context: the text docs/llms.txt holds
// and an MCP server serves as pacto://agent-context; with -o json, the
// same text as one document.
func newSkillsCommand(v *viper.Viper) *cobra.Command {
	var transport string
	var withFleet, withDelivery bool
	cmd := &cobra.Command{
		Use:   "skills",
		Short: "Print what an agent needs to know to work with Pacto",
		Long: "Prints the agent context: the model, the rules every answer follows, the MCP tools, prompts and resources, " +
			"small answers, the write pattern and the refusal codes, for the tools the pacto mcp its flags name serves: with no flag, pacto mcp " +
			"over stdio, and one line names the flags that add the rest. The docs site hosts the text of --fleet --delivery as llms.txt, and an MCP " +
			"server serves it for its own tools as the resource pacto://agent-context.",
		Example: "  pacto skills\n  pacto skills --fleet --delivery\n  pacto skills --for http --fleet > AGENTS.md",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			served, err := pactomcp.ServedOver(transport, withFleet, withDelivery)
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
	cmd.Flags().StringVar(&transport, "for", "stdio", "the server the context describes: stdio (pacto mcp beside the agent) or http (pacto mcp --transport http)")
	cmd.Flags().BoolVar(&withFleet, "fleet", false, "describe a server started with --fleet (the fleet reads and pacto_impact)")
	cmd.Flags().BoolVar(&withDelivery, "delivery", false, "describe a server started with --delivery (the delivery tools)")
	return cmd
}
