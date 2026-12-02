<script lang="ts" generics="T">
  // The mockup's pagedList(): a list a page at a time with the pager under it. Items are either the whole list (sliced
  // here) or one page the server already cut (total says how many there are). ponytail: a private copy for the ops area
  // while the entity worktree ports its own; M12's dead-code sweep keeps one.
  import type { Snippet } from 'svelte';
  import { fmt, q, withQ, pathOf } from '../../kit/kit.ts';
  import { nav } from '../../ui.svelte.ts';
  type Props = { items: T[]; row: Snippet<[T]>; key: string; per?: number; label?: string; cls?: string; tag?: 'ul' | 'ol' | 'div'; total?: number };
  let { items, row, key, per = 50, label = 'items', cls = 'plist', tag = 'ul', total }: Props = $props();
  const n = $derived(total ?? items.length);
  const pages = $derived(Math.max(1, Math.ceil(n / per)));
  // the page follows the address: nav.hash makes it re-read on every hash change, or the pager kept page 1's buttons
  const p = $derived((void nav.hash, Math.min(pages, Math.max(1, +(q().get(key) || 1) || 1))));
  const sl = $derived(total != null ? items : items.slice((p - 1) * per, p * per));
  const go = (i: number) => (location.hash = withQ(pathOf(), { [key]: i }));
</script>

<svelte:element this={tag} class={cls} aria-label={label}>{#each sl as it, i (i)}{@render row(it)}{/each}</svelte:element>{#if pages > 1}<div class="pager" data-key={key}><span>{fmt((p - 1) * per + 1)}–{fmt(Math.min(n, p * per))} of {fmt(n)} {label}</span><span class="sp" role="navigation" aria-label="{label} pages"><button type="button" data-page={p - 1} data-pager={key} data-step="prev" disabled={p === 1} aria-label="Previous page" onclick={() => go(p - 1)}>‹</button><span>page {p} of {pages}</span><button type="button" data-page={p + 1} data-pager={key} data-step="next" disabled={p === pages} aria-label="Next page" onclick={() => go(p + 1)}>›</button></span></div>{/if}
