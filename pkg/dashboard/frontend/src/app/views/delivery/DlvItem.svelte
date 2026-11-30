<script lang="ts">
  // The mockup's dlvItem(): one change in a list, its glyph, service and version, why it is where it is and, on hover or
  // focus, its facts.
  import { TKG } from './delivery.ts';
  import type { Tok } from '../../data/api/delivery.ts';
  let { i }: { i: Tok } = $props();
  const g = $derived(TKG[i.st] || ['warn', '▲']);
</script>

<li class="dl-i" data-dl={i.key}><span class="g g-{g[0]}" aria-hidden="true">{g[1]}</span><a href={i.href} data-ent="svc:{i.svc}"><b>{i.svc} <span class="v">{i.ver}</span>{#if i.you}{' '}<span class="tag acc mine">needs you</span>{/if}</b><span class="why">{i.why}</span></a>{#if i.pv.length}<span class="dl-pv" aria-hidden="true"><b>{i.svc} {i.ver}</b><span class="kvg">{#each i.pv as [k, v] (k)}<span>{k}</span><span>{v}</span>{/each}</span></span>{/if}</li>
