<script lang="ts">
  // #/build/canvas, the canvas (#452 Lane M): one environment's room on Path to production, where building blocks are
  // placed and connected. The palette is the catalog (every offering, golden paths as starts, the platform's environments
  // and ladders); a service's edges are its routes through a gateway, the services it calls and the offerings it claims;
  // an attachable offering lands on whatever the kernel says accepts it (GET /api/block/attachments), and while one is
  // dragged every compatible target lights and the rest dim. Every gesture is a draft of the same block changes the other
  // Build editors plan: Review and publish plans them and publishes them as one change set (ChangeFlow), Preview runs the
  // reviewed services in a temporary environment first, and the room reads again on every live change.
  import { untrack } from 'svelte';
  import { actor, canChange, PLATFORM } from '../../../lib/session.svelte.ts';
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import SchemaForm from '../../kit/SchemaForm.svelte';
  import Cli from '../../kit/Cli.svelte';
  import ConnectionEnv from './ConnectionEnv.svelte';
  import CodeBtn from '../../kit/CodeBtn.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { refusalOf, type Refusal } from '../../data/errors.ts';
  import { live } from '../../data/live.svelte.ts';
  import { api, type BlockChangeBody, type BlockPreview } from '../../../lib/api.ts';
  type PreviewState = Awaited<ReturnType<typeof api.blockPreviewState>>;
  import { plural, withQ } from '../../kit/kit.ts';
  import { inputSchemaOf, withEntries, type Catalog, type Off } from '../../data/api/offerings.ts';
  import { boxesOf } from '../../data/api/databox.ts';
  import { edLoad, edSave, edGraph, edAvail, availIn, mapChanges, mapYaml, edDiff, type EdDraft, type PlatformMap } from '../../data/api/arrives.ts';
  import { LANES, LANE_WORDS, laneOf, uniqName, validName, addNode, removeNode, removeEdge, node, ownerOf, attachable, attachTargets, targetsOf, hintOf, connect, changesOf, sentencesOf, loadCanvas, saveCanvas, paletteOf, markPublished, gpRef, codeOf, loadPos, savePos, routeEdge, pathOf, midOf, isNew as isNewN, type Pt, type Rect, type Canvas, type CNode, type CEdge, type AttachPair, type Port, type PaletteItem, type Start } from './canvas.ts';
  import type { Route } from '../../router.ts';

  let { route, map = null, cat = null, pairs = null, refs = {}, owners = {} }: { route: Route; map?: PlatformMap; cat?: Catalog | null; pairs?: AttachPair[] | null; refs?: Record<string, string>; owners?: Record<string, string> } = $props();
  // each offering with its consume entries (read from its detail once it is on the canvas), so a claim writes the
  // configuration its snippet names
  let rich = $state<Record<string, Off>>({});
  const offs = $derived(((cat?.offerings ?? []) as Off[]).map((o) => rich[o.n] ?? o));
  const enrich = (name?: string) => { const o = (cat?.offerings ?? []).find((x) => x.n === name); if (o && !rich[o.n]) void withEntries(o).then((x) => { if (x) rich[o.n] = x; }); };
  $effect(() => { for (const n of c.nodes) if (n.offering) untrack(() => enrich(n.offering)); });
  const P = $derived(pairs ?? []);
  const envs = $derived(map?.rungs ?? []);
  const env = $derived(route.query.get('env') || envs[0]?.name || '');
  // the shared platform map draft (Path to production's): an attachable the canvas puts on the environment makes it
  // available there in that draft, so one Review and publish plans the map with the canvas
  let md = $state<EdDraft | null>(null);
  $effect.pre(() => { if (map && !md) md = edLoad(map); });

  let c = $state<Canvas>({ env: '', nodes: [], edges: [] });
  $effect.pre(() => { const e = env; untrack(() => { if (c.env !== e) c = seed(loadCanvas(e), e); }); });
  // the room starts with the services that run in it (its Stages): drawn live, connected like any other
  function seed(x: Canvas, e: string): Canvas {
    const r = envs.find((y) => y.name === e);
    for (const s of r?.svcs ?? []) if (!x.nodes.some((n) => n.name === s)) x.nodes.push({ id: `stage:${s}`, kind: 'service', name: s, start: { k: 'existing' }, pub: true });
    return x;
  }
  // the platform map pages its environments' services, so the room reads every Stage of its environment itself
  // ponytail: 200 Stages a room (the read's most); page through when an environment holds more
  $effect(() => { const e = env; untrack(() => void Promise.resolve().then(() => api.deliveryEnvironments({ environment: e, limit: 200 })).then((d) => {
    if (c.env !== e) return;
    const names = [...new Set((d?.environments ?? []).filter((m) => m.environment === e).map((m) => m.service).filter((n): n is string => !!n))];
    let added = 0;
    for (const s of names) if (!c.nodes.some((n) => n.name === s && n.kind === 'service')) { c.nodes.push({ id: `stage:${s}`, kind: 'service', name: s, start: { k: 'existing' }, pub: true }); added++; }
    if (added) for (const n of c.nodes.filter((x) => x.kind === 'service' && x.pub).slice(0, 80)) void seedClaims(n, e);
  }, () => undefined)); });
  // and each running service's data stores and other claims, read from its current revision: drawn live under it
  // ponytail: the first 80 services of a room; a bigger room shows its services and reads their claims on focus
  $effect(() => { const e = env; untrack(() => { for (const n of c.nodes.filter((x) => x.kind === 'service' && x.pub).slice(0, 80)) void seedClaims(n, e); }); });
  async function seedClaims(svc: CNode, e: string) {
    const cfgs = await boxesOf(svc.name);
    if (!cfgs || c.env !== e) return;
    for (const cfg of cfgs) {
      const nid = `box:${svc.name}:${cfg.name}`;
      if (c.nodes.some((x) => x.id === nid) || !(cat?.offerings ?? []).some((o) => o.n === cfg.offering)) continue;
      c.nodes.push({ id: nid, kind: 'offering', name: cfg.name, offering: cfg.offering, pub: true });
      c.edges.push({ id: `claim:${svc.name}:${cfg.name}`, kind: 'claim', from: svc.id, to: nid, pub: true });
    }
    // what its configurations attach to each other (a backup policy on its database), drawn live too
    for (const cfg of cfgs) for (const u of cfg.uses) {
      const eid = `attach:${svc.name}:${u}:${cfg.name}`, a = `box:${svc.name}:${u}`, t = `box:${svc.name}:${cfg.name}`;
      if (!c.edges.some((x) => x.id === eid) && c.nodes.some((x) => x.id === a) && c.nodes.some((x) => x.id === t)) c.edges.push({ id: eid, kind: 'attach', from: a, to: t, pub: true });
    }
  }
  let undo: string[] = [];
  const edit = (f: () => void) => { undo.push(JSON.stringify($state.snapshot(c))); if (undo.length > 100) undo.shift(); f(); saveCanvas($state.snapshot(c) as Canvas); flow.reset(); queuePlan(); };
  function back() { const s = undo.pop(); if (!s) return; c = JSON.parse(s); saveCanvas(c); flow.reset(); queuePlan(); say('Undone.'); }

  // ── the changes: the platform map and every block that plans now; a new service's edges wait until its first revision
  // is published, and the next Review and publish plans them ──
  const G = $derived(map && md ? edGraph(map, md) : null);
  const mapDirty = $derived(!!(map && md && edDiff(map, md).length));
  function changes(): BlockChangeBody[] {
    const { now } = changesOf(c, offs, refs);
    const m = mapDirty && map && G && md ? (mapChanges(map, G, md, () => [], mapYaml(G, md), 'canvas') as BlockChangeBody[]) : [];
    return [...m, ...now];
  }
  // one Review and publish: what plans now, then, right after it publishes and in the same change set, the edges of the
  // services it created (their claims, routes and attachments), planned against the revisions it published
  const flow = createBlockFlow(changes, { named: true, set: true, then: (done) => changesOf(c, offs, { ...refs, ...Object.fromEntries((done.steps ?? []).filter((x) => x.status === 'published' && x.name && x.ref).map((x) => [x.name!, x.ref!])) }).later });
  const sentences = $derived([...(mapDirty && map && md ? edDiff(map, md) : []), ...sentencesOf(c)].map((text) => ({ text })));
  const left = $derived(changesOf(c, offs, refs).now.length);
  // the Code view: the draft's changes as YAML with the CLI and MCP calls, kept current while it is open
  const code = $state(codeOf('', []));
  $effect(() => { let cs: BlockChangeBody[] = []; try { const x = changesOf(c, offs, refs); cs = [...x.now, ...x.later]; } catch { /* a draft that does not plan shows none */ } Object.assign(code, codeOf(env, cs)); });
  // after a publish: what it published is drawn live; the services it created get their edges in the next round
  let doneSet = '';
  $effect(() => {
    const s = flow.steps?.changeSet ?? '';
    if (!flow.published.length || !s || s === doneSet) return;
    doneSet = s;
    // the services the publish created: those it planned from a start
    const made = flow.plans.filter((p) => p.c.kind === 'service' && p.c.start).map((p) => p.c.name);
    // the edges of the created services published too, unless what ran right after was refused
    untrack(() => { markPublished(c, flow.refused ? c.nodes.filter((n) => made.includes(n.name)).map((n) => n.id) : []); if (mapDirty) { edSave(null); md = map ? edLoad(map) : null; } saveCanvas($state.snapshot(c) as Canvas); say(`Published as change set ${s}.`); });
  });
  // what the publish left for the next round (a new service's edges, a call to a service that had no revision yet)
  function nextRound() { flow.reset(); void flow.preview(); }

  // ── live refusals: the same plans, read again 400 ms after each change, mark the blocks they refuse ──
  const probe = createBlockFlow(changes, { named: true });
  let timer: ReturnType<typeof setTimeout> | undefined;
  const queuePlan = () => { clearTimeout(timer); timer = setTimeout(() => { if (sentences.length) void probe.preview(); else probe.reset(); }, 400); };
  const refusedOf = (n: CNode): Refusal[] => probe.plans.filter((p) => p.c.name === n.name || (p.c.name === (n.kind === 'offering' ? node(c, ownerOf(c, n.id) ?? '')?.name : ''))).flatMap((p) => [...(p.refused ? [p.refused] : []), ...(p.plan?.refusals ?? [])]).filter((r) => n.kind === 'service' || r.message.includes(n.name));

  // ── focus and filter: one block and its neighbours, or the blocks whose name, team or kind matches; the rest fold
  // into "+N more" ──
  let q = $state('');
  let focus = $state('');
  const teamOf = (n: CNode) => n.owner || owners[n.name] || '';
  const kindOf = (n: CNode) => (n.kind === 'service' ? (n.gateway ? 'gateway service' : 'service') : n.offering ?? '');
  const shown = $derived.by(() => {
    let ids = c.nodes.map((n) => n.id);
    if (focus && node(c, focus)) { const near = new Set([focus, ...c.edges.filter((e) => e.from === focus || e.to === focus).flatMap((e) => [e.from, e.to])]); ids = ids.filter((i) => near.has(i)); }
    const t = q.trim().toLowerCase();
    if (t) ids = ids.filter((i) => { const n = node(c, i)!; return [n.name, teamOf(n), kindOf(n)].some((x) => x.toLowerCase().includes(t)); });
    return new Set(ids);
  });
  const folded = $derived(c.nodes.length - shown.size);
  // a name picked from the search focuses its block
  function search(v: string) { q = v; const n = c.nodes.find((x) => x.name === v.trim()); if (n) { focus = n.id; sel = n.id; q = ''; say(`Focused on ${n.name} and its neighbours.`); } }
  const showAll = () => { focus = ''; q = ''; };
  // ?focus=<name> (a data box's Add a backup, a search elsewhere) opens on that block
  $effect(() => { const f = route.query.get('focus'); if (!f) return; untrack(() => { const n = c.nodes.find((x) => x.name === f); if (n && focus !== n.id) { focus = n.id; sel = n.id; } }); });

  // ── panels: the palette and the details collapse; the canvas takes the page's height below its header ──
  let palOpen = $state(true), sideOpen = $state(true);
  // the palette's search and its one open category
  let pq = $state(''), openG = $state(''), showMuted = $state(false);
  const mutedN = $derived(paletteOf(offs, cat?.golden ?? []).filter((p) => p.muted).length);
  let appEl: HTMLElement | undefined = $state();
  let top = $state(240);
  $effect(() => { if (!appEl) return; const m = () => { top = Math.max(0, appEl!.getBoundingClientRect().top + window.scrollY); }; m(); window.addEventListener('resize', m); return () => window.removeEventListener('resize', m); });

  // ── pan and zoom: the room is a world the stage shows through; the wheel (or + and -) zooms around the pointer, a drag
  // on the background pans, Fit shows every block ──
  let tx = $state(0), ty = $state(0), k = $state(1), roomH = $state(400);
  const clampK = (v: number) => Math.min(2.5, Math.max(0.2, v));
  function zoomAt(f: number, cx: number, cy: number) { moved = true; const nk = clampK(k * f); tx = cx - ((cx - tx) * nk) / k; ty = cy - ((cy - ty) * nk) / k; k = nk; }
  const zoomBy = (f: number) => zoomAt(f, roomW / 2, roomH / 2);
  function fit() { const pad = 16, bw = laid.box.x1 - laid.box.x0, bh = laid.box.y1 - laid.box.y0, nk = clampK(Math.min((roomW - pad * 2) / bw, (roomH - pad * 2) / Math.max(1, bh), 1.25)); k = nk; tx = (roomW - bw * nk) / 2 - laid.box.x0 * nk; ty = pad - laid.box.y0 * nk; }
  function wheel(e: WheelEvent) { e.preventDefault(); const r = (e.currentTarget as HTMLElement).getBoundingClientRect(); zoomAt(Math.exp(-e.deltaY / 400), e.clientX - r.left, e.clientY - r.top); }
  let pan: { x: number; y: number; tx: number; ty: number } | null = null;
  function panStart(e: PointerEvent) { if ((e.target as Element).closest('[data-cb-node], [data-cb-eid], .cb-toasts, a, button')) return; pan = { x: e.clientX, y: e.clientY, tx, ty }; }
  function panMove(e: PointerEvent) { if (!pan || from) return; moved = true; tx = pan.tx + e.clientX - pan.x; ty = pan.ty + e.clientY - pan.y; }
  const panEnd = () => { pan = null; };
  // the room fits whenever its size or its blocks change, until the person pans or zooms it themselves
  let moved = false;
  $effect(() => { void env; moved = false; });
  $effect(() => { if (roomW > 0 && roomH > 0 && laid.h && ROOM_W) untrack(() => { if (!moved) fit(); }); });

  // ── layout: three lanes, nodes in placing order, wrapped to the room's width ──
  // the room draws at its own width in CSS pixels, so a block's text reads at the size of the page's
  const W = 176, H = 58, GX = 28, GY = 22, PADX = 24, LANE_H = 150;
  let roomW = $state(1040);
  // the world's width: as many blocks a row as make its shape close to the stage's, so Fit fills the stage
  const perRow = $derived.by(() => {
    const n = Math.max(1, ...LANES.map((l) => c.nodes.filter((x) => shown.has(x.id) && laneOf(x, offs) === l).length));
    const aspect = Math.max(0.5, roomW / Math.max(1, roomH));
    return Math.max(3, Math.min(n, Math.ceil(Math.sqrt((n * aspect * (H + GY)) / (W + GX) * 1.6))));
  });
  const ROOM_W = $derived(PADX * 2 + perRow * (W + GX) - GX);
  // where a person moved boxes, per person and environment (view state only: what publishes never reads it)
  const who = $derived(actor().name || 'me');
  let pos = $state<Record<string, Pt>>({});
  $effect.pre(() => { const w = who, e = env; untrack(() => { pos = loadPos(w, e); }); });
  const laid = $derived.by(() => {
    const at = new Map<string, { x: number; y: number }>();
    let y0 = 0; const lanes: { lane: (typeof LANES)[number]; y: number; h: number }[] = [];
    for (const lane of LANES) {
      const ns = c.nodes.filter((n) => shown.has(n.id) && laneOf(n, offs) === lane);
      const rows = Math.max(1, Math.ceil(ns.length / perRow));
      const h = Math.max(LANE_H, 44 + rows * (H + GY));
      ns.forEach((n, i) => at.set(n.id, pos[n.id] ?? { x: PADX + (i % perRow) * (W + GX), y: y0 + 36 + Math.floor(i / perRow) * (H + GY) }));
      lanes.push({ lane, y: y0, h }); y0 += h;
    }
    // the world's bounds take in every box, wherever it was moved
    const xs = [...at.values()];
    const box = { x0: Math.min(0, ...xs.map((p) => p.x - PADX)), y0: Math.min(0, ...xs.map((p) => p.y - 36)), x1: Math.max(ROOM_W, ...xs.map((p) => p.x + W + PADX)), y1: Math.max(y0, ...xs.map((p) => p.y + H + GY)) };
    return { pos: at, lanes, h: y0, box };
  });
  const rectOf = (id: string): Rect | null => { const p = laid.pos.get(id); return p ? { x: p.x, y: p.y, w: W, h: H } : null; };
  const rects = $derived([...laid.pos.keys()].map((id) => rectOf(id)!));
  const routeOf = (e: CEdge): Pt[] | null => {
    const a = rectOf(e.from), b = e.to === 'env' ? { x: laid.box.x1 - W, y: laid.box.y0 - H, w: W, h: 1 } : rectOf(e.to);
    return a && b ? routeEdge(a, b, rects) : null;
  };
  const path = (e: CEdge) => { const r = routeOf(e); return r ? pathOf(r) : ''; };
  const EDGE_WORDS: Record<CEdge['kind'], string> = { route: 'route', dep: 'calls', claim: 'claims', attach: 'attached' };
  const edgeLabel = (e: CEdge) => (e.kind === 'route' ? `${(node(c, e.from)?.ports?.find((p) => p.name === e.port)?.protocol ?? 'http').toUpperCase()} ${e.port}` : EDGE_WORDS[e.kind]);

  // ── selection, connecting and dragging ──
  let sel = $state('');
  let tab = $state<'settings' | 'produces' | 'live'>('settings');
  let from = $state(''); // the node a connection starts at (pointer or keyboard)
  let dragOff = $state(''); // the offering of a palette item being dragged
  let msg = $state('');
  const say = (m: string) => { msg = m; };
  // what lights while something is dragged or connected: an attachable's compatible targets, else every other block
  const lit = $derived.by((): Set<string> | null => {
    if (dragOff && attachable(dragOff, P)) return new Set(targetsOf(c, dragOff, P));
    if (dragOff) return new Set(c.nodes.filter((n) => n.kind === 'service').map((n) => n.id));
    if (!from) return null;
    const a = node(c, from);
    if (a?.kind === 'offering' && attachable(a.offering, P)) return new Set(attachTargets(c, from, P));
    return new Set(c.nodes.filter((n) => n.id !== from && (a?.kind === 'service')).map((n) => n.id));
  });
  // choices: the blocks an attachable dropped on a service may go on, when that service has several
  let choices = $state<{ from: string; ids: string[] } | null>(null);
  function join(to: string, port = '') {
    const a = from; from = ''; choices = null;
    if (!a) return;
    const before = JSON.stringify($state.snapshot(c));
    const r = connect(c, a, to, P, port);
    if ('why' in r) { say(r.why); if (r.options) choices = { from: a, ids: r.options }; return; }
    undo.push(before); saveCanvas($state.snapshot(c) as Canvas); flow.reset(); queuePlan();
    say(`Connected: ${node(c, r.from)?.name} ${EDGE_WORDS[r.kind]} ${r.to === 'env' ? env : node(c, r.to)?.name}.`); sel = r.id; selE();
    if (r.kind === 'attach' && r.to === 'env') availOnEnv(node(c, r.from)?.offering ?? '');
  }
  // an attachable on the environment is that offering available there, in the shared platform map draft
  function availOnEnv(offering: string) {
    const r = map?.rungs.find((x) => x.name === env); if (!md || !r || !offering) return;
    const x = $state.snapshot(md) as EdDraft;
    if (edAvail(x, r.id, availIn(md, map, cat ?? null, r), offering, true)) { md = x; edSave(x); }
  }
  // the node a pointer is over, from the element under it
  const nodeAt = (x: number, y: number) => (document.elementFromPoint(x, y)?.closest('[data-cb-node]') as HTMLElement | null)?.dataset.cbNode ?? '';
  let ghost = $state<{ x: number; y: number } | null>(null);
  let svg: SVGSVGElement | undefined = $state();
  const toRoom = (e: PointerEvent) => { const r = svg!.getBoundingClientRect(); return { x: (e.clientX - r.left - tx) / k, y: (e.clientY - r.top - ty) / k }; };
  // moving a box: a drag on its body (its dot connects); a press that never moves is a click
  let mv: { id: string; x: number; y: number; at: Pt; moved: boolean } | null = null;
  let justMoved = false;
  function moveStart(e: PointerEvent, nid: string) { if (e.button || (e.target as Element).closest('.cb-port, a')) return; const p = laid.pos.get(nid); if (!p) return; e.stopPropagation(); mv = { id: nid, x: e.clientX, y: e.clientY, at: { ...p }, moved: false }; }
  function moveOn(e: PointerEvent) { if (!mv) return; const dx = (e.clientX - mv.x) / k, dy = (e.clientY - mv.y) / k; if (!mv.moved && Math.hypot(dx, dy) < 4) return; mv.moved = true; pos = { ...pos, [mv.id]: { x: Math.round(mv.at.x + dx), y: Math.round(mv.at.y + dy) } }; }
  function moveEnd() { if (mv?.moved) { savePos(who, env, $state.snapshot(pos)); justMoved = true; setTimeout(() => (justMoved = false), 0); moved = true; } mv = null; }
  function nudge(nid: string, dx: number, dy: number) { const p = laid.pos.get(nid); if (!p) return; pos = { ...pos, [nid]: { x: p.x + dx, y: p.y + dy } }; savePos(who, env, $state.snapshot(pos)); moved = true; }
  function tidy() { pos = {}; savePos(who, env, {}); moved = false; fit(); say('Tidied up: every box is back in its lane.'); }
  function grab(e: PointerEvent, nid: string) { if (actor().agent) return; e.preventDefault(); e.stopPropagation(); from = nid; sel = nid; ghost = toRoom(e); (e.currentTarget as Element).setPointerCapture?.(e.pointerId); }
  function drag(e: PointerEvent) { if (from && ghost) ghost = toRoom(e); }
  function drop(e: PointerEvent) { if (!from || !ghost) return; ghost = null; const t = nodeAt(e.clientX, e.clientY); if (t && t !== from) join(t); else from = ''; }

  // ── placing from the palette (drag onto the room or onto a block, or Enter on the item) ──
  let startMenu = $state(false);
  let helpOn = $state(false);
  function place(item: PaletteItem, onto = '') {
    if (item.muted) { say(`${item.label} is ${item.muted}: accept it in Build first.`); return; }
    if (item.gp) { addService({ k: 'golden-path', ref: gpRef(item.gp), gp: item.gp.n }, uniqName(c, item.gp.n === 'shared-gateway' ? 'edge-gw' : 'svc'), item.gp.n.includes('gateway')); return; }
    const o = offs.find((x) => x.n === item.offering);
    if (!o) return;
    let n: CNode | undefined;
    edit(() => { n = addNode(c, { kind: 'offering', name: uniqName(c, o.n), offering: o.n, values: defaults(o) }); });
    sel = n!.id; say(`Placed ${n!.name}.`);
    const target = onto || (attachable(o.n, P) ? hinted(o.n) : '');
    if (target) { from = n!.id; join(target); }
  }
  // the block a starter catalog recommends for an attachable, when exactly one is on the canvas
  function hinted(offering: string): string {
    const h = hintOf(offering, P), ts = targetsOf(c, offering, P);
    const m = c.nodes.filter((n) => ts.includes(n.id) && (h === 'service' ? n.kind === 'service' : n.offering === h));
    return m.length === 1 ? m[0].id : '';
  }
  const defaults = (o: Off): Record<string, string> => Object.fromEntries(o.tune.filter((t) => t.def != null).map((t) => [t.k, String(t.def)]));
  function addService(start: Start, name: string, gateway = false) {
    let n: CNode | undefined;
    edit(() => { n = addNode(c, { kind: 'service', name, start, gateway, owner: '', ports: start.k === 'scratch' || start.k === 'external' ? [{ name: 'api', port: 8080, protocol: 'http' }] : [] }); });
    sel = n!.id; tab = 'settings'; startMenu = false; say(`Placed service ${n!.name}.`);
  }
  const STARTS: [Start['k'], string, string][] = [['scratch', 'From scratch', 'A name, an owner and its interfaces; fine tune it on the side'], ['workload', 'From a running workload', 'Adopt a Deployment or StatefulSet Pacto found'], ['repo', 'From a repository folder', 'Read the folder and describe what is there'], ['external', 'An external system', 'No workload, only its interfaces']];
  function newStart(k: Start['k']) {
    const start: Start = k === 'workload' ? { k, workload: '' } : k === 'repo' ? { k, dir: '' } : k === 'external' ? { k, identity: '' } : { k: 'scratch' };
    addService(start, uniqName(c, k === 'external' ? 'external' : 'svc'));
  }
  function onDrop(e: DragEvent) {
    e.preventDefault();
    const key = e.dataTransfer?.getData('text/x-pacto-palette') ?? ''; dragOff = '';
    const it = palette.find((p) => p.key === key); if (!it) return;
    const t = (e.target as Element | null)?.closest?.('[data-cb-node]') as HTMLElement | null;
    const onto = t?.dataset.cbNode ?? '';
    if (it.offering && onto) {
      const tn = node(c, onto);
      // an offering dropped on a service is placed and claimed in one move; an attachable on a block it attaches to
      if (tn?.kind === 'service' && !attachable(it.offering, P)) { place(it); from = tn.id; join(c.nodes.at(-1)!.id); return; }
    }
    place(it, onto);
  }
  const palette = $derived(paletteOf(offs, cat?.golden ?? []));
  const groups = $derived([...new Set(palette.map((p) => p.group))]);

  // ── keyboard: Enter on a block starts a connection, Tab walks the lit targets, Enter joins, Esc cancels, Delete removes ──
  function key(e: KeyboardEvent, nid: string) {
    const step = e.shiftKey ? 64 : 16, arrows: Record<string, [number, number]> = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] };
    if (arrows[e.key]) { e.preventDefault(); nudge(nid, ...arrows[e.key]); return; }
    if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); if (from && from !== nid) join(nid); else if (!from) { from = nid; sel = nid; say(`Connecting from ${node(c, nid)?.name}: Tab to a lit block and press Enter, Esc cancels.`); } }
    else if (e.key === 'Escape') { from = ''; say('Cancelled.'); }
    else if ((e.key === 'Delete' || e.key === 'Backspace') && !actor().agent) { const n = node(c, nid); if (n && !n.pub) { edit(() => removeNode(c, nid)); sel = ''; say(`Removed ${n.name}.`); } }
  }
  function edgeKey(e: KeyboardEvent, eid: string) {
    if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); sel = eid; }
    else if ((e.key === 'Delete' || e.key === 'Backspace') && can) { e.preventDefault(); dropEdge(eid); }
  }
  function roomKey(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && e.key === 'z') { e.preventDefault(); back(); }
    else if ((e.key === '+' || e.key === '=') && e.target === e.currentTarget) zoomBy(1.25);
    else if (e.key === '-' && e.target === e.currentTarget) zoomBy(1 / 1.25);
  }

  // ── preview: the reviewed services in a temporary environment (vcluster by default), read live ──
  let pv = $state<BlockPreview | null>(null);
  let pvErr = $state<Refusal | null>(null);
  let pvBusy = $state(false);
  let pvState = $state('');
  // Draft shows what you are building; Preview shows the same boxes live in the preview's temporary environment
  let mode = $state<'draft' | 'preview'>('draft');
  let pst = $state<PreviewState | null>(null);
  let pvChanges: BlockChangeBody[] = [];
  let now = $state(Date.now());
  $effect(() => { if (!pv) return; const t = setInterval(() => { now = Date.now(); }, 1000), r = setInterval(() => void readPreview(), 3000); return () => { clearInterval(t); clearInterval(r); }; });
  async function preview() {
    pvBusy = true; pvErr = null;
    try {
      clearTimeout(timer); await probe.preview(); // the plans of the canvas as it is now
      const svc = probe.plans.filter((p) => p.c.kind === 'service' && p.plan?.intentDigest);
      if (!svc.length) throw { code: 'ArgumentInvalid', message: 'Nothing to preview: a preview runs new services and service changes. Place a service first.' };
      pvChanges = svc.map((p) => ({ ...p.c, intentDigest: p.plan!.intentDigest! }) as BlockChangeBody);
      pv = await api.blockPreview({ changes: pvChanges as never });
      mode = 'preview';
      void readPreview();
    } catch (e) { pvErr = refusalOf(e); } finally { pvBusy = false; }
  }
  async function readPreview() {
    const env0 = pv?.environment;
    if (!env0) return;
    const st = await api.blockPreviewState(env0).catch(() => null);
    if (pv?.environment !== env0) return; // discarded or replaced meanwhile
    pst = st;
    if (st) { pvState = st.ready ? 'ready' : 'starting'; return; }
    const l = await api.fleetEntities({ kinds: ['environment'], text: env0, limit: 5 }).catch(() => null);
    const e = l?.entities?.find((x) => x.label === env0 || x.key.endsWith(env0));
    if (pv?.environment === env0) pvState = e ? e.status || 'provisioning' : 'requested';
  }
  async function discard() {
    if (!pv) return;
    try { await api.blockPreviewDiscard((pv.steps ?? []).map((s) => s.ref ?? '').filter(Boolean), pv.changeSet); pv = null; pst = null; pvState = ''; mode = 'draft'; say('Preview discarded: its environment is retired.'); } catch (e) { pvErr = refusalOf(e); }
  }
  // Publish from the preview: the plans the preview ran, with the same intent digests, never planned again
  async function publishPreviewed() {
    if (!pv) return;
    try {
      const r = await api.blockPublishSet({ changes: pvChanges as never, changeSet: pv.changeSet });
      const bad = r.steps?.find((x) => x.status === 'failed');
      if (bad) { pvErr = { code: bad.code || 'Unknown', message: `${bad.kind} ${bad.name}: ${bad.error ?? 'failed'}` }; return; }
      markPublished(c, []); saveCanvas($state.snapshot(c) as Canvas);
      window.dispatchEvent(new Event('pacto:refresh'));
      await discard();
      say(`Published what the preview ran, as change set ${r.changeSet}; the preview's environment is retired.`);
    } catch (e) { pvErr = refusalOf(e); }
  }
  const left$ = $derived(pv?.expires ? Math.max(0, Math.round((+new Date(pv.expires) - now) / 1000)) : 0);
  const leftWords = (s: number) => (s >= 3600 ? `${Math.floor(s / 3600)} h ${Math.floor((s % 3600) / 60)} min left` : s >= 60 ? `${Math.floor(s / 60)} min left` : `${s} s left`);
  const appUrl = $derived(pst?.boxes?.find((b) => b.url)?.url ?? '');
  const boxOf = (n: CNode) => pst?.boxes?.find((b) => (n.kind === 'service' ? b.kind === 'service' && b.service === n.name : b.configuration === n.name && b.service === node(c, ownerOf(c, n.id) ?? '')?.name));
  const connOf = (e: CEdge) => pst?.connections?.find((x) => x.from === node(c, e.from)?.name && x.to === (node(c, e.to)?.name ?? ''));

  // ── live: each published service's Stage in this environment, read again on every live change ──
  let stages = $state<Record<string, string>>({});
  $effect(() => { void live.tick; void env; untrack(() => void readLive()); });
  async function readLive() {
    const l = await api.fleetEntities({ kinds: ['target'], environment: env || undefined, limit: 200 }).catch(() => null);
    const out: Record<string, string> = {};
    for (const t of l?.entities ?? []) if (t.parentService) out[t.parentService] = t.status || 'running';
    stages = out;
    if (pv) void readPreview();
  }
  const liveOf = (n: CNode) => (n.kind === 'service' ? stages[n.name] : n.pub ? (stages[node(c, ownerOf(c, n.id) ?? '')?.name ?? ''] ? 'claimed' : '') : '');
  const stOf = (n: CNode) => { const r = refusedOf(n); return r.length ? 'err' : n.pub ? (liveOf(n) ? 'ok' : 'wait') : 'draft'; };

  const selN = $derived(node(c, sel));
  const selEdge = $derived(c.edges.find((e) => e.id === sel));
  const selE = () => { tab = 'settings'; };
  function dropEdge(eid: string) { const e = c.edges.find((x) => x.id === eid); if (!e || e.pub) return; edit(() => removeEdge(c, eid)); sel = ''; say(`Removed the connection ${node(c, e.from)?.name} ${EDGE_WORDS[e.kind]} ${e.to === 'env' ? env : node(c, e.to)?.name}; both blocks stay.`); }
  const selOff = $derived(selN?.kind === 'offering' ? offs.find((o) => o.n === selN.offering) : undefined);
  const renderOf = (n: CNode) => probe.plans.filter((p) => p.c.name === (n.kind === 'service' ? n.name : node(c, ownerOf(c, n.id) ?? '')?.name)).flatMap((p) => p.plan?.render ?? []);
  const changeOf = (n: CNode) => { try { return changes().filter((x) => x.name === (n.kind === 'service' ? n.name : node(c, ownerOf(c, n.id) ?? '')?.name)); } catch { return []; } };
  const rename = (n: CNode, v: string) => { if (!validName(v)) { say('A name uses lower-case letters, digits and dashes, at most 63.'); return; } edit(() => { n.name = v; }); };
  const setPorts = (n: CNode, ps: Port[]) => edit(() => { n.ports = ps; });
  const can = $derived(!actor().agent);
  // backups: an attachable whose interface family is backup, attached to a block that holds state; Restore is the delivery
  // operation on that block's Stage (one home: the Stage page's Restore), and a block with none offers Add a backup
  const isBackup = (o?: string) => offs.find((x) => x.n === o)?.fam === 'backup';
  const backupOf = (n: CNode) => { const e = c.edges.find((x) => x.kind === 'attach' && x.to === n.id && isBackup(node(c, x.from)?.offering)); return e ? node(c, e.from) : undefined; };
  const backupKind = (n: CNode) => P.find((p) => isBackup(p.attachable) && p.target === n.offering)?.attachable ?? '';
  // the data box's own page: where its backups are read, backed up now and restored (one home, never the canvas)
  const dataHref = (n: CNode) => `#/services/${encodeURIComponent(node(c, ownerOf(c, n.id) ?? '')?.name ?? '')}/data/${encodeURIComponent(n.name)}`;
  // the discreet backup mark of a published box with a policy: its newest run, linking to the box's page
  let marks = $state<Record<string, { ok: boolean; text: string }>>({});
  $effect(() => { void live.tick; for (const n of c.nodes) if (n.pub && n.kind === 'offering' && backupOf(n)) untrack(() => void readMark(n)); });
  async function readMark(n: CNode) {
    const owner = node(c, ownerOf(c, n.id) ?? '')?.name; if (!owner) return;
    const b = await api.fleetBackups(owner, n.name, env).catch(() => null);
    const r = b?.runs?.[0];
    if (r) marks[n.id] = { ok: r.status === 'succeeded', text: r.status === 'succeeded' ? `backup ${ago(r.at ?? '')} ✓` : 'last backup failed ✕' };
  }
  const ago = (t: string) => { const m = Math.max(0, Math.round((Date.now() - +new Date(t)) / 6e4)); return m < 60 ? `${m} min ago` : m < 2880 ? `${Math.round(m / 60)} h ago` : `${Math.round(m / 1440)} d ago`; };
  function addBackup(n: CNode) { const it = palette.find((p) => p.offering === backupKind(n)); if (it) place(it, n.id); }
