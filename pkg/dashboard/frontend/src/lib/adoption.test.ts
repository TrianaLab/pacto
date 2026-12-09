import { describe, it, expect } from 'vitest';
import { adoptionLine, updatesBetween, inBlock, planState, rowsOfService, stepLabel, verdictOf, objectLabel } from './adoption.ts';
import type { AdoptionRow } from './api.ts';

const row = (x: Partial<AdoptionRow>): AdoptionRow => ({ object: { kind: 'Application', namespace: 'shop', name: 'cart' }, step: 'gate', revert: 'r', asOf: '', ...x });

describe('adoption words', () => {
  it('counts changed, added and gone rows between two answers', () => {
    const a = row({}), b = row({ object: { kind: 'Application', namespace: 'shop', name: 'orders' } });
    expect(updatesBetween([a, b], [a, b])).toBe(0);
    expect(updatesBetween([a, b], [{ ...a, gate: 'clear' }])).toBe(2);
    expect(updatesBetween([a], [a, b])).toBe(1);
  });
  it('never reads an empty verdict as clear', () => {
    expect(verdictOf(undefined).word).toBe('unknown');
    expect(verdictOf('clear').word).toBe('clear');
    expect(verdictOf('blocked').tone).toBe('err');
    expect(verdictOf('unverified').glyph).toBe('?');
  });
  it('says the step and the plan state on one line', () => {
    expect(stepLabel('oci')).toBe('OCIOps');
    expect(stepLabel('other')).toBe('other');
    expect(adoptionLine(row({}))).toBe('Adoption: gate · gate unknown');
    expect(planState(row({ step: 'oci' }))).toBe('switch not planned yet');
    expect(planState(row({ step: 'oci', operation: 'op', approval: 'a person approves' }))).toBe('switch waits for a person');
    expect(planState(row({ step: 'oci', operation: 'op' }))).toBe('switch under way');
    expect(planState(row({ refusal: { code: 'NoSignedBundle', cli: '', message: '', path: '' } }))).toBe('refused: NoSignedBundle');
  });
  it('keeps the OCIOps step and a revert under way in the block', () => {
    expect(inBlock(row({ step: 'oci' }))).toBe(true);
    expect(inBlock(row({ operation: 'release-1' }))).toBe(true);
    expect(inBlock(row({}))).toBe(false);
  });
  it('matches a service by its Stage first, then by the object name', () => {
    const rows = [row({ service: 'payments', object: { kind: 'Application', namespace: 'p', name: 'pay' } }), row({})];
    expect(rowsOfService(rows, 'payments')).toHaveLength(1);
    expect(rowsOfService(rows, 'cart')[0].object.name).toBe('cart');
    expect(objectLabel(rows[1])).toBe('Application shop/cart');
  });
});
