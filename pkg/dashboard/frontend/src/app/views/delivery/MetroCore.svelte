<script lang="ts" generics="R extends { id: string; name: string }, L extends { id: string; name: string; path: string[] }">
  import { plural } from '../../kit/kit.ts';
  import { mayClose } from '../../kit/keep.ts';
  import { figAttrs } from '../../data/figures.ts';
  // metroCore() in live mode: stations once, one coloured line per ladder with its own dash, markers on the
  // segments, the legend, the semantic zoom (?focus=env:… or ladder:…) and the list that replaces the map on phones.
  // Delivery passes what a station, a segment marker and the zoomed card show; the layout, lines, legend and zoom are here.
  import type { Snippet } from 'svelte';
  import IsoStage from '../../iso/IsoStage.svelte';
  import type { Scene } from '../../iso/geo.ts';
  import { mLayout, mkPos, mtFit, mtPlace, mUnder, mFHref, mZoomOut, ladderHref, LINE_DASH, type MFocus } from './delivery.ts';
  type Props = {
    G: { rungs: R[]; lads: L[] }; F: MFocus; mode?: string; root?: string; top?: number; gapY?: number;
    estH?: (r: R) => number;
    stationCls?: (r: R) => string; stationAttrs?: (r: R) => Record<string, string>; station: Snippet<[R, L[]]>;
    marker: Snippet<[L, number, string, string, string, boolean, string]>;
    legendMeta?: (l: L) => string; legendFig?: Snippet<[L]>; listMeta: (r: R, ls: L[]) => string; card: Snippet<[NonNullable<MFocus>]>;
    // the builder's own controls: a legend entry after the ladders and a button at the end of the bar
    legendExtra?: Snippet; barExtra?: Snippet;
    // a ladder's zoom drawn in isometric instead of the zoomed map (Build's one-ladder drill)
    iso?: (ladder: string) => { label: string; build: () => Scene } | null;
    // the scene filtered to one service (#706 4.1, its page and its Stage pages): G holds only its lanes and the environments
    // its Stages run in, each station is its Stage, read-only: no zoom, and a lane opens its ladder on Delivery. Narrow, it
    // draws the list alone, each item its station, so a station is drawn once whatever the width
    service?: string;
  };
  let { G, F, mode = 'live', root = 'Platform', top: top0 = 46, gapY = 54, estH, stationCls, stationAttrs, station, marker, legendMeta, legendFig, listMeta, card, legendExtra, barExtra, iso, service }: Props = $props();
  const isoL = $derived(F?.ladder && iso ? iso(F.ladder) : null);
  // the real station heights of THIS map, measured again on every layout pass (never kept across mounts)
  const mh = $state<Record<string, number>>({});
  let hov = $state<string | null>(null);
  // a map whose columns cannot each hold a station side by side is read as the list instead (as on a phone): stations never
  // overlap, however many environments deep the ladders run, and neither do the markers between them: each column also holds
  // a gate marker beside its station, as two stations side by side leave no room for one
  const MT_COL = 260;
  let ww = $state(0);
  let host: HTMLDivElement;
  const Y = $derived(mLayout(G));
  const C = $derived(Y.cols.length || 1);
  // the one-service scene is a list when the map would be hidden (.mt-wrap.narrow, or the 820px container query)
  const svcList = $derived(!!service && ww > 0 && ww < Math.max(C * MT_COL, 821));
  // the lanes the drawing lays out side by side (geometry, never a figure it draws)
  const n = $derived.by(() => G.lads.length);
  const FL = $derived(F?.ladder ? G.lads.find((l) => l.id === F.ladder) ?? null : null);
  const est = (r: R) => mh[r.id] || (estH ? estH(r) : 64);
  const geo = $derived.by(() => {
    const rowH = Array.from({ length: Y.rows }, (_, ri) => Math.max(64, ...G.rungs.filter((r) => Y.pos[r.id]?.r === ri).map(est)));
    const rowY: number[] = []; let acc = top0; rowH.forEach((h, ri) => { rowY[ri] = acc + h / 2; acc += h + gapY; });
    return { rowY, H: Math.max(acc - gapY + 18, top0 + 64) };
  });
  const xp = (id: string) => ((Y.pos[id].c + 0.5) / C) * 100;
  const yp = (id: string) => geo.rowY[Y.pos[id].r];
  const H = $derived(geo.H);
  const ladIn = (id: string) => G.lads.filter((l) => l.path.includes(id));
  // lines of many ladders stay at most 42px apart in all, so 40 ladders run as one band beside their stations
  const offY = (k: number) => (k - (n - 1) / 2) * Math.min(7, 42 / Math.max(1, n - 1));
  // a step that skips a column runs along the gap between two rows, never through the stations of the columns it skips
  // (unified audit round 1, U11: main was drawn through prod-eu): it leaves its column, follows the row gap and comes back
  const seg1 = (k: number, a: string, b: string) => {
    if (!Y.pos[a] || !Y.pos[b]) return '';
    const x1 = xp(a) * 10, x2 = xp(b) * 10, y1 = yp(a) + offY(k), y2 = yp(b) + offY(k), xm = (x1 + x2) / 2;
    if (Y.pos[b].c - Y.pos[a].c <= 1) return `M${x1},${y1} C${xm},${y1} ${xm},${y2} ${x2},${y2}`;
    const ra = Y.pos[a].r, rb = Y.pos[b].r, r = ra === rb ? (ra + 1 < Y.rows ? ra : ra - 1) : Math.min(ra, rb);
    const yg = (r < 0 ? geo.rowY[0] - 48 : (geo.rowY[r] + geo.rowY[r + 1]) / 2) + offY(k), w = 500 / C, xa = x1 + w, xb = x2 - w;
    return `M${x1},${y1} C${x1 + w * 0.7},${y1} ${x1 + w * 0.3},${yg} ${xa},${yg} L${xb},${yg} C${x2 - w * 0.3},${yg} ${x2 - w * 0.7},${y2} ${x2},${y2}`;
  };
  const segs = (l: L, k: number) => l.path.slice(1).map((b, i) => ({ a: l.path[i], b, d: seg1(k, l.path[i], b) })).filter((s) => s.d);
  // markers: one per ladder per segment, first estimated on its own line; mtPlace then places each one for real (first = the
  // step's first ladder, which also carries the step's chip)
  const MK = $derived.by(() => {
    const seen = new Set<string>();
    return G.lads.flatMap((l, k) => l.path.slice(1).map((b, i) => [l, k, l.path[i], b] as const)).filter(([, , a, b]) => Y.pos[a] && Y.pos[b]).map(([l, k, a, b]) => { const key = `${a}>${b}`; const first = !seen.has(key); seen.add(key); return { l, k, a, b, first, ...mkPos(xp(a), xp(b), yp(a) + offY(k), yp(b) + offY(k), 50 / C) }; });
  });
  const on = (r: R) => (F ? (F.env ? F.env === r.id : !!FL?.path.includes(r.id)) : true);
  // the middle of a ladder's stations: where a ladder focus zooms to (a layout point, no figure)
  const centroid = (ids: readonly string[]) => { let sx = 0, sy = 0; for (const id of ids) { sx += xp(id); sy += yp(id); } return [sx / ids.length, sy / ids.length]; };
  const zc = $derived(F && (F.env ? Y.pos[F.env] && [xp(F.env), yp(F.env), 1.8] : FL?.path.length ? [...centroid(FL.path), 1.25] : null));
  const nm = (id: string) => G.rungs.find((r) => r.id === id)?.name || id;
  const hint = $derived(!!F && !localStorage.getItem('pacto-zoom-hint'));
  // The one layout pass, whatever drew the map (first paint, new data, a change that moved, a live refresh, a reload, back or
  // forward, a resize): measure the stations (one that grew lays the rows out again and comes back here), then place every
  // marker on its own segment, or, zoomed, take the map's buttons out of the tab order and clear text under the card.
  let raf = 0;
  function relayout() {
    cancelAnimationFrame(raf);
    raf = requestAnimationFrame(() => {
      if (!host || mtFit(host, mh)) return;
      if (F) { host.querySelectorAll('.mt-map button').forEach((b) => b.setAttribute('tabindex', '-1')); mUnder(); } else mtPlace(host);
    });
  }
  // Svelte rewrites a marker's estimated style when the layout changes, so every layout change runs the pass again
  $effect(() => { void MK; void F; relayout(); });
  // and so does anything else that moves or resizes what is drawn: the window or a scrollbar resizing the map, and any content
  // that changes in place (a change advancing, a gate holding, a counter). mtPlace only writes attributes, which are not watched.
  $effect(() => {
    if (!host) return;
    const ro = new ResizeObserver(() => relayout()); ro.observe(host);
    const mo = new MutationObserver(() => relayout()); mo.observe(host, { childList: true, subtree: true, characterData: true });
    return () => { cancelAnimationFrame(raf); ro.disconnect(); mo.disconnect(); };
  });
  // clicks: a station zooms in on it, a legend entry on its ladder; inside a zoom, Back or a click outside the card zooms out
  function onclick(e: MouseEvent) {
    const t = e.target as Element;
    if (t.closest('[data-mup]')) { e.preventDefault(); if (mayClose()) mZoomOut(F); return; }
    const st = t.closest<HTMLElement>('[data-mst]'); if (st && !t.closest('.mt-card')) { location.hash = mFHref('env:' + st.dataset.mst); return; }
    const hl = t.closest<HTMLElement>('.mt-lb[data-mhl]'); if (hl) { location.hash = service ? ladderHref(hl.dataset.mhl!) : mFHref('ladder:' + hl.dataset.mhl); return; }
    // a click on the ladder's isometric drawing (its zoom, Fit, Models or a model) acts there, never zooms out of the ladder
    if (F && t.closest('.mt-wrap.zoomed .mt-zoomc') && !t.closest('.mt-card, .iso-stage')) { e.preventDefault(); if (mayClose()) mZoomOut(F); }
  }
  function onkeydown(e: KeyboardEvent) {
    const t = e.target as Element;
    if (e.key !== 'Escape' || !F || document.querySelector('#dlg-root .dlg') || t.closest?.('textarea, .ovm[open], [aria-expanded="true"]') || (t.matches?.('input:not([type=checkbox]):not([type=radio])') && (t as HTMLInputElement).value)) return;
    e.preventDefault(); if (mayClose()) mZoomOut(F);
  }
  const over = (e: Event) => { const c = (e.target as Element).closest?.<HTMLElement>('.mt-lb[data-mhl], .mt-map:not(.z) .mt-l[data-mhl]'); if (c) hov = c.dataset.mhl!; };
  const out = (e: Event) => { if ((e.target as Element).closest?.('.mt-lb[data-mhl], .mt-map:not(.z) .mt-l[data-mhl]')) hov = null; };
