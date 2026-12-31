<script lang="ts">
  import Waiting from '../kit/Waiting.svelte';
  import { toneWord, glyphOf, wordOf } from '../data/states.ts';
  import { fact, factSaid } from '../data/facts.registry.ts';
  import { homeScope } from '../data/shell/home.ts';
  // The fleet view (#600 M15t): Home and the full-screen map draw the whole fleet as the 2D map (the server's layout:
  // bounds and group positions from fleet-map, node pages from fleet-map-nodes, drawn by lib/fleetMap render on a
  // canvas with zoom, pan, the level ladder and the minimap). The isometric 3D view is the detail level of ONE service:
  // a focus (a search hit, ?focus=, ?ctx=svc:, a model, a problem, the service page) swaps the drawing for that
  // service's neighbourhood (scenes.ts neighbourhood). Both share the controls (Search, Group by, Show, Only problems,
  // Security) and the problems beside the drawing, filtered to what it shows: the whole fleet, or the focused service
  // and its neighbours. Controls write the address, so reload, back and share keep the view.
  import { failureOf } from '../data/errors.ts';
  import LoadError from '../kit/LoadError.svelte';
  import { onMount, onDestroy, untrack, type Snippet } from 'svelte';
  import IsoStage from '../iso/IsoStage.svelte';
  import QSuggest from './QSuggest.svelte';
  import TodoRail from '../kit/TodoRail.svelte';
  import Legend from '../kit/Legend.svelte';
  import { camKey, keptCam, keepCam } from '../kit/keep.ts';
  import FleetTable from './FleetTable.svelte';
  import { neighbourhood } from '../iso/scenes.ts';
  import { scene, type St } from '../iso/geo.ts';
  import { areaHooks } from '../hooks.ts';
  import { fleetStore, groupOf, groupByOf, type FleetMapStore, type MapScope, problemsOf, itemPk, readAttention } from '../data/shell/home.ts';
  import type { ServiceModel } from '../data/shell/entity.ts';
  import { callersOf, rowText } from '../data/factRows.ts';
  import { focus, focusService, exitFocus, setFocus } from './focus.svelte.ts';
  import { onTheme } from '../../lib/theme.ts';
  import { agree } from '../../lib/format.ts';
  import { sentence } from '../kit/words.ts';
  import { render, groupCountSaid, readPalette, onFontsLoaded, EDGE_DASH, placeNodes, placeEdges, drawMinimap, reservedRect, type PlacedNode, type PlacedEdge, type MiniTransform, type Rect } from '../../lib/fleetMap/render';
  import { Camera, L1, L2, LEVEL_NAMES, NODE_R, clampK, fitK, fitView, gapOf, kForGap, level, toScreen, toWorld, viewFor, zoomAt, kAt, levelView, firstView, type Viewport } from '../../lib/fleetMap/view';
  import { circleAt } from '../../lib/fleetMap/hit';
  import { groupCount, type MapGroup } from '../../lib/fleetMap/lens';
  import { nodeEmphasis } from '../../lib/fleetMap/modes';
  import { LENS_SHOW, SCOPE, showCur, homeHref, lensHref, LENSES, LENS_LEVEL, lensOf, fitLevel } from '../kit/scope.ts';
  import { fmt, plural, q, withQ, pathOf, navTo, complianceTone, detailHref, domainName, capture } from '../kit/kit.ts';
  import { attentionCategoryLabel } from '../../lib/entityLabels';
  import type { GapKind, Mode } from '../../lib/fleetMap/modes';
  import type { ProductAttentionList } from '../../lib/api.ts';
  type Item = NonNullable<ProductAttentionList['items']>[number];

  // items and decisions: Home passes what it read; elsewhere the view reads them (the same cached reads). svc: the
  // service page's service, the view's focus on arrival (that page draws no 2D map). gaps: Home's Gaps mode. head: what
  // the page shows between the controls and the drawing (Home's mode bar and summary). store: the shared fleet store (a
  // test passes its own)
  // queue: false on a page that counts its own to do (a team page, #600 M16 phase 11): the drawing without the list beside it
  type Props = { store?: FleetMapStore; scope?: MapScope; items?: Item[] | null; done?: ({ t: string; at: string }[] & { total?: number }) | null; fs?: boolean; svc?: ServiceModel | null; revision?: Rev | null; gaps?: ReadonlySet<GapKind> | null; head?: Snippet; rail?: Snippet; queue?: boolean; canGaps?: boolean };
  // revision: the contract-revision page's revision of svc (#600 M15r): the focus on svc draws that revision, its state and the
  // targets that run it, so the revision page uses this one view instead of a neighbourhood of its own
  type Rev = { ver: string; state: St; targets: ServiceModel['targets']; note?: string };
  let { store = fleetStore, scope = {}, items = null, done = null, fs = false, svc = null, revision = null, gaps = null, head, rail, queue = true, canGaps = false }: Props = $props();

  const p = $derived(q());
  const group = $derived(groupOf(p));
  const groupBy = $derived(groupByOf(p));
  const lens = $derived((['expected', 'observed'].find((v) => v === (p.get('layer') || p.get('show'))) ?? 'both') as 'both' | 'expected' | 'observed');
  // R13-18 (RC32): problems narrow through the one Problems lens (kit/scope lensOf), which the map draws as its problems mode
  const only = $derived(lensOf(p) === 'problems');
  const sec = $derived(p.get('lens') === 'security');
  // the security lens's figure: the served fact of the address's scope, never the drawn set's size
  const carriersF = $derived(sec ? fact('security.carriers', homeScope()) : null);
  // the services the Security lens draws red (U37): every served security.carriers row of the scope (rows -1), never the
  // overview's first 500; null until known, so an unread set draws no service as clean
  const carrierRows = $derived(sec ? fact('security.carriers', { ...homeScope(), rows: -1 }) : null);
  const carrierSet = $derived(carrierRows?.state === 'known' ? new Set(carrierRows.rows.map(rowText)) : null);
  const inf = $derived(p.get('inf') !== '0');
  // a team or domain picked in the find box (?domain=<name>, ?team=<name>) zooms the map into its group
  const pick = $derived(group === 'env' ? '' : p.get(group) ?? '');
  // a control writes the address of the page the view is on
  // R7-01 (RC32): on Home every control changes the one page state (homeHref drops what the change leaves behind)
  const go = (o: Record<string, string>) => (location.hash = pathOf() === '/' ? homeHref(o) : withQ('#' + pathOf(), o));
  // the drawing's root names the scope it draws, never "Whole fleet" over one team
  const rootLabel = $derived((void p, SCOPE.get() === 'fleet' ? 'Whole fleet' : `All of ${showCur()}`));
  const layerGo = (v: string) => go({ layer: v, gap: '', ...(LENS_SHOW.has(p.get('show') ?? '') ? { show: '' } : {}) });
  // R13-18 (RC32): Gaps only is the Show control's fourth choice, drawn wherever the map is (full screen too): what contracts
  // declare and what runs, with only their differences lit. It leaves the Problems lens, which narrows another way.
  const gapsGo = () => go({ gap: gaps ? '' : '1', layer: '', only: '', ...(lensOf(p) === 'problems' ? { lens: '' } : {}), ...(LENS_SHOW.has(p.get('show') ?? '') ? { show: '' } : {}) });

  // the problems: Home's list, or the same read; a focus narrows them to the service and its neighbours
  let readItems = $state<Item[] | null>(null);
  $effect(() => { if (items) return; let live = true; readAttention().then((a) => { if (live) readItems = a.items ?? []; }, () => { if (live) readItems = []; }); return () => { live = false; }; });
  const its = $derived(items ?? readItems ?? []);
  const S = $derived(focus.S);
  // its callers are the served set (RC10, ServiceModel callers), never one the map joins itself
  const SC = $derived(S ? fact(S.callers.key, { object: S.callers.object }) : null);
  const callersNear = $derived(callersOf(SC));
  // callers Pacto cannot tell leave the neighbourhood unknown: nothing is dimmed as outside it
  const near = $derived(S && callersNear ? new Set([S.name, ...callersNear.map((c) => c.name), ...S.deps.map((d) => d.name)]) : null);
  const probs = $derived.by(() => {
    const all = problemsOf(its);
    if (!S || !near) return all;
    // the service's own problems (its page read them) after what the attention list holds, once per problem
    return [...new Map([...all.filter((x) => near.has(x.v.name)), ...S.problems].reverse().map((x) => [x.pk, x])).values()].reverse();
  });

  // hover on a problem lights its service and its neighbours on the map; selecting it (focus, click) opens its 3D
  let hiName = $state('');
  function onhi(pk: string | null, pan: boolean) {
    const pb = pk ? probs.find((x) => x.pk === pk) : undefined;
    hiName = pb?.v.name ?? '';
    request();
    if (!pan || !pb || S?.name === pb.v.name) return;
    void focusService(pb.v.name, { item: its.find((x) => itemPk(x) === pk) ?? null });
  }

  // this view owns the focus from now on; a focus another page left (a service page's) is not this page's
  const self = {};
  untrack(() => { focus.holder = self; if (!svc) exitFocus(); });
  // the focus: ?focus=<service> on arrival, the service page's own service, Escape or the crumb back to the whole fleet
  // the context bar's service (?ctx=svc:<name>) is a focus too: what is related to it is its neighbourhood
  $effect(() => { focus.store = store; const c = p.get('ctx') ?? '', f = p.get('focus') || (c.startsWith('svc:') ? c.slice(4) : ''); if (f) void untrack(() => focusService(f));
    // R16-11: the focus is the address's: a Home address that names none (a lens, a scope, the sidebar's Home) draws the whole fleet
    else untrack(() => { if (focus.S && !svc && !new URLSearchParams(location.hash.split('?')[1] ?? '').get('focus')) leaveFocus(); }); });
  $effect(() => { const m = svc; if (m) untrack(() => setFocus(m)); });
  // R14-13 (RC60): the focus line reads the counts as they land (never frozen on the first '…'), and a count Pacto has not
  // read is left out of the sentence (kit/words.ts sentence), never "it calls …."
  $effect(() => { void focus.S; untrack(() => { tip = null; }); });
  const focusLive = $derived.by(() => {
    const s = focus.S; if (!s) return '';
    const cf = fact('service.callers', { object: s.name }), uf = fact('service.uses', { object: s.name });
    const calls = sentence`${factSaid(cf, 'services', 'service')} ${agree(cf.state === 'known' ? cf.total : null, 'calls', 'call')} it, it calls ${factSaid(uf, 'dependencies')}`;
    return `Focus on ${s.name}${calls ? `: ${calls}` : ''}. Escape returns to the whole fleet.`;
  });
  // R16-11 (RC52): a node's page is built from its key, never from the name it shows (Open Stripe wrote #/externals/Stripe,
  // which no external system answers: its key is stripe)
  const entityHref = (n: { key: string; external?: boolean }) => detailHref(n.external ? 'ext' : 'svc', n.key);
  // the focus is in the address (?focus=<key>), so a reload, back or a shared link opens the same neighbourhood
  $effect(() => { const s = focus.S; if (!s || svc) return; untrack(() => { if (q().get('focus') !== s.key && pathOf() === '/') history.replaceState(history.state, '', withQ(location.hash, { focus: s.key })); }); });
  function leaveFocus() {
    exitFocus(); hiName = '';
    if (q().has('focus')) history.replaceState(null, '', withQ(location.hash, { focus: null }));
    requestAnimationFrame(() => { resize(); request(); });
  }
  // the service page has no whole fleet of its own: its way up is Home
  const up = () => (svc ? navTo('#/') : leaveFocus());
  // a service on the map opens its 3D neighbourhood; one Pacto cannot focus opens its page
  const openNode = (n: PlacedNode['node']) => { void focusService(nameOf(n)).then((ok) => { if (!ok) navTo(entityHref(n)); }); };
  const build = (o: { far: boolean }) => {
    const s = S!;
    const mine = revision && svc && s.name === svc.name ? revision : null;
    const sc = neighbourhood(s, { far: o.far, by: groupBy === 'team' ? 'team' : groupBy === 'environment' ? 'env' : 'domain', ...(mine ? { ver: mine.ver, state: mine.state, targets: mine.targets } : {}) });
    return mine?.note ? { ...sc, note: mine.note } : sc;
  };
  // R16-11: the trail names the scope shown (All of payments under Showing payments) and an external system's own group,
  // never 'no domain group'
  const crumb3 = $derived(S ? `${S.external ? 'External systems' : domainName(S.domain)} › ${focus.item ? `${attentionCategoryLabel(focus.item.category)}: ${S.name}` : S.name}` : '');

  /* ── The 2D map: the canvas, its HUD, zoom, minimap and hover tip ── */
  let cv = $state<HTMLCanvasElement>();
  let mini = $state<HTMLCanvasElement>();
  let wrap: HTMLDivElement;
  const cam = new Camera();
  let vp: Viewport = { w: 1, h: 1 };
  let fitk = 1;
  let lv = $state(0);
  let crumbs = $state<string[]>([]);
  // the view has left the fit (zoomed or panned): Whole fleet is a way back, even with no group under the centre
  let away = $state(false);
  let miniT: MiniTransform | null = null;
  let raf = 0;
  let placed: PlacedNode[] = [];
  let pedges: PlacedEdge[] = [];
  let drawnOnce = false;
  let tip = $state<{ l: number; t: number; n?: PlacedNode; g?: MapGroup } | null>(null);
  let hoverGroup: string | null = null;
  const toneOfNode = (s?: string | null) => (glyphOf(s) ? s! : complianceTone(s));
  const statusText = (n: PlacedNode['node']) => (n.external ? 'External' : n.inferred ? 'Inferred' : toneWord(toneOfNode(n.status)));
  const nameOf = (n: PlacedNode['node']) => n.name || n.label || n.key;
  const neighbours = (pn: PlacedNode) => ({ out: pedges.filter((e) => e.a === pn).map((e) => e.b), inc: pedges.filter((e) => e.b === pn).map((e) => e.a) });
  // a service is hit from the Services level on (the nearest drawn one), a group bubble only on Groups, where a click zooms into it
  const hitAt = (sx: number, sy: number) => {
    if (level(gapOf(cam.view.k)) < 1) return null;
    const [wx, wy] = toWorld(cam.view, sx, sy); const r = Math.max(NODE_R * 2.2, 7 / cam.view.k);
    let best: PlacedNode | null = null, bd = r * r;
    for (const pn of placed) { const d = (pn.x - wx) ** 2 + (pn.y - wy) ** 2; if (pn.vis && d < bd) { bd = d; best = pn; } }
    return best;
  };
  const groupAt = (sx: number, sy: number) => { if (level(gapOf(cam.view.k)) > 0) return null; const [wx, wy] = toWorld(cam.view, sx, sy); return circleAt(store.answer?.groups ?? [], wx, wy); };
  function flyToGroup(g: MapGroup) { moved = true; cam.go(viewFor(vp, g.x, g.y, clampK(Math.max(Math.min((vp.w - 80) / (2 * g.r), (vp.h - 120) / (2 * g.r)), kForGap(L1 * 1.3)), fitk))); request(); }
  const groupMatch = (g: MapGroup) => { const s = g.match?.services, d = g.match?.dependencies; const a = (k: 'matched' | 'expectedOnly' | 'observedOnly' | 'insufficient') => (s?.[k] ?? 0) + (d?.[k] ?? 0); return { matched: a('matched'), eno: a('expectedOnly'), one: a('observedOnly'), ins: a('insufficient') }; };

  const request = () => { if (!raf && cv) raf = requestAnimationFrame(frame); };
  // the camera this page keeps for this grouping and scope (kit/keep.ts): a move the reader made is kept once it settles,
  // Fit forgets it, and a reload lands where the reader left the map
  const mapKey = () => camKey(`map:${groupBy}`);
  // the view the camera is kept in: a camera kept on another scope or lens is dropped, never restored (kit/keep.ts keptCam)
  const camView = () => `${scopeKey}|${p.get('lens') ?? ''}`;
  let moved = false;
  // R11-19 (RC32): the level of detail is the page's, not the grouping's: kept apart from each grouping's camera (lvKey), so
  // a new grouping opens at the level the reader was on, never at the level that grouping was last left at
  const lvKey = () => camKey('map-level');
  const keptLevel = (): number | null => keptCam(lvKey(), camView())?.k ?? null;
  function frame(now: number) { raf = 0; if (cam.step(now)) request(); draw(); if (moved && !cam.moving) { moved = false; keepCam(mapKey(), cam.view, camView()); keepCam(lvKey(), { k: level(gapOf(cam.view.k)), tx: 0, ty: 0 }, camView()); } }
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
    const P = readPalette();
    const inView = groupsInView();
    lv = level(gapOf(cam.view.k));
    atFloor = cam.view.k <= clampK(0, fitk) * 1.001;
    store.request(lv, inView.map((g) => g.key));
    placed = [];
    const edges: PlacedEdge[] = [];
    for (const g of inView) {
      const pg = store.page(g.key);
      if (!pg) continue;
      const ns = placeNodes(g, pg, lens);
      // Show inferred off leaves the services no contract declares out of the drawing
      if (!inf) for (const n of ns) if (n.node.inferred) n.vis = 0;
      placed.push(...ns);
      edges.push(...placeEdges(pg, ns));
    }
    pedges = edges;
    // the problem hovered in the list beside the map: its service and its direct neighbours stand out
    const subj = hiName ? placed.find((pn) => nameOf(pn.node) === hiName) : undefined;
    const blast = subj ? new Set([subj, ...neighbours(subj).out, ...neighbours(subj).inc].map((pn) => pn.node.key)) : null;
    const t0 = performance.now();
    const mode: Mode | undefined = gaps ? { kind: 'gaps', gaps } : sec ? { kind: 'security', carriers: carrierSet } : only ? { kind: 'problems' } : blast ? { kind: 'blast', nodes: blast } : undefined;
    render(ctx, { groups: a.groups ?? [], ribbons: a.ribbons ?? [], nodes: placed, edges, view: cam.view, w: vp.w, h: vp.h, dpr: devicePixelRatio || 1, palette: P, lens, groupBy, hoverGroup, of: ofTotals, reserved: reserved(), mode });
    // R17-21 (rule 7): the services with a problem the drawing leaves unmarked, for the detector: under no mode, the Problems
    // mode or a blast every one keeps its mark (lib/fleetMap/modes nodeEmphasis)
    if (cv) { const probs = placed.filter((pn) => pn.vis && (pn.node.severity === 'error' || pn.node.severity === 'warning')); cv.dataset.marks = JSON.stringify({ mode: mode?.kind ?? '', unmarked: probs.filter((pn) => !nodeEmphasis(pn.node, mode ?? null)).map((pn) => pn.node.key) }); }
    // the first paint of the fleet, for the scale spec (stress.spec.ts reads the measure)
    if (!drawnOnce) { drawnOnce = true; performance.measure?.('fleetmap:first-draw', { start: t0 }); }
    // the group under the middle of the canvas once services are drawn
    const [mx, my] = toWorld(cam.view, vp.w / 2, vp.h / 2);
    const g = inView.length === 1 ? inView[0] : lv >= 1 ? circleAt(a.groups ?? [], mx, my) : null;
    const c = g ? g.label || g.key : '';
    if (c !== (crumbs[0] ?? '')) crumbs = c ? [c] : [];
    const b = drawnBounds(), fv = b && fitView(b, vp), v = cam.view;
    away = !!fv && (Math.abs(v.k / fv.k - 1) > 0.02 || Math.abs(v.tx - fv.tx) + Math.abs(v.ty - fv.ty) > 4);
    const mctx = mini?.getContext('2d');
    if (mctx && mini && a.bounds) miniT = drawMinimap(mctx, a.groups ?? [], a.bounds, cam.view, vp.w, vp.h, mini.width, mini.height, P);
  }
  // the screen areas the HUD covers (crumbs and ladder, minimap, full screen, zoom): no card or name is drawn under them
  function reserved(): Rect[] {
    if (!cv || !wrap) return [];
    const c = cv.getBoundingClientRect();
    return [...wrap.querySelectorAll<HTMLElement>('.graph > .hud, #mini, .graph > .map-fs, .graph > .zoom')].filter((el) => !el.hidden && el.offsetParent).map((el) => {
      // R11-23 (RC39): the crumbs and level row (.hud) reserve their whole band across the drawing
      return reservedRect(el.getBoundingClientRect(), c, el.classList.contains('hud'));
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
  // the groups that draw something under the lens frame the fit (an empty group would put its centre on nothing)
  function drawnBounds() {
    const a = store.answer; if (!a?.bounds) return null;
    const gs = (a.groups ?? []).filter((g) => groupCount(g, lens) > 0);
    if (!gs.length) return a.bounds;
    return { minX: Math.min(...gs.map((g) => g.x - g.r)), minY: Math.min(...gs.map((g) => g.y - g.r)), maxX: Math.max(...gs.map((g) => g.x + g.r)), maxY: Math.max(...gs.map((g) => g.y + g.r)) };
  }
  // a new grouping or scope opens at the level the reader is on (R11-19), centred on what is drawn
  function regroup() { const b = drawnBounds(); if (!b) return fit(); cam.go(levelView(vp, b, fitLevel(lv, lensOf(p))!, fitk)); request(); }
  // Fit and the Whole fleet crumb (whole) land on the Groups level where the fit of what is drawn would land closer
  function fit(whole = false) { keepCam(mapKey(), null); const b = drawnBounds(); if (b) cam.go(whole && level(gapOf(fitK(b, vp))) > 0 ? viewFor(vp, (b.minX + b.maxX) / 2, (b.minY + b.maxY) / 2, kForGap(L1 * 0.6)) : fitView(b, vp)); request(); }
  // the buttons and keys glide; the wheel jumps (an animated move restarted by every wheel event kept a sliver of each step)
  function zoomBy(f: number, sx = vp.w / 2, sy = vp.h / 2, animate = true) { moved = true; cam.go(zoomAt(cam.view, sx, sy, f, fitk), animate); request(); }
  // the zoom buttons say where they leave the view (a canvas change no one can read otherwise); zoom out stops at its floor
  let zoomSaid = $state(''), atFloor = $state(false);
  function zoomBtn(f: number) { const k = zoomAt(cam.view, vp.w / 2, vp.h / 2, f, fitk).k; zoomBy(f); zoomSaid = `zoom ${Math.round((k / fitk) * 100)}% of the whole fleet`; }
  function ladder(l: number) {
    const [cx, cy] = toWorld(cam.view, vp.w / 2, vp.h / 2);
    moved = true;
    cam.go(viewFor(vp, cx, cy, kAt(l, fitk)));
    request();
  }
  // drag pans, the wheel zooms about the pointer, a click on a service opens its 3D neighbourhood
  let drag: { x: number; y: number; tx: number; ty: number; moved: boolean } | null = null;
  function down(e: PointerEvent) { drag = { x: e.clientX, y: e.clientY, tx: cam.view.tx, ty: cam.view.ty, moved: false }; capture(cv, e.pointerId); }
  function move(e: PointerEvent) {
    if (!cv) return;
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
    moved = true;
    request();
  }
  function upPtr(e: PointerEvent) {
    const d = drag;
    drag = null;
    if (!d || d.moved || !cv) return;
    const r = cv.getBoundingClientRect();
    const x = e.clientX - r.left, y = e.clientY - r.top;
    const n = hitAt(x, y);
    if (n) { tip = null; openNode(n.node); return; }
    const g = groupAt(x, y);
    if (g) { tip = null; hoverGroup = null; flyToGroup(g); }
  }
  // the wheel step (a pinch, a wheel with ctrlKey, steps harder); line and page deltas read as pixels
  // cold test 8 B1: the wheel is the page's until the person clicks or tabs into the map (Ctrl or Cmd always zooms)
  function wheel(e: WheelEvent) {
    if (!cv || (!e.ctrlKey && !e.metaKey && document.activeElement !== cv)) return;
    e.preventDefault();
    const r = cv.getBoundingClientRect();
    const dy = e.deltaY * (e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? vp.h : 1);
    zoomBy(Math.exp(-dy * (e.ctrlKey ? 0.01 : 0.0018)), e.clientX - r.left, e.clientY - r.top, false);
  }
  function key(e: KeyboardEvent) {
    const P = 60, k = e.key;
    if (k === '+' || k === '=') zoomBy(1.5);
    else if (k === '-') zoomBy(1 / 1.5);
    else if (k === '0') fit();
    else if (k.startsWith('Arrow')) { moved = true; const v = cam.view; cam.set({ k: v.k, tx: v.tx + (k === 'ArrowLeft' ? P : k === 'ArrowRight' ? -P : 0), ty: v.ty + (k === 'ArrowUp' ? P : k === 'ArrowDown' ? -P : 0) }); request(); }
    else return;
    e.preventDefault();
  }
  function miniDown(e: PointerEvent) { const t = miniT; if (!t) return; moved = true; cam.go(viewFor(vp, (e.offsetX - t.ox) / t.s, (e.offsetY - t.oy) / t.s, cam.view.k)); request(); }

  // the answer for the grouping and the scope of the address; a new grouping or scope fits the fleet once, a new snapshot keeps the view
  let fitted = '';
  const scopeKey = $derived(`${scope.scope ?? ''}:${scope.teams ?? ''}`);
  let rev = $state(0);
  $effect(() => {
    const k = `${groupBy}|${scopeKey}`, st = store;
    void st.load(groupBy, '', untrack(() => scope)).then(() => {
      rev++;
      resize();
      // the first fit jumps: a glide from the default view crossed the Services level and read node pages the fitted Groups level never draws
      if (fitted !== k) { if (!fitted && st.answer?.bounds) { cam.set(firstView(keptCam(mapKey(), camView()), fitLevel(keptLevel(), lensOf(p)), drawnBounds() ?? st.answer.bounds, st.answer.bounds, vp, fitk)); request(); } else regroup(); fitted = k; } else request();
      flyToPick();
    });
  });
  // R8-17 (RC32): a lens that marks services opens the drawing at the level that draws them (kit/scope.ts LENS_LEVEL), once
  // per lens change and once the answer is laid out, so the banner's red carriers are on screen, never hidden at Groups
  let lensSeen = '';
  $effect(() => { const l = lensOf(p), want = LENS_LEVEL[l] ?? 0; void rev; if (!store.answer || l === lensSeen) return; lensSeen = l; if (want && untrack(() => lv) < want) untrack(() => ladder(want)); });
  const answer = $derived((void rev, store.answer));
  // R17-01 (rule 7): under a team's Showing a domain disc draws only that team's services; its count says how many of the
  // domain's served services it shows ("29 of 32 services shown"), never 29 beside the domain page's 32
  const ofTotals = $derived.by(() => {
    if (groupBy !== 'domain' || (void p, SCOPE.get()) === 'fleet') return undefined;
    const out: Record<string, number> = {};
    for (const g of answer?.groups ?? []) { if (g.kind !== 'domain') continue; const f = fact('services', { domain: g.key }); if (f.state === 'known') out[g.key] = f.total; }
    return out;
  });
  $effect(() => { void ofTotals; request(); });
  // the groups the canvas draws, in its own words, for the behavioural detector (rule 7 reads canvas figures here)
  const drawnGroups = $derived(JSON.stringify((answer?.groups ?? []).filter((g) => groupCount(g, lens) > 0).map((g) => ({ key: g.key, kind: g.kind, n: groupCount(g, lens), of: ofTotals?.[g.key] ?? null, said: groupCountSaid(g, groupCount(g, lens), ofTotals?.[g.key]) }))));
  let flown = '';
  function flyToPick() {
    const name = untrack(() => pick), k = `${groupBy}|${name}`;
    if (!name || flown === k) return;
    const g = (store.answer?.groups ?? []).find((x) => x.label === name || x.key === name || x.key.endsWith(':' + name));
    if (g) { flown = k; flyToGroup(g); }
  }
  $effect(() => { void pick; if (store.answer) untrack(flyToPick); });
  $effect(() => { void lens; void only; void gaps; void sec; void carrierSet; void inf; request(); });
  // full screen on or off fits the fleet again; the first run keeps a camera the reader left on this page
  let fsRun = 0;
  $effect(() => { void fs; const first = !fsRun++; requestAnimationFrame(() => { resize(); if (!(first && keptCam(mapKey(), camView()))) fit(); }); });

  // the bench (window.__perf.bench): frames zooming from the fitted fleet into its largest group and back, timed per
  // level; with a service in focus, the time to lay out its 3D neighbourhood
  function bench(frames = 240) {
    const st = (x: number[]) => { if (!x.length) return null; const s2 = x.slice().sort((a, b) => a - b); return { n: s2.length, p50: +s2[Math.floor(s2.length / 2)].toFixed(2), p95: +s2[Math.min(s2.length - 1, Math.floor(s2.length * 0.95))].toFixed(2), max: +s2[s2.length - 1].toFixed(2) }; };
    if (untrack(() => focus.S)) { const t: number[] = []; for (let i = 0; i < frames; i++) { const t0 = performance.now(); scene(untrack(() => build({ far: false }))); t.push(performance.now() - t0); } return { all: st(t) }; }
    const a = store.answer;
    if (!a?.bounds || !a.groups?.length || !cv) return null;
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
    return { all: st(times), byLevel: byLevel.map(st) };
  }
  let ro: ResizeObserver | undefined;
  // where a drawn service sits on the page (zooming to the Services level first), for a journey that clicks it
  async function nodeAt(name: string) {
    if (!cv || untrack(() => focus.S)) return null;
    if (level(gapOf(cam.view.k)) < 1) { ladder(1); await new Promise((r) => setTimeout(r, 600)); draw(); }
    const pn = placed.find((x) => nameOf(x.node) === name && x.vis);
    if (!pn) return null;
    const r = cv.getBoundingClientRect(), [sx, sy] = toScreen(cam.view, pn.x, pn.y);
    return { x: r.left + sx, y: r.top + sy };
  }
  // a theme switch repaints with the new tokens (theme.ts: draw reads them at paint time)
  $effect(() => onTheme(request));
  onMount(() => {
    areaHooks.bench = bench;
    areaHooks.nodeAt = nodeAt as never;
    store.onChange = () => { rev++; request(); };
    ro = new ResizeObserver(() => { resize(); request(); });
    ro.observe(wrap);
    const P = readPalette();
    return onFontsLoaded([P.sans, P.display], request);
  });

  // f toggles full screen unless the reader is typing; full screen keeps the query and the focus
  // a service page's Full screen opens Home's, focused on the service, without the page's own query
  const fsHash = () => { const qs = new URLSearchParams(svc ? '' : location.hash.split('?')[1] ?? ''); if (S && !fs) qs.set('focus', S.name); if (fs) qs.delete('full'); else qs.set('full', '1'); const s = qs.toString(); return '#/' + (s ? '?' + s : ''); };
  const toggleFs = () => (location.hash = fsHash());
  const keys = (e: KeyboardEvent) => {
    if (document.querySelector('.drill, [role=dialog][aria-modal=true]')) return;
    if (e.key === 'Escape' && focus.S && !svc) { e.preventDefault(); leaveFocus(); return; }
    if (e.key === 'Escape' && fs && !e.defaultPrevented && !document.querySelector('#search .spal')) { e.preventDefault(); toggleFs(); return; }
    const el = e.target as HTMLElement;
    if (e.key !== 'f' || e.metaKey || e.ctrlKey || e.altKey || el.closest?.('input, textarea, select, [contenteditable]')) return;
    e.preventDefault(); toggleFs();
  };
  // entering full screen brings the drawing to the top of the window
  $effect(() => { if (fs) requestAnimationFrame(() => wrap?.scrollIntoView?.({ block: 'start' })); });
  onDestroy(() => { if (focus.holder === self) { exitFocus(); focus.store = null; focus.holder = null; } if (areaHooks.bench === bench) delete areaHooks.bench; if (areaHooks.nodeAt === (nodeAt as never)) delete areaHooks.nodeAt; ro?.disconnect(); cancelAnimationFrame(raf); store.onChange = () => {}; });
  const GROUPS = [['domain', 'Domain'], ['team', 'Team'], ['env', 'Environment']] as const;
  // Table view (#600 M16 phase 5): the drawing as a searchable, paged table, behind its toggle (?table=1); a focused
  // service lists its neighbourhood
  const tableV = $derived(p.get('table') === '1');
  const nearRows = $derived(S && callersNear ? [{ name: S.name, state: '' }, ...callersNear.map(({ name, state }) => ({ name, state })), ...S.deps.map((d) => ({ name: d.name, state: '' }))].filter((x, i, A) => A.findIndex((y) => y.name === x.name) === i).map((x) => ({ name: x.name, kind: 'Service', team: '', domain: '', status: x.state || 'Unknown', version: '', href: detailHref('svc', x.name) })) : null);
  // the legend draws each line in the dash the map draws it with (render.ts EDGE_DASH), so it cannot drift from the map
  const LEG_MARKS = [['err', 'A problem: a double ring'], ['warn', 'A warning: a single ring'], ['unknown', "Can't tell"], ['inferred', 'Inferred: a dashed ring, muted'], ['external', 'External system']] as const;
  const LEG: [keyof typeof EDGE_DASH, string][] = [['matched', 'Declared and found running'], ['expectedOnly', 'Declared, not found running'], ['observedOnly', 'Found running, not declared'], ['insufficient', "Can't tell: not enough evidence"], ['crossEnvironment', 'Calls across environments']];
  const LEGEND: { k: string; l: string; g?: (typeof LEG_MARKS)[number][0] }[] = [...LEG_MARKS.map(([g, l]) => ({ k: g, l, g })), ...LEG.map(([k, l]) => ({ k, l }))];
</script>

<svelte:window onkeydown={keys} />
{#snippet controls()}<div class="bar" role="toolbar" aria-label="Fleet controls">
  <QSuggest />
  <span class="grp"><span class="k" id="grp-k">Group by</span>
    <span class="seg" role="group" aria-labelledby="grp-k" id="seg-group">{#each GROUPS as [v, l] (v)}<button type="button" data-v={v} aria-pressed={group === v} title={v === 'env' ? 'Each environment with its clusters inside and the services where they run' : undefined} onclick={() => go({ group: v, page: '' })}>{l}</button>{/each}</span></span>
  <span class="grp"><span class="k" id="lens-k">Show</span>
    <span class="seg" role="group" aria-labelledby="lens-k" id="seg-lens">
      <button type="button" data-v="both" aria-pressed={lens === 'both' && !gaps} title="What contracts declare and what runs, with the differences marked" onclick={() => go({ layer: '', gap: '', ...(LENS_SHOW.has(p.get('show') ?? '') ? { show: '' } : {}) })}>Both</button><button type="button" data-v="expected" aria-pressed={lens === 'expected'} title="Only what contracts declare" onclick={() => layerGo('expected')}>Expected</button><button type="button" data-v="observed" aria-pressed={lens === 'observed'} title="Only what Pacto sees running and calling: observed and inferred" onclick={() => layerGo('observed')}>Observed</button>{#if canGaps}<button type="button" data-v="gaps" id="kpi-gaps" aria-pressed={!!gaps} title="What contracts declare and what runs, with only the differences lit and everything that matches dimmed" onclick={gapsGo}>Gaps only</button>{/if}
    </span></span>
  <span class="grp"><span class="k" id="lensp-k">Lens</span><span class="seg" role="group" aria-labelledby="lensp-k" id="seg-lenses">{#each Object.entries(LENSES) as [k, [name, what]] (k)}<button type="button" class="btn" id={k === 'security' ? 'sec-lens' : undefined} data-lens-pick={k} aria-pressed={lensOf(p) === k} title={k === 'security' ? 'Draw the services that carry an open advisory in red, and list the open advisories and the exceptions in force' : `Narrow the page to ${what}`} onclick={() => (location.hash = pathOf() === '/' ? lensHref(lensOf(p) === k ? '' : k, { only: '', gap: '' }) : withQ('#' + pathOf(), { lens: lensOf(p) === k ? '' : k, only: '' }))}>{name}</button>{/each}</span></span>
  <label class="chk"><input type="checkbox" id="show-inf" checked={inf} onchange={(e) => go({ inf: e.currentTarget.checked ? '' : '0' })}> <span id="inf-label">Show inferred ({fmt(answer?.totals?.inferred ?? 0)})</span></label>
  <details class="map-leg" id="map-leg"><summary>Legend</summary><Legend cls="rows" aria="What the drawing's marks mean" items={LEGEND} key={(x) => x.k}>{#snippet sample(x)}{#if x.g}<span class="g g-{x.g}">{glyphOf(x.g)}</span>{:else}<svg width="28" height="8"><line x1="1" y1="4" x2="27" y2="4" stroke="currentColor" stroke-width="2" stroke-dasharray={EDGE_DASH[x.k as keyof typeof EDGE_DASH].join(' ') || undefined} /></svg>{/if}{/snippet}{#snippet label(x)}{x.l}{/snippet}</Legend></details>
  <button type="button" class="btn" id="table-view" aria-pressed={tableV} onclick={() => go({ table: tableV ? '' : '1', tp: '', tq: '' })}>Table view</button>
</div>{/snippet}
<!-- the to do list sits left and the drawing right; the drawing's controls sit over the drawing, never above the list -->
<!-- a service page lists its own to do beside its header, so its drawing carries no fleet list (#600 M16 phase 7) -->
<div class="mapwrap fleet-view" class:has-q={!svc && queue} id="mapwrap" data-group={groupBy} data-focus={S?.name ?? ''} bind:this={wrap}>
  <!-- rail: what the page puts at the top of the rail, over the to do list (Home's key figures, feedback 6) -->
  {#if !svc && queue}<div class="fv-rail">{@render rail?.()}<TodoRail {probs} {done} {onhi} near={S ? new Set([S.name]) : null} picked={S ? { name: S.name, href: entityHref(S), clear: leaveFocus } : null} /></div>{/if}
  <div class="fv-main">{@render controls()}
  {@render head?.()}
  {#if tableV}<FleetTable {scope} team={group === 'team' ? pick : ''} domain={group === 'domain' ? pick : ''} near={nearRows} q={p} />{/if}
  <div class="graph" data-tour="fleet-map" hidden={tableV}>
    {#if !svc}
      <!-- svelte-ignore a11y_no_interactive_element_to_noninteractive_role -->
      <canvas id="cv" data-groups={drawnGroups} tabindex={S ? -1 : 0} role="img" aria-roledescription="dependency map" aria-hidden={S ? 'true' : undefined} data-sec={sec ? (carrierSet && carriersF?.state === 'known' ? carriersF.total : 'unknown') : undefined} data-fact="security.carriers" aria-label="Fleet map grouped by {groupBy}.{sec ? (carrierSet ? ` Security lens: the ${carriersF ? factSaid(carriersF) : "…"} that carry an open advisory are drawn red.` : ' Security lens: no vulnerability evidence is read, so every service is Unknown.') : ''} The list beside the map holds the problems it draws. Select a service to see what is around it in 3D. Plus and minus zoom, arrow keys pan, 0 fits the fleet." bind:this={cv} onpointerdown={down} onpointermove={move} onpointerup={upPtr} onpointerleave={() => { tip = null; if (hoverGroup) { hoverGroup = null; request(); } }} onwheel={wheel} onkeydown={key}></canvas>
      {#if !S}
        <div class="hud">
          <nav class="crumbs" id="crumbs" aria-label="Where you are">{#if crumbs.length || away || pick}<button type="button" onclick={() => { if (pick) go({ [group]: '' }); fit(true); }}>{rootLabel}</button>{#each crumbs as c (c)}<span class="sep" aria-hidden="true">›</span><bdi aria-current="location">{c}</bdi>{/each}{:else}<bdi>{rootLabel}</bdi>{/if}</nav>
          <div class="ladder" role="group" aria-label="Level of detail" id="ladder">{#each LEVEL_NAMES as n, i (n)}<button type="button" data-l={i} aria-current={lv === i ? 'step' : undefined} onclick={() => ladder(i)}>{n}</button>{/each}</div>
        </div>
        <canvas id="mini" width="168" height="120" hidden={lv === 0} aria-hidden="true" bind:this={mini} onpointerdown={miniDown}></canvas>
        <button type="button" class="btn sm map-fs" id="map-fs" aria-keyshortcuts="f" onclick={toggleFs}>{fs ? '← Exit full screen' : 'Full screen'}</button>
        <div class="zoom">
          <button type="button" id="zin" aria-label="Zoom in" onclick={() => zoomBtn(1.5)}>+</button>
          <button type="button" id="zout" aria-label="Zoom out" disabled={atFloor} onclick={() => zoomBtn(1 / 1.5)}>&minus;</button>
          <button type="button" id="zfit" aria-label="Fit the whole fleet" style="--fs:var(--text-xs)" onclick={() => { fit(true); zoomSaid = 'the whole fleet in view'; }}>fit</button>
        </div>
        <div id="tip" hidden={!tip} style={tip ? `left:${tip.l}px;top:${tip.t}px` : undefined}>{#if tip?.g}{@const g = tip.g}{@const m = groupMatch(g)}<b>{g.label || g.key}</b>{plural(groupCount(g, lens), wordOf('mapGroup.unit', g.kind))}{#if g.attention.errors}{' · '}<span class="e">✕ {fmt(g.attention.errors)} with errors</span>{/if}{#if g.attention.warnings}{' · '}<span class="w">▲ {fmt(g.attention.warnings)} with warnings</span>{/if}<br>Declared ↔ observed: {g.match?.percent == null ? 'no evidence' : `${g.match.percent}% match`}<br>{fmt(m.matched)} matched · {fmt(m.eno)} expected, not observed · {fmt(m.one)} observed, not expected · {fmt(m.ins)} insufficient evidence<br>Click to zoom in{:else if tip?.n}{@const v = tip.n.node}<b>{nameOf(v)}</b>{v.external ? 'External system, no Pacto contract' : v.inferred ? 'Inferred: no contract declares it.' : `${statusText(v)}${v.version ? ` · v${v.version}` : ''} · ${v.owner || 'no owner'}`}<br>depends on {v.out ?? 0} · depended on by {v.in ?? 0}{#if v.worst}<br><span class={v.severity === 'error' ? 'e' : 'w'}>{v.severity === 'error' ? '✕' : '▲'} {v.worst}</span>{/if}<br>Select to see what is around it in 3D{/if}</div>
      {/if}
    {/if}
    {#if S}<IsoStage cls="iso-fleet by-state" label="Neighbourhood of {S.name}" up={svc ? 'Home' : rootLabel} crumb={crumb3} onUp={up} {build}>{#snippet tools()}<button type="button" class="btn sm" id="map-fs" aria-keyshortcuts="f" onclick={toggleFs}>{fs ? '← Exit full screen' : 'Full screen'}</button>{/snippet}</IsoStage>
    {:else if !answer && store.error}<!-- R4-26 (RC24): a failed read is the one LoadError, its cause and Try again -->
    <div class="empty" role="alert"><b>Pacto could not read the fleet.</b> <LoadError f={failureOf(store.error)} /></div>{:else if !answer}<Waiting say="Reading the fleet…" />{/if}
    <div class="visually-hidden" aria-live="polite" id="live">{focusLive || (S || svc ? '' : `${LEVEL_NAMES[lv]} level${zoomSaid ? ', ' + zoomSaid : ''}`)}</div>
  </div>
  </div>
</div>
