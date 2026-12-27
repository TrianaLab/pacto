// The verdict source (#600 M16 phase 1, test b): every finding has one name and one result on every page that names it,
// a failing check never reads Can't tell, and a decision's checklist is its confirm step's checklist.
import { describe, it, expect, vi } from 'vitest';
import { api } from '../../lib/api.ts';
import { findingTri, findingOf, sevOf, keepsText, gatesWords, checkCountOf, type StepFacts } from './verdict.ts';
import { acceptLine } from '../kit/prompts.ts';
import { ladderRows } from '../iso/scenes.ts';
import { problemsOf, drillItems } from './api/home.ts';
import { toProblem } from './api/entity.ts';
import { attentionOf, waitsOf } from './attention.svelte.ts';
import { modelOf } from './api/delivery.ts';
import { DIM, FAMILY, keyName, svcOf } from './api/findings.ts';
import { fromWire } from './fact.svelte.ts';

type Item = Parameters<typeof findingOf>[0];
const it0 = (service: string, category: string, severity: string, summary = `${category} finding`): Item => ({ code: 'X', category, severity, service, summary, entity: { key: `service:${service}`, kind: 'service', label: service, owner: '' } }) as never;
// one finding of every category the server sends, at each severity
const DEMO: Item[] = Object.keys(FAMILY).flatMap((c, i) => ['error', 'warning'].map((s) => it0(`svc-${i}-${s}`, c, s)));

describe('the verdict source', () => {

  it('marks stale and unknown evidence Can\'t tell, never a problem, and info never a problem', () => {
    expect(findingTri({ severity: 'error', category: 'stale' } as never)).toBe("Can't tell");
    expect(findingTri({ severity: 'warning', category: 'unknown' } as never)).toBe("Can't tell");
    expect(findingTri({ severity: 'info', category: 'invalid' } as never)).toBe('OK');
    expect(findingTri({ severity: 'warning', category: 'invalid' } as never)).toBe('Problem');
  });

  it('defaults a finding\'s owner to the service owner and says which release it keeps waiting', () => {
    const f = findingOf(it0('chargebacks-service', 'readiness', 'error'), { ownerOf: () => 'payments', waits: [{ svc: 'chargebacks-service', ver: '1.3.0', env: 'prod', dim: 'readiness' }] });
    expect(f.owner).toBe('payments');
    expect(keepsText(f.waits)).toBe('Keeps chargebacks-service 1.3.0 waiting at prod');
    expect(keepsText(null)).toBe('Not keeping a release waiting');
    // a finding keyed in a domain (registry.pacto.demo%2Fstory/orders, each part escaped) is its service by name, and
    // matches the wait named by its service
    expect(findingOf(it0('registry.pacto.demo%2Fstory/orders', 'readiness', 'error'), { waits: [{ svc: 'orders', ver: '1.4.1', env: 'prod', dim: 'readiness' }] }).waits?.ver).toBe('1.4.1');
  });

  it('names a service keyed in a domain by its name on every surface, never its escaped key', () => {
    const it = it0('registry.pacto.demo%2Fstory/orders', 'readiness', 'error', 'readiness 70 of 90');
    expect(keyName('registry.pacto.demo%2Fstory/orders')).toBe('orders');
    expect(keyName('payments-service')).toBe('payments-service');
    expect(keyName('a%25b%2Fc/x%2Fy')).toBe('x/y');
    expect(svcOf(it)).toBe('orders');
    expect(findingOf(it).svc).toBe('orders');
    const M = attentionOf({ agent: false, label: 'the orders team', findings: [it], waits: [], decisions: [], drafts: [], ciGap: null });
    const fix = M!.fix[0];
    expect(fix.title).toMatch(/^orders: /);
    expect(fix.href).toBe('#/services/orders');
    const p = problemsOf([it])[0];
    expect(p.v.name).toBe('orders');
    for (const t of [fix.title, fix.href, p.text, p.pk]) expect(t, 'no percent-encoding reaches a subject').not.toMatch(/%[0-9A-F]{2}/);
  });

});

// r4 C3, r5 C6: the decision listed one gate, the service page counted 7 and the Stage named six. One list of the gates
// that apply to a change, each with its result, for the decision page, its confirm step, the ladder strip and the Stage.
describe('a change reads its gates for itself (cold test 6, C1)', () => {
  it('drops the fleet counts from a step gate rule', async () => {
    const { ruleForChange } = await import('./verdict.ts');
    expect(ruleForChange('a person approves: the Stage is at level advise (on 1 of 2 Stages)')).toBe('a person approves: the Stage is at level advise');
    expect(ruleForChange('of 70; unknown on the 10 whose contract declares no readiness')).toBe('of 70');
  });
});


