<script lang="ts">
  // cli(): one pattern for agent affordances on every page, the command and its MCP tool, folded under Agent: a machine
  // string is Code, so the page's copy stays plain until a person opens it.
  let { s, mcp }: { s: string; mcp?: string } = $props();
</script>

<details class="agentline cli"><summary class="k">Agent</summary> <code class="mono">{s}</code>{#if mcp}{' · MCP '}<code class="mono">{mcp}</code>{/if}</details>
