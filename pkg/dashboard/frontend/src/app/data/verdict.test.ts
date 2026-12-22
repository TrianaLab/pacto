// The verdict source (#600 M16 phase 1, test b): every finding has one name and one result on every page that names it,
// a failing check never reads Can't tell, and a decision's checklist is its confirm step's checklist.
import { describe, it, expect, vi } from 'vitest';
import { api } from '../../lib/api.ts';
import { checkTri, stateTri, findingTri, findingOf, sevOf, keepsText, checklistOf, verdict, changeGates, gatesTone, checkCount, checkOf, budgetRecord, gatesSaid, stateOf } from './verdict.ts';
import { acceptLine } from '../kit/prompts.ts';
import { ladderRows } from '../iso/scenes.ts';
import { problemsOf, drillItems } from './api/home.ts';
import { toProblem } from './api/entity.ts';
import { attentionOf, waitsOf } from './attention.svelte.ts';
import { decisionPlan, decisionChecklist, modelOf, setHeld } from './api/delivery.ts';
import { decisionOf } from './api/decision.ts';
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
    const w = waitsOf([{ row: { service: 'svc-r', environment: 'prod', candidateVersion: '1.3.0' }, p: { plan: { verdicts: [{ gate: 'pacto.readiness', result: 'Fail', citation: { score: 50, minScore: 80 } }] } } }]);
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

  it('r4 C2: a step still ahead of the decision is pending, never a green check', () => {
    const op = { metadata: { namespace: 'test', name: 'pay-1-9-0' }, spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'pay', actor: { user: 'promoter' } }, status: { phase: 'Held', question: 'Promote?', plan: { toVersion: '1.9.0', verdicts: [] } } };
    const env = { asOf: '2026-12-11T10:00:00Z', completeness: 'complete', environments: [], moving: [], ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'test', 'prod'], services: 1, provenance: 'declared', source: 'stages', segments: [] }] } as never;
    const D = decisionOf({ operation: op, actions: ['approve'], environment: 'test' } as never, modelOf(env, null), env, null);
    expect(D.where.map((x) => [x.name, x.state])).toEqual([['dev', 'ok'], ['test', 'wait'], ['prod', 'pending']]);
    expect(D.where[2].sub).toBe('next, after its gate');
  });

  it('gives a decision page and its confirm step the same checklist', async () => {
    const op = {
      metadata: { namespace: 'prod', name: 'payments-service-2-2-0' },
      spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'payments-service', actor: { user: 'promoter' } },
      status: { phase: 'Held', question: 'Promote?', plan: { toVersion: '2.2.0', verdicts: [{ gate: 'pacto.readiness', result: 'Pass', message: 'score 90' }, { gate: 'pacto.impact', result: 'Unknown', message: 'sha256:abcdef0123 is new' }, { gate: 'pacto.vulnerability', result: 'Fail', message: 'CVE-2026-1' }] } },
    };
    const A = { operation: op, actions: ['approve', 'reject'] } as never;
    const env = { asOf: '2026-12-11T10:00:00Z', completeness: 'complete', environments: [], moving: [] } as never;
    const D = decisionOf(A, modelOf(env, null), env, null);
    setHeld([{ namespace: 'prod', name: 'payments-service-2-2-0', service: 'payments-service', stage: 'payments-service', toVersion: '2.2.0', type: 'delivery.pacto.trianalab.io/promote' }]);
    const sp = await decisionPlan('approve:prod/payments-service-2-2-0', async () => A);
    expect(D.checks!.length).toBe(3);
    expect(sp!.checks).toEqual(D.checks);
    expect(sp!.facts!.some(([k]) => k.endsWith(' gate'))).toBe(false);
    // a digest in a check's words reads as the version it names, on both
    expect(D.checks![1].text).toBe("Impact: Can't tell, 2.2.0 is new. The approver accepts it in the Approve dialog");
  });
});

