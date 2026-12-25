// Delivery's page logic (#600, phase M8): the helpers for the live map, verbatim where they only read the model.
// The model itself (environments, ladders, gates, changes) is the data layer's (data/api/delivery.ts).
import type { Rung, Tok, Target, Ladder, Gate } from '../../data/api/delivery.ts';
import { withQ, localStamp, envHref } from '../../kit/kit.ts';
import { pathOf } from '../../ui.svelte.ts';
import { toYaml, slugName, type DlvModel } from '../../data/delivery.ts';
import { verifiedOn } from '../../data/facts.ts';
import { AFTER_RELEASE, proposedGate } from '../../data/verdict.ts';
import { fact } from '../../data/fact.svelte.ts';
import type { CodeSpec } from '../../ui.svelte.ts';
import { Occupancy, overlapArea, type Rect } from '../../../lib/collide.ts';

// passed: per environment, the changes History lists as verified into it on the map's day
export type MapX = { rungs: Rung[]; ladders: Ladder[]; toks: Tok[]; flat: boolean; passed?: Record<string, number>; gateHolds?: Record<string, number | 'unknown'> };
export const passedOn = (h: { env: string; outcome: string; at: string }[], asOf: string): Record<string, number> => verifiedOn(h, localStamp(asOf).slice(0, 10));

// a target's glyph by its state
export const ENV_G: Record<string, [string, string]> = { current: ['ok', '✓'], rolling: ['run', '→'], held: ['warn', '▲'], unknown: ['unknown', '?'], running: ['run', '→'], passed: ['ok', '✓'], expired: ['warn', '▲'] };
// a change's glyph by its state
export const TKG: Record<string, [string, string]> = { waiting: ['wait', '⧗'], running: ['run', '→'], moving: ['run', '→'], passed: ['ok', '✓'] };
// a screen with no hover (touch) is never told to hover (R9-39): it selects for details
// R10-36: read when the line is drawn, and only a screen that can hover is told to (an unknown screen selects)
export const pv0 = () => (typeof matchMedia === 'function' && matchMedia('(hover: hover)').matches
  ? 'Hover a chip, gate or environment for a preview; select it for details.'
  : 'Select a chip, gate or environment for its details.');

// a target's state in the lexicon's words: a change held at a gate reads waiting (kit/vocab.ts)
const ST_WORD: Record<string, string> = { held: 'waiting' };
export const envSummary = (envs: { st: string }[]) => { const c: Record<string, number> = {}; envs.forEach((e) => (c[e.st] = (c[e.st] || 0) + 1)); return Object.entries(c).sort((a, b) => b[1] - a[1]).map(([k, n]) => `${n} ${ST_WORD[k] ?? k}`).join(', '); };

// the reason a held change shows on its chip, in one or two words
export const shortWhy = (t: Pick<Tok, 'why'>) => { const w = t.why || ''; const m = w.match(/readiness (\d+)/); if (m) return `readiness ${m[1]}`; if (/breaks/.test(w)) return 'breaks consumers'; if (/^paused/i.test(w)) return 'paused'; if (/frozen/i.test(w)) return 'frozen'; if (/^refused/.test(w)) return 'refused'; if (/rolled back/.test(w)) return 'rolled back'; if (/rejected by you/.test(w)) return 'rejected by you'; if (/expired/.test(w)) return 'expired'; return w.split(/[:·]/)[0].trim().slice(0, 18); };

// Where the ladders, environments and gates are edited (#600 M16 phase 8): Delivery only reads them
export const PATH_HREF = '#/build/path';
// movesOn: what a stopped change on the map waits for, in one sentence, and the one link that moves it on. A frozen Stage
// says who froze it and offers Unfreeze (on its Stage page); a failing readiness check says the score it needs.
export function movesOn(t: Pick<Tok, 'key' | 'why' | 'href' | 'svc' | 'drill'>): { text: string; act?: [label: string, href: string] } {
  const w = t.why.replace(/^(waits|failed): /, '');
  const cap = (x: string) => x[0].toUpperCase() + x.slice(1);
  if (t.key.startsWith('frozen:')) return { text: cap(w), act: ['Unfreeze', `${t.href}?op=resume`] };
  const m = w.match(/readiness (\d+) below (\d+)/);
  const fix = t.drill ? withQ(pathOf(), { drill: t.drill, dp: '' }) : `#/services/${encodeURIComponent(t.svc)}`;
  if (m) return { text: `Moves on when readiness reaches ${m[2]} (now ${m[1]} of ${m[2]})`, act: ['Why waiting?', fix] };
  if (t.key.startsWith('paused:')) return { text: 'Moves on when Pacto in its cluster reports again' };
  if (/^rejected by you/.test(t.why)) return { text: cap(t.why) };
  return { text: `Moves on when this is fixed: ${w}`, act: ['Open', t.href] };
}

