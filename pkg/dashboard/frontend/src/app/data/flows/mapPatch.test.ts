// R8-07 (RC73): a platform map write differs from the published document only where its flow changed it, and Review says
// exactly the difference of the bytes sent.
import { describe, it, expect } from 'vitest';
import { patchDoc, docDiff } from './mapPatch.ts';
import { mapOf, mapDoc, edFrom, edGraph, availOf, rulesOf, type EdDraft } from '../api/arrives.ts';
import { availChanges, availSaid } from '../builder/avail.ts';

const meta = { asOf: '2026-12-24T10:00:00Z', completeness: 'complete' };
// the Stages read names an environment the document does not hold (dev), a ladder the document does not name
// (dev → staging → prod), and the gates in another order than the document's
const ENV = {
  environmentNames: ['dev', 'test', 'staging', 'prod'], environmentTiers: { prod: 'prod' }, environments: [],
  ladders: [
    { id: 'main', name: 'main', colour: 0, stations: ['test', 'staging', 'prod'], services: 2, provenance: 'declared', source: 'stages', segments: [{ from: 'staging', to: 'prod', gates: [{ type: 'rollout', rule: '', state: 'pass', stages: 1 }, { type: 'person', rule: '', state: 'pass', stages: 1 }] }] },
    { id: 'dsp', name: 'dev → staging → prod', colour: 1, stations: ['dev', 'staging', 'prod'], services: 1, provenance: 'read', source: 'stages', segments: [] },
  ],
};
const DOC = {
  maxLifetime: '72h',
  environments: [{ name: 'test', offerings: ['redis'] }, { name: 'staging', upstreams: ['test'], offerings: ['redis'] }, { name: 'prod', upstreams: ['staging'], offerings: ['redis'] }],
  ladders: [{ name: 'main', path: ['test', 'staging', 'prod'], gates: { 'staging>prod': ['person', 'rollout'] } }],
  assignments: [{ ladder: 'main', default: true }],
};
// as readMap reads it: the Stages' graph over the published document, with its offerings, rules and gate blocks
const map = () => { const doc = structuredClone(DOC), blocks = [{ name: 'platform-map', values: doc }], g = { person: 'person', rollout: 'rollout' };
  return { ...mapOf({ ...ENV, ...meta } as never, '', doc, g), avail: availOf(blocks), rules: rulesOf(blocks), blocks: g, doc }; };
// every path at which two JSON values differ
function paths(a: unknown, b: unknown, at = ''): string[] {
  if (JSON.stringify(a) === JSON.stringify(b)) return [];
  if (a && b && typeof a === 'object' && typeof b === 'object' && Array.isArray(a) === Array.isArray(b)) {
    const ks = new Set([...Object.keys(a), ...Object.keys(b)]);
    return [...ks].flatMap((k) => paths((a as Record<string, unknown>)[k], (b as Record<string, unknown>)[k], `${at}.${k}`));
  }
  return [at];
}

