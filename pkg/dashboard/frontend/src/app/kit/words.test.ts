import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { possessive } from './words.ts';

// W39: a scope label's possessive goes through one helper, so "all teams" never reads "all teams's"
describe('possessive', () => {
  it.each([['all teams', "all teams'"], ['2 teams', "2 teams'"], ['the payments team', "the payments team's"], ['Alice', "Alice's"]])('%s', (s, want) => expect(possessive(s)).toBe(want));
  it('no page writes a label possessive by hand', () => {
    const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(ts|svelte)$/.test(f) && !/\.test\./.test(f) ? [p] : []; });
    const bad = walk(join(__dirname, '..')).filter((p) => /\{[\w.?]*\blabel\}'s\b/i.test(readFileSync(p, 'utf8')));
    expect(bad).toEqual([]);
  }, 30_000);
});
