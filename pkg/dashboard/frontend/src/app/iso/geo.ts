// The isometric scene (#600 M15e): the projection, one hand-built model per product kind, the scene layout with its one
// label collision pass, grid packing and the nested delivery ladder (ladderStack). Every primitive is a shape record and
// the layout is a plain description that IsoStage.svelte draws through Svelte's templating, so no API string reaches an
// HTML sink.
import { measure } from '../kit/focus.ts';
import { is, wordOf, rankOf, toneColor } from '../data/states.ts';

/* ── Projection: world x runs down-right, y down-left, z up. One unit is U px along an axis. ── */
export const U = 30;
const KP = U / 22, CX = Math.cos(Math.PI / 6) * U, SY = U / 2, R2 = Math.SQRT2;
export type V3 = [number, number, number?];
export const P = (x: number, y: number, z = 0): [number, number] => [(x - y) * CX, (x + y) * SY - z * U];
// the ground point (z 0) a screen point in SVG units projects from: P's inverse, for dragging a model on the ground
export const Pinv = (sx: number, sy: number): [number, number] => [(sx / CX + sy / SY) / 2, (sy / SY - sx / CX) / 2];
const f1 = (n: number) => Math.round(n * 10) / 10;
// whether the view box b lies inside the view box a ([x, y, w, h]): a scene that still fits keeps the camera
// (to a millionth of a unit: a camera slid onto the scene's edge by keepScale still holds it)
const EPS = 1e-6;
export const fits = (a: readonly number[], b: readonly number[]) => b[0] >= a[0] - EPS && b[1] >= a[1] - EPS && b[0] + b[2] <= a[0] + a[2] + EPS && b[1] + b[3] <= a[1] + a[3] + EPS;
// The edit mode's camera (cold test 3 C11), in px per SVG unit for a stage w x h px. EDIT_MIN: the scale an edit never
// zooms out past, so labels stay readable.
export const EDIT_MIN = 0.9;
export const scaleIn = (w: number, h: number, b: readonly number[]) => Math.min(w / b[2], h / b[3]);
// keepScale: the camera at scale s centred where cur was, slid to show v whole where it fits (else centred on v)
const keepScale = (w: number, h: number, cur: readonly number[], v: readonly number[], s: number) => {
  const at = (o: number, size: number, vo: number, vs: number) => (vs <= size ? Math.min(Math.max(o, vo + vs - size), vo) : vo + vs / 2 - size / 2);
  return [at(cur[0] + cur[2] / 2 - w / s / 2, w / s, v[0], v[2]), at(cur[1] + cur[3] / 2 - h / s / 2, h / s, v[1], v[3]), w / s, h / s];
};
// grown: a framed scene v that outgrows the camera cur zooms out no further than EDIT_MIN, or than the scale it has
// when that is smaller (a scope framed whole on entry never jumps in on an edit): past it the camera keeps that scale
// and moves. null: frame v whole.
export const grown = (w: number, h: number, cur: readonly number[], v: readonly number[]) => {
  const f = Math.min(EDIT_MIN, scaleIn(w, h, cur));
  // RC39: a drawing that still fits whole at FIT_MIN is shown whole (null: the caller frames it), never kept cut at the edge
  const sv = scaleIn(w, h, v);
  return sv < f && sv * 0.92 < FIT_MIN ? keepScale(w, h, cur, v, f) : null;
};
// cold test 14 M2, the edit camera after each draft change: the whole drawing inside the stage, centred. The scale stays
// where it was (cur, px per unit) while the drawing fits at it, so a publish never shrinks or blows up the drawing; else
// the largest scale that shows it whole, up to 1.1x, never below EDIT_MIN (then centred where the drawing grew,
// keepScale), so labels stay readable
// R18-44 / R18-65 (RC39, fit to bounds): a drawing that fits whole at FIT_MIN or larger is shown whole, so a block just
// added never stands cut off at the stage's edge ('NNECTED YET'); only one too large for FIT_MIN keeps EDIT_MIN and moves
// (with the same 8% margin as every fit, so the stage's controls on top never cover a label)
export const FIT_MIN = 0.75;
// panBy: how far (screen px) a block's box b moves so it stands whole inside the drawing's visible box: the drawing's own
// box (the SVG, under the stage's controls and above its foot) clipped to the viewport, never the stage's. null when it is
// already whole there. The builder brings the block just placed (its scene focus) into view through it.
export type Box = { left: number; top: number; right: number; bottom: number };
export function panBy(b: Box, drawing: Box, vw: number, vh: number): [number, number] | null {
  const L = Math.max(drawing.left, 0), T = Math.max(drawing.top, 0), R = Math.min(drawing.right, vw), B = Math.min(drawing.bottom, vh);
  if (b.left >= L && b.right <= R && b.top >= T && b.bottom <= B) return null;
  return [(L + R) / 2 - (b.left + b.right) / 2, (T + B) / 2 - (b.top + b.bottom) / 2];
}
export function editCamera(w: number, h: number, v: readonly number[], cur = 0): number[] {
  // the scale kept only while the drawing fits at it with the fit's margin, so a plate at the edge never stands cut off
  const fit0 = scaleIn(w, h, v), keep = cur > 0 && cur <= fit0 * 0.92, f0 = keep ? cur : Math.max(Math.min(1.1, fit0 * 0.92), Math.min(EDIT_MIN, fit0));
  const f = !keep && f0 < EDIT_MIN && fit0 * 0.92 >= FIT_MIN ? fit0 * 0.92 : f0;
  const floor = !keep && f < EDIT_MIN && fit0 * 0.92 < FIT_MIN ? grown(w, h, [v[0], v[1], w / EDIT_MIN, h / EDIT_MIN], v) : null;
  return floor ?? [v[0] + v[2] / 2 - w / f / 2, v[1] + v[3] / 2 - h / f / 2, w / f, h / f];
}
// resized: a stage that changes size keeps the scale s it was framed at; a scene the camera showed whole stays whole,
// under the floor if the stage got too small for it (the stage changed, not the scene), and back to s when it grows
export const resized = (w: number, h: number, cur: readonly number[], scene: readonly number[], s: number) =>
  fits(cur, scene) ? keepScale(w, h, cur, scene, Math.min(s, scaleIn(w, h, scene))) : keepScale(w, h, cur, cur, s);
const pts = (a: V3[]) => a.map((p) => P(p[0], p[1], p[2]).map(f1).join(',')).join(' ');
const F2 = (p: [number, number]) => p.map(f1).join(',');

export type Shape =
  | { e: 'polygon'; c: string; p: string }
  | { e: 'path'; c: string; d: string }
  | { e: 'ellipse'; c: string; cx: number; cy: number; rx: number; ry: number }
  | { e: 'circle'; c: string; cx: number; cy: number; r: number };

/* ── Primitives: a box shows its +y (left), +x (right) and top faces; everything else derives from it ── */
const pg = (a: V3[], c: string): Shape => ({ e: 'polygon', c, p: pts(a) });
const box = (x: number, y: number, z: number, w: number, d: number, h: number, a = ''): Shape[] => [
  pg([[x, y + d, z], [x + w, y + d, z], [x + w, y + d, z + h], [x, y + d, z + h]], 'ql' + a),
  pg([[x + w, y, z], [x + w, y + d, z], [x + w, y + d, z + h], [x + w, y, z + h]], 'qr' + a),
  pg([[x, y, z + h], [x + w, y, z + h], [x + w, y + d, z + h], [x, y + d, z + h]], 'qt' + a),
];
const ell = (cx: number, cy: number, z: number, r: number, c: string): Shape => { const [sx, sy] = P(cx, cy, z); return { e: 'ellipse', c, cx: f1(sx), cy: f1(sy), rx: f1(R2 * r * CX), ry: f1(R2 * r * SY) }; };
const frus = (cx: number, cy: number, z: number, r0: number, r1: number, h: number, a = ''): Shape[] => { // a cylinder when r0 === r1
  const [sx, sy] = P(cx, cy, z); const ty = sy - h * U; const x0 = R2 * r0 * CX, y0 = R2 * r0 * SY, x1 = R2 * r1 * CX, y1 = R2 * r1 * SY; const F = f1;
  return [
    { e: 'path', c: 'ql' + a, d: `M${F(sx - x1)},${F(ty)}L${F(sx - x0)},${F(sy)}A${F(x0)} ${F(y0)} 0 0 0 ${F(sx)},${F(sy + y0)}L${F(sx)},${F(ty + y1)}A${F(x1)} ${F(y1)} 0 0 1 ${F(sx - x1)},${F(ty)}Z` },
    { e: 'path', c: 'qr' + a, d: `M${F(sx)},${F(ty + y1)}L${F(sx)},${F(sy + y0)}A${F(x0)} ${F(y0)} 0 0 0 ${F(sx + x0)},${F(sy)}L${F(sx + x1)},${F(ty)}A${F(x1)} ${F(y1)} 0 0 1 ${F(sx)},${F(ty + y1)}Z` },
    ell(cx, cy, z + h, r1, 'qt' + a),
  ];
};
const cyl = (cx: number, cy: number, z: number, r: number, h: number, a?: string) => frus(cx, cy, z, r, r, h, a);
const pyr = (x: number, y: number, z: number, w: number, d: number, h: number, a = ''): Shape[] => { const A: V3 = [x + w / 2, y + d / 2, z + h]; return [pg([[x, y + d, z], [x + w, y + d, z], A], 'ql' + a), pg([[x + w, y, z], [x + w, y + d, z], A], 'qr' + a)]; };
const pyrDown = (x: number, y: number, z: number, w: number, d: number, h: number, a = ''): Shape[] => { const A: V3 = [x + w / 2, y + d / 2, z - h]; return [pg([[x, y + d, z], [x + w, y + d, z], A], 'ql' + a), pg([[x + w, y, z], [x + w, y + d, z], A], 'qr' + a)]; };
const ball = (x: number, y: number, z: number, r: number, a = 'qta'): Shape => { const [sx, sy] = P(x, y, z); return { e: 'circle', c: a, cx: f1(sx), cy: f1(sy), r: f1(r * KP) }; };
const ln = (a: V3, b: V3, c = 'qln'): Shape => ({ e: 'path', c, d: `M${F2(P(a[0], a[1], a[2]))}L${F2(P(b[0], b[1], b[2]))}` });
const lamp = (x: number, y: number, z: number) => ell(x, y, z, 0.09, 'qs');
const wire = (x: number, y: number, z: number, w: number, d: number, h: number): Shape[] => { const c = [[x, y], [x + w, y], [x + w, y + d], [x, y + d]]; const s: Shape[] = []; for (let i = 0; i < 4; i++) { const [a, b] = c[i], [e, g] = c[(i + 1) % 4]; s.push(ln([a, b, z + h], [e, g, z + h], 'qwf'), ln([a, b, z], [a, b, z + h], 'qwf')); } return s; };
const qln = (d: string): Shape => ({ e: 'path', c: 'qln', d });

