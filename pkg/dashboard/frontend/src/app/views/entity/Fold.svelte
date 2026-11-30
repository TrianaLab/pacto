<script lang="ts">
  // The mockup's fold(): essentials visible, the rest folded under its title and summary.
  import type { Snippet } from 'svelte';
  let { title, summary, open = false, children }: { title: string; summary: string; open?: boolean; children: Snippet } = $props();
</script>

<details class="fold" {open}><summary><b>{title}</b><span class="more">{summary}</span></summary><div class="fold-b">{@render children()}</div></details>
