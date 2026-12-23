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
      if (!/\['(NameTaken|AlreadyExists)', `\$\{/.test(s)) return [];
      return /names\.ts'/.test(s) && !/startsWith\([a-z]\)\s*\|\|/.test(s) ? [] : [f];
    });
    expect(bad).toEqual([]);
  }, 60_000);
});

// every kind a name can be taken for (an environment, a ladder, a placement on a cluster): a near miss is a new name
import { envNameCheck } from './api/build.ts';
import { edPlace, edErrors, edRenameEnv, edRenameLadder, type EdDraft } from './api/arrives.ts';
describe('every kind refuses only an exact duplicate (RC68)', () => {
  const draft = (): EdDraft => ({ envs: [{ id: 'staging', name: 'staging' }, { id: 'prod', name: 'prod' }], ladders: [{ id: 'main', name: 'main', path: ['staging', 'prod'] }, { id: 'edge', name: 'edge', path: ['staging', 'prod'] }] } as unknown as EdDraft);
  const NEAR = ['staging-2', 'staging-eu', 'stagingx', 'prod-3'];
  it.each(NEAR)('environment %s: no duplicate, no Use it here', (v) => {
    expect(envNameCheck(draft(), v).like).toBeUndefined();
    expect(edRenameEnv(draft(), 'prod', v)).toBeNull();
  });
  it('environment: the exact name is the duplicate, case folded', () => {
    expect(envNameCheck(draft(), 'Staging').like?.id).toBe('staging');
    expect(edRenameEnv(draft(), 'prod', 'staging')?.[0]).toBe('NameTaken');
  });
  it.each(['main-2', 'mainx', 'edge-eu'])('ladder %s: no duplicate', (v) => expect(edRenameLadder(draft(), 'edge', v)).toBeNull());
  it('ladder: the exact name is the duplicate', () => expect(edRenameLadder(draft(), 'edge', 'main')?.[0]).toBe('NameTaken'));
  it('placement: a near-miss placement is a new one, an exact one is refused', () => {
    expect(edPlace(draft(), 'staging', 'eu-1', ['staging-eu-10'])).toBeNull();
    expect(edPlace(draft(), 'staging', 'eu-1', ['Staging-eu-1'])?.[0]).toBe('AlreadyExists');
  });
  it('the map draft: two environments whose names differ only in case share a name', () => {
    const d = draft(); d.envs.push({ id: 'x', name: 'Prod' } as never);
    expect(edErrors(d, { rungs: [], ladders: [] } as never).map((e) => e[0])).toContain('NameTaken');
  });
});
