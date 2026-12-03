import { describe, it, expect } from 'vitest';
import { yamlLine } from './yaml.ts';

describe('yamlLine', () => {
  it('marks a comment line whole', () => expect(yamlLine('  # note')).toEqual([{ t: '  # note', c: 'c' }]));
  it('marks the key, a quoted value and a trailing comment', () =>
    expect(yamlLine('  name: "x" # why')).toEqual([{ t: '  ' }, { t: 'name', c: 'yk' }, { t: ':' }, { t: ' ' }, { t: '"x"', c: 'a' }, { t: ' # why', c: 'c' }]));
  it('keeps markup in a value as text', () => expect(yamlLine('a: <img src=x>').map((s) => s.t).join('')).toBe('a: <img src=x>'));
});