describe('a platform map write patches only what its flow collected (R8-07)', () => {
  it('an unchanged draft writes the published document byte for byte', () => {
    const m = map();
    expect(mapDoc(m)).toEqual(DOC);
    expect(mapDoc(edGraph(m, edFrom(m)), edFrom(m))).toEqual(DOC);
  });

  it('offering postgres-small in test, staging and prod changes those three offerings lists and nothing else', () => {
    const m = map();
    const avail = Object.fromEntries(['test', 'staging', 'prod'].map((e) => [e, ['redis', 'postgres-small']]));
    const [c] = availChanges(m, avail) as { values: Record<string, unknown> }[];
    expect(paths(DOC, c.values)).toEqual(['.environments.0.offerings.1', '.environments.1.offerings.1', '.environments.2.offerings.1']);
    // Review says the written difference, and only it
    expect(docDiff(DOC, c.values)).toEqual(['Offerings in test: redis, postgres-small', 'Offerings in staging: redis, postgres-small', 'Offerings in prod: redis, postgres-small']);
    expect(availSaid(m, avail)).toEqual(docDiff(DOC, c.values));
  });

  it('every single-field edit the editor makes differs from the document only at that field', () => {
    const m = map();
    const edits: [string, (d: EdDraft) => void, RegExp][] = [
      ['offerings', (d) => { d.avail = { prod: ['redis', 'pg'] }; }, /^\.environments\.2\.offerings/],
      ['maxLifetime', (d) => { d.maxLifetime = '24h'; }, /^\.maxLifetime$/],
      ['rule', (d) => { d.ladders[0].rule = { k: 'team', v: 'payments' }; }, /^\.assignments/],
    ];
    for (const [, edit, only] of edits) {
      const d = edFrom(m); edit(d);
      const sent = mapDoc(edGraph(m, d), d);
      const diff = paths(DOC, sent);
      expect(diff.length).toBeGreaterThan(0);
      for (const p of diff) expect(p).toMatch(only);
    }
  });

  it('keeps the document\'s own names and upstreams when a ladder elsewhere changes', () => {
    const doc = { environments: [{ name: 'a/b', upstreams: ['x'] }, { name: 'x' }], ladders: [{ name: 'l', path: ['x', 'a/b'] }] };
    const base = { environments: [{ name: 'a-b' }, { name: 'x' }], ladders: [{ name: 'l', path: ['x', 'a-b'] }] };
    const next = { environments: [{ name: 'a-b', offerings: ['p'] }, { name: 'x' }], ladders: [{ name: 'l', path: ['x', 'a-b'] }] };
    expect(patchDoc(doc, base, next)).toEqual({ environments: [{ name: 'a/b', upstreams: ['x'], offerings: ['p'] }, { name: 'x' }], ladders: [{ name: 'l', path: ['x', 'a/b'] }] });
  });
});

it('patches a document that arrives as a reactive proxy', () => {
  const doc = new Proxy({ name: 'platform-map', environments: [{ name: 'test' }] }, {});
  expect(patchDoc(doc, { a: 1 }, { a: 2 })).toMatchObject({ name: 'platform-map', a: 2 });
});

it('a ladder written brings the environments it steps through that the document lacks', () => {
  const base = { environments: [{ name: 'dev' }, { name: 'staging' }, { name: 'prod' }], ladders: [{ name: 'dev-staging-prod', path: ['dev', 'staging', 'prod'] }] };
  const next = { ...base, ladders: [{ name: 'dev-staging-prod', path: ['staging', 'dev', 'prod'] }] };
  const out = patchDoc({ name: 'platform-map', environments: [{ name: 'staging' }, { name: 'prod' }] }, base, next) as { environments: { name: string }[] };
  expect(out.environments.map((e) => e.name)).toEqual(['staging', 'prod', 'dev']);
  // the published upstreams of an environment on that ladder would contradict its new order
  const up = patchDoc({ environments: [{ name: 'staging' }, { name: 'prod', upstreams: ['test', 'staging'] }] }, base, next) as { environments: Record<string, unknown>[] };
  expect(up.environments.find((e) => e.name === 'prod')).not.toHaveProperty('upstreams');
});

// R8-07 (RC73): every Review of a platform map write (the create flow's availability, the platform map's own) says the
// bytes it sends, through writtenMapSaid
import { writtenMapSaid } from './mapPatch.ts';
describe('R8-07: Review names every change the platform map write makes', () => {
  it('the create flow offering in three environments says exactly the three offerings lists it writes', () => {
    const m = map();
    const avail = Object.fromEntries(['test', 'staging', 'prod'].map((e) => [e, ['redis', 'postgres-small']]));
    const plans = availChanges(m, avail).map((c) => ({ c: c as never }));
    expect(writtenMapSaid([{ c: { kind: 'offering', name: 'postgres-small' } }, ...plans], DOC)).toEqual(['Offerings in test: redis, postgres-small', 'Offerings in staging: redis, postgres-small', 'Offerings in prod: redis, postgres-small']);
  });
  it('a write that renamed, added or dropped anything is named, never hidden behind the intent', () => {
    const sent = { ...structuredClone(DOC), environments: [{ name: 'edge-cluster-staging' }, ...DOC.environments.map((e) => ({ name: e.name, offerings: e.offerings }))] };
    const said = writtenMapSaid([{ c: { kind: 'ladder', name: 'platform-map', values: sent } }], DOC);
    expect(said).toContain('Add environment edge-cluster-staging');
    expect(said.some((x) => /^staging is promoted/.test(x))).toBe(true);
  });
});

