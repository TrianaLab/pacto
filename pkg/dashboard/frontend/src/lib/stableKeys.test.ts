import { describe, it, expect } from 'vitest';
import { stableKeys } from './stableKeys.ts';

describe('stableKeys', () => {
  it('keeps every row key when an item lands in front', () => {
    const base = (x: { id: string }) => x.id;
    const before = stableKeys([{ id: 'a' }, { id: 'b' }], base);
    const after = stableKeys([{ id: 'new' }, { id: 'a' }, { id: 'b' }], base);
    expect(after.slice(1)).toEqual(before);
  });
  it('tells apart items that share a base key', () => {
    expect(stableKeys(['x', 'x', 'y', 'x'], (s) => s)).toEqual(['x', 'x#1', 'y', 'x#2']);
  });
});