// r4 C3, r5 C6: the decision listed one gate, the service page counted 7 and the Stage named six. One list of the gates
// that apply to a change, each with its result, for the decision page, its confirm step, the ladder strip and the Stage.
describe('the gates that apply to a change', () => {
  const STEP = [
    { type: 'check', state: 'clear', rule: 'The contract check passes', stages: 1 }, { type: 'impact', state: 'clear', rule: 'No declared consumer breaks', stages: 1 },
    { type: 'readiness', state: 'unknown', rule: 'The declared readiness meets its minimum score of 75', stages: 1 }, { type: 'person', state: 'holding', rule: 'A person from team payments approves', stages: 1 },
    { type: 'soak', state: 'clear', rule: 'Soaks for 10m', stages: 1 },
  ];
  it('lists every release check on the step with its result, the change\'s own check where its operation ran one', () => {
    const cs = changeGates(STEP, [{ gate: 'pacto.impact', result: 'Pass', message: 'every declared consumer accepts 1.9.0' }]);
    // soak judges a release after it lands: no release check, as the count rule says
    expect(cs.map((c) => c.gate)).toEqual(['check', 'impact', 'readiness', 'person']);
    expect(cs.map((c) => c.text)).toEqual(['Contract check: OK, the contract check passes', 'Impact check: OK, every declared consumer accepts 1.9.0',
      "Readiness minimum: Can't tell, this step needs readiness of at least 75. The approver accepts it in the Approve dialog", 'Approval: waits for a person, a person from team payments approves']);
    expect(cs.map((c) => c.tri)).toEqual(['OK', 'OK', "Can't tell", "Can't tell"]);
    expect(cs[3].wait, 'a person\'s approval waits, never a problem').toBe(true);
    expect(cs.length).toBe(checkCount(STEP).platform + checkCount(STEP).services);
    expect(gatesTone(cs)).toBe('wait');
    // a gate the step holds with no verdict of this change reads the step's state, marked as the step's
    const [b] = changeGates([{ type: 'budget', state: 'holding', rule: 'At least 25% of the error budget remains', stages: 2 }] as never);
    expect([b.tri, b.step]).toEqual(['Problem', true]);
    expect(gatesTone(changeGates(STEP.slice(0, 2)))).toBe('ok');
    // cold test 15 M6: a passing check whose record names no value says the rule it was judged by, never a bare OK
    expect(changeGates(STEP, [{ gate: 'pacto.readiness', result: 'Pass' }]).find((c) => c.gate === 'readiness')!.text).toBe('Readiness minimum: OK, this step needs readiness of at least 75');
    expect(gatesTone(changeGates(STEP, [{ gate: 'pacto.readiness', result: 'Fail', citation: { score: 50, minScore: 75 } }]))).toBe('warn');
    expect(changeGates(STEP, [{ gate: 'pacto.readiness', result: 'Fail', citation: { score: 50, minScore: 75 } }])[2].text).toBe('Readiness 50, minimum 75: Problem');
  });
  it('lists a failing check the step draws no gate for, and only the operation\'s checks where no step is read', () => {
    const vs = [{ gate: 'pacto.published', result: 'Fail', message: 'not signed' }, { gate: 'pacto.provisionTarget', result: 'Pass' }];
    expect(changeGates(STEP, vs).map((c) => c.gate)).toEqual(['check', 'impact', 'readiness', 'person', 'pacto.published']);
    expect(changeGates([], vs)).toEqual(checklistOf(vs));
  });
  it('the decision page, its confirm step and the service\'s ladder strip list the same gates for one change', async () => {
    const seg = { from: 'test', to: 'prod', stages: 1, gates: STEP };
    const op = { metadata: { namespace: 'prod', name: 'pay-1-9-0' }, spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'pay', actor: { user: 'promoter' } }, status: { phase: 'Held', question: 'Promote?', plan: { toVersion: '1.9.0', verdicts: [{ gate: 'pacto.impact', result: 'Pass', message: 'every declared consumer accepts 1.9.0' }] } } };
    const env = { asOf: '2026-12-11T10:00:00Z', completeness: 'complete', environments: [], moving: [], ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['test', 'prod'], services: 1, provenance: 'declared', source: 'stages', segments: [seg] }] } as never;
    const A = { operation: op, actions: ['approve'], environment: 'prod' } as never;
    const M = modelOf(env, null);
    const D = decisionOf(A, M, env, null);
    expect(D.checks!.map((c) => c.label)).toEqual(['Contract check', 'Impact check', 'Readiness minimum', 'Approval']);
    expect(D.count?.text).toBe(checkCount(STEP).text);
    // the confirm step reads the gates the decision page read (decisionOf remembers them)
    const sp = await decisionPlan('approve:prod/pay-1-9-0', async () => A);
    expect(sp!.checks).toEqual(D.checks);
    const svc = { name: 'pay', version: '1.9.0', targets: [], dlv: { ladder: { id: 'web', name: 'web', path: ['test', 'prod'], gates: M.ladders[0].gates }, rows: [{ env: 'test', cluster: 'c', held: false, unknown: false, ver: '1.9.0' }, { env: 'prod', cluster: 'c', held: true, unknown: false, ver: '1.8.0' }], from: 'stages' as const, why: '' } };
    expect(ladderRows(svc as never)!.rows[1].gate!.checks.map((c) => c.label)).toEqual(D.checks!.map((c) => c.label));
  });
});

