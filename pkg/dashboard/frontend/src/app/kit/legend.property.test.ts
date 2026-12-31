// R12-24 (RC40): a legend counts what the drawing draws. For any drawn rows (environments the legend's author listed or
// not, test included), the buckets sum to the drawn rows and keep every key; a number on a mark says its unit.
import { it, expect } from 'vitest';
import { legendBuckets, unitOf } from './marks.ts';

const ENVS = ['dev', 'test', 'staging', 'prod', 'eu-prod'];
it('legend buckets always sum to the drawn rows and keep every key seen', () => {
  for (let seed = 1; seed < 200; seed++) {
    const rows = Array.from({ length: seed % 37 }, (_, i) => ({ env: ENVS[(i * seed) % ENVS.length] }));
    const b = legendBuckets(rows, (r) => r.env, ['prod', 'staging']);
    expect(b.reduce((s, x) => s + x.n, 0), `seed ${seed}`).toBe(rows.length);
    expect(new Set(b.map((x) => x.k))).toEqual(new Set(rows.map((r) => r.env)));
    expect(b.every((x) => x.n > 0)).toBe(true);
  }
});
it('the audit case: the 2 in test are in the legend', () => {
  const rows = [{ env: 'prod' }, { env: 'test' }, { env: 'test' }];
  expect(legendBuckets(rows, (r) => r.env, ['prod'])).toEqual([{ k: 'prod', n: 1 }, { k: 'test', n: 2 }]);
});
it('a number on a mark says its unit', () => {
  expect(unitOf(1, 'consumer')).toBe('consumer');
  expect(unitOf(0, 'consumer')).toBe('consumers');
  expect(unitOf(4, 'consumer')).toBe('consumers');
});

// R13-21 (RC40): a count beside a list names what it counts: the names shown plus the '+N more' always equal the count
// ("4 of 32 did not answer" named 3); the class detector scans every sentence that writes a count followed by a joined
// list of names and requires it to go through namedOf
import { namedOf } from './marks.ts';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
it('names plus more always equal the count said', () => {
  const pool = ['edge-cluster', 'otel-prod-us', 'labs', 'eu-west', 'ci'];
  for (let total = 0; total < 9; total++) for (let k = 0; k <= pool.length; k++) {
    const s = namedOf(pool.slice(0, k), total), shown = pool.slice(0, Math.min(k, total)).filter((n) => s.includes(n)).length;
    const more = Number(s.match(/(\d+) (?:more \w+|unnamed)$/)?.[1] ?? 0);
    expect(shown + more, `${total} with ${k} names: ${s}`).toBe(total);
  }
  expect(namedOf(['edge-cluster', 'otel-prod-us', 'labs'], 4, 'data source')).toBe('edge-cluster, otel-prod-us, labs and 1 more data source');
});
it('writes no "N of M … (names.join)" by hand', () => {
  const SRC = join(__dirname, '..');
  const files = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? files(join(d, e.name)) : /\.(ts|svelte)$/.test(e.name) && !/\.test\.ts$/.test(e.name) ? [join(d, e.name)] : []));
  const bad = files(SRC).flatMap((f) => readFileSync(f, 'utf8').split('\n').filter((l) => /\$\{[^}]+\} of \$\{[^}]+\}[^`]*\(\$\{[a-z.?]+names\??\.join\(/.test(l)).map((l) => `${relative(SRC, f)}: ${l.trim().slice(0, 90)}`));
  expect(bad).toEqual([]);
}, 60_000);
