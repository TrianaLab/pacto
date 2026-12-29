<script module lang="ts">
  export type FocusEdge = { label?: string; style?: 'solid' | 'dash' | 'dot'; tone?: string; pk?: string; href?: string };
  export type FocusNode = { label: string; sub?: string; tone?: string; ent?: string; href?: string; drill?: string; pk?: string; mark?: boolean; muted?: boolean; more?: boolean; grp?: string; edge?: FocusEdge };
  export type FocusSpec = { center: { label: string; sub?: string; tone?: string; ent?: string; href?: string }; left?: FocusNode[]; right?: FocusNode[]; lt?: string; rt?: string; rtFig?: { key?: string; total: number }; lu?: string; ru?: string };
  // lu, ru (R11-24, RC40): what one node of each side is ("service"), so a side's rest reads "+4 more services"; 'item' when unsaid
  // rtFig: the registry fact the right side's heading counts (its fact key and total), drawn as its data-fact
  let focusSeq = 0;
</script>

<script lang="ts">
  import { toneColor, glyphOf, toneSaid } from '../data/states.ts';
  import { figAttrs } from '../data/figures.ts';
  // focus()/drawFocus(): one renderer for every detail page and every drill level. Left nodes point at the
  // centre, the centre points at right nodes. Drawn in real pixels and laid out again when its width changes; under
  // 640 px it stacks (callers above, the subject, then what it reaches). A list longer than seven shows six and a
  // "more" node. dp is the drill path the page is on: a node with a drill step extends it.
  import { fitTxt, fitW, wrap2, wrapAll } from './focus.ts';
  import { withQ, pathOf, detailHref, plural } from './kit.ts';
  import { pluralOf } from '../../lib/format.ts';
  import { getContext } from 'svelte';
  import { focusScene, ISO_DETAIL } from '../iso/scenes.ts';
  import type { Scene } from '../iso/geo.ts';
  // fit: the drawing takes the width its content needs (up to its box) and is centred, instead of spreading over the box;
  // the default for every drawing (#600 M15o2), fit={false} spreads it over the box
  let { spec, dp = [], width, fit = true }: { spec: FocusSpec; dp?: string[]; width?: number; fit?: boolean } = $props();
  // on a focused entity page the figure draws this spec in isometric (focusScene)
  const fig = getContext<{ offer: (x: { label: string; build: () => Scene }) => void } | undefined>('fig-iso');
  $effect(() => { const p = pathOf(); if (fig && ISO_DETAIL.test(p)) fig.offer({ label: `${spec.center.label} in context`, build: () => focusScene(spec, p.startsWith('/golden-paths/') ? 'golden-path' : p.startsWith('/people/') ? 'owner' : null) }); });
  const id = 'f' + ++focusSeq;
  let cw0 = $state(0);
  // the box's width as soon as it is in the page, so the first draw is already the measured one: bind:clientWidth
  // answers a frame later (and never inside a closed fold), and a drawing that grows after it reads as drawn shifts
  // the page under the reader
  const seen = (n: HTMLElement) => { if (n.clientWidth) cw0 = n.clientWidth; };
  const W0 = $derived(Math.max(280, width ?? cw0));
  const narrow = $derived(W0 < 640);
  // a side longer than seven shows six and a "More items" node that opens the rest in the drawing's own panel (#600 M15r):
  // never a silent cap and never a table; how many is the list's own figure, never a drawing's (one figure, one place)
  const cap = (a: FocusNode[], u = 'item'): FocusNode[] => (a.length > 7 ? a.slice(0, 6).concat([{ label: `More ${pluralOf(u)}`, sub: 'open the list', tone: 'none', more: true }]) : a);
  // R13-21 (RC40): a side whose fact holds more than it draws ends on a 'More' node for the rest, so the drawing never reads
  // as the whole ("3 consumers" over two names)
  const withRest = (a: FocusNode[], f?: { total: number }, u = 'item'): FocusNode[] => (f && f.total > a.length ? a.concat([{ label: `More ${pluralOf(u)}`, sub: 'not named by this answer', tone: 'unknown' }]) : a);
  let panel = $state<'l' | 'r' | null>(null);
  const rest = $derived(panel ? ((panel === 'l' ? spec.left : spec.right) ?? []).slice(6) : []);
  const togglePanel = (side: 'l' | 'r') => (panel = panel === side ? null : side);

  type Label = [x: number, y: number, anchor: 'start' | 'end', px: number];
  type Item =
    | { k: 't'; x: number; y: number; end?: boolean; cls: string; text: string; fig?: { key?: string; total: number } }
    | { k: 'edge'; x0: number; y0: number; x1: number; y1: number; e: FocusEdge; at?: Label }
    | { k: 'rail'; d: string; stroke: string; arrow: boolean }
    | { k: 'node'; n: FocusNode; x: number; y: number; w: number; h: number; side: 'l' | 'r' }
    | { k: 'center'; x: number; y: number; w: number; h: number };

  // a marked node's label lines and its height: every line of the label, then its code on a line of its own
  const markLines = (n: FocusNode, w: number) => wrapAll(n.label, (glyphOf(n.tone || 'none') ? w - 40 : w - 20), 7.4);
  const subLines = (n: FocusNode, w: number) => (n.sub ? wrapAll(n.sub, w - 18, 6.2) : []);
  // the centre's sub, every line of it (its fit floor: wrapped whole, never cut)
  const cSub = (w: number) => (spec.center.sub ? wrapAll(spec.center.sub, w - 16, 6.2) : []);
  const markH = (n: FocusNode, w: number) => (n.mark ? markLines(n, w).length * 16 + subLines(n, w).length * 14 + (n.sub ? 8 : 0) + 12 : 0);
  const layout = $derived.by(() => {
    const L = cap(spec.left || [], spec.lu), R = cap(withRest(spec.right || [], spec.rtFig, spec.ru), spec.ru); const out: Item[] = []; let H: number; let W = W0;
    if (!narrow) {
      const need = Math.max(0, ...L.concat(R).map((n) => fitW(n.label, 7.4) / 2 + 52)); // wide enough that two lines hold the longest name, up to 30% of the width
      let nw = Math.min(Math.max(250, Math.min(need, W * 0.3)), Math.max(170, W * 0.22, Math.min(need, W * 0.3))), cw = Math.min(260, Math.max(180, W * 0.22)), nh = 46;
      const gp = 14, top = 26;
      // fit: every edge label keeps its whole slot between a node and the centre (the nodes give up width for it, down to
      // 150 px), nodes are tall enough for two lines and a code, and the drawing is as wide as that and no wider
      if (fit) {
        const sides = (L.length ? 1 : 0) + (R.length ? 1 : 0), slot = Math.min(200, Math.max(72, ...L.concat(R).map((n) => fitW(n.edge?.label || '', 6.4) + 36)));
        cw = 190; nh = 56; nw = Math.max(150, Math.min(nw, sides ? (W - cw) / sides - slot - 24 : nw));
        // a marked (failing) node shows its code whole: the nodes widen to it, as far as the box allows
        const codeW = Math.max(0, ...L.concat(R).filter((n) => n.mark && n.sub).map((n) => fitW(n.sub!, 6.2) + 28));
        nw = Math.max(nw, Math.min(codeW, sides ? (W - cw) / sides - 96 : nw));
        W = Math.min(W, cw + sides * (nw + slot + 24));
      }
      // a marked node wraps its whole label: every node of the drawing is as tall as the tallest one needs
      nh = Math.max(nh, ...L.concat(R).map((n) => markH(n, nw)));
      // revisions grouped on the left, and checks grouped by verdict on the right (R13-16): a heading above each group
      const offs = (A: FocusNode[]) => { let g0: string | null = null, x = 0; return { at: A.map((n) => { if (n.grp && n.grp !== g0) { g0 = n.grp; x += 22; } return x; }), sum: () => x }; };
      const oL = offs(L), oR = offs(R), gOff = oL.at, gx = oL.sum(), gOffR = oR.at, rx = oR.sum();
      // the centre's sub wraps whole (its fit floor, R13-16): the box grows a line for each, never a cut "some fail, s…"
      const ch = 64 + Math.max(1, cSub(cw).length) * 14;
      const rows = Math.max(L.length, R.length, 2); H = top + Math.max(rows * (nh + gp), L.length * (nh + gp) + gx, R.length * (nh + gp) + rx, ch + 8) + 8; const cx = fit && !L.length ? 0 : fit && !R.length ? W - cw : (W - cw) / 2, cy = top + (H - top - ch) / 2;
      const gapPx = cx - nw - 24;
      if (spec.lt) out.push({ k: 't', x: 0, y: 14, cls: 'fn-t', text: spec.lt });
      if (spec.rt) out.push({ k: 't', x: W, y: 14, end: true, cls: 'fn-t', text: spec.rt, fig: spec.rtFig });
      const yL = (i: number, n: number, x = 0) => top + ((H - top) - n * (nh + gp) - x) / 2 + i * (nh + gp); const yLL = (i: number) => yL(i, L.length, gx) + gOff[i];
      L.forEach((n, i) => { if (n.grp && (!i || gOff[i] !== gOff[i - 1])) out.push({ k: 't', x: 0, y: yLL(i) - 7, cls: 'fn-t fn-gt', text: n.grp }); });
      L.forEach((n, i) => { const y = yLL(i); out.push({ k: 'edge', x0: nw, y0: y + nh / 2, x1: cx - 2, y1: cy + ch / 2 + (i - (L.length - 1) / 2) * 6, e: n.edge ?? {}, at: [nw + 8, y + nh / 2 - 8, 'start', gapPx] }); });
      const yRR = (i: number) => yL(i, R.length, rx) + gOffR[i];
      R.forEach((n, i) => { if (n.grp && (!i || gOffR[i] !== gOffR[i - 1])) out.push({ k: 't', x: W, y: yRR(i) - 7, end: true, cls: 'fn-t fn-gt', text: n.grp }); });
      R.forEach((n, i) => { const y = yRR(i); out.push({ k: 'edge', x0: cx + cw, y0: cy + ch / 2 + (i - (R.length - 1) / 2) * 6, x1: W - nw - 2, y1: y + nh / 2, e: n.edge ?? {}, at: [W - nw - 14, y + nh / 2 - 9, 'end', gapPx] }); });
      L.forEach((n, i) => out.push({ k: 'node', n, x: 0, y: yLL(i), w: nw, h: nh, side: 'l' }));
      R.forEach((n, i) => out.push({ k: 'node', n, x: W - nw, y: yRR(i), w: nw, h: nh, side: 'r' }));
      out.push({ k: 'center', x: cx, y: cy, w: cw, h: ch });
    } else {
      const nw = W - 28, gp = 10; let y = 0;
      if (spec.lt && L.length) { out.push({ k: 't', x: 28, y: 12, cls: 'fn-t', text: spec.lt }); y = 20; }
      const l0 = y; let pg: string | null = null;
      for (const n of L) {
        if (n.grp && n.grp !== pg) { pg = n.grp; out.push({ k: 't', x: 28, y: y + 12, cls: 'fn-t fn-gt', text: n.grp }); y += 20; }
        const nh = Math.max(44, markH(n, nw));
        out.push({ k: 'rail', d: `M14,${y + nh / 2} H28`, stroke: toneColor(n.edge?.tone || 'none'), arrow: false }, { k: 'node', n, x: 28, y, w: nw, h: nh, side: 'l' }); y += nh + gp;
      }
      const cy = y + (L.length ? 10 : 0);
      if (L.length) out.push({ k: 'rail', d: `M14,${l0 + 22} V${cy + 30} H24`, stroke: 'var(--c-border-strong)', arrow: true });
      const chN = 46 + Math.max(1, cSub(nw).length) * 14;
      out.push({ k: 'center', x: 28, y: cy, w: nw, h: chN });
      y = cy + chN + 16; if (spec.rt && R.length) { out.push({ k: 't', x: 28, y: y + 4, cls: 'fn-t', text: spec.rt, fig: spec.rtFig }); y += 14; }
      let lastH = 44, rg: string | null = null;
      for (const n of R) { if (n.grp && n.grp !== rg) { rg = n.grp; out.push({ k: 't', x: 28, y: y + 12, cls: 'fn-t fn-gt', text: n.grp }); y += 20; } const nh = Math.max(44, markH(n, nw)); lastH = nh; out.push({ k: 'rail', d: `M14,${y + nh / 2} H26`, stroke: toneColor(n.edge?.tone || 'none'), arrow: true }, { k: 'node', n, x: 28, y, w: nw, h: nh, side: 'r' }); y += nh + gp; }
      if (R.length) out.push({ k: 'rail', d: `M14,${cy + chN} V${y - gp - lastH / 2}`, stroke: 'var(--c-border-strong)', arrow: false });
      H = y + 4;
    }
    return { items: out, H, W };
  });

  const said = (n: FocusNode, grp: boolean) => `${grp && n.grp ? n.grp + ', ' : ''}${n.label}${n.edge?.label ? ' (' + n.edge.label + ')' : ''}${n.tone && glyphOf(n.tone) ? ', ' + toneSaid(n.tone) : ''}`;
  // a side with nothing on it says none, never an empty list ("Teams that call it: .")
  const side = (t: string | undefined, l: FocusNode[] | undefined, inc: boolean) => { const s = (l || []).map((n) => said(n, inc)).join('; '); return t ? `${t}: ${s || 'none'}.` : s ? `${s}.` : ''; };
  const summary = $derived([`${spec.center.label}${spec.center.sub ? `, ${spec.center.sub}` : ''}.`, side(spec.lt, spec.left, true), side(spec.rt, spec.right, false)].filter(Boolean).join(' '));
  const hrefOf = (n: FocusNode) => (n.drill ? withQ(pathOf(), { dp: dp.concat(n.drill).join(',') }) : n.href || (n.ent ? detailHref(n.ent.split(':')[0], n.ent.split(':').slice(1).join(':')) : null));
  const marker = `url(#ar-${id})`;
