import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { EDGE_DASH, MIN_FONT, NODE_DASH, severityGlyph, lineContrast, onFontsLoaded, placeEdges, placeNodes, render, type DrawnLabel, type Palette, type Scene } from './render';
import { mapAnswer, nodesPage, recordingContext, type Call } from './testkit';
import type { MapEdge, MapGroup, MapNode } from './lens';
import { L2, L3, kForGap } from './view';
import { themeMaps } from '../../app/styles/wcag';

const P: Palette = {
  bg: 'bg', raised: 'raised', border: 'border', borderStrong: 'strong', text: 'text', text2: 'text2', text3: 'text3',
  ok: 'ok', warn: 'warn', err: 'err', info: 'info', neutral: 'neutral', accent: 'accent', errBg: 'errBg',
  sans: 'sans', display: 'display', dark: true,
};

function scene(k: number, over: Partial<Scene> = {}): Scene {
  const a = mapAnswer();
  return { groups: a.groups!, ribbons: a.ribbons!, nodes: [], view: { k, tx: 400, ty: 250 }, w: 800, h: 500, dpr: 1, palette: P, lens: 'both', groupBy: 'domain', ...over };
}

function withNodes(k: number, nodes: Partial<MapNode>[], over: Partial<Scene> = {}, edges: MapEdge[] = []): Scene {
  const s = scene(k, over);
  const g = s.groups[0];
  const page = { group: g.key, total: nodes.length, complete: true, edges, nodes: nodesPage(g.key, nodes).nodes! };
  const placed = placeNodes(g, page, s.lens);
  return { ...s, nodes: placed, edges: placeEdges(page, placed) };
}

/** Zoom factors for the Names and Details levels, past their crossfades. */
const K2 = kForGap(L2 * 1.3), K3 = kForGap(L3 * 1.2);
const texts = (calls: Call[]) => calls.filter((c) => c.name === 'fillText').map((c) => String(c.args[0]));
/** The fills of dots: arcs or rects filled right after. */
const fillsOf = (calls: Call[]) => calls.filter((c) => c.name === 'fill');
const overlap = (a: DrawnLabel, b: DrawnLabel) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
/** strokes made right after a path of straight segments: edges inside a group. */
function lineStrokes(calls: Call[]): Call[] {
  const out: Call[] = [];
  let line = false;
  for (const c of calls) {
    if (c.name === 'beginPath') line = false;
    if (c.name === 'lineTo') line = true;
    if (c.name === 'stroke' && line) out.push(c);
  }
  return out;
}

/** strokes made right after a path that holds a quadratic curve: the ribbons. */
function ribbonStrokes(calls: Call[]): Call[] {
  const out: Call[] = [];
  let curve = false;
  for (const c of calls) {
    if (c.name === 'beginPath') curve = false;
    if (c.name === 'quadraticCurveTo') curve = true;
    if (c.name === 'stroke' && curve) out.push(c);
  }
  return out;
}

