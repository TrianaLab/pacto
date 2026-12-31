<script lang="ts">
  // agentLine(): the MCP tools that do the same as the page, with a note for who may use them.
  // R14-14 (RC96): each tool name is one string shown, copied and named alike (kit/Identifier), and the note is visible text,
  // never a hover title with a second, hidden wording of it
  import Identifier from '../../kit/Identifier.svelte';
  let { tools, note = '' }: { tools: string[]; note?: string } = $props();
</script>

<p class="agentline"><span class="k">Agent</span> {#each tools as t, i (t)}{i ? ', ' : ''}<Identifier full={t} />{/each}{#if note}<span class="more"> · {note}</span>{/if}</p>