</script>


<div class="focusd" data-focus={id} role="group" aria-label="{spec.center.label} in context" use:seen bind:clientWidth={cw0}><svg class="fsvg" width={layout.W} height={layout.H} viewBox="0 0 {layout.W} {layout.H}" data-fit={fit ? '' : undefined} aria-hidden="false">
<!-- a wrapped label's lines keep the space they broke at between them, so the label reads as one text (a key: value pair) -->
{#snippet tsp(lines: string[], x: number, y: number, lh: number)}{#each lines as l, i (i)}{#if i}{' '}{/if}<tspan {x} y={y + i * lh}>{l}</tspan>{/each}{/snippet}

{#snippet nodeInner(n: FocusNode, x: number, y: number, w: number, h: number, side: 'l' | 'r')}
  {@const tone = n.tone || 'none'}{@const g = glyphOf(tone) || ''}{@const sub = narrow && n.edge?.label ? `${side === 'l' ? '→ ' : ''}${n.edge.label}` : n.sub}
  {@const NL = n.mark ? Object.assign(markLines(n, w), { small: false }) : wrap2(n.label, g ? w - 40 : w - 20, 7.4)}{@const two = NL.length > 1}
  {#if n.mark}<rect {x} {y} width={w} height={h} rx="6" class="fn-box" stroke={toneColor(tone)} stroke-dasharray={tone === 'unknown' || tone === 'inferred' ? '4 3' : undefined}/><text class="fn-l">{@render tsp(NL, x + 10, y + 19, 16)}</text>{#if sub}{@const SL = narrow && n.edge?.label ? [sub] : subLines(n, w)}<text class="fn-s">{@render tsp(SL, x + 10, y + h - 10 - (SL.length - 1) * 14, 14)}</text>{/if}<title>{n.label}{n.sub ? ' · ' + n.sub : ''}{n.edge?.label ? ' · ' + n.edge.label : ''}{g ? ' · ' + toneSaid(tone) : ''}</title>
  {:else}<rect {x} {y} width={w} height={h} rx="6" class="fn-box" stroke={toneColor(tone)} stroke-dasharray={tone === 'unknown' || tone === 'inferred' || n.more ? '4 3' : undefined}/><text class="fn-l{NL.small ? ' fn-sm' : ''}">{@render tsp(NL, x + 10, y + (sub ? (two ? (h > 50 ? 16 : 13) : 19) : two ? h / 2 - 3 : h / 2 + 5), NL.small ? 14 : 16)}</text>{#if sub}<text x={x + 10} y={y + (two ? (h > 50 ? h - 8 : 42) : h > 50 ? 40 : 36)} class="fn-s">{fitTxt(sub, w - 18, 6.2)}<title>{sub}</title></text>{/if}<title>{n.label}{n.sub ? ' · ' + n.sub : ''}{n.edge?.label ? ' · ' + n.edge.label : ''}{g ? ' · ' + toneSaid(tone) : ''}</title>{/if}
{/snippet}

{#snippet node(n: FocusNode, x: number, y: number, w: number, h: number, side: 'l' | 'r')}
  {@const href = hrefOf(n)}{@const tone = n.tone || 'none'}{@const g = glyphOf(tone) || ''}
  {#if n.more}<g class="fn fn-more" role="button" tabindex="0" data-more={side} aria-expanded={panel === side} onclick={() => togglePanel(side)} onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); togglePanel(side); } }}>{@render nodeInner(n, x, y, w, h, side)}</g>{:else if href}<a {href} class="fn {n.drill ? 'fn-drill' : ''}{n.muted ? ' fn-mute' : ''}" data-ent={n.ent}>{@render nodeInner(n, x, y, w, h, side)}</a>{:else}<g class="fn" data-ent={n.ent}>{@render nodeInner(n, x, y, w, h, side)}</g>{/if}{#if g}<g class="fn-g {(n.pk || n.mark || !n.drill) && ['err', 'warn', 'unknown'].includes(tone) ? 'fn-gp' : ''}" data-drill={n.pk} data-zoom={n.mark && href ? '' : undefined} role={n.mark && href ? 'button' : undefined} onclick={n.mark && href ? () => (location.hash = href) : undefined} onkeydown={n.mark && href ? (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); location.hash = href; } } : undefined} data-reason={n.pk ? n.label + ': ' + (n.sub || '') : undefined}><circle cx={x + w - 15} cy={y + 14} r="12" class="fn-gh"/><text x={x + w - 15} y={y + 18.5} text-anchor="middle" style="fill:{toneColor(tone)}">{g}</text></g>{/if}
{/snippet}

<!-- edge(…, label): the path, or (label) its glyph and label; every label draws after every path, so no later edge covers one -->
{#snippet edge(x0: number, y0: number, x1: number, y1: number, e: FocusEdge, at?: Label, label = false)}
  {@const c = toneColor(e.tone || 'none')}{@const mx = (x0 + x1) / 2}{@const toned = !!e.tone && e.tone !== 'none'}
  {#if !label}<path d="M{x0},{y0} C{mx},{y0} {mx},{y1} {x1},{y1}" fill="none" stroke={c} stroke-width={toned ? 2 : 1.5} stroke-dasharray={e.style === 'dash' ? '6 5' : e.style === 'dot' ? '1.5 4' : undefined} stroke-linecap={e.style === 'dot' ? 'round' : undefined} marker-end={marker}/>{:else}{#if at && e.pk}{@const gx = at[2] === 'start' ? at[0] + 6 : at[0] - 6}<g class="fn-g fn-gp eg" data-drill={e.pk} data-reason={e.label ?? ''}><circle cx={gx} cy={at[1] + 12} r="12" class="fn-gh"/><text x={gx} y={at[1] + 16.5} text-anchor="middle" style="fill:{c};font-weight:700">{glyphOf(e.tone ?? '') || '▲'}</text></g>{/if}{#if at && e.label}{#if e.href}<a href={e.href} class="fe-a"><text x={at[0]} y={at[1]} text-anchor={at[2]} class="fe-l halo" style={toned ? `fill:${c}` : undefined}>{fitTxt(e.label, at[3], 6.4)}<title>{e.label}</title></text></a>{:else}<text x={at[0]} y={at[1]} text-anchor={at[2]} class="fe-l halo" style={toned ? `fill:${c}` : undefined}>{fitTxt(e.label, at[3], 6.4)}<title>{e.label}</title></text>{/if}{/if}{/if}
{/snippet}

{#snippet centerInner(x: number, y: number, w: number, h: number)}
  {@const c = spec.center}{@const CL = wrap2((glyphOf(c.tone ?? '') ? glyphOf(c.tone ?? '') + ' ' : '') + c.label, w - 20, 8.6)}{@const two = CL.length > 1}
  <rect {x} {y} width={w} height={h} rx="8" class="fc-box" stroke={toneColor(c.tone || 'accent')}/><text text-anchor="middle" class="fc-l{CL.small ? ' fn-sm' : ''}">{#if narrow}{@render tsp(CL, x + w / 2, y + (two ? 17 : 26), 21)}{:else}{@render tsp(CL, x + w / 2, y + (two ? 24 : 32), 23)}{/if}</text><text text-anchor="middle" class="fn-s">{@render tsp(cSub(w), x + w / 2, y + (narrow ? (two ? 55 : 46) : two ? 66 : 54), 14)}</text>{#if !narrow}<title>{c.label} · {c.sub || ''}</title>{/if}
{/snippet}
<defs><marker id="ar-{id}" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="context-stroke"/></marker></defs>{#each layout.items as it, i (i)}{#if it.k === 't'}<text x={it.x} y={it.y} text-anchor={it.end ? 'end' : undefined} class={it.cls} data-fact={it.fig?.key} data-fact-value={it.fig ? it.fig.total : undefined}>{it.text}</text>{:else if it.k === 'edge'}{@render edge(it.x0, it.y0, it.x1, it.y1, it.e, it.at)}{:else if it.k === 'rail'}<path d={it.d} stroke={it.stroke} stroke-width="2" fill="none" marker-end={it.arrow ? marker : undefined}/>{:else if it.k === 'node'}{@render node(it.n, it.x, it.y, it.w, it.h, it.side)}{:else}{#if spec.center.href}<a href={spec.center.href} class="fc fc-a">{@render centerInner(it.x, it.y, it.w, it.h)}</a>{:else}<g class="fc" data-ent={narrow ? undefined : spec.center.ent}>{@render centerInner(it.x, it.y, it.w, it.h)}</g>{/if}{/if}{/each}{#each layout.items as it, i (i)}{#if it.k === 'edge'}{@render edge(it.x0, it.y0, it.x1, it.y1, it.e, it.at, true)}{/if}{/each}</svg>{#if panel && rest.length}<div class="fpanel" data-more-list={panel}><p class="h4">{(panel === 'l' ? spec.lt : spec.rt) || 'More'} <span class="more">the rest</span></p><ul class="rows">{#each rest as n, i (i)}{@const h = hrefOf(n)}<li>{#if h}<a class="t1" href={h} data-ent={n.ent}>{n.label}</a>{:else}<span class="t1">{n.label}</span>{/if}{#if n.sub}<span class="s">{n.sub}</span>{/if}</li>{/each}</ul></div>{/if}<p class="visually-hidden">{summary}</p></div>
