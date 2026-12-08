<script lang="ts">
  // The mockup's fold() and sec(): essentials visible, the rest folded under its title and summary. The address opens a
  // fold and never closes one, so a fold the reader opened stays open across a new query.
  import type { Snippet } from 'svelte';
  import type { HTMLDetailsAttributes } from 'svelte/elements';
  let { title, summary = '', open = false, children, ...rest }: Omit<HTMLDetailsAttributes, 'title' | 'open'> & { title: string; summary?: string | Snippet; open?: boolean; children: Snippet } = $props();
  const opens = (node: HTMLDetailsElement, v: boolean) => { if (v) node.open = true; return { update: (w: boolean) => { if (w) node.open = true; } }; };
</script>

<details class="fold" {...rest} use:opens={open}><summary><b>{title}</b><span class="more">{#if typeof summary === 'function'}{@render summary()}{:else}{summary}{/if}</span></summary><div class="fold-b">{@render children()}</div></details>