// the gates on the step from `from` into r: the ladder's own when one is asked, else the first ladder's with that step
export function edgeGate(L: MapX, r: Rung, from: string, lad?: Ladder | null): Gate[] {
  const k = `${from}>${r.id}`;
  return (lad?.gates[k] ?? L.ladders.find((l) => l.gates[k])?.gates[k]) ?? [];
}
// a station's drawn height on the live map: its target groups (up to four rows of ten), its changes and, for a first
// station, its gate row (a layout estimate, no figure)
export function stationHeight(r: Rung, changes: number, gated: boolean): number {
  const g = new Map<string, number>(); r.envs.forEach((e) => g.set(e.group, (g.get(e.group) || 0) + 1));
  const rows = [...g.values()].sort((x, y) => y - x).slice(0, 4).reduce((n, c) => n + Math.ceil(c / 10), 0);
  return 80 + rows * 20 + changes * 50 + (gated && !r.ups.length ? 34 : 0);
}
// every gate into r, one per type, over every step into it
export function gatesOf(L: MapX, r: Rung): Gate[] {
  const seen = new Map<string, Gate>();
  for (const u of r.ups) for (const g of edgeGate(L, r, u)) if (!seen.has(g.type)) seen.set(g.type, g);
  return [...seen.values()];
}

// The environment graph's layers: an environment's depth is one more than its deepest upstream (a cycle stops at 0).
export function lgLayers(rungs: Rung[]): Record<string, number> {
  const lay: Record<string, number> = {}; const by = new Map(rungs.map((r) => [r.id, r]));
  const go = (id: string, seen = new Set<string>()): number => { if (id in lay) return lay[id]; if (seen.has(id)) return 0; seen.add(id); const r = by.get(id); const v = r && r.ups.length ? 1 + Math.max(...r.ups.map((u) => go(u, seen))) : 0; lay[id] = v; return v; };
  rungs.forEach((r) => go(r.id)); return lay;
}
// one column per depth, each ordered by its upstreams' positions so branches and merges do not cross
export function lgCols(rungs: Rung[]): number[][] {
  const lay = lgLayers(rungs); const cols: number[][] = []; rungs.forEach((r, i) => (cols[lay[r.id]] ||= []).push(i)); const pos: Record<string, number> = {};
  cols.forEach((c, li) => { const bary = (i: number) => { const u = rungs[i].ups; return u.length ? u.reduce((a, x) => a + (pos[x] ?? 0), 0) / u.length : 0; }; if (li) c.sort((a, b) => bary(a) - bary(b)); c.forEach((i, j) => (pos[rungs[i].id] = j)); });
  return cols.filter(Boolean);
}

export const dlvTabs: [string, string, null, string][] = [['Now', '#/delivery', null, 'inbox'], ['History', '#/delivery/history', null, 'history'], ['Published', '#/delivery/published', null, 'published']];
// Where Delivery groups an environment's targets: '' is not grouped (the default), 'place' by cluster
// or namespace, 'label:<key>' by that cluster label; only this browser's view.
export const TG_KEY = 'pacto-tgroup';
export const tgPref = () => { try { return localStorage.getItem(TG_KEY) ?? ''; } catch { return ''; } };
// a ladder's and an environment's one address: the Delivery map zoomed on it, which opens its panel (#600 M15l)
export const ladderHref = (id: string) => withQ('#/delivery', { focus: 'ladder:' + id });
export { envHref };
// grouped as the reader chose: by where each runs (cluster or namespace), by a cluster label (a
// target whose labels Pacto did not read groups under unknown, never under a guessed value), or in one group
export const targetGroups = (ts: Target[]) => {
  const p = tgPref(); if (p === '') return [['not grouped', ts]] as [string, Target[]][];
  const k = p.startsWith('label:') ? p.slice(6) : '';
  const of = (e: Target) => (k ? `${k} ${e.labels ? e.labels[k] ?? 'none' : 'unknown'}` : e.group);
  const groups = new Map<string, Target[]>(); ts.forEach((e) => { const g = of(e); (groups.get(g) || groups.set(g, []).get(g)!).push(e); }); return [...groups];
};

