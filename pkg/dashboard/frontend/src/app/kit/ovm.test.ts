// An open overflow menu floats fixed under its button; one that would run past the viewport's bottom edge opens above
// the button instead, so its last items stay on screen (a fixed menu never scrolls).
import { describe, it, expect } from 'vitest';
import { installOvm } from './ovm.ts';

installOvm();

const menu = async (summaryTop: number) => {
  document.body.innerHTML = '<div class="ovm"><button type="button">More</button><div class="ovm-l" style="position:absolute"><button class="ovm-i">One</button><button class="ovm-i">Two</button></div></div>';
  const d = document.querySelector<HTMLElement>('.ovm')!, l = d.querySelector<HTMLElement>('.ovm-l')!;
  d.querySelector<HTMLElement>(':scope > button')!.getBoundingClientRect = () => ({ top: summaryTop, bottom: summaryTop + 30, left: 100, right: 140, width: 40, height: 30, x: 100, y: summaryTop, toJSON: () => ({}) });
  Object.defineProperty(l, 'offsetHeight', { value: 80 });
  Object.defineProperty(document.documentElement, 'clientHeight', { value: 900, configurable: true });
  d.setAttribute('open', '');
  await Promise.resolve(); // the open attribute's observer places it
  return l;
};

describe('kit ovm', () => {
  it('opens under its button when the menu fits', async () => {
    expect((await menu(100)).style.top).toBe('134px');
  });
  it('opens above its button at the bottom edge', async () => {
    expect((await menu(860)).style.top).toBe(`${860 - 4 - 80}px`);
  });
});
