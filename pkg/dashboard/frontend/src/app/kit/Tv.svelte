<script lang="ts" module>
  // the toggles readers opened, by page: a re-read that draws the figure and its table again keeps them open
  const opened = new Set<string>();
</script>

<script lang="ts">
  // tv(): the table is the accessible, searchable alternative to a figure: present, collapsed, never the
  // default (open when the address carries ?table). It counts nothing: the figure it is the alternative to says how many.
  import { untrack, type Snippet } from 'svelte';
  import { q } from './kit.ts';
  import { pathOf } from '../router.ts';
  // id: which table of the page, when a page has more than one
  let { id = '', children }: { id?: string; children: Snippet } = $props();
  // the reader's toggle survives a re-read of the page (a new window or filter, a remount): only the first draw reads ?table
  const key = $derived(`${pathOf()}|${id}`);
  let open = $state(untrack(() => !!q().get('table') || opened.has(key)));
  $effect(() => { if (open) opened.add(key); else opened.delete(key); });
</script>

<details class="tv" bind:open><summary><span class="tv-ic" aria-hidden="true">⌕</span>Search / table view</summary><div class="tv-body">{@render children()}</div></details>