/* ── The model library: one hand-built model per product kind (pkg/block KindSpec rows, pkg/fleet entity kinds, delivery).
   Each row: product kind name, plain word, family, drawing. Footprint within one cell, origin at its centre. ── */
type Model = [kind: string, word: string, family: string, draw: () => Shape[]];
// the plate a golden path's shape stands on: the path, with its steps
const gpPlate = () => [...box(-.5, -.5, 0, 1, 1, .04), ...[-.42, .34].flatMap((x) => box(x, -.04, .04, .08, .08, .015))];
export const M: Record<string, Model> = {
  service: ['service', 'Service', 'Block kinds', () => [...box(-.42, -.42, 0, .84, .84, .95, 'a'), ...[.22, .45, .68].map((h) => ln([-.32, .42, h], [.3, .42, h])), ...[.22, .45, .68].map((h) => ln([.42, -.3, h], [.42, .3, h])), lamp(0, 0, .95)]],
  offering: ['offering', 'Offering (generic, or provided by a service)', 'Block kinds', () => [...box(-.4, -.4, 0, .8, .8, .62), ln([-.4, .4, 0], [.4, .4, .62]), ln([.4, .4, 0], [-.4, .4, .62]), ln([.4, -.4, 0], [.4, .4, .62]), ln([.4, .4, 0], [.4, -.4, .62]), lamp(0, 0, .62)]],
  'golden-path': ['golden-path', 'Golden path', 'Block kinds', () => [...box(-.5, -.16, 0, 1, .32, .04, 'a'), ...[-.3, -.02, .26].flatMap((x) => box(x, -.04, .04, .08, .08, .015)), ...box(-.06, -.36, 0, .12, .12, .7), ...box(-.06, .24, 0, .12, .12, .7), ...box(-.08, -.38, .7, .16, .76, .12, 'a'), lamp(0, 0, .82)]],
  // a golden path card draws the shape of the service it starts on the path's plate (#600 M16 phase 13e)
  'golden-path-http': ['golden-path', 'Golden path for an HTTP service', 'Golden path shapes', () => [...gpPlate(), ...box(-.3, -.3, .04, .6, .6, .7, 'a'), ...[.28, .5].map((h) => ln([-.2, .3, h], [.2, .3, h])), ...[.28, .5].map((h) => ln([.3, -.2, h], [.3, .2, h])), lamp(0, 0, .74)]],
  'golden-path-worker': ['golden-path', 'Golden path for a worker', 'Golden path shapes', () => [...gpPlate(), ...box(-.34, -.3, .04, .68, .6, .22), ...box(-.26, -.22, .26, .52, .44, .22, 'a'), lamp(0, 0, .48)]],
  'golden-path-agent': ['golden-path', 'Golden path for an AI agent', 'Golden path shapes', () => [...gpPlate(), ...box(-.3, -.3, .04, .6, .6, .34, 'a'), ...pyr(-.22, -.22, .38, .44, .44, .36, 'a'), lamp(.2, .2, .38)]],
  'environment-offering': ['environment-offering', 'Environment offering (provisions an environment)', 'Block kinds', () => [...box(-.46, -.46, 0, .92, .92, .07), ...wire(-.38, -.38, .07, .76, .76, .62), ...box(-.12, -.12, .07, .24, .24, .2, 'a'), lamp(.3, .3, .07)]],
  ladder: ['ladder', 'Platform map (environments in promotion order)', 'Block kinds', () => [...box(-.5, -.45, 0, .34, .9, .16), ...box(-.16, -.45, 0, .33, .9, .38), ...box(.17, -.45, 0, .33, .9, .6, 'a'), lamp(.33, 0, .6)]],
  policy: ['policy', 'Policy: a gate a change waits at', 'Block kinds', () => [...box(-.48, -.48, 0, .96, .96, .04), ...box(-.46, -.08, .04, .16, .16, .58), ...box(-.3, -.03, .42, .78, .06, .08, 'a'), ...[-.18, .06, .3].map((x) => pg([[x, .03, .42], [x + .12, .03, .42], [x + .12, .03, .5], [x, .03, .5]], 'qh')), lamp(-.38, 0, .62)]],
  'agent-access': ['agent-access', 'Agent access', 'Block kinds', () => [...box(-.3, -.3, 0, .6, .6, .42), ...box(-.24, -.24, .46, .48, .48, .34, 'a'), pg([[-.14, .24, .58], [-.04, .24, .58], [-.04, .24, .66], [-.14, .24, .66]], 'qh'), pg([[.06, .24, .58], [.16, .24, .58], [.16, .24, .66], [.06, .24, .66]], 'qh'), ln([0, 0, .8], [0, 0, 1.04]), lamp(0, 0, 1.04)]],
  settings: ['settings', 'Settings', 'Block kinds', () => [...box(-.44, -.32, 0, .88, .64, .3), ...[-.2, 0, .2].flatMap((y, i) => [ln([-.34, y, .3], [.34, y, .3]), ...box([-.2, .1, -.05][i], y - .05, .3, .1, .1, .1, 'a')]), lamp(.34, .26, .3)]],
  adoption: ['adoption', 'Adoption (move a GitOps object to OCI)', 'Block kinds', () => [...box(-.46, -.46, 0, .92, .92, .05), ...box(-.4, -.05, .05, .36, .36, .3), ln([.18, -.18, .05], [.18, -.18, .55]), ...pyr(.06, -.3, .55, .24, .24, .3, 'a'), ...box(.02, -.34, .05, .32, .32, .04, 'a'), lamp(-.22, .13, .35)]],
  source: ['source', 'Source (what Pacto reads from)', 'Block kinds', () => [...cyl(0, 0, 0, .3, .1), ln([0, 0, .1], [0, 0, 1]), ...[.45, .68, .9].map((h, i): Shape => ({ e: 'ellipse', c: 'qln', cx: f1(P(0, 0, h)[0]), cy: f1(P(0, 0, h)[1]), rx: f1((i + 1) * 5 * KP), ry: f1((i + 1) * 2.5 * KP) })), lamp(0, 0, 1)]],
  'source-registry': ['source', 'Source: registry listing', 'Block kinds', () => [...box(-.42, -.32, 0, .84, .64, .84), ...[.22, .46, .7].map((h) => ln([-.36, .32, h], [.36, .32, h])), ...[.12, .36, .6].flatMap((h) => box(-.06, .32, h, .12, .03, .04, 'a')), lamp(.25, 0, .84)]],
  producer: ['producer', 'Producer (what makes an offering)', 'Block kinds', () => [...box(-.46, -.3, 0, .92, .6, .42), ...pyr(-.46, -.3, .42, .46, .6, .26), ...pyr(0, -.3, .42, .46, .6, .26, 'a'), ...cyl(.32, -.22, .42, .07, .5), lamp(-.3, .3, .2)]],
  'cluster-member': ['cluster-member', 'Cluster member', 'Block kinds', () => [...box(-.48, -.48, 0, .96, .96, .08), ...[[-.42, -.42], [.06, -.42], [-.42, .06], [.06, .06]].flatMap(([x, y], i) => box(x, y, .08, .36, .36, .36, i === 3 ? 'a' : '')), lamp(.24, .24, .44)]],
  catalog: ['catalog', 'Shared catalog', 'Block kinds', () => [...box(-.42, -.32, 0, .84, .64, .13), ...box(-.36, -.28, .13, .76, .58, .13, 'a'), ...box(-.4, -.3, .26, .8, .6, .13), lamp(0, 0, .39)]],
  placement: ['placement', 'Placement (where an environment lands)', 'Block kinds', () => [...box(-.42, -.42, 0, .84, .84, .06), ...pyrDown(-.1, -.1, .56, .2, .2, .5, 'a'), ball(0, 0, .66, 6.5), lamp(.28, .28, .06)]],
  'offering-database': ['offering', 'Database', 'Offering families', () => [...cyl(0, 0, 0, .4, .26), ...cyl(0, 0, .3, .4, .26), ...cyl(0, 0, .6, .4, .26, 'a'), lamp(0, 0, .86)]],
  'offering-cache': ['offering', 'Cache', 'Offering families', () => [...box(-.44, -.44, 0, .88, .88, .34), pg([[-.05, -.34, .34], [.2, -.34, .34], [.03, -.02, .34], [.28, -.02, .34], [-.12, .36, .34], [.0, .04, .34], [-.24, .04, .34]], 'qta'), lamp(.28, .28, .34)]],
  'offering-queue': ['offering', 'Queue', 'Offering families', () => [...box(-.5, -.32, 0, 1, .64, .08), ...[-.44, -.13, .18].flatMap((x, i) => box(x, -.22, .08, .24, .44, .3, i === 2 ? 'a' : '')), pg([[.44, -.12, .08], [.5, 0, .08], [.44, .12, .08]], 'qta'), lamp(.3, -.1, .38)]],
  'offering-bucket': ['offering', 'Bucket', 'Offering families', () => [...frus(0, 0, 0, .28, .42, .62), ell(0, 0, .62, .34, 'qh'), qln(`M${F2(P(-.42, .3, .62))}Q${F2(P(0, 0, 1.2))} ${F2(P(.3, -.42, .62))}`), lamp(.25, .25, .1)]],
  'offering-model': ['offering', 'Model (AI model offering)', 'Offering families', () => [...box(-.4, -.4, 0, .8, .8, .08), ...pyrDown(-.26, -.26, .55, .52, .52, .4, 'a'), ...pyr(-.26, -.26, .55, .52, .52, .38, 'a'), lamp(.28, .28, .08)]],
  'offering-certificate': ['offering', 'Certificate', 'Offering families', () => [...box(-.42, -.36, 0, .84, .72, .08), ...[-.2, -.04, .12].map((x) => ln([x, -.26, .08], [x, .1, .08])), ...cyl(.18, .16, .08, .16, .1, 'a'), ...pyr(.12, .26, 0, .12, .12, .08), lamp(-.28, .22, .08)]],
  'offering-dns': ['offering', 'DNS record', 'Offering families', () => [...box(-.38, -.38, 0, .76, .76, .06), ln([0, 0, .06], [0, 0, 1.02]), pg([[0, -.04, .9], [.42, -.04, .9], [.5, -.04, .8], [.42, -.04, .7], [0, -.04, .7]], 'qla'), pg([[-.04, 0, .6], [-.04, .42, .6], [-.04, .5, .5], [-.04, .42, .4], [-.04, 0, .4]], 'qra'), lamp(0, 0, 1.02)]],
  'offering-route': ['offering', 'HTTP route', 'Offering families', () => [...box(-.5, -.16, 0, 1, .32, .05), ...box(.08, -.5, 0, .32, .34, .05), ...[-.38, -.14, .1].map((x) => pg([[x, -.02, .05], [x + .14, -.02, .05], [x + .14, .02, .05], [x, .02, .05]], 'qh')), pg([[.3, -.1, .05], [.46, 0, .05], [.3, .1, .05]], 'qta'), pg([[.16, -.3, .05], [.24, -.46, .05], [.32, -.3, .05]], 'qta'), lamp(.24, -.24, .05)]],
  'offering-gateway': ['offering', 'Gateway', 'Offering families', () => [...box(-.5, -.3, 0, 1, .6, .04), ...box(-.42, -.12, .04, .18, .24, .66), ...box(.24, -.12, .04, .18, .24, .66), ...box(-.46, -.16, .7, .92, .32, .14, 'a'), lamp(0, 0, .84)]],
  'offering-identity': ['offering', 'Identity (sign-in)', 'Offering families', () => [...box(-.42, -.42, 0, .84, .84, .06), ...cyl(0, 0, .06, .22, .34, 'a'), ball(0, 0, .62, 7, 'qt'), lamp(.3, .3, .06)]],
  'offering-secrets': ['offering', 'Secrets store', 'Offering families', () => [qln(`M${F2(P(-.16, 0, .46))}Q${F2(P(0, 0, 1.02))} ${F2(P(.16, 0, .46))}`), ...box(-.32, -.22, 0, .64, .44, .48, 'a'), pg([[-.05, .22, .16], [.05, .22, .16], [.05, .22, .3], [-.05, .22, .3]], 'qh'), lamp(.2, 0, .48)]],
  'offering-observability': ['offering', 'Observability', 'Offering families', () => [...box(-.44, -.3, 0, .88, .6, .05), ...box(-.4, -.06, .05, .8, .1, .62), qln(`M${F2(P(-.32, .04, .2))}L${F2(P(-.12, .04, .42))}L${F2(P(.06, .04, .3))}L${F2(P(.3, .04, .56))}`), ...box(-.4, -.06, .67, .8, .1, .03, 'a'), lamp(.32, .2, .05)]],
  'offering-backup': ['offering', 'Backup', 'Offering families', () => [...box(-.4, -.3, 0, .8, .6, .4), ...box(-.44, -.34, .4, .88, .68, .08, 'a'), pg([[-.12, .3, .26], [.12, .3, .26], [.12, .3, .32], [-.12, .3, .32]], 'qh'), lamp(.28, .2, .48)]],
  'offering-sandbox': ['offering', 'Agent sandbox', 'Offering families', () => [...box(-.48, -.48, 0, .96, .96, .05), ...box(-.48, -.48, .05, .96, .06, .34), ...box(-.48, -.42, .05, .06, .9, .34), ...box(-.14, -.14, .05, .28, .28, .34, 'a'), ...box(-.42, .42, .05, .9, .06, .12), ...box(.42, -.42, .05, .06, .84, .12), lamp(0, 0, .39)]],
  'offering-cluster': ['offering', 'Cluster (virtual cluster)', 'Offering families', () => [...box(-.48, -.48, 0, .96, .96, .06), ...[[-.34, -.34], [.06, -.34], [-.34, .06]].flatMap(([x, y], i) => box(x, y, .06, .28, .28, .3, i === 2 ? 'a' : '')), ...wire(-.42, -.42, .06, .84, .84, .5), lamp(.2, .2, .06)]],
  revision: ['revision', 'Revision (a published version)', 'Fleet entities', () => [...cyl(.06, .06, 0, .32, .08), ...cyl(0, 0, .1, .32, .08), ...cyl(-.06, -.06, .2, .32, .08, 'a'), pg([[-.06, -.3, .28], [.06, -.3, .28], [.0, -.18, .28]], 'qh'), lamp(-.06, -.06, .28)]],
  target: ['target', 'Target (where a revision runs)', 'Fleet entities', () => [ell(0, 0, 0, .46, 'qt'), ell(0, 0, 0.001, .34, 'qh'), ell(0, 0, 0.002, .22, 'qt'), ...box(-.14, -.14, 0, .28, .28, .42, 'a'), lamp(0, 0, .42)]],
  owner: ['owner', 'Owner (team)', 'Fleet entities', () => [...box(-.46, -.46, 0, .92, .92, .04), ...cyl(.16, -.16, .04, .14, .42), ball(.16, -.16, .62, 5.5), ...cyl(-.16, .16, .04, .14, .36, 'a'), ball(-.16, .16, .54, 5.5), lamp(.3, .3, .04)]],
  domain: ['domain', 'Domain (drawn as a raised platform)', 'Fleet entities', () => [...box(-.5, -.5, 0, 1, 1, .22), ...box(-.3, -.3, .22, .6, .6, .02, 'a')]],
  external: ['external', 'External system', 'Fleet entities', () => [...cyl(0, 0, 0, .44, .1), { e: 'path', c: 'qta', d: `M${F2(P(-.44 / R2, .44 / R2, .1))}A${f1(R2 * .44 * CX)} ${f1(.62 * U)} 0 0 1 ${F2(P(.44 / R2, -.44 / R2, .1))}A${f1(R2 * .44 * CX)} ${f1(R2 * .44 * SY)} 0 0 1 ${F2(P(-.44 / R2, .44 / R2, .1))}Z` }, qln(`M${F2(P(-.31, .31, .1))}Q${F2(P(0, 0, 1.25))} ${F2(P(.31, -.31, .1))}`), lamp(0, 0, .72)]],
  repository: ['repository', 'Repository', 'Fleet entities', () => [...box(-.42, -.42, 0, .84, .84, .12), ln([-.12, .12, .12], [-.12, .12, .95]), ln([-.12, .12, .4], [.2, -.2, .7]), ball(-.12, .12, .3, 4.5, 'qt'), ball(-.12, .12, .95, 4.5, 'qta'), ball(.2, -.2, .7, 4.5, 'qt'), lamp(.28, .28, .12)]],
  environment: ['environment', 'Environment', 'Fleet entities', () => [...box(-.48, -.48, 0, .96, .96, .18), ln([.3, -.3, .18], [.3, -.3, 1.05]), pg([[.3, -.3, 1.05], [.3, -.3, .78], [-.1, -.3, .92]], 'qla'), lamp(-.2, .2, .18)]],
  stage: ['Stage', 'Stage (a service on its path)', 'Delivery', () => [...box(-.48, -.3, 0, .96, .6, .18), ...[-.36, -.18, 0, .18, .36].map((x) => ln([x, .3, .03], [x, .3, .15])), ...box(-.16, -.16, .18, .32, .32, .28, 'a'), lamp(.36, -.18, .18)]],
  // a gate on the path between two steps of a ladder (feedback 7): two posts either side of the track and a boom across it,
  // raised when the gate is open (the path goes on) and lowered when it is closed, waiting or failed (the path is cut)
  'gate-open': ['gate', 'Gate, open: the path goes on', 'Delivery', () => [...box(-.07, -.52, 0, .14, .14, .5), ...box(-.07, .38, 0, .14, .14, .5), ...box(-.04, -.49, .5, .08, .08, .6, 'a'), lamp(0, .45, .5)]],
  'gate-closed': ['gate', 'Gate, closed: the path is cut until the gate passes', 'Delivery', () => [...box(-.07, -.52, 0, .14, .14, .5), ...box(-.07, .38, 0, .14, .14, .5), ...box(-.04, -.46, .38, .08, .92, .09, 'a'), ...[-.3, .02, .3].map((y) => pg([[.04, y, .38], [.04, y + .14, .38], [.04, y + .14, .47], [.04, y, .47]], 'qh')), lamp(0, .45, .5)]],
  operation: ['operation', 'Day-2 operation', 'Delivery', () => [...box(-.36, -.36, 0, .72, .72, .3), ln([0, 0, .3], [.16, .18, .78]), ball(.16, .18, .8, 4.5), pg([[-.2, -.06, .3], [.2, -.06, .3], [.2, .06, .3], [-.2, .06, .3]], 'qh'), lamp(-.24, -.24, .3)]],
};
// the face set each model takes (iso.css .k-*): pastel faces per kind, so a database reads as one at a glance; a kind not
// listed keeps the neutral faces. kindCls(kind) is the class a model's group carries, wherever it is drawn.
const FAMILY: Record<string, string> = {
  service: 'svc', 'golden-path-http': 'svc', 'golden-path-worker': 'svc', 'golden-path-agent': 'svc',
  'offering-database': 'db', 'offering-cache': 'cache', 'offering-queue': 'queue', 'offering-bucket': 'bucket', 'offering-model': 'model',
  external: 'edge', 'offering-gateway': 'edge',
  policy: 'att', 'offering-backup': 'att', 'offering-certificate': 'att',
  'gate-open': 'att', 'gate-closed': 'att',
  domain: 'ground', environment: 'ground', 'environment-offering': 'ground', ladder: 'ground', stage: 'ground', placement: 'ground', 'cluster-member': 'ground', owner: 'ground',
};
export const kindCls = (kind: string) => (FAMILY[kind] ? ` k-${FAMILY[kind]}` : '') + (kind === 'external' ? ' ext' : '') + (kind.startsWith('gate-') ? ' gate' : '');
// the models, drawn once per stage inside <defs> and placed with <use>
let DEFS: [string, Shape[]][] | null = null;
export const defs = () => (DEFS ||= Object.entries(M).map(([k, m]) => [k, m[3]()]));
export const EDGE_CLS = ['calls', 'called', 'consumes', 'provisions', 'delivers', 'other', 'breaking', 'track'] as const;
export const EDGE_COL: Record<string, string> = { calls: 'var(--c-accent)', called: toneColor('warn'), consumes: toneColor('reference'), provisions: 'var(--c-text-3)', delivers: toneColor('ok'), other: 'var(--c-edge)', breaking: toneColor('err'), track: 'var(--c-text-2)' };
export type St = 'ok' | 'attention' | 'unknown' | 'breaking';
// RC06: a model's state word, tone, badge glyph and order are the server's (pkg/facts States isoNode.state, isoNode.glyph)
export const stateGlyph = (st: St): string => wordOf('isoNode.glyph', st);
// RC40 (unified audit round 2 V43, cold test 18 R18-36), the one mark list: every mark a drawing puts on a block or its
// plate, with the words its tooltip and the Legend say. The Legend renders exactly this list (IsoStage; kit/Legend takes
// it too, re-exported by scenes.ts), and iso.test.ts fails a glyph a drawing draws that this list does not explain. edit: shown only while editing.
// tone: the class a legend draws the mark's sample in (the drawing's own marks, never a served state)
export type Mark = { k: string; g: string; text: string; edit?: boolean; tone?: string };
export const MARKS: readonly Mark[] = [
  { k: 'port', g: '◯', text: 'Ring at a block\'s corner: drag it onto another block to connect them', edit: true },
  { k: 'attention', g: '▲', text: 'Problem: select the block to see what needs a look' },
  { k: 'unknown', g: '?', text: 'Unknown: Pacto cannot read its state yet' },
  { k: 'breaking', g: '✕', text: 'Breaking, refused or failed: select the block to see why', tone: 'err' },
  { k: 'wait', g: '⧗', text: 'Published, not running here yet' },
  { k: 'backup-ok', g: '✓', text: 'Its newest backup succeeded', tone: 'ok' },
  { k: 'sel', g: '◇', text: 'Outline on the ground: the block you selected' },
  // R14-05 (RC10): the one proposed pattern, listed whenever a drawing draws something a draft proposes
  { k: 'proposed', g: '┈', text: 'Dotted outline: proposed in a draft, not published yet' },
];
export const markOf = (g: string) => MARKS.find((m) => m.g === g);
// R5-23 (RC40), the legend of a drawing read from the list it draws: the states, relations, marks and kinds of its own
// nodes and edges, so a legend never explains what the drawing does not show (and every mark drawn is in it). edges: the
// relation classes in the order a legend lists them; kinds: the model kinds drawn
export function legendOf(sc: Pick<Scene, 'nodes' | 'edges'>, edit = false, edges: readonly (readonly [string, string])[] = []) {
  const states = (['ok', 'attention', 'unknown', 'breaking'] as const).filter((st) => sc.nodes.some((n) => n.state === st));
  const drawn = sc.edges.map((e) => new Set(e.cls.split(' ')));
  const glyphs = new Set(sc.nodes.map((n) => n.glyph ?? stateGlyph(n.state)).filter(Boolean));
  const marks = MARKS.filter((m) => (m.edit ? edit : m.k === 'sel' ? sc.nodes.some((n) => (n as { sel?: boolean }).sel) : m.k === 'proposed' ? sc.nodes.some((n) => n.proposed) : glyphs.has(m.g)));
  return { states, edges: edges.filter(([c]) => drawn.some((d) => c.split(' ').every((w) => d.has(w)))), marks, kinds: new Set(sc.nodes.map((n) => n.kind)) };
}
// R7-31 (RC40): the marks a drawing draws, said in its caption from the same list (legendOf), so a ✕, ▲ or ? on a model
// explains itself where it is read, never only on hover or behind the Legend button
export function marksSaid(sc: Pick<Scene, 'nodes' | 'edges'>): string {
  const ms = legendOf(sc).marks.filter((m) => m.k !== 'sel');
  return ms.length ? ` ${ms.map((m) => `${m.g} ${m.text.replace(/:.*$/, '').toLowerCase()}`).join('; ')}.` : '';
}
// a model's name on its plate: one line, or two broken after a '-', '_', '.', '/' or space (#600 M15r), so a long name
// reads whole instead of ending in an ellipsis. RC39 (unified audit round 2 V39a): a token never breaks mid-string: a
// line holds whole tokens up to n (a single longer token stands whole, the plate widens), and what two lines cannot hold
// folds into '…' after the last whole token, never 'fee-calcul'
// audit r3 W31: a version (1.9.1, 1.9.0-preview.ab12) is one token, so no label breaks a version mid-number
export const tokensOf = (s: string) => s.match(/\d+(?:\.\d+)+(?:-[0-9A-Za-z.]+)?[-_/ ]*|[^-_./ ]+[-_./ ]*|[-_./ ]+/g) ?? [s];
export function plateLines(s: string, n = 22): [string] | [string, string] {
  if (s.length <= n) return [s];
  const t = tokensOf(s), fill = (from: number) => { let i = from, l = ''; while (i < t.length && (!l || (l + t[i]).trimEnd().length <= n)) l += t[i++]; return [l, i] as const; };
  const [a, i] = fill(0);
  if (i >= t.length) return [a.trimEnd()];
  const [b, j] = fill(i);
  return [a.trimEnd(), j >= t.length ? b.trimEnd() : `${b.replace(/[-_./ ]+$/, '')}…`];
}
// the model of an offering (#600 M16 phase 13c): its interface family (catalog/starter/interfaces) matched whole first,
// then a whole word of its name as the fallback, so 'author-api' is no identity and 'pay-agent' no sandbox; a neutral
// block for a kind with no model of its own
const OFF_FAM: Record<string, string> = { relational: 'database', keyvalue: 'cache', queue: 'queue', object: 'bucket', certificate: 'certificate', dns: 'dns', route: 'route',
  gateway: 'gateway', authentication: 'identity', secrets: 'secrets', telemetry: 'observability', backup: 'backup', agent: 'sandbox', cluster: 'cluster', model: 'model' };
