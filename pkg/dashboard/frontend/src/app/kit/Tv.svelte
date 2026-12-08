<script lang="ts">
  // The mockup's tv(): the table is the accessible, searchable alternative to a figure: present, collapsed, never the
  // default (open when the address carries ?table). A count reads as rows, one row in the singular.
  import type { Snippet } from 'svelte';
  import { q, plural } from './kit.ts';
  let { n, children }: { n: string | number; children: Snippet } = $props();
  // the reader's toggle survives a re-read of the page (a new window or filter): only the first draw reads ?table
  let open = $state(!!q().get('table'));
</script>

<details class="tv" bind:open><summary><span class="tv-ic" aria-hidden="true">⌕</span>Search / table view <span class="more">{typeof n === 'number' ? plural(n, 'row') : n}</span></summary><div class="tv-body">{@render children()}</div></details>
