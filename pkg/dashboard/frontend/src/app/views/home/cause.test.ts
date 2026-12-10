// The cause of a finding (#600 M15o): its words, its family and the evidence a dependency family draws with versions.
import { describe, it, expect } from 'vitest';
import { causeOf, refName, sentenceOf, worstFirst, FAMILY } from './cause.ts';

const ent = { key: 'service:billing', kind: 'service', label: 'billing', href: '' } as never;
const succ = { severity: 'error', category: 'lifecycle', code: 'SUCCESSOR_OUT_OF_RANGE', label: 'billing uses postgresql', summary: "Its range excludes the provider's successor", reason: 'billing accepts postgresql ^16.0.0, which excludes its successor 17.0.0', nextStep: 'Widen the range', nextAction: { verb: 'edit-contract', cli: 'pacto ci' }, service: 'billing', entity: ent, source: 'pacto' } as never;
const edge = (over = {}) => ({ from: { label: 'billing' }, to: { label: 'postgresql' }, relation: 'dependency', declaredClaims: { items: [{ compatibility: '^16.0.0', rangeStatus: 'unknown' }] }, providerLifecycle: { deprecated: '2026-11-01', sunset: '2027-06-30', successor: 'oci://ghcr.io/x/postgresql:17.0.0' }, ...over }) as never;

describe('causeOf', () => {
  it('says the cause in words and keeps the code as secondary text', () => {
    const c = causeOf(succ, []);
    expect(c.sentence).toBe('Billing accepts postgresql ^16.0.0, which excludes its successor 17.0.0.');
    expect(c.code).toBe('SUCCESSOR_OUT_OF_RANGE');
    expect(c.family).toBe('lifecycle');
    expect(c.cli).toBe('pacto ci');
    expect(c.facts).toContainEqual(['Seen by', 'pacto']);
    expect(c.evidence, 'no neighbourhood, nothing drawn').toBeNull();
  });
  it('draws the accepted range, the provider and the successor the range excludes, each with its version', () => {
    const e = causeOf(succ, [edge(), edge({ to: { label: 'redis' } })]).evidence!;
    expect(e.left![0]).toMatchObject({ label: 'billing', edge: { label: 'accepts ^16.0.0' } });
    expect(e.center).toMatchObject({ label: 'postgresql', sub: 'sunset 2027-06-30' });
    expect(causeOf(succ, [edge()]).facts).toContainEqual(['Deprecated since', '2026-11-01']);
    expect(e.right![0]).toMatchObject({ label: 'postgresql 17.0.0', sub: 'outside ^16.0.0', tone: 'err', edge: { label: 'excluded' } });
  });
  it('maps every family the drill knows and orders the worst first', () => {
    expect(new Set(Object.values(FAMILY))).toEqual(new Set(['lifecycle', 'range', 'ownership', 'compliance', 'readiness', 'health', 'evidence', 'knowledge', 'cluster', 'delivery']));
    expect(worstFirst([{ severity: 'info' }, { severity: 'error' }, { severity: 'warning' }] as never).map((i: { severity: string }) => i.severity)).toEqual(['error', 'warning', 'info']);
  });
  it('names a successor reference as a reader says it', () => {
    expect(refName('oci://ghcr.io/x/postgresql:17.0.0')).toBe('postgresql 17.0.0');
    expect(refName('oci://ghcr.io/x/pg@sha256:0123456789abcdef0123')).toBe('pg sha256:0123456789ab');
    expect(refName('pg')).toBe('pg');
    expect(sentenceOf('done.')).toBe('Done.');
  });
});
