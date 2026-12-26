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

// R14-26 (RC15) property: one index, exact-name ranking and permission from the one check. Every entity kind the index
// serves and every palette action is found by its exact name and ranked first, ahead of a command or a setting whose
// keywords hold the same word; an operation the person may not run is never offered.
import { DAY2, ON_BOX } from './data/stageOps.ts';
describe('R14-26: exact names lead, and refused operations are never offered', () => {
  const KINDS = [...new Set([...INDEX_KINDS.map((k) => hitKind({ kind: k })), 'Golden path', 'Inferred service', 'Stage', 'Environment', 'Cluster', 'Person', 'Advisory'])];
  for (const k of KINDS) it(`a ${k} is found by its exact name and ranked first`, () => {
    const items = [{ k: 'Action', t: 'Go to Build', h: '#/build', s: 'zeta-thing build' }, { k: 'Setting', t: 'zeta-thing limits', h: '#/settings?q=z' }, { k: 'Service', t: 'zeta-thing-api', h: '#/services/zeta-thing-api', mine: true }, { k, t: 'zeta-thing', h: `#/x/${k}` }];
    expect(paletteGroups('zeta-thing', items, [], () => []).groups[0]?.list[0]?.h).toBe(`#/x/${k}`);
  });
  it('every palette action is found by its exact name and ranked first', () => {
    const bad = PAL_ACTIONS.filter((a) => !a.h.startsWith('ask:')).filter((a) => paletteGroups(a.t, PAL_ACTIONS, [], () => []).groups[0]?.list[0]?.t !== a.t).map((a) => a.t);
    expect(bad).toEqual([]);
  });
  const stage = { stage: true, frozen: false, undo: true, promote: true, env: 'prod' };
  for (const [op, label] of DAY2.filter(([id]) => !ON_BOX.includes(id))) it(`${label}: offered only when the one permission check allows it`, () => {
    expect(svcCommands('orders', false, stage, () => false).some((x) => x.h.endsWith(`op=${op}`)), 'refused').toBe(false);
    expect(svcCommands('orders', true, stage, (o) => o !== op).some((x) => x.h.endsWith(`op=${op}`)), 'refused, may change').toBe(false);
    const ok = svcCommands('orders', false, stage, () => true);
    const mine = ok.find((x) => x.h.endsWith(`op=${op}`));
    if (!mine) return; // not applicable to this state (Unfreeze on a Stage that is not frozen)
    expect(paletteGroups(mine.t, [{ k: 'Service', t: 'orders', h: '#/services/orders' }, ...ok], [], () => []).groups[0]?.list[0]?.h).toBe(mine.h);
  });
  it("another team's service: 'payments-worker cache' finds Add a cache, a bare name offers no change", () => {
    const items = [{ k: 'Service', t: 'payments-worker', h: '#/services/payments-worker' }, ...svcCommands('payments-worker', false)];
    expect(paletteGroups('payments-worker cache', items, [], () => []).groups[0]?.list.map((x) => x.t)).toContain('Add a cache to payments-worker');
    expect(paletteGroups('payments-worker', items, [], () => []).groups[0]?.list.map((x) => x.t)).not.toContain('Change payments-worker');
  });
  it('R14-16 (RC84): an outside system is never yours and gets no service commands', () => {
    const items = [{ k: 'External system', t: 'stripe-api', h: '#/externals/stripe-api', mine: true }, ...svcCommands('stripe-api', true)];
    const r = paletteGroups('stripe-api', items, [], () => []).groups.flatMap((g) => g.list);
    expect(r.find((x) => x.k === 'External system')?.mine).toBe(false);
    expect(r.some((x) => /Add a database|Change stripe-api/.test(x.t))).toBe(false);
  });
});
