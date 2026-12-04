<script lang="ts">
  // The mockup's tv(): the table is the accessible, searchable alternative to a figure: present, collapsed, never the
  // default (open when the address carries ?table). A count reads as rows, one row in the singular.
  import type { Snippet } from 'svelte';
  import { q, plural } from './kit.ts';
  let { n, children }: { n: string | number; children: Snippet } = $props();
</script>

<details class="tv" open={!!q().get('table')}><summary><span class="tv-ic" aria-hidden="true">⌕</span>Search / table view <span class="more">{typeof n === 'number' ? plural(n, 'row') : n}</span></summary><div class="tv-body">{@render children()}</div></details>
