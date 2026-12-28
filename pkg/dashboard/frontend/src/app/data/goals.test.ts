// round 3 W19 (RC49): each goal has one page, every goal's page exists, and no two goals share a page
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { GOALS, goalHref } from './goals.ts';
import { route } from '../router.ts';

it('gives every goal one page that the router draws', () => {
  expect(new Set(GOALS.map((g) => g.id)).size).toBe(GOALS.length);
  expect(new Set(GOALS.map((g) => g.href)).size, 'two goals share a page').toBe(GOALS.length);
  for (const g of GOALS) { expect(route(g.href).kind, g.href).toBe('area'); expect(g.words).toBeTruthy(); }
  expect(() => goalHref('nope')).toThrow();
});
it('my requests is its own page in Offerings, linked from the catalog', () => {
  const idx = readFileSync(join(__dirname, '../views/offerings/index.ts'), 'utf8');
  expect(idx).toMatch(/name\(r\) === 'requests' && !sub\(r\), view: ViewMyRequests/);
  expect(readFileSync(join(__dirname, '../views/offerings/ViewOfferings.svelte'), 'utf8')).toMatch(/goalHref\('my-requests'\)/);
});
