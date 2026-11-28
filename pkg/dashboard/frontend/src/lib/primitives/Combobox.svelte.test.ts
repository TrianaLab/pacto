/** The themed free-text combobox: suggestions that narrow as one types, any text kept. */
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Combobox from './Combobox.svelte';

let target: HTMLElement;
let c: ReturnType<typeof mount> | null = null;
afterEach(() => { if (c) unmount(c); c = null; target?.remove(); });
const key = (el: Element, k: string) => { el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true })); flushSync(); };
const type = (el: HTMLInputElement, v: string) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); };

describe('Combobox', () => {
  it('suggests, narrows, picks with the keys and keeps free text', () => {
    target = document.createElement('div');
    document.body.appendChild(target);
    c = mount(Combobox, { target, props: { options: [{ value: 'postgresql', label: 'PostgreSQL' }, { value: 'kafka' }], testid: 'cb' } });
    flushSync();
    expect(target.querySelector('datalist, select')).toBeNull();
    const field = target.querySelector('[data-testid="cb"]') as HTMLInputElement;
    expect(field.getAttribute('role')).toBe('combobox');
    expect(field.getAttribute('aria-expanded')).toBe('false');
    const values = () => [...target.querySelectorAll('[role="option"]')].map((o) => (o as HTMLElement).dataset.value);
    key(field, 'ArrowDown');
    expect(values()).toEqual(['postgresql', 'kafka']);
    expect(field.getAttribute('aria-activedescendant')).toMatch(/-o0$/);
    type(field, 'gres');
    expect(values()).toEqual(['postgresql']);
    key(field, 'ArrowDown');
    key(field, 'Enter');
    expect(field.value).toBe('postgresql');
    expect(values()).toEqual([]);
    type(field, 'a-new-name');
    expect(values()).toEqual([]);
    key(field, 'Enter');
    expect(field.value).toBe('a-new-name');
    type(field, 'k');
    expect(values()).toEqual(['kafka']);
    key(field, 'Escape');
    expect(values()).toEqual([]);
  });
});
