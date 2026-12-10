<script lang="ts">
  // The mockup's fleet map (#mapwrap, its canvas, HUD, zoom, minimap and full-screen button), markup character for
  // character apart from Svelte syntax. The canvas draws the server's layout (bounds and group positions from fleet-map,
  // node pages from fleet-map-nodes through the map adapter) with the renderer lib/fleetMap already ports from the map
  // mockup: render, the minimap and the view math. Zoom, pan, the level ladder and fit are the mockup's handlers.
  import { onMount, onDestroy, untrack, type Snippet } from 'svelte';
  import { FleetMapStore, type GroupBy, type MapScope } from '../data/api/map.ts';
  import { render, readPalette, placeNodes, placeEdges, drawMinimap, type PlacedNode, type PlacedEdge, type MiniTransform, type Rect } from '../../lib/fleetMap/render';
  import { Camera, L1, L2, L3, LEVEL_NAMES, NODE_R, clampK, fitK, fitView, gapOf, kForGap, level, toWorld, viewFor, zoomAt, type Viewport } from '../../lib/fleetMap/view';
  import { circleAt } from '../../lib/fleetMap/hit';
  import { groupCount, type Lens, type MapGroup } from '../../lib/fleetMap/lens';
  import type { GapKind } from '../../lib/fleetMap/modes';
  import RenderRail from './RenderRail.svelte';
  import IsoStage from '../iso/IsoStage.svelte';
  import { neighbourhood } from '../iso/scenes.ts';
  import { loadIso, type ServiceModel } from '../data/api/entity.ts';
  import { focus, focusService, exitFocus } from './focus.svelte.ts';
  import { focusView, renderFocus, hitFocus, edgeTip, type FocusFrame } from '../../lib/fleetMap/focus';
  import { prefersReducedMotion } from '../../lib/motion';
  import { attentionCategoryLabel } from '../../lib/entityLabels';
  import { areaHooks } from '../hooks.ts';
  import { svcLink } from '../kit/selection.ts';
  import { fmt, G, STL, complianceTone, q } from '../kit/kit.ts';
  import { countOf } from '../../lib/format';
  import type { ProductAttentionList } from '../../lib/api.ts';
  type Item = NonNullable<ProductAttentionList['items']>[number];

  // scope is the address's Showing (home.ts scopeQuery): the page passes it so the map reloads when the picker moves it
  // hi is the item the queue beside the map highlights (the mockup's meHi): its service and direct neighbours stand out,
  // and pan (a new number each time) flies to the service; onclearhi drops it (Whole fleet, Escape)
  type Hi = { name: string; label: string; pan: number };
  type Props = { store: FleetMapStore; groupBy: GroupBy; scope: MapScope; lens: Lens; problems: boolean; gaps?: ReadonlySet<GapKind> | null; security?: boolean; fs: boolean; items: Item[]; queue?: Snippet; hi?: Hi | null; onclearhi?: () => void; pick?: string };
  let { store, groupBy, scope, lens, problems, gaps = null, security = false, fs, items, queue, hi = null, onclearhi, pick = '' }: Props = $props();
  let railOpen = $state(false);
  const by = $derived(Object.fromEntries(['error', 'warning', 'info'].map((s) => [s, items.filter((it) => it.severity === s)])) as Record<string, Item[]>);

  let cv: HTMLCanvasElement;
  let mini: HTMLCanvasElement;
  let wrap: HTMLDivElement;
  const cam = new Camera();
  let vp: Viewport = { w: 1, h: 1 };
  let fitk = 1;
  let lv = $state(0);
  let crumbs = $state<string[]>([]);
  // the view has left the fit (zoomed or panned): Whole fleet is a way back, even with no group under the centre
  let away = $state(false);
  let panned = 0; // the last hi.pan flown to
  let miniT: MiniTransform | null = null;
  let raf = 0;
  let placed: PlacedNode[] = [];
  let pedges: PlacedEdge[] = [];
  let drawnOnce = false;
  // the mockup's selection panel (showPanel/hidePanel) and hover tip (hoverAt/showTip/hideTip)
  let sel = $state<PlacedNode | null>(null);
  let tip = $state<{ l: number; t: number; n?: PlacedNode; g?: MapGroup } | null>(null);
  let hoverGroup: string | null = null;
  // a node's status is an API compliance status or already a tone; the badge colour follows the tone
  const toneOfNode = (s?: string | null) => (s && s in G ? s : complianceTone(s));
  const COL: Record<string, string> = { ok: 'ok', warn: 'warn', err: 'err', reference: 'info' };
  const statusText = (n: PlacedNode['node']) => (n.external ? 'External' : n.inferred ? 'Inferred' : STL[toneOfNode(n.status)] ?? 'Unknown');
  const nameOf = (n: PlacedNode['node']) => n.name || n.label || n.key;
  const neighbours = (p: PlacedNode) => ({ out: pedges.filter((e) => e.a === p).map((e) => e.b), inc: pedges.filter((e) => e.b === p).map((e) => e.a) });
  const openNode = (n: PlacedNode['node']) => (location.hash = svcLink({ name: nameOf(n), external: n.external }));
  const openSvc = (p: PlacedNode) => openNode(p.node);
  // the mockup's nodeAt and groupAt: the Groups level draws no service, so a service is hit from Services on (the nearest
  // drawn one), and a group bubble only on Groups, where a click zooms into it
  const hitAt = (sx: number, sy: number) => {
    if (level(gapOf(cam.view.k)) < 1) return null;
    const [wx, wy] = toWorld(cam.view, sx, sy); const r = Math.max(NODE_R * 2.2, 7 / cam.view.k);
    let best: PlacedNode | null = null, bd = r * r;
    for (const p of placed) { const d = (p.x - wx) ** 2 + (p.y - wy) ** 2; if (p.vis && d < bd) { bd = d; best = p; } }
    return best;
  };
  const groupAt = (sx: number, sy: number) => { if (level(gapOf(cam.view.k)) > 0) return null; const [wx, wy] = toWorld(cam.view, sx, sy); return circleAt(store.answer?.groups ?? [], wx, wy); };
  function flyToGroup(g: MapGroup) { cam.go(viewFor(vp, g.x, g.y, clampK(Math.max(Math.min((vp.w - 80) / (2 * g.r), (vp.h - 120) / (2 * g.r)), kForGap(L1 * 1.3)), fitk))); request(); }
  const groupMatch = (g: MapGroup) => { const s = g.match?.services, d = g.match?.dependencies; const a = (k: 'matched' | 'expectedOnly' | 'observedOnly' | 'insufficient') => (s?.[k] ?? 0) + (d?.[k] ?? 0); return { matched: a('matched'), eno: a('expectedOnly'), one: a('observedOnly'), ins: a('insufficient') }; };

  // focus mode (the mockup's focusService/exitFocus): the diagram has its own space, so entering saves the map's view
  // and leaving puts it back; the cards fade in from the centre over 240 ms
  let ffr: FocusFrame | null = null;
  let ft0 = 0;
  let restoreView: typeof cam.view | null = null;
  let railWasOpen = false;
  let hoverEdge = $state<string | null>(null);
  let hoverNode: string | null = null;
  let etip = $state<{ l: number; t: number; e: ReturnType<typeof edgeTip> } | null>(null);
  let focusLive = $state('');
  const FL = $derived(focus.L);
  let ctxPend = '';
  $effect(() => { const c = q().get('ctx') ?? ''; ctxPend = c.startsWith('svc:') ? c.slice(4) : ''; if (ctxPend) request(); });
  // Details with a declared service selected (the 3D mockup copy's isoAuto): its neighbourhood fades in over the map in
  // isometric; zooming out, the crumb back to the map, another level or Escape fades back to the 2D map
  const isoKey = $derived(lv === 3 && !FL && sel && !sel.node.external && !sel.node.inferred ? nameOf(sel.node) : '');
  let isoSvc = $state<ServiceModel | null>(null);
  let isoIn = $state(false), isoOn = $state(false);
  $effect(() => {
    const k = isoKey; let live = true;
    if (!k) { isoIn = false; isoOn = false; const t = setTimeout(() => { if (live) isoSvc = null; }, prefersReducedMotion() ? 0 : 320); return () => { live = false; clearTimeout(t); }; }
    loadIso(k).then((v) => { if (!live || !v) return; isoSvc = v; requestAnimationFrame(() => requestAnimationFrame(() => { if (!live) return; isoIn = true; setTimeout(() => { if (live) isoOn = true; }, prefersReducedMotion() ? 0 : 320); })); });
    return () => { live = false; };
  });
  const isoExit = (l: number) => { isoIn = false; isoOn = false; requestAnimationFrame(() => ladder(l)); cv?.focus({ preventScroll: true }); };
  const fT = (now = performance.now()) => (prefersReducedMotion() ? 1 : Math.min(1, (now - ft0) / 240));
  $effect(() => {
    const L = focus.L;
    untrack(() => {
      sel = null; tip = null; etip = null; hoverEdge = null; hoverNode = null;
      if (L) {
        if (!restoreView) restoreView = { ...cam.view };
        if (L.hops > 1 && railOpen) { railWasOpen = true; railOpen = false; }
        ft0 = performance.now();
        requestAnimationFrame(() => { resize(); cam.set(focusView(L, vp)); request(); });
        focusLive = `Focus on ${nameOf(L.focus)}: ${L.callers} services call it, it calls ${L.callees}. Escape returns to the whole fleet.`;
      } else if (restoreView) {
        if (railWasOpen) { railWasOpen = false; railOpen = true; }
        if (focus.restore) cam.set(restoreView);
        restoreView = null; ffr = null; focusLive = '';
        request();
      }
    });
  });

  const request = () => { if (!raf) raf = requestAnimationFrame(frame); };
  function frame(now: number) {
    raf = 0;
    if (cam.step(now)) request();
    draw();
    if (focus.L && fT(now) < 1) request();
  }

  function groupsInView() {
    const a = store.answer;
    if (!a?.groups) return [];
    const [x0, y0] = toWorld(cam.view, 0, 0), [x1, y1] = toWorld(cam.view, vp.w, vp.h);
    return a.groups.filter((g) => g.x + g.r >= x0 && g.x - g.r <= x1 && g.y + g.r >= y0 && g.y - g.r <= y1);
  }

  function draw() {
    const a = store.answer;
    const ctx = cv?.getContext('2d');
    if (!a || !ctx) return;
    const dpr = devicePixelRatio || 1;
    const P = readPalette();
    if (focus.L) { ffr = renderFocus(ctx, focus.L, { view: cam.view, w: vp.w, h: vp.h, dpr, palette: P, t: fT(), hoverEdge, hoverNode }); return; }
    const inView = groupsInView();
    lv = level(gapOf(cam.view.k));
    // a highlighted service still to fly to reads the node pages even on the Groups level, to find where it is
    // ponytail: reads every group in view (the page cache bounds it); ask the server for the item's group if that grows
    store.request((hi && hi.pan !== panned) || ctxPend ? Math.max(lv, 1) : lv, inView.map((g) => g.key));
    placed = [];
    const edges: PlacedEdge[] = [];
    for (const g of inView) {
      const pg = store.page(g.key);
      if (!pg) continue;
      const ns = placeNodes(g, pg, lens);
      placed.push(...ns);
      edges.push(...placeEdges(pg, ns));
    }
    pedges = edges;
    // the mockup's meHi: the highlighted service and its direct neighbours, flown to (kForGap(56)) once its node is drawn
    const subj = hi ? placed.find((p) => nameOf(p.node) === hi.name) : undefined;
    if (subj && hi && hi.pan !== panned) { panned = hi.pan; cam.go(viewFor(vp, subj.x, subj.y, clampK(kForGap(56), fitk))); request(); }
    // the mockup's syncMap: the context bar's service (?ctx=svc:<name>) is selected and flown to once its node is drawn
    const cs = ctxPend ? placed.find((p) => nameOf(p.node) === ctxPend) : undefined;
    if (cs) { ctxPend = ''; sel = cs; cam.go(viewFor(vp, cs.x, cs.y, Math.max(cam.view.k, kForGap(60)))); request(); }
    const blast = subj ? new Set([subj, ...neighbours(subj).out, ...neighbours(subj).inc].map((p) => p.node.key)) : null;
    const t0 = performance.now();
    render(ctx, { groups: a.groups ?? [], ribbons: a.ribbons ?? [], nodes: placed, edges, view: cam.view, w: vp.w, h: vp.h, dpr, palette: P, lens, groupBy, hoverGroup, reserved: reserved(), mode: gaps ? { kind: 'gaps', gaps } : security ? { kind: 'security' } : problems ? { kind: 'problems' } : blast ? { kind: 'blast', nodes: blast } : undefined });
    // the first paint of the fleet, for the scale spec (stress.spec.ts reads the measure)
    if (!drawnOnce) { drawnOnce = true; performance.measure?.('fleetmap:first-draw', { start: t0 }); }
    // the mockup's centreGroup: the group under the middle of the canvas once services are drawn
    const [mx, my] = toWorld(cam.view, vp.w / 2, vp.h / 2);
    const g = inView.length === 1 ? inView[0] : lv >= 1 ? circleAt(a.groups ?? [], mx, my) : null;
    const c = g ? g.label || g.key : '';
    if (c !== (crumbs[0] ?? '')) crumbs = c ? [c] : []; // a new array every frame re-rendered the breadcrumb on every frame
    const b = drawnBounds(), fv = b && fitView(b, vp), v = cam.view;
    away = !!fv && (Math.abs(v.k / fv.k - 1) > 0.02 || Math.abs(v.tx - fv.tx) + Math.abs(v.ty - fv.ty) > 4);
    const mctx = mini?.getContext('2d');
    if (mctx && a.bounds) miniT = drawMinimap(mctx, a.groups ?? [], a.bounds, cam.view, vp.w, vp.h, mini.width, mini.height, P);
  }

  // the screen areas the HUD covers (crumbs and ladder, Needs attention, minimap, full screen, zoom, an open rail): no
  // card or name is drawn under them (home-17)
  function reserved(): Rect[] {
    if (!cv || !wrap) return [];
    const c = cv.getBoundingClientRect();
    return [...wrap.querySelectorAll<HTMLElement>('.graph > .hud, #rail-open, #mini, #map-fs, .graph > .zoom, #rail')].filter((el) => !el.hidden && el.offsetParent).map((el) => {
      const r = el.getBoundingClientRect();
      return [r.left - c.left - 6, r.top - c.top - 6, r.right - c.left + 6, r.bottom - c.top + 6] as Rect;
    });
  }

  function resize() {
    if (!cv) return;
    const r = cv.getBoundingClientRect();
    const dpr = devicePixelRatio || 1;
    vp = { w: Math.max(1, r.width), h: Math.max(1, r.height) };
    cv.width = Math.round(vp.w * dpr);
    cv.height = Math.round(vp.h * dpr);
    const b = drawnBounds(); if (b) fitk = fitK(b, vp);
  }
  // the fleet the map frames: the groups that draw something under the lens (an empty group, such as no external system
  // in a team's scope, would put the centre of the fitted view on nothing)
  function drawnBounds() {
    const a = store.answer; if (!a?.bounds) return null;
    const gs = (a.groups ?? []).filter((g) => groupCount(g, lens) > 0);
    if (!gs.length) return a.bounds;
    return { minX: Math.min(...gs.map((g) => g.x - g.r)), minY: Math.min(...gs.map((g) => g.y - g.r)), maxX: Math.max(...gs.map((g) => g.x + g.r)), maxY: Math.max(...gs.map((g) => g.y + g.r)) };
  }
  // a new grouping or scope starts on the Groups level, as the mockup's does: a team's scope grouped by team is one group,
  // whose fit alone would land on its services (home-18)
  function regroup() { const b = drawnBounds(); if (focus.L || !b) return fit(); cam.go(viewFor(vp, (b.minX + b.maxX) / 2, (b.minY + b.maxY) / 2, Math.min(fitk, kForGap(L1 * 0.6)))); request(); }
  // the Fit the whole fleet button and the Whole fleet crumb (whole) land on the Groups level where the fit of what is drawn would land closer, as
  // the mockup's fit of its layout does: a team's scope grouped by team is one group, whose own fit lands on its services
  function fit(whole = false) { const b = drawnBounds(); if (focus.L) cam.go(focusView(focus.L, vp)); else if (b) cam.go(whole && level(gapOf(fitK(b, vp))) > 0 ? viewFor(vp, (b.minX + b.maxX) / 2, (b.minY + b.maxY) / 2, kForGap(L1 * 0.6)) : fitView(b, vp)); request(); }
  // the buttons and keys glide; the wheel jumps (animate false), as the mockup's zoomAt does: an animated move restarted
  // by every wheel event from where the last one had got to kept only a sliver of each step, so a burst barely zoomed
  function zoomBy(f: number, sx = vp.w / 2, sy = vp.h / 2, animate = true) { cam.go(zoomAt(cam.view, sx, sy, f, focus.L ? 0.4 : fitk), animate); request(); }
  function ladder(l: number) {
    const target = [L1 * 0.6, L1 * 1.4, L2 * 1.4, L3 * 1.2][l];
    const [cx, cy] = toWorld(cam.view, vp.w / 2, vp.h / 2);
    // unclamped, as the mockup's ladder: one group fits closer than the Groups level, which half the fit cannot reach
    cam.go(viewFor(vp, cx, cy, l === 0 ? Math.min(fitk, kForGap(target)) : kForGap(target)));
    request();
  }

  // drag pans, the wheel zooms about the pointer, a click on a service opens it
  let drag: { x: number; y: number; tx: number; ty: number; moved: boolean } | null = null;
  function down(e: PointerEvent) { drag = { x: e.clientX, y: e.clientY, tx: cam.view.tx, ty: cam.view.ty, moved: false }; cv.setPointerCapture?.(e.pointerId); }
  function move(e: PointerEvent) {
    if (!drag && focus.L && ffr) {
      const r = cv.getBoundingClientRect(); const x = e.clientX - r.left, y = e.clientY - r.top; const h = hitFocus(focus.L, ffr, x, y);
      const ne = h.edge?.id ?? null, nn = h.node?.key ?? null;
      if (ne !== hoverEdge || nn !== hoverNode) { hoverEdge = ne; hoverNode = nn; request(); }
      cv.style.cursor = ne || nn ? 'pointer' : '';
      etip = h.edge ? { l: Math.max(8, Math.min(x + 14, vp.w - 300)), t: Math.max(8, Math.min(y + 14, vp.h - 150)), e: edgeTip(h.edge, focus.L.asOf) } : null;
      return;
    }
    if (!drag) {
      const r = cv.getBoundingClientRect(); const x = e.clientX - r.left, y = e.clientY - r.top;
      const n = hitAt(x, y) ?? undefined, g = n ? undefined : groupAt(x, y) ?? undefined;
      if ((g?.key ?? null) !== hoverGroup) { hoverGroup = g?.key ?? null; request(); }
      tip = n || g ? { l: Math.max(8, Math.min(x + 14, vp.w - 260)), t: Math.max(8, Math.min(y + 14, vp.h - 120)), n, g } : null; cv.style.cursor = n || g ? 'pointer' : ''; return;
    }
    tip = null;
    const dx = e.clientX - drag.x, dy = e.clientY - drag.y;
    if (Math.abs(dx) + Math.abs(dy) > 3) drag.moved = true;
    cam.set({ k: cam.view.k, tx: drag.tx + dx, ty: drag.ty + dy });
    request();
  }
  function up(e: PointerEvent) {
    const d = drag;
    drag = null;
    if (!d || d.moved) return;
    const r = cv.getBoundingClientRect();
    const x = e.clientX - r.left, y = e.clientY - r.top;
    // the mockup's clickAt: in focus a click opens the card and Shift moves the focus to it; on the map a click opens the
    // service and Shift focuses it; on the Groups level a click on a group zooms into it; a click on nothing deselects
    if (focus.L) { const n = ffr && hitFocus(focus.L, ffr, x, y).node; if (n) { if (e.shiftKey && n.key !== focus.L.focus.key) void focusService(n.key, { hops: focus.L.hops }); else openNode(n); } return; }
    const n = hitAt(x, y);
    if (n) { if (e.shiftKey) void focusService(n.node.key); else openSvc(n); return; }
    const g = groupAt(x, y);
    if (g) { tip = null; hoverGroup = null; flyToGroup(g); return; }
    sel = null;
  }
  function dbl(e: MouseEvent) { const r = cv.getBoundingClientRect(); const x = e.clientX - r.left, y = e.clientY - r.top; if (focus.L) { const n = ffr && hitFocus(focus.L, ffr, x, y).node; if (n) openNode(n); return; } const n = hitAt(x, y); if (n) openSvc(n); }
  // the mockup's wheel step (a pinch, a wheel with ctrlKey, steps harder); line and page deltas read as pixels
  function wheel(e: WheelEvent) {
    e.preventDefault();
    const r = cv.getBoundingClientRect();
    const dy = e.deltaY * (e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? vp.h : 1);
    zoomBy(Math.exp(-dy * (e.ctrlKey ? 0.01 : 0.0018)), e.clientX - r.left, e.clientY - r.top, false);
  }
  function key(e: KeyboardEvent) {
    const P = 60;
    const k = e.key;
    if (k === '+' || k === '=') zoomBy(1.5);
    else if (k === '-') zoomBy(1 / 1.5);
    else if (k === '0') fit();
    else if (k === 'Enter' && sel) openSvc(sel);
    else if (k === 'Escape' && sel) sel = null;
    else if (k === 'Escape' && hi) onclearhi?.();
    else if (k.startsWith('Arrow')) { const v = cam.view; cam.set({ k: v.k, tx: v.tx + (k === 'ArrowLeft' ? P : k === 'ArrowRight' ? -P : 0), ty: v.ty + (k === 'ArrowUp' ? P : k === 'ArrowDown' ? -P : 0) }); request(); }
    else return;
    e.preventDefault();
  }
  function miniDown(e: PointerEvent) { const t = miniT; if (!t) return; cam.go(viewFor(vp, (e.offsetX - t.ox) / t.s, (e.offsetY - t.oy) / t.s, cam.view.k)); request(); }

  // the answer for the grouping and the scope of the address; a new grouping or scope fits the fleet once, a new
  // snapshot keeps the view
  let fitted = '';
  const scopeKey = $derived(`${scope.scope ?? ''}:${scope.teams ?? ''}`);
  $effect(() => {
    const k = `${groupBy}|${scopeKey}`;
    void store.load(groupBy, '', untrack(() => scope)).then(() => {
      resize();
      // the first fit jumps: a glide from the default view crossed the Services level and read node pages the fitted
      // Groups level never draws (stress.spec.ts: the Groups level asks for no node page)
      if (fitted !== k) { if (!fitted && store.answer?.bounds && !focus.L) { cam.set(fitView(store.answer.bounds, vp)); request(); } else regroup(); fitted = k; } else request();
      flyToPick();
    });
  });
  // a team or domain picked in the find box (?domain=<name>, ?team=<name>) zooms into its group, as a click on it does
  let flown = '';
  function flyToPick() {
    const name = untrack(() => pick), k = `${groupBy}|${name}`;
    if (!name || flown === k) return;
    const g = (store.answer?.groups ?? []).find((x) => x.label === name || x.key === name || x.key.endsWith(':' + name));
    if (g) { flown = k; flyToGroup(g); }
  }
  $effect(() => { void pick; if (store.answer) untrack(flyToPick); });
  $effect(() => { void lens; void problems; void gaps; void security; void railOpen; void hi; request(); });
  $effect(() => { void fs; requestAnimationFrame(() => { resize(); fit(); }); });

  let ro: ResizeObserver | undefined;
  // the mockup's bench: frames zooming from the fitted fleet into the largest group and back, timed per level
  function bench(frames = 240) {
    const a = store.answer;
    if (!a?.bounds || !a.groups?.length) return null;
    const g = a.groups.slice().sort((x, y) => y.services - x.services)[0];
    const k0 = fitk, k1 = kForGap(L2 * 1.5), b = a.bounds;
    const times: number[] = [], byLevel: number[][] = [[], [], [], []];
    for (let i = 0; i < frames; i++) {
      const t = i < frames / 2 ? i / (frames / 2) : 2 - i / (frames / 2);
      const k = Math.exp(Math.log(k0) + (Math.log(k1) - Math.log(k0)) * t);
      cam.set(viewFor(vp, ((b.minX + b.maxX) / 2) * (1 - t) + g.x * t, ((b.minY + b.maxY) / 2) * (1 - t) + g.y * t, k));
      const t0 = performance.now(); draw(); cv.getContext('2d')?.getImageData(0, 0, 1, 1); const dt = performance.now() - t0;
      times.push(dt); byLevel[level(gapOf(cam.view.k))].push(dt);
    }
    const st = (x: number[]) => { if (!x.length) return null; const s2 = x.slice().sort((p, q) => p - q); return { n: s2.length, p50: +s2[Math.floor(s2.length / 2)].toFixed(2), p95: +s2[Math.floor(s2.length * 0.95)].toFixed(2), max: +s2[s2.length - 1].toFixed(2) }; };
    return { all: st(times), byLevel: byLevel.map(st) };
  }
  onMount(() => {
    focus.store = store;
    areaHooks.bench = bench;
    store.onChange = request;
    ro = new ResizeObserver(() => { resize(); request(); });
    ro.observe(wrap);
  });
  // f toggles full screen, as the button's aria-keyshortcuts says, unless the reader is typing
  function leaveFocus() { const it = focus.item; exitFocus(); if (it) queueMicrotask(() => (document.querySelector(`.ritem[data-item="${CSS.escape(it.entity?.key ?? '')}"]`) as HTMLElement | null)?.focus()); }
  const fKey = (e: KeyboardEvent) => { if (e.key === 'Escape' && focus.L && !document.querySelector('.drill, [role=dialog][aria-modal=true]')) { e.preventDefault(); leaveFocus(); return; } const el = e.target as HTMLElement; if (e.key !== 'f' || e.metaKey || e.ctrlKey || e.altKey || el.closest?.('input, textarea, select, [contenteditable]') || document.querySelector('.drill, [role=dialog][aria-modal=true]')) return; e.preventDefault(); toggleFs(); };
  // full screen keeps the address's query (scope, grouping, lens); Escape leaves it as the button does
  const fsHash = () => (fs ? '#/' : '#/graph') + (location.hash.includes('?') ? '?' + location.hash.split('?')[1] : '');
  const toggleFs = () => (location.hash = fsHash());
  const escFs = (e: KeyboardEvent) => { if (e.key === 'Escape' && fs && !e.defaultPrevented && !focus.L && !document.querySelector('.drill, [role=dialog][aria-modal=true], #search .spal')) { e.preventDefault(); toggleFs(); } };
  // entering full screen brings the map to the top of the window, its summary line above it, as the mockup does
  $effect(() => { if (fs) requestAnimationFrame(() => document.getElementById('summary')?.scrollIntoView?.({ block: 'start' })); });
  onDestroy(() => { exitFocus(false); if (focus.store === store) focus.store = null; if (areaHooks.bench === bench) delete areaHooks.bench; ro?.disconnect(); cancelAnimationFrame(raf); store.onChange = () => {}; });
