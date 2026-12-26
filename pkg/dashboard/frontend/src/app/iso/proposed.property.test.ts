// R14-05 (RC10) class property: a ladder drawn while a draft changes it draws exactly the draft's steps in the draft's
// order, and every step and gate the published ladder lacks (or holds differently) in the one proposed pattern, never as
// live; what is published is drawn live. Seeded cases cover added, removed and reordered steps and changed gates.
import { it, expect } from 'vitest';
import { ladderScene, proposedOf, type LadIn } from './scenes.ts';
import { scene as layout, legendOf } from './geo.ts';

const ENVS = ['dev', 'test', 'staging', 'prod', 'prod-eu', 'prod-us'];
function rng(seed: number) { let s = seed; return () => ((s = (s * 1103515245 + 12345) % 2147483648) / 2147483648); }
const gate = { type: 'policy', label: 'approval' } as never;
function lad(r: () => number): LadIn {
  const path = ENVS.filter(() => r() > 0.35); if (path.length < 2) path.splice(0, path.length, 'test', 'prod');
  if (r() > 0.7) path.reverse();
  const gates: LadIn['gates'] = {}; path.slice(1).forEach((e, i) => { if (r() > 0.5) gates[`${path[i]}>${e}`] = [gate]; });
  return { id: 'main', name: 'main', path, gates, services: 2 };
}

it.each(Array.from({ length: 40 }, (_, i) => i + 1))('ladder case %i draws the draft and marks what is proposed', (seed) => {
  const r = rng(seed), pub = r() > 0.15 ? lad(r) : null, draft = lad(r);
  const sc = ladderScene(draft, draft.path.map((e) => ({ id: e, name: e, envs: [{ name: 'hub', st: 'ok' }] })), [], pub);
  const pr = proposedOf(draft, pub);
  const steps = sc.plats.filter((p) => /\brung\b/.test(p.cls ?? ''));
  expect(steps.map((p) => p.label), 'the drawn order is the draft\'s').toEqual(draft.path);
  for (const p of steps) {
    const proposed = !(pub?.path ?? []).includes(p.label);
    expect(/\bproposed\b/.test(p.cls ?? ''), `${p.label} proposed`).toBe(proposed);
    if (proposed) expect(p.aria).toMatch(/proposed, not published/);
  }
  const gs = sc.nodes.filter((n) => n.kind.startsWith('gate'));
  for (const g of gs) { const seg = [...pr.gates].some((k) => g.sub?.endsWith(`before ${k.split('>')[1]}, not published yet`)); expect(!!g.proposed, g.sub).toBe(seg); }
  const head = sc.nodes.find((n) => n.kind === 'ladder')!;
  const changed = pr.order || pr.steps.size > 0 || pr.gates.size > 0;
  expect(!!head.proposed).toBe(changed);
  if (changed) expect(sc.note).toMatch(/proposed and not published yet/);
  // the legend lists the proposed pattern exactly when the drawing draws it
  expect(legendOf(sc).marks.some((m) => m.k === 'proposed')).toBe(sc.nodes.some((n) => n.proposed));
  // the proposed flag reaches the drawn class, the one pattern the stylesheet dots
  const L = layout(sc);
  for (const o of L.nodes) expect(/\bproposed\b/.test(o.cls), o.n.name).toBe(!!o.n.proposed);
});

it('draws a ladder with no draft as live, with no proposed mark', () => {
  const l: LadIn = { id: 'main', name: 'main', path: ['test', 'staging', 'prod'], gates: {}, services: 1 };
  const sc = ladderScene(l, [], [], l);
  expect(sc.plats.some((p) => /proposed/.test(p.cls ?? '')) || sc.nodes.some((n) => n.proposed)).toBe(false);
});
