// The problem drill's levels (#600 D4): each story in to its origin and out to its impact.
import { describe, it, expect } from 'vitest';
import { buildDrill, drillId, parseDrillId, storyOf, drillPath, levelAt, zoomIn, showImpact, stepBack, known, otherEnd, heldInput, type DrillInput, type DrillItem } from './drill';

const item = (o: Partial<DrillItem>): DrillItem => ({
  entity: { kind: 'service', key: 'billing-gateway-3', label: 'billing-gateway-3' }, service: 'billing-gateway-3',
  label: 'billing-gateway-3', severity: 'warning', code: 'X', category: 'other', summary: 'S', reason: 'R', ...o,
});
const service = {
  entity: { kind: 'service', key: 'billing-gateway-3', label: 'billing-gateway-3', businessDomain: 'billing' },
  ownership: { ref: { kind: 'owner', key: 'team:billing', label: 'billing', href: '/fleet/owners/team%3Abilling' } },
  dependents: { total: 2, items: [{ kind: 'service', key: 'checkout', label: 'checkout' }, { kind: 'service', key: 'invoices', label: 'invoices' }] },
  dependencies: { total: 1, items: [{ kind: 'service', key: 'billing-publisher-3', label: 'billing-publisher-3' }] },
  currentRevision: { kind: 'revision', key: 'billing-gateway-3@sha256:aa', label: 'billing-gateway-3 1.4.0' },
};
const input = (it: DrillItem, o: Partial<DrillInput> = {}): DrillInput => ({ item: it, service, partial: false, ...o });
const ids = (m: ReturnType<typeof buildDrill>) => m.chain.map((l) => l.id);

describe('drill ids', () => {
  it('round-trips a key that holds the separator', () => {
    const id = drillId({ code: 'NON_COMPLIANT', entity: { kind: 'target', key: 'c/prod~x/Deployment/a' }, service: 'a' });
    expect(parseDrillId(id)).toEqual({ code: 'NON_COMPLIANT', kind: 'target', key: 'c/prod~x/Deployment/a', service: 'a' });
    expect(parseDrillId('nonsense')).toBeNull();
  });
});

describe('stories', () => {
  it('picks the story from the category, then the entity kind', () => {
    expect(storyOf({ category: 'out-of-range', entity: { key: 'a' } })).toBe('range');
    expect(storyOf({ category: 'undeclared', entity: { key: 'a' } })).toBe('undeclared');
    expect(storyOf({ category: 'readiness', entity: { key: 'a' } })).toBe('readiness');
    expect(storyOf({ category: 'knowledge', entity: { key: 'a' } })).toBe('gap');
    expect(storyOf({ category: 'cluster', entity: { key: 'a' } })).toBe('cluster');
    expect(storyOf({ category: 'non-compliant', entity: { kind: 'target', key: 'a' } })).toBe('runtime');
    expect(storyOf({ category: 'stale', entity: { kind: 'source', key: 'a' } })).toBe('cluster');
    expect(storyOf({ category: 'health', entity: { kind: 'external', key: 'a' } })).toBe('outage');
    expect(storyOf({ category: 'invalid', entity: { kind: 'revision', key: 'a' } })).toBe('other');
  });

  it('range: fleet › domain › service › dependency › field, out to consumers, with Accept and the owner', () => {
    const m = buildDrill(input(item({ category: 'out-of-range', label: 'billing-gateway-3 depends on billing-publisher-3',
      reason: 'billing-gateway-3 accepts billing-publisher-3 ^1.8, and billing-publisher-3 runs 2.7.16' })));
    expect(ids(m)).toEqual(['fleet', 'domain', 'service', 'dependency', 'field']);
    expect(m.chain[m.start].id).toBe('service');
    const dep = m.chain[3];
    // The ✕ sits on the dependency (the edge), never on the healthy provider.
    expect(dep.center.tone).toBe('warn');
    expect(dep.right!.nodes[0]).toMatchObject({ label: 'billing-publisher-3', tone: 'neutral' });
    expect(m.impact.right!.nodes.map((n) => n.label)).toEqual(['checkout', 'invoices']);
    expect(m.action.accept).toEqual({ key: 'billing-gateway-3', name: 'billing-gateway-3' });
    expect(m.action.contact?.label).toBe('billing');
    expect(m.headline).toContain('runs 2.7.16');
  });

  it('undeclared: in to the observed call and the contract that leaves it out', () => {
    const m = buildDrill(input(item({ category: 'undeclared', label: 'billing-gateway-3 calls ledger', reason: 'observed calls' })));
    expect(ids(m).slice(-2)).toEqual(['call', 'contract']);
    expect(m.chain.at(-2)!.center.label).toBe('billing-gateway-3 → ledger');
  });

  it('runtime: in to the target finding and its contract path', () => {
    const m = buildDrill(input(item({ category: 'non-compliant', severity: 'error', entity: { kind: 'target', key: 't', label: 'prod / orders' } }),
      { subject: { findings: { total: 1, items: [{ code: 'PORT_MISMATCH', message: 'port 8081 is not 8080', contractPath: 'runtime.ports[0]', severity: 'error' }] } } }));
    expect(ids(m).slice(-2)).toEqual(['target', 'finding']);
    expect(m.chain.at(-1)!.center).toMatchObject({ label: 'runtime.ports[0]', tone: 'err' });
  });

  it('readiness: in to the failing check; out says the promotions it blocks are unknown, never none', () => {
    const m = buildDrill(input(item({ category: 'readiness', check: 'runbook', reason: 'readiness scores 11' })));
    expect(ids(m).slice(-2)).toEqual(['check', 'evidence']);
    expect(m.chain.at(-2)!.right!.nodes[0].label).toBe('runbook');
    expect(m.impact.answer).toMatch(/^Unknown/);
  });

  it('gap, cluster and outage each end on their origin', () => {
    expect(ids(buildDrill(input(item({ category: 'knowledge', code: 'NO_SUMMARY' })))).at(-1)).toBe('section');
    const c = buildDrill(input(item({ category: 'cluster', service: '', entity: { kind: 'source', key: 's', label: 'us-west' } }),
      { service: null, subject: { health: 'unavailable', entities: { total: 3, items: [{ kind: 'target', key: 't1' }] } } }));
    expect(ids(c)).toEqual(['fleet', 'source']);
    expect(c.impact.answer).toContain('1 answer shown of 3');
    const o = buildDrill(input(item({ category: 'health', service: '', entity: { kind: 'external', key: 'stripe', label: 'stripe' } }),
      { service: null, subject: { consumers: [{ service: { kind: 'service', key: 'checkout' } }] } }));
    expect(ids(o).at(-1)).toBe('external');
    expect(o.impact.right!.nodes[0].label).toBe('checkout');
  });
});

