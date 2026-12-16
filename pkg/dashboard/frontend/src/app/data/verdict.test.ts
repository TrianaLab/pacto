// The verdict source (#600 M16 phase 1, test b): every finding has one name and one result on every page that names it,
// a failing check never reads Can't tell, and a decision's checklist is its confirm step's checklist.
import { describe, it, expect } from 'vitest';
import { checkTri, stateTri, findingTri, findingOf, sevOf, keepsText, checklistOf, verdict } from './verdict.ts';
import { problemsOf, drillItems } from './api/home.ts';
import { toProblem } from './api/entity.ts';
import { attentionOf, waitsOf } from './attention.svelte.ts';
import { decisionOf, decisionPlan, modelOf, setHeld } from './api/delivery.ts';
import { DIM, FAMILY } from './api/findings.ts';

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

  it('names a readiness check by this Stage\'s threshold and says why a check cannot tell', () => {
    const [r, u] = checklistOf([{ gate: 'pacto.readiness', result: 'Fail', citation: { score: 50, minScore: 80 } }, { gate: 'pacto.health', result: 'Unknown' }]);
    expect(r.text).toBe('Readiness 50 of 80: Problem');
    expect(u.text).toBe("Health: Can't tell, the check gave no reason");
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
    // a finding named by its repository matches the wait named by its service
    expect(findingOf(it0('registry.pacto.demo/story/orders', 'readiness', 'error'), { waits: [{ svc: 'orders', ver: '1.4.1', env: 'prod', dim: 'readiness' }] }).waits?.ver).toBe('1.4.1');
  });

  it('r4 C2: a step still ahead of the decision is pending, never a green check', () => {
    const op = { metadata: { namespace: 'test', name: 'pay-1-9-0' }, spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'pay', actor: { user: 'promoter' } }, status: { phase: 'Held', question: 'Promote?', plan: { toVersion: '1.9.0', verdicts: [] } } };
    const env = { asOf: '2026-12-11T10:00:00Z', completeness: 'complete', environments: [], moving: [], ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'test', 'prod'], services: 1, provenance: 'declared', source: 'stages', segments: [] }] } as never;
    const D = decisionOf({ operation: op, actions: ['approve'], environment: 'test' } as never, modelOf(env, null), env, null);
    expect(D.where.map((x) => [x.name, x.state])).toEqual([['dev', 'ok'], ['test', 'unknown'], ['prod', 'pending']]);
    expect(D.where[2].sub).toBe('next, once its gate passes');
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
    expect(D.checks![1].text).toBe("Impact: Can't tell, 2.2.0 is new");
  });
});
