// R13-32 (RC37): what Pacto found is listed once, every kind with its one flow, and one import door. The offer wizard's
// Found tab lists every found kind an offering comes from (the releases that run and the kinds a producer defines), each XRD
// picked there (R17-12: one flow); every door that imports a catalog is the one IMPORT_DOOR, and Share a catalog names it.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { cfFound } from '../api/arrives.ts';
import { IMPORT_DOOR, foundHome } from './found.ts';
import { foundItems } from '../builder/catalog.ts';
import { BUILD_GOALS } from '../../kit/vocab.ts';

const off = (n: string, o: Record<string, unknown>) => ({ n, key: `offering:${n}`, prov: 'inferred', tune: [], ...o }) as never;
it('the Found tab lists every found kind The catalog lists, each with its one flow', () => {
  const cat = { offerings: [off('objectstores', { xrd: true }), off('mysql', { xrd: false }), off('redis', { prov: 'declared' })], golden: [] };
  const running = [{ cluster: 'c', ns: 'shop', name: 'mysql', kind: 'helm' as const, found: true }];
  const picks = cfFound('offer', cat as never, running);
  expect(picks.map((p) => p.id).sort()).toEqual(['mysql', 'objectstores']);
  // R17-12 (RC101): an XRD is picked in the wizard itself and planned from its inferred record, the one flow, and its
  // found home is the same wizard with it picked
  expect(picks.find((p) => p.id === 'objectstores')?.start, 'an XRD is planned from its inferred record here').toEqual({});
  expect(foundHome('offering', 'objectstores')).toBe('#/build/new?goal=offer&step=1&use=found%3Aobjectstores');
  // the same kinds The catalog lists under Bring in what you already run
  const kinds = new Set(foundItems({ found: cat.offerings.filter((o: { prov: string }) => o.prov === 'inferred'), foundGp: [] }).map((x) => x.kind));
  expect([...kinds].sort()).toEqual(['release', 'xrd']);
});
it('every import door is the one door, and Share a catalog names it', () => {
  expect(BUILD_GOALS.catalog[1]).toBe(IMPORT_DOOR.href);
  const APP = join(__dirname, '../..');
  const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : /\.(svelte|ts)$/.test(e.name) && !e.name.includes('.test.') ? [join(dir, e.name)] : []));
  const files = walk(APP).map((f) => ({ rel: relative(APP, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }));
  const doors = files.flatMap((f) => [...f.src.matchAll(/['"`](#\/[^'"`]*import=catalog[^'"`]*)['"`]/g)].map((m) => ({ rel: f.rel, href: m[1] })));
  for (const d of doors) expect(d.href, `${d.rel}: one import door`).toBe(IMPORT_DOOR.href);
  const share = files.find((f) => f.rel === 'views/arrives/ShareCatalog.svelte')!.src;
  expect(share).toMatch(/IMPORT_DOOR\.said/);
  expect(share).not.toMatch(/Offer something to teams, Import a catalog/);
});
