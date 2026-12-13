<script lang="ts">
  // agentLine(): the MCP tools that do the same as the page, with a note for who may use them.
  let { tools, note = '' }: { tools: string[]; note?: string } = $props();
</script>

<p class="agentline" title={note || undefined}><span class="k">Agent</span> {#each tools as t, i (t)}{i ? ', ' : ''}<code class="mono">{t}</code>{/each}{#if note}<span class="visually-hidden"> · {note}</span>{/if}</p>