const OFF_WORD: Record<string, string> = { ...OFF_FAM, agent: '', postgres: 'database', postgresql: 'database', mysql: 'database', database: 'database', db: 'database', rds: 'database',
  redis: 'cache', cache: 'cache', memcached: 'cache', kafka: 'queue', topic: 'queue', sqs: 'queue', rabbitmq: 'queue', bucket: 'bucket', s3: 'bucket', minio: 'bucket', objectstore: 'bucket', blob: 'bucket',
  cert: 'certificate', tls: 'certificate', ingress: 'route', auth: 'identity', oidc: 'identity', sso: 'identity', identity: 'identity', secret: 'secrets', vault: 'secrets',
  observability: 'observability', monitoring: 'observability', metrics: 'observability', logging: 'observability', tracing: 'observability', snapshot: 'backup',
  sandbox: 'sandbox', vcluster: 'cluster', llm: 'model' };
const ENV_WORD = new Set(['env', 'environment', 'namespace', 'preview']);
function offKindOfName(n: string) {
  const ws = n.toLowerCase().split(/[^a-z0-9]+/);
  const w = ws.find((x) => OFF_WORD[x]);
  return w ? 'offering-' + OFF_WORD[w] : ws.some((x) => ENV_WORD.has(x)) ? 'environment-offering' : '';
}
export const kindOfOffering = (n: string, fam = '') => (OFF_FAM[fam.toLowerCase()] ? 'offering-' + OFF_FAM[fam.toLowerCase()] : '') || offKindOfName(n) || 'offering';

