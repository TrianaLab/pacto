// R10-36: a touch screen (or one whose hover Pacto cannot read) is never told to hover; the line is read when drawn
import { it, expect, vi, afterEach } from 'vitest';
import { pv0 } from './delivery.ts';

afterEach(() => vi.unstubAllGlobals());
it('says hover only where the screen can hover', () => {
  // a device answers each media feature of a query: hover and pointer are separate facts
  const device = (hover: boolean, fine: boolean) => (q: string) => ({
    matches: q.split(' and ').every((f) => (f === '(hover: hover)' ? hover : f === '(pointer: fine)' ? fine : false)),
  });
  vi.stubGlobal('matchMedia', device(true, true));
  expect(pv0()).toMatch(/^Hover /);
  // R11-36: a screen that hovers with a coarse pointer is told to select
  vi.stubGlobal('matchMedia', device(true, false));
  expect(pv0()).not.toMatch(/hover/i);
  vi.stubGlobal('matchMedia', () => ({ matches: false }));
  expect(pv0()).not.toMatch(/hover/i);
  vi.stubGlobal('matchMedia', undefined);
  expect(pv0()).not.toMatch(/hover/i);
});