</script>

<svelte:window onkeydown={onkeydown} />
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions, a11y_mouse_events_have_key_events -->
<div class="metro{mode ? ' metro-' + mode : ''}" data-svc-scene={service} bind:this={host} {onclick} onmouseover={over} onfocusin={over} onmouseout={out} onfocusout={out}>{#if !(mode === 'live' && !F)}<div class="mt-bar"><div>{#if !(mode === 'live' && !F)}<nav class="mt-crumb" aria-label="Map focus"><a href={mFHref('')} aria-current={F ? undefined : 'page'}>{root}</a>{#if F} <span aria-hidden="true">›</span> {#if F.b}<a href={mFHref(F.a)}>{F.env ? nm(F.env) : FL?.name || F.ladder || F.a.replace(/^gb:/, '◆ ').replace(/^(ins:.*|new:env)$/, 'New environment').replace(/^new:gate$/, 'New gate')}</a> <span aria-hidden="true">›</span> <span aria-current="page">{(F.gate || '').split(':').pop()?.replace('>', ' → ')}</span>{:else}<span aria-current="page">{F.env ? nm(F.env) : FL?.name || F.ladder || F.a.replace(/^gb:/, '◆ ').replace(/^(ins:.*|new:env)$/, 'New environment').replace(/^new:gate$/, 'New gate')}</span>{/if}{/if}</nav>{/if}{#if hint}<p class="more mt-hint visually-hidden">Click outside or press Esc to go back to the map</p>{/if}</div>{#if barExtra}{@render barExtra()}{/if}</div>{/if}{#if !F}<ul class="mt-leg" aria-label="Ladders">{#each G.lads as l, k (l.id)}<li class="l{k % 6}"><button type="button" class="mt-lb" data-mhl={l.id} title={service ? `Open the ${l.name} ladder ${service} follows in Delivery` : `Open the ${l.name} ladder`}><svg width="34" height="10" aria-hidden="true"><line x1="1" y1="5" x2="33" y2="5" stroke-dasharray={LINE_DASH[k % 6]}/></svg><b>{l.name}</b><span class="more">{#if legendFig}{@render legendFig(l)}{:else}{legendMeta ? legendMeta(l) : l.path.join(' → ')}{/if}</span></button></li>{/each}{#if legendExtra}{@render legendExtra()}{/if}</ul>{/if}<div class="mt-wrap{F ? ' zoomed' : ''}{F?.ladder ? ' zl' : ''}{ww && ww < C * MT_COL ? ' narrow' : ''}" bind:clientWidth={ww}><div class="mt-zoomc" style={F ? `min-block-size:${H}px` : undefined}>{#if !svcList}<div class="mt-map{zc ? ' z' : ''}" style="--cols:{C};block-size:{H}px;{zc ? `--zx:${zc[0]}%;--zy:${zc[1]}px;--zs:${zc[2]};--zh:${H}px` : ''}" aria-hidden={F ? 'true' : undefined} data-vqa-overlay={F ? '1' : undefined} hidden={!!isoL}><svg class="mt-lines" viewBox="0 0 1000 {H}" preserveAspectRatio="none" style="block-size:{H}px" aria-hidden="true">{#each G.lads as l, k (l.id)}<g class="mt-l l{k % 6}{!zc && hov && hov !== l.id ? ' dim' : ''}{!zc && hov === l.id ? ' hl' : ''}" data-mhl={l.id}>{#each segs(l, k) as s (s.a + '>' + s.b)}<path class="mt-hit" data-gdrop="{l.id}|{s.a}>{s.b}" d={s.d}/>{/each}{#each segs(l, k) as s (s.a + '>' + s.b)}<path class="mt-p" data-seg="{s.a}>{s.b}" d={s.d} stroke-dasharray={LINE_DASH[k % 6]}/>{/each}</g>{/each}</svg>{#each MK as m (m.l.id + '|' + m.a + '>' + m.b)}{@render marker(m.l, m.k, m.a, m.b, `left:${m.x}%;top:${m.y}px`, m.first, `${m.l.id}|${m.a}>${m.b}`)}{/each}{#each G.rungs as r (r.id)}<div class="mt-st{on(r) ? '' : ' off'}{F?.env === r.id ? ' fz' : ''}{stationCls ? stationCls(r) : ''}" {...stationAttrs ? stationAttrs(r) : {}} data-mh="{r.id}|{est(r)}" style="left:{xp(r.id)}%;top:{yp(r.id)}px">{@render station(r, ladIn(r.id))}</div>{/each}</div>{/if}{#if isoL}<IsoStage cls="iso-fig" label={isoL.label} build={isoL.build} />{/if}{#if F}{@render card(F)}{/if}</div>{#if !F && (!service || svcList)}<ul class="mt-list" aria-label="Environments">{#each G.rungs as r (r.id)}<li class="mt-li">{#if service}{@render station(r, ladIn(r.id))}{:else}<button type="button" class="mt-sb" data-mst={r.id}><b>{r.name}</b><span class="more">{listMeta(r, ladIn(r.id))}</span></button>{/if}</li>{/each}</ul>{/if}</div></div>
