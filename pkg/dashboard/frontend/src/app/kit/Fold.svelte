<script lang="ts">
  // fold() and sec(): essentials visible, the rest folded under its title and summary. The address opens a fold and never
  // closes one, and a fold the reader opened stays open across a new query and a reload (keptFold, kit/keep.ts).
  import type { Snippet } from 'svelte';
  import type { HTMLDetailsAttributes } from 'svelte/elements';
  import { keptFold } from './keep.ts';
  let { title, summary = '', open = false, children, ...rest }: Omit<HTMLDetailsAttributes, 'title' | 'open'> & { title: string; summary?: string | Snippet; open?: boolean; children: Snippet } = $props();
</script>

<details class="fold" {...rest} use:keptFold={{ key: String(rest.id ?? title), open }}><summary><b>{title}</b><span class="more">{#if typeof summary === 'function'}{@render summary()}{:else}{summary}{/if}</span></summary><div class="fold-b">{@render children()}</div></details>
