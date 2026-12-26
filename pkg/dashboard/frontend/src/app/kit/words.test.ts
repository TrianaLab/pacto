import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { parse } from 'svelte/compiler';
import { possessive } from './words.ts';

// markupOf: a component's markup as the Svelte compiler reads it, its scripts, style and comments blanked in place (offsets
// kept), so no regex decides where a tag ends
const markupOf = (src: string): string => {
  type N = { type?: string; start?: number; end?: number; [k: string]: unknown };
  const ast = parse(src, { modern: true }) as unknown as { instance?: N; module?: N; css?: N; fragment: N };
  const cut = [ast.instance, ast.module, ast.css].filter((n): n is N => !!n).map((n) => [n.start!, n.end!] as [number, number]);
  const walk = (n: unknown): void => {
    if (Array.isArray(n)) { n.forEach(walk); return; }
    if (!n || typeof n !== 'object') return;
    const o = n as N;
    if (o.type === 'Comment') cut.push([o.start!, o.end!]);
    for (const [k, v] of Object.entries(o)) if (k !== 'parent' && v && typeof v === 'object') walk(v);
  };
  walk(ast.fragment);
  let out = src;
  for (const [a, b] of cut.sort((x, y) => y[0] - x[0])) out = out.slice(0, a) + ' '.repeat(b - a) + out.slice(b);
  return out;
};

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
it('R14-33: no component writes the command key by hand: it reads modKey (Ctrl K on Windows, ⌘ K on macOS)', () => {
  const files: string[] = [];
  const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (p.endsWith('.svelte')) files.push(p); } };
  walk(join(__dirname, '..'));
  const bad = files.filter((f) => /(?:>|")[^<"]*\b(?:Ctrl|Cmd|⌘)\s*\+?\s*K\b/.test(markupOf(readFileSync(f, 'utf8'))));
  expect(bad).toEqual([]);
});