// cold test 16 C4: one gate renderer: the page and its confirm step read the same readiness and vulnerability facts, so
// each gate says its value against its threshold, and the vulnerability gate agrees with the service's own list
describe('gates say their value against their threshold on the page and in its confirm step', () => {
  it('reads "needs 75, has 85" and the open vulnerabilities on both', async () => {
    const STEP2 = [{ type: 'readiness', state: 'clear', rule: 'The declared readiness meets its minimum score of 75', label: '', stages: 1 }, { type: 'vuln', state: 'clear', rule: 'No open vulnerability at or above critical in a signed scan no older than 168h', label: '', stages: 1 }, { type: 'person', state: 'holding', rule: 'A person approves', label: '', stages: 1 }];
    const seg = { from: 'test', to: 'prod', stages: 1, gates: STEP2 };
    const op = { metadata: { namespace: 'prod', name: 'pay-1-9-1' }, spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'pay', actor: { user: 'promoter' }, params: { to: 'sha256:abc' } }, status: { phase: 'Held', question: 'Promote?', plan: { toVersion: '1.9.1', to: 'sha256:abc' } } };
    const env = { asOf: '2026-12-11T10:00:00Z', completeness: 'complete', environments: [], moving: [], ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['test', 'prod'], services: 1, provenance: 'declared', source: 'stages', segments: [seg] }] } as never;
    const A = { operation: op, actions: ['approve'], environment: 'prod' } as never;
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ kind: 'service', key: 'pay', label: 'pay' }] } as never);
    vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (k: string) => (k === 'revision' ? { entity: { kind: 'revision' }, revision: { readiness: { score: 85, minScore: 75 } } } : { entity: { kind: 'service' }, service: { security: { newest: { revision: { version: '1.9.1' }, security: { status: 'scanned', packages: 1, open: { critical: 0, high: 1, medium: 0, low: 0, unknown: 0 }, findings: [] } } } } }) as never);
    const { gateFactsOf } = await import('./api/databox.ts');
    const facts = await gateFactsOf('pay', 'sha256:abc');
    const D = decisionOf(A, modelOf(env, null), env, null, { facts });
    const said = D.checks!.map((c) => c.text);
    expect(said).toContain('Readiness minimum: OK, needs 75, has 85');
    expect(said).toContain('Vulnerability check: OK, 1 high open, blocks only on critical');
    const sp = await decisionPlan('approve:prod/pay-1-9-1', async () => A);
    expect(sp!.checks!.map((c) => c.text)).toEqual(said);
    vi.restoreAllMocks();
  });
});

