<script lang="ts">
  // cli(): one pattern for agent affordances on every page, the command and its MCP tool, folded under Agent: a machine
  // string is Code, so the page's copy stays plain until a person opens it.
  // The body is one span: bare text in a closed fold reports a box where nothing is drawn.
  let { s, mcp }: { s: string; mcp?: string } = $props();
</script>

<details class="agentline cli"><summary class="k">Agent</summary> <span><code class="mono">{s}</code>{#if mcp}{' · MCP '}<code class="mono">{mcp}</code>{/if}</span></details>
