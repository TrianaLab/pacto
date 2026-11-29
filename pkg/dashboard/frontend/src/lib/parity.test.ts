import { describe, it, expect } from 'vitest';
import { createHash } from 'node:crypto';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
// @ts-expect-error js-yaml ships no type declarations
import { load } from 'js-yaml';
import { ROUTE_REGISTRY } from './routes.ts';

/**
 * The registry side of the mockup parity gate (#600 P37-0). e2e/parity-map.yaml is the
 * mirror of docs/superpowers/mockup-suite/parity-map.yaml, the map parity-mock.mjs proves
 * against the approved mockup; e2e/parity.spec.ts holds the dashboard to it. Here: the
 * mirror is the proven file, every route view of the registry has a map entry and every
 * entry a view, the [data-landmark] ids in the source are the map's own, and the dated
 * waivers stay honest and only go down.
 */

// sha256 of e2e/parity-map.yaml. Change the master, run parity-mock.mjs, copy the file and
// paste the new hash here: a mirror nobody proved against the mockup fails.
const MAP_SHA256 = '2e89c2262322e273190b969f102e1e6ea5afc4254721311040d3ad3a8c57a005';
// The ratchet (#600 P37-0): the counts today. Lower them when a waiver or a waived route
// goes (the test fails until you do); raising them is the one change review must refuse.
const MAX_WAIVERS = 11;
const MAX_WAIVED_ROUTES = 102;

interface MapRoute { id: string; view: string; landmarks: { id: string; mock: string; aboveFold: boolean; count?: number }[]; relations?: string[]; actions?: string[] }
interface Waiver { id: string; gap: string; owner: string; phase: string; expires: string; routes: string[] }

const ROOT = process.cwd(); // vitest runs from the frontend package root
const raw = readFileSync(join(ROOT, 'e2e/parity-map.yaml'), 'utf8');
const map = load(raw) as { sidebar: string[]; exempt: Record<string, string>; routes: MapRoute[] };
const waivers = (load(readFileSync(join(ROOT, 'e2e/parity-waivers.yaml'), 'utf8')) as { waivers: Waiver[] }).waivers;
const ids = new Set(map.routes.map((r) => r.id));

function svelteFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((f) => {
    const p = join(dir, f);
    return statSync(p).isDirectory() ? svelteFiles(p) : p.endsWith('.svelte') ? [p] : [];
  });
}

describe('parity map', () => {
  it('is the map parity-mock.mjs proved against the approved mockup', () => {
    expect(createHash('sha256').update(raw).digest('hex')).toBe(MAP_SHA256);
  });

  it('is well formed', () => {
    expect(ids.size, 'unique route ids').toBe(map.routes.length);
    expect(map.sidebar.at(-1)).toBe('Settings');
    for (const r of map.routes) {
      const lm = r.landmarks.map((l) => l.id);
      expect(new Set(lm).size, `${r.id} landmark ids are unique`).toBe(lm.length);
      expect(lm[0], `${r.id} starts with its title`).toBe('title');
      for (const rel of r.relations ?? []) {
        const [a, verb, z] = rel.split(' ');
        expect(verb === 'left-of' && lm.includes(a) && lm.includes(z), `${r.id} relation "${rel}"`).toBe(true);
      }
    }
  });

  // Every registry route has a map entry and every entry a route: a view the dashboard does
  // not route yet is waived by a gap, and a view with no mockup route says why in exempt.
  it('agrees with the route registry', () => {
    const views = Object.keys(ROUTE_REGISTRY);
    const mapped = new Set(map.routes.map((r) => r.view));
    expect(views.filter((v) => !mapped.has(v) && !(v in map.exempt)), 'registry views with no map entry and no exemption').toEqual([]);
    expect(Object.keys(map.exempt).filter((v) => !views.includes(v) || mapped.has(v)), 'exemptions naming no registry view, or a mapped one').toEqual([]);
    const unrouted = map.routes.filter((r) => !views.includes(r.view));
    const waived = new Set(waivers.flatMap((w) => w.routes));
    expect(unrouted.filter((r) => !waived.has(r.id)).map((r) => r.id), 'map routes whose view is not routed and no waiver lists').toEqual([]);
  });

  // The [data-landmark] ids are the map's set: a literal (so this test can read it) the map
  // names on some route; no page invents one.
  it('names every [data-landmark] in the source', () => {
    const known = new Set(map.routes.flatMap((r) => r.landmarks.map((l) => l.id)));
    const bad: string[] = [];
    for (const f of svelteFiles(join(ROOT, 'src'))) {
      const src = readFileSync(f, 'utf8');
      if (/data-landmark=\{/.test(src)) bad.push(`${f}: a computed data-landmark`);
      for (const m of src.matchAll(/data-landmark="([^"]*)"/g)) if (!known.has(m[1])) bad.push(`${f}: ${m[1]}`);
    }
    expect(bad).toEqual([]);
  }, 30_000);
});

describe('parity waivers', () => {
  it('each has a gap, an owner issue, a phase and a date, and names map routes', () => {
    expect(new Set(waivers.map((w) => w.id)).size).toBe(waivers.length);
    for (const w of waivers) {
      expect(w.gap, `${w.id} gap`).toBeTruthy();
      expect(w.owner, `${w.id} owner`).toMatch(/^#\d+$/);
      expect(w.phase, `${w.id} phase`).toMatch(/^P\d+[a-z]?$/);
      expect(w.expires, `${w.id} expires`).toMatch(/^\d{4}-\d{2}-\d{2}$/);
      expect(w.routes.length, `${w.id} routes`).toBeGreaterThan(0);
      expect(w.routes.filter((r) => !ids.has(r)), `${w.id} names routes the map does not have`).toEqual([]);
      expect(new Set(w.routes).size, `${w.id} lists a route twice`).toBe(w.routes.length);
    }
  });

  it('none has expired', () => {
    const today = new Date().toISOString().slice(0, 10);
    expect(waivers.filter((w) => w.expires < today).map((w) => `${w.id} expired ${w.expires}`)).toEqual([]);
  });

  it('only go down', () => {
    expect(waivers.length, 'waivers: set MAX_WAIVERS to the lower count, never raise it').toBe(MAX_WAIVERS);
    expect(waivers.flatMap((w) => w.routes).length, 'waived routes: set MAX_WAIVED_ROUTES to the lower count, never raise it').toBe(MAX_WAIVED_ROUTES);
  });
});
