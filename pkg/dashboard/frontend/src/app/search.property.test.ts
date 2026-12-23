// R7-11 (RC15): one search index and no dead-end command. Every search box asks the one index (data/shell/search.ts), every
// palette action that needs its object asks for it, and an environment word names where a Stage command runs.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { paletteGroups, PAL_ACTIONS, svcCommands, searchWords, envWord, askOf, ASKS } from './palette.ts';
import { indexKeeps, INDEX_KINDS, hitKind } from './data/shell/search.ts';

const APP = __dirname;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === 'testdata' || f === '__snapshots__' ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });

describe('R7-11: one search index for every search box', () => {
  it('no view or component searches the fleet by text outside the one index', () => {
    // a search box: a fleetEntities call with a text the person typed; the one index is data/shell/search.ts
    const bad = files(APP).map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const)
      .filter(([f, s]) => !f.startsWith('data/') && /fleetEntities\(\{[^}]*text:\s*searchText|kinds:\s*\['domain',\s*'owner'/.test(s)).map(([f]) => f);
    expect(bad).toEqual([]);
    expect(readFileSync(join(APP, 'map/QSuggest.svelte'), 'utf8')).toMatch(/searchIndex\(/);
    expect(readFileSync(join(APP, 'data/api/home.ts'), 'utf8')).toMatch(/searchIndex\(ft\)/);
  });
  it('indexes every kind a person looks for, repositories included, and drops the same rows', () => {
    expect(INDEX_KINDS).toContain('repository');
    expect(indexKeeps({ kind: 'owner', label: 'external/stripe' })).toBe(false);
    expect(indexKeeps({ kind: 'external', label: 'external/stripe' })).toBe(true);
    expect(hitKind({ kind: 'repository' })).toBe('Repository');
  });
});

describe('R7-11: every palette action lands on something that acts', () => {
  it('every ask: action asks for its object, and never lists itself again', () => {
    const asks = PAL_ACTIONS.filter((a) => a.h.startsWith('ask:'));
    expect(asks.length).toBeGreaterThan(0);
    for (const a of asks) {
      const typed = a.h.slice(4);
      const r = paletteGroups(typed, PAL_ACTIONS, [], () => []);
      expect(askOf(typed), a.t).not.toBeNull();
      expect(r.ask?.said, a.t).toBe(ASKS[typed.trim()]);
      expect(r.groups.flatMap((g) => g.list).some((x) => x.h === a.h), a.t).toBe(false);
    }
  });
  it('an environment word names where, never the object', () => {
    expect(searchWords('freeze payments prod')).toBe('payments');
    expect(envWord('freeze payments prod')).toBe('prod');
    expect(envWord('payments')).toBe('');
    expect(searchWords('restart orders-service staging')).toBe('orders-service');
    // the Stage command names its environment, so the full phrase finds it
    const items = svcCommands('payments-api', true, { stage: true, frozen: false, env: 'prod' });
    const top = paletteGroups('freeze payments prod', items, [], () => []).groups[0]?.list[0];
    expect(top?.t).toBe('Freeze payments-api in prod');
    expect(top?.h).toBe('#/stages/payments-api/prod?op=pause');
  });
});
