<script lang="ts">
  // The mockup's sec(): a section of a detail page, folded unless the address works inside it.
  import type { Snippet } from 'svelte';
  let { id, title, summary, open = false, children }: { id: string; title: string; summary: string; open?: boolean; children: Snippet } = $props();
</script>

<details class="fold" {id} {open}><summary><b>{title}</b><span class="more">{summary}</span></summary><div class="fold-b">{@render children()}</div></details>
