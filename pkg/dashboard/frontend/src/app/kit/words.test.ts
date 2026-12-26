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

import { sentence, isKnown, article, capFirst, modKey } from './words.ts';
describe('R14-13 sentence and R14-33 shared helpers', () => {
  it('sentence refuses a placeholder figure', () => {
    expect(sentence`it calls ${'3 services'}.`).toBe('it calls 3 services.');
    for (const v of ['…', '...', 'unknown', '', null, undefined, NaN, '?']) expect(sentence`it calls ${v}.`, String(v)).toBeNull();
    expect(isKnown(0)).toBe(true);
  });
  it('picks a or an by sound, capitalises only the first letter and names the platform key', () => {
    expect(['http-route', 'HTTP route', 'RDS database', 'S3 bucket', 'offering', 'hour'].map(article)).toEqual(['an', 'an', 'an', 'an', 'an', 'an']);
    expect(['user', 'URL', 'database', 'Kafka topic', 'unit', 'one-off'].map(article)).toEqual(['a', 'a', 'a', 'a', 'a', 'a']);
    expect(capFirst('aWS RDS')).toBe('AWS RDS');
    expect(modKey({ platform: 'MacIntel' })).toBe('⌘');
    expect(modKey({ platform: 'Win32' })).toBe('Ctrl');
  });
});
