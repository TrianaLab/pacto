/**
 * Draws the fleet map on a 2D canvas.
 *
 * Groups level: one neutral bubble per group with its match ring, attention
 * pills and a centred label, and one thin, low-contrast ribbon per group pair
 * split by how declared and observed agree. Services level: the bubbles fade
 * to containers and each service is a dot, neutral unless it needs attention.
 * Names level: each service that has room is named with its version, worst
 * first; a name that does not fit is omitted, never squeezed. Details level:
 * a card per service with its owner, interfaces, what Pacto knows of it and
 * its worst attention item. The levels crossfade over their thresholds.
 * Inside a group, dependencies are drawn from the Names level on, or for the
 * service under the pointer, each in the line style of its match state.
 * Colour never stands alone: a ring is solid for its matched share and dashed
 * for the rest, a pill carries a glyph and a count, an error dot a double
 * ring, a warning a single ring, every match state a line style (LEGEND).
 *
 * Every drawn label is recorded with its rectangle and font size, so a
 * browser test can check that none overlap, cross the edge or shrink below
 * the smallest type step.
 */
import { wordOf, rankOf } from '../../app/data/states.ts';
import { plural, pluralOf, formatCount } from '../format';
import { attentionCategoryLabel } from '../entityLabels';
import { edgeVisible, groupCount, isSpecial, ribbonCount, type Lens, type MapEdge, type MapGroup, type MapNode, type MapRibbon, type Visibility, nodeVisibility } from './lens';
import { edgeEmphasis, groupEmphasis, groupModeLine, nodeEmphasis, ribbonEmphasis, type GapKind, type Mode } from './modes';
import { L1, L2, L3, NODE_R, gapOf, smooth, toScreen, toWorld, type View } from './view';
import { Occupancy, type Rect } from '../collide.ts';
import { themeNow, token } from '../theme.ts';

/** Every node of one group read so far, in sunflower order, and the edges between them. */
export interface GroupPage {
  group: string;
  nodes: MapNode[];
  edges: MapEdge[];
}

export interface Palette {
  bg: string; raised: string; border: string; borderStrong: string;
  text: string; text2: string; text3: string;
  ok: string; warn: string; err: string; info: string; neutral: string; accent: string; errBg: string;
  sans: string; display: string; dark: boolean;
}

/** readPalette reads the design tokens the canvas draws with, at paint time (theme.ts): never keep its result. */
export function readPalette(el: Element = document.documentElement): Palette {
  const g = (n: string) => token(n, el);
  return {
    bg: g('--c-surface'), raised: g('--c-surface-raised'), border: g('--c-border'), borderStrong: g('--c-text-3'),
    text: g('--c-text'), text2: g('--c-text-2'), text3: g('--c-text-3'),
    ok: g('--c-ok'), warn: g('--c-warn'), err: g('--c-err'), info: g('--c-info'), neutral: g('--c-neutral'),
    accent: g('--c-accent'), errBg: g('--c-err-border'),
    sans: g('--font-sans') || 'sans-serif', display: g('--font-display') || 'serif',
    dark: themeNow() === 'dark',
  };
}

/** A node placed in the world: its group's centre plus its offset, and what the lens makes of it. */
export interface PlacedNode {
  node: MapNode;
  group: MapGroup;
  x: number;
  y: number;
  vis: Visibility;
}

/** placeNodes puts a group page's nodes in the world. The lens decides visibility only. */
export function placeNodes(group: MapGroup, page: GroupPage, lens: Lens): PlacedNode[] {
  return page.nodes.map((node) => ({ node, group, x: group.x + node.x, y: group.y + node.y, vis: nodeVisibility(node, lens) }));
}

/** A dependency inside a group, between two placed nodes. */
export interface PlacedEdge { edge: MapEdge; a: PlacedNode; b: PlacedNode }

/** placeEdges joins a group page's edges to its placed nodes (an edge names nodes by position in the group). */
export function placeEdges(page: GroupPage, nodes: readonly PlacedNode[]): PlacedEdge[] {
  const out: PlacedEdge[] = [];
  for (const edge of page.edges) {
    const a = nodes[edge.from], b = nodes[edge.to];
    if (a && b) out.push({ edge, a, b });
  }
  return out;
}

export type { Rect } from '../collide.ts';
type Box = { left: number; top: number; right: number; bottom: number; width: number };
/**
 * reservedRect: the canvas area a HUD element keeps free of names (6px around it). R11-23 (RC39): the crumbs and level row
 * (band) reserve their whole band across the canvas, so no name sits in their row, beside them or under them.
 */
export const reservedRect = (r: Box, c: Box, band: boolean): Rect => (band ? [0, r.top - c.top - 6, c.width, r.bottom - c.top + 6] : [r.left - c.left - 6, r.top - c.top - 6, r.right - c.left + 6, r.bottom - c.top + 6]);

/** One drawn label: its text, rectangle in CSS pixels and font size in pixels. */
export interface DrawnLabel { text: string; x: number; y: number; w: number; h: number; size: number; font: string }

export interface Scene {
  groups: readonly MapGroup[];
  ribbons: readonly MapRibbon[];
  nodes: readonly PlacedNode[];
  view: View;
  w: number;
  h: number;
  dpr: number;
  palette: Palette;
  lens: Lens;
  groupBy: string;
  /** Dependencies inside the groups in view. */
  edges?: readonly PlacedEdge[];
  /** The emphasis mode: what it does not emphasise stays as grey context. */
  mode?: Mode;
  /** The environment picked: services not running there are grey context. */
  environment?: string;
  hoverGroup?: string | null;
  /** R17-01 (rule 7): a group's whole population, served, when the page's Showing draws only part of it (a domain's services
   *  under a team): its count then says "29 of 32 services shown", never 29 beside the domain page's 32. */
  of?: Readonly<Record<string, number>>;
  /** The service under the pointer: its dependencies show at every level. */
  hoverNode?: string | null;
  /** Screen areas the HUD covers: no label is drawn there. */
  reserved?: readonly Rect[];
}

export interface RenderResult { labels: DrawnLabel[]; nodes: number; ribbons: number; edges: number }

/** The smallest text the map draws, in px: above the 12.19px floor of the type ramp. */
export const MIN_FONT = 13;

/**
 * Line dash per match state: matched solid, expected-only dashed, observed-only
 * dotted, insufficient fine dots; a call across environments dash-dotted.
 */
export const EDGE_DASH = { matched: [] as number[], expectedOnly: [5, 4], observedOnly: [1.5, 3], insufficient: [1, 2], crossEnvironment: [8, 3, 2, 3] };
/** Ring dash per kind of service drawn hollow (an external system's ring is solid). */
export const NODE_DASH = { inferred: [2, 2], expectedOnly: [4, 2], insufficient: [1, 3] };

/** Glyphs that carry severity beside colour, the server's (pkg/facts States severity.glyph, RC06). */
export const severityGlyph = (s: string) => wordOf('severity.glyph', s);

