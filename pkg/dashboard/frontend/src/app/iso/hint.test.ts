// R10-36: an iso drawing's hint names the gesture the reader has: Tap where nothing hovers (a touch screen), Hover elsewhere
import { it, expect, vi, afterEach } from 'vitest';
import { pointWord } from './scenes.ts';
afterEach(() => vi.unstubAllGlobals());
it('says Tap on a touch screen and Hover with a mouse', () => {
  vi.stubGlobal('matchMedia', (q: string) => ({ matches: q === '(hover: none)' }));
  expect(pointWord()).toBe('Tap');
  vi.stubGlobal('matchMedia', () => ({ matches: false }));
  expect(pointWord()).toBe('Hover');
});
