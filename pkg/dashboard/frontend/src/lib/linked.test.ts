// linkedHover (#600 D3): one entity lit in every figure, pinned with Shift-click, cleared with Escape.
import { describe, it, expect, afterEach } from 'vitest';
import { linkedHover } from './linked';

afterEach(() => { document.body.innerHTML = ''; });

function page() {
  document.body.innerHTML = `
    <main>
      <figure><div data-ent="service:a" data-rel="owner:t"><a href="#/a">a</a></div><div data-ent="service:b">b</div></figure>
      <figure><div data-ent="service:a">a again</div><div data-ent="owner:t">t</div><div data-ent="service:c">c</div></figure>
    </main>`;
  const root = document.querySelector('main') as HTMLElement;
  return { root, h: linkedHover(root), lit: () => [...root.querySelectorAll('[data-lit]')].map((e) => e.textContent) };
}

describe('linkedHover', () => {
  it('lights the same entity and the ones it names in every figure, and clears on leave', () => {
    const { root, lit } = page();
    const a = root.querySelector('[data-ent="service:a"] a')!;
    a.dispatchEvent(new Event('pointerover', { bubbles: true }));
    expect(lit()).toEqual(['a', 'a again', 't']);
    a.dispatchEvent(new Event('pointerout', { bubbles: true }));
    expect(lit()).toEqual([]);
  });

  it('works from the keyboard: focus lights it', () => {
    const { root, lit } = page();
    root.querySelector('[data-ent="service:b"]')!.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
    expect(lit()).toEqual(['b']);
  });

  it('pins on Shift-click, keeps the light after leave, and Escape clears it', () => {
    const { root, lit } = page();
    const c = root.querySelector('[data-ent="service:c"]')!;
    const ev = new MouseEvent('click', { bubbles: true, cancelable: true, shiftKey: true });
    c.dispatchEvent(ev);
    expect(ev.defaultPrevented).toBe(true);
    c.dispatchEvent(new Event('pointerout', { bubbles: true }));
    expect(lit()).toEqual(['c']);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    expect(lit()).toEqual([]);
  });

  it('leaves a primary click to open the page', () => {
    const { root } = page();
    const ev = new MouseEvent('click', { bubbles: true, cancelable: true });
    root.querySelector('[data-ent="service:a"] a')!.dispatchEvent(ev);
    expect(ev.defaultPrevented).toBe(false);
  });

  it('stops listening once destroyed', () => {
    const { root, h, lit } = page();
    h.destroy();
    root.querySelector('[data-ent="service:b"]')!.dispatchEvent(new Event('pointerover', { bubbles: true }));
    expect(lit()).toEqual([]);
  });
});
