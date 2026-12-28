// R11-06 (RC64): the platform map's planned change holds only what the person changed. A draft loaded and saved without an
// edit writes the published document unchanged, whatever order the server wrote its keys or a ladder's rules in (Go marshals
// maps sorted) and however many rules a ladder has (the editor holds one per ladder); one edit changes exactly that ladder.
import { describe, it, expect, afterEach } from 'vitest';
import { mapOf, edLoad, edSave, edGraph, mapDoc, type PlatformMap } from '../api/arrives.ts';
import { mapPlan, mapCount } from './mapReview.ts';
import { canon } from '../plain.ts';

const meta = { asOf: '2026-12-24T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['test', 'prod', 'staging'], environmentTiers: {}, environments: [], ladders: [], ...meta };
// the platform map as the registry serves it: every object's keys sorted, as Go writes them
const sorted = (v: unknown): unknown => JSON.parse(canon(v));
const DOC = sorted({
  environments: [{ name: 'test', offerings: ['postgresql'] }, { name: 'prod', upstreams: ['test', 'staging'] }, { name: 'staging' }],
  ladders: [{ name: 'main', path: ['test', 'prod'], gates: { 'test>prod': ['check', 'person'] } }, { name: 'edge', path: ['staging', 'prod'] }],
  assignments: [{ ladder: 'main', default: true }, { ladder: 'edge', label: 'tier=edge' }, { ladder: 'edge', domain: 'loyalty' }, { ladder: 'main', team: 'growth' }],
}) as Record<string, unknown>;
const RULES = { main: { k: 'default' as const }, edge: { k: 'label' as const, v: 'tier=edge' } };
const map = (doc = DOC): NonNullable<PlatformMap> => ({ ...mapOf(ENV as never, '', doc), doc, rules: RULES });
const rulesOf = (doc: Record<string, unknown>, l: string) => (doc.assignments as { ladder: string }[]).filter((a) => a.ladder === l).map(canon).sort();

describe('the platform map draft round-trips (R11-06)', () => {
  afterEach(() => localStorage.clear());
  it('a draft saved with no edit writes the published document and plans nothing', () => {
    const m = map();
    const d = edLoad(m); edSave(d);
    expect(canon(mapDoc(edGraph(m, d), d))).toBe(canon(DOC));
    expect(mapCount(mapPlan(m, d)).objects).toBe(0);
  });
  it('one edit changes exactly that ladder\'s rules, never another ladder\'s', () => {
    const m = map();
    const d = edLoad(m);
    d.ladders.find((l) => l.name === 'edge')!.rule = { k: 'domain', v: 'payments' };
    edSave(d);
    const out = mapDoc(edGraph(m, d), d);
    expect(rulesOf(out, 'main')).toEqual(rulesOf(DOC, 'main'));
    expect(rulesOf(out, 'edge')).not.toEqual(rulesOf(DOC, 'edge'));
    const { assignments: _a, ...rest } = out; const { assignments: _b, ...was } = DOC; void _a; void _b;
    expect(canon(rest)).toBe(canon(was));
    expect(mapPlan(m, d).map((x) => x.of)).toEqual(['ladder:edge']);
  });
});
