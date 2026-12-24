// The verdict source (#600 M16 phase 1, test b): every finding has one name and one result on every page that names it,
// a failing check never reads Can't tell, and a decision's checklist is its confirm step's checklist.
import { describe, it, expect, vi } from 'vitest';
import { api } from '../../lib/api.ts';
import { checkTri, stateTri, findingTri, findingOf, sevOf, keepsText, checklistOf, verdict, gatesTone, checkCount, checkOf, budgetRecord, gatesSaid, stateOf } from './verdict.ts';
import { acceptLine } from '../kit/prompts.ts';
import { ladderRows } from '../iso/scenes.ts';
import { problemsOf, drillItems } from './api/home.ts';
import { toProblem } from './api/entity.ts';
import { attentionOf, waitsOf } from './attention.svelte.ts';
import { modelOf } from './api/delivery.ts';
import { DIM, FAMILY, keyName, svcOf } from './api/findings.ts';

type Item = Parameters<typeof findingOf>[0];
const it0 = (service: string, category: string, severity: string, summary = `${category} finding`): Item => ({ code: 'X', category, severity, service, summary, entity: { key: `service:${service}`, kind: 'service', label: service, owner: '' } }) as never;
// one finding of every category the server sends, at each severity
const DEMO: Item[] = Object.keys(FAMILY).flatMap((c, i) => ['error', 'warning'].map((s) => it0(`svc-${i}-${s}`, c, s)));

