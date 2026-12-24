<script lang="ts" module>
  // the toggles readers opened, by page: a re-read that draws the figure and its table again keeps them open
  const opened = new Set<string>();
</script>

<script lang="ts">
  import { figAttrs } from '../data/figures.ts';
  // tv(): the table is the accessible, searchable alternative to a figure: present, collapsed, never the
  // default (open when the address carries ?table). A count reads as rows, one row in the singular.
  import { untrack, type Snippet } from 'svelte';
  import { q, plural } from './kit.ts';
  import { pathOf } from '../router.ts';
  // id: which table of the page, when a page has more than one
  let { n, id = '', children }: { n: string | number; id?: string; children: Snippet } = $props();
  // the reader's toggle survives a re-read of the page (a new window or filter, a remount): only the first draw reads ?table
  const key = $derived(`${pathOf()}|${id}`);
  let open = $state(untrack(() => !!q().get('table') || opened.has(key)));
  $effect(() => { if (open) opened.add(key); else opened.delete(key); });
</script>

<details class="tv" bind:open><summary><span class="tv-ic" aria-hidden="true">⌕</span>Search / table view <span {...figAttrs('table.rows', key)} class="more">{typeof n === 'number' ? plural(n, 'row') : n}</span></summary><div class="tv-body">{@render children()}</div></details>
