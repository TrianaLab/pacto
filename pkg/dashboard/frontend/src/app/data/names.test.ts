// RC68: a duplicate is an exact identity, never a prefix or a look-alike
import { describe, it, expect } from 'vitest';
import { exists, findByName, sameName } from './names.ts';

describe('the one name index (RC68)', () => {
  const envs = ['dev', 'test', 'staging', 'prod'];
  it.each(['staging-2', 'staging-eu', 'stagingx', 'prod-3', 'stagin', 'pro', 'prod2'])('%s is not a duplicate', (v) => {
    expect(exists(envs, v)).toBe(false);
    expect(findByName(envs.map((name) => ({ name })), v)).toBeUndefined();
  });
  it('an exact name, trimmed and case-folded, is', () => {
    expect(exists(envs, 'staging')).toBe(true);
    expect(exists(envs, ' Staging ')).toBe(true);
    expect(sameName('', '')).toBe(false);
  });
});

// the class detector: every source that refuses a name as taken compares through the one name index, so no check can
// fall back to a prefix or look-alike match again
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
describe('every duplicate check reads the one name index (RC68)', () => {
  it('a file that refuses a name as taken with a lookup imports data/names.ts and never matches by prefix', () => {
    const bad = files(join(__dirname, '..')).flatMap((f) => {
      const s = readFileSync(f, 'utf8');
      if (!/\['NameTaken', `\$\{/.test(s)) return [];
      return /names\.ts'/.test(s) && !/startsWith\([a-z]\)\s*\|\|/.test(s) ? [] : [f];
    });
    expect(bad).toEqual([]);
  }, 60_000);
});