/* ── Geometry for the label pass: every label, plate, platform name and model is a convex quad in SVG units ── */
export type Q = [number, number][];
const rectQ = (x: number, y: number, w: number, h: number): Q => [[x, y], [x + w, y], [x + w, y + h], [x, y + h]];
const aabb = (q: Q) => { let a = Infinity, b = Infinity, c = -Infinity, d = -Infinity; for (const [x, y] of q) { if (x < a) a = x; if (y < b) b = y; if (x > c) c = x; if (y > d) d = y; } return [a, b, c, d]; };
export const sat = (A: Q, B: Q) => { for (const Qd of [A, B]) for (let i = 0; i < Qd.length; i++) { const [x1, y1] = Qd[i], [x2, y2] = Qd[(i + 1) % Qd.length]; const nx = y2 - y1, ny = x1 - x2; let a0 = Infinity, a1 = -Infinity, b0 = Infinity, b1 = -Infinity; for (const [x, y] of A) { const p = x * nx + y * ny; a0 = Math.min(a0, p); a1 = Math.max(a1, p); } for (const [x, y] of B) { const p = x * nx + y * ny; b0 = Math.min(b0, p); b1 = Math.max(b1, p); } if (a1 <= b0 || b1 <= a0) return false; } return true; };
function Occ() { const L: { q: Q; b: number[]; id?: string }[] = []; return { add(q: Q, id?: string) { L.push({ q, b: aabb(q), id }); }, hit(q: Q, ignore?: string) { const b = aabb(q); for (const o of L) { if (o.id != null && o.id === ignore) continue; if (o.b[0] >= b[2] || o.b[2] <= b[0] || o.b[1] >= b[3] || o.b[3] <= b[1]) continue; if (sat(o.q, q)) return o; } return null; }, all: L }; }
const grow = (q: Q, m = 3): Q => [[q[0][0] - m, q[0][1] - m], [q[1][0] + m, q[1][1] - m], [q[2][0] + m, q[2][1] + m], [q[3][0] - m, q[3][1] + m]];
const autoPath = (a: number[], b: number[]) => (Math.abs(a[0] - b[0]) < 1e-6 || Math.abs(a[1] - b[1]) < 1e-6 ? [a, b] : [a, [b[0], a[1]], b]); // x first, then y
const PH = 0.5; // a step's least thickness

/* ── Scene input ── */
export type INode = {
  id?: number; kind: string; name: string; state: St; ent?: string; pk?: string; sub?: string; href?: string | null; act?: string; kl?: string;
  // stw: the state in the page's own words, for the tooltip (the builder's 'Not published yet' instead of Unknown)
  stw?: string;
  // glyph: the plate's and badge's mark in the page's own words, over the state's (the builder's ⧗ for published and not
  // running here yet, none for a draft, so a "?" never stands for something Pacto knows: cold test 12 m2)
  glyph?: string;
  key?: string; x?: number; y?: number; z?: number; scale?: number; sel?: boolean; quiet?: boolean; halo?: boolean; dim?: boolean; plate?: boolean; badge?: boolean; focus?: boolean;
  // an aggregate model ("+N more"): selecting it opens Scene.more[more] in the drawing's side panel
  more?: string;
  // proposed (R14-05, RC10): a draft's object not published yet, drawn in the one proposed pattern (dotted), never as live
  proposed?: boolean;
};
export type Flag = { text: string; cls?: string; href?: string; aria?: string };
// A platform with no h is a district (feedback 9): a flat patch on the ground with a dashed outline, its name on a
// signpost; one with h is a step that stands h tall (a ladder's environment). chip: what the signpost says after the name
// (a step's version that runs there; a district's count otherwise)
export type IPlat = { x: number; y: number; w: number; d: number; z?: number; h?: number; label: string; count?: number; chip?: string; nameAlways?: boolean; cls?: string; href?: string | null; drill?: string; verb?: string; aria?: string; title?: string; state?: St; out?: boolean; flags?: Flag[];
  // drop: the edit mode's surface a held box would move to, lit as the drop target
  drop?: boolean;
  // ent: the model entity the area draws (a cluster's districts on several steps share it); absent, the area is its own
  ent?: string };
