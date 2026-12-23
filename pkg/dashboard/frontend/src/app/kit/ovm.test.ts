// An open menu floats under its button, and above it when the window's foot leaves too little room under it.
// Opened from a button partly off screen, the button comes into view first; the list never runs past the window.
import { describe, it, expect } from 'vitest';
import { installOvm } from './ovm.ts';

installOvm();

const menu = async (summaryTop: number) => {
  document.body.innerHTML = '<div class="ovm"><button type="button">More</button><div class="ovm-l" style="position:absolute"><button class="ovm-i">One</button><button class="ovm-i">Two</button></div></div>';
  const d = document.querySelector<HTMLElement>('.ovm')!, l = d.querySelector<HTMLElement>('.ovm-l')!;
  d.querySelector<HTMLElement>(':scope > button')!.getBoundingClientRect = () => ({ top: summaryTop, bottom: summaryTop + 30, left: 100, right: 140, width: 40, height: 30, x: 100, y: summaryTop, toJSON: () => ({}) });
  Object.defineProperty(l, 'offsetHeight', { value: 80 });
  Object.defineProperty(document.documentElement, 'clientHeight', { value: 900, configurable: true });
  Object.defineProperty(window, 'innerHeight', { value: 900, configurable: true }); // kit/ovm.ts reads the window's room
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

it('opens a menu above its button when the room under it is too short for the list', async () => {
  document.body.innerHTML = '<div class="ovm"><button type="button">More</button><div class="ovm-l" style="position:absolute"><button class="ovm-i">Delete</button></div></div>';
  const d = document.querySelector<HTMLElement>('.ovm')!, b = d.querySelector('button')!, l = d.querySelector<HTMLElement>('.ovm-l')!;
  Object.defineProperty(window, 'innerHeight', { value: 800, configurable: true });
  b.getBoundingClientRect = () => ({ top: 740, bottom: 770, left: 200, right: 300, width: 100, height: 30, x: 200, y: 740, toJSON: () => ({}) });
  Object.defineProperty(l, 'offsetHeight', { value: 200, configurable: true });
  Object.defineProperty(l, 'offsetWidth', { value: 180, configurable: true });
  d.setAttribute('open', '');
  await new Promise((r) => setTimeout(r, 0));
  expect(l.parentElement).toBe(document.body);
  expect(l.style.top).toBe(`${740 - 4 - 200}px`);
  b.getBoundingClientRect = () => ({ top: 100, bottom: 130, left: 200, right: 300, width: 100, height: 30, x: 200, y: 100, toJSON: () => ({}) });
  d.removeAttribute('open'); await new Promise((r) => setTimeout(r, 0));
  l.style.position = 'absolute'; // what .ovm-l's own rule gives it (jsdom reads no stylesheet)
  d.setAttribute('open', ''); await new Promise((r) => setTimeout(r, 0));
  expect(l.style.top).toBe('134px');
  // a list taller than the room above and below stays inside the window, and scrolls
  Object.defineProperty(l, 'offsetHeight', { value: 900, configurable: true });
  d.removeAttribute('open'); await new Promise((r) => setTimeout(r, 0)); l.style.position = 'absolute';
  d.setAttribute('open', ''); await new Promise((r) => setTimeout(r, 0));
  expect([l.style.top, l.style.maxBlockSize, l.style.overflowY]).toEqual(['8px', '784px', 'auto']);
  // a menu opened on a button below the window (its open attribute set, as the crawler does) still opens in the window
  Object.defineProperty(l, 'offsetHeight', { value: 200, configurable: true });
  b.getBoundingClientRect = () => ({ top: 1500, bottom: 1530, left: 200, right: 300, width: 100, height: 30, x: 200, y: 1500, toJSON: () => ({}) });
  d.removeAttribute('open'); await new Promise((r) => setTimeout(r, 0)); l.style.position = 'absolute';
  d.setAttribute('open', ''); await new Promise((r) => setTimeout(r, 0));
  expect(l.style.top).toBe(`${800 - 8 - 200}px`);
  // and one opened on a button scrolled up out of the window stays under the top bar
  document.documentElement.style.scrollPaddingTop = '56px';
  b.getBoundingClientRect = () => ({ top: -300, bottom: -270, left: 200, right: 300, width: 100, height: 30, x: 200, y: -300, toJSON: () => ({}) });
  d.removeAttribute('open'); await new Promise((r) => setTimeout(r, 0)); l.style.position = 'absolute';
  d.setAttribute('open', ''); await new Promise((r) => setTimeout(r, 0));
  expect(l.style.top).toBe('64px');
  document.documentElement.style.scrollPaddingTop = '';
});