</script>

<div class="cb-root" bind:this={appEl} style="--cb-top: {top}px">
<header class="cb-head">
  <h1 class="cb-h1">Canvas</h1><span class="cb-helpw"><button type="button" class="cb-help" aria-label="About the canvas" aria-describedby="cb-help-t" aria-expanded={helpOn} data-cb-help onclick={() => { helpOn = !helpOn; if (helpOn) say('Place building blocks in an environment and connect them. Every change is a draft until you publish.'); }} onblur={() => (helpOn = false)}>?</button><span class="card cb-tip" class:on={helpOn} role="tooltip" id="cb-help-t">Place building blocks in an environment and connect them. Every change is a draft until you publish; Preview runs it in a temporary environment first.</span></span>
  {#if envs.length}<label class="cb-envp"><span class="visually-hidden">Environment</span><select data-cb-envsel aria-label="Environment, or a new environment or ladder" value={env} onchange={(e) => { const v = e.currentTarget.value; location.hash = v === '+env' ? '#/build/path?focus=new:env' : v === '+ladder' ? '#/build/path?new=ladder' : withQ('#/build/canvas', { env: v }); }}>{#each envs as r (r.id)}<option value={r.name}>{r.name}</option>{/each}{#if can}<option value="+env">New environment…</option><option value="+ladder">New ladder…</option>{/if}</select></label>{/if}
  <span class="cb-hsp"></span>
  {#if can}<div class="cb-new"><button type="button" class="btn primary sm" data-cb-newsvc="1" aria-expanded={startMenu} onclick={() => (startMenu = !startMenu)}><span aria-hidden="true">+</span>{' '}New service</button>
    {#if startMenu}<ul class="cb-starts card" role="menu" aria-label="Start a new service">{#each STARTS as [k, t, m] (k)}<li role="none"><button type="button" role="menuitem" data-cb-start={k} onclick={() => newStart(k)}><b>{t}</b><span class="more">{m}</span></button></li>{/each}
      {#each (cat?.golden ?? []).filter((g) => g.prov === 'declared') as g (g.key)}<li role="none"><button type="button" role="menuitem" data-cb-start="golden-path" data-cb-gp={g.n} onclick={() => addService({ k: 'golden-path', ref: gpRef(g), gp: g.n }, uniqName(c, g.n.includes('gateway') ? 'edge-gw' : 'svc'), g.n.includes('gateway'))}><b>From golden path {g.n}</b><span class="more">A new service from the template</span></button></li>{/each}</ul>{/if}</div>
    <a class="btn sm" href="#/build/new?goal=offer&return=canvas" data-cb-newoff="1"><span aria-hidden="true">+</span>{' '}New offering</a>{/if}
  <CodeBtn {code} />
</header>

{#if !map}<div class="empty"><b>Pacto could not read the environments</b>The canvas opens in an environment of the platform map, which is unknown, not empty.</div>
{:else if !envs.length}<div class="empty"><b>No environment yet</b><a href="#/build/path?focus=new:env">Add the first one on Path to production</a>.</div>
{:else}
<div class="cb-app" class:np={!palOpen} class:ns={!sideOpen}>
  {#if palOpen}<section class="cb-pal card" aria-label="Palette">
    <input type="search" class="cb-pq" placeholder="Add…" aria-label="Find a block to add" value={pq} data-cb-pq oninput={(e) => (pq = e.currentTarget.value)} />
    {#if pairs === null}<p class="more" data-cb-nopairs="1">What attaches to what is unknown: the kernel still plans and refuses each attachment.</p>{/if}
    <div class="cb-plist">{#each groups as g (g)}{@const items = palette.filter((p) => p.group === g && (showMuted || !p.muted) && (!pq || p.label.includes(pq.trim().toLowerCase())))}{#if items.length}<details class="cb-grp" open={!!pq || openG === g} ontoggle={(e) => { if (e.currentTarget.open) openG = g; }}><summary class="h4">{g} <span class="more">{items.length}</span></summary><ul class="cb-items">{#each items as it (it.key)}<li><button type="button" class="cb-pi" draggable={can && !it.muted} data-cb-pal={it.key} aria-disabled={it.muted || !can ? 'true' : undefined} title={it.muted ? `${it.label} is ${it.muted}` : attachable(it.offering, P) ? `Attaches to: ${[...new Set(P.filter((p) => p.attachable === it.offering).map((p) => p.target))].join(', ')}` : ''}
      ondragstart={(e) => { e.dataTransfer?.setData('text/x-pacto-palette', it.key); dragOff = it.offering ?? (it.gp ? 'svc' : ''); }} ondragend={() => (dragOff = '')} onclick={() => can && place(it, sel && it.offering && attachable(it.offering, P) && targetsOf(c, it.offering, P).includes(sel) ? sel : '')}><span class="cb-pl">{it.label}</span>{#if it.muted}<span class="more">{it.muted}</span>{:else if attachable(it.offering, P)}<span class="more">attaches</span>{/if}</button></li>{/each}</ul></details>{/if}{/each}</div>
    {#if mutedN}<label class="chk more cb-muted"><input type="checkbox" bind:checked={showMuted} data-cb-showmuted /> Show not offered here ({mutedN})</label>{/if}
    <p class="more cb-hint">{plural(envs.find((r) => r.name === env)?.svcs?.length ?? 0, 'Stage')} in {env}. Drag a block onto the room or onto a block, or press Enter on it.</p>
  </section>{/if}

  <section class="cb-room card" aria-label="Room {env}" data-live>
    <div class="cb-tools">
      <button type="button" class="btn sm" aria-pressed={palOpen} data-cb-paltoggle="1" onclick={() => (palOpen = !palOpen)}>Palette</button>
      <input type="search" class="cb-q" list="cb-names" placeholder="Find on canvas" aria-label="Find a block on the canvas by name, team or kind" value={q} data-cb-q oninput={(e) => search(e.currentTarget.value)} />
      <datalist id="cb-names">{#each c.nodes as n (n.id)}<option value={n.name}>{kindOf(n)}{teamOf(n) ? ` · ${teamOf(n)}` : ''}</option>{/each}</datalist>
      {#if sel && selN && focus !== sel}<button type="button" class="btn sm" data-cb-focus="1" onclick={() => { focus = sel; say(`Focused on ${selN?.name} and its neighbours.`); }}>Focus</button>{/if}
      {#if folded}<button type="button" class="btn sm" data-cb-more="1" onclick={showAll}>+{folded} more</button>{/if}
      {#if from && node(c, from)?.kind === 'offering' && lit?.has('env')}<button type="button" class="btn sm" data-cb-envdrop="1" onclick={() => join('env')}>Attach to {env}</button>{/if}
      {#if pv}<span class="cb-mode" role="group" aria-label="What the room shows"><button type="button" class="btn sm" aria-pressed={mode === 'draft'} data-cb-mode="draft" onclick={() => (mode = 'draft')}>Draft</button><button type="button" class="btn sm" aria-pressed={mode === 'preview'} data-cb-mode="preview" onclick={() => (mode = 'preview')}>Preview</button></span>{/if}
      <span class="more cb-count">{plural(c.nodes.length, 'block')} · {plural(c.edges.length, 'connection')}</span>
      <span class="cb-zoom" role="group" aria-label="Zoom"><button type="button" class="btn sm" aria-label="Zoom out" data-cb-zout="1" onclick={() => zoomBy(1 / 1.25)}>−</button><button type="button" class="btn sm" data-cb-fit="1" onclick={() => { moved = false; fit(); say(`Every block shows, at ${Math.round(k * 100)}%.`); }}>Fit</button><span class="more cb-pct" aria-live="polite" data-cb-zoom>{Math.round(k * 100)}%</span><button type="button" class="btn sm" data-cb-tidy="1" disabled={!Object.keys(pos).length} onclick={tidy}>Tidy up</button><button type="button" class="btn sm" aria-label="Zoom in" data-cb-zin="1" onclick={() => zoomBy(1.25)}>+</button></span>
      <button type="button" class="btn sm" aria-pressed={sideOpen} data-cb-sidetoggle="1" onclick={() => (sideOpen = !sideOpen)}>Details</button>
    </div>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
    <div class="cb-stage" class:on-env={lit?.has('env')} bind:clientWidth={roomW} bind:clientHeight={roomH} tabindex="0" role="application" aria-label="Room {env}: drag the background to pan, the wheel or + and - to zoom" data-cb-stage
      ondragover={(e) => e.preventDefault()} ondrop={onDrop} onkeydown={roomKey} onpointerdown={panStart} onpointermove={(e) => { drag(e); moveOn(e); if (!mv) panMove(e); }} onpointerup={(e) => { drop(e); moveEnd(); panEnd(); }} onwheel={wheel}>
      {#if !c.nodes.length}<p class="cb-empty more">Drag a building block here, or start with New service.</p>{/if}
      <svg bind:this={svg} class="cb-svg" role="group" aria-label="Blocks in {env}">
        <g transform="translate({tx} {ty}) scale({k})">
        {#each laid.lanes as l (l.lane)}<g class="cb-lane"><rect x="0" y={l.y} width={ROOM_W} height={l.h} /><text x="12" y={l.y + 22}>{LANE_WORDS[l.lane]}</text></g>{/each}
        {#each c.edges as e (e.id)}{@const d = path(e)}{#if d}
          <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
          <g class="cb-edge k-{e.kind}" class:pub={e.pub} class:sel={sel === e.id} class:pv-ok={mode === 'preview' && connOf(e)?.ok === true} class:pv-bad={mode === 'preview' && connOf(e)?.ok === false} data-cb-edge={e.kind} data-cb-eid={e.id} data-cb-from={e.from} data-cb-to={e.to} tabindex="0" role="button" aria-label="Connection: {node(c, e.from)?.name} {EDGE_WORDS[e.kind]} {e.to === 'env' ? env : node(c, e.to)?.name}" onclick={() => (sel = e.id)} onkeydown={(ev) => edgeKey(ev, e.id)}><path d={d} /><path class="cb-ehit" d={d} /><title>{edgeLabel(e)}</title><text class="cb-elab" x={midOf(routeOf(e) ?? [{ x: 0, y: 0 }]).x} y={midOf(routeOf(e) ?? [{ x: 0, y: 0 }]).y - 6}>{edgeLabel(e)}</text></g>{/if}{/each}
        {#if from && ghost}{@const a = laid.pos.get(from)}{#if a}<path class="cb-ghost" d="M{a.x + W} {a.y + H / 2} L{ghost.x} {ghost.y}" />{/if}{/if}
        {#each c.nodes as n (n.id)}{@const p = laid.pos.get(n.id)}{#if p}{@const st = stOf(n)}
          <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
          <g class="cb-node st-{st}" class:pv-ready={mode === 'preview' && boxOf(n)?.state === 'ready'} class:pv-prov={mode === 'preview' && !!boxOf(n) && boxOf(n)?.state !== 'ready' && boxOf(n)?.state !== 'failed'} class:pv-bad={mode === 'preview' && boxOf(n)?.state === 'failed'} class:sel={sel === n.id} class:from={from === n.id} class:lit={lit?.has(n.id)} class:dim={lit && !lit.has(n.id) && from !== n.id} data-cb-node={n.id} data-cb-name={n.name} data-cb-kind={n.kind} transform="translate({p.x} {p.y})" tabindex="0" role="button"
            aria-label="{kindOf(n)}{n.kind === 'service' && isNewN(n) ? ' · new' : ''} {n.name}{st === 'err' ? ', refused' : ''}{lit?.has(n.id) ? ', a target' : ''}" onpointerdown={(e) => moveStart(e, n.id)} onclick={() => { if (justMoved) return; if (from && from !== n.id) join(n.id); else { sel = n.id; } }} onkeydown={(e) => key(e, n.id)}>
            <rect width={W} height={H} rx="8" /><text class="cb-nk" x="12" y="20">{kindOf(n)}{n.kind === 'service' && isNewN(n) ? ' · new' : ''}</text><text class="cb-nn" x="12" y="40">{n.name.length > 19 ? n.name.slice(0, 18) + '…' : n.name}<title>{n.name}</title></text>
            {#if n.kind === 'offering' && !ownerOf(c, n.id)}<text class="cb-nk" x={W - 12} y="20" text-anchor="end">unclaimed</text>
            {:else if n.kind === 'offering' && offs.find((o) => o.n === n.offering)?.fam === 'route' && !n.values?.gateway && !n.pub}<text class="cb-nk" x={W - 12} y="20" text-anchor="end">own gateway</text>{/if}
            {#if mode === 'preview' && boxOf(n)?.url}<a href={boxOf(n)?.url} target="_blank" rel="noopener" class="cb-mark" data-cb-boxapp={n.name}><text x={W - 12} y={H - 8} text-anchor="end">Open app ↗</text></a>
            {:else if marks[n.id]}<a href={dataHref(n)} class="cb-mark" class:bad={!marks[n.id].ok} data-cb-mark={marks[n.id].ok ? 'ok' : 'failed'}><text x={W - 12} y={H - 8} text-anchor="end">{marks[n.id].text}</text></a>{/if}
            <!-- svelte-ignore a11y_no_static_element_interactions -->
            {#if can}<circle class="cb-port" cx={W} cy={H / 2} r="7" onpointerdown={(e) => grab(e, n.id)}><title>Drag to connect {n.name}</title></circle>{/if}
          </g>{/if}{/each}
        </g>
      </svg>
    </div>
    <div class="bk-bar cb-bar" role="region" aria-label="Canvas changes" data-cb-bar={sentences.length}>
      {#snippet bar()}<p class="bk-n"><b>{plural(sentences.length, 'change')}</b>{#if probe.busy}<span class="more"> planning…</span>{/if}
        <button type="button" class="btn sm" data-cb-undo="1" disabled={!undo.length} onclick={back}>Undo</button>
        <button type="button" class="btn sm" data-cb-preview="1" disabled={!sentences.length || pvBusy || !!pv} onclick={preview}>{pvBusy ? 'Starting preview…' : 'Preview'}</button></p>{/snippet}
      {#if !actor().agent}<ChangeFlow {flow} kind="canvas" name={env} home={withQ('#/build/canvas', { env })} {sentences} drawer edit={bar} />
      {:else}{@render bar()}{/if}
      <div class="cb-status" data-cb-status>
        {#if flow.published.length && flow.refused}<p class="cb-st-err" data-cb-next="1"><b class="mono">{flow.refused.code}</b> {flow.refused.message}. {plural(left, 'change')} left: <button type="button" class="linkb" onclick={nextRound}>publish them</button></p>
        {:else if pvErr}<p class="cb-st-err" role="alert" data-cb-pverr><b class="mono">{pvErr.code}</b> {pvErr.message}</p>
        {:else if pv && (mode === 'preview' || !msg)}<p class="cb-pvbar" data-cb-pv={pvState}><b>Preview {pv.environment}</b>: {pvState || 'requested'}{left$ ? ` · ${leftWords(left$)}` : ''}{pst?.owner ? ` · ${pst.owner}` : ''}
        {#if appUrl}<a class="btn sm" href={appUrl} target="_blank" rel="noopener" data-cb-openapp="1">Open app</a>{/if}
        <button type="button" class="btn sm" data-cb-discard="1" onclick={discard}>Discard</button>{#if can}<button type="button" class="btn primary sm" data-cb-pvpublish="1" disabled={pvState !== 'ready'} onclick={publishPreviewed}>Publish</button>{/if}</p>
        {:else}<p class="more" role="status" aria-live="polite" data-cb-msg>{msg}{#if choices}{' '}{#each choices.ids as t (t)}<button type="button" class="btn sm" data-cb-choice={node(c, t)?.name} onclick={() => { from = choices!.from; join(t); }}>On {node(c, t)?.name}</button>{' '}{/each}{/if}</p>{/if}
      </div>
    </div>
  </section>

  {#if sideOpen}<aside class="cb-side card" aria-label="Details">
    {#if selEdge}{@const ea = node(c, selEdge.from)}{@const eb = selEdge.to === 'env' ? null : node(c, selEdge.to)}
      <h2 class="h4">Connection <span class="more">{EDGE_WORDS[selEdge.kind]}</span></h2>
      <p data-cb-edgewords>{#if selEdge.kind === 'claim'}{ea?.name} uses {eb?.name} ({eb?.offering}).{:else if selEdge.kind === 'route'}{ea?.name}'s interface {selEdge.port} is reached through {eb?.name}.{:else if selEdge.kind === 'dep'}{ea?.name} calls {eb?.name}; {ea?.name} restarts on publish.{:else}{ea?.name} is attached to {eb?.name ?? env}.{/if}</p>
      {#if selEdge.kind === 'claim' && eb}<ConnectionEnv {c} edge={selEdge} offering={eb.offering ?? ''} {env} disabled={!!selEdge.pub || !can} onchange={(m) => edit(() => { const x = c.edges.find((y) => y.id === selEdge.id); if (x) x.env = m; })} />{/if}
      {#if selEdge.pub}<p class="more">Published. Change it on <a href="#/services/{encodeURIComponent(ea?.name ?? '')}">{ea?.name}</a>.</p>{:else if can}<button type="button" class="btn danger sm" data-cb-rmedge="1" onclick={() => dropEdge(selEdge.id)}>Remove connection</button>{/if}
    {:else if selN}
      <h2 class="h4">{selN.name} <span class="more">{kindOf(selN)}</span></h2>
      <div class="cb-tabs" role="tablist">{#each [['settings', 'Settings'], ['produces', 'Produces'], ['live', 'Live']] as [k, t] (k)}<button type="button" role="tab" class="chip" aria-selected={tab === k} data-cb-tab={k} onclick={() => (tab = k as typeof tab)}>{t}</button>{/each}</div>
      {#if tab === 'settings'}
        {#if selN.pub}<p class="more">Published. <a href="#/services/{encodeURIComponent(selN.kind === 'service' ? selN.name : node(c, ownerOf(c, selN.id) ?? '')?.name ?? '')}">Open it</a> to change what runs.</p>
        {:else}<label class="cb-f">Name <input value={selN.name} data-cb-name-input onchange={(e) => rename(selN, e.currentTarget.value)} /></label>
          {#if selN.kind === 'service'}
            <label class="cb-f">Owner team <input value={selN.owner ?? ''} placeholder="your team" data-cb-owner onchange={(e) => edit(() => { selN.owner = e.currentTarget.value.trim(); })} /></label>
            {#if selN.start?.k === 'workload'}<label class="cb-f">Workload <input value={selN.start.workload} placeholder="namespace/kind/name" data-cb-workload onchange={(e) => edit(() => { (selN.start as { workload: string }).workload = e.currentTarget.value.trim(); })} /></label>{/if}
            {#if selN.start?.k === 'repo'}<label class="cb-f">Folder <input value={selN.start.dir} placeholder="path/to/service" data-cb-dir onchange={(e) => edit(() => { (selN.start as { dir: string }).dir = e.currentTarget.value.trim(); })} /></label>{/if}
            {#if selN.start?.k === 'external'}<label class="cb-f">Identity <input value={selN.start.identity} placeholder="stripe" data-cb-identity onchange={(e) => edit(() => { (selN.start as { identity: string }).identity = e.currentTarget.value.trim(); })} /></label>{/if}
            {#if selN.start?.k === 'scratch' || selN.start?.k === 'external'}<h4 class="h4">Interfaces</h4>
              <ul class="cb-ports">{#each selN.ports ?? [] as p, i (i)}<li><input aria-label="Interface name" value={p.name} onchange={(e) => setPorts(selN, (selN.ports ?? []).map((x, j) => (j === i ? { ...x, name: e.currentTarget.value.trim() } : x)))} /><input aria-label="Port" type="number" value={p.port} onchange={(e) => setPorts(selN, (selN.ports ?? []).map((x, j) => (j === i ? { ...x, port: Number(e.currentTarget.value) } : x)))} /><select aria-label="Protocol" value={p.protocol} onchange={(e) => setPorts(selN, (selN.ports ?? []).map((x, j) => (j === i ? { ...x, protocol: e.currentTarget.value as Port['protocol'] } : x)))}><option value="http">HTTP</option><option value="grpc">gRPC</option></select><button type="button" class="btn sm" aria-label="Remove interface {p.name}" onclick={() => setPorts(selN, (selN.ports ?? []).filter((_, j) => j !== i))}>×</button></li>{/each}</ul>
              <button type="button" class="btn sm" data-cb-addport="1" onclick={() => setPorts(selN, [...(selN.ports ?? []), { name: `if${(selN.ports?.length ?? 0) + 1}`, port: 9090, protocol: 'grpc' }])}>Add interface</button>{/if}
            {#if c.edges.some((e) => e.kind === 'dep' && e.from === selN.id && !e.pub)}<p class="callout info">{selN.name} restarts on publish: each service it calls lets it in by a new pod label.</p>{/if}
          {:else if selOff}
            {#if attachable(selN.offering, P)}<p class="more" data-cb-attaches>Attaches to {[...new Set(P.filter((p) => p.attachable === selN.offering).map((p) => p.target))].join(', ')}{hintOf(selN.offering ?? '', P) ? `; usually ${hintOf(selN.offering ?? '', P)}` : ''}.</p>{/if}
            {#if selOff.fam === 'route' && !selN.values?.gateway}{@const gws = c.nodes.filter((x) => x.gateway)}<p class="more" data-cb-owngw>This route uses its own gateway.{#if gws.length} To send it through a shared one, connect its service to {gws.map((x) => x.name).join(' or ')}.{:else} To share one, place a gateway service: New service, From golden path shared-gateway.{/if}</p>{/if}
            {#if !ownerOf(c, selN.id)}<p class="callout warn">No service claims {selN.name} yet: drag from a service onto it{attachable(selN.offering, P) ? ', or drag it onto what it attaches to' : ''}.</p>{/if}
            {@const bk = backupOf(selN)}{#if bk}<p class="more" data-cb-backed>Backed up by {bk.name}{#if selN.pub && ownerOf(c, selN.id)}: <a href={dataHref(selN)} data-cb-boxpage="1">its backups</a>{:else}, once published{/if}.</p>
            {:else if backupKind(selN) && can}<button type="button" class="linkb more" data-cb-addbackup="1" onclick={() => addBackup(selN)}>Add a backup</button>{/if}
            <SchemaForm schema={inputSchemaOf(selOff.tune)} vals={selN.values ?? {}} check={null} onset={() => edit(() => { selN.values = { ...(selN.values ?? {}) }; })} unchecked="Pacto checks these values when it plans the change." />
          {/if}
          {#if can}<button type="button" class="btn danger sm" data-cb-remove="1" onclick={() => { const nm = selN.name; edit(() => removeNode(c, selN.id)); sel = ''; say(`Removed ${nm}.`); }}>Remove from canvas</button>{/if}
        {/if}
        {#each refusedOf(selN) as r (r.code + r.message)}<p class="callout err" role="alert"><b class="mono">{r.code}</b> {r.message}</p>{/each}
      {:else if tab === 'produces'}
        {@const objs = renderOf(selN)}{#if objs.length}<ul class="rows" aria-label="Objects it writes">{#each objs as o, i (i)}<li><span class="t1 mono">{o.kind} {o.name}</span></li>{/each}</ul>{:else}<p class="more">{probe.busy ? 'Pacto is planning it…' : 'The plan names no object it writes yet.'}</p>{/if}
        {@const ch = changeOf(selN)}{#if ch.length}<Cli s="pacto block plan {ch[0].kind}/{ch[0].name} --set '{JSON.stringify(ch[0].edit ?? ch[0].start ?? {})}'" mcp="pacto_block_plan {JSON.stringify(ch[0])}" />{/if}
      {:else}
        <p data-cb-live>{#if selN.pub}{liveOf(selN) ? `${selN.name}: ${liveOf(selN)} in ${env}` : `${selN.name} is published; nothing runs it in ${env} yet.`}{:else}A draft: nothing runs until you publish.{/if}</p>
      {/if}
    {:else}
      <h2 class="h4">The plan <span class="more">{plural(sentences.length, 'change')}</span></h2>
      {#if sentences.length}<ol class="rows">{#each sentences as s, i (i)}<li><span class="t1">{s.text}</span></li>{/each}</ol>{:else}<p class="more">Nothing yet. Select a block to tune it.</p>{/if}
      {#if probe.errs.length}<ul class="rows" role="alert">{#each probe.errs as r (r.code + r.message)}<li><b class="mono">{r.code}</b> {r.message}</li>{/each}</ul>{/if}
    {/if}
  </aside>{/if}
</div>
{/if}
</div>
