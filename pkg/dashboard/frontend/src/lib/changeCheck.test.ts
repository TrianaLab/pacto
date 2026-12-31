import { describe, it, expect } from 'vitest';
import { readRecent, rememberRecent, landedOf } from './changeCheck.ts';

const mem = () => { const m = new Map<string, string>(); return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => { m.set(k, v); } }; };

describe('changeCheck', () => {
  it('remembers the newest five services once each', () => {
    const s = mem();
    for (const k of ['a', 'b', 'c', 'd', 'e', 'f', 'b']) rememberRecent(k, k.toUpperCase(), s);
    expect(readRecent(s).map((r) => r.key)).toEqual(['b', 'f', 'e', 'd', 'c']);
  });
  it('reads a broken or missing store as empty', () => {
    expect(readRecent({ getItem: () => '{nope' })).toEqual([]);
    expect(readRecent({ getItem: () => '[{"key":1},{"key":"x","label":"X"}]' })).toEqual([{ key: 'x', label: 'X' }]);
    expect(readRecent(null)).toEqual([]);
    expect(() => rememberRecent('a', 'A', { getItem: () => null, setItem: () => { throw new Error('quota'); } })).not.toThrow();
  });
  it('keeps the publishes of the feed', () => {
    const ev = (type: string, label: string) => ({ type, at: '2026-11-27T10:00:00Z', text: '', source: 'snapshot', entity: { kind: 'revision', key: label, label, href: `/r/${label}`, parentService: label.split(' ')[0] } });
    // eslint-disable-next-line @typescript-eslint/no-explicit-any -- fixture
    expect(landedOf({ events: [ev('publish', 'p 1.0.0'), ev('status', 'x')] } as any)).toEqual([{ key: 'p 1.0.0@2026-11-27T10:00:00Z', label: 'p 1.0.0', svc: 'p', href: '/r/p 1.0.0', at: '2026-11-27T10:00:00Z' }]);
  });
});
