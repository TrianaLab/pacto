// unified audit round 1, U15 (RC14): every settings value reads in words: never a JSON blob, never a bare unknown.
import { it, expect } from 'vitest';
import { setShow } from './settings.ts';

it('reads every value shape in words', () => {
  const shapes: [unknown, string | undefined][] = [
    [[{ name: 'alice', issuer: 'https://idp', subject: '^alice@example\\.com$' }, { name: 'bob', issuer: 'https://idp', subject: '^bob@example\\.com$' }], 'declared'],
    [[{ name: 'ops-team' }], 'declared'], [{ a: 1 }, 'declared'], [true, 'declared'], [3, 'declared'], ['x', 'declared'], [[], 'declared'],
    [undefined, 'chart default'], [undefined, 'declared'],
  ];
  const said = shapes.map(([v, src]) => setShow({}, { v: v as never, prov: '', src: src!, tip: '' }));
  expect(said[0]).toBe('alice@example.com, bob@example.com');
  expect(said[1]).toBe('ops-team');
  for (const s of [...said.slice(0, 2), ...said.slice(3)]) expect(s).not.toMatch(/[{}[\]"]/);
  for (const s of [...said, setShow({}, null)]) expect(s).not.toMatch(/^unknown$/);
  expect(setShow({}, null)).toMatch(/^unknown: /);
});

// W39: a group is named by what it holds, never by the tab it sits in (no Advanced group inside the Advanced tab)
it('names no settings group after a tab', async () => {
  const { SETG } = await import('./settings.ts');
  expect(SETG.map((g) => g.t)).not.toContain('Advanced');
});
