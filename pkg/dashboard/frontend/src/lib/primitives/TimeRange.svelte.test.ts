/**
 * The shared time filter (#600 P22b, amendment 26i): TimeRange presets and custom from/to,
 * and the RangeSelector handles over a volume strip, which write the same custom value.
 */
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { listbox } from '../../testkit.svelte.ts';
import { customRange, timeBounds } from '../timeRange.ts';
import TimeRange from './TimeRange.svelte';
import RangeSelector from './RangeSelector.svelte';

let target: HTMLElement;
let c: ReturnType<typeof mount> | null = null;
function render(comp: never, props: Record<string, unknown>) {
  target = document.createElement('div');
  document.body.appendChild(target);
  c = mount(comp, { target, props: props as never });
  flushSync();
}
afterEach(() => { if (c) unmount(c); c = null; target?.remove(); });
const key = (el: Element, k: string) => { el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true })); flushSync(); };

describe('TimeRange', () => {
  it('offers the presets and a custom range, and writes what the reader picks', () => {
    const onchange = vi.fn();
    render(TimeRange as never, { value: '7d', onchange });
    const lb = listbox(target, 'Time range');
    expect(lb.labels()).toEqual(['Last hour', 'Last 24 hours', 'Last 7 days', 'Last 30 days', 'Last 90 days', 'All time', 'Custom range']);
    expect(lb.text).toBe('Last 7 days');
    expect(target.querySelector('input')).toBeNull();
    lb.pick('90d');
    expect(onchange).toHaveBeenLastCalledWith('90d');
    lb.pick('custom');
    expect(timeBounds(onchange.mock.lastCall![0]).custom).toBe(true);
  });

  it('offers only the presets a read can answer, with no custom range', () => {
    render(TimeRange as never, { value: '30d', presets: ['7d', '30d', '90d'], fallback: '30d' });
    expect(listbox(target, 'Time range').labels()).toEqual(['Last 7 days', 'Last 30 days', 'Last 90 days']);
  });

  it('shows from and to for a custom range, and refuses a reversed edit', () => {
    const onchange = vi.fn();
    const from = Date.parse('2026-11-20T08:00:00Z');
    const to = Date.parse('2026-11-21T08:00:00Z');
    render(TimeRange as never, { value: customRange(from, to), onchange });
    expect(listbox(target, 'Time range').text).toBe('Custom range');
    const [f, t] = [...target.querySelectorAll('input')] as HTMLInputElement[];
    expect(new Date(f.value).getTime()).toBe(from);
    t.value = f.value.replace('-20T', '-19T');
    t.dispatchEvent(new Event('change', { bubbles: true }));
    expect(onchange).not.toHaveBeenCalled();
    f.value = '';
    f.dispatchEvent(new Event('change', { bubbles: true }));
    expect(onchange).toHaveBeenLastCalledWith(customRange(undefined, to));
  });
});

describe('RangeSelector', () => {
  const edges = Array.from({ length: 11 }, (_, i) => 1_000_000 + i * 60_000);
  it('handles are keyboard sliders snapped to bucket edges, and double-click resets', () => {
    const onchange = vi.fn();
    render(RangeSelector as never, { edges, from: edges[2], to: edges[8], onchange, label: 'Window' });
    const [a, b] = [...target.querySelectorAll('[role="slider"]')] as HTMLElement[];
    expect([a.getAttribute('aria-valuenow'), b.getAttribute('aria-valuenow')]).toEqual(['2', '8']);
    expect(a.getAttribute('aria-label')).toBe('Window start');
    key(a, 'ArrowRight');
    expect(onchange).toHaveBeenLastCalledWith({ from: edges[3], to: edges[8] });
    key(b, 'End');
    expect(onchange).toHaveBeenLastCalledWith({ from: edges[2], to: edges[10] });
    // A handle never passes the other one.
    key(a, 'End');
    expect(onchange).toHaveBeenLastCalledWith({ from: edges[7], to: edges[8] });
    target.querySelector('[data-range-selector]')!.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    expect(onchange).toHaveBeenLastCalledWith(null);
  });
});