describe('cold test 11 C22: a change reads its own gate threshold', () => {
  it('words a step range as the minimum the service\'s contract sets', async () => {
    const { ruleForChange } = await import('./verdict.ts');
    const r = 'The declared readiness meets its minimum score of 80 to 90, by Stage (on 4 of 28 Stages)';
    // cold test 13 C9: the one gate sentence template
    // cold test 14 C14: never a range for one service
    expect(ruleForChange(r)).toBe("this step needs the readiness minimum this service's contract sets");
    expect(ruleForChange(r, 90)).toBe('this step needs readiness of at least 90');
    expect(ruleForChange('The declared readiness meets its minimum score of 75')).toBe('this step needs readiness of at least 75');
    expect(ruleForChange(r)).not.toContain('by Stage');
  });
});

// cold test 17 B1: the vulnerability gate reads one evaluation record: the promoter's verdict for this change, else the signed
// evidence of the version it promotes. It never says OK over an open finding at or above its threshold in that version.
describe('cold test 14 C8: operation checks in plain sentences', () => {
  it('reads the shared table, and a gate it does not know in words with its message', async () => {
    const { opCheckLine } = await import('./opCheck.ts');
    expect(opCheckLine({ gate: 'pacto.destructive', result: 'Unknown' })).toEqual({ text: 'It replaces data, so a person approves it before it runs.', tone: 'warn' });
    expect(opCheckLine({ gate: 'pacto.restore', result: 'Pass' })).toEqual({ text: 'It can be restored as asked.', tone: 'ok' });
    expect(opCheckLine({ gate: 'pacto.backup', result: 'Fail', message: 'not in 1.7.0', citation: { next: 'deliver 1.9.0 first' } })).toEqual({ text: 'It cannot be backed up as asked: not in 1.7.0. To fix: deliver 1.9.0 first.', tone: 'err' });
    expect(opCheckLine({ gate: 'pacto.provisionTarget', result: 'Unknown', message: 'no report' }).text).toBe("Provision target: can't tell, no report.");
  });
});

// (convergence round 2, item 13) a step's gates are counted, judged and toned by the server (pkg/facts step.*, ladder.*,
// TestStepFacts); these only word the served facts
const F = (total: number, rows: string[] = []) => fromWire({ key: '', total, known: true, rows, unit: 'gate', scope: {}, asOf: '' });
const step = (o: Partial<Record<keyof StepFacts, number>>, failing: string[] = []): StepFacts => ({ checks: F(o.checks ?? 0), platform: F(o.platform ?? 0), services: F(o.services ?? 0), failing: F(o.failing ?? 0, failing),
  waiting: F(o.waiting ?? 0), unknown: F(o.unknown ?? 0), notRun: F(o.notRun ?? 0), notHere: F(o.notHere ?? 0), accepted: F(o.accepted ?? 0), passing: F(o.passing ?? 0), tone: F(1, ['ok']) });
describe('a gate nothing runs', () => {
  // the count agrees with its verb (copy-lint agreement): 'one has not run yet', never '1 not run yet'
  it('words the served results, a failing gate named first, and a count with a verb that agrees', () => {
    expect(gatesWords(step({ checks: 3, notRun: 1, passing: 2 }))).toBe('3 checks: one has not run yet, 2 pass');
    // r17 B1: a check the Stage does not run is said apart, never counted as a pass
    expect(gatesWords(step({ checks: 3, notHere: 1, passing: 2 }))).toBe('3 checks: one is not run here, 2 pass');
    expect(gatesWords(step({ checks: 3, failing: 1, waiting: 1, passing: 1 }, ['pacto.readiness']))).toBe('3 checks: one does not pass (Readiness), one waits for a person, one passes');
    expect(gatesWords(step({ checks: 2, passing: 2 }))).toBe('2 checks pass');
    expect(gatesWords(step({ checks: 2, failing: 2 }, ['a', 'b']), true), 'the pill names none').toBe('2 checks: 2 do not pass');
    expect(gatesWords({ ...step({}), checks: fromWire({ key: '', total: 0, known: false, rows: [], unit: 'gate', scope: {}, asOf: '' }) })).toBe('its gates are unknown');
  });
  it('words the served check counts and names a draft\'s proposed gates, never counting them', () => {
    expect(checkCountOf(F(7), F(6), F(1)).said).toBe('6 platform gates + 1 added by services');
    expect(checkCountOf(F(7), F(6), F(1)).text, 'the served total, never a sum of the parts').toBe('7');
    expect(checkCountOf(F(1), F(0), F(1), ['Approval']).said).toBe('1 gate added by services; proposed and not published yet: Approval');
    expect(checkCountOf({ state: 'loading', key: '' }, { state: 'loading', key: '' }, { state: 'loading', key: '' }).text).toBe('…');
  });

});

// the promoter's routing tail is said once by the approval rule, never on every row that words a question (R14-24)
import { questionWords as qw } from './verdict.ts';
it('a question in words drops the routing tail', () => {
  expect(qw('Move a to its signed OCI bundle? The applier keeps applying. Asked of: any person, because no team is declared. Declare service.owner to limit who may answer')).toBe('Move a to its signed OCI bundle? The applier keeps applying.');
  expect(qw('Approve sha256:93b2fbed75ea? Asked of: payments', '3.2.0')).toBe('Approve 3.2.0?');
});