// hover: a label another conduit of the same side already says; it waits for hover, never claiming space
// key and aria: an edge a person may pick (the canvas's connections), its id and its accessible name
export type IEdge = { key?: string; aria?: string; path?: number[][]; a?: number[]; b?: number[]; z?: number; cls: string; label?: string; ids?: string; short?: number; from0?: boolean; prefer?: number[]; move?: number; wd?: number; lab?: unknown; hover?: boolean };
// more: the lists an aggregate model opens in the side panel; far: the scene can draw one more hop (true: it does)
export type MoreItem = { name: string; href?: string | null; sub?: string; state: St };
// IsoEdit is the edit mode of a drawing (the canvas of Build): a model drags on the ground, a model's port drags onto
// another model to connect them, a palette item drops onto the stage or a model, keys act on a focused model and a
// conduit is picked
export type IsoEdit = {
  move: (n: INode, x: number, y: number, done: boolean) => void;
  // absent: models move but draw no port (a person who may not change the room)
  connect?: (from: INode, to: INode) => void;
  drop?: (e: DragEvent, at: INode | null, ground: [number, number]) => void;
  key?: (e: KeyboardEvent, n: INode) => boolean;
  // a click on a connection (no event) or a key on a focused one; true when the key was taken
  edge?: (key: string, e?: KeyboardEvent) => boolean;
};
// fresh: an edit mode scene nobody has changed yet (the builder before its first edit): every new one is framed whole
// keep: every model's name plate is drawn, never hidden for want of room (an edit mode drawing, cold test 5 C15): a plate
// that would touch another moves to the nearest free spot above or beside its model, else draws where it is; gen: the
// count of edits to what the drawing models, so the stage frames it again after each (cold test 5 C15)
export type Scene = { nodes: INode[]; plats: IPlat[]; edges: IEdge[]; label: string; note?: string; plates?: boolean; more?: Record<string, { title: string; items: MoreItem[]; note?: string }>; far?: boolean; fresh?: boolean; keep?: boolean; gen?: number;
  // focus: the model a person just placed or selected (its key): a scene too large to frame whole at the edit floor keeps it in view (cold test 13 M1)
  focus?: string };

/* ── Scene output: what IsoStage draws ── */
// ent (on every drawn object: area, signpost, model): the model entity it draws, for the one-object-per-entity check
export type OPlat = { cls: string; drop?: boolean; href?: string; drill?: string; aria?: string; title: string; faces: Shape[]; ent: string };
// a signpost (feedback 9): a screen-aligned plate on a post at a district's or a step's front corner, its name and a chip;
// tf places it (and scales it with the labels), zb is the box it zooms to, in SVG units; area: the index of the area it
// names (a cluster's areas on several steps share an entity, each is named on its own)
export type OSign = { cls: string; tf: string; w: number; h: number; text: string; chip?: { x: number; w: number; text: string }; stem: string; zb: number[]; title: string; ent: string; area: number };
export type OFlag = { cls: string; href?: string; aria?: string; x: number; y: number; w: number; h: number; tx: number; ty: number; text: string; stem: string };
export type OEdge = { key?: string; aria?: string; cls: string; ids: string; d: string; marker: string; wd?: number; mv?: number; lb: { hide: boolean; x: number; y: number; w: number; tx: number; ty: number; text: string; tf?: string } | null };
// text2: the second line of a long name (plateLines); ky: the baseline of the kind line under the name
// ld: the leader line from a plate the layout moved off a volume back to its model, in the plate's own units
export type OPlate = { cls: string; tf: string; w: number; ph: number; text: string; text2?: string; kl?: string; ky?: number; g?: string; gx: number; ld?: string };
export type ONode = { i: number; n: INode; ent: string; cls: string; aria: string | null; sel: string | null; tf: string; bdg: { tf: string; g: string } | null; plate: OPlate | null };
// occ: every shown label and model silhouette the collision pass placed (a model's id is 'n<id>'; a label has none)
// cut: a clip path (nonzero, its holes wound against the outer box) that holds everything but the models and their rings: the connections' hit areas, drawn
// above the name plates (a click on a line under a plate selects the line), never take a click meant for a model (cold
// test 5 B5); they paint nothing (views.css: stroke-opacity 0), so a label under one stays fully drawn (label-occlusion)
export type Layout = { vb: number[]; plats: OPlat[]; edges: OEdge[]; nodes: ONode[]; flags: OFlag[]; signs: OSign[]; occ: { q: Q; id?: string }[]; cut: string };

// How wide a label draws: measured on a hidden copy of its own markup, so every rule that reaches it counts (the copy
// estimated a width per character, and a plate's kind line, drawn in small capitals with letter spacing, ran under its
// state badge). Without layout (a test) measure.width answers, which a test replaces with the copy's estimates.
type Probe = 'name' | 'kl' | 'lb' | 'flag' | 'eng';
const FONT: Record<Exclude<Probe, 'eng'>, string> = { name: '500 12px', kl: '500 10.5px', lb: '500 11px', flag: '600 11.5px' };
let probe: Record<Probe, SVGTextElement> | null = null;
function probeOf(): typeof probe {
  if (probe?.name.isConnected) return probe;
  if (typeof document === 'undefined' || !document.body) return null;
  const NS = 'http://www.w3.org/2000/svg'; const el = (tag: string, cls: string, up: Element) => { const e = document.createElementNS(NS, tag); if (cls) e.setAttribute('class', cls); up.append(e); return e; };
  const svg = el('svg', 'iso-svg', document.body); svg.setAttribute('aria-hidden', 'true'); svg.setAttribute('style', 'position:absolute;visibility:hidden;inline-size:0;block-size:0;overflow:hidden;pointer-events:none');
  const pl = el('g', 'pl', el('g', 'iso-n', svg));
  const t = { name: el('text', '', pl), kl: el('text', 'k', pl), lb: el('text', '', el('g', 'lb', el('g', 'iso-e', svg))), flag: el('text', '', el('g', 'pl iso-flag', svg)), eng: el('text', '', el('g', 'iso-sign', svg)) } as Record<Probe, SVGTextElement>;
  if (typeof t.name.getComputedTextLength !== 'function') { svg.remove(); return null; }
  return (probe = t);
}
// audit r3 W31: a probe that lays out nothing (a rule hid it) answers 0, never a width: the font estimate stands in, so no
// label is laid out zero wide and drawn over its neighbour or cut
const tw = (s: string, k: Exclude<Probe, 'eng'>) => { if (!s) return 0; const p = probeOf(); if (!p) return measure.width(s, `${FONT[k]} system-ui`); p[k].textContent = s; return p[k].getComputedTextLength() || measure.width(s, `${FONT[k]} system-ui`); };
// a signpost's name as it draws (Plex Mono 500 at the label size); without layout, Plex Mono's advance (0.6em: 7.2px at 12px)
const engW = (s: string) => { const p = probeOf(); if (!p) return s.length * 7.2; const t = p.eng; t.textContent = s; return t.getComputedTextLength() || s.length * 7.2; };
// a link to the page it is on does nothing: it is no hit target
const away = (h?: string | null) => (h && (typeof location === 'undefined' || h !== location.hash) ? h : undefined);
const reduced = () => typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
const fmt0 = (n: number) => n.toLocaleString('en-US');

/* ── Scene: platforms, conduits, then models back to front, in one SVG. Labels go through one collision pass:
   a label that would touch another label, a model or a platform name slides along its conduit or waits for hover. ── */
