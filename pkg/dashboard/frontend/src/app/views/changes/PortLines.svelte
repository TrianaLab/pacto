<script lang="ts">
  // The impact panel's portability section (#600 M15a, CI11): the adapters an implementing offering's change rebinds,
  // with the live resources the old adapter holds there (rebinding over one breaks: a resource keeps its adapter until a
  // person moves it), and each consumer configuration the change reaches, breaking or a warning, with why.
  import { detailHref, plural } from '../../kit/kit.ts';
  import type { ProductImpact } from '../../../lib/api.ts';
  let { p }: { p: NonNullable<ProductImpact['portability']> } = $props();
  const rebinds = $derived(p.rebinds ?? []), lines = $derived(p.lines ?? []);
</script>

<div class="folds"><details class="fold" id="chg-port" open={rebinds.some((r) => r.live?.length) || lines.some((l) => l.breaking)}><summary><b>Portability</b><span class="more">{plural(rebinds.length, 'rebind')} · {plural(lines.length, 'consumer line')}{p.offering ? ` · ${p.offering}` : ''}</span></summary><div class="fold-b">
  {#if p.movesTo}<p class="more">Its consumers move to <a href="#/offerings/{encodeURIComponent(p.movesTo)}">{p.movesTo}</a>.</p>{/if}
  {#if rebinds.length}<ul class="rows" data-rebinds="1">{#each rebinds as r (r.at)}<li><span class="t1 mono">{r.at}</span><span class="r">{#if r.live?.length}<span class="stw"><span class="g g-err" aria-hidden="true">✕</span>{plural(r.live.length, 'live resource')} keep the old adapter</span>{:else}<span class="stw"><span class="g g-ok" aria-hidden="true">✓</span>no live resource</span>{/if}</span><span class="s">{r.from || 'none'} → {r.to || 'none'}</span></li>{/each}</ul>{/if}
  {#if lines.length}<ul class="rows" data-port-lines="1">{#each lines as l (l.consumer + l.configuration + l.code)}<li><a class="t1" href={detailHref('svc', l.consumer)}>{l.consumer}</a><span class="r"><span class="stw" title={l.message}><span class="g g-{l.breaking ? 'err' : 'warn'}" aria-hidden="true">{l.breaking ? '✕' : '▲'}</span>{l.breaking ? 'breaks' : 'warning'} <span class="mono">{l.code}</span></span></span><span class="s">{l.configuration} · {l.message}</span></li>{/each}</ul>{/if}
  {#if !rebinds.length && !lines.length && !p.movesTo}<p class="more">The change leaves every consumer as portable as it was.</p>{/if}
</div></details></div>