// R10-06 (RC64): the planned change round-trips every stored field and id. For the platform map document: no edit writes
// it byte for byte and says nothing; each single gate edit on a step writes exactly that step, keeps every other gate id
// the document names (soak, budget, waves the editor does not draw), and Review says it in words, never raw JSON.
import { gatesPatch, docChanges } from './mapPatch.ts';
describe('R10-06: one planned change, patched by id, said in words (RC64)', () => {
  const doc = { maxLifetime: '72h', environments: [{ name: 'test', limits: { maxReplicas: 3 } }, { name: 'prod', upstreams: ['test'] }],
    ladders: [{ name: 'main', path: ['test', 'prod'], gates: { 'test>prod': ['soak', 'person', 'budget', 'waves'] } }], assignments: [{ ladder: 'main', default: true }] };
  // the editor's model of it: only the gates it draws (person), no upstreams, the rule it read
  const model = { maxLifetime: '72h', environments: [{ name: 'test', limits: { maxReplicas: 3 } }, { name: 'prod' }], ladders: [{ name: 'main', path: ['test', 'prod'], gates: { 'test>prod': ['person'] } }], assignments: [{ ladder: 'main', default: true }] };
  it('no edit: the document as it is, and an empty review', () => {
    expect(patchDoc(doc, model, structuredClone(model))).toEqual(doc);
    expect(docChanges(doc, patchDoc(doc, model, structuredClone(model)))).toEqual([]);
  });
  it('every single gate edit writes exactly that step and keeps every untouched id', () => {
    const edits: [string, (m: typeof model) => void, string[]][] = [
      ['add a gate', (m) => { m.ladders[0].gates['test>prod'].push('vuln'); }, ['soak', 'person', 'budget', 'waves', 'vuln']],
      ['take a gate off', (m) => { m.ladders[0].gates['test>prod'] = []; }, ['soak', 'budget', 'waves']],
    ];
    for (const [what, edit, want] of edits) {
      const next = structuredClone(model); edit(next);
      const sent = patchDoc(doc, model, next);
      expect(sent.ladders, what).toEqual([{ ...doc.ladders[0], gates: { 'test>prod': want } }]);
      expect(paths(doc, sent).every((p) => p.startsWith('.ladders.0.gates')), what).toBe(true);
      const said = docChanges(doc, sent);
      expect(said, what).toHaveLength(1);
      expect(said[0].of).toBe('ladder:main');
      expect(said[0].text, what).not.toMatch(/[{}]/);
    }
  });
  it('two gates added on one step are two sentences, one per gate, each naming the one gate it adds', () => {
    const next = structuredClone(model); next.ladders[0].gates['test>prod'].push('vuln', 'window');
    const said = docChanges(doc, patchDoc(doc, model, next));
    expect(said.map((x) => x.text)).toEqual(['Ladder main, step test → prod: adds the gate vuln', 'Ladder main, step test → prod: adds the gate window']);
    expect(new Set(said.map((x) => x.of))).toEqual(new Set(['ladder:main']));
  });
  it('a gate moved to another step leaves the first and joins the second, other ids kept', () => {
    const next = structuredClone(model); next.ladders[0].gates = { 'test>prod': [], 'dev>test': ['person'] } as never;
    expect(gatesPatch(doc.ladders[0].gates, model.ladders[0].gates, next.ladders[0].gates)).toEqual({ 'test>prod': ['soak', 'budget', 'waves'], 'dev>test': ['person'] });
  });
  it('a rule set to what the document has already changes nothing; a nested field is said by its path', () => {
    const next = structuredClone(model); next.environments[0]!.limits!.maxReplicas = 5;
    const sent = patchDoc(doc, model, next);
    expect(sent.assignments).toEqual(doc.assignments);
    expect(docDiff(doc, sent)).toEqual(['Limits › Max replicas of test: 5']);
  });
  it('a raw object value is never said as JSON', () => {
    expect(docDiff({ x: { a: 1 } }, { x: { a: 2, b: { c: 'd' } } }).join(' ')).not.toMatch(/[{}"]/);
  });
});