// a model's accessible name holds the words its plate shows (axe label-content-name-mismatch): the name as the plate
// draws it, its second line, its state, and the whole name after them when the plate shortened it
// the entity a model draws: its own key, else its kind and name (an aggregate "+N more" is its list)
export const entOf = (n: INode) => n.ent || n.key || (n.more ? `more:${n.more}` : `${M[n.kind]?.[0] ?? n.kind}:${n.name}`);
// text diet (2026-12-29): a plate shows the name a reader needs at this zoom; its secondary words (offering, provider, owner,
// contract v1.7.0) are on hover (the tip and the model's accessible name say them), save a gate's state, which is what it is
const plateKl = (n: INode) => (/^gate/.test(n.kl ?? '') ? n.kl! : '');
const nodeName = (n: INode, shown = n.name) => `${M[n.kind][1]} ${shown}${n.kl ? ' ' + n.kl : ''}, ${wordOf('isoNode.state', n.state)}${shown !== n.name ? `, full name ${n.name}` : ''}`;
// ls: how much larger every label draws, so it stays readable in a drawing framed small (cold test 3, M12): each is laid
// out and checked for collisions at that size (IsoStage asks for it)
export function scene(sc: Scene, ls = 1): Layout {
  const { plats, nodes, edges } = sc; const labels = sc.plates !== false; const occ = Occ(); const vbq: Q[] = [];
  nodes.forEach((n, i) => { n.id ??= i; if (!M[n.kind]) n.kind = 'service'; });
  // conduits: world polylines with z, shortened at both ends so arrows show
  const EP = edges.map((e) => {
    let pp = (e.path || autoPath(e.a!, e.b!)).map((p) => [p[0], p[1], p[2] ?? (e.z ?? 0.02)]); pp = pp.filter((p, k) => !k || Math.hypot(p[0] - pp[k - 1][0], p[1] - pp[k - 1][1], p[2] - pp[k - 1][2]) > 1e-6);
    if (pp.length < 2) return null;
    const cut2 = (i: number, j: number, s: number) => { const a = pp[i], b = pp[j]; const L = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1; const t = Math.min(0.5, s / L); return [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t]; };
    const n = pp.length; const last = cut2(n - 1, n - 2, e.short ?? 0.55); const first = e.from0 === false ? pp[0] : cut2(0, 1, 0.45); pp[n - 1] = last; pp[0] = first;
    return { e, pp, d: 'M' + pp.map((p) => F2(P(p[0], p[1], p[2]))).join('L') };
  }).filter((x): x is NonNullable<typeof x> => !!x);
  // 0. labels never cover geometry (maintainer 2026-12-21): besides the models (1.), a step's two side faces and the track
  // are drawn objects a label keeps off (a label that would cover one moves, with a leader back to what it names); the
  // ground (a district, a step's top) is where a label may stand. Their id 'g' makes a plate move rather than wait for hover
  if (labels) {
    const sq = (a: V3[]): Q => a.map((v) => P(v[0], v[1], v[2]));
    for (const p of plats) if (p.h) { const z0 = (p.z || 0) - p.h, z1 = p.z || 0;
      occ.add(sq([[p.x, p.y + p.d, z1], [p.x + p.w, p.y + p.d, z1], [p.x + p.w, p.y + p.d, z0], [p.x, p.y + p.d, z0]]), 'g');
      occ.add(sq([[p.x + p.w, p.y, z1], [p.x + p.w, p.y + p.d, z1], [p.x + p.w, p.y + p.d, z0], [p.x + p.w, p.y, z0]]), 'g'); }
    for (const { e, pp } of EP) if (e.cls === 'track') for (let k = 1; k < pp.length; k++) { const [a, b] = [P(pp[k - 1][0], pp[k - 1][1], pp[k - 1][2]), P(pp[k][0], pp[k][1], pp[k][2])];
      const L = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1, nx = ((a[1] - b[1]) / L) * 5, ny = ((b[0] - a[0]) / L) * 5;
      occ.add([[a[0] + nx, a[1] + ny], [b[0] + nx, b[1] + ny], [b[0] - nx, b[1] - ny], [a[0] - nx, a[1] - ny]], 'g'); }
  }
  // 1. models occupy their silhouette
  const NQ = nodes.map((n) => { const [sx, sy] = P(n.x ?? 0, n.y ?? 0, n.z || 0); const s = n.scale || 1; const q = rectQ(sx - 0.56 * U * s, sy - 1.15 * U * s, 1.12 * U * s, 1.5 * U * s); vbq.push(q); if (labels) occ.add(q, 'n' + n.id); return { sx, sy, s }; });
  // 2. districts and steps (feedback 9): a district (no h) is a flat patch on the ground, drawn before every step and
  // nested patches after the patch they stand in (depth tints them stronger); a step stands h tall. Each one's name stands
  // on a signpost: a screen-aligned plate on a post at its front corner, slid along its two front edges to the first spot
  // no model or label holds, painted after every volume (IsoStage), so a volume never hides a name (feedback 7)
  const flat = (p: IPlat) => p.h == null;
  const inside = (o: IPlat, p: IPlat) => o !== p && o.x >= p.x && o.y >= p.y && o.x + o.w <= p.x + p.w && o.y + o.d <= p.y + p.d;
  // a patch's nesting depth orders the paint and tints it (a layout value, never a figure)
  const depth = (p: IPlat) => { let d = 0; for (const o of plats) if (flat(o) && inside(p, o)) d++; return d; };
  const SIGN_H = 20, POST = 8;
  const signs: OSign[] = [];
  const signOf = (p: IPlat, full: string, chip: string) => { const k = ls, z = p.z || 0;
    const nw = engW(full), cw = chip ? engW(chip) + 12 : 0, w = nw + 16 + (chip ? cw + 6 : 0), W = w * k, H = SIGN_H * k, post = POST * k;
    // from the front-left corner along the front edge, then up the front-right edge: the name stands where its members start
    const at: [number, number][] = []; for (let u = 0; u <= p.w + 1e-6; u += 0.4) at.push(P(p.x + u, p.y + p.d, z)); for (let u = 0.4; u <= p.d + 1e-6; u += 0.4) at.push(P(p.x + p.w, p.y + p.d - u, z));
    let best: [number, number, Q] | null = null;
    for (const above of flat(p) ? [true, false] : [false, true]) { // a step's name hangs in front of it, clear of what stands on it
      for (const [sx, sy] of at) { const q = rectQ(sx - W / 2, above ? sy - post - H : sy + post, W, H); if (!occ.hit(grow(q, 2))) { best = [sx, sy, q]; break; } } if (best) break; }
    // a crowded front: the plate stands in the nearest free space around the corner, in front of it, then beside it, its
    // post a leader back to the corner. R8-28 (RC39): it searches out to 20 cells before it gives up, so two signposts of a
    // crowded neighbourhood (a domain and a cluster) never stand on one spot at 1280
    const [cx, cy] = at[0]; const RING = [[0, 1], [-1, 0], [1, 0], [-1, 1], [1, 1], [0, -1]];
    for (let v = 1; !best && v <= 40; v++) for (const [dx, dy] of RING) { const o = v * 0.5 * U; const q = rectQ(dx ? (dx < 0 ? cx - W - o : cx + o) : cx - W / 2, dy > 0 ? cy + post + o : dy < 0 ? cy - post - H - o : cy - H / 2, W, H); if (!occ.hit(grow(q, 2))) { best = [cx, cy, q]; break; } }
    const [sx, sy, q] = best ?? [cx, cy, rectQ(cx - W / 2, cy - post - H, W, H)]; occ.add(q); vbq.push(q);
    const c = [P(p.x, p.y, z), P(p.x + p.w, p.y, z), P(p.x + p.w, p.y + p.d, z), P(p.x, p.y + p.d, z)], [a0, b0, a1, b1] = aabb([...c, ...(flat(p) ? [] : [P(p.x + p.w, p.y + p.d, z - p.h!)])]);
    const top = q[0][1], bot = q[2][1];
    return { cls: `iso-sign${flat(p) ? '' : ' step'}${p.cls ? ' ' + p.cls : ''}${p.state && !is('isoNode.state', p.state, 'fine') ? ' s-' + p.state : ''}`, tf: `translate(${f1(q[0][0])},${f1(top)})${k !== 1 ? ` scale(${+k.toFixed(3)})` : ''}`, w: f1(w), h: SIGN_H, text: full,
      ...(chip ? { chip: { x: f1(nw + 14), w: f1(cw), text: chip } } : {}), stem: `M${f1(sx)},${f1(sy)}L${f1(Math.min(Math.max(sx, q[0][0]), q[1][0]))},${f1(Math.min(Math.max(sy, top), bot))}`, zb: [a0, b0, a1 - a0, b1 - b0].map(f1), title: `Zoom to ${full}${chip ? ` ${chip}` : ''}${p.title && p.title !== full ? ` · ${p.title}` : ''}` } satisfies Omit<OSign, 'ent' | 'area'>; }; // the name carries the chip it shows (axe label-content-name-mismatch)
  // a district standing on a step (a cluster in an environment, z above 0) draws after every step
  const PS = plats.map((p, i) => [p, i, flat(p) ? (p.z ? 1e6 : 0) + depth(p) : 1e5] as const).sort((a, b) => a[2] - b[2] || a[0].x + a[0].y - (b[0].x + b[0].y)).map(([p, i, dep]): OPlat => {
    const z0 = p.z || 0, h = p.h ?? 0; [[p.x, p.y], [p.x + p.w, p.y], [p.x, p.y + p.d], [p.x + p.w, p.y + p.d]].forEach(([x, y]) => { const [a, b] = P(x, y, z0); const [c, d] = P(x, y, z0 - h); vbq.push(rectQ(a, b, 0.1, 0.1), rectQ(c, d, 0.1, 0.1)); });
    // one figure, one place (2026-12-29): a signpost names its group, never a count of it (the group's page counts it)
    const chip = p.chip ?? '', full = p.label + (p.chip == null && p.count != null ? ` · ${fmt0(p.count)}` : '');
    const ent = p.ent || `area:${i}`;
    if (p.label && (labels || p.nameAlways)) signs.push({ ...signOf(p, p.label, chip), ent, area: i });
    const href = away(p.href);
    const cls = `iso-p${flat(p) ? ` district d${Math.min(dep, 2)}` : ''}${p.out ? ' out' : ''}${p.drill ? ' drill' : ''}${p.cls ? ' ' + p.cls : ''}${href ? ' hit' : ''}${p.state && !is('isoNode.state', p.state, 'fine') ? ' s-' + p.state : ''}`;
    const faces = flat(p) ? [pg([[p.x, p.y, z0], [p.x + p.w, p.y, z0], [p.x + p.w, p.y + p.d, z0], [p.x, p.y + p.d, z0]], 'qt')] : box(p.x, p.y, z0 - h, p.w, p.d, h);
    return { cls, drop: p.drop, href, drill: p.drill, aria: href ? p.aria || p.label : p.drill ? `${p.verb || 'Open'} ${p.label}${p.count != null ? `: ${p.count}` : ''}` : undefined, title: p.title || full, faces, ent };
  });
  // 2b. flags on a platform (the "now" marker, a "+N clusters" chip): a pill above the platform, placed before any plate claims the space
  const FL = plats.flatMap((p) => (p.flags || []).map((f): OFlag => { const z = p.z || 0; const w = tw(f.text, 'flag') + 18, h = 20; let best: [number, number, Q] | null = null;
    for (let u = 0.5; !best && u <= p.w - 0.3; u += 0.3) for (const v of [0.4, p.d / 2, p.d - 0.4]) { const [sx, sy] = P(p.x + u, p.y + v, z); const q = rectQ(sx - 8, sy - 34, w, h); if (!occ.hit(grow(q, 2))) { best = [sx, sy, q]; break; } }
    // a crowded platform (a district's signpost on its front): the pill rises on a longer stem until it is clear
    if (!best) { const [a, b] = P(p.x + 0.5, p.y + 0.4, z); for (let v = 1; !best && v <= 12; v++) { const q = rectQ(a - 8, b - 34 - v * 0.5 * U, w, h); if (!occ.hit(grow(q, 2))) best = [a, b, q]; } best ??= [a, b, rectQ(a - 8, b - 34, w, h)]; } const [sx, sy, q] = best; occ.add(q); vbq.push(q);
    const fh = away(f.href); return { cls: `pl iso-flag ${f.cls || ''}`, href: fh, aria: fh ? f.aria || f.text : undefined, x: f1(q[0][0]), y: f1(q[0][1]), w: f1(w), h, tx: f1(q[0][0] + w / 2), ty: f1(q[0][1] + 14), text: f.text, stem: `M${f1(sx)},${f1(sy)}V${f1(q[0][1] + h)}` }; }));
  // 3. plates float above their model, worst state and selection first; a plate that would touch waits for hover
  const order = nodes.map((_, i) => i).sort((a, b) => (nodes[a].quiet ? 1 : 0) - (nodes[b].quiet ? 1 : 0) || (nodes[b].sel ? 1 : 0) - (nodes[a].sel ? 1 : 0) || rankOf('isoNode.state', nodes[a].state) - rankOf('isoNode.state', nodes[b].state));
  // keep (cold test 5 C15): a plate that would touch moves up, then beside its model, by its own size; past those it draws
  // where it is, never hidden
  // the near places first, then further out: a crowded scene (a district's signpost beside the model) still finds one
  const NUDGE = [[0, -1], [-0.6, -1], [0.6, -1], [0, -2], [-1.1, 0], [1.1, 0], [-1.1, -1], [1.1, -1], [0, -3], [-1.1, -2], [1.1, -2], [0, 1], [-1.1, 1], [1.1, 1]];
  const plate: Record<number, OPlate> = {}; const plq: Q[] = []; for (const i of order) { const n = nodes[i]; if (!labels || n.plate === false) continue; const { sx, sy, s } = NQ[i];
    const NL = plateLines(n.name); const w = Math.max(...NL.map((l) => tw(l, 'name')), tw(plateKl(n), 'kl')) + ((n.glyph ?? stateGlyph(n.state)) ? 32 : 18); const ph = 19 + (NL.length - 1) * 13 + (plateKl(n) ? 13 : 0);
    let px = sx - (w * ls) / 2, top = sy - (1.15 * U + 6) * s - ph * ls, q = rectQ(px, top, w * ls, ph * ls);
    // a plate a volume would cover (another model) moves off it, with a leader line back to its model, in every drawing
    // (feedback 7); one only another label holds moves in the edit mode and otherwise waits for hover
    const hit = occ.hit(grow(q, 2), 'n' + n.id); let hide = !!hit, ld: string | undefined;
    if (hit && (sc.keep || hit.id)) { const free = ([x, y]: number[]) => !occ.hit(grow(rectQ(x, y, w * ls, ph * ls), 2), sc.keep ? 'n' + n.id : undefined);
      // R9-29 (RC39): past the near places the plate searches rings around its model, half a plate a step, out to 8 rings,
      // before it gives up, so a plate never draws over another one a crowded drawing (a CVE's affected services) holds
      const ring = () => { for (let r = 1; r <= 8; r++) for (let dy = -r; dy <= r; dy++) for (let dx = -r; dx <= r; dx++) { if (Math.max(Math.abs(dx), Math.abs(dy)) !== r) continue; const c = [px + dx * (w * ls + 4) * 0.5, top + dy * (ph * ls + 4) * 0.5]; if (free(c)) return c; } return undefined; };
      const near = NUDGE.map(([dx, dy]) => [px + dx * (w * ls + 4), top + dy * (ph * ls + 4)]).find(free), at = near ?? ring();
      if (at) { const [ox, oy] = [px, top]; [px, top] = at; q = rectQ(px, top, w * ls, ph * ls); hide = false; if (hit.id || !near) ld = `M${f1(w / 2)},${f1(ph)}L${f1((ox - px) / ls + w / 2)},${f1((oy - top) / ls + ph)}`; } else if (sc.keep) hide = false; }
    if (!hide) { occ.add(q); vbq.push(q); plq.push(q); }
    plate[i] = { cls: `pl${hide ? ' hide' : ''}${n.quiet ? ' q' : ''}`, tf: `translate(${f1(px)},${f1(top)})${ls !== 1 ? ` scale(${+ls.toFixed(3)})` : ''}`, w: f1(w), ph, text: NL[0], ...(NL[1] ? { text2: NL[1] } : {}), kl: plateKl(n) || undefined, ...(n.kl ? { ky: 27 + (NL.length - 1) * 13 } : {}), g: n.glyph ?? stateGlyph(n.state), gx: f1(w - 11), ...(ld ? { ld } : {}) }; }
  // 4. edge labels slide along their conduit to the first free spot
  const ED = EP.map(({ e, pp, d }): OEdge => {
    let lb: OEdge['lb'] = null; if (e.label && labels) { const w = tw(e.label, 'lb') + 14;
      // a hover label claims no space: drawn hidden, shown while its conduit is lit, at the first spot along it that no
      // plate, model or shown label covers (the middle when none is free)
      const prefer = e.prefer || [0.5, 0.38, 0.62, 0.28, 0.72, 0.18, 0.82, 0.1, 0.9];
      const seg: number[] = []; let tot = 0; for (let k = 1; k < pp.length; k++) { const l = Math.hypot(pp[k][0] - pp[k - 1][0], pp[k][1] - pp[k - 1][1]); seg.push(l); tot += l; }
      const at = (f: number) => { let r = f * tot, k = 0; while (k < seg.length - 1 && r > seg[k]) { r -= seg[k]; k++; } const t = seg[k] ? r / seg[k] : 0; const a = pp[k], b = pp[k + 1]; return P(a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t); };
      // cold test 13 M1 (round 12 edge routing around labels): no free spot on the conduit itself, the label stands just above
      // or below it, never under a plate
      let best: [number, number, Q] | null = null; for (const dy of [0, -19, 19]) { for (const f of prefer) { const [mx, y0] = at(f), my = y0 + dy * ls; const q = rectQ(mx - (w * ls) / 2, my - 8.5 * ls, w * ls, 17 * ls); if (!occ.hit(grow(q, 2))) { best = [mx, my, q]; break; } } if (best) break; }
      const [mx, my] = best || at(0.5); if (best && !e.hover) { occ.add(best[2]); vbq.push(best[2]); }
      lb = { hide: !best || !!e.hover, x: f1(mx - w / 2), y: f1(my - 8.5), w: f1(w), tx: f1(mx), ty: f1(my + 4), text: e.label, ...(ls !== 1 ? { tf: `matrix(${+ls.toFixed(3)},0,0,${+ls.toFixed(3)},${f1(mx * (1 - ls))},${f1(my * (1 - ls))})` } : {}) }; }
    return { ...(e.key ? { key: e.key, aria: e.aria } : {}), cls: e.cls, ids: e.ids || '', d, marker: e.cls.split(' ')[0], wd: e.wd, mv: e.move && !reduced() ? e.move : undefined, lb };
  });
  const ND = nodes.map((n, i) => [n, i] as const).sort((a, b) => (a[0].x ?? 0) + (a[0].y ?? 0) - ((b[0].x ?? 0) + (b[0].y ?? 0)) || (a[0].z || 0) - (b[0].z || 0)).map(([n, i]): ONode => {
    const { sx, sy, s } = NQ[i]; const z = n.z || 0; const x = n.x ?? 0, y = n.y ?? 0;
    const sel = n.sel ? pts([[x - .62, y - .62, z + .005], [x + .62, y - .62, z + .005], [x + .62, y + .62, z + .005], [x - .62, y + .62, z + .005]]) : null;
    const g = n.glyph ?? stateGlyph(n.state); const bdg = !plate[i] && g && n.badge !== false ? { tf: `translate(${f1(sx + 0.7 * U * s)},${f1(sy - 1.2 * U * s)})`, g } : null;
    return { i, n, ent: entOf(n), cls: `iso-n s-${n.state}${kindCls(n.kind)}${n.halo ? ' halo' : ''}${n.dim ? ' dim' : ''}${n.proposed ? ' proposed' : ''}`, aria: n.focus === false || (n.href && !away(n.href)) ? null : nodeName(n, plate[i] && plate[i].text + (plate[i].text2 ? (/[-_./]$/.test(plate[i].text) ? '' : ' ') + plate[i].text2 : '')), sel, tf: `translate(${f1(sx)},${f1(sy)})${s !== 1 ? ` scale(${s})` : ''}`, bdg, plate: plate[i] ?? null };
  });
  let a = Infinity, b = Infinity, c = -Infinity, dd = -Infinity; for (const q of vbq) { const [x0, y0, x1, y1] = aabb(q); a = Math.min(a, x0); b = Math.min(b, y0); c = Math.max(c, x1); dd = Math.max(dd, y1); }
  if (!vbq.length) { a = b = 0; c = dd = 100; }
  const pad = 28; const vb = [a - pad, b - pad, c - a + 2 * pad, dd - b + 2 * pad].map(f1);
  // the hit areas' clip: the whole drawing less each model's silhouette, its ring (IsoStage draws the ring here) and its
  // plate (cold test 17 M2: a conduit's hit area over a block's name took the click meant for the block)
  // each hole winds against the outer box, so with the nonzero rule two holes that overlap stay holes
  const hole = (x: number, y: number, w: number, h: number) => `M${f1(x)},${f1(y)}v${f1(h)}h${f1(w)}v${f1(-h)}Z`;
  const cut = `M${f1(a - 1e4)},${f1(b - 1e4)}H${f1(c + 1e4)}V${f1(dd + 1e4)}H${f1(a - 1e4)}Z` + nodes.map((n, i) => { const { sx, sy, s } = NQ[i]; const [rx, ry] = P((n.x ?? 0) + 0.55, (n.y ?? 0) - 0.55, 0.3); return hole(sx - 0.56 * U * s, sy - 1.15 * U * s, 1.12 * U * s, 1.5 * U * s) + hole(rx - 13, ry - 13, 26, 26); }).join('') + plq.map((q) => { const [x0, y0, x1, y1] = aabb(q); return hole(x0, y0, x1 - x0, y1 - y0); }).join('');
  return { vb, plats: PS, edges: ED, nodes: ND, flags: FL, signs, occ: occ.all, cut };
}