// flipFirst/flipPlay: when the live poll moves a change, its chip glides from where it was (never under
// reduced motion). First is read before the update lands, play after.
const RM = () => typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
// A chip glides only when it changed station: one that merely reflows inside its station (a neighbour came or went, the map
// laid out again) jumps, so a 1.1 s glide never draws it over the chips beside it.
const stationOf = (el: Element) => el.closest<HTMLElement>('.mt-st[data-mh]')?.dataset.mh?.split('|')[0] ?? el.closest<HTMLElement>('[data-env]')?.dataset.env ?? '';
// A change drawn at two stations (one waiting at the gates into both) is one id at both: it glides only to a station it was at
// nowhere before.
type Flip = Map<string, { r: DOMRect; at: string[] }>;
export const flipFirst = (): Flip => { const m: Flip = new Map(); document.querySelectorAll<HTMLElement>('#app [data-tok]').forEach((el) => { const k = el.dataset.tok!; const f = m.get(k); if (f) f.at.push(stationOf(el)); else m.set(k, { r: el.getBoundingClientRect(), at: [stationOf(el)] }); }); return m; };
export const flipPlay = (m: Flip | null) => { if (RM() || !m) return; document.querySelectorAll<HTMLElement>('#app [data-tok]').forEach((el) => { const f = m.get(el.dataset.tok!); if (!f || f.at.includes(stationOf(el)) || typeof el.animate !== 'function') return; const a = f.r; const b = el.getBoundingClientRect(); const dx = a.left - b.left, dy = a.top - b.top; if (Math.abs(dx) + Math.abs(dy) < 2) return; el.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], { duration: 1100, easing: 'cubic-bezier(.3,.7,.25,1)' }); }); };
// lmTick on the real poll: every poll that lands re-reads the model and the map redraws in place. Call it
// before the update lands; the function it returns, after it, glides each moved chip from where it was.
export const lmTick = () => { const first = flipFirst(); return () => flipPlay(first); };

// R11-03: how many gates a ladder step holds is the served step.gates of that step (pkg/facts: the one evaluation the
// ladder, the decision page, Delivery and Code read), never a count of the gate chips drawn. stepObject names the step
// as the platform map does: <ladder>/<from>><to>, each by its slug; a and b are rung ids.
// gateTypes: the gate types on the way in a step's chips name, each once (never a draft's proposed gate, never one judged
// after release); a list in words, never a figure
export const gateTypes = (gs: readonly { type: string; state?: string }[]) => [...new Set(gs.filter((g) => !AFTER_RELEASE.includes(g.type) && !proposedGate(g)).map((g) => g.type))];
// segObject is the step alone, <from>><to>, the object of step.allGates (the gates on it over every ladder that takes it).
export const segObject = (a: string, b: string, rungs: readonly { id: string; name: string }[]) => {
  const n = (id: string) => slugName(rungs.find((r) => r.id === id)?.name ?? id);
  return `${n(a)}>${n(b)}`;
};
export const stepObject = (l: { name: string }, a: string, b: string, rungs: readonly { id: string; name: string }[]) => `${slugName(l.name)}/${segObject(a, b, rungs)}`;
export const stepFact = (l: { name: string }, a: string, b: string, rungs: readonly { id: string; name: string }[]) => fact('step.gates', { object: stepObject(l, a, b, rungs) });