describe('cold test 8 C1: a decided change reads its gates from its operation record', () => {
  const STEP = [{ type: 'person', state: 'holding', rule: 'A person from team payments approves', label: '', stages: 1 }, { type: 'waves', state: 'unknown', rule: 'Waves and an error budget', label: '', stages: 1 }];
  const op = (status: object) => ({ operation: { metadata: { namespace: 'prod', name: 'pay-1' }, spec: { type: 'promote', stage: 'pay', actor: { user: 'promoter' } }, status: { plan: { toVersion: '1.9.0', floor: { owners: ['payments'] } }, ...status } } }) as never;
  it('names who approved and when, and who accepted a gate Pacto could not tell, once it moved', () => {
    const done = decisionChecklist(op({ outcome: 'Succeeded', approvals: [{ by: 'alice@acme.io', decision: 'approve', name: 'a', authTime: '2026-12-17T15:04:00Z' }] }), STEP);
    expect(done.map((c) => c.tri)).toEqual(['OK', 'OK']);
    expect(done[0].text).toMatch(/^Approval: approved by .+ at 2026-12-17 \d\d:04$/);
    expect(done[0].wait).toBeUndefined();
    expect(done[1].text).toMatch(/^Progressive rollout.*: Pacto could not tell, accepted by .+ at /);
  });
  it('dates an approval by when the person decided (its access review), never by their earlier sign-in (cold test 11 C9)', () => {
    const done = decisionChecklist(op({ outcome: 'Succeeded', approvals: [{ by: 'alice@acme.io', decision: 'approve', name: 'a', authTime: '2026-12-17T15:03:00Z', accessAt: '2026-12-17T15:06:00Z' }] }), STEP);
    expect(done[0].text).toMatch(/^Approval: approved by .+ at 2026-12-17 \d\d:06$/);
  });
  it('still waits before anyone decided', () => {
    const held = decisionChecklist(op({ phase: 'Held' }), STEP);
    expect(held[0].text).toBe('Approval: waits for a person from team payments');
    expect(held[1].tri).toBe("Can't tell");
  });
});

describe('a change reads its gates for itself (cold test 6, C1)', () => {
  it('drops the fleet counts from a step gate rule', async () => {
    const { ruleForChange } = await import('./verdict.ts');
    expect(ruleForChange('a person approves: the Stage is at level advise (on 1 of 2 Stages)')).toBe('a person approves: the Stage is at level advise');
    expect(ruleForChange('of 70; unknown on the 10 whose contract declares no readiness')).toBe('of 70');
  });
});