describe('the verdict source', () => {
  it('reads a check: only a pass is OK and a failing check is a Problem, never Can\'t tell', () => {
    expect(checkTri('Pass')).toBe('OK');
    expect(checkTri('Fail')).toBe('Problem');
    expect(checkTri('Unknown')).toBe("Can't tell");
    expect(checkTri(undefined)).toBe("Can't tell");
    expect([stateTri('clear'), stateTri('holding'), stateTri('unknown')]).toEqual(['OK', 'Problem', "Can't tell"]);
    for (const c of checklistOf([{ gate: 'pacto.readiness', result: 'Fail', citation: { score: 50, minScore: 80 } }, { gate: 'pacto.impact', result: 'Fail' }])) expect(c.tri).toBe('Problem');
  });
  it('marks a known error budget below its gate a problem a person may approve past, as pkg/delivery Verdict.Refuses reads it', () => {
    const [low, impact] = checklistOf([{ gate: 'pacto.errorBudget', result: 'Fail', citation: { code: 'ErrorBudgetLow' } }, { gate: 'pacto.impact', result: 'Fail' }]);
    expect([low.tri, low.held]).toEqual(['Problem', true]);
    expect(impact.held).toBeUndefined();
  });

  it('names a readiness check by this Stage\'s threshold and says why a check cannot tell', () => {
    const [r, u] = checklistOf([{ gate: 'pacto.readiness', result: 'Fail', citation: { score: 50, minScore: 80 } }, { gate: 'pacto.health', result: 'Unknown' }]);
    expect(r.text).toBe('Readiness 50, minimum 80: Problem');
    expect(u.text).toBe("Health: Can't tell, the check gave no reason. The approver accepts it in the Approve dialog");
  });

  it('marks stale and unknown evidence Can\'t tell, never a problem, and info never a problem', () => {
    expect(findingTri({ severity: 'error', category: 'stale' } as never)).toBe("Can't tell");
    expect(findingTri({ severity: 'warning', category: 'unknown' } as never)).toBe("Can't tell");
    expect(findingTri({ severity: 'info', category: 'invalid' } as never)).toBe('OK');
    expect(findingTri({ severity: 'warning', category: 'invalid' } as never)).toBe('Problem');
  });

  it('gives every demo finding the same name and mark on Home, the service, the team, the Why? drawer and the Stage', () => {
    const home = problemsOf(DEMO);
    const fix = attentionOf({ agent: false, label: 'all teams', findings: DEMO, waits: [], decisions: [], drafts: [], ciGap: null })!.fix;
    for (const item of DEMO) {
      const f = findingOf(item);
      const mark = sevOf(item);
      // Home and the team page (home.ts problemsOf), the service page (entity.ts toProblem)
      const h = home.find((p) => p.pk === f.pk)!;
      expect(h.sev, `${f.pk} on Home`).toBe(mark);
      expect(toProblem(item).sev, `${f.pk} on the service`).toBe(mark);
      expect(toProblem(item).dim).toBe(f.dim);
      expect(h.dim).toBe(f.dim);
      // the queue's Fix list holds exactly the Problems, named by the verdict source
      const q = fix.find((x) => x.key === `fix:${f.pk}`);
      expect(!!q, `${f.pk} in Fix`).toBe(f.tri === 'Problem');
      if (q) expect(q.finding!.name).toBe(f.name);
      // the Why? drawer opens the same items under the dimension's name
      const d = drillItems(f.pk, DEMO);
      if (d && f.pk.startsWith('checks:')) expect(d.label).toBe((Object.values(DIM).find(([x]) => x === f.dim) ?? [f.dim, f.dim])[1]);
    }
    // the Stage names a failing readiness check by the same dimension the readiness finding has
    const w = waitsOf([{ service: 'svc-r', environment: 'prod', namespace: 'prod', stage: 'svc-r', candidate: '1.3.0', state: 'failing', gates: [{ type: 'readiness', in: true, result: 'fail', rule: 'readiness at least 80', reason: 'readiness 50 below its minimum 80' }] } as never]);
    expect(w[0].dim).toBe(findingOf(it0('svc-r', 'readiness', 'error')).dim);
    expect(findingOf(it0('svc-r', 'readiness', 'error')).name).toBe(verdict({ kind: 'stage', name: 'svc-r prod', checks: [{ gate: 'pacto.readiness', result: 'Fail' }] }).dims[0].name);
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

describe('cold test 8 C2: the accept line never reads as if the threshold holds', () => {
  it('says what Pacto cannot tell, a failure as a problem and no reason as none', () => {
    expect(acceptLine(checkOf({ gate: 'errorbudget', result: 'Unknown', message: 'at least 25% of the error budget remains' }))).toBe("Unknown: Pacto can't tell whether at least 25% of the error budget remains. Tick to accept the risk.");
    expect(acceptLine(checkOf({ gate: 'errorbudget', result: 'Unknown' }))).toBe("Unknown: Pacto can't tell, and the check gave no reason. Tick to accept the risk.");
    expect(acceptLine(checkOf({ gate: 'errorbudget', result: 'Fail', message: '12% left.' }))).toBe('Problem: 12% left. Tick to accept the risk.');
    expect(acceptLine(checkOf({ gate: 'errorbudget', result: 'Fail' }))).toBe('Problem: the check failed. Tick to accept the risk.');
  });
});

describe('cold test 9 B1: every gate result is one record', () => {
  it('words an error budget as its value against its threshold, with a remedy, and never passes an unread one', () => {
    const low = budgetRecord(12, 25);
    expect(low).toMatchObject({ tri: 'Problem', state: 'fail', measured: '12%', threshold: 'at least 25%', sentence: 'Only 12% of the error budget remains; this gate needs at least 25%' });
    expect(low.remedy).toMatch(/passes on its own once at least 25% of the budget remains again/);
    expect(budgetRecord(40, 25)).toMatchObject({ tri: 'OK', state: 'pass', sentence: '40% of the error budget remains; this gate needs at least 25%' });
    expect(budgetRecord(null, 25)).toMatchObject({ tri: "Can't tell", state: 'unknown' });
  });
  it('reads the promoter\'s error budget verdict through the record, and the accept line says the same', () => {
    const c = checkOf({ gate: 'pacto.errorbudget', result: 'Fail', message: '12% of the error budget remains, below the 25% the gate needs', citation: { code: 'ErrorBudgetLow', min: '25', remaining: '12' } });
    expect(c.text).toBe('Error budget: Only 12% of the error budget remains; this gate needs at least 25%');
    expect(c.state).toBe('fail');
    expect(acceptLine(c)).toBe('Problem: Only 12% of the error budget remains; this gate needs at least 25%. Tick to accept the risk.');
  });
  it('says a failing gate and a person\'s approval apart', () => {
    const cs = [{ gate: 'budget', label: 'Progressive rollout', tri: 'Problem' as const, text: '' }, { gate: 'person', label: 'Approval', tri: "Can't tell" as const, text: '', wait: true }, { gate: 'check', label: 'Contract check', tri: 'OK' as const, text: '' }];
    expect(cs.map(stateOf)).toEqual(['fail', 'waiting', 'pass']);
    expect(gatesSaid(cs)).toBe('3 checks: one does not pass (Progressive rollout), one waits for a person, one passes');
    expect(gatesSaid([cs[2]])).toBe('1 check passes');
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

describe('a gate nothing runs', () => {
  // the count agrees with its verb (copy-lint agreement): 'one has not run yet', never '1 not run yet'
  it('the strip counts gates not run with a verb that agrees', () => {
    const nr = { gate: 'check', label: 'Contract check', tri: "Can't tell" as const, text: 'x', notRun: true }, ok = { gate: 'impact', label: 'Impact', tri: 'OK' as const, text: 'y' };
    expect(gatesSaid([nr, ok])).toBe('2 checks: one has not run yet, one passes');
    expect(gatesSaid([nr, { ...nr, gate: 'impact' }])).toBe('2 checks: 2 have not run yet');
  });
});

