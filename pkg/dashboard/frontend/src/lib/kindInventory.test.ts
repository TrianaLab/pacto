import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { parseHash } from './router.ts';

// Coherence C1: every dashboard route the kind x surface inventory
// (internal/cli/testdata/kind_inventory.yaml) names opens a page of its own,
// never the fallback list a route the router does not know lands on.
const ROOT = join(process.cwd(), '../../..'); // vitest runs from the frontend package root
const inventory = readFileSync(join(ROOT, 'internal/cli/testdata/kind_inventory.yaml'), 'utf8');
const cells = inventory.split('\n').filter((l) => !l.trimStart().startsWith('#')).join('\n');
const routes = [...new Set([...cells.matchAll(/"(#\/[^"]*)"/g)].map((m) => m[1]))];

describe('kind inventory routes', () => {
  it('names routes', () => {
    expect(routes.length).toBeGreaterThan(0);
  });

  it.each(routes)('%s opens its own page', (route) => {
    const hash = route.replace(/<[^>]+>/g, 'x');
    expect(parseHash(hash).view).not.toBe('list');
  });

  it('an unknown route opens the not-found page, never a silent list (#600 P37-0)', () => {
    expect(parseHash('#/nowhere').view).toBe('not-found');
  });
});
