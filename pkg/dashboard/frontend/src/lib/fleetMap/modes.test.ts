import { describe, it, expect } from 'vitest';
import { GAP_KINDS, edgeEmphasis, groupEmphasis, groupModeLine, nodeEmphasis, ribbonEmphasis, toggleGap, type Mode } from './modes';
import { mapAnswer } from './testkit';
import type { MapEdge, MapGroup, MapNode } from './lens';

const node = (over: Partial<MapNode>): MapNode => ({ key: 'k', name: 'k', x: 0, y: 0, ...over });
const edge = (over: Partial<MapEdge>): MapEdge => ({ from: 0, to: 1, ...over });

describe('fleet map modes', () => {
  it('only problems keeps healthy as grey context', () => {
    const m: Mode = { kind: 'problems' };
    expect(nodeEmphasis(node({ severity: 'error' }), m)).toBe(true);
    expect(nodeEmphasis(node({ severity: 'warning' }), m)).toBe(true);
    expect(nodeEmphasis(node({ severity: 'info' }), m)).toBe(false);
    expect(nodeEmphasis(node({}), m)).toBe(false);
    expect(edgeEmphasis(edge({ problem: { code: 'BREAKING', severity: 'error' } }), m)).toBe(true);
    expect(edgeEmphasis(edge({ difference: 'observed-not-expected' }), m)).toBe(false);
    const [payments, checkout] = mapAnswer().groups!;
    expect(groupEmphasis(payments, m)).toBe(true);
    expect(groupEmphasis(checkout, m)).toBe(false);
    expect(groupModeLine(payments, m)).toBe('has problems'); // text diet: a state in words, never a count
    expect(ribbonEmphasis({ from: 0, to: 1, total: 4, problems: 2 }, m)).toBe(2);
  });

  it('the Security lens emphasises the services that carry an open advisory and dims the rest (U37)', () => {
    const m: Mode = { kind: 'security', carriers: new Set(['pay']) };
    expect(nodeEmphasis(node({ name: 'pay' }), m)).toBe(true);
    expect(nodeEmphasis(node({ name: 'other' }), m)).toBe(false);
    expect(nodeEmphasis(node({ name: 'pay', external: true }), m)).toBe(false);
    expect(groupModeLine(mapAnswer().groups![0], m)).toBe('open it: carriers draw red'); // audit r3 W11: the lens names what the group bubble cannot count
  });

  it('the Security lens judges every service Unknown and leaves external systems as context when no vulnerability evidence is read', () => {
    const m: Mode = { kind: 'security', carriers: null };
    expect(nodeEmphasis(node({}), m)).toBe(true);
    expect(nodeEmphasis(node({ inferred: true }), m)).toBe(true);
    expect(nodeEmphasis(node({ external: true }), m)).toBe(false);
    expect(edgeEmphasis(edge({ problem: { code: 'BREAKING', severity: 'error' } }), m)).toBe(false);
    const [payments] = mapAnswer().groups!;
    expect(groupEmphasis(payments, m)).toBe(true);
    expect(groupModeLine(payments, m)).toBe('vulnerabilities unknown');
    expect(ribbonEmphasis({ from: 0, to: 1, total: 4, problems: 2 }, m)).toBe(0);
  });

  it('gaps chips toggle each kind', () => {
    let gaps = new Set(GAP_KINDS);
    gaps = toggleGap(gaps, 'observed-only');
    expect([...gaps].sort()).toEqual(['expected-only', 'insufficient']);
    gaps = toggleGap(gaps, 'observed-only');
    expect(gaps.has('observed-only')).toBe(true);
    // The last kind never leaves: gaps mode always shows something.
    expect([...toggleGap(new Set(['insufficient'] as const), 'insufficient')]).toEqual(['insufficient']);
    const m: Mode = { kind: 'gaps', gaps: new Set(['expected-only']) };
    expect(nodeEmphasis(node({ match: 'expected-only' }), m)).toBe(true);
    expect(nodeEmphasis(node({ match: 'observed-only' }), m)).toBe(false);
    expect(nodeEmphasis(node({ match: 'matched' }), m)).toBe(false);
    expect(edgeEmphasis(edge({ difference: 'expected-not-observed' }), m)).toBe(true);
    expect(edgeEmphasis(edge({ difference: 'matched' }), m)).toBe(false);
    expect(ribbonEmphasis({ from: 0, to: 1, total: 4, matched: 2, expectedOnly: 1, observedOnly: 1 }, m)).toBe(1);
    // payments: services expected-only 0 + dependencies expected-only 1.
    expect(groupModeLine(mapAnswer().groups![0], m)).toBe('holds gaps');
  });

  it('missing filter dims complete services', () => {
    const any: Mode = { kind: 'missing', section: 'any' };
    const readiness: Mode = { kind: 'missing', section: 'readiness' };
    const complete = node({ percentComplete: 100, missing: [] });
    const partial = node({ percentComplete: 60, missing: ['configuration', 'readiness'] });
    const unjudged = node({ inferred: true });
    expect([complete, partial, unjudged].map((n) => nodeEmphasis(n, any))).toEqual([false, true, false]);
    expect(nodeEmphasis(partial, readiness)).toBe(true);
    expect(nodeEmphasis(node({ percentComplete: 80, missing: ['owner'] }), readiness)).toBe(false);
    const g = { ...mapAnswer().groups![0], percentComplete: 72 } as MapGroup;
    expect(groupModeLine(g, any)).toBe('parts missing'); // text diet: a state in words, never a percent
    expect(groupModeLine({ ...g, percentComplete: undefined }, any)).toBe('not judged');
    expect(groupEmphasis({ ...g, percentComplete: 100 }, any)).toBe(false);
    // A group is emphasised for the chosen section only, and never when nothing in it is judged.
    const missesOwner = { ...g, missing: [{ section: 'owner' as const, count: 2 }] };
    expect(groupEmphasis(missesOwner, any)).toBe(true);
    expect(groupEmphasis(missesOwner, { kind: 'missing', section: 'owner' })).toBe(true);
    expect(groupEmphasis(missesOwner, readiness)).toBe(false);
    expect(groupEmphasis({ ...g, percentComplete: undefined, missing: undefined }, any)).toBe(false);
    expect(groupEmphasis({ ...g, percentComplete: 72, missing: undefined }, any)).toBe(false);
  });

  it('gaps emphasise a runtime-inferred call by its match state', () => {
    const observedOnly: Mode = { kind: 'gaps', gaps: new Set(['observed-only']) };
    expect(edgeEmphasis({ from: 0, to: 1, inferred: true, match: 'observed-only' }, observedOnly)).toBe(true);
    expect(edgeEmphasis({ from: 0, to: 1, difference: 'observed-not-expected' }, observedOnly)).toBe(true);
    expect(edgeEmphasis({ from: 0, to: 1, difference: 'matched', match: 'matched' }, observedOnly)).toBe(false);
  });

});
