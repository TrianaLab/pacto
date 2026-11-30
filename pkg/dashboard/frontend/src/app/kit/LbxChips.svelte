<script lang="ts">
  // The mockup's lbxChips(): the selected values of a filter row as removable chips under it.
  import { nav } from '../ui.svelte.ts';
  import { lbxSel, withQ, pathOf } from './kit.ts';
  let { items }: { items: [key: string, label: string, name?: (v: string) => string][] } = $props();
  const chips = $derived((nav.hash, items.flatMap(([key, label, name]) => lbxSel(key).map((v) => ({ label, n: name ? name(v) : v, href: withQ(pathOf(), { [key]: lbxSel(key).filter((x) => x !== v).join(','), ap: '', focus: '' }) })))));
</script>

{#if chips.length}<p class="chips lbx-chips" aria-label="Selected filters">{#each chips as c (c.href)}<a class="chip lbx-chip" href={c.href} aria-label="Remove {c.label} {c.n}">{c.label}: {c.n} <span aria-hidden="true">×</span></a>{/each}</p>{/if}
