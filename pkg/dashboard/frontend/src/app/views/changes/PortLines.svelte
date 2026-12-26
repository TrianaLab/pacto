<script lang="ts">
  import { keptFold } from '../../kit/keep.ts';
  import Sw from '../../kit/Sw.svelte';
  // The impact panel's portability section (#600 M15a, CI11): the adapters an implementing offering's change rebinds,
  // with the live resources the old adapter holds there (rebinding over one breaks: a resource keeps its adapter until a
  // person moves it), and each consumer configuration the change reaches, breaking or a warning, with why.
  import { detailHref } from '../../kit/kit.ts';
  import type { ProductImpact } from '../../../lib/api.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
  // of: the change the section is about (<service key>|<from revision key>|<to revision key>), whose served impact.rebinds and
  // impact.portLines head it; '' for a proposal no fleet source names yet, whose rows are listed with no figure
  let { p, of = '' }: { p: NonNullable<ProductImpact['portability']>; of?: string } = $props();
  const rebinds = $derived(p.rebinds ?? []), lines = $derived(p.lines ?? []);
</script>

<div class="folds"><details class="fold" id="chg-port" use:keptFold={{ key: 'chg-port', open: rebinds.some((r) => r.live?.length) || lines.some((l) => l.breaking) }}><summary><b>Portability</b><span class="more">{#if of}<span {...figAttrs('impact.rebinds', of)}><FactFig f={fact('impact.rebinds', { object: of })} /></span> · <span {...figAttrs('impact.portLines', of)}><FactFig f={fact('impact.portLines', { object: of })} /></span>{:else}rebinds and consumer lines{/if}{p.offering ? ` · ${p.offering}` : ''}</span></summary><div class="fold-b">
  {#if p.movesTo}<p class="more">Its consumers move to <a href="#/offerings/{encodeURIComponent(p.movesTo)}">{p.movesTo}</a>.</p>{/if}
  {#if rebinds.length}<ul class="rows" data-rebinds="1">{#each rebinds as r (r.at)}<li><span class="t1 mono">{r.at}</span><span class="r">{#if r.live?.length}<Sw status="err" word="live resources keep the old adapter" />{:else}<Sw status="ok" word="no live resource" />{/if}</span><span class="s">{r.from || 'none'} → {r.to || 'none'}</span></li>{/each}</ul>{/if}
  {#if lines.length}<ul class="rows" data-port-lines="1">{#each lines as l (l.consumer + l.configuration + l.code)}<li data-code={l.code}><a class="t1" href={detailHref('svc', l.consumer)}>{l.consumer}</a><span class="r"><Sw status={l.breaking ? 'err' : 'warn'} title={l.message}>{l.breaking ? 'breaks' : 'warning'}</Sw></span><span class="s">{l.configuration} · {l.message}</span></li>{/each}</ul>{/if}
  {#if !rebinds.length && !lines.length && !p.movesTo}<p class="more">The change leaves every consumer as portable as it was.</p>{/if}
</div></details></div>