type RGB = [number, number, number];
/** rgbOf reads a colour token: '#rgb', '#rrggbb' or 'rgb(r, g, b)'; null for any other form. */
function rgbOf(c: string): RGB | null {
  const h = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(c.trim());
  if (h) {
    const x = h[1].length === 3 ? h[1].replace(/./g, (d) => d + d) : h[1];
    return [0, 2, 4].map((i) => parseInt(x.slice(i, i + 2), 16)) as RGB;
  }
  const m = /^rgba?\(\s*(\d+)[\s,]+(\d+)[\s,]+(\d+)/i.exec(c.trim());
  return m ? [Number(m[1]), Number(m[2]), Number(m[3])] : null;
}
const lum = (c: RGB) => c.reduce((s, v, i) => {
  const f = v / 255;
  return s + [0.2126, 0.7152, 0.0722][i] * (f <= 0.04045 ? f / 12.92 : ((f + 0.055) / 1.055) ** 2.4);
}, 0);

/** lineContrast is the contrast of colour c drawn at opacity alpha over bg; null when either cannot be read. */
export function lineContrast(c: string, bg: string, alpha = 1): number | null {
  const fc = rgbOf(c), fb = rgbOf(bg);
  if (!fc || !fb) return null;
  const a = lum(fc.map((v, i) => fb[i] + (v - fb[i]) * alpha) as RGB), b = lum(fb);
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
}

const floors = new Map<string, number>();
/**
 * edgeFloor is the least opacity at which a line of colour c over bg keeps 3:1 (UX
 * review A6: encoded lines stay readable in both themes). 0 when a colour cannot be
 * read, so the frame keeps its own opacity; 1 when the colour itself is weaker.
 */
function edgeFloor(c: string, bg: string): number {
  const k = `${c}|${bg}`;
  let f = floors.get(k);
  if (f === undefined) {
    const full = lineContrast(c, bg);
    if (full === null) f = 0;
    else if (full < 3) f = 1;
    else {
      let lo = 0, hi = 1;
      for (let i = 0; i < 14; i++) { const mid = (lo + hi) / 2; if ((lineContrast(c, bg, mid) ?? 0) >= 3) hi = mid; else lo = mid; }
      f = hi;
    }
    floors.set(k, f);
  }
  return f;
}

const widths = new Map<string, number>();
/**
 * onFontsLoaded asks for the faces the canvas draws with (a canvas never starts a web font download itself) and calls
 * redraw each time a face arrives, after it forgets every width measured in the fallback face. It returns the unsubscribe.
 */
export function onFontsLoaded(families: readonly string[], redraw: () => void): () => void {
  const f = typeof document === 'undefined' ? undefined : document.fonts;
  if (!f?.addEventListener) return () => {};
  const on = () => { widths.clear(); redraw(); };
  f.addEventListener('loadingdone', on);
  for (const fam of families) if (fam) f.load(`500 12px ${fam}`).catch(() => {});
  return () => f.removeEventListener('loadingdone', on);
}
function textW(ctx: CanvasRenderingContext2D, s: string, font: string): number {
  const k = `${font}|${s}`;
  let w = widths.get(k);
  if (w === undefined) { ctx.font = font; w = ctx.measureText(s).width; widths.set(k, w); }
  return w;
}

const wOf = (n: number) => (n ? Math.min(5, 0.6 + Math.sqrt(n) * 0.35) : 0);

/** isDim says whether a service is grey context: the mode does not emphasise it, or it does not run in the environment picked. */
const isDim = (s: Scene, p: PlacedNode): boolean =>
  !nodeEmphasis(p.node, s.mode ?? null) || (!!s.environment && p.node.inEnvironment === false);

/** render draws one frame. */
export function render(ctx: CanvasRenderingContext2D, s: Scene): RenderResult {
  const P = s.palette, { k } = s.view, g = gapOf(k);
  const labels: DrawnLabel[] = [];
  ctx.setTransform(s.dpr, 0, 0, s.dpr, 0, 0);
  ctx.globalAlpha = 1;
  ctx.fillStyle = P.bg;
  ctx.fillRect(0, 0, s.w, s.h);
  const a1 = smooth(g, L1 * 0.88, L1 * 1.12), a2 = smooth(g, L2 * 0.85, L2 * 1.15), a3 = smooth(g, L3 * 0.85, L3 * 1.1);
  const [wx0, wy0] = toWorld(s.view, -40, -40), [wx1, wy1] = toWorld(s.view, s.w + 40, s.h + 40);
  const inView = (x: number, y: number, m = 0) => x > wx0 - m && x < wx1 + m && y > wy0 - m && y < wy1 + m;
  const hg = s.hoverGroup && a1 < 0.5 ? s.hoverGroup : null;

  const ribbons = drawRibbons(ctx, s, a1, hg);
  for (const gr of s.groups) if (inView(gr.x, gr.y, gr.r)) drawBubble(ctx, s, gr, a1, hg);
  const edges = a1 > 0 ? drawEdges(ctx, s, a1, a2, inView) : 0;
  const nodes = a1 > 0 ? drawDots(ctx, s, a1, inView) : 0;

  const occ = new Occupancy(s.w, s.h);
  for (const r of s.reserved ?? []) occ.add(r);
  const halo: Halo = (txt, x, y, size, font, color, alpha, align) => {
    ctx.font = font; ctx.globalAlpha = alpha; ctx.textAlign = align; ctx.textBaseline = 'middle';
    ctx.lineJoin = 'round'; ctx.lineWidth = 3; ctx.strokeStyle = P.bg; ctx.strokeText(txt, x, y);
    ctx.fillStyle = color; ctx.fillText(txt, x, y);
    const w = textW(ctx, txt, font);
    const left = align === 'center' ? x - w / 2 : x;
    labels.push({ text: txt, x: left, y: y - size * 0.575, w, h: size * 1.15, size, font });
  };
  const shown = a1 > 0.5 ? s.nodes.filter((p) => p.vis && inView(p.x, p.y)) : [];
  const rpx = dotRadius(k);
  // A group's caption claims its room before cards, dots and names (r4 M15): a domain is never left unnamed
  const order = s.groups.filter((gr) => inView(gr.x, gr.y, gr.r)).sort((a, b) => b.services - a.services);
  if (a1 > 0) for (const gr of order) groupCaption(ctx, s, gr, a1, occ, halo);
  // Cards first: each needs room around its own service only.
  const carded = new Set<PlacedNode>();
  if (a3 > 0 && shown.length) {
    const dots = new Occupancy(Infinity, Infinity);
    for (const p of shown) { const [sx, sy] = toScreen(s.view, p.x, p.y); dots.add([sx - rpx, sy - rpx, sx + rpx, sy + rpx]); }
    for (const p of shown.filter((q) => q.vis === 1).sort(prio)) {
      if (carded.size >= MAX_CARDS) break;
      if (drawCard(ctx, s, p, occ, dots, a3, halo)) carded.add(p);
    }
  }
  // Dots claim their space next, so a label never sits on a service.
  for (const p of shown) {
    const [sx, sy] = toScreen(s.view, p.x, p.y), r0 = rpx + (isProblem(p.node) ? 3 : 1);
    occ.add([sx - r0, sy - r0, sx + r0, sy + r0]);
  }
  // An external system with managed resources no offering produced (517-S7) gets a
  // small count badge at its corner, before names take the room around it.
  if (a2 > 0) for (const p of shown) if (p.vis === 1 && p.node.external && (p.node.outsideContract ?? 0) > 0) outsideBadge(ctx, s, p, rpx, a2, occ, halo);
  if (a2 > 0) {
    let n = 0;
    for (const p of shown.filter((q) => q.vis === 1 && !carded.has(q)).sort(prio)) {
      if (n >= MAX_NAMES) break;
      if (labelNode(ctx, s, p, a2, rpx, occ, halo)) n++;
    }
  }
  for (const gr of order) {
    if (a1 < 1) groupLabel(ctx, s, gr, 1 - a1, occ, halo, s.groups.length > 40);
    if (a1 > 0.5) subLabels(ctx, s, gr, a1, occ, halo);
  }
  ctx.globalAlpha = 1;
  ctx.setLineDash([]);
  return { labels, nodes, ribbons, edges };
}

type Halo = (txt: string, x: number, y: number, size: number, font: string, color: string, alpha: number, align: CanvasTextAlign) => void;

/** At most this many cards and names a frame: the rest are omitted. */
const MAX_CARDS = 220;
const MAX_NAMES = 160;

const isProblem = (n: MapNode) => n.severity === 'error' || n.severity === 'warning';
// a label's draw order by its node's own severity (the server's worst for that node): a sort key, never a tally
// (pkg/facts States severity.rank: error 1, warning 2; a label sorts by the negated rank, an error first, a node with no
// problem last)
const sevRank = (n: MapNode) => (isProblem(n) ? 3 - rankOf('severity.rank', n.severity) : 0);

/** prio orders services for a name or a card: worst first, declared before inferred, busiest, then by key. */
function prio(a: PlacedNode, b: PlacedNode): number {
  const x = a.node, y = b.node;
  return sevRank(y) - sevRank(x) || Number(!!x.inferred) - Number(!!y.inferred)
    || ((y.in ?? 0) + (y.out ?? 0)) - ((x.in ?? 0) + (x.out ?? 0)) || (x.key < y.key ? -1 : x.key > y.key ? 1 : 0);
}

/** Past this many ribbons, ribbon dashes are drawn DASH_LOD times as long. */
const MANY_RIBBONS = 200, DASH_LOD = 3;

/** The ribbon strands of Both: field, gap kind, colour and dash. */
const STRANDS = [
  ['matched', null, 'text3', EDGE_DASH.matched],
  ['expectedOnly', 'expected-only', 'info', EDGE_DASH.expectedOnly],
  ['observedOnly', 'observed-only', 'warn', EDGE_DASH.observedOnly],
  ['insufficient', 'insufficient', 'neutral', EDGE_DASH.insufficient],
] as const satisfies readonly (readonly [keyof MapRibbon, GapKind | null, keyof Palette, number[]])[];

function drawRibbons(ctx: CanvasRenderingContext2D, s: Scene, a1: number, hg: string | null): number {
  const P = s.palette, k = s.view.k, m = s.mode ?? null;
  // Ribbons are the Groups level's edges; at the Services level they stay as faint bundles.
  const al = a1 < 1 ? 1 - a1 * 0.4 : 0.6;
  let drawn = 0;
  // Past MANY_RIBBONS the dashes are drawn DASH_LOD times as long: a dash costs the canvas a segment, and at fleet scale
  // the ribbons' fine dots were most of the Groups level's frame. Pattern and colour still tell the strands apart.
  const lod = s.ribbons.length > MANY_RIBBONS ? DASH_LOD : 1;
  const curve = (A: MapGroup, B: MapGroup, off: number, w: number, color: string, alpha: number, dash: readonly number[]) => {
    const [ax, ay] = toScreen(s.view, A.x, A.y), [bx, by] = toScreen(s.view, B.x, B.y);
    const dx = bx - ax, dy = by - ay, len = Math.hypot(dx, dy) || 1, ux = dx / len, uy = dy / len, nx = -uy, ny = ux;
    const p0x = ax + ux * (A.r * k + 6) + nx * off, p0y = ay + uy * (A.r * k + 6) + ny * off;
    const p1x = bx - ux * (B.r * k + 6) + nx * off, p1y = by - uy * (B.r * k + 6) + ny * off;
    const bend = Math.min(40, len * 0.08), cx = (p0x + p1x) / 2 + nx * bend, cy = (p0y + p1y) / 2 + ny * bend;
    // a curve wholly off screen (its ends and control point bound it) is not drawn
    if (Math.max(p0x, p1x, cx) < -w || Math.min(p0x, p1x, cx) > s.w + w || Math.max(p0y, p1y, cy) < -w || Math.min(p0y, p1y, cy) > s.h + w) return;
    ctx.beginPath();
    ctx.moveTo(p0x, p0y);
    ctx.quadraticCurveTo(cx, cy, p1x, p1y);
    // ponytail: the canvas dashes the whole path, off-screen part included; very long dashed curves draw solid.
    ctx.setLineDash(dash.length && len > Math.max(s.w, s.h) * 1.5 ? [] : dash.map((d) => d * lod));
    ctx.lineWidth = w; ctx.strokeStyle = color; ctx.globalAlpha = al * alpha;
    ctx.stroke();
  };
  const baseA = P.dark ? 0.22 : 0.3;
  const gaps = m?.kind === 'gaps' ? m.gaps : null;
  for (const r of s.ribbons) {
    // A ribbon names its groups by their position in the answer's groups.
    const A = s.groups[r.from], B = s.groups[r.to];
    const fk = A?.key, tk = B?.key;
    const n = ribbonCount(r, s.lens);
    if (!A || !B || !n) continue;
    // Every environment calls the same external systems: those ribbons wait for a hover.
    if (s.groupBy === 'environment' && B.kind === 'external' && hg !== A.key) continue;
    drawn++;
    const hot = hg !== null && (fk === hg || tk === hg);
    const dim = hg !== null && !hot;
    if (hot) { curve(A, B, 0, wOf(n), fk === hg ? P.accent : P.warn, 0.9, []); continue; }
    if (r.crossEnvironment) { curve(A, B, 0, Math.max(1.5, wOf(r.crossEnvironment)), P.err, 0.9, EDGE_DASH.crossEnvironment); continue; }
    if (m && !gaps) {
      // Problems or missing: grey context, with the problem share drawn strong.
      curve(A, B, 0, wOf(n), P.text3, 0.12, []);
      const e = ribbonEmphasis(r, m);
      if (e) curve(A, B, 0, wOf(e), P.err, 0.85, []);
      continue;
    }
    if (s.lens !== 'both') { curve(A, B, 0, wOf(n), P.text3, dim ? 0.08 : baseA, []); continue; }
    // Both: side-by-side strands by how declared and observed agree; gaps mode dims what it does not ask for.
    const strands = STRANDS.filter(([f]) => r[f]);
    const ws = strands.map(([f, gk]) => Math.max(1, wOf(Number(r[f])) * (gk ? 0.8 : 1)));
    let off = -ws.reduce((a, b) => a + b + 1.5, 0) / 2;
    strands.forEach(([, gk, tone, dash], i) => {
      off += ws[i] / 2;
      const off2 = gaps && (!gk || !gaps.has(gk));
      curve(A, B, off, ws[i], P[tone] as string, off2 || dim ? 0.08 : !gk ? baseA : gaps ? 0.85 : 0.5, dash);
      off += ws[i] / 2 + 1.5;
    });
  }
  ctx.setLineDash([]);
  ctx.globalAlpha = 1;
  return drawn;
}

function drawBubble(ctx: CanvasRenderingContext2D, s: Scene, gr: MapGroup, a1: number, hg: string | null) {
  const P = s.palette;
  const [sx, sy] = toScreen(s.view, gr.x, gr.y);
  const R = gr.r * s.view.k;
  const special = isSpecial(gr);
  const fade = a1 < 0.5 && !groupEmphasis(gr, s.mode ?? null) ? 0.5 : 1;
  ctx.beginPath();
  ctx.arc(sx, sy, R, 0, Math.PI * 2);
  ctx.globalAlpha = 1 - 0.6 * a1;
  ctx.fillStyle = special ? P.bg : P.raised;
  ctx.fill();
  ctx.globalAlpha = fade;
  ctx.lineWidth = hg === gr.key ? 2 : 1;
  ctx.strokeStyle = hg === gr.key ? P.accent : P.borderStrong;
  ctx.setLineDash(special ? [4, 4] : []);
  ctx.stroke();
  ctx.setLineDash([]);
  if (a1 >= 1 || special || R <= 10) return;
  // The match ring: dashed all round, solid over the matched share (not colour alone).
  const rr = R + 3.5;
  ctx.globalAlpha = (1 - a1) * fade;
  ctx.lineCap = 'butt';
  ctx.beginPath();
  ctx.arc(sx, sy, rr, 0, Math.PI * 2);
  ctx.strokeStyle = P.text3; ctx.setLineDash([2, 3]); ctx.lineWidth = 1.5;
  ctx.stroke();
  ctx.setLineDash([]);
  const pct = gr.match.percent;
  if (pct != null && pct > 0) {
    ctx.beginPath();
    ctx.arc(sx, sy, rr, -Math.PI / 2, -Math.PI / 2 + (Math.PI * 2 * pct) / 100);
    ctx.strokeStyle = P.text2; ctx.lineWidth = 3;
    ctx.stroke();
  }
  ctx.globalAlpha = 1;
}

/** Which stroke an edge inside a group gets. */
type EdgeBucket = 'ctx' | 'hot' | 'probE' | 'probW' | 'matched' | 'inferred' | 'expectedOnly' | 'observedOnly' | 'insufficient';
const DIFF_BUCKET: Record<string, EdgeBucket> = { matched: 'matched', 'expected-not-observed': 'expectedOnly', 'observed-not-expected': 'observedOnly', insufficient: 'insufficient' };

/**
 * drawEdges draws the dependencies inside the groups in view: from the Names
 * level on, or those of the service under the pointer. Matched solid,
 * expected-only dashed, observed-only dotted, insufficient fine dots, an
 * inferred one muted; a problem solid and loud, with a "!" mark at its middle.
 */
function drawEdges(ctx: CanvasRenderingContext2D, s: Scene, a1: number, a2: number, inView: (x: number, y: number) => boolean): number {
  const P = s.palette, m = s.mode ?? null, hot = s.hoverNode ?? null;
  const B = new Map<EdgeBucket, PlacedEdge[]>();
  let n = 0;
  for (const pe of s.edges ?? []) {
    const { a, b, edge: e } = pe;
    if (!a.vis || !b.vis || !edgeVisible(e, s.lens) || (!inView(a.x, a.y) && !inView(b.x, b.y))) continue;
    const mine = hot !== null && (a.node.key === hot || b.node.key === hot);
    if (!mine && a2 < 0.5) continue;
    const bk: EdgeBucket = mine ? 'hot'
      : !edgeEmphasis(e, m) || isDim(s, a) || isDim(s, b) ? 'ctx'
        : e.problem ? (e.problem.severity === 'error' ? 'probE' : 'probW')
          : s.lens !== 'both' ? 'matched'
            : e.inferred ? 'inferred'
              : DIFF_BUCKET[e.difference ?? 'matched'] ?? 'matched';
    const list = B.get(bk);
    if (list) list.push(pe); else B.set(bk, [pe]);
    n++;
  }
  const stroke = (bk: EdgeBucket, color: string, alpha: number, w: number, dash: readonly number[]) => {
    const list = B.get(bk);
    if (!list) return;
    ctx.globalAlpha = alpha; ctx.strokeStyle = color; ctx.lineWidth = w; ctx.setLineDash([...dash]);
    ctx.beginPath();
    for (const { a, b } of list) { const [ax, ay] = toScreen(s.view, a.x, a.y), [bx, by] = toScreen(s.view, b.x, b.y); ctx.moveTo(ax, ay); ctx.lineTo(bx, by); }
    ctx.stroke();
  };
  const quiet = hot ? 0.3 : 1;
  const base = a1 * quiet * (P.dark ? 0.12 : 0.15) * (1 + 0.5 * a2);
  const loud = m?.kind === 'gaps' ? a1 * 0.9 : a1 * quiet * (0.35 + 0.45 * a2);
  // Every line that encodes a state keeps 3:1 against the map (A6); only grey context and
  // the lines a hover quiets go below it.
  const keep = (c: string, al: number) => Math.max(al, a1 * quiet * edgeFloor(c, P.bg));
  stroke('ctx', P.text3, a1 * 0.06, 1, []);
  stroke('inferred', P.neutral, keep(P.neutral, base * 0.7), 1, EDGE_DASH.observedOnly);
  stroke('matched', P.text3, keep(P.text3, base), 1, EDGE_DASH.matched);
  stroke('insufficient', P.neutral, keep(P.neutral, m?.kind === 'gaps' ? loud : base * 0.7), 1, EDGE_DASH.insufficient);
  stroke('expectedOnly', P.info, keep(P.info, loud * 0.8), 1.1, EDGE_DASH.expectedOnly);
  stroke('observedOnly', P.warn, keep(P.warn, loud), 1.4, EDGE_DASH.observedOnly);
  stroke('probW', P.warn, keep(P.warn, loud), 1.6, []);
  stroke('probE', P.err, keep(P.err, loud), 1.6, []);
  stroke('hot', P.accent, a1, 1.75, []);
  ctx.setLineDash([]);
  // Problem marks at the Names level: a "!" at the middle of each problem edge on screen.
  if (a2 > 0.3) {
    ctx.font = `700 ${MIN_FONT}px ${P.sans}`; ctx.textAlign = 'center'; ctx.textBaseline = 'middle';
    let marks = 0;
    for (const bk of ['probE', 'probW'] as const) {
      const col = bk === 'probE' ? P.err : P.warn;
      for (const { a, b } of B.get(bk) ?? []) {
        if (marks++ >= 300) break;
        const [mx, my] = toScreen(s.view, (a.x + b.x) / 2, (a.y + b.y) / 2);
        if (mx < 0 || my < 0 || mx > s.w || my > s.h) continue;
        ctx.globalAlpha = a2;
        ctx.beginPath(); ctx.arc(mx, my, 8, 0, Math.PI * 2); ctx.fillStyle = P.bg; ctx.fill();
        ctx.lineWidth = 1.25; ctx.strokeStyle = col; ctx.stroke();
        ctx.fillStyle = col; ctx.fillText('!', mx, my + 0.5);
      }
    }
  }
  ctx.globalAlpha = 1;
  return n;
}

/** The on-screen radius of a service dot. */
export const dotRadius = (k: number): number => Math.max(1.3, Math.min(6, NODE_R * k * 0.9));

function drawDots(ctx: CanvasRenderingContext2D, s: Scene, a1: number, inView: (x: number, y: number) => boolean): number {
  const P = s.palette, rpx = dotRadius(s.view.k);
  const fills = new Map<string, PlacedNode[]>();
  const ghosts: PlacedNode[] = [], dim: PlacedNode[] = [];
  const hollow: [PlacedNode[], string, readonly number[]][] = [[[], P.neutral, NODE_DASH.inferred], [[], P.text2, []], [[], P.info, NODE_DASH.expectedOnly]];
  const errors: PlacedNode[] = [], warnings: PlacedNode[] = [], unknown: PlacedNode[] = [];
  let n = 0;
  for (const p of s.nodes) {
    if (!p.vis || !inView(p.x, p.y)) continue;
    n++;
    if (p.vis === 2) { ghosts.push(p); continue; }
    if (isDim(s, p)) { dim.push(p); continue; }
    // an external system is grey context: not judged; with no evidence read every service is Unknown, else a carrier
    // of an open advisory is drawn as an error (the rest is dimmed context above)
    if (s.mode?.kind === 'security' && !s.mode.carriers) { unknown.push(p); continue; }
    if (s.mode?.kind === 'security') { errors.push(p); const a = fills.get(P.err); if (a) a.push(p); else fills.set(P.err, [p]); continue; }
    if (p.node.inferred) { hollow[0][0].push(p); continue; }
    if (p.node.external) { hollow[1][0].push(p); continue; }
    if (s.lens === 'both' && p.node.match === 'expected-only') { hollow[2][0].push(p); continue; }
    // Only what needs attention is coloured.
    const col = p.node.severity === 'error' ? P.err : p.node.severity === 'warning' ? P.warn : P.text3;
    if (p.node.severity === 'error') errors.push(p);
    if (p.node.severity === 'warning') warnings.push(p);
    const a = fills.get(col);
    if (a) a.push(p); else fills.set(col, [p]);
  }
  const path = (list: PlacedNode[], r: number) => {
    ctx.beginPath();
    for (const p of list) {
      const [sx, sy] = toScreen(s.view, p.x, p.y);
      if (r < 2) ctx.rect(sx - r, sy - r, r * 2, r * 2);
      else { ctx.moveTo(sx + r, sy); ctx.arc(sx, sy, r, 0, Math.PI * 2); }
    }
  };
  // Grey context: what the mode or the environment picked does not emphasise.
  if (dim.length) { ctx.globalAlpha = a1 * 0.3; ctx.fillStyle = P.text3; path(dim, rpx * 0.8); ctx.fill(); }
  if (ghosts.length) {
    ctx.globalAlpha = a1 * 0.45; ctx.strokeStyle = P.neutral; ctx.lineWidth = 1;
    ctx.setLineDash(rpx > 2.5 ? NODE_DASH.insufficient : []);
    path(ghosts, rpx); ctx.stroke(); ctx.setLineDash([]);
  }
  ctx.globalAlpha = a1;
  for (const [col, list] of fills) { ctx.fillStyle = col; path(list, rpx); ctx.fill(); }
  // Inferred, external and declared-with-nothing-running services are hollow rings, each with its own dash.
  ctx.lineWidth = 1.25; ctx.fillStyle = P.bg;
  for (const [list, col, dash] of hollow) {
    if (!list.length) continue;
    ctx.beginPath();
    for (const p of list) { const [sx, sy] = toScreen(s.view, p.x, p.y); ctx.moveTo(sx + rpx, sy); ctx.arc(sx, sy, rpx, 0, Math.PI * 2); }
    ctx.strokeStyle = col;
    ctx.setLineDash(rpx > 2.5 ? [...dash] : []);
    ctx.fill(); ctx.stroke(); ctx.setLineDash([]);
  }
  // The Security lens's Unknown: a hatched disc with a dotted ring, never a clean colour.
  if (unknown.length) {
    const r = rpx + 1.5;
    path(unknown, r); ctx.fill();
    ctx.save(); ctx.clip(); ctx.strokeStyle = P.neutral; ctx.lineWidth = 1; ctx.beginPath();
    for (const p of unknown) { const [sx, sy] = toScreen(s.view, p.x, p.y); for (let k = -r * 2; k < r * 2; k += 3) { ctx.moveTo(sx + k - r, sy + r); ctx.lineTo(sx + k + r, sy - r); } }
    ctx.stroke(); ctx.restore();
    ctx.setLineDash(r > 2.5 ? [2, 2] : []); ctx.strokeStyle = P.neutral; ctx.lineWidth = 1.25; path(unknown, r); ctx.stroke(); ctx.setLineDash([]);
  }
  // An error is a double ring with a soft glow, a warning a single ring: never colour alone.
  for (const p of errors) {
    const [sx, sy] = toScreen(s.view, p.x, p.y);
    ctx.beginPath(); ctx.arc(sx, sy, rpx + 5, 0, Math.PI * 2); ctx.fillStyle = P.errBg; ctx.fill();
    ctx.lineWidth = 1.25; ctx.strokeStyle = P.err;
    ctx.beginPath(); ctx.arc(sx, sy, rpx + 2.5, 0, Math.PI * 2); ctx.stroke();
    ctx.beginPath(); ctx.arc(sx, sy, rpx + 5, 0, Math.PI * 2); ctx.stroke();
  }
  if (warnings.length) {
    ctx.lineWidth = 1.25; ctx.strokeStyle = P.warn;
    ctx.beginPath();
    for (const p of warnings) { const [sx, sy] = toScreen(s.view, p.x, p.y); ctx.moveTo(sx + rpx + 2.5, sy); ctx.arc(sx, sy, rpx + 2.5, 0, Math.PI * 2); }
    ctx.stroke();
  }
  ctx.globalAlpha = 1;
  return n;
}

/** clip shortens s with an ellipsis until it fits max pixels. */
function clip(ctx: CanvasRenderingContext2D, s: string, font: string, max: number): string {
  if (textW(ctx, s, font) <= max) return s;
  let t = s;
  while (t.length > 3 && textW(ctx, `${t}…`, font) > max) t = t.slice(0, -1);
  return `${t}…`;
}

/** Where a name with no free side moves to: rings out from the dot (px past its edge), diagonals first. */
const FAR_STEPS = [26, 48, 72, 100, 130, 165, 200];
const FAR_DIRS: readonly [number, number][] = [[1, -1], [-1, -1], [1, 1], [-1, 1], [1, 0], [-1, 0], [0, -1], [0, 1], [2, -1], [-2, -1], [2, 1], [-2, 1], [1, -2], [-1, -2], [1, 2], [-1, 2]];

/** labelNode names a service with its version beside its dot, or omits it when no side is free. */
function labelNode(ctx: CanvasRenderingContext2D, s: Scene, p: PlacedNode, alpha: number, rpx: number, occ: Occupancy, halo: Halo): boolean {
  const P = s.palette, n = p.node;
  const [sx, sy] = toScreen(s.view, p.x, p.y);
  const nf = `500 ${MIN_FONT}px ${P.sans}`, vf = `400 ${MIN_FONT}px ${P.sans}`, gf = `700 ${MIN_FONT}px ${P.sans}`;
  const glyph = n.severity === 'error' || n.severity === 'warning' ? severityGlyph(n.severity) : '';
  const name = n.label || n.name, ver = n.version ?? '';
  const wg = glyph ? textW(ctx, glyph, gf) + 4 : 0, w1 = textW(ctx, name, nf), w2 = ver ? textW(ctx, ver, vf) + 6 : 0;
  const w = wg + w1 + w2, h = 16, r0 = rpx + (glyph ? 6 : 0);
  const cands: [number, number][] = [[sx + r0 + 11, sy - h / 2], [sx - r0 - 11 - w, sy - h / 2], [sx - w / 2, sy - r0 - 7 - h], [sx - w / 2, sy + r0 + 7]];
  // A dot in a dense cluster has no free side (home-16): its name moves out along a leader line, diagonals first, so
  // a problem or an inferred service, named first, is never left unnamed while room is a few steps away.
  // ponytail: seven rings of sixteen spots (the core of a 28-service group needs the outer ones); a
  // force-directed label layout if a denser group still leaves names out
  const placeAt = (x: number, y: number) => occ.tryAdd([x - 8, y - 4, x + w + 8, y + h + 4]);
  let at = cands.find(([x, y]) => placeAt(x, y)) ?? null;
  for (const d of at ? [] : FAR_STEPS) {
    const hit = FAR_DIRS.find(([ux, uy]) => {
      const ex = sx + ux * (r0 + d), ey = sy + uy * (r0 + d);
      const x = ux > 0 ? ex + 4 : ux < 0 ? ex - 4 - w : ex - w / 2, y = uy > 0 ? ey : uy < 0 ? ey - h : ey - h / 2;
      if (!placeAt(x, y)) return false;
      const len = Math.hypot(ux, uy);
      ctx.globalAlpha = alpha * 0.7; ctx.strokeStyle = P.text3; ctx.lineWidth = 1; ctx.setLineDash([]);
      ctx.beginPath(); ctx.moveTo(sx + (ux / len) * (r0 + 1), sy + (uy / len) * (r0 + 1)); ctx.lineTo(ex, ey); ctx.stroke();
      at = [x, y];
      return true;
    });
    if (hit) break;
  }
  if (at) {
    const [x, y] = at;
    const dim = isDim(s, p);
    if (glyph) halo(glyph, x, y + h / 2, MIN_FONT, gf, n.severity === 'error' ? P.err : P.warn, alpha, 'left');
    halo(name, x + wg, y + h / 2, MIN_FONT, nf, dim ? P.text3 : n.inferred ? P.text2 : P.text, alpha * (dim ? 0.6 : 1), 'left');
    if (ver) halo(ver, x + wg + w1 + 6, y + h / 2, MIN_FONT, vf, P.text3, alpha, 'left');
    return true;
  }
  return false;
}

/** What Pacto knows of a declared service, by its match state. */
const KNOWN: Record<string, string> = { matched: 'observed', 'expected-only': 'not running', 'observed-only': 'observed, not declared', insufficient: 'no evidence' };

/** drawCard draws a service's card beside its dot: name, version and owner, interfaces and what Pacto knows, worst attention item. */
function drawCard(ctx: CanvasRenderingContext2D, s: Scene, p: PlacedNode, occ: Occupancy, dots: Occupancy, alpha: number, halo: Halo): boolean {
  const P = s.palette, n = p.node;
  const [sx, sy] = toScreen(s.view, p.x, p.y);
  const nf = `600 ${MIN_FONT}px ${P.sans}`, mf = `400 ${MIN_FONT}px ${P.sans}`;
  const owner = n.external ? 'external system' : n.owner || 'no owner';
  const l2 = [n.version ? `v${n.version}` : '', owner].filter(Boolean).join(' · ');
  const known = n.external ? 'outside Pacto' : n.inferred ? 'inferred, no contract' : KNOWN[n.match ?? ''] ?? 'no evidence';
  const l3 = n.external || n.inferred ? known : `${plural(n.interfaces ?? 0, 'interface')} · ${known}`;
  const sev = n.severity === 'error' || n.severity === 'warning' ? n.severity : null;
  const l4 = sev && n.worst ? `${severityGlyph(sev)} ${attentionCategoryLabel(n.worst)}` : '';
  const name = n.label || n.name;
  const w = Math.min(220, Math.max(...[name, l2, l3, l4].map((t, i) => (t ? textW(ctx, t, i ? mf : nf) : 0))) + 22), h = l4 ? 72 : 56;
  const y = sy - h / 2;
  let x: number | null = null;
  // The dot sits on the card's left edge, or on its right edge when the right side is taken.
  for (const cx of [sx - 8, sx - w + 8]) {
    const r: Rect = [cx - 2, y - 2, cx + w + 2, y + h + 2];
    if (dots.count(r, 1) <= 1 && occ.tryAdd(r)) { x = cx; break; }
  }
  if (x === null) return false;
  const dim = isDim(s, p);
  ctx.globalAlpha = alpha * (dim ? 0.5 : 1);
  ctx.beginPath(); ctx.roundRect(x, y, w, h, 6); ctx.fillStyle = P.bg; ctx.fill();
  ctx.lineWidth = sev === 'error' ? 2 : 1;
  ctx.strokeStyle = sev === 'error' ? P.err : sev === 'warning' ? P.warn : P.borderStrong;
  ctx.setLineDash(n.inferred || n.match === 'expected-only' ? [4, 3] : []);
  ctx.stroke(); ctx.setLineDash([]);
  const max = w - 18, a = alpha * (dim ? 0.5 : 1);
  halo(clip(ctx, name, nf, max), x + 12, y + 14, MIN_FONT, nf, dim ? P.text3 : P.text, a, 'left');
  halo(clip(ctx, l2, mf, max), x + 12, y + 30, MIN_FONT, mf, P.text2, a, 'left');
  halo(clip(ctx, l3, mf, max), x + 12, y + 46, MIN_FONT, mf, n.inferred || n.match !== 'matched' ? P.neutral : P.text3, a, 'left');
  if (l4) halo(clip(ctx, l4, mf, max), x + 12, y + 62, MIN_FONT, mf, sev === 'error' ? P.err : P.warn, a, 'left');
  ctx.globalAlpha = 1;
  return true;
}

const compact = (n: number) => (n > 999 ? `${(n / 1000).toFixed(1)}K` : String(n));

function pill(ctx: CanvasRenderingContext2D, s: Scene, x: number, y: number, n: number, sev: 'error' | 'warning', alpha: number, occ: Occupancy, labels: Halo): number {
  const P = s.palette, col = sev === 'error' ? P.err : P.warn;
  const txt = `${severityGlyph(sev)} ${compact(n)}`, font = `600 ${MIN_FONT}px ${P.sans}`;
  const w = Math.max(24, textW(ctx, txt, font) + 10), h = 18;
  if (!occ.tryAdd([x - 1, y - h / 2 - 1, x + w + 1, y + h / 2 + 1])) return 0;
  ctx.globalAlpha = alpha;
  ctx.beginPath(); ctx.roundRect(x, y - h / 2, w, h, h / 2);
  ctx.fillStyle = P.bg; ctx.fill(); ctx.lineWidth = 1.25; ctx.strokeStyle = col; ctx.stroke();
  labels(txt, x + w / 2, y + 0.5, MIN_FONT, font, col, alpha, 'center');
  return w;
}

/** outsideBadge draws a node's count of resources outside the contract at its top-right
 *  corner, in the neutral outline of the attention pills: no new colour, no ring change. */
function outsideBadge(ctx: CanvasRenderingContext2D, s: Scene, p: PlacedNode, rpx: number, alpha: number, occ: Occupancy, labels: Halo) {
  const P = s.palette;
  const [sx, sy] = toScreen(s.view, p.x, p.y);
  const txt = compact(p.node.outsideContract ?? 0), font = `600 ${MIN_FONT}px ${P.sans}`;
  const w = Math.max(18, textW(ctx, txt, font) + 8), h = 16;
  // Just clear of the space the dot claims (rpx + 1), at its top-right corner.
  const x = sx + rpx + 2, y = sy - rpx - h / 2;
  // ponytail: a badge with no free corner is omitted like a name; the selection panel and the group tooltip still count it.
  if (!occ.tryAdd([x - 1, y - h / 2 - 1, x + w + 1, y + h / 2 + 1])) return;
  ctx.globalAlpha = alpha;
  ctx.beginPath(); ctx.roundRect(x, y - h / 2, w, h, h / 2);
  ctx.fillStyle = P.bg; ctx.fill(); ctx.lineWidth = 1; ctx.strokeStyle = P.text2; ctx.setLineDash([]); ctx.stroke();
  labels(txt, x + w / 2, y + 0.5, MIN_FONT, font, P.text2, alpha, 'center');
}

/**
 * onDisc says whether a screen rectangle touches the disc of a group other than its
 * own, so a group's name never sits on another group. O(groups) per label: the map
 * folds past a few hundred groups, so the frame stays in its budget.
 */
function onDisc(s: Scene, r: Rect, self: MapGroup): boolean {
  for (const g of s.groups) {
    if (g === self) continue;
    const [cx, cy] = toScreen(s.view, g.x, g.y), R = g.r * s.view.k;
    const dx = cx - Math.max(r[0], Math.min(cx, r[2])), dy = cy - Math.max(r[1], Math.min(cy, r[3]));
    if (dx * dx + dy * dy < R * R) return true;
  }
  return false;
}

function groupLabel(ctx: CanvasRenderingContext2D, s: Scene, gr: MapGroup, al0: number, occ: Occupancy, halo: Halo, dense: boolean) {
  const P = s.palette, m = s.mode ?? null;
  const [sx, sy] = toScreen(s.view, gr.x, gr.y);
  const R = gr.r * s.view.k;
  const special = isSpecial(gr);
  const al = al0 * (groupEmphasis(gr, m) ? 1 : 0.55);
  // Attention pills first, worst first: they win their space over the title. Gaps mode is about drift, not attention.
  let px = sx + R * 0.71, py = sy - R * 0.71 - 2;
  for (const [n, sev] of [[gr.attention.errors, 'error'], [gr.attention.warnings, 'warning']] as const) {
    // audit r3 W11 (RC32): the lens drives the drawing: under the Security lens no general problem pill stands for a carrier
    if (!n || m?.kind === 'gaps' || m?.kind === 'security' || (sev === 'warning' && gr.attention.errors && R < 30)) continue;
    const w = pill(ctx, s, px, py, n, sev, al, occ, halo);
    if (w) px += w + 3;
  }
  const fs = Math.max(MIN_FONT, Math.min(19, R * 0.3)), cs = Math.max(MIN_FONT, Math.round(fs * 0.7));
  // the title in the map's own Plex Sans: Plex Mono's wider names left too many team bubbles untitled at the fit (home-18)
  const tf = `600 ${fs}px ${P.sans}`, cf = `400 ${cs}px ${P.sans}`;
  const n = groupCount(gr, s.lens);
  const count = s.groupBy === 'environment' && !special ? `${formatCount(n)} running` : s.of?.[gr.key] != null ? groupCountSaid(gr, n, s.of[gr.key]) : plural(n, wordOf('mapGroup.unit', gr.kind));
  const third = groupThird(gr, m);
  const title = gr.label;
  // A name too wide for its bubble wraps after a space or a dash, at most three lines, the dash kept on its line
  // ("partner-integrations", "Orders growth"); "Previews (30)" stays whole.
  const toks = title.match(/[^\s-]+(?:-|\s+(?!\())?|\s*\([^)]*\)/g) ?? [title];
  const wrap: string[] = [];
  if (textW(ctx, title, tf) > R * 1.9) for (const t of toks) { const last = wrap.length ? wrap[wrap.length - 1] : null; if (last !== null && (/^\s*\(/.test(t) || textW(ctx, (last + t).trim(), tf) <= R * 1.9)) wrap[wrap.length - 1] = last + t; else wrap.push(t); }
  const tl: [string, string, number, string][] = (wrap.length > 1 && wrap.length <= 3 ? wrap.map((x) => x.trim()) : [title]).map((x) => [x, tf, fs, P.text]);
  const lines = tl.concat([[count, cf, cs, P.text2]], third ? [[third, cf, cs, P.text2]] : []);
  const lh = lines.map(([, f]) => (f === tf ? fs * 1.15 : cs * 1.35));
  const nt = tl.length;
  // The full label inside, then shorter ones; below the bubble only when bubbles are few. A bubble too small for its
  // title still carries it (home-18): the title alone goes under it, over it, right of it, then left of it (a
  // neighbour's pills or title may hold one side), before only the count is drawn.
  const tries: [number, 0 | 1 | -1 | 2 | -2][] = dense ? [[lines.length, 0], [nt + 1, 0], [nt, 0], [nt, 1], [nt, -1], [nt, 2], [nt, -2]]
    : [[lines.length, 0], [nt + 1, 0], [nt, 0], [lines.length, 1], [nt, 1], [nt, -1], [nt, 2], [nt, -2]];
  for (const [nl, at] of tries) {
    const ls = lines.slice(0, nl);
    const w = Math.max(...ls.map(([t, f]) => textW(ctx, t, f))), h = ls.reduce((a, _, i) => a + lh[i], 0);
    if (!at && !(w < R * 2.05 && h < R * 1.6)) continue;
    const side = Math.abs(at) === 2;
    const x = side ? sx + Math.sign(at) * (R + 6 + w / 2) : sx;
    const y0 = !at || side ? sy - h / 2 : at > 0 ? sy + R + 8 : sy - R - 8 - h;
    const box: Rect = [x - w / 2 - 3, y0, x + w / 2 + 3, y0 + h];
    if (onDisc(s, box, gr) || !occ.tryAdd(box)) continue;
    let y = y0;
    ls.forEach(([t, f, size, c], i) => { halo(t, x, y + lh[i] / 2, size, f, c, al, 'center'); y += lh[i]; });
    return;
  }
  const short = formatCount(n);
  const sw = textW(ctx, short, cf);
  if (R > 14 && occ.tryAdd([sx - sw / 2 - 3, sy - cs * 0.7, sx + sw / 2 + 3, sy + cs * 0.7])) halo(short, sx, sy, cs, cf, P.text2, al, 'center');
}

/** cold test 13 C10: a group caption says what its count counts ('payments · 30 services'); the external group's name says it. */
export const captionText = (gr: Pick<MapGroup, 'label' | 'kind'>, n: number, of?: number) => `${gr.label} · ${groupCountSaid(gr, n, of)}`;
/** groupCountSaid: a group's count in words, "29 of 32 services shown" when its served whole population (of) is larger */
export const groupCountSaid = (gr: Pick<MapGroup, 'kind'>, n: number, of?: number): string => {
  const unit = (k: number) => (gr.kind === 'external' ? '' : ` ${k === 1 ? wordOf('mapGroup.unit', gr.kind) : pluralOf(wordOf('mapGroup.unit', gr.kind))}`);
  return of != null && of > n ? `${formatCount(n)} of ${formatCount(of)}${unit(of)} shown` : `${formatCount(n)}${unit(n)}`;
};

/** groupThird: a group's match (or its mode's own line), the one rule its bubble at the Groups level and its caption at the
 *  Services level both say (R17-21: "30% match" read at Everything's bubbles and nowhere once a team's Showing zoomed in). */
export const groupThird = (gr: MapGroup, m: Mode | null): string => (isSpecial(gr) ? '' : groupModeLine(gr, m) ?? (gr.match.percent == null ? 'no evidence' : `${gr.match.percent}% match`));

/** At the Services level a group keeps a caption over its rim: name, count, its match and attention. */
function groupCaption(ctx: CanvasRenderingContext2D, s: Scene, gr: MapGroup, a1: number, occ: Occupancy, halo: Halo) {
  const P = s.palette;
  const [sx, sy] = toScreen(s.view, gr.x, gr.y);
  const R = gr.r * s.view.k;
  const tf = `600 ${MIN_FONT}px ${P.display}`, ef = `600 ${MIN_FONT}px ${P.sans}`;
  const err = gr.attention.errors, warn = gr.attention.warnings;
  const errTxt = err ? `${severityGlyph('error')} ${compact(err)}` : '', warnTxt = warn ? `${severityGlyph('warning')} ${compact(warn)}` : '';
  const third = groupThird(gr, s.mode ?? null);
  const txt = captionText(gr, groupCount(gr, s.lens), s.of?.[gr.key]) + (third ? ` · ${third}` : '');
  const w = textW(ctx, txt, tf);
  const we = (errTxt ? textW(ctx, errTxt, ef) + 10 : 0) + (warnTxt ? textW(ctx, warnTxt, ef) + 10 : 0);
  // over its rim, else (the HUD or a neighbour holds that room) under it
  const at = (y: number): Rect => [sx - (w + we) / 2 - 3, y - 10, sx + (w + we) / 2 + 3, y + 10];
  const y = [sy - R - 12, sy + R + 12].find((v) => !onDisc(s, at(v), gr) && occ.tryAdd(at(v)));
  if (y === undefined) return;
  let x = sx - (w + we) / 2;
  halo(txt, x, y, MIN_FONT, tf, P.text2, a1, 'left');
  x += w + 10;
  if (errTxt) { halo(errTxt, x, y, MIN_FONT, ef, P.err, a1, 'left'); x += textW(ctx, errTxt, ef) + 10; }
  if (warnTxt) halo(warnTxt, x, y, MIN_FONT, ef, P.warn, a1, 'left');
}

/** Sub-clusters (teams inside a domain past 40 teams, each preview) are named over their rim from the Services level on. */
function subLabels(ctx: CanvasRenderingContext2D, s: Scene, gr: MapGroup, a1: number, occ: Occupancy, halo: Halo) {
  const P = s.palette, f = `500 ${MIN_FONT}px ${P.sans}`;
  for (const c of gr.subs ?? []) {
    const [cx, cy] = toScreen(s.view, gr.x + c.x, gr.y + c.y);
    const t = c.label || c.key, w = textW(ctx, t, f), y = cy - c.r * s.view.k - 2;
    if (occ.tryAdd([cx - w / 2 - 6, y - 9, cx + w / 2 + 6, y + 9])) halo(t, cx, y, MIN_FONT, f, P.text3, a1, 'center');
  }
}

/** The minimap's transform: world point (x, y) sits at (x * s + ox, y * s + oy). */
export interface MiniTransform { s: number; ox: number; oy: number }

/** drawMinimap draws every group and the viewport's frame on the minimap. */
export function drawMinimap(ctx: CanvasRenderingContext2D, groups: readonly MapGroup[], b: { minX: number; minY: number; maxX: number; maxY: number },
  view: View, w: number, h: number, mw: number, mh: number, P: Palette): MiniTransform {
  const s = Math.min((mw - 12) / Math.max(1, b.maxX - b.minX), (mh - 12) / Math.max(1, b.maxY - b.minY));
  const ox = mw / 2 - ((b.minX + b.maxX) / 2) * s, oy = mh / 2 - ((b.minY + b.maxY) / 2) * s;
  ctx.setTransform(1, 0, 0, 1, 0, 0);
  ctx.globalAlpha = 1;
  ctx.fillStyle = P.bg; ctx.fillRect(0, 0, mw, mh);
  for (const g of groups) {
    ctx.beginPath(); ctx.arc(g.x * s + ox, g.y * s + oy, Math.max(1.5, g.r * s), 0, Math.PI * 2);
    ctx.fillStyle = P.raised; ctx.fill();
    ctx.strokeStyle = g.attention.errors ? P.err : P.borderStrong; ctx.lineWidth = 1; ctx.stroke();
  }
  const [x0, y0] = toWorld(view, 0, 0), [x1, y1] = toWorld(view, w, h);
  ctx.strokeStyle = P.accent; ctx.lineWidth = 1.5;
  ctx.strokeRect(x0 * s + ox, y0 * s + oy, (x1 - x0) * s, (y1 - y0) * s);
  return { s, ox, oy };
}