describe('impact over a partial answer', () => {
  it('says unknown, never none', () => {
    const m = buildDrill(input(item({}), { partial: true, service: { ...service, dependents: { total: 0, items: [] } } }));
    expect(m.impact.answer).toMatch(/^Unknown/);
    expect(known(2, 2, true, 'consumer')).toContain('others are unknown');
    expect(known(0, 0, false, 'consumer')).toBe('No consumers');
  });
});

describe('paths', () => {
  const m = buildDrill(input(item({ category: 'out-of-range', label: 'a depends on b' })));
  it('opens at the start, zooms in to the origin and out to the impact, and steps back', () => {
    const p = drillPath(m, '');
    expect(p).toEqual(['fleet', 'domain', 'service']);
    expect(zoomIn(m, p)).toEqual([...p, 'dependency']);
    expect(zoomIn(m, ['fleet', 'domain', 'service', 'dependency', 'field'])).toBeNull();
    expect(levelAt(m, showImpact(p)).id).toBe('impact');
    expect(zoomIn(m, showImpact(p))).toBeNull();
    expect(stepBack(['fleet'])).toBeNull();
    expect(stepBack(p)).toEqual(['fleet', 'domain']);
  });
  it('keeps only the valid prefix of a hand-written path', () => {
    expect(drillPath(m, 'fleet,domain,bogus')).toEqual(['fleet', 'domain']);
    expect(drillPath(m, 'fleet,impact,service')).toEqual(['fleet', 'impact']);
    expect(drillPath(m, 'bogus')).toEqual(['fleet', 'domain', 'service']);
  });
  it('reads the other end of a label', () => {
    expect(otherEnd('a depends on b', 'depends on')).toBe('b');
    expect(otherEnd('a', 'calls')).toBe('');
  });
});

describe('held promotion', () => {
  const op = (o: { phase?: string; impact?: string } = {}) => ({
    explanation: {
      spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'payments-prod', params: { from: 'sha256:a', to: 'sha256:b' } }, status: { phase: o.phase ?? 'Held' },
      verdicts: [{ gate: 'pacto.diff', result: 'Unknown', citation: { classification: 'BREAKING' }, message: 'removes the field amount' },
        { gate: 'pacto.impact', result: 'Unknown', citation: { completeness: o.impact ?? 'complete' } }],
    },
    operation: { metadata: { namespace: 'prod', name: 'op1' }, status: { question: 'payments 2.0.0 removes a field checkout reads. Ship it?',
      plan: { floor: { owners: ['team-checkout'], consumers: ['checkout'] } } } },
    environment: 'production', versions: { 'sha256:a': '1.4.0', 'sha256:b': '2.0.0' },
  });
  const id = 'held~operation~prod/op1~billing-gateway-3';

  it('fleet › domain › Stage › change › diff, out to what waits, with Decide and the owner', () => {
    const inp = heldInput(id, op(), service)!;
    const m = buildDrill(inp);
    expect(m.story).toBe('held');
    expect(ids(m)).toEqual(['fleet', 'domain', 'stage', 'change', 'diff']);
    expect(m.chain[m.start].id).toBe('domain');
    expect(m.chain[2].center).toMatchObject({ label: 'prod/payments-prod', sub: 'production' });
    expect(m.chain[3].left!.nodes.map((n) => n.label)).toEqual(['team-checkout']);
    expect(m.chain[4].center.label).toBe('BREAKING');
    expect(m.chain[4].answer).toContain('removes the field amount');
    expect(m.impact.right!.nodes.map((n) => n.label)).toEqual(['checkout']);
    expect(m.impact.answer).toContain('team-checkout');
    expect(m.action.decide).toBe('#/delivery/changes/prod/op1');
    expect(m.action.contact?.label).toBe('billing');
    expect(m.headline).toBe('Promote 1.4.0 to 2.0.0 on prod/payments-prod: payments 2.0.0 removes a field checkout reads. Ship it?');
    expect(drillId(inp.item)).toBe(id);
  });

  it('says what waits is unknown over a partial impact, and that the diff is unknown without its check', () => {
    const d = op({ impact: 'partial' });
    d.explanation.verdicts = d.explanation.verdicts.filter((v) => v.gate !== 'pacto.diff');
    const m = buildDrill(heldInput(id, d, null)!);
    expect(ids(m)).toEqual(['fleet', 'stage', 'change', 'diff']);
    expect(m.chain.at(-1)!.answer).toMatch(/^Unknown/);
    expect(m.impact.answer).toContain('others are unknown');
  });

  it('is no problem once the change is no longer held', () => {
    expect(heldInput(id, op({ phase: 'Running' }), service)).toBeNull();
  });
});
