<script lang="ts">
  // agentLine(): the MCP tools that do the same as the page, with a note for who may use them.
  // R14-14 (RC96): the note is drawn, so what is read aloud and copied is what is shown (no visually hidden twin of a title)
  let { tools, note = '' }: { tools: string[]; note?: string } = $props();
</script>

<p class="agentline"><span class="k">Agent</span> {#each tools as t, i (t)}{i ? ', ' : ''}<code class="mono">{t}</code>{/each}{#if note}<span class="more"> · {note}</span>{/if}</p>
