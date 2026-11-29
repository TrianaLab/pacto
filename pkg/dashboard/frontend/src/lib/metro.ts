/**
 * The metro map (#600 amendments 26d, 26e and 26h): environments are stations that
 * appear once, each ladder is a line through its stations and markers sit ON the line of
 * the segment they belong to (rule gateOnLine, 2026-11-27). One component draws it
 * (MetroMap.svelte); this module holds what it can compute without a DOM: the columns,
 * the lines and, from the measured station boxes, the tracks and the marker places.
 */

export interface MetroStation {
  id: string;
  /** The stations that promote into this one. */
  ups: string[];
}

export interface MetroLine {
  id: string;
  name: string;
  /** Station ids in promotion order. */
  path: string[];
  /** Inferred by Pacto: drawn muted and dashed. */
  inferred?: boolean;
}

export interface Box { x: number; y: number; w: number; h: number }
export type Point = [number, number];

/** The most lines drawn apart (six line styles); more paths fold into the last one. */
export const MAX_LINES = 6;
/** Space between parallel tracks of lines sharing a segment, in px. */
export const TRACK_GAP = 5;

/** metroLevels is each station's column: the longest chain of stations promoting into it. A cycle stops counting. */
export function metroLevels(stations: MetroStation[]): Map<string, number> {
  const by = new Map(stations.map((s) => [s.id, s]));
  const level = new Map<string, number>();
  const visit = (id: string, seen: Set<string>): number => {
    const known = level.get(id);
    if (known !== undefined) return known;
    if (seen.has(id)) return 0;
    seen.add(id);
    const ups = (by.get(id)?.ups ?? []).filter((u) => by.has(u));
    const v = ups.length ? 1 + Math.max(...ups.map((u) => visit(u, seen))) : 0;
    level.set(id, v);
    return v;
  };
  for (const s of stations) visit(s.id, new Set());
  return level;
}

/** metroColumns groups the station ids by level, keeping the order they came in. */
export function metroColumns(stations: MetroStation[]): string[][] {
  const lv = metroLevels(stations);
  const cols: string[][] = [];
  for (const s of stations) (cols[lv.get(s.id) ?? 0] ??= []).push(s.id);
  return cols.filter(Boolean);
}

/**
 * metroPaths is every chain from a station nothing feeds to one that feeds nothing: the
 * lines of a graph that declares no ladder. At most MAX_LINES; a cycle ends a chain.
 */
export function metroPaths(stations: MetroStation[]): string[][] {
  const ids = new Set(stations.map((s) => s.id));
  const downs = new Map<string, string[]>();
  for (const s of stations) for (const u of s.ups) if (ids.has(u)) (downs.get(u) ?? downs.set(u, []).get(u)!).push(s.id);
  const roots = stations.filter((s) => !s.ups.some((u) => ids.has(u))).map((s) => s.id);
  const out: string[][] = [];
  const walk = (path: string[]) => {
    if (out.length >= MAX_LINES) return;
    const next = (downs.get(path.at(-1)!) ?? []).filter((d) => !path.includes(d));
    if (!next.length) { if (path.length > 1) out.push(path); return; }
    for (const d of next) walk([...path, d]);
  };
  for (const r of roots) walk([r]);
  return out;
}

const centre = (b: Box): Point => [b.x + b.w / 2, b.y + b.h / 2];

/** clip moves p from the centre of b, along the direction to q, to b's border. */
function clip(b: Box, q: Point): Point {
  const [cx, cy] = centre(b);
  const dx = q[0] - cx, dy = q[1] - cy;
  const t = Math.min(dx ? b.w / 2 / Math.abs(dx) : Infinity, dy ? b.h / 2 / Math.abs(dy) : Infinity, 1);
  return [cx + dx * t, cy + dy * t];
}

export interface Track { line: string; from: string; to: string; a: Point; b: Point }

/**
 * metroTracks is one straight track per line and segment, between the borders of the two
 * stations. Lines sharing a segment become parallel tracks TRACK_GAP apart, so none
 * hides another. A station without a box (not drawn) leaves its segments out.
 */
