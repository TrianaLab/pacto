// The class (journey UC-OWN-WORK, crawl build-service at 390): R13-01 made ownWant ask of the reader's own objects (MINE)
// with no owner, and the builder kept reading .owner off it through a cast, so a new service's permission was asked of
// nobody and every start button vanished. A Want is passed to the permission kit as it is (may, mayNew, Act), never cast
// to read an owner it does not carry.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { ownWant } from './acting.ts';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(ts|svelte)$/.test(f) && !f.includes('.test.') ? [p] : []; });

it('ownWant names no owner: it asks of MINE', () => {
  expect(ownWant('create', 'a new service')).toEqual({ ref: 'mine', verb: 'create', what: 'a new service' });
});
it('no caller reads an owner off a Want through a cast', () => {
  const bad = walk(APP).flatMap((f) => readFileSync(f, 'utf8').split('\n').map((l, i) => (/\b(ownWant|may|Want)\b[^\n]*\bas \{ owner/.test(l) ? `${relative(APP, f)}:${i + 1}` : '')).filter(Boolean));
  expect(bad, 'pass the Want to may/mayNew instead of reading .owner off it').toEqual([]);
}, 60_000);
