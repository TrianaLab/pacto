<script lang="ts">
  // mount() and legend() (#600 M15e): one isometric scene in one SVG; zoom (wheel, buttons, keys),
  // pan (drag, arrows), a hover and focus tooltip, a click acts (opens a page, drills, picks). Labels show only where they
  // are big enough to read (lod-far below 0.5 px per SVG unit, every plate from 1.1). The Legend scrolls on its own
  // (wheel, trackpad, touch and keys) and never moves the scene behind it.
  import { scene, fits, grown, resized, scaleIn, editCamera, panBy, EDIT_MIN, M, legendOf, P, Pinv, type Scene, type INode, type IsoEdit } from './geo.ts';
  import { untrack, type Snippet } from 'svelte';
  import IsoDefs from './IsoDefs.svelte';
  import IsoMini from './IsoMini.svelte';
  import Legend from '../kit/Legend.svelte';
  import Shapes from './Shapes.svelte';
  import { navTo } from '../kit/kit.ts';
  import { wordOf, toneOf } from '../data/states.ts';
  import { isoEnts } from '../kit/post.ts';
  import { camKey, keptCam, keepCam } from '../kit/keep.ts';
  type Props = {
    // far: whether to draw one more hop, for a scene that offers it (Scene.far)
    build: (o: { far: boolean }) => Scene; label: string; cls?: string;
    // Home's Details and a focused service on the map: the crumb back (up names where it leads), the level buttons and what leaving does
    crumb?: string; up?: string; level?: number; onLevel?: (l: number) => void; onUp?: () => void;
    // a drill on a platform or a pick on a model that redraws the scene in place
    onDrill?: (d: string) => boolean | void; onPick?: (n: INode) => boolean;
    // more controls of the page the stage stands in, after Legend (the fleet view's Full screen)
    tools?: Snippet;
    // the edit mode (the canvas of Build): models drag on the ground, a model's port connects, palette items drop
    edit?: IsoEdit;
  };
  let { build, label, cls = '', crumb, up = 'Map', level, onLevel, onUp, onDrill, onPick, tools, edit }: Props = $props();
  const LVN = ['Groups', 'Services', 'Names', 'Details'];
  let gen = $state(0);
  let far = $state(false);
  const sc = $derived.by(() => { void gen; return build({ far }); });
  // the side panel an aggregate model ("+N more") opens: the models its side does not draw
  let side = $state<string | null>(null);
  let sideEl = $state<HTMLElement>();
  const sideList = $derived(side ? sc.more?.[side] ?? null : null);
  // cold test 3 M12: a drawing framed small draws its labels larger, so a name reads at least LABEL_PX on screen (a plate's
  // name is 12 units); past LS_MAX, or once labels hide (lod-far), they stay their own size. The edit mode reads EDIT_LABEL_PX.
  // a touch screen draws each signpost 4 units taller, so a finger target is at least 24px (a 20-unit plate at scale 1)
  const coarse = typeof matchMedia === 'function' && matchMedia('(pointer: coarse)').matches;
  // ...and, framed below scale 1 (a tablet's fit), an unpainted tap area around it as tall as 24px at the current scale
  // (webkit-tablet at 810px: 24 units drew 19px), re-read on every zoom
  const tapH = $derived.by(() => { const v = vb, el = svgEl; if (!coarse || !el) return 0; const s = scaleIn(el.getBoundingClientRect().width, el.getBoundingClientRect().height, v); return s > 0 ? 24 / s + 1 : 0; });
  // EDIT_MIN_PX: the builder's own label floor. A scope framed whole so small its names would draw under the legibility
  // floor (7px, the stress check's; a phone) draws its labels larger instead, as the read view does with LABEL_PX, so the
  // collision pass lays them out apart and the whole scope still shows; framed at scale 1 or larger they keep their size
  // R14-22 (RC39): a label's size on screen is its font size in the loaded face times the scale it is drawn at (the
  // viewBox and the plate's own scale), never its box height, which a line box pads past the glyphs (a 6.7px sub line
  // measured 8px tall and never grew)
  const screenPx = (t: SVGTextElement) => parseFloat(getComputedStyle(t).fontSize) * Math.abs(t.getScreenCTM?.()?.a ?? 0);
  const EDIT_MIN_PX = 8; // 8: a 1px margin over the legibility floor (7px, the stress check's)
  const LABEL_PX = 12, LS_MAX = 2, LS_FEW = 5, FEW = 16; // FEW: models a scene may hold and still keep its names framed small; // 2: at the lod-far edge (0.5 px per unit) a 12-unit name still reads 12px
  let ls = $state(1);
  // a label is measured in whatever face is loaded: once a web font arrives, every label is measured and laid out again
  let fontGen = $state(0);
  // (and once every face is ready: a face that finished loading before this listener was added fires no loadingdone here)
  $effect(() => { const f = document.fonts; if (!f?.addEventListener) return; let on = true; const bump = () => { if (on) fontGen++; }; f.addEventListener('loadingdone', bump); void f.ready?.then(bump); return () => { on = false; f.removeEventListener('loadingdone', bump); }; });
  const L = $derived.by(() => { void fontGen; return scene(sc, ls); });
  let host: HTMLDivElement;
  let svgEl = $state<SVGSVGElement>();
  let tlEl = $state<HTMLDivElement>();
  // the controls' height whenever they wrap to another row (a narrow screen, a control that appears): the zoom stack
  // stands under them, never over the last row
  $effect(() => { const el = tlEl; if (!el || typeof ResizeObserver === 'undefined') return; const ro = new ResizeObserver(() => { top = el.offsetHeight + 20; }); ro.observe(el); return () => ro.disconnect(); });
  let vb = $state<number[]>([0, 0, 100, 100]);
  // top: where the drawing starts below the controls, however they wrap; the Legend and side panels start there too
  let k = $state(1), tx = $state(0), ty = $state(0), top = $state(52);
  // foot: the height the caption under the drawing takes, however it wraps, so the drawing stops above it
  let foot = $state(34), noteEl = $state<HTMLElement>();
  $effect(() => { const el = noteEl; if (!el || typeof ResizeObserver === 'undefined') return; const ro = new ResizeObserver(() => { foot = Math.max(34, el.offsetHeight + 16); }); ro.observe(el); return () => ro.disconnect(); });
  let lod = $state('lod-far'); // until the scene is framed (two frames after it draws) its labels and signposts wait, never a moment at a size nobody set
  let dragging = $state(false);
  let hot = $state<number | null>(null);
  let tip = $state<{ n: INode; x: number; y: number } | null>(null);
  let tipEl = $state<HTMLDivElement>();
  let leg = $state(false);
  let legBtn = $state<HTMLButtonElement>();
  let legEl = $state<HTMLElement>();
  const f1 = (n: number) => Math.round(n * 10) / 10;
  const ISO_EDGES = [['calls', 'calls (depends on)'], ['called', 'calls this service (depended on by)'], ['calls inferred', 'inferred: a source observed the call and no contract declares it'], ['consumes', 'consumes an offering'], ['provisions', 'provisions'], ['delivers', 'delivers to, runs on, promotes'], ['other', 'owns, created from, gated by, prepares'], ['breaking', 'breaking, held or unresolved'], ['calls draft', 'not published yet'], ['track', 'track: the way a change goes from one environment to the next']] as const;
  // the areas a drawing draws (geo.ts districts and steps), each explained in the Legend when drawn
  const AREAS = [['district', 'Group: a team, domain or other group, an area on the ground named on its signpost'], ['cluster', 'Cluster in an environment: an area on its step, named on its own signpost; the service stands on it'], ['rung', 'Environment: a step, one notch higher for each step in promotion order'], ['iso-flag', 'Pill: more than the drawing shows, select it to open the rest']] as const;
  const areas = $derived(AREAS.filter(([c]) => (c === 'iso-flag' ? L.flags.length > 0 : L.plats.some((p) => p.cls.split(' ').includes(c) && (c !== 'district' || !p.cls.includes('cluster'))))));
  // R5-23 (RC40): every legend list is read from what the drawing draws (geo.ts legendOf)
  const lg = $derived(legendOf(sc, !!edit, ISO_EDGES));
  const fam = $derived.by(() => { const f: Record<string, [string, (typeof M)[string]][]> = {}; for (const [kk, m] of Object.entries(M)) if (lg.kinds.has(kk)) (f[m[2]] ||= []).push([kk, m]); return Object.entries(f); });
  const unit = () => { const r = (svgEl ?? host).getBoundingClientRect(); const s = Math.min(r.width / vb[2], r.height / vb[3]) || 1; return { r, s, ox: (r.width - vb[2] * s) / 2, oy: (r.height - vb[3] * s) / 2 }; };
  // panTo(g): g's box outside what the drawing shows (the host clipped by the window) moves to its middle, as a drag would
  const panTo = (g: Element) => {
    // in view means inside the drawing's own box (the SVG under the controls and above the foot), never the stage's: a block
    // under the foot's band read as shown while the SVG cut it off
    const d = panBy(g.getBoundingClientRect(), (svgEl ?? host).getBoundingClientRect(), innerWidth, innerHeight);
    if (!d) return;
    const { s } = unit(); tx += d[0] / s; ty += d[1] / s; apply();
  };
  // the camera this page keeps for this drawing (kit/keep.ts): every move keeps it, Fit (the framed view) forgets it
  const ck = () => camKey('iso:' + label);
  // audit r3 W31 (RC39): a drawing of few models (a CVE's carriers, a golden path) framed small keeps its names, drawn larger,
  // rather than hiding every one: only a crowded scene hides its plates below the far edge
  const few = $derived((sc.nodes?.length ?? 0) <= FEW);
  const farAt = () => (few ? 0.2 : 0.5);
  const apply = () => { const { s } = unit(); lod = s * k < farAt() ? 'lod-far' : s * k >= 1.1 ? 'lod-near' : ''; keepCam(ck(), k === 1 && !tx && !ty ? null : { k, tx, ty }); };
  const fit = () => { k = 1; tx = 0; ty = 0; apply(); };
  // a view already at its frame has nothing to fit: Fit is drawn once the reader zooms or pans away from it, last in the
  // zoom group so nothing else moves (crawl 2026-12-31: Fit on a ladder's drawing did nothing); the edit mode's Fit also
  // reframes the scene to the models placed since, so it is always offered
  const atFrame = $derived(!edit && k === 1 && !tx && !ty);
  // cold test 13 M1 (round 12 fit at the zoom floor): a scene that cannot show whole at the edit floor keeps the model a
  // person just placed or selected in view, with its label, never off the edge of the stage
  const keepFocus = () => requestAnimationFrame(() => { const f = sc.focus, g = f && svgEl ? svgEl.querySelector(`.iso-n[data-key="${CSS.escape(f)}"]`) : null; if (g) panTo(g); });
  // a new scene: the SVG starts below the controls, however they wrap, and a small scene is not blown up past 1.1x
  // in the edit mode a scene changes with every move: it frames every new scene until the person zooms, pans or moves a
  // model, then the camera stays where they left it until Fit
  let touched = false, framed = false;
  const touch = () => { touched = !!edit; };
  // what Fit did, said to a screen reader (a scene already framed shows no change)
  let framedSay = $state('');
  const reframe = () => { touched = false; vb = L.vb; fit(); if (svgEl) scale = scaleOf(vb); framedSay = 'Every model shows.'; };
  // a scene already framed in the edit mode keeps the camera while what it draws still fits (cold test 2 C6: a publish
  // re-framed the drawing until its labels were too small to read)
  // cold test 3 C11: in the edit mode a scene that outgrows the camera after an edit zooms out no further than EDIT_MIN
  // (geo.ts grown: labels stay readable), and a stage that shrinks or grows (the status under it wraps) keeps the scale
  // (geo.ts resized). Until the first edit (Scene.fresh) every new scene is framed whole, whatever its scale, so a
  // newcomer entering a large scope sees all of it as its neighbours and labels are read (the x1000 stress check)
  let scale = 0;
  const scaleOf = (b: readonly number[]) => { const sr = svgEl!.getBoundingClientRect(); return scaleIn(sr.width, sr.height, b); };
  $effect(() => {
    if (!edit || !svgEl) return;
    const ro = new ResizeObserver(() => { const sr = svgEl!.getBoundingClientRect(); if (scale && sr.height > 0) vb = resized(sr.width, sr.height, untrack(() => vb), untrack(() => L.vb), scale); });
    ro.observe(svgEl); return () => ro.disconnect();
  });
  // cold test 5 C15: each edit of what the drawing models frames it again (Scene.gen), never below EDIT_MIN, whatever the
  // person zoomed or panned before; moving a model is no edit, so a drag never moves the camera. It leaves a little room
  // round the drawing, so the stage shrinking under a result row keeps the scale (resized)
  let gen0: number | undefined;
  $effect(() => {
    const v = L.vb, ed = edit, settled = ed && framed && !sc.fresh, g = sc.gen;
    if (edit && settled && g !== gen0 && gen0 !== undefined && svgEl) { gen0 = g; const sr = svgEl.getBoundingClientRect(); untrack(() => { touched = false; tip = null; vb = editCamera(sr.width, Math.max(1, sr.height), v, scale); /* R18-44/65: the drawing (svgEl) already starts below the stage's controls and ends above its foot, so it is framed on its own box: subtracting the controls again centred the scene low and cut the block just placed at the bottom */ fit(); scale = scaleOf(vb); keepFocus(); /* the block just placed is always brought into view (panTo leaves one already in view alone) */ }); return; }
    gen0 = g;
    if (touched || (settled && fits(untrack(() => vb), v))) return;
    if (settled && svgEl && scale) { const sr = svgEl.getBoundingClientRect(), g = grown(sr.width, sr.height, untrack(() => vb), v); if (g) { vb = g; scale = scaleIn(sr.width, sr.height, g); return; } }
    vb = v; framed = !!sc.nodes.length;
    requestAnimationFrame(() => {
      if (!svgEl) return;
      top = (tlEl?.offsetHeight ?? 32) + 20;
      requestAnimationFrame(() => {
        if (!svgEl) return;
        const sr = svgEl.getBoundingClientRect(); const s0 = Math.min(sr.width / v[2], sr.height / v[3]);
        if (s0 > 1.1) { const w = sr.width / 1.1, h = sr.height / 1.1; vb = [v[0] + v[2] / 2 - w / 2, v[1] + v[3] / 2 - h / 2, w, h]; }
        // framed, then the camera the reader left on this page, if any (a reload, or a live refresh of the same scene)
        const c = keptCam(ck()); fit(); if (c) { ({ k, tx, ty } = c); apply(); }
        if (ed) scale = scaleOf(vb);
        relabel();
        requestAnimationFrame(() => clearZoom());
      });
    });
  });
  // the framed drawing leaves the zoom stack's corner clear: a signpost or a plate that lands under it (a cluster's
  // signpost at the drawing's far corner) grows the frame just enough that it moves out past the stack, once per framing,
  // and again whenever the stage resizes under the framed drawing (a new width, or the note under it wrapping)
  $effect(() => { const el = svgEl; if (edit || !el || typeof ResizeObserver === 'undefined') return; const ro = new ResizeObserver(() => requestAnimationFrame(() => clearZoom())); ro.observe(el); return () => ro.disconnect(); });
  // the label scale follows the framing: a label stays readable on screen however small the frame draws the models
  // Within one scene at one stage width the label scale only grows: a larger scale lays the drawing out larger, which frames
  // it smaller and asks for a larger scale still, so a shrink there would answer its own reframing and the two framings
  // would swap every frame (the golden path at 390, CI crawl: no control ever stable). Bounded by LS_FEW, so it settles.
  let relSc: unknown, relW = -1;
  function relabel() {
    const w = Math.round(svgEl!.getBoundingClientRect().width);
    // the builder grows its labels only as far as its smallest drawn label needs to read EDIT_MIN_PX, measured in the face
    // that loaded (CI's fonts draw a plate's kind line smaller than a laptop's), so a scope that frames legibly keeps its size
    if (edit) { const hs = [...svgEl!.querySelectorAll<SVGTextElement>('.pl > text')].map(screenPx).filter((h) => h > 0), m = hs.length ? Math.min(...hs) : 0; if (m && m < EDIT_MIN_PX) ls = Math.min(few ? LS_FEW : LS_MAX, Math.max(ls + 0.01, (ls * EDIT_MIN_PX) / m)); return; }
    const s1 = scaleOf(vb), want = s1 < farAt() ? 1 : Math.min(few ? LS_FEW : LS_MAX, Math.max(1, LABEL_PX / (12 * s1)));
    const same = relSc === sc && relW === w; relSc = sc; relW = w;
    if (want > ls + 0.01 || (!same && want < ls - 0.15)) ls = want;
  }
  function clearZoom(n = 0) {
    if (!svgEl || k !== 1 || tx || ty) return;
    const z = host.querySelector<HTMLElement>(':scope > .zoom'); if (!z) return;
    const zr = z.getBoundingClientRect(), { r, s } = unit(); const zl = zr.left - 8 - r.left, cy = r.height / 2, zt = zr.top - 8 - r.top; let f = 1;
    // the frame grows by f about its left edge's middle, so every point moves toward it by 1/f: a box under the stack clears
    // once its right edge passes the stack's left or its bottom the stack's top, whichever needs less, and nothing moves up
    // past the middle into the controls along the top
    for (const el of svgEl.querySelectorAll('.iso-sign rect:not(.chip, .tap), .pl > rect:first-child')) { const b = el.getBoundingClientRect(); if (b.width && b.bottom > zr.top - 4 && b.top < zr.bottom + 4 && b.right > zr.left - 4 && b.left < zr.right) f = Math.max(f, Math.min(zl > 0 ? (b.right - r.left) / zl : Infinity, zt > cy ? (b.bottom - r.top - cy) / (zt - cy) : Infinity)); }
    // the builder (edit) keeps its own floor and focus: there the frame only widens by twice the overlap, once per framing
    if (edit) { let o = 0; for (const el of svgEl.querySelectorAll('.iso-sign rect:not(.chip, .tap), .pl > rect:first-child')) { const b = el.getBoundingClientRect(); if (b.width && b.bottom > zr.top - 4 && b.top < zr.bottom + 4 && b.right > zr.left - 4 && b.left < zr.right) o = Math.max(o, b.right - zr.left + 8); } if (o > 0 && !n) vb = [vb[0] - o / s, vb[1], vb[2] + (2 * o) / s, vb[3]]; return; } /* about the middle: the left edge's plates never slide out (a loose block's Not connected yet) */
    // at most a fifth smaller in all: past that the labels, held at their readable size, would fall under it (M12)
    if (f > 1 && Number.isFinite(f)) { const w = r.width / s, h = r.height / s, x0 = vb[0] - (w - vb[2]) / 2, yc = vb[1] + vb[3] / 2, g = Math.min(f * 1.02, 1.2); /* the whole area the stage shows, so the frame's aspect is the stage's */ vb = [x0, yc - (h * g) / 2, w * g, h * g]; relabel(); }
  }
  function zoomAt(f: number, cx?: number, cy?: number) {
    const { r, s, ox, oy } = unit(); const ux = cx == null ? vb[0] + vb[2] / 2 : (cx - r.left - ox) / s + vb[0]; const uy = cy == null ? vb[1] + vb[3] / 2 : (cy - r.top - oy) / s + vb[1];
    const k2 = Math.min(8, Math.max(0.4, k * f)); touch(); framedSay = '';
    // cold test 8 B1: zooming out stops at the floor; only the crumb and Escape leave the scene (a zoom never changes the page)
    tx = ux - (k2 * (ux - tx)) / k; ty = uy - (k2 * (uy - ty)) / k; k = k2; apply();
  }
  // zoomTo(b): the camera on the box b (SVG units, a signpost's district or step), with a little room round it
  function zoomTo(b?: number[]) {
    if (!b) return; const k2 = Math.min(8, Math.max(0.4, Math.min(vb[2] / b[2], vb[3] / b[3]) * 0.85)); touch(); framedSay = '';
    k = k2; tx = vb[0] + vb[2] / 2 - k2 * (b[0] + b[2] / 2); ty = vb[1] + vb[3] / 2 - k2 * (b[1] + b[3] / 2); apply();
  }
  const go = (h: string) => navTo(h);
  function closeLeg() { leg = false; legBtn?.focus(); }
  let sideFrom: HTMLElement | SVGElement | null = null;
  function closeSide() { side = null; (sideFrom as HTMLElement | null)?.focus?.(); sideFrom = null; }
  function act(e: Event) {
    if (noclick) return;
    const t = e.target as Element;
    const z = t.closest<HTMLElement>('[data-z]'); if (z) { if (+z.dataset.z!) zoomAt(+z.dataset.z!); else if (edit) reframe(); else fit(); return; }
    const lv = t.closest<HTMLElement>('[data-iso-lv]'); if (lv && onLevel) { onLevel(+lv.dataset.isoLv!); return; }
    if (t.closest('[data-iso-leg]')) { if (leg) closeLeg(); else { leg = true; requestAnimationFrame(() => legEl?.focus()); } return; }
    if (t.closest('[data-iso-leg-x]')) { closeLeg(); return; }
    if (t.closest('[data-iso-side-x]')) { closeSide(); return; }
    if (t.closest('[data-iso-far]')) { far = !far; return; }
    if (t.closest('.iso-leg')) return;
    if (t.closest('[data-iso-up]')) { onUp?.(); return; }
    const ek = t.closest<SVGElement>('.iso-e[data-key], [data-hit]'); if (ek && edit?.edge) { edit.edge(ek.dataset.key ?? ek.dataset.hit!); return; }
    const zs = t.closest<SVGElement>('[data-zoom]'); if (zs) { zoomTo(L.signs[+zs.dataset.zoom!]?.zb); return; }
    const p = t.closest<SVGElement>('.iso-p[data-drill]'); if (p && onDrill) { if (onDrill(p.dataset.drill!)) gen++; return; }
    const g = t.closest<SVGElement>('.iso-n[data-i]'); if (!g) { const ph = t.closest<Element>('[data-href]'); if (ph) go(ph.getAttribute('data-href')!); return; }
    const n = sc.nodes[+g.dataset.i!];
    if (n.more && sc.more?.[n.more]) { leg = false; side = n.more; sideFrom = g as SVGElement; requestAnimationFrame(() => sideEl?.focus()); return; }
    if (onPick && onPick(n)) { gen++; return; }
    // a model with nowhere to go answers a click as it answers focus: what it is, and its links lit
    if (n.href) go(n.href); else { const b = g.getBoundingClientRect(); tipAt(n, b.right, b.top); hot = n.id ?? null; }
  }
  let noclick = false;
  const tipAt = (n: INode | null, cx = 0, cy = 0) => { if (!n) { tip = null; return; } const r = host.getBoundingClientRect(); tip = { n, x: cx - r.left + 14, y: cy - r.top + 14 }; };
  // cold test 3 C11 M2: in the edit mode the tooltip stands beside the model it names (its plate included), never under the
  // pointer, and hides while a model, a connection or an item of the Add list is dragged
  // cold test 5 M11 / 4 M17: of the spots beside, before, above and below the model, the first that covers no other block
  // (its model or its name), else the one that covers least
  const tipBy = (g: Element, n: INode) => { tipG = g; tipAt(n, 0, 0); };
  let tipG: Element | null = null;
  // the tooltip stays inside the stage once its size is known
  $effect(() => {
    if (!tip || !tipEl) return; const r = host.getBoundingClientRect(), w = tipEl.offsetWidth, h = tipEl.offsetHeight;
    const keep = (x: number, y: number) => [Math.max(4, Math.min(x, r.width - w - 8)), Math.max(4, Math.min(y, r.height - h - 8))];
    let [x, y] = keep(tip.x, tip.y);
    if (edit && tipG?.isConnected) {
      const b = tipG.getBoundingClientRect(), bx = b.left - r.left, by = b.top - r.top, g = tipG;
      const others = [...host.querySelectorAll('.iso-n')].filter((o) => o !== g).flatMap((o) => [o.querySelector('use'), o.querySelector('.pl:not(.hide) rect')]).filter((e): e is Element => !!e).map((e) => e.getBoundingClientRect());
      // the area of other models a tooltip spot would cover, in px² (a layout value, never a figure)
      const cover = ([cx, cy]: number[]) => { let px = cx < bx + b.width && bx < cx + w && cy < by + b.height && by < cy + h ? 1e9 : 0; for (const o of others) px += Math.max(0, Math.min(cx + w, o.right - r.left) - Math.max(cx, o.left - r.left)) * Math.max(0, Math.min(cy + h, o.bottom - r.top) - Math.max(cy, o.top - r.top)); return px; };
      [x, y] = [[bx + b.width + 8, by + b.height / 2 - h / 2], [bx - w - 8, by + b.height / 2 - h / 2], [bx + b.width / 2 - w / 2, by - h - 8], [bx + b.width / 2 - w / 2, by + b.height + 8]].map(([cx, cy]) => keep(cx, cy)).sort((p, q) => cover(p) - cover(q))[0];
    }
    tipEl.style.left = x + 'px'; tipEl.style.top = y + 'px';
  });
  $effect(() => {
    const ac = new AbortController(); const on = (t: EventTarget, ev: string, f: (e: never) => void, o?: AddEventListenerOptions) => t.addEventListener(ev, f as EventListener, { signal: ac.signal, ...o });
    let wheelT = 0;
    // cold test 8 B1: the wheel is the page's until the person clicks or tabs into the drawing (Ctrl or Cmd, and a pinch, always zoom); the buttons and keys still zoom
    on(host, 'wheel', (e: WheelEvent) => { if ((e.target as Element).closest('.iso-leg') || (!e.ctrlKey && !e.metaKey && !host.contains(document.activeElement))) return; e.preventDefault(); const now = Date.now(); if (now - wheelT < 30) return; wheelT = now; zoomAt(Math.exp(-Math.max(-60, Math.min(60, e.deltaY)) * 0.004), e.clientX, e.clientY); }, { passive: false });
    let drag: { x: number; y: number; tx: number; ty: number; moved: boolean } | null = null;
    // edit mode: a model's port starts a connection, a model's body moves it on the ground (snapped to whole cells)
    let mv: { n: INode; x: number; y: number; nx: number; ny: number; lx: number; ly: number; moved: boolean } | null = null;
    on(host, 'pointerdown', (e: PointerEvent) => {
      if (!edit || e.button) return;
      const t = e.target as Element, g = t.closest<SVGElement>('.iso-n[data-i]'); if (!g) return;
      const n = sc.nodes[+g.dataset.i!]; e.stopPropagation();
      tip = null;
      if (t.closest('.iso-port') && edit.connect) { link = { n, x: n.x ?? 0, y: n.y ?? 0, at: toWorld(e) }; return; }
      mv = { n, x: e.clientX, y: e.clientY, nx: n.x ?? 0, ny: n.y ?? 0, lx: n.x ?? 0, ly: n.y ?? 0, moved: false };
    }, { capture: true });
    // the block under the pointer while something is dragged onto it (its model or its name), never the one dragged; by
    // key, as the scene is drawn again while it moves. It lights up as the drop target (cold test 5 M11).
    const under = (e: MouseEvent, not?: INode) => { const id = (n: INode | undefined) => n?.key ?? n; const g = (document.elementsFromPoint?.(e.clientX, e.clientY) ?? []).filter((x) => x.tagName === 'use' || x.closest('.pl')).map((x) => x.closest<SVGElement>('.iso-n[data-i]')).find((g) => g && (!not || id(sc.nodes[+g.dataset.i!]) !== id(not))); return g ? +g.dataset.i! : null; };
    on(window, 'pointermove', (e: PointerEvent) => {
      if (link) { link = { ...link, at: toWorld(e) }; over = under(e, link.n); return; }
      if (!mv) return; const { s } = unit(); const dsx = (e.clientX - mv.x) / (s * k), dsy = (e.clientY - mv.y) / (s * k);
      if (!mv.moved && Math.hypot(dsx, dsy) * s * k < 4) return; mv.moved = true; touch(); tip = null; const [dx, dy] = Pinv(dsx, dsy);
      mv.lx = Math.round(mv.nx + dx); mv.ly = Math.round(mv.ny + dy); edit?.move(mv.n, mv.lx, mv.ly, false);
      over = edit?.connect ? under(e, mv.n) : null; overPlat = null; // the scene lights the surface a drop moves it to (IPlat drop)
    });
    on(window, 'pointerup', (e: PointerEvent) => {
      over = null; overPlat = null;
      if (link) { const to = under(e, link.n), from = link.n; link = null; if (to != null) edit?.connect?.(from, sc.nodes[to]); noclick = true; setTimeout(() => (noclick = false)); return; }
      // dropping a block onto another block connects them and puts it back (cold test 4, B5): moving is for open ground
      const onto = mv?.moved && edit?.connect ? under(e, mv.n) : null;
      if (mv && onto != null) { const to = sc.nodes[onto]; edit?.move(mv.n, mv.nx, mv.ny, true); edit?.connect?.(mv.n, to); noclick = true; setTimeout(() => (noclick = false)); }
      else if (mv?.moved) { edit?.move(mv.n, mv.lx, mv.ly, true); noclick = true; setTimeout(() => (noclick = false)); }
      mv = null;
    });
    if (edit?.drop) { on(host, 'dragover', (e: DragEvent) => { e.preventDefault(); tip = null; over = under(e); overPlat = over == null ? platAt(e) : null; }); on(host, 'dragleave', (e: DragEvent) => { if (!host.contains(e.relatedTarget as Node | null)) over = overPlat = null; }); on(host, 'drop', (e: DragEvent) => { e.preventDefault(); over = overPlat = null; const g = (e.target as Element).closest<SVGElement>('.iso-n[data-i]'); edit?.drop?.(e, g ? sc.nodes[+g.dataset.i!] : null, toWorld(e)); }); }
    on(host, 'pointerdown', (e: PointerEvent) => { if (e.button || mv || link || !(e.target as Element).closest('svg.iso-svg')) return; drag = { x: e.clientX, y: e.clientY, tx, ty, moved: false }; });
    on(window, 'pointermove', (e: PointerEvent) => { if (!drag) return; const dx = e.clientX - drag.x, dy = e.clientY - drag.y; if (!drag.moved && Math.hypot(dx, dy) < 4) return; if (!drag.moved) { drag.moved = true; dragging = true; touch(); } const { s } = unit(); tx = drag.tx + dx / s; ty = drag.ty + dy / s; apply(); });
    on(window, 'pointerup', () => { if (drag?.moved) { dragging = false; noclick = true; setTimeout(() => (noclick = false)); } drag = null; });
    on(host, 'pointerover', (e: PointerEvent) => { const g = (e.target as Element).closest<SVGElement>('.iso-n[data-i]'); if (!g) return; const n = sc.nodes[+g.dataset.i!]; hot = n.id ?? null; if (edit) { if (!mv && !link) tipBy(g, n); } else tipAt(n, e.clientX, e.clientY); });
    on(host, 'pointermove', (e: PointerEvent) => { const g = (e.target as Element).closest<SVGElement>('.iso-n[data-i]'); if (g && !drag?.moved && !edit) tipAt(sc.nodes[+g.dataset.i!], e.clientX, e.clientY); });
    // cold test 16 M3: a hover card never stays open once the pointer leaves the drawing
    on(host, 'pointerleave', () => { tip = null; hot = null; });
    on(host, 'pointerout', (e: PointerEvent) => { if ((e.target as Element).closest('.iso-n') && !(e.relatedTarget as Element | null)?.closest?.('.iso-n')) { tip = null; hot = null; } });
    // a model that takes keyboard focus outside the visible drawing pans into its middle first, so focus is never off
    // screen; a pointer press never pans, or the drawing moves under the cursor and the click lands elsewhere
    let press = false;
    on(host, 'pointerdown', () => { press = true; setTimeout(() => (press = false)); }, { capture: true });
    on(host, 'focusin', (e: FocusEvent) => { const pl = (e.target as Element).closest('.iso-p'); if (pl && !press) panTo(pl); const g = (e.target as Element).closest<SVGElement>('.iso-n[data-i]'); if (g) { const n = sc.nodes[+g.dataset.i!]; if (!press) panTo(g); if (edit) { if (!press) tipBy(g, n); } else { const b = g.getBoundingClientRect(); tipAt(n, b.right, b.top); } hot = n.id ?? null; } });
    on(host, 'click', act);
    on(host, 'keydown', (e: KeyboardEvent) => {
      const t = e.target as Element;
      const kg = t.closest<SVGElement>('.iso-n[data-i]'); if (edit?.key && kg && edit.key(e, sc.nodes[+kg.dataset.i!])) { e.preventDefault(); e.stopPropagation(); return; }
      const ke = t.closest<SVGElement>('.iso-e[data-key]'); if (edit?.edge && ke && edit.edge(ke.dataset.key!, e)) { e.preventDefault(); e.stopPropagation(); return; }
      // a model's badge is a problem mark: the page's mark handler opens its cause
      if ((e.key === 'Enter' || e.key === ' ') && !t.closest('.pmark') && t.closest('.iso-n, .iso-p[data-drill], [data-href], [data-zoom]')) { e.preventDefault(); act(e); return; }
      if (e.key === 'Escape' && leg) { e.stopPropagation(); closeLeg(); return; }
      if (e.key === 'Escape' && side) { e.stopPropagation(); closeSide(); return; }
      if (e.key === 'Escape' && onUp && !t.closest('input')) { e.stopPropagation(); onUp(); return; }
      if (t.closest('input, .iso-leg')) return;
      const kz = ({ '+': 1.25, '=': 1.25, '-': 0.8 } as Record<string, number>)[e.key]; if (kz) { e.preventDefault(); zoomAt(kz); return; }
      if (e.key === '0') { if (edit) reframe(); else fit(); return; }
      const pan = ({ ArrowLeft: [40, 0], ArrowRight: [-40, 0], ArrowUp: [0, 40], ArrowDown: [0, -40] } as Record<string, number[]>)[e.key]; if (pan && t === host) { e.preventDefault(); touch(); tx += pan[0]; ty += pan[1]; apply(); }
    });
    on(window, 'resize', apply);
    return () => ac.abort();
  });
  // the entity a model draws and its problem's drill, for its badge's mark (kit/post.ts markProblems); no attribute, so the
  // markup stays the copy's. A drill read after the first draw (a cluster's worst service) reaches the badge through update
  const ent = (el: Element, n: INode) => { const set = (x: INode) => { if (x.ent || x.pk) isoEnts.set(el, { ent: x.ent ?? '', pk: x.pk }); else isoEnts.delete(el); }; set(n); return { update: set }; };
  // a connection being drawn from a model's port, and the ground point under the pointer
  let link = $state<{ n: INode; x: number; y: number; at: [number, number] } | null>(null);
  let over = $state<number | null>(null);
  // cold test 8: the platform under a drag that would land on open ground lights as the drop target, as a block does
  let overPlat = $state<number | null>(null);
  const platAt = (e: MouseEvent) => { const g = (document.elementsFromPoint?.(e.clientX, e.clientY) ?? []).map((x) => x.closest<SVGElement>('[data-pi]')).find(Boolean); return g ? +g.dataset.pi! : null; };
  const uid = $props.id(), clip = `iso-cut-${uid}`;
  const alwaysOn = (cls: string) => !/\b(q|hide)\b/.test(cls); // a name plate shown whatever the hover and the zoom
  const toWorld = (e: MouseEvent): [number, number] => { const { r, s, ox, oy } = unit(); const ux = (e.clientX - r.left - ox) / s + vb[0], uy = (e.clientY - r.top - oy) / s + vb[1]; return Pinv((ux - tx) / k, (uy - ty) / k); };
  const sp = (x: number, y: number) => P(x, y).map(f1).join(',');
  const isHot = (ids: string) => hot != null && ids.split(' ').includes(String(hot));
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="iso-stage {cls}" style="--iso-ctl-top: {top + 4}px" tabindex="0" role="region" aria-label="{label}, drawn in isometric. Plus and minus zoom, arrow keys pan, 0 fits." bind:this={host}>
  <div class="iso-vp" inert={leg || !!sideList} data-vqa-overlay={leg || sideList ? '1' : undefined}><svg class="iso-svg {lod}" class:drag={dragging} viewBox={vb.map(f1).join(' ')} role="group" aria-label={sc.label} bind:this={svgEl} style="top:{top}px;height:calc(100% - {top + foot}px)">
    <IsoDefs />
    <g class="vp" transform="translate({f1(tx)},{f1(ty)}) scale({k.toFixed(3)})">
      {#each L.plats as p, i (i)}
        {#if p.href}<g class={p.cls} class:drop={overPlat === i || p.drop} data-pi={edit ? i : undefined} data-entity={p.ent} data-href={p.href} tabindex="0" role="link" aria-label={p.aria}><title>{p.title}</title><Shapes list={p.faces} /></g>
        {:else if p.drill}<g class={p.cls} class:drop={overPlat === i || p.drop} data-pi={edit ? i : undefined} data-entity={p.ent} data-drill={p.drill} tabindex="0" role="button" aria-label={p.aria}><title>{p.title}</title><Shapes list={p.faces} /></g>
        {:else}<g class={p.cls} class:drop={overPlat === i || p.drop} data-pi={edit ? i : undefined} data-entity={p.ent}><title>{p.title}</title><Shapes list={p.faces} /></g>{/if}
      {/each}
      {#each L.edges as e, i (i)}<g class="iso-e {e.cls}" class:hot={isHot(e.ids)} data-e={e.ids} data-key={e.key} tabindex={e.key ? 0 : undefined} role={e.key ? 'button' : undefined} aria-label={e.aria}>{#if e.key}<path class="hit" d={e.d} />{/if}<path class="ch" d={e.d} /><path class="flw" d={e.d} marker-end="url(#iso-a-{e.marker})" style={e.wd ? `stroke-width:${e.wd}` : undefined} />{#if e.mv}<circle class="mv" r="3.2"><animateMotion dur="{e.mv}s" repeatCount="indefinite" path={e.d} /></circle>{/if}</g>{/each}
      <!-- the leader lines of the name plates always shown, before the conduit labels, so no leader draws over a label; a plate
           shown only on hover or near (q, hide) keeps its leader in its model's group, to show with it -->
      <g class="iso-lds" aria-hidden="true">{#each L.nodes as o (o.i)}{#if o.plate?.ld && alwaysOn(o.plate.cls)}<g class={o.plate.cls} transform={o.plate.tf}><path class="ld" d={o.plate.ld} /></g>{/if}{/each}</g>
      <!-- conduit labels after every conduit, so no conduit that shares a lane draws over a label -->
      {#each L.edges as e, i (i)}{#if e.lb}<g class="iso-e {e.cls}" class:hot={isHot(e.ids)} data-e={e.ids}><g class="lb" class:hide={e.lb.hide} transform={e.lb.tf}><rect x={e.lb.x} y={e.lb.y} width={e.lb.w} height="17" rx="8.5" /><text x={e.lb.tx} y={e.lb.ty}>{e.lb.text}</text></g></g>{/if}{/each}
      {#each L.nodes as o (o.i)}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <g class={o.cls} class:drop={over === o.i} use:ent={o.n} data-i={o.i} data-entity={o.ent} data-key={o.n.key} data-name={edit ? o.n.name : undefined} tabindex={o.aria ? 0 : undefined} role={o.aria ? (o.n.more ? 'button' : 'link') : undefined} aria-label={o.aria ?? undefined}>{#if o.sel}<polygon class="selg" points={o.sel} />{/if}<use href="#iso-m-{o.n.kind}" transform={o.tf} />{#if edit?.connect}{@const pp = P((o.n.x ?? 0) + 0.55, (o.n.y ?? 0) - 0.55, 0.3)}<circle class="iso-port" cx={f1(pp[0])} cy={f1(pp[1])} r="10"><title>Drag to connect {o.n.name}</title></circle>{/if}{#if o.bdg}<g class="bdg" transform={o.bdg.tf}><circle r="6.5" /><text y="3.2">{o.bdg.g}</text></g>{/if}{#if o.plate}{@const pl = o.plate}<g class={pl.cls} transform={pl.tf}>{#if pl.ld && !alwaysOn(pl.cls)}<path class="ld" d={pl.ld} />{/if}<rect width={pl.w} height={pl.ph} rx={Math.min(pl.ph / 2, 10)} /><rect class="stripe" x="3" y="4" width="3" height={pl.ph - 8} rx="1.5" /><text x="8" y="13.5">{pl.text}</text>{#if pl.text2}{' '}<text x="8" y="26.5">{pl.text2}</text>{/if}{#if pl.kl}{' '}<text class="k" x="8" y={pl.ky ?? 27}>{pl.kl}</text>{/if}{#if pl.g}<g class="bdg" transform="translate({pl.gx},{pl.ph / 2})"><circle r="6.5" /><text y="3.2">{pl.g}</text></g>{/if}</g>{/if}</g>
      {/each}
      <!-- cold test 5 B5: the connections' wide hit areas, above every name plate, clipped off the models and their rings; they paint nothing, so no label is covered -->
      {#if L.edges.some((e) => e.key)}<clipPath id={clip}><path clip-rule="nonzero" d={L.cut} /></clipPath><g class="iso-hits" clip-path="url(#{clip})">{#each L.edges as e, i (i)}{#if e.key}<path class="hit" data-hit={e.key} d={e.d} />{/if}{/each}</g>{/if}
      {#if link}<polyline class="iso-ghost" points="{sp(link.x, link.y)} {sp(link.at[0], link.at[1])}" />{/if}
      <!-- the signposts after every volume (feedback 7 and 9): a district's or a step's name is never hidden; the plate zooms to it -->
      <!-- every signpost's post under every signpost: a post that runs past another sign never paints over its name -->
      <g class="iso-stems">{#each L.signs as g, i (i)}<path class="stem" d={g.stem} />{/each}</g>
      {#each L.signs as g, i (i)}<g class={g.cls} data-zoom={i} data-entity={g.ent} data-area={g.area} tabindex="0" role="button" aria-label={g.title}><title>{g.title}</title><g transform={g.tf}>{#if tapH > g.h + 4}<rect class="tap" y={(g.h - tapH) / 2} width={g.w} height={tapH} />{/if}<rect y={coarse ? -2 : undefined} width={g.w} height={coarse ? g.h + 4 : g.h} rx="4" /><text x="8" y="14">{g.text}</text>{#if g.chip}<rect class="chip" x={g.chip.x} y="3" width={g.chip.w} height="14" rx="7" /><text class="chip" x={g.chip.x + 6} y="14">{` ${g.chip.text}`}</text>{/if}</g></g>{/each}
      {#each L.flags as f, i (i)}{#if f.href}<g class={f.cls} data-href={f.href} tabindex="0" role="link" aria-label={f.aria}><rect x={f.x} y={f.y} width={f.w} height={f.h} rx="10" /><text x={f.tx} y={f.ty}>{f.text}</text><path class="stem" d={f.stem} /></g>{:else}<g class={f.cls}><rect x={f.x} y={f.y} width={f.w} height={f.h} rx="10" /><text x={f.tx} y={f.ty}>{f.text}</text><path class="stem" d={f.stem} /></g>{/if}{/each}
    </g>
  </svg></div>
  <div class="iso-ui tl" bind:this={tlEl}>{#if crumb}<span class="iso-crumb"><button type="button" data-iso-up>{up}</button> › {crumb}</span>{/if}{#if level != null}<span class="seg iso-lv" role="group" aria-label="Level of detail">{#each LVN as l, i (l)}<button type="button" data-iso-lv={i} aria-current={i === level ? 'step' : undefined}>{l}</button>{/each}</span>{/if}{#if sc.far || far}<button type="button" class="btn sm" data-iso-far aria-pressed={far}>{far ? 'Show one hop' : 'Show one more hop'}</button>{/if}<button type="button" class="btn sm" data-iso-leg aria-expanded={leg} bind:this={legBtn}>Legend</button>{@render tools?.()}</div>
  <div class="zoom iso-ui br" role="group" aria-label="Zoom"><button type="button" data-z="1.25" aria-label="Zoom in">+</button><button type="button" data-z="0.8" aria-label="Zoom out">&minus;</button>{#if !atFrame}<button type="button" data-z="0" aria-label="Fit" class="iso-fit">fit</button>{/if}</div>
  <!-- text diet (2026-12-29): the caption that says what the drawing shows and how to move it is read in the Legend and by
       a screen reader, never drawn under the drawing by default -->
  <p class="iso-note visually-hidden" bind:this={noteEl}>{sc.note || ''}</p>
  <span class="visually-hidden" aria-live="polite">Zoom {Math.round(k * 100)}%{framedSay ? `. ${framedSay}` : ''}</span>
  <div class="iso-tip" class:sm={!!edit} hidden={!tip} bind:this={tipEl}>{#if tip}{@const n = tip.n}<b>{n.name}</b>{M[n.kind][1]}{n.kl ? ` · ${n.kl}` : ''}{n.sub ? ` · ${n.sub}` : ''}<br /><span class="st-l" style="--st:var(--c-{toneOf('isoNode.state', n.state)})"><i></i>{n.stw ?? wordOf('isoNode.state', n.state)}</span>{#if n.act}<br />{n.act}{:else if n.href}<br />Select to open its page{/if}{/if}</div>
  {#if sideList}<section class="iso-leg iso-side" aria-label={sideList.title} tabindex="-1" bind:this={sideEl} style:inset-block-start="{top - 8}px"><button type="button" class="icon-btn iso-leg-x" data-iso-side-x aria-label="Close the list">✕</button><h2>{sideList.title}</h2><ul class="side">{#each sideList.items as it, i (i)}<li><span class="st-l" style="--st:var(--c-{toneOf('isoNode.state', it.state)})" title={wordOf('isoNode.state', it.state)}><i></i></span>{#if it.href}<a href={it.href}>{it.name}</a>{:else}<b>{it.name}</b>{/if}{#if it.sub}<small>{it.sub}</small>{/if}</li>{/each}</ul>{#if sideList.note}<p>{sideList.note}</p>{/if}</section>{/if}
  {#if leg}<section class="iso-leg" aria-label="Legend of the isometric view" tabindex="-1" bind:this={legEl} style:inset-block-start="{top - 8}px"><button type="button" class="icon-btn iso-leg-x" data-iso-leg-x aria-label="Close the legend">✕</button><h2>Legend</h2>{#if sc.note}<p class="iso-leg-note">{sc.note}</p>{/if}<p>One model for each product kind, then the areas this drawing stands them on. The lamp, the outline and the plate stripe carry the state.</p>
    {#if lg.states.length}<h3>States</h3><Legend cls="states" items={lg.states} key={(x) => x}>{#snippet sample(x)}<IsoMini kind="service" st={x} />{/snippet}{#snippet label(x)}{wordOf('isoNode.state', x)}{/snippet}</Legend>{/if}
    {#if lg.edges.length}<h3>Relations</h3><Legend cls="edges" items={lg.edges} key={(x) => x[0]}>{#snippet sample(x)}<svg class="iso-e {x[0]}" width="34" height="8"><path class="flw" d="M2 4H32" /></svg>{/snippet}{#snippet label(x)}{x[1]}{/snippet}</Legend>{/if}
    {#if areas.length}<h3>Areas</h3><Legend cls="areas" items={areas} key={(x) => x[0]}>{#snippet sample(x)}{#if x[0] === 'iso-flag'}<svg class="iso-flag" width="34" height="18"><rect x="2" y="3" width="30" height="12" rx="6" /></svg>{:else}<svg width="34" height="20"><g class="iso-p {x[0] === 'rung' ? 'rung' : 'district'}{x[0] === 'cluster' ? ' cluster' : ''}">{#if x[0] === 'rung'}<polygon class="ql" points="2,9 17,16 17,19 2,12" /><polygon class="qr" points="17,16 32,9 32,12 17,19" />{/if}<polygon class="qt" points="17,2 32,9 17,16 2,9" /></g></svg>{/if}{/snippet}{#snippet label(x)}{x[1]}{/snippet}</Legend>{/if}
    <!-- RC40: every mark on a block, from the one mark list (scenes.ts MARKS) -->
    {#if lg.marks.length}<h3>Marks</h3><Legend cls="marks" items={lg.marks} key={(x) => x.k}>{#snippet sample(x)}<span class="g g-{x.tone ?? 'unknown'}" aria-hidden="true">{x.g}</span>{/snippet}{#snippet label(x)}{x.text}{/snippet}</Legend>{/if}
    {#each fam as [f, ks] (f)}<h3>{f}</h3><Legend cls="kinds" items={ks} key={(x) => x[0]}>{#snippet sample(x)}<IsoMini kind={x[0]} />{/snippet}{#snippet label(x)}<b>{x[1][0]}</b> <small>{x[1][1]}</small>{/snippet}</Legend>{/each}</section>{/if}
</div>