describe('fleet map render', () => {
  it('L0 draws one bubble per group with ring and pills', () => {
    const ctx = recordingContext();
    const res = render(ctx, scene(0.8));
    const arcs = ctx.calls.filter((c) => c.name === 'arc');
    // payments R = 40 * 0.8, checkout R = 30 * 0.8, each one bubble and one ring around it.
    for (const R of [32, 24]) {
      expect(arcs.filter((c) => c.args[2] === R)).toHaveLength(1);
      expect(arcs.filter((c) => c.args[2] === R + 3.5).length).toBeGreaterThanOrEqual(1);
    }
    // The matched share is a solid arc over part of the ring: 75% for payments.
    const share = arcs.find((c) => c.args[2] === 35.5 && c.args[3] === -Math.PI / 2);
    expect(share?.args[4]).toBeCloseTo(-Math.PI / 2 + Math.PI * 1.5);
    // Pills carry a glyph and a count, so severity never reads by colour alone.
    const texts = ctx.calls.filter((c) => c.name === 'fillText').map((c) => c.args[0]);
    expect(texts).toEqual(expect.arrayContaining(['✕ 2', '▲ 3', 'Payments', 'Checkout']));
    // text diet (2026-12-29): a bubble names its group; its count and match are its tip's and its page's
    expect(texts.some((t) => /\bservices?$|% match$/.test(String(t)))).toBe(false);
    expect(ctx.calls.filter((c) => c.name === 'roundRect')).toHaveLength(2);
    expect(res.nodes).toBe(0);
    expect(res.labels.every((l) => l.size >= MIN_FONT)).toBe(true);
  });

  it('L1 colours only problem dots', () => {
    const healthy = recordingContext();
    render(healthy, withNodes(1.5, [{}, {}, { severity: 'info' }]));
    const dotFills = (calls: Call[]) => calls.filter((c) => c.name === 'fill').map((c) => c.fillStyle);
    expect(dotFills(healthy.calls)).toContain('text3');
    expect(dotFills(healthy.calls)).not.toContain('err');
    expect(dotFills(healthy.calls)).not.toContain('warn');

    const sick = recordingContext();
    const res = render(sick, withNodes(1.5, [{}, { severity: 'error' }, { severity: 'warning' }, { inferred: true }]));
    expect(res.nodes).toBe(4);
    expect(dotFills(sick.calls)).toEqual(expect.arrayContaining(['text3', 'err', 'warn', 'errBg']));
    // An error also gets a double ring (not colour alone); an inferred service is a dashed hollow ring.
    expect(sick.calls.filter((c) => c.name === 'stroke' && c.strokeStyle === 'err').length).toBeGreaterThanOrEqual(2);
    expect(sick.calls.some((c) => c.name === 'stroke' && c.strokeStyle === 'neutral' && c.dash.length === 2)).toBe(true);
  });

  it('ribbons are thin and low contrast at rest', () => {
    const ctx = recordingContext();
    const res = render(ctx, scene(0.8));
    expect(res.ribbons).toBe(1);
    const strokes = ribbonStrokes(ctx.calls);
    // matched, expected-only and observed-only strands, side by side.
    expect(strokes).toHaveLength(3);
    for (const s of strokes) {
      expect(s.lineWidth).toBeLessThanOrEqual(5);
      expect(s.globalAlpha).toBeLessThanOrEqual(0.5);
    }
    const matched = strokes.find((s) => s.strokeStyle === 'text3')!;
    expect(matched.globalAlpha).toBeLessThanOrEqual(0.3);
    expect(matched.dash).toEqual([]);
    expect(strokes.find((s) => s.strokeStyle === 'info')?.dash).toEqual(EDGE_DASH.expectedOnly);
    expect(strokes.find((s) => s.strokeStyle === 'warn')?.dash).toEqual(EDGE_DASH.observedOnly);
    // One lens draws one strand of the lens's count.
    const one = recordingContext();
    render(one, scene(0.8, { lens: 'expected' }));
    expect(ribbonStrokes(one.calls)).toHaveLength(1);
  });

  it('past 200 ribbons the ribbon dashes are drawn three times as long', () => {
    const a = mapAnswer();
    const many = Array.from({ length: 201 }, () => a.ribbons![0]);
    const ctx = recordingContext();
    render(ctx, scene(0.8, { ribbons: many }));
    expect(ribbonStrokes(ctx.calls).find((c) => c.strokeStyle === 'info')?.dash).toEqual(EDGE_DASH.expectedOnly.map((d) => d * 3));
  });

  it('a ribbon wholly off screen draws nothing', () => {
    const a = mapAnswer();
    const far = { ...a.groups![1], key: 'far', label: 'Far', x: 9000 }, farther = { ...far, key: 'farther', label: 'Farther', y: 600 };
    const ctx = recordingContext();
    const res = render(ctx, scene(0.8, { lens: 'expected', groups: [...a.groups!, far, farther], ribbons: [a.ribbons![0], { ...a.ribbons![0], from: 2, to: 3 }] }));
    expect(res.ribbons).toBe(2);
    expect(ribbonStrokes(ctx.calls)).toHaveLength(1);
  });

  it('node coordinates are the group centre plus the node offset', () => {
    const a = mapAnswer();
    const g = a.groups![1]; // checkout at (200, 0)
    const page = { group: g.key, total: 2, complete: true, edges: [], nodes: nodesPage(g.key, [{ x: -3.5, y: 12.1 }, { x: 0, y: 0 }]).nodes! };
    expect(placeNodes(g, page, 'both').map((p) => [p.x, p.y])).toEqual([[196.5, 12.1], [200, 0]]);
  });

  it('r4 M15: a group always keeps its caption at the Services level: under its rim when the HUD holds the room above, before any name', () => {
    const k = 1.5, R = 40 * k, top = 250 - R - 12;
    const nodes = Array.from({ length: 12 }, (_, i) => ({ x: (i % 4) * 8 - 12, y: 36 - Math.floor(i / 4) * 3, version: '1.2.3' }));
    const ctx = recordingContext();
    const res = render(ctx, withNodes(k, nodes, { reserved: [[0, top - 14, 800, top + 14]] }));
    // text diet (2026-12-29): the caption is the group's name and its marks, never its count
    expect(res.labels.map((l) => l.text).some((t) => t === 'Payments')).toBe(true);
  });
  it('draws no label under the HUD or over the canvas edge', () => {
    const ctx = recordingContext();
    const res = render(ctx, scene(0.8, { reserved: [[0, 0, 800, 500]] }));
    expect(res.labels).toEqual([]);
  });

  it('labels never overlap and are omitted when they do not fit', () => {
    // Forty services packed 4 world units apart: there is no room to name every one.
    const nodes = Array.from({ length: 40 }, (_, i) => ({ x: (i % 8) * 4, y: Math.floor(i / 8) * 4, version: '1.2.3', severity: i % 7 ? undefined : 'warning' as const }));
    const ctx = recordingContext();
    const res = render(ctx, withNodes(K2, nodes));
    const names = res.labels.filter((l) => /^payments-\d+$/.test(l.text));
    expect(names.length).toBeGreaterThan(0);
    expect(names.length).toBeLessThanOrEqual(40); // names alone (text diet): every one may fit
    for (const [i, a] of res.labels.entries()) {
      expect(a.size).toBeGreaterThanOrEqual(MIN_FONT);
      expect(a.x).toBeGreaterThanOrEqual(0);
      expect(a.x + a.w).toBeLessThanOrEqual(800);
      for (const b of res.labels.slice(i + 1)) expect(overlap(a, b), `${a.text} over ${b.text}`).toBe(false);
    }
    // A name carries its version, and a warning its glyph beside it.
    expect(res.labels.map((l) => l.text)).toEqual(expect.arrayContaining(['1.2.3', severityGlyph('warning')]));
  });

  it('details cards show the worst attention item', () => {
    const ctx = recordingContext();
    render(ctx, withNodes(K3, [
      { severity: 'error', worst: 'non-compliant', version: '4.3.5', owner: 'search-experience', interfaces: 3, match: 'matched' },
    ]));
    expect(texts(ctx.calls)).toEqual(expect.arrayContaining(['payments-0', 'v4.3.5 · search-experience', '3 interfaces · observed', '✕ Not compliant']));
    // The card's frame is the error colour and thicker: not colour alone, the line carries the glyph.
    expect(ctx.calls.some((c) => c.name === 'stroke' && c.strokeStyle === 'err' && c.lineWidth === 2)).toBe(true);
    const quiet = recordingContext();
    render(quiet, withNodes(K3, [{ inferred: true, match: 'observed-only' }]));
    expect(texts(quiet.calls)).toEqual(expect.arrayContaining(['no owner', 'inferred, no contract']));
    expect(texts(quiet.calls).some((t) => t.startsWith('✕') || t.startsWith('▲'))).toBe(false);
  });

  it('drift line styles per state', () => {
    const nodes = Array.from({ length: 12 }, (_, i) => ({ x: (i % 6) * 30, y: Math.floor(i / 6) * 30 }));
    const edges: MapEdge[] = [
      { from: 0, to: 1, difference: 'matched' },
      { from: 1, to: 2, difference: 'expected-not-observed' },
      { from: 2, to: 3, difference: 'observed-not-expected' },
      { from: 3, to: 4, difference: 'insufficient' },
      { from: 4, to: 5, difference: 'observed-not-expected', inferred: true },
      { from: 6, to: 7, difference: 'matched', problem: { code: 'BREAKING', severity: 'error', reason: 'removes PUT /cache' } },
    ];
    const ctx = recordingContext();
    const res = render(ctx, withNodes(K2, nodes, {}, edges));
    expect(res.edges).toBe(6);
    const st = lineStrokes(ctx.calls);
    const by = (color: string) => st.filter((c) => c.strokeStyle === color);
    expect(by('text3')[0].dash).toEqual(EDGE_DASH.matched);
    expect(by('info')[0].dash).toEqual(EDGE_DASH.expectedOnly);
    expect(by('warn')[0].dash).toEqual(EDGE_DASH.observedOnly);
    // Insufficient and inferred are both neutral and quiet, told apart by the dash.
    expect(by('neutral').map((c) => c.dash)).toEqual(expect.arrayContaining([EDGE_DASH.insufficient, EDGE_DASH.observedOnly]));
    const problem = by('err')[0];
    expect(problem.dash).toEqual([]);
    expect(problem.lineWidth).toBeGreaterThan(by('text3')[0].lineWidth);
    expect(texts(ctx.calls)).toContain('!');
    // Below the Names level, edges inside a group wait for a hover.
    const l1 = recordingContext();
    expect(render(l1, withNodes(1.5, nodes, {}, edges)).edges).toBe(0);
    const hover = recordingContext();
    expect(render(hover, withNodes(1.5, nodes, { hoverNode: 'payments-1' }, edges)).edges).toBe(2);
    // One lens keeps its own edges: Expected drops what only Pacto observed.
    const exp = recordingContext();
    expect(render(exp, withNodes(K2, nodes, { lens: 'expected' }, edges)).edges).toBe(4);
    // Declared with nothing running is a hollow ring with its own dash.
    const hollow = recordingContext();
    render(hollow, withNodes(K2, [{ match: 'expected-only' }]));
    expect(hollow.calls.some((c) => c.name === 'stroke' && c.strokeStyle === 'info' && c.dash.join() === NODE_DASH.expectedOnly.join())).toBe(true);
  });

  it('only problems keeps healthy as grey context', () => {
    const ctx = recordingContext();
    render(ctx, withNodes(1.5, [{}, { severity: 'error' }, { severity: 'warning' }], { mode: { kind: 'problems' } }));
    const fills = fillsOf(ctx.calls);
    // The healthy service is still drawn, grey and faint; the problems at full strength.
    expect(fills.some((c) => c.fillStyle === 'text3' && c.globalAlpha <= 0.3)).toBe(true);
    expect(fills.some((c) => c.fillStyle === 'err' && c.globalAlpha === 1)).toBe(true);
    expect(fills.some((c) => c.fillStyle === 'warn' && c.globalAlpha === 1)).toBe(true);
    // At the Groups level a group with nothing wrong fades (text diet, 2026-12-29: its name alone, no count of its problems).
    const l0 = recordingContext();
    const big = mapAnswer().groups!.map((g) => ({ ...g, x: g.x * 2, r: g.r * 2 }));
    const res = render(l0, scene(0.8, { groups: big, mode: { kind: 'problems' } }));
    expect(texts(l0.calls)).toEqual(expect.arrayContaining(['has problems', 'no problems'])); // a state in words, never '5 flagged'
    expect(res.labels.length).toBeGreaterThan(0);
    const checkout = l0.calls.find((c) => c.name === 'fillText' && c.args[0] === 'Checkout');
    expect(checkout?.globalAlpha).toBeLessThan(1);
  });

  it('gaps chips toggle each kind', () => {
    const strandsFor = (gaps: string[]) => {
      const ctx = recordingContext();
      render(ctx, scene(0.8, { mode: { kind: 'gaps', gaps: new Set(gaps as never) } }));
      return ribbonStrokes(ctx.calls).map((c) => [c.strokeStyle, c.globalAlpha > 0.5]);
    };
    expect(strandsFor(['expected-only'])).toEqual([['text3', false], ['info', true], ['warn', false]]);
    expect(strandsFor(['expected-only', 'observed-only'])).toEqual([['text3', false], ['info', true], ['warn', true]]);
  });

  it('missing filter dims complete services', () => {
    const ctx = recordingContext();
    render(ctx, withNodes(1.5, [{ percentComplete: 100, missing: [] }, { percentComplete: 50, missing: ['readiness'] }], { mode: { kind: 'missing', section: 'readiness' } }));
    const fills = fillsOf(ctx.calls);
    expect(fills.filter((c) => c.fillStyle === 'text3').map((c) => c.globalAlpha).sort()).toEqual([0.3, 1]);
  });

  it('environment picker dims services not in it', () => {
    const nodes = [{ inEnvironment: true }, { inEnvironment: false }];
    const picked = recordingContext();
    render(picked, withNodes(1.5, nodes, { environment: 'prod' }));
    expect(fillsOf(picked.calls).filter((c) => c.fillStyle === 'text3').map((c) => c.globalAlpha).sort()).toEqual([0.3, 1]);
    const none = recordingContext();
    render(none, withNodes(1.5, nodes));
    expect(fillsOf(none.calls).filter((c) => c.fillStyle === 'text3').map((c) => c.globalAlpha)).toEqual([1]);
  });

  it('cross-environment ribbon marked', () => {
    const a = mapAnswer();
    const ctx = recordingContext();
    render(ctx, scene(0.8, { ribbons: [{ ...a.ribbons![0], crossEnvironment: 1 }] }));
    const st = ribbonStrokes(ctx.calls);
    expect(st).toHaveLength(1);
    expect(st[0].strokeStyle).toBe('err');
    expect(st[0].dash).toEqual(EDGE_DASH.crossEnvironment);
  });

  it("group by team nests past 40 (from the answer's nested flag)", () => {
    const groups = mapAnswer().groups!.map((g, i) => ({ ...g, subs: i ? [] : [{ key: 'ledger', label: 'Ledger team', services: 3, x: -40, y: 0, r: 12 }, { key: 'cards', services: 2, x: 40, y: 0, r: 10 }] })) as MapGroup[];
    const ctx = recordingContext();
    render(ctx, scene(1.5, { groups, groupBy: 'team' }));
    expect(texts(ctx.calls)).toEqual(expect.arrayContaining(['Ledger team', 'cards']));
  });

  it("environment columns in the answer's order with Previews (N)", () => {
    const a = mapAnswer();
    const groups = [
      { ...a.groups![0], key: '(previews)', label: 'Previews (2)', kind: 'previews', preview: true, r: 60 },
      { ...a.groups![1], key: 'prod', label: 'prod', kind: 'environment', x: 300, r: 60 },
    ] as MapGroup[];
    const ctx = recordingContext();
    render(ctx, scene(0.8, { groups, ribbons: [], groupBy: 'environment' }));
    expect(texts(ctx.calls)).toEqual(expect.arrayContaining(['Previews (2)', 'prod']));
  });

  it('wraps a dashed team name after its middle dash rather than dropping it (home-18)', () => {
    const groups = [{ ...mapAnswer().groups![0], key: 'pi', label: 'partner-integrations', kind: 'team', r: 30 }] as MapGroup[];
    const ctx = recordingContext();
    render(ctx, scene(0.8, { groups, ribbons: [], groupBy: 'team' }));
    expect(texts(ctx.calls)).toEqual(expect.arrayContaining(['partner-', 'integrations']));
  });

  it('puts the title of a small bubble beside it when the bubbles above and under it hold those spots (home-18)', () => {
    const g0 = mapAnswer().groups![0];
    const at = (key: string, label: string, y: number) => ({ ...g0, key, label, kind: 'team', x: 0, y, r: 20, attention: { errors: 0, warnings: 0 } });
    const groups = [at('m', 'mobile-team', 0), at('a', 'a', 52), at('b', 'b', -52)] as MapGroup[];
    const ctx = recordingContext();
    render(ctx, scene(0.8, { groups, ribbons: [], groupBy: 'team' }));
    expect(texts(ctx.calls)).toEqual(expect.arrayContaining(['mobile-', 'team']));
  });

  /** The colour tokens of one theme block of the dashboard stylesheet. */
  function themeTokens(light: boolean): Palette {
    const tokens = themeMaps(readFileSync(`${process.cwd()}/src/app/styles/tokens.css`, 'utf8'))[light ? 'light' : 'dark'];
    const t = (n: string) => tokens[`--c-${n}`];
    return { ...P, bg: t('surface'), text3: t('text-3'), info: t('info'), warn: t('warn'), err: t('err'), neutral: t('neutral'), accent: t('accent'), dark: !light };
  }

  it('draws every line that encodes a state at 3:1 or more against the map, in both themes (A6)', () => {
    const nodes = Array.from({ length: 12 }, (_, i) => ({ x: (i % 6) * 30, y: Math.floor(i / 6) * 30 }));
    const edges: MapEdge[] = [
      { from: 0, to: 1, difference: 'matched' },
      { from: 1, to: 2, difference: 'expected-not-observed' },
      { from: 2, to: 3, difference: 'observed-not-expected' },
      { from: 3, to: 4, difference: 'insufficient' },
      { from: 4, to: 5, difference: 'observed-not-expected', inferred: true },
      { from: 6, to: 7, difference: 'matched', problem: { code: 'BREAKING', severity: 'warning', reason: 'deprecates GET /a' } },
      { from: 7, to: 8, difference: 'matched', problem: { code: 'BREAKING', severity: 'error', reason: 'removes PUT /cache' } },
    ];
    for (const light of [false, true]) {
      const palette = themeTokens(light);
      const ctx = recordingContext();
      render(ctx, withNodes(K2, nodes, { palette }, edges));
      const st = lineStrokes(ctx.calls);
      expect(new Set(st.map((c) => c.strokeStyle)).size).toBe(5);
      for (const c of st) expect(lineContrast(c.strokeStyle, palette.bg, c.globalAlpha), `${c.strokeStyle} in ${light ? 'light' : 'dark'}`).toBeGreaterThanOrEqual(3);
    }
    expect(lineContrast('var(--x)', '#fff')).toBeNull();
    expect(lineContrast('rgb(0, 0, 0)', '#fff')).toBeCloseTo(21);
  });

  it('never puts a group name on the disc of another group', () => {
    // Small bubbles: their names go under them, where the second group sits.
    const groups: MapGroup[] = [
      { ...mapAnswer().groups![0], key: 'a', label: 'Alpha', x: 0, y: 0, r: 10 },
      { ...mapAnswer().groups![1], key: 'b', label: 'Bravo', x: 0, y: 26, r: 10 },
    ];
    const ctx = recordingContext();
    const res = render(ctx, scene(1, { groups, ribbons: [] }));
    const discs = groups.map((g) => [400 + g.x, 250 + g.y, g.r] as const);
    for (const l of res.labels) {
      for (const [cx, cy, r] of discs) {
        const inside = l.x <= cx && cx <= l.x + l.w && l.y <= cy && cy <= l.y + l.h;
        const dx = cx - Math.max(l.x, Math.min(cx, l.x + l.w)), dy = cy - Math.max(l.y, Math.min(cy, l.y + l.h));
        if (!inside) expect(dx * dx + dy * dy, `${l.text} on a disc`).toBeGreaterThanOrEqual(r * r);
      }
    }
    // with under and over held, Alpha's name goes beside its bubble (home-18), still on no disc
    expect(texts(ctx.calls)).toContain('Alpha');
  });
});

