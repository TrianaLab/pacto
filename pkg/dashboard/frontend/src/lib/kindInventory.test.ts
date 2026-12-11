import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { route } from '../app/router.ts';

// Coherence C1: every dashboard route the kind x surface inventory
// (internal/cli/testdata/kind_inventory.yaml) names opens a page of its own,
// never the not-found page an address the router does not know lands on.
const ROOT = join(process.cwd(), '../../..'); // vitest runs from the frontend package root
const inventory = readFileSync(join(ROOT, 'internal/cli/testdata/kind_inventory.yaml'), 'utf8');
const cells = inventory.split('\n').filter((l) => !l.trimStart().startsWith('#')).join('\n');
const routes = [...new Set([...cells.matchAll(/"(#\/[^"]*)"/g)].map((m) => m[1]))];
// The page an address lands on, following the app's redirects.
const land = (hash: string) => { let r = route(hash); for (let i = 0; i < 5 && r.kind === 'redirect'; i++) r = route(r.to); return r.kind; };

describe('kind inventory routes', () => {
  it('names routes', () => {
    expect(routes.length).toBeGreaterThan(0);
  });

  it.each(routes)('%s opens its own page', (route) => {
    const hash = route.replace(/<[^>]+>/g, 'x');
    expect(land(hash)).toBe('area');
  });

  it('an unknown route opens no page and says so', () => {
    expect(land('#/nowhere')).toBe('missing');
  });
});