/* ── Grid packing on a platform ── */
export const pack = (items: INode[], x0: number, y0: number, cols: number, sp = 2.9, pad = 1.3) => { cols = Math.max(1, Math.min(cols, items.length)); items.forEach((it, i) => { it.x = x0 + pad + (i % cols) * sp; it.y = y0 + pad + Math.floor(i / cols) * sp; }); const rows = Math.ceil(items.length / cols) || 1; return { x: x0, y: y0, w: Math.max(3.4, (cols - 1) * sp + 2 * pad), d: (rows - 1) * sp + 2 * pad + 0.5 }; }; // ponytail: 3.4 is the narrowest platform an engraved name fits on

/* ── Platforms in a block (#600 M15n2): each group a platform holding its models in a near-square grid, wide enough for
   its engraved name, and the platforms shelf-packed in rows no wider than the block's square side, so a block of many
   groups stays compact (never one platform per group in a line). One pure function; the scenes only route conduits. ── */
export type Group = { label: string; ns: INode[]; extra?: Partial<IPlat> };
export const nameUnits = (s: string) => s.length * 0.36 + 0.8; // ponytail: small capitals at up to 10 px a character, over U
export function blocks(groups: Group[], x0: number, y0: number, sp = 2.9, pad = 1.3, gap = 1.2) {
  const dim = groups.map((g) => { const cols = Math.ceil(Math.sqrt(g.ns.length)) || 1, rows = Math.ceil(g.ns.length / cols) || 1;
    const name = g.label + (g.extra?.count != null ? ` · ${fmt0(g.extra.count)}` : '');
    return { cols, w: Math.max(3.4, (cols - 1) * sp + 2 * pad, nameUnits(name)), d: (rows - 1) * sp + 2 * pad + 0.5 }; });
  const side = Math.max(0, ...dim.map((d) => d.w), Math.sqrt(dim.reduce((a, d) => a + (d.w + gap) * (d.d + gap), 0)));
  const plats: IPlat[] = []; let x = x0, y = y0, row = 0, W = 0;
  groups.forEach((g, i) => { const { cols, w, d } = dim[i];
    if (x > x0 && x + w > x0 + side + 1e-6) { x = x0; y += row + gap; row = 0; }
    const p = pack(g.ns, x, y, cols, sp, pad); plats.push({ ...p, w, label: g.label, ...g.extra }); x += w + gap; row = Math.max(row, d); W = Math.max(W, x - gap - x0); });
  return { plats, w: W, h: groups.length ? y + row - y0 : 0 };
}

/* ── A layout's shape (#600 M15n2): the aspect ratio of what it draws and the share of that box its platforms and models
   ink, sampled on a grid. The cardinality checks bound both, so a drawing never spends its area on a thin line. ── */
