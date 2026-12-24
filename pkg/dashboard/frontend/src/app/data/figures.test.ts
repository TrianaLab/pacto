// round 3 W12 (RC12) and W08 (RC23) property tests: every registered figure has a unit, a scope and an order; every sum is
// its parts, at demo size and at scale; and no element names a figure id the registry does not hold.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { FIGURES, figDef, sumOf, type FigId } from './figures.ts';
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

  // the To do's sum == parts is the server's now (pkg/facts todoAll: todo.view is Decide + Fix + Review), held over the demo
  // and the scale fleet by tests/factstest
  // the offering parts' sum (offerings.declared = requestable + unavailable) is the server's (pkg/facts), held over the demo
  // and the scale fleet by tests/factstest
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