// The Code view on Delivery: the environment graph and its ladders as the environments read answers them, with each
// step's gates and where the order was read from. Read, never written here: the ladder itself lives where its source says.
export function ladderCode(M: Pick<DlvModel, 'rungs' | 'ladders' | 'asOf'> & Partial<Pick<DlvModel, 'decl' | 'toks' | 'seed'>>): CodeSpec {
  const doc = {
    environments: M.rungs.map((r) => ({ name: r.name, upstreams: r.ups, provenance: r.source, source: r.prov })),
    // each step's gate types once, never a draft's proposed gate: the panel and Code read one list
    ladders: M.ladders.map((l) => ({ name: l.name, path: l.path, provenance: l.provenance, source: l.source, gates: Object.fromEntries(Object.entries(l.gates).map(([k, g]) => [k.replaceAll('>', ' -> '), [...new Set(g.filter((x) => !proposedGate(x)).map((x) => x.type))]] as const).filter(([, g]) => g.length)) })),
  };
  // a ladder the chart declares (delivery.environments.ladder) is published in the installation's signed settings declaration:
  // pull it from there; a ladder the Stages' upstream links declare has no artifact of its own, so the read is the source
  const at = M.decl && M.ladders.some((l) => /^the chart values? /.test(l.source)) ? M.decl.indexOf('@') : -1;
  const ref = at > 0 ? `oci://${M.decl!.slice(0, at)}` : 'the delivery environments read (/api/delivery/environments)';
  // the change at the head of the map, as the delivery reads answer it (the Code: delivery lists the ladder beside
  // the Promotion that moves along it); every operation is read in full with pacto delivery get
  const t = (M.toks ?? []).find((x) => x.ver && x.name && !/^(frozen|paused|blocked):/.test(x.key));
  const env = t ? M.rungs[t.k]?.name ?? '' : '';
  const promo = t ? [{ name: `promotion-${t.svc}-${t.ver}.yaml`, kind: 'Promotion, as read', text: `# ${t.svc} ${t.ver} on the map, as of ${M.asOf}; pacto delivery get ${t.name} -n ${t.ns} reads the whole Operation\n${toYaml({ service: t.svc, version: t.ver, environment: env || undefined, state: t.st, why: t.why, operation: `${t.ns}/${t.name}` }).trimStart()}`, nodiff: true }] : [];
  // nobody published a platform map yet: the seed the installation settings give is the first declaration to sign
  const seed = M.seed ? [{ name: 'platform-map.yaml', kind: 'The seed, not published yet', text: `# Nobody published a platform map yet: this is the one the installation settings' ladder seeds.\n# Publish it as yourself: pacto block publish ladder/platform-map --values platform-map.yaml prints its plan, then signs it\n${toYaml(M.seed).trimStart()}`, nodiff: true }] : [];
  return { title: 'delivery', read: true, ref, ...(at > 0 ? { digest: M.decl!.slice(at + 1) } : {}), cmd: 'pacto delivery status', mcp: 'pacto_delivery_environments', files: [{ name: 'ladder.yaml', kind: 'The environments and ladders, as read', text: `# The environments and ladders as Pacto read them, as of ${M.asOf}${at > 0 ? `\n# the chart's ladder is published in ${ref}@${M.decl!.slice(at + 1)}` : ''}\n${toYaml(doc).trimStart()}`, nodiff: true }, ...seed, ...promo] };
}

// ── The metro map: environments are stations drawn once, each ladder a
// coloured line with its own dash, the gates markers on the segments, the same legend, semantic zoom and list fallback.
export type MetroG = { rungs: { id: string; name: string }[]; lads: { id: string; name: string; path: string[] }[] };
export type MFocus = { raw: string; a: string; b?: string; env: string | null; ladder: string | null; gate: string | null } | null;
export const LINE_DASH = ['', '10 5', '2 4', '12 4 2 4', '6 3', '1 3'];
// mFocus/mFHref/mUp: ?focus=env:<id> or ladder:<id>, one level deeper after a slash
// the zoom inside an environment is /gate:…; an environment's own name may hold a slash (edge-cluster/staging)
export const mFocus = (f: string): MFocus => { if (!f) return null; const i = f.indexOf('/gate:'); const a = i < 0 ? f : f.slice(0, i), b = i < 0 ? undefined : f.slice(i + 1); return { raw: f, a, b, env: a.startsWith('env:') ? a.slice(4) : null, ladder: a.startsWith('ladder:') ? a.slice(7) : null, gate: b?.startsWith('gate:') ? b.slice(5) : null }; };
export const mFHref = (f: string | null) => withQ(pathOf(), { focus: f || '' });
export const mUp = (F: MFocus) => (!F ? null : F.b ? F.a : '');
// closing a zoom goes one level up, replacing the address so Back leaves the page; a gate opened straight from the map
// closes back to the map, since the reader never opened the environment above it
let direct = '';
const focusIn = (u: string) => new URLSearchParams(new URL(u).hash.split('?')[1] ?? '').get('focus') ?? '';
if (typeof addEventListener === 'function') addEventListener('hashchange', (e) => { const o = focusIn(e.oldURL), n = focusIn(e.newURL); direct = n.includes('/gate:') && !o ? n : n === direct ? direct : ''; });
export const mZoomOut = (F: MFocus) => { localStorage.setItem('pacto-zoom-hint', '1'); location.replace(mFHref(F && F.raw === direct ? '' : mUp(F))); };
// stations by depth over every ladder's edges, one column per depth
export function mLayout(G: MetroG) {
  const edges = G.lads.flatMap((l) => l.path.slice(1).map((b, i) => [l.path[i], b])); const depth: Record<string, number> = {};
  const dOf = (id: string, seen = new Set<string>()): number => { if (depth[id] != null) return depth[id]; if (seen.has(id)) return 0; seen.add(id); const ups = edges.filter(([, b]) => b === id).map(([a]) => a); depth[id] = ups.length ? 1 + Math.max(...ups.map((u) => dOf(u, new Set(seen)))) : 0; return depth[id]; };
  G.rungs.forEach((r) => dOf(r.id)); const cols: string[][] = []; G.rungs.forEach((r) => (cols[depth[r.id]] ||= []).push(r.id)); const C = cols.filter(Boolean); const pos: Record<string, { c: number; r: number }> = {}; C.forEach((col, c) => col.forEach((id, r) => (pos[id] = { c, r })));
  return { cols: C, pos, rows: Math.max(1, ...C.map((x) => x.length)) };
}
// a marker sits in the last gap before its destination, on the curve
export function mkPos(x1: number, x2: number, y1: number, y2: number, half: number) {
  const xt = x2 - x1 > 2.5 * half ? x2 - half : (x1 + x2) / 2; const xm = (x1 + x2) / 2; let lo = 0, hi = 1, t = 0.5;
  for (let i = 0; i < 24; i++) { t = (lo + hi) / 2; const x = (1 - t) ** 3 * x1 + 3 * (1 - t) * t * xm + t ** 3 * x2; if (x < xt) lo = t; else hi = t; }
  return { x: xt, y: (1 - t) ** 3 * y1 + 3 * (1 - t) ** 2 * t * y1 + 3 * (1 - t) * t ** 2 * y2 + t ** 3 * y2 };
}
// rows are laid out from estimates; every layout pass measures the stations into the map's own heights (H) and says whether
// one differs, so the map lays its rows out again
export function mtFit(root: ParentNode, H: Record<string, number>) { let grew = false; for (const el of root.querySelectorAll<HTMLElement>('.mt-map .mt-st[data-mh]')) { if (!el.checkVisibility?.()) continue; const [k, h] = el.dataset.mh!.split('|'); if (Math.abs(el.offsetHeight - +h) > 6) { H[k] = el.offsetHeight; grew = true; } } return grew; }
// After paint every gate marker is placed ON its own ladder's segment: the first point, walking back from the destination,
// where it clears the stations and the markers already placed; two gate stacks never overlap. A step whose ladders' markers
// do not all fit folds into its one step chip (chunking: its ladders listed inside), and the map is placed again.
export const MT_GFIT = 2; // a ladder shows up to two gate icons on a step; more fold into one chip
const MK_PREF = [0.78, 0.82, 0.74, 0.86, 0.7, 0.9].concat(Array.from({ length: 64 }, (_, i) => 0.67 - i * 0.01), [0.93, 0.96]);
// One gate marker of a metro map: the step it sits on (edge; a marker with none never folds), its size, its segment's
// length (shorter segments place first) and where along its segment it may sit (at: a fraction of the segment to a screen
// point). A step chip (chip) shows only when its step folds; a marker shows only while its step does not.
export type MarkerIn = { edge?: string; chip?: boolean; w: number; h: number; len: number; at: (f: number) => [number, number] };
// placeMarkers is the gate layout every metro map draws (pure: the boxes of the stations and the markers, no DOM). Each
// shown marker takes the first point, walking back from its destination, where it clears the stations and the markers
// already placed, else the point that overlaps least; a step whose markers cannot all clear folds into its chip, and
// every marker is placed again. Returns each marker's centre (null when it is not shown) and the folded steps.
export function placeMarkers(stations: Rect[], ms: MarkerIn[], pad = 2): { pos: ([number, number] | null)[]; folded: Set<string> } {
  const S = stations.map(([l, t, r, b]): Rect => [l - pad, t - pad, r + pad, b + pad]);
  const chips = new Set(ms.filter((m) => m.chip && m.edge).map((m) => m.edge!));
  const folded = new Set<string>();
  const shown = (m: MarkerIn) => (m.chip ? !!m.edge && folded.has(m.edge) : !m.edge || !folded.has(m.edge));
  const order = ms.map((m, i) => i).sort((a, b) => ms[a].len - ms[b].len);
  const place = () => {
    const pos: ([number, number] | null)[] = ms.map(() => null); const placed = new Occupancy(); const bad = new Set<string>();
    for (const i of order) {
      const m = ms[i]; if (!shown(m)) continue;
      let best: { cost: number; pt: [number, number]; R: Rect } | null = null;
      for (const f of MK_PREF) {
        const pt = m.at(f), R: Rect = [pt[0] - m.w / 2 - pad, pt[1] - m.h / 2 - pad, pt[0] + m.w / 2 + pad, pt[1] + m.h / 2 + pad];
        const cost = S.reduce((a, x) => a + overlapArea(R, x), 0) * 40 + placed.area(R) * 1000;
        if (!best || cost < best.cost) best = { cost, pt, R };
        if (cost === 0) break;
      }
      if (!best) continue;
      if (best.cost > 0 && m.edge) bad.add(m.edge);
      placed.add(best.R); pos[i] = best.pt;
    }
    return { pos, bad };
  };
  let r = place();
  for (let i = 0; r.bad.size && i < 4; i++) {
    const go = [...r.bad].filter((e) => chips.has(e) && !folded.has(e)); if (!go.length) break;
    go.forEach((e) => folded.add(e)); r = place();
  }
  return { pos: r.pos, folded };
}
// mtPlace draws placeMarkers on every metro map after paint: it reads the stations' and markers' boxes and segments and
// writes where each marker sits and which step chips show.
export function mtPlace(root: ParentNode = document) {
  for (const map of root.querySelectorAll<HTMLElement>('.mt-map')) {
    if (map.classList.contains('z') || !map.checkVisibility?.()) continue;
    const MR = map.getBoundingClientRect();
    const box = (e: Element): Rect => { const r = e.getBoundingClientRect(); return [r.left, r.top, r.right, r.bottom]; };
    const segOf = (m: HTMLElement) => { const [lad, sg] = m.dataset.mseg!.split('|'); return map.querySelector<SVGPathElement>(`.mt-l[data-mhl="${CSS.escape(lad)}"] path.mt-p[data-seg="${CSS.escape(sg)}"]`); };
    // every step starts unfolded: its chip hidden, its markers shown; a marker hidden for another reason stays out
    for (const c of map.querySelectorAll<HTMLElement>('.mt-sfold')) map.querySelectorAll<HTMLElement>(`[data-edge="${CSS.escape(c.dataset.sfold!)}"][data-mseg]`).forEach((m) => { m.hidden = m.classList.contains('mt-sfold'); });
    const els = [...map.querySelectorAll<HTMLElement>('[data-mseg]')].filter((m) => m.classList.contains('mt-sfold') || !m.hidden);
    const ins = els.flatMap((m) => {
      const path = segOf(m), ctm = path?.getScreenCTM?.(); if (!path || !ctm) return [];
      const L = path.getTotalLength();
      const at = (f: number): [number, number] => { const p = path.getPointAtLength(L * f).matrixTransform(ctm); return [p.x, p.y]; };
      return [{ el: m, in: { edge: m.dataset.edge, chip: m.classList.contains('mt-sfold'), w: m.offsetWidth, h: m.offsetHeight, len: L, at } }];
    });
    // a hidden chip measures nothing: measure it shown (placeMarkers decides whether it stays)
    for (const x of ins) if (x.in.chip) { x.el.hidden = false; x.in.w = x.el.offsetWidth; x.in.h = x.el.offsetHeight; }
    const { pos } = placeMarkers([...map.querySelectorAll('.mt-st')].map(box), ins.map((x) => x.in));
    ins.forEach((x, i) => {
      const p = pos[i];
      x.el.hidden = !p;
      if (p) { x.el.style.left = `${p[0] - MR.left}px`; x.el.style.top = `${p[1] - MR.top}px`; }
    });
  }
}
// neighbours under the zoomed card keep their shape but not their text
export function mUnder() { const c = document.querySelector('.mt-card')?.getBoundingClientRect(); if (!c) return; document.querySelectorAll('.mt-wrap.zoomed .mt-st').forEach((el) => { const r = el.getBoundingClientRect(); el.classList.toggle('under', !(r.right < c.left || r.left > c.right || r.bottom < c.top || r.top > c.bottom)); }); }
// the services a ladder takes, in words: the read names how many follow it, not the rule
// where the ladders were read from, in words: a chart value's path stays in the tooltip, never in the line
export const ladSrc = (src: string) => (/^the chart values? /.test(src) ? 'declared in the installation settings' : src);

// targetWhy: why a target runs this environment, from the placement the read gives it: a placement rule, the
// Stage a person or Pacto wrote, the GitOps source already applying it, or an inference from names. null when the read
// gives no placement (unknown, never guessed).
const DECIDED: Record<string, string> = {
  policy: 'a placement rule (placement decides targets, not the ladder)', 'stage-block': 'the Stage block that places it', 'hand-written': 'a Stage a person wrote, which places nothing until a Stage block adopts it',
  pacto: 'the Stage Pacto created for it from the installation ladder', 'gitops-source': 'the GitOps source that already applies it',
  'inferred-from': 'Pacto inferred it from what runs there; a person confirms or refuses it in its Confirm placement decision', 'environment-name': 'Pacto inferred it from the namespace named after the environment; a person confirms or refuses it in its Confirm placement decision',
};
export function targetWhy(t: Target): { kind: string; text: string; by: string; confirmed: string } | null {
  const p = t.place; if (!p) return null;
  const kind = p.source === 'policy' ? 'placement' : /inferred|environment-name/.test(p.source) || p.provenance === 'inferred' ? 'namespace' : 'declared';
  return { kind, text: p.evidence || `${p.provenance}: ${p.source || 'source unknown'}`, by: DECIDED[p.source] ?? `${p.provenance} placement`, confirmed: p.confirmedBy };
}
// ladderOf: the ladder a service follows on the map, the one its changes move along as the read places them.
export const ladderOf = (svc: string, X: Pick<MapX, 'toks' | 'ladders'>) => { const id = X.toks.find((t) => t.svc === svc && t.lad)?.lad; return X.ladders.find((l) => l.id === id) ?? null; };

// Where a service runs, as Delivery's map draws it (delivery-25): every environment a Stage runs any of its versions in,
// newest first; an environment that runs an older version names it, so Published never says "not running" beside a map
// that shows the service in production.
type PubV = { version?: string; stages?: { environment: string; running: boolean }[] | null };
export const whereRuns = (vs: PubV[]): string[] => [...new Set(vs.flatMap((v, i) => (v.stages ?? []).filter((x) => x.running).map((x) => (i ? `${x.environment} (${v.version || 'older'})` : x.environment))))];
