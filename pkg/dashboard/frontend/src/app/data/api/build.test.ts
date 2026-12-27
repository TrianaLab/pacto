// Path to production's edits (#600 M16 phase 9): the name check, the look-alike warning, the insert position, the checks
// that stay on an insert, the kinds a step cannot take and why, the approvers an approval opens with, a check's effective
// value and who follows each ladder (the default ladder plus its exceptions).
import { describe, it, expect } from 'vitest';
import { mapOf, edFrom, edGraph, mapDoc, edDiff, type PlatformMap } from './arrives.ts';
import { envNameCheck, edInsertStep, checkKinds, effectiveOf, approversOf, ladderFor, followsLine, edCheck, ruleValues } from './build.ts';
import { ruleWords } from './delivery.ts';

const meta = { asOf: '2026-12-12T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['test', 'staging', 'prod'], environmentTiers: { prod: 'prod' }, environments: [], ...meta,
  ladders: [
    { id: 'main', name: 'main', colour: 0, stations: ['test', 'prod'], services: 27, provenance: 'declared', source: 'stages',
      segments: [{ from: 'test', to: 'prod', stages: 6, gates: [{ type: 'person', rule: 'Set by the gate block approval', state: 'clear', stages: 6, block: 'approval' }, { type: 'check', rule: 'The contract check passes', state: 'clear', stages: 6 }, { type: 'soak', rule: 'Soak 30 min', state: 'clear', stages: 1 }] }] },
    { id: 'edge', name: 'edge', colour: 1, stations: ['staging', 'prod'], services: 2, provenance: 'declared', source: 'stages', segments: [{ from: 'staging', to: 'prod', stages: 1, gates: [] }] },
  ] };
const map = () => ({ ...mapOf(ENV as never), blocks: { approval: 'person' } }) as NonNullable<PlatformMap>;

describe('the environment a new name duplicates', () => {
  it('offers Use it here, naming its ladders, and judges nothing (R15-forms: NameTaken is the server name rule\'s)', () => {
    expect(envNameCheck(edFrom(map()), 'staging')).toEqual({ like: { id: 'staging', name: 'staging', on: ['edge'] } });
  });
  it.each(['staging-2', 'staging-eu', 'stagingx', 'prod-3', 'stagin'])('R6-18: a near miss %s is a new name, never a duplicate', (v) => {
    expect(envNameCheck(edFrom(map()), v)).toEqual({});
  });
  it('says nothing for an empty or a new name', () => {
    expect(envNameCheck(edFrom(map()), 'Staging').like?.name).toBe('staging');
    expect(envNameCheck(edFrom(map()), '')).toEqual({});
    expect(envNameCheck(edFrom(map()), 'qa')).toEqual({});
    // R15-forms: whether it is a name at all is the server's name rule (POST /api/field-check), never judged here
    expect(envNameCheck(edFrom(map()), 'Bad Name')).toEqual({});
  });
});

describe('the insert on a ladder', () => {
  it('puts the environment at the position, at either end too', () => {
    const m = map();
    const d = edFrom(m); expect(edInsertStep(m, d, 'main', 1, 'staging')).toBeNull(); expect(d.ladders[0].path).toEqual(['test', 'staging', 'prod']);
    const e = edFrom(m); expect(edInsertStep(m, e, 'main', 0, 'staging')).toBeNull(); expect(e.ladders[0].path).toEqual(['staging', 'test', 'prod']);
    const f = edFrom(m); expect(edInsertStep(m, f, 'edge', 0, 'test')).toBeNull(); expect(f.ladders[1].path).toEqual(['test', 'staging', 'prod']);
    // after prod on main, staging would promote back into prod's own upstream on edge: the draft takes it and the server's
    // plan of the platform map refuses it with LadderCycle (pkg/block platformmap_test), no client loop check
    expect(edInsertStep(m, edFrom(m), 'main', 2, 'staging')).toBeNull();
    expect(edInsertStep(m, edFrom(m), 'main', 5, 'staging')?.[0]).toBe('ParameterOutOfRange');
    expect(edInsertStep(m, edFrom(m), 'main', 1, 'test')?.[0]).toBe('LadderNotLinear');
  });
  it('keeps the checks on the step into the old target by default (inserting never weakens prod)', () => {
    const m = map(); const d = edFrom(m);
    edInsertStep(m, d, 'main', 1, 'staging');
    const g = edGraph(m, d).ladders[0].gates;
    expect((g['staging>prod'] ?? []).map((x) => x.type)).toEqual(['person', 'check', 'soak']);
    expect(g['test>staging']).toBeUndefined();
    expect(edDiff(m, d)).toEqual(['Ladder main: test → staging → prod']);
  });
  it('moves only the checks the platform map sets when asked; a Stage\'s own check stays', () => {
    const m = map(); const d = edFrom(m);
    edInsertStep(m, d, 'main', 1, 'staging', true);
    const g = edGraph(m, d).ladders[0].gates;
    expect(g['test>staging'].map((x) => [x.type, x.block])).toEqual([['person', 'approval']]);
    expect(g['staging>prod'].map((x) => x.type)).toEqual(['check', 'soak']);
    const doc = (mapDoc(edGraph(m, d), d).ladders as { gates: Record<string, string[]> }[])[0].gates;
    expect(doc['test>staging']).toEqual(['approval']);
    expect(doc['staging>prod']).not.toContain('approval');
  });
});

