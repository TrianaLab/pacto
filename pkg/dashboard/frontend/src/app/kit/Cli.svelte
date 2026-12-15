<script lang="ts">
  // cli(): one pattern for agent affordances on every page, the command and its MCP tool, folded under Agent: a machine
  // string is Code, so the page's copy stays plain until a person opens it.
  // The body is one span: bare text in a closed fold reports a box where nothing is drawn.
  let { s, mcp }: { s: string; mcp?: string } = $props();
</script>

<details class="agentline cli"><summary class="k" title="The same as on this page, as a terminal command and as the tool an agent calls">Agent<span class="cli-why">: do the same from a terminal or an AI agent</span></summary> <span><code class="mono">{s}</code>{#if mcp}{' · MCP '}<code class="mono">{mcp}</code>{/if}</span></details>
