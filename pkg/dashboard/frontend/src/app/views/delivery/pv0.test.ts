// R10-36: a touch screen (or one whose hover Pacto cannot read) is never told to hover; the line is read when drawn
import { it, expect, vi, afterEach } from 'vitest';
import { pv0 } from './delivery.ts';

afterEach(() => vi.unstubAllGlobals());
it('says hover only where the screen can hover', () => {
  vi.stubGlobal('matchMedia', (q: string) => ({ matches: q === '(hover: hover) and (pointer: fine)' }));
  expect(pv0()).toMatch(/^Hover /);
  vi.stubGlobal('matchMedia', () => ({ matches: false }));
  expect(pv0()).not.toMatch(/hover/i);
  vi.stubGlobal('matchMedia', undefined);
  expect(pv0()).not.toMatch(/hover/i);
});
