import { describe, it, expect } from 'vitest';
import { keepEqual } from './keepEqual.ts';

describe('keepEqual', () => {
  it('an equal answer comes back as the previous object itself', () => {
    const prev = { meta: { asOf: 't1' }, items: [{ id: 'a', n: 1 }, { id: 'b', n: 2 }] };
    const next = JSON.parse(JSON.stringify(prev));
    expect(keepEqual(prev, next)).toBe(prev);
  });

  it('a changed answer keeps the identity of every unchanged part', () => {
    const prev = { meta: { asOf: 't1' }, items: [{ id: 'a', n: 1 }, { id: 'b', n: 2 }] };
    const next = { meta: { asOf: 't2' }, items: [{ id: 'a', n: 1 }, { id: 'b', n: 3 }] };
    const out = keepEqual(prev, next);
    expect(out).not.toBe(prev);
    expect(out).toEqual(next);
    expect(out.items[0]).toBe(prev.items[0]);
    expect(out.items[1]).not.toBe(prev.items[1]);
    expect(out.meta).not.toBe(prev.meta);
  });

  it('an added or removed key or item is a change', () => {
    const prev: Record<string, unknown> = { a: 1, list: [1, 2] };
    expect(keepEqual(prev, { a: 1, b: undefined, list: [1, 2] })).not.toBe(prev);
    expect(keepEqual(prev, { list: [1, 2] } as Record<string, unknown>)).not.toBe(prev);
    const shorter = keepEqual(prev, { a: 1, list: [1] });
    expect(shorter).toEqual({ a: 1, list: [1] });
  });

  it('a different shape or a non-plain value takes the new value', () => {
    expect(keepEqual<unknown>({ a: 1 }, [1])).toEqual([1]);
    expect(keepEqual<unknown>(null, { a: 1 })).toEqual({ a: 1 });
    const d = new Date(0);
    expect(keepEqual<unknown>(new Date(0), d)).toBe(d);
    expect(keepEqual(NaN, NaN)).toBeNaN();
  });
});
