<script lang="ts" generics="T">
  // The mockup's pagedList(): a list a page at a time with the pager under it. Items are either the whole list (sliced
  // here) or one page the server already cut (total says how many there are). The row gets each item and its index in
  // the whole list.
  import type { Snippet } from 'svelte';
  import { pageParam } from './kit.ts';
  import Pager from './Pager.svelte';
  type Props = { items: T[]; row: Snippet<[T, number]>; key: string; per?: number; label?: string; cls?: string; tag?: 'ul' | 'ol' | 'div'; total?: number };
  let { items, row, key, per = 50, label = 'items', cls = 'plist', tag = 'ul', total }: Props = $props();
  const n = $derived(total ?? items.length);
  const pages = $derived(Math.max(1, Math.ceil(n / per)));
  // the page follows the address: a cached answer keeps the same items when only the page changes
  const p = $derived(pageParam(key, pages));
  const sl = $derived(total != null ? items : items.slice((p - 1) * per, p * per));
</script>

<svelte:element this={tag} class={cls} aria-label={label}>{#each sl as it, i (i)}{@render row(it, (p - 1) * per + i)}{/each}</svelte:element><Pager k={key} {n} {per} {p} {label} />