export function metroTracks(boxes: Record<string, Box>, lines: MetroLine[]): Track[] {
  const on = new Map<string, string[]>();
  for (const l of lines) for (let i = 1; i < l.path.length; i++) {
    const k = `${l.path[i - 1]}>${l.path[i]}`;
    (on.get(k) ?? on.set(k, []).get(k)!).push(l.id);
  }
  const out: Track[] = [];
  for (const l of lines) for (let i = 1; i < l.path.length; i++) {
    const from = l.path[i - 1], to = l.path[i];
    const fb = boxes[from], tb = boxes[to];
    if (!fb || !tb) continue;
    const share = on.get(`${from}>${to}`)!;
    const off = (share.indexOf(l.id) - (share.length - 1) / 2) * TRACK_GAP;
    const [ax, ay] = centre(fb), [bx, by] = centre(tb);
    const len = Math.hypot(bx - ax, by - ay) || 1;
    const nx = (-(by - ay) / len) * off, ny = ((bx - ax) / len) * off;
    const a0 = clip(fb, [bx, by]), b0 = clip(tb, [ax, ay]);
    out.push({ line: l.id, from, to, a: [a0[0] + nx, a0[1] + ny], b: [b0[0] + nx, b0[1] + ny] });
  }
  return out;
}

export interface MarkerAsk { id: string; line: string; from: string; to: string }
export interface MarkerPlace { id: string; x: number; y: number }

/** Where along its track a marker prefers to sit, best first: just before its destination, then back towards its start. */
const MARKER_PREF = [0.78, 0.82, 0.74, 0.86, 0.7, 0.9, ...Array.from({ length: 22 }, (_, i) => 0.67 - i * 0.03), 0.93, 0.96];

interface Rect { l: number; r: number; t: number; b: number }
const area = (a: Rect, b: Rect) => Math.max(0, Math.min(a.r, b.r) - Math.max(a.l, b.l)) * Math.max(0, Math.min(a.b, b.b) - Math.max(a.t, b.t));

/**
 * metroMarkers places each marker on its own line's track of its segment, never on another
 * marker (gateStacksDoNotOverlap, #600 P36e, the approved mockup's placement): the markers
 * on the shortest tracks choose first, since a long track has room to slide; each takes
 * the first preferred point along its track where it clears the markers already placed
 * and the stations, or else the point that overlaps least, a marker weighing far more
 * than a station it may graze. `sizes` are the drawn sizes by marker id (`size` square
 * until measured). A marker whose track is not drawn is left out.
 */
export function metroMarkers(tracks: Track[], asks: MarkerAsk[], size = 24, stations: Box[] = [], sizes: Record<string, { w: number; h: number }> = {}): MarkerPlace[] {
  const pad = 3;
  const avoid = stations.map((s): Rect => ({ l: s.x - pad, r: s.x + s.w + pad, t: s.y - pad, b: s.y + s.h + pad }));
  const len = (t: Track) => Math.hypot(t.b[0] - t.a[0], t.b[1] - t.a[1]);
  const mine = asks.flatMap((m) => {
    const t = tracks.find((x) => x.line === m.line && x.from === m.from && x.to === m.to);
    return t ? [{ m, t }] : [];
  }).sort((p, q) => len(p.t) - len(q.t));
  const placed: Rect[] = [];
  const out: MarkerPlace[] = [];
  for (const { m, t } of mine) {
    const { w, h } = sizes[m.id] ?? { w: size, h: size };
    let best: { cost: number; x: number; y: number; R: Rect } | null = null;
    for (const f of MARKER_PREF) {
      const x = t.a[0] + (t.b[0] - t.a[0]) * f, y = t.a[1] + (t.b[1] - t.a[1]) * f;
      const R = { l: x - w / 2 - pad, r: x + w / 2 + pad, t: y - h / 2 - pad, b: y + h / 2 + pad };
      const cost = avoid.reduce((a, s) => a + area(R, s), 0) * 40 + placed.reduce((a, s) => a + area(R, s), 0) * 1000;
      if (!best || cost < best.cost) best = { cost, x, y, R };
      if (cost === 0) break;
    }
    placed.push(best!.R);
    out.push({ id: m.id, x: best!.x, y: best!.y });
  }
  return out;
}

/** distanceToTrack is how far p is from the segment a-b: the gateOnLine check. */
export function distanceToTrack(p: Point, a: Point, b: Point): number {
  const dx = b[0] - a[0], dy = b[1] - a[1];
  const l2 = dx * dx + dy * dy || 1;
  const t = Math.max(0, Math.min(1, ((p[0] - a[0]) * dx + (p[1] - a[1]) * dy) / l2));
  return Math.hypot(p[0] - (a[0] + t * dx), p[1] - (a[1] + t * dy));
}
