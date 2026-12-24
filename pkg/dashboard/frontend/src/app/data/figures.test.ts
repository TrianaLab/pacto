// round 3 W12 (RC12) and W08 (RC23) property tests: every registered figure has a unit, a scope and an order; every sum is
// its parts, at demo size and at scale; and no element names a figure id the registry does not hold.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { FIGURES, figDef, sumOf, todoFigs, offeringFigs, serviceFigs, type FigId } from './figures.ts';
import { attentionOf, sumSaid, type AttInput } from './attention.svelte.ts';

const ids = Object.keys(FIGURES) as FigId[];
// a seeded generator, so a failure reproduces
const rnd = (seed: number) => () => ((seed = (seed * 1103515245 + 12345) % 2 ** 31) / 2 ** 31);

describe('the figure registry (W12 RC12)', () => {
  it.each(ids)('%s has a unit, a scope and registered parts', (id) => {
    const d = figDef(id);
    expect(d.unit).toBeTruthy();
    expect(['person', 'view', 'fleet', 'object']).toContain(d.scope);
    expect(d.read, `${id} names its one server read`).toMatch(/^[a-z][a-z/-]+(\?[a-z]+=[a-z]+)?$/);
    for (const p of (d.parts ?? []) as FigId[]) { expect(FIGURES[p], `${id} part ${p}`).toBeTruthy(); expect(figDef(p).scope, `${id} part ${p} scope`).toBe(d.scope); }
  });
  it('a sum is unknown while a part is', () => {
    expect(sumOf('todo.view', { 'todo.decide': 1, 'todo.fix': null, 'todo.review': 0 })).toBeNull();
  });

  const input = (n: number, r: () => number, viewOnly = false): AttInput => {
    const decisions = Array.from({ length: n }, (_, i) => ({ key: `d${i}`, svc: `s${Math.floor(r() * n)}`, ver: `1.${Math.floor(r() * 4)}.0`, env: r() < 0.5 ? 'prod' : 'test', title: 't', why: '', href: '#/', acts: [], type: '' }));
    const drafts = Array.from({ length: Math.floor(n / 3) }, (_, i) => ({ key: `r${i}`, title: 't', why: '', href: '#/', acts: [] }));
    const findings = Array.from({ length: n }, (_, i) => ({ code: 'READINESS_BELOW_MINIMUM', category: 'readiness', severity: r() < 0.7 ? 'error' : 'warning', service: `f${i}`, summary: 's', entity: { key: `service:f${i}`, label: `f${i}` } }));
    return { label: 'the payments team', decisions, drafts, findings, waits: [], viewOnly } as unknown as AttInput;
  };
  // scale=1000 is the large fleet (W08): counts at scale come through the same selector
  for (const [n, seed] of [[0, 1], [7, 2], [40, 3], [1000, 4]] as const) {
    it(`sum == parts for every to-do figure at ${n} items`, () => {
      const r = rnd(seed);
      for (const viewOnly of [false, true]) {
        const M = attentionOf(input(n, r, viewOnly))!;
        for (const own of [false, true]) {
          const v = todoFigs(M, own);
          const tot = own ? 'todo.own' : 'todo.view';
          expect(v[tot]).toBe(sumOf(tot, v));
          // and the total the model states is that sum, so the badge, the rail and the footer agree; a view-only person's
          // page counts their owners' Fix list as its heading does (R4-08: "Fix 46" over "Fix 0 for their owners")
          expect(v[tot]).toBe(viewOnly && !own ? M.fix.length : M.total);
          if (viewOnly && !own) expect(v['todo.fix']).toBe(M.fix.length);
        }
        // the sentence states the sum of the parts it names (Val's "Decide 0 + Fix 46 + Review 0 = 0" was false)
        const said = sumSaid(M, todoFigs(M, false));
        const m = said.match(/^Decide (\d+) \+ Fix (\d+) \+ Review (\d+) = (\d+)/);
        if (m) expect(+m[1] + +m[2] + +m[3]).toBe(+m[4]);
        else expect(viewOnly).toBe(true);
        // a slice (keep) is never more than the whole, and widening (no keep) only adds
        const half = todoFigs(M, false, (x) => x.svc < 's5');
        expect(half['todo.view']!).toBeLessThanOrEqual(v0(M));
      }
    });
  }
  function v0(M: NonNullable<ReturnType<typeof attentionOf>>) { return todoFigs(M, false)['todo.view']!; }

  it('the offering parts sum to the declared total, found running counted apart', () => {
    const r = rnd(9);
    for (let k = 0; k < 50; k++) {
      const offerings = Array.from({ length: Math.floor(r() * 40) }, () => ({ prov: r() < 0.8 ? 'declared' : 'inferred', requestable: r() < 0.6 }));
      const d = offerings.filter((o) => o.prov === 'declared');
      const offTotal = d.length + Math.floor(r() * 10);
      const v = offeringFigs({ offerings, offTotal, req: { total: d.filter((o) => o.requestable).length }, inferredOff: offerings.length - d.length });
      expect(v['offerings.declared']).toBe(sumOf('offerings.declared', v));
    }
  });
  it('the services figure is its parts, at scale too', () => {
    for (const T of [{ services: 31, inferred: 4, externals: 2 }, { services: 11059, inferred: 120, externals: 36 }]) {
      const v = serviceFigs(T);
      expect(v.services).toBe(sumOf('services', v));
      expect(v.services).toBe(T.services + T.externals);
    }
  });

  // class detector: an element names only registered figures, so the cross-route detector can compare them
  it('no element names an unregistered figure id', () => {
    const root = join(__dirname, '..');
    const files: string[] = [];
    const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (/\.svelte$/.test(f)) files.push(p); } };
    walk(root);
    const used = files.flatMap((f) => [...readFileSync(f, 'utf8').matchAll(/data-fig="([a-z.]+)"|figAttrs\('([a-z.]+)'/g)].map((m) => [f.slice(root.length), m[1] ?? m[2]] as const));
    expect(used.length).toBeGreaterThan(5);
    for (const [f, id] of used) expect(FIGURES[id as FigId], `${f} names ${id}`).toBeTruthy();
  });
});

// R4-08 (RC12): a page's verdict counts services by their worst open finding, as the map marks each service
import { serviceSeverity } from './figures.ts';
import { it as itS, expect as exS } from 'vitest';
itS('serviceSeverity counts each service once, at its worst finding; unread is unknown', () => {
  const f = [{ severity: 'warning', service: 'a' }, { severity: 'error', service: 'a' }, { severity: 'warning', service: 'b' }, { severity: 'info', service: 'c' }, { severity: 'error', service: 'd' }];
  exS(serviceSeverity(f, (x: { service: string }) => x.service)).toEqual({ err: 2, warn: 1 });
  exS(serviceSeverity(null, String)).toBeNull();
});
