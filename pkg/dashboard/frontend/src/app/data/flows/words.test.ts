// survivor 5: callers Pacto cannot tell (or still reads) are said as such, never "No other service is affected"
import { it, expect } from 'vitest';
import { impactSaid } from './words.ts';

it('impactSaid words unknown and read callers, and none only when the callers are known to be none', () => {
  const o = { planning: false, reached: [], name: 'stripe', holds: '', grade: '' };
  expect(impactSaid({ ...o, callers: 'unknown' })).toBe('Pacto cannot tell which services call stripe, so it cannot say whether another one is affected.');
  expect(impactSaid({ ...o, callers: 'loading' })).toBe('Pacto is reading which services call stripe…');
  expect(impactSaid({ ...o, callers: [] })).toBe('No other service is affected.');
  expect(impactSaid({ ...o, callers: ['pay'] })).toBe('pay calls stripe; it needs no change.');
});
