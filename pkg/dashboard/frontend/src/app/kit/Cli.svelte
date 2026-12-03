<script lang="ts">
  // The mockup's cli(): one pattern for agent affordances on every page, the command and its MCP tool.
  let { s, mcp }: { s: string; mcp?: string } = $props();
</script>

<p class="agentline cli"><span class="k">Agent</span> <span class="mono">{s}</span>{#if mcp}{' · MCP '}<span class="mono">{mcp}</span>{/if}</p>
