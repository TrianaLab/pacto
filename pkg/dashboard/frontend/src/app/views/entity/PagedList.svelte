<script lang="ts" generics="T">
  // The mockup's pagedList(): one page of a long list, its place in the URL, a pager when there is more than one page.
  import type { Snippet } from 'svelte';
  import { fmt, q, withQ, pathOf } from '../../kit/kit.ts';
  import { nav } from '../../ui.svelte.ts';
  let { items, key, per = 50, label = 'items', row }: { items: T[]; key: string; per?: number; label?: string; row: Snippet<[T, number]> } = $props();
  const pages = $derived(Math.max(1, Math.ceil(items.length / per)));
  // the page follows the address (nav.hash): a cached answer keeps the same items when only the page changes
  const p = $derived((void nav.hash, Math.min(pages, Math.max(1, +(q().get(key) || 1)))));
  const go = (i: number) => (location.hash = withQ(pathOf(), { [key]: i }));
</script>

<ul class="plist" aria-label={label}>{#each items.slice((p - 1) * per, p * per) as it, i (i)}{@render row(it, (p - 1) * per + i)}{/each}</ul>{#if pages > 1}<div class="pager" data-key={key}><span>{fmt((p - 1) * per + 1)}–{fmt(Math.min(items.length, p * per))} of {fmt(items.length)} {label}</span><span class="sp" role="navigation" aria-label="{label} pages"><button type="button" data-page={p - 1} data-pager={key} data-step="prev" disabled={p === 1} aria-label="Previous page" onclick={() => go(p - 1)}>‹</button><span>page {p} of {pages}</span><button type="button" data-page={p + 1} data-pager={key} data-step="next" disabled={p === pages} aria-label="Next page" onclick={() => go(p + 1)}>›</button></span></div>{/if}
