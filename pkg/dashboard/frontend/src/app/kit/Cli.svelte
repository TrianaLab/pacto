<script lang="ts">
  // cli(): one pattern for agent affordances on every page, the command and its MCP tool, folded under Ask an agent (the
  // one name, flow audit C4; a page that has an Ask an agent in its header needs no fold of its own): a machine
  // string is Code, so the page's copy stays plain until a person opens it.
  // The body is one span: bare text in a closed fold reports a box where nothing is drawn.
  let { s, mcp }: { s: string; mcp?: string } = $props();
</script>

<details class="agentline cli"><summary class="k" title="The same as on this page, as a terminal command and as the tool an agent calls">Ask an agent<span class="cli-why">{' '}or run it from a terminal</span></summary> <span><code class="mono">{s}</code>{#if mcp}{' · MCP '}<code class="mono">{mcp}</code>{/if}</span></details>
