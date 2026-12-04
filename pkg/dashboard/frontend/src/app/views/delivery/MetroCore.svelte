<script lang="ts" generics="R extends { id: string; name: string }, L extends { id: string; name: string; path: string[] }">
  import { plural } from '../../kit/kit.ts';
  // The mockup's metroCore() in live mode: stations once, one coloured line per ladder with its own dash, markers on the
  // segments, the legend, the semantic zoom (?focus=env:… or ladder:…) and the list that replaces the map on phones.
  // Delivery passes what a station, a segment marker and the zoomed card show; the layout, lines, legend and zoom are here.
  import type { Snippet } from 'svelte';
  import { mLayout, mkPos, mtFit, mtPlace, mUnder, mFHref, mZoomOut, MT_H, LINE_DASH, type MFocus } from './delivery.ts';
  type Props = {
    G: { rungs: R[]; lads: L[] }; F: MFocus; mode?: string; root?: string; top?: number; gapY?: number;
    estH?: (r: R) => number; markH?: (a: string, b: string) => number;
    stationCls?: (r: R) => string; stationAttrs?: (r: R) => Record<string, string>; station: Snippet<[R, L[]]>;
    marker: Snippet<[L, number, string, string, string, boolean, string]>;
    legendMeta?: (l: L) => string; listMeta: (r: R, ls: L[]) => string; card: Snippet<[NonNullable<MFocus>]>;
    // the builder's own controls: a legend entry after the ladders and a button at the end of the bar
    legendExtra?: Snippet; barExtra?: Snippet;
  };
  let { G, F, mode = 'live', root = 'Platform', top: top0 = 46, gapY = 54, estH, markH, stationCls, stationAttrs, station, marker, legendMeta, listMeta, card, legendExtra, barExtra }: Props = $props();
  // after paint the real station heights are remembered (MT_H) and the map lays out once more
  let fitV = $state(0);
  let hov = $state<string | null>(null);
  let host: HTMLDivElement;
  const Y = $derived(mLayout(G));
  const C = $derived(Y.cols.length || 1);
  const n = $derived(G.lads.length);
  const FL = $derived(F?.ladder ? G.lads.find((l) => l.id === F.ladder) ?? null : null);
  const est = (r: R) => MT_H[`${mode}:${r.id}`] || (estH ? estH(r) : 64);
  const geo = $derived.by(() => {
    void fitV;
    const rowH = Array.from({ length: Y.rows }, (_, ri) => Math.max(64, ...G.rungs.filter((r) => Y.pos[r.id]?.r === ri).map(est)));
    const rowY: number[] = []; let acc = top0; rowH.forEach((h, ri) => { rowY[ri] = acc + h / 2; acc += h + gapY; });
    return { rowY, H: Math.max(acc - gapY + 18, top0 + 64) };
  });
  const xp = (id: string) => ((Y.pos[id].c + 0.5) / C) * 100;
  const yp = (id: string) => geo.rowY[Y.pos[id].r];
  const H = $derived(geo.H);
  const ladIn = (id: string) => G.lads.filter((l) => l.path.includes(id));
  const offY = (k: number) => (k - (n - 1) / 2) * 7;
  const seg1 = (k: number, a: string, b: string) => { if (!Y.pos[a] || !Y.pos[b]) return ''; const x1 = xp(a) * 10, x2 = xp(b) * 10, y1 = yp(a) + offY(k), y2 = yp(b) + offY(k), xm = (x1 + x2) / 2; return `M${x1},${y1} C${xm},${y1} ${xm},${y2} ${x2},${y2}`; };
  const segs = (l: L, k: number) => l.path.slice(1).map((b, i) => ({ a: l.path[i], b, d: seg1(k, l.path[i], b) })).filter((s) => s.d);
  // markers: one per segment, the first ladder over a shared step draws its gates; markers sharing a gap stack without overlapping
  const MK = $derived.by(() => {
    const seen = new Set<string>();
    const out = G.lads.flatMap((l, k) => l.path.slice(1).map((b, i) => [l, k, l.path[i], b] as const)).filter(([, , a, b]) => Y.pos[a] && Y.pos[b]).map(([l, k, a, b]) => { const key = `${a}>${b}`; const first = !seen.has(key); seen.add(key); return { l, k, a, b, first, ...mkPos(xp(a), xp(b), yp(a) + offY(k), yp(b) + offY(k), 50 / C), h: first && markH ? markH(a, b) : 30 }; });
    const byX = new Map<string, typeof out>(); out.filter((m) => m.first).forEach((m) => { const g = m.x.toFixed(2); byX.set(g, (byX.get(g) || []).concat(m)); });
    for (const Lm of byX.values()) { Lm.sort((p, q) => p.y - q.y); for (let i = 1; i < Lm.length; i++) { const min = Lm[i - 1].y + (Lm[i - 1].h + Lm[i].h) / 2 + 6; if (Lm[i].y < min) Lm[i].y = min; } }
    return out;
  });
  const on = (r: R) => (F ? (F.env ? F.env === r.id : !!FL?.path.includes(r.id)) : true);
  const zc = $derived(F && (F.env ? Y.pos[F.env] && [xp(F.env), yp(F.env), 1.8] : FL?.path.length ? [FL.path.reduce((s, id) => s + xp(id), 0) / FL.path.length, FL.path.reduce((s, id) => s + yp(id), 0) / FL.path.length, 1.25] : null));
  const nm = (id: string) => G.rungs.find((r) => r.id === id)?.name || id;
  const hint = $derived(!!F && !localStorage.getItem('pacto-zoom-hint'));
  // after every layout: remember real heights (lay out again once), place the markers on their segments, clear text under the card,
  // and take the zoomed map's buttons out of the tab order (the card holds the focus)
  $effect(() => {
    void G; void F; void fitV;
    const id = requestAnimationFrame(() => {
      if (!host) return;
      if (fitV < 2 && mtFit(host)) { fitV++; return; }
      if (F) host.querySelectorAll('.mt-map button').forEach((b) => b.setAttribute('tabindex', '-1')); else { mtPlace(host); }
      if (F) mUnder();
    });
    return () => cancelAnimationFrame(id);
  });
  // the markers sit in pixels on lines drawn in the map's own units: whenever the map changes size (the window, a scrollbar
  // that appears once the sections under it draw, the sidebar folding) they are placed again on their segments
  $effect(() => {
    if (!host) return;
    let id = 0;
    const ro = new ResizeObserver(() => { cancelAnimationFrame(id); id = requestAnimationFrame(() => host && !F && mtPlace(host)); });
    ro.observe(host);
    return () => { cancelAnimationFrame(id); ro.disconnect(); };
  });
  // clicks: a station zooms in on it, a legend entry on its ladder; inside a zoom, Back or a click outside the card zooms out
  function onclick(e: MouseEvent) {
    const t = e.target as Element;
    if (t.closest('[data-mup]')) { e.preventDefault(); mZoomOut(F); return; }
    const st = t.closest<HTMLElement>('[data-mst]'); if (st && !t.closest('.mt-card')) { location.hash = mFHref('env:' + st.dataset.mst); return; }
    const hl = t.closest<HTMLElement>('.mt-lb[data-mhl]'); if (hl) { location.hash = mFHref('ladder:' + hl.dataset.mhl); return; }
    if (F && t.closest('.mt-wrap.zoomed .mt-zoomc') && !t.closest('.mt-card')) { e.preventDefault(); mZoomOut(F); }
  }
  function onkeydown(e: KeyboardEvent) {
    const t = e.target as Element;
    if (e.key !== 'Escape' || !F || document.querySelector('#dlg-root .dlg') || t.closest?.('textarea, details.ovm[open], [aria-expanded="true"]') || (t.matches?.('input:not([type=checkbox]):not([type=radio])') && (t as HTMLInputElement).value)) return;
    e.preventDefault(); mZoomOut(F);
  }
  const over = (e: Event) => { const c = (e.target as Element).closest?.<HTMLElement>('.mt-lb[data-mhl], .mt-map:not(.z) .mt-l[data-mhl]'); if (c) hov = c.dataset.mhl!; };
  const out = (e: Event) => { if ((e.target as Element).closest?.('.mt-lb[data-mhl], .mt-map:not(.z) .mt-l[data-mhl]')) hov = null; };