describe('fonts', () => {
  it('asks for the canvas faces and redraws, with fresh widths, each time one arrives', () => {
    const loads: string[] = [];
    const fonts = Object.assign(new EventTarget(), { load: (f: string) => { loads.push(f); return Promise.resolve([]); } });
    Object.defineProperty(document, 'fonts', { value: fonts, configurable: true });
    try {
      // a width measured in the fallback face
      const measured: string[] = [];
      const ctx = recordingContext(); const mt = ctx.measureText.bind(ctx); ctx.measureText = (t: string) => { measured.push(t); return mt(t); };
      const s = withNodes(L3 * 1.2, [{ name: 'fontcheck', version: '1.0.0' }]);
      render(ctx, s); const first = measured.length;
      render(ctx, s); expect(measured.length, 'a width is measured once').toBe(first);
      let redraws = 0; const off = onFontsLoaded(['"IBM Plex Sans", sans-serif', ''], () => redraws++);
      expect(loads).toEqual(['500 12px "IBM Plex Sans", sans-serif']);
      fonts.dispatchEvent(new Event('loadingdone'));
      expect(redraws).toBe(1);
      render(ctx, s); expect(measured.length, 'the face that arrived is measured again').toBeGreaterThan(first);
      off(); fonts.dispatchEvent(new Event('loadingdone')); expect(redraws).toBe(1);
    } finally { delete (document as { fonts?: unknown }).fonts; }
  });
});

// R11-23 (RC39): the crumbs and level row reserve their whole band, so no name sits in their row beside them; a zoomed card
// is clamped to the viewport and scrolls inside
import { reservedRect } from './render';
describe('reservedRect (R11-23)', () => {
  const c = { left: 100, top: 50, right: 1100, bottom: 650, width: 1000 };
  const r = { left: 120, top: 60, right: 400, bottom: 90, width: 280 };
  it('the HUD band spans the canvas; any other HUD element keeps its own box', () => {
    expect(reservedRect(r, c, true)).toEqual([0, 4, 1000, 46]);
    expect(reservedRect(r, c, false)).toEqual([14, 4, 306, 46]);
  });
  it('a zoomed card is clamped to the viewport and scrolls inside', () => {
    const css = readFileSync(`${process.cwd()}/src/app/styles/views.css`, 'utf8');
    expect(css).toMatch(/\.mt-wrap\.zoomed \.mt-card \{ max-block-size: calc\(100dvh - 120px\); overflow-y: auto; overscroll-behavior: contain; \}/);
  });
});