describe('the checks on a step', () => {
  it('disables a kind already on the step and the two no gate block sets, each with its reason', () => {
    const k = checkKinds(map().ladders[0].gates['test>prod']);
    expect(k.find((x) => x.kind === 'approval')?.why).toBe('Already on this step: one of each kind per step.');
    expect(k.find((x) => x.kind === 'readiness')?.why).toBe('');
    expect(k.find((x) => x.kind === 'vulnerability')?.why).toContain('Settings');
    expect(k.find((x) => x.kind === 'check')?.why).toBe('Every promotion runs it already.');
  });
  it('prefills a published approval with its approvers, from the block or else from the served threshold', () => {
    expect(approversOf({}, { type: 'approval', approvers: ['team:payments-leads'] })).toEqual(['team:payments-leads']);
    expect(approversOf({ threshold: { approvers: ['team:payments-leads'] } })).toEqual(['team:payments-leads']);
    expect(approversOf({})).toEqual([]);
  });
  it('says the effective value of each check on the step', () => {
    const R = ruleWords('Declared readiness at least 80');
    expect(effectiveOf({ type: 'readiness', rule: R, threshold: { minScore: 80 } })).toBe('80');
    expect(effectiveOf({ type: 'readiness', rule: R, threshold: { minScore: 70, maxScore: 90 } })).toBe('70 to 90');
    expect(effectiveOf({ type: 'readiness', rule: R, block: 'r' }, { type: 'readiness', minScore: 70 })).toBe('70');
    expect(effectiveOf({ type: 'person', rule: R, block: 'a' }, { approvers: ['team:payments-leads'] })).toBe('team payments-leads');
    expect(effectiveOf({ type: 'waves', rule: R, threshold: { waves: 3 } })).toBe('3 waves');
    expect(effectiveOf({ type: 'budget', rule: R, threshold: { budgetMin: 25 } })).toBe('25% left');
    expect(effectiveOf({ type: 'soak', rule: R, threshold: { window: '2h' } })).toBe('2h');
    expect(effectiveOf({ type: 'check', rule: R })).toBe('on');
    // a figure the server does not serve is unknown, never one read out of the rule's words
    for (const type of ['readiness', 'waves', 'budget', 'soak']) expect(effectiveOf({ type, rule: R })).toBe('unknown');
  });
  it('adds a new check as a gate block on the step, refusing a second of a kind', () => {
    const m = map(); const d = edFrom(m);
    expect(edCheck(m, d, 'main', 'test>prod', { t: 'approval', who: 'team:platform', n: 1 })?.[0]).toBe('GateAlreadyOnStep');
    expect(edCheck(m, d, 'main', 'test>prod', { t: 'readiness', min: 80 })).toBeNull();
    expect(d.pol).toEqual({ 'readiness-into-prod': { type: 'readiness', minScore: 80 } });
    expect(edGraph(m, d).ladders[0].gates['test>prod'].find((g) => g.type === 'readiness')?.block).toBe('readiness-into-prod');
    expect(edCheck(m, d, 'main', 'test>prod', { t: 'approval', who: 'team:platform', n: 1 }, 'approval')).toBeNull();
    expect(d.pol?.approval).toEqual({ type: 'approval', approvers: ['team:platform'], count: 1 });
    expect(edDiff(m, d)).toContain('Change the approval check approval');
  });
  it('turns a rule into its gate block as typed, for the plan check to judge (R15-09)', () => {
    expect(ruleValues({ t: 'progressive', waves: '50,10' })).toMatchObject({ waves: 3, sizes: ['50%', '10%'] });
    expect(ruleValues({ t: 'progressive', waves: '' })).toEqual({ type: 'progressive', waves: 1 });
    expect(ruleValues({ t: 'progressive', waves: '10,50,100', wait: '5m', budget: 20 })).toEqual({ type: 'progressive', waves: 3, sizes: ['10%', '50%'], wait: '5m', budget: 20 });
    expect(ruleValues({ t: 'window', days: ['sat'], hours: '' }, 'UTC')).toEqual({ type: 'window', timezone: 'UTC', days: ['sat'] });
  });
});

describe('who follows each ladder: the default plus its exceptions', () => {
  const ls = [{ id: 'main', name: 'main', rule: { k: 'default' as const } }, { id: 'eu', name: 'eu', rule: { k: 'domain' as const, v: 'payments' } }, { id: 'edge', name: 'edge', rule: { k: 'label' as const, v: 'tier=edge' } }];
  it('gives an exception first and the default otherwise', () => {
    expect(ladderFor({ domain: 'payments' }, ls)).toBe('eu');
    expect(ladderFor({ domain: 'web', labels: { tier: 'edge' } }, ls)).toBe('edge');
    expect(ladderFor({ domain: 'web' }, ls)).toBe('main');
    expect(ladderFor({ domain: 'web' }, ls.slice(1))).toBeNull();
  });
  it('says it on each ladder, the default naming the exceptions it gives way to', () => {
    expect(followsLine('main', ls)).toBe('Every service no other ladder takes. Except domain payments (eu), label tier=edge (edge).');
    expect(followsLine('eu', ls)).toBe('Services with domain payments.');
    expect(followsLine('x', [{ id: 'x', name: 'x' }])).toBe('Who follows it is as published.');
  });
});

describe('adoptedWorkload', async () => {
  const { adoptedWorkload } = await import('./build.ts');
  it('adopts namespace/kind/name, never a found workload\'s label with its cluster', () => {
    expect(adoptedWorkload('k8s:5b0c6c3e/cache-ns/StatefulSet/redis-master')).toBe('cache-ns/StatefulSet/redis-master');
    expect(adoptedWorkload('shop/Deployment/legacy-billing')).toBe('shop/Deployment/legacy-billing');
    expect(adoptedWorkload('legacy-billing', ['uid-1', 'shop', 'Deployment', 'legacy-billing'])).toBe('shop/Deployment/legacy-billing');
    expect(adoptedWorkload('legacy-billing')).toBe('');
  });
});