</script>

<svelte:window onkeydown={onkeydown} />
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions, a11y_mouse_events_have_key_events -->
<div class="metro{mode ? ' metro-' + mode : ''}" bind:this={host} {onclick} onmouseover={over} onfocusin={over} onmouseout={out} onfocusout={out}>{#if !(mode === 'live' && !F)}<div class="mt-bar"><div>{#if !(mode === 'live' && !F)}<nav class="mt-crumb" aria-label="Map focus"><a href={mFHref('')} aria-current={F ? undefined : 'page'}>{root}</a>{#if F} <span aria-hidden="true">›</span> {#if F.b}<a href={mFHref(F.a)}>{F.env ? nm(F.env) : FL?.name || F.ladder || F.a.replace(/^gb:/, '◆ ')}</a> <span aria-hidden="true">›</span> <span aria-current="page">{(F.gate || '').split(':').pop()?.replace('>', ' → ')}</span>{:else}<span aria-current="page">{F.env ? nm(F.env) : FL?.name || F.ladder || F.a.replace(/^gb:/, '◆ ')}</span>{/if}{/if}</nav>{/if}{#if hint}<p class="more mt-hint">Click outside or press Esc to go back to the map</p>{/if}</div>{#if barExtra}{@render barExtra()}{/if}</div>{/if}{#if !F}<ul class="mt-leg" aria-label="Ladders">{#each G.lads as l, k (l.id)}<li class="l{k % 6}"><button type="button" class="mt-lb" data-mhl={l.id} title="Open the {l.name} ladder"><svg width="34" height="10" aria-hidden="true"><line x1="1" y1="5" x2="33" y2="5" stroke-dasharray={LINE_DASH[k % 6]}/></svg><b>{l.name}</b><span class="more">{legendMeta ? legendMeta(l) : `${plural(l.path.length, 'step')}`}</span></button></li>{/each}{#if legendExtra}{@render legendExtra()}{/if}</ul>{/if}<div class="mt-wrap{F ? ' zoomed' : ''}{F?.ladder ? ' zl' : ''}"><div class="mt-zoomc" style={F ? `min-block-size:${H}px` : undefined}><div class="mt-map{zc ? ' z' : ''}" style="--cols:{C};block-size:{H}px;{zc ? `--zx:${zc[0]}%;--zy:${zc[1]}px;--zs:${zc[2]};--zh:${H}px` : ''}" aria-hidden={F ? 'true' : undefined} data-vqa-overlay={F ? '1' : undefined}><svg class="mt-lines" viewBox="0 0 1000 {H}" preserveAspectRatio="none" style="block-size:{H}px" aria-hidden="true">{#each G.lads as l, k (l.id)}<g class="mt-l l{k % 6}{!zc && hov && hov !== l.id ? ' dim' : ''}{!zc && hov === l.id ? ' hl' : ''}" data-mhl={l.id}>{#each segs(l, k) as s (s.a + '>' + s.b)}<path class="mt-hit" data-gdrop="{l.id}|{s.a}>{s.b}" d={s.d}/>{/each}{#each segs(l, k) as s (s.a + '>' + s.b)}<path class="mt-p" data-seg="{s.a}>{s.b}" d={s.d} stroke-dasharray={LINE_DASH[k % 6]}/>{/each}</g>{/each}</svg>{#each MK as m (m.l.id + '|' + m.a + '>' + m.b)}{@render marker(m.l, m.k, m.a, m.b, `left:${m.x}%;top:${m.y}px`, m.first, `${m.l.id}|${m.a}>${m.b}`)}{/each}{#each G.rungs as r (r.id)}<div class="mt-st{on(r) ? '' : ' off'}{F?.env === r.id ? ' fz' : ''}{stationCls ? stationCls(r) : ''}" {...stationAttrs ? stationAttrs(r) : {}} data-mh="{mode}:{r.id}|{est(r)}" style="left:{xp(r.id)}%;top:{yp(r.id)}px">{@render station(r, ladIn(r.id))}</div>{/each}</div>{#if F}{@render card(F)}{/if}</div>{#if !F}<ul class="mt-list" aria-label="Environments">{#each G.rungs as r (r.id)}<li class="mt-li"><button type="button" class="mt-sb" data-mst={r.id}><b>{r.name}</b><span class="more">{listMeta(r, ladIn(r.id))}</span></button></li>{/each}</ul>{/if}</div></div>