</script>

<svelte:window onkeydown={(e) => { fKey(e); escFs(e); }} />
<div class="mapwrap" class:rail-open={railOpen} class:has-q={!!queue} class:iso-on={isoOn} id="mapwrap" bind:this={wrap}>
  {@render queue?.()}
  <div class="graph" data-tour="fleet-map">
    <!-- svelte-ignore a11y_no_interactive_element_to_noninteractive_role -->
    <canvas id="cv" tabindex="0" role="img" aria-roledescription="dependency map" aria-label="Fleet map grouped by {groupBy}. The section under the map lists the same groups worst first. Plus and minus zoom, arrow keys pan, 0 fits the fleet." bind:this={cv} onpointerdown={down} onpointermove={move} onpointerup={up} onpointerleave={() => { tip = null; etip = null; if (hoverGroup) { hoverGroup = null; request(); } }} ondblclick={dbl} onwheel={wheel} onkeydown={key}></canvas>
    <div class="hud">
      <nav class="crumbs" id="crumbs" aria-label="Where you are">{#if FL}<button type="button" onclick={() => exitFocus()}>Whole fleet</button><span class="sep" aria-hidden="true">›</span><button type="button" onclick={() => exitFocus()}>{FL.group}</button><span class="sep" aria-hidden="true">›</span><bdi>{focus.item ? `${attentionCategoryLabel(focus.item.category)}: ${nameOf(FL.focus)}` : nameOf(FL.focus)}</bdi>{:else if hi}<button type="button" onclick={() => onclearhi?.()}>Whole fleet</button><span class="sep" aria-hidden="true">›</span><bdi>{hi.label}: {hi.name}</bdi>{:else if crumbs.length || away}<button type="button" onclick={() => fit(true)}>Whole fleet</button>{#each crumbs as c (c)}<span class="sep" aria-hidden="true">›</span><bdi aria-current="location">{c}</bdi>{/each}{:else}<bdi>Whole fleet</bdi>{/if}</nav>
      <div class="ladder" role="group" aria-label="Level of detail" id="ladder" hidden={!!FL}>
        {#each LEVEL_NAMES as n, i (n)}<button type="button" data-l={i} aria-current={lv === i ? 'step' : undefined} onclick={() => ladder(i)}>{n}</button>{/each}
      </div>
    </div>
    <button type="button" class="rail-toggle" id="rail-open" aria-controls="rail" aria-expanded={railOpen} hidden={railOpen} onclick={() => { railOpen = true; queueMicrotask(() => document.getElementById('rail-body')?.focus()); }}>Needs attention <span class="sev err"><span class="g">✕</span>{fmt(by.error.length)}</span><span class="sev warn"><span class="g">▲</span>{fmt(by.warning.length)}</span></button>
    <canvas id="mini" width="168" height="120" hidden={lv === 0 || !!FL} aria-hidden="true" bind:this={mini} onpointerdown={miniDown}></canvas>
    <button type="button" class="btn sm map-fs" id="map-fs" aria-keyshortcuts="f" onclick={toggleFs}>{fs ? '← Exit full screen' : 'Full screen'}</button>
    <div class="zoom">
      <button type="button" id="zin" aria-label="Zoom in" onclick={() => zoomBy(1.5)}>+</button>
      <button type="button" id="zout" aria-label="Zoom out" onclick={() => zoomBy(1 / 1.5)}>&minus;</button>
      <button type="button" id="zfit" aria-label="Fit the whole fleet" style="--fs:var(--text-xs)" onclick={() => fit(true)}>fit</button>
    </div>
    <aside class="panel" id="panel" hidden={!sel} aria-label="Selected service">{#if sel}{@const v = sel.node}{@const nb = neighbours(sel)}{@const st = statusText(v)}<button type="button" class="icon-btn close" aria-label="Close" onclick={() => (sel = null)}>✕</button>
    <h2>{nameOf(v)}</h2>
    <span class="badge" style="--fg:{v.external ? 'var(--c-text-2)' : v.inferred ? 'var(--c-neutral)' : `var(--c-${COL[toneOfNode(v.status)] ?? 'neutral'})`}"><i></i>{st}</span>
    {#if v.inferred}<p class="note">Inferred: no contract declares it, so it has no owner, version or interfaces.</p>{/if}
    <dl>
      <dt>{groupBy === 'domain' ? 'Domain' : 'Group'}</dt><dd>{sel.group.label || sel.group.key}</dd>
      {#if !v.external}<dt>Owner</dt><dd>{#if v.owner}{v.owner}{:else}<span class="more">no owner</span>{/if}</dd>{/if}
      {#if v.version}<dt>Version</dt><dd>{v.version}</dd>{/if}
      {#if v.interfaces}<dt>Interfaces</dt><dd>{v.interfaces}</dd>{/if}
      {#if v.worst}<dt>Attention</dt><dd><ul><li><span style="--fg:var(--c-{v.severity === 'error' ? 'err' : 'warn'})">{v.severity === 'error' ? '✕' : '▲'}</span> {v.worst}</li></ul></dd>{/if}
      <dt>Depends on</dt><dd>{v.out ?? nb.out.length}{#if nb.out.length}<ul>{#each nb.out.slice(0, 5) as x (x.node.key)}<li><button type="button" onclick={() => (sel = x)}>{nameOf(x.node)}</button></li>{/each}</ul>{#if nb.out.length > 5}<span class="more">and {nb.out.length - 5} more</span>{/if}{:else}<span class="more">none in view</span>{/if}</dd>
      <dt>Depended on by</dt><dd>{v.in ?? nb.inc.length}{#if nb.inc.length}<ul>{#each nb.inc.slice(0, 5) as x (x.node.key)}<li><button type="button" onclick={() => (sel = x)}>{nameOf(x.node)}</button></li>{/each}</ul>{#if nb.inc.length > 5}<span class="more">and {nb.inc.length - 5} more</span>{/if}{:else}<span class="more">none in view</span>{/if}</dd>
    </dl>
    <button type="button" class="btn primary open" onclick={() => sel && openSvc(sel)}>Open {v.external ? 'external system' : 'service'}</button>{/if}</aside>
    <div id="tip" hidden={!tip && !etip} style={etip ? `left:${etip.l}px;top:${etip.t}px` : tip ? `left:${tip.l}px;top:${tip.t}px` : undefined}>{#if etip}{@const t = etip.e}<b>{t.title}</b>{#if t.problem}<span class={t.problem.sev === 2 ? 'e' : 'w'}>! {t.problem.text}</span><br>{/if}{#each t.lines as ln, i (i)}{#if i}<br>{/if}{ln}{/each}{:else if tip?.g}{@const g = tip.g}{@const m = groupMatch(g)}<b>{g.label || g.key}</b>{countOf(groupCount(g, lens), g.kind === 'external' ? 'external system' : 'service')}{#if g.attention.errors}{' · '}<span class="e">✕ {fmt(g.attention.errors)} with errors</span>{/if}{#if g.attention.warnings}{' · '}<span class="w">▲ {fmt(g.attention.warnings)} with warnings</span>{/if}<br>Declared ↔ observed: {g.match?.percent == null ? 'no evidence' : `${g.match.percent}% match`}<br>{fmt(m.matched)} matched · {fmt(m.eno)} expected, not observed · {fmt(m.one)} observed, not expected · {fmt(m.ins)} insufficient evidence<br>Click to zoom in{:else if tip?.n}{@const v = tip.n.node}<b>{nameOf(v)}</b>{v.external ? 'External system, no Pacto contract' : v.inferred ? 'Inferred: no contract declares it.' : `${statusText(v)}${v.version ? ` · v${v.version}` : ''} · ${v.owner || 'no owner'}`}<br>depends on {v.out ?? 0} · depended on by {v.in ?? 0}{#if v.worst}<br><span class={v.severity === 'error' ? 'e' : 'w'}>{v.severity === 'error' ? '✕' : '▲'} {v.worst}</span>{/if}{/if}</div>
    <div class="visually-hidden" aria-live="polite" id="live">{focusLive || `${LEVEL_NAMES[lv]} level`}</div>
  </div>
  <RenderRail {items} {by} bind:open={railOpen} />
  {#if isoSvc}{@const v = isoSvc}<IsoStage cls="iso-auto{isoIn ? ' in' : ''}" label="Neighbourhood of {v.name}" crumb={v.name} level={3} onLevel={(l) => { if (l < 3) isoExit(l); }} onUp={() => isoExit(2)} build={() => { const sc = neighbourhood(v); return { ...sc, note: `Details: ${v.name} and what is around it. Zoom out to return to the map. ${sc.note}` }; }} />{/if}
</div>
