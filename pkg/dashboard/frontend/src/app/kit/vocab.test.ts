import { describe, it, expect } from 'vitest';
import { SIG, sigOf } from './vocab.ts';
import { complianceTone, complianceWord, swTone, money } from './kit.ts';

describe('compliance vocabulary', () => {
  it.each([
    ['Compliant', 'ok', 'compliant'], ['NonCompliant', 'err', 'not compliant'], ['Invalid', 'err', 'invalid'],
    ['Warning', 'warn', 'warning'], ['Unknown', 'unknown', 'unknown'], ['Reference', 'reference', 'not judged'],
    ['NotEvaluated', 'reference', 'not evaluated'], ['Bogus', 'unknown', 'unknown'], [undefined, 'unknown', 'unknown'],
  ])('%s is %s and reads %s', (s, tone, word) => {
    expect(complianceTone(s)).toBe(tone);
    expect(complianceWord(s)).toBe(word);
  });
  it('never reads a status it does not know as compliant', () => expect(complianceTone('compliant')).toBe('unknown'));
});

describe('signature vocabulary (D5)', () => {
  it.each([
    ['verified', 'ok'], ['signed', 'ok'], ['unsigned', 'unknown'], ['untrusted', 'warn'], ['dangling', 'err'],
    ['invalid', 'err'], ['unverified', 'err'], ['not-checked', 'unknown'], ['unknown', 'unknown'], ['nonsense', 'unknown'],
  ])('%s is %s', (v, tone) => expect(sigOf(v)[0]).toBe(tone));
  it('a dangling event is an error whatever its verdict', () => expect(sigOf({ verdict: 'verified', dangling: true })).toBe(SIG.dangling));
  it('reads a missing verdict as unknown', () => expect(sigOf(null)).toBe(SIG.unknown));
});

describe('sw tones', () => {
  it.each([['verified', 'ok'], ['pass', 'ok'], ['expired', 'warn'], ['fail', 'err'], ['unsigned', 'unknown'], ['reference', 'unknown'], ['x', 'unknown']])('%s is %s', (s, t) => expect(swTone(s)).toBe(t));
});

describe('money', () => {
  it('names the currency and keeps cents only under 10', () => {
    expect(money(1234, 'EUR')).toMatch(/EUR/);
    expect(money(1234, 'EUR')).not.toMatch(/[.,]\d\d\b(?!\d)/);
    expect(money(4.5, 'USD')).toMatch(/4[.,]50/);
  });
});
