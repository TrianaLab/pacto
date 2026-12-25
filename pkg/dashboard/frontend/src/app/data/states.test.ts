// The server's state words (pkg/facts States, lib/generated/states.json): a listed word means what the server says, a
// record with no word reads the '' entry, any other word the '*' entry, and a word the server does not list means nothing.
import { it, expect } from 'vitest';
import { is, toneOf, wordOf } from './states.ts';

it('reads what the server says a state word means, and nothing for a word it does not list', () => {
  expect(is('operation.phase', 'Held', 'held')).toBe(true);
  expect(is('operation.phase', 'Running', 'held')).toBe(false);
  expect(is('operation.phase', undefined, 'held')).toBe(false);
  expect(toneOf('ciPlan.state', 'clear')).toBe('ok');
  expect(toneOf('ciPlan.state', 'none')).toBe('unknown');
  expect(wordOf('operation.outcome', '')).toBe('moving');
  expect(wordOf('operation.outcome', 'Succeeded')).toBe('done');
  expect(wordOf('operation.outcome', 'Failed'), 'any other outcome').toBe('failed');
  expect(wordOf('gate.result', 'pass', 'pass'), 'no word: the fallback').toBe('pass');
});
