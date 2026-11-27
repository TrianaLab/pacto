/**
 * The themed Listbox (#600 P22b): the one dropdown. A button names the choice, the list
 * opens on click or a key, the arrows move, Enter picks, Escape closes and returns focus,
 * a click outside closes, a long list searches anywhere in a label.
 */
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { listbox } from '../../testkit.svelte.ts';
import Listbox from './Listbox.svelte';

let target: HTMLElement;
let c: ReturnType<typeof mount> | null = null;
function render(props: Record<string, unknown>) {
  target = document.createElement('div');
  document.body.appendChild(target);
  c = mount(Listbox, { target, props: { label: 'Window', ...props } as never });
  flushSync();
}
afterEach(() => { if (c) unmount(c); c = null; target?.remove(); });
const key = (el: Element, k: string) => { el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true })); flushSync(); };

describe('Listbox', () => {
  it('names the choice on a button and never draws a native select', () => {
    render({ value: '7d', options: [{ value: '7d', label: 'Last 7 days' }, { value: '30d', label: 'Last 30 days' }] });
    const lb = listbox(target, 'Window');
    expect(target.querySelector('select, datalist')).toBeNull();
    expect(lb.text).toBe('Last 7 days');
    expect(lb.trigger.getAttribute('aria-expanded')).toBe('false');
    expect(lb.labels()).toEqual(['Last 7 days', 'Last 30 days']);
    expect(lb.searchable).toBe(false);
  });

  it('shows the placeholder for a value it does not list', () => {
    render({ value: '', options: ['a'], placeholder: 'Any' });
    expect(listbox(target).text).toBe('Any');
  });

  it('fires onchange with a different value only, and closes', () => {
    const onchange = vi.fn();
    render({ value: 'a', options: ['a', 'b'], onchange });
    const lb = listbox(target);
    lb.pick('a');
    expect(onchange).not.toHaveBeenCalled();
    lb.pick('b');
    expect(onchange).toHaveBeenCalledWith('b');
    expect(target.querySelector('[role="listbox"]')).toBeNull();
  });

  it('opens with ArrowDown, moves, picks with Enter and gives focus back', async () => {
    const onchange = vi.fn();
    render({ value: 'a', options: ['a', 'b', 'c'], onchange });
    const t = listbox(target).trigger;
    t.focus();
    key(t, 'ArrowDown');
    await tick();
    expect(target.querySelector('[role="listbox"]')).toBeTruthy();
    expect(document.activeElement).toBe(t);
    expect(t.getAttribute('role')).toBe('combobox');
    expect(t.getAttribute('aria-activedescendant')).toMatch(/-o0$/);
    key(t, 'ArrowDown');
    key(t, 'End');
    expect(target.querySelector('.lb-active')?.textContent).toBe('c');
    key(t, 'Enter');
    expect(onchange).toHaveBeenCalledWith('c');
    expect(document.activeElement).toBe(t);
  });

  it('closes on Escape and on a click outside, without a pick', () => {
    const onchange = vi.fn();
    render({ value: 'a', options: ['a', 'b'], onchange });
    const t = listbox(target).trigger;
    t.click(); flushSync();
    key(t, 'Escape');
    expect(t.getAttribute('aria-expanded')).toBe('false');
    t.click(); flushSync();
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true })); flushSync();
    expect(t.getAttribute('aria-expanded')).toBe('false');
    expect(onchange).not.toHaveBeenCalled();
  });

  it('searches a long list anywhere in a label and skips a disabled option', () => {
    const onchange = vi.fn();
    const options = Array.from({ length: 30 }, (_, i) => ({ value: `v${i}`, label: `service-${i}-payments` }));
    render({ value: '', options: [...options, { value: 'off', label: 'Custom', disabled: true }], onchange });
    const lb = listbox(target);
    expect(lb.search('-2')).toEqual(['service-2-payments', ...Array.from({ length: 10 }, (_, i) => `service-2${i}-payments`)]);
    const field = target.querySelector('input[type="search"]')!;
    key(field, 'Enter');
    expect(onchange).toHaveBeenCalledWith('v2');
    lb.pick('off');
    expect(onchange).toHaveBeenCalledTimes(1);
  });

  it('asks the reader to narrow a list past 100 matches', () => {
    render({ value: '', options: Array.from({ length: 150 }, (_, i) => `s${i}`) });
    listbox(target).trigger.click(); flushSync();
    expect(target.querySelectorAll('[role="option"]')).toHaveLength(100);
    expect(target.querySelector('.lb-more')?.textContent).toBe('50 more: type to narrow the list');
  });

  it('does not open when disabled', () => {
    render({ value: '', options: ['a'], disabled: true });
    const t = listbox(target).trigger;
    t.click(); flushSync();
    expect(target.querySelector('[role="listbox"]')).toBeNull();
  });
});