describe('a change\'s gate lines (cold test 6, C1)', () => {
  it('draws one line per gate name, at the worse result, and every Can\'t tell says it holds the change', () => {
    const cs = changeGates([{ type: 'waves', state: 'unknown', rule: 'in 3 waves' }, { type: 'budget', state: 'unknown', rule: 'at least 20%' }] as never);
    const roll = cs.filter((c) => c.label === cs[0].label);
    expect(roll).toHaveLength(1);
    for (const c of cs.filter((x) => x.tri === "Can't tell" && !x.wait)) expect(c.text).toContain('The approver accepts it in the Approve dialog');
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

describe('cold test 8 C2: a step gate accepts on its own rule', () => {
  it('reads the rule the step draws', () => {
    const [c] = changeGates([{ type: 'budget', state: 'unknown', rule: 'At least 25% of the error budget remains' }]);
    expect(acceptLine(c)).toBe("Unknown: Pacto can't tell whether at least 25% of the error budget remains. Tick to accept the risk.");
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
  it('reads the step\'s budget gate by this change\'s own measured value', () => {
    const [c] = changeGates([{ type: 'budget', state: 'holding', rule: 'At least 25% of the error budget remains', measured: 12 }]);
    expect(c.text).toMatch(/: Only 12% of the error budget remains; this gate needs at least 25%$/);
    expect(c.remedy).toBeTruthy();
  });
  it('a decision on a Stage that plans no error budget is never held by another Stage\'s budget on the step', () => {
    const STEP = [{ type: 'check', state: 'clear', rule: 'The contract check passes', label: '', stages: 2 }, { type: 'budget', state: 'holding', rule: 'At least 25% of the error budget remains', label: '', stages: 1 }, { type: 'person', state: 'holding', rule: 'A person approves', label: '', stages: 2 }];
    const seg = { from: 'test', to: 'prod', stages: 2, gates: STEP };
    const env = { asOf: '2026-12-11T10:00:00Z', completeness: 'complete', environments: [], moving: [], ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['test', 'prod'], services: 2, provenance: 'declared', source: 'stages', segments: [seg] }] } as never;
    const op = (verdicts: object[]) => ({ operation: { metadata: { namespace: 'prod', name: 'hooks-1' }, spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'hooks', actor: { user: 'promoter' } }, status: { phase: 'Held', plan: { toVersion: '1.9.0', verdicts } } }, actions: ['approve'], environment: 'prod' }) as never;
    const M = modelOf(env, null);
    const mine = decisionOf(op([{ gate: 'pacto.contract', result: 'Pass' }]), M, env, null);
    // the gate stays in the list the service's strip counts, and it passes for this change
    expect(mine.checks!.map((c) => c.gate)).toEqual(['check', 'budget', 'person']);
    expect(mine.checks!.find((c) => c.gate === 'budget')).toMatchObject({ tri: 'OK', state: 'pass' });
    expect(mine.waits).not.toMatch(/does not pass/);
    // its own Stage planned the budget: the verdict holds it, in the record's words, with its remedy
    const held = decisionOf(op([{ gate: 'pacto.errorbudget', result: 'Fail', citation: { code: 'ErrorBudgetLow', min: '25', remaining: '12' } }]), M, env, null);
    expect(held.waits).toMatch(/Only 12% of the error budget remains; this gate needs at least 25%\. It passes on its own once/);
  });
  it('an accepted gate reads accepted by the person, and no strip counts it as a pass', () => {
    const op = { operation: { metadata: { namespace: 'prod', name: 'pay-1' }, spec: { type: 'promote', stage: 'pay', actor: { user: 'promoter' } }, status: { outcome: 'Succeeded', approvals: [{ by: 'alice@acme.io', decision: 'approve', name: 'a' }], plan: { toVersion: '1.9.0', verdicts: [{ gate: 'pacto.errorbudget', result: 'Fail', citation: { code: 'ErrorBudgetLow', min: '25', remaining: '12' } }] } } } } as never;
    const cs = decisionChecklist(op, [{ type: 'budget', state: 'holding', rule: 'At least 25% of the error budget remains', label: '', stages: 1 }, { type: 'person', state: 'holding', rule: 'A person approves', label: '', stages: 1 }]);
    const b = cs.find((c) => c.gate === 'budget')!;
    expect(b.state).toBe('accepted');
    expect(b.text).toMatch(/Only 12% of the error budget remains; this gate needs at least 25%, accepted by /);
    expect(gatesSaid(cs)).toMatch(/^2 checks: 1 accepted by .+ \(.+\), 1 passes$/);
    expect(gatesSaid(cs)).not.toMatch(/2 checks pass/);
  });
  it('says a failing gate and a person\'s approval apart', () => {
    const cs = [{ gate: 'budget', label: 'Progressive rollout', tri: 'Problem' as const, text: '' }, { gate: 'person', label: 'Approval', tri: "Can't tell" as const, text: '', wait: true }, { gate: 'check', label: 'Contract check', tri: 'OK' as const, text: '' }];
    expect(cs.map(stateOf)).toEqual(['fail', 'waiting', 'pass']);
    expect(gatesSaid(cs)).toBe('3 checks: 1 does not pass (Progressive rollout), one waits for a person, 1 passes');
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

// cold test 14 C14: a vulnerability check that passes while the service has open findings says they are below its threshold
describe('a passing vulnerability check names the open findings it lets through', () => {
  it('says they are below the critical threshold, and says nothing when there are none or none were read', () => {
    const [c] = changeGates([{ type: 'vuln', state: 'clear', open: 2 }] as never);
    expect(c.text).toBe('Vulnerability check: OK, 2 open, blocks only on critical');
    // cold test 16 C4: by severity, against the threshold its rule names
    expect(changeGates([{ type: 'vuln', state: 'clear', rule: 'No open vulnerability at or above critical in a signed scan', openBy: { high: 1, low: 2 } }] as never)[0].text).toBe('Vulnerability check: OK, 1 high and 2 low open, blocks only on critical');
    // a readiness gate says what the step needs against what the service has
    expect(changeGates([{ type: 'readiness', state: 'clear', rule: 'The declared readiness meets its minimum score of 80 to 90, by Stage', min: 80, has: 85 }] as never)[0].text).toBe('Readiness minimum: OK, needs 80, has 85');
    // a known effect is a definite yes, and the role that accepts it is named
    expect(changeGates([], [{ gate: 'pacto.destructive', result: 'Unknown', message: 'It replaces the data in test' }] as never)[0].text).toBe('Destructive: yes, it replaces the data in test. The approver accepts it in the Approve dialog');
    expect(changeGates([{ type: 'vuln', state: 'clear', open: 0 }] as never)[0].text).toBe('Vulnerability check: OK');
    expect(changeGates([{ type: 'vuln', state: 'clear' }] as never)[0].text).toBe('Vulnerability check: OK');
  });
});

describe('cold test 14 C8: operation checks in plain sentences', () => {
  it('reads the shared table, and a gate it does not know in words with its message', async () => {
    const { opCheckLine } = await import('./opCheck.ts');
    expect(opCheckLine({ gate: 'pacto.destructive', result: 'Unknown' })).toEqual({ text: 'It replaces data, so a person approves it before it runs.', tone: 'warn' });
    expect(opCheckLine({ gate: 'pacto.restore', result: 'Pass' })).toEqual({ text: 'It can be restored as asked.', tone: 'ok' });
    expect(opCheckLine({ gate: 'pacto.backup', result: 'Fail', message: 'not in 1.7.0', citation: { next: 'deliver 1.9.0 first' } })).toEqual({ text: 'It cannot be backed up as asked: not in 1.7.0. To fix: deliver 1.9.0 first.', tone: 'err' });
    expect(opCheckLine({ gate: 'pacto.provisionTarget', result: 'Unknown', message: 'no report' }).text).toBe("Provision target: can't tell, no report.");
  });
});

describe('a server message reads in words (flow audit B6)', () => {
  it('turns a camelCase key into words in the gate line', () => {
    const [c] = changeGates([], [{ gate: 'pacto.readiness', result: 'Pass', message: 'declared readiness 100 meets minScore 90' }]);
    expect(c.text).toContain('meets min score 90');
    expect(c.text).not.toMatch(/minScore/);
  });
});

// unified audit round 1, U11 (RC10): a gate no Stage on the step runs reads not run yet, never OK, for every gate type
import { changeGates as cg } from './verdict.ts';
describe('a gate nothing runs', () => {
  for (const type of ['check', 'impact', 'readiness', 'vuln', 'budget', 'person']) {
    it(`${type} with no Stage reads not run yet`, () => {
      const [c] = cg([{ type, state: 'clear', stages: 0, rule: 'x' }]);
      expect(c.tri).not.toBe('OK');
      expect(c.notRun).toBe(true);
      expect(c.text).toMatch(/not run yet/);
    });
  }
  it('a gate a Stage runs keeps its state', () => expect(cg([{ type: 'check', state: 'clear', stages: 2 }])[0].tri).toBe('OK'));
  // the count agrees with its verb (copy-lint agreement): '1 has not run yet', never '1 not run yet'
  it('the strip counts gates not run with a verb that agrees', () => {
    expect(gatesSaid(cg([{ type: 'check', state: 'clear', stages: 0 }, { type: 'impact', state: 'clear', stages: 2 }]))).toBe('2 checks: 1 has not run yet, 1 passes');
    expect(gatesSaid(cg([{ type: 'check', state: 'clear', stages: 0 }, { type: 'impact', state: 'clear', stages: 0 }]))).toBe('2 checks: 2 have not run yet');
  });
});