export function shapeOf(L: Layout, n = 48) {
  const polys = L.plats.flatMap((p) => p.faces.flatMap((f) => (f.e === 'polygon' && f.c.startsWith('qt') ? [f.p.split(' ').map((xy) => xy.split(',').map(Number))] : [])));
  const rects = L.nodes.map((o) => { const m = /translate\(([-\d.]+),([-\d.]+)\)/.exec(o.tf)!; return silhouette(+m[1], +m[2], o.n.scale || 1); });
  return inkOf(polys, rects, n);
}
// a model's silhouette at its ground point (x, y), scaled by k: the box the shape and ink sampler counts
export const silhouette = (x: number, y: number, k = 1) => [x - 0.56 * U * k, y - 1.15 * U * k, x + 0.56 * U * k, y + 0.35 * U * k];
// inkOf: the aspect ratio of the box the platform tops (polys) and model silhouettes (rects) span, and the share of it
// they ink, sampled on an n by n grid; the one sampler the unit layout checks and the browser checks (e2e/iso-overlap.ts) use
export function inkOf(polys: number[][][], rects: number[][], n = 48) {
  let a = Infinity, b = Infinity, c = -Infinity, d = -Infinity;
  for (const P of polys) for (const [x, y] of P) { a = Math.min(a, x); b = Math.min(b, y); c = Math.max(c, x); d = Math.max(d, y); }
  for (const [x0, y0, x1, y1] of rects) { a = Math.min(a, x0); b = Math.min(b, y0); c = Math.max(c, x1); d = Math.max(d, y1); }
  if (!(c > a && d > b)) return { aspect: 1, ink: 1 };
  const inPoly = (P: number[][], x: number, y: number) => { let k = false; for (let i = 0, j = P.length - 1; i < P.length; j = i++) { const [xi, yi] = P[i], [xj, yj] = P[j]; if ((yi > y) !== (yj > y) && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) k = !k; } return k; };
  let hit = 0;
  for (let i = 0; i < n; i++) for (let j = 0; j < n; j++) { const x = a + ((i + 0.5) * (c - a)) / n, y = b + ((j + 0.5) * (d - b)) / n;
    if (rects.some(([x0, y0, x1, y1]) => x >= x0 && x <= x1 && y >= y0 && y <= y1) || polys.some((P) => inPoly(P, x, y))) hit++; }
  return { aspect: Math.max((c - a) / (d - b), (d - b) / (c - a)), ink: hit / (n * n) };
}
// the bounds the cardinality checks hold every isometric drawing to (e2e/iso-overlap.ts reads them from here)
export const SHAPE = { aspect: 4, ink: 0.15 };

/* ── Delivery as one nested composition, shared by every scene that draws it (feedback 7, maintainer 2026-12-21): the
   ladder is a district on the ground, each environment one step on it in promotion order, left to right, named on its
   signpost. A step stands one notch above the one before and nothing else: height encodes the order only, capped low. A
   track runs along the front of every step to the next, rising at the riser with an arrow; each gate is a barrier across
   the track at the end of the step before the one it holds, raised when open, lowered when closed or waiting, lowered in
   the error tone when failed, and it opens that gate.
   One drawn object per model entity (the one rule of every drawing of environments, clusters and services): a cluster in
   an environment is one district on its step, named on its own signpost (each district is a distinct cluster ×
   environment, so a later one never sits unnamed); a cluster that serves several steps keeps its row from step to step,
   so its districts read as one band. The service
   is one object on that district: its Stage and the targets it runs as there are the same entity (stand), so the first
   of them is drawn and the rest only add to its tooltip.
   now: index of the step the revision stands on (-1: none yet; undefined: no progress drawn).
   expanded: the Stage page's view of the same ladder: every cluster (no "+N clusters" chip); the summary scenes show 3
   clusters per step. ── */
// runs: what runs on the step, said on its signpost when no object on the step says it ('v1.2.0'; absent, a ladder no
// service follows here, says nothing); gate: the gates on the way into the step
export type Rung = { env: INode; gate?: INode | null; runs?: string; stages?: { n: INode; cluster: string }[]; clusters?: INode[]; targets?: { n: INode; cluster: string }[]; moreHref?: string };
export type StackIn = { add: (n: INode) => INode; plats: IPlat[]; edges: IEdge[]; x0?: number; y0?: number; ladder: INode; label?: string; agent?: INode | null; rungs: Rung[]; now?: number; expanded?: boolean };
// rowsOf: each step's shown clusters on rows, a cluster keeping the row it had on the step before when that row is free,
// so a cluster that serves several steps draws as one band; past max a step folds the rest into its "+N clusters" chip
export function rowsOf(rungs: Rung[], max: number): { rows: (INode | null)[][]; more: number[]; n: number } {
  let prev: (INode | null)[] = []; const more: number[] = [];
  const rows = rungs.map((r) => {
    const cs = (r.clusters || []).slice(0, max); more.push((r.clusters || []).length - cs.length);
    const row: (INode | null)[] = []; const rest: INode[] = [];
    cs.forEach((c) => { const k = prev.findIndex((p) => p?.name === c.name); if (k >= 0 && k < cs.length && !row[k]) row[k] = c; else rest.push(c); });
    rest.forEach((c) => { let k = 0; while (row[k]) k++; row[k] = c; });
    for (let k = 0; k < row.length; k++) row[k] ??= null;
    return (prev = row);
  });
  return { rows, more, n: Math.max(0, ...rows.map((r) => r.length)) };
}
export function ladderStack({ add, plats, edges, x0 = 0, y0 = 0, ladder, label = 'Ladder', agent, rungs, now, expanded }: StackIn) {
  // APRON: the free front of each step, the track's lane and room to spare, so the step itself shows (and takes a click)
  // in front of its clusters at any zoom: at 1.2 a phone's far view left it no point on top of the cluster, the track and
  // the stems (crawl, x-build-ladder at 390 px)
  const SP = 2.5, PAD = 1.2, IN = 0.35, GW = 1.4, GX = 0.6, APRON = 2, MAXC = expanded ? Infinity : 3; // SP: one cluster row; GW: the end of a step a barrier stands on; GX: the gap the track ramps across
  const RISE = Math.min(0.25, 1 / Math.max(1, rungs.length)); // ponytail: one notch per step, the whole ladder at most one unit tall
  const C = rowsOf(rungs, MAXC); const NR = Math.max(agent ? 2 : 1, C.n);
  const D = (NR - 1) * SP + 2 * PAD + APRON, Y = (r: number) => y0 + IN + PAD + r * SP, yT = y0 + IN + D - 0.55; // yT: the track, in front of every row
  const prog = (i: number) => (now === undefined ? '' : i < now ? ' reached' : i === now ? ' now' : ' ahead');
  const at = (n: INode, x: number, r: number, z: number, i?: number) => { const bad = !!n.state && !is('isoNode.state', n.state, 'fine'); return add(Object.assign(n, { x, y: Y(r), z, kl: n.kind === 'policy' || n.kind === 'ladder' ? n.kl : '', halo: bad || n.halo, quiet: n.quiet ?? !bad, dim: !bad && i !== undefined && prog(i) === ' ahead' })); };
  const link = (a: INode, b: INode) => edges.push({ path: [[a.x!, a.y!, a.z! + 0.02], [b.x!, b.y!, b.z! + 0.02]], cls: 'delivers', label: '', ids: `${a.id} ${b.id}` });
  const head = at(ladder, x0 + IN + PAD, 0, 0); const ag = agent ? at(agent, head.x!, 1, 0) : null;
  let x = x0 + IN + 2 * PAD + 0.6; let first: INode | null = null; let prev: { x: number; w: number; z: number } | null = null;
  rungs.forEach((r, i) => {
    const z = RISE * (i + 1), e = r.env, gNext = !!rungs[i + 1]?.gate, w = 2 * PAD + (gNext ? GW : 0); let drawn = 0;
    C.rows[i].forEach((c, k) => { if (!c) return;
      // the cluster in this environment: one district on the step, named on its own signpost
      plats.push({ x: x + 0.3, y: Y(k) - PAD + 0.3, w: 2 * PAD - 0.6, d: 2 * PAD - 0.6, z, label: c.name, nameAlways: true, cls: 'cluster' + prog(i), href: c.href, state: c.state, ent: `cluster:${c.name}`,
        aria: `Cluster ${c.name} in ${e.name}${c.href ? ': select to open it' : ''}`, title: `Cluster ${c.name} in ${e.name} · ${c.sub || 'cluster'}` });
      // the service there: its Stage, else the target it runs as; the rest are the same entity and fold into its tooltip
      const on = [...(r.stages || []).filter((s) => s.cluster === c.name), ...(r.targets || []).filter((t) => t.cluster === c.name)].map((s) => s.n);
      if (!on.length) return;
      const n = on[0], also = [...new Set(on.slice(1).map((o) => o.sub?.split(' · ').at(-1) || o.name))];
      at(Object.assign(n, { quiet: false, sub: [n.sub, ...also].filter(Boolean).join(' · ') }), x + PAD, k, z, i); first ||= n; drawn++;
    });
    const flags: Flag[] = []; const more = C.more[i];
    if (more > 0) flags.push({ text: `+${more === 1 ? '1 cluster' : more + ' clusters'}`, href: r.moreHref || '#/build/path/clusters', aria: `${more} more clusters in ${e.name}: open them` });
    // the track from the step before: along its front, up the riser with an arrow, onto this step; its gate a barrier across it
    if (prev) {
      edges.push({ path: [[prev.x + 0.4, yT, prev.z + 0.01], [prev.x + prev.w, yT, prev.z + 0.01], [x, yT, z + 0.01], [x + 0.9, yT, z + 0.01]], cls: 'track', label: '', ids: '', from0: false, short: 0.05 });
      if (r.gate) { const g = r.gate, word = g.stw ?? wordOf('isoGate.state', g.state), nx = now !== undefined && i === now + 1;
        add(Object.assign(g, { kind: is('isoGate.state', g.state, 'open') ? 'gate-open' : 'gate-closed', x: prev.x + prev.w - GW / 2, y: yT, z: prev.z, kl: `gate · ${word}${nx ? ' · next' : ''}`, halo: !is('isoGate.state', g.state, 'open'), quiet: false, dim: false, focus: true })); }
    }
    plats.push({ x, y: y0 + IN, w, d: D, z, h: z, label: e.name, chip: drawn ? undefined : r.runs, nameAlways: true, cls: 'rung' + prog(i) + (e.proposed ? ' proposed' : ''), href: e.href, state: e.state, flags, ent: `env:${e.name}`,
      aria: `Environment ${e.name}, step ${i + 1}${e.proposed ? ', proposed, not published' : ''}${prog(i) ? ', ' + prog(i).trim() : ''}${e.act ? ': ' + e.act : ''}`, title: `${e.name}${r.runs ? ' · runs ' + r.runs : ''} · ${e.sub || 'environment'}` });
    prev = { x, w, z }; x += w + GX;
  });
  if (ag && first) link(ag, first);
  const W = x - GX + IN - x0; plats.push({ x: x0, y: y0, w: W, d: D + 2 * IN, label, cls: 'base', ent: `ladder-area:${label}` });
  return { head, w: W, d: D + 2 * IN };
}
