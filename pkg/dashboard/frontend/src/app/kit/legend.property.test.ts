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
