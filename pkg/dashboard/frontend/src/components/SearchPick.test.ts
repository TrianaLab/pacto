import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { listbox } from '../testkit.svelte.ts';
// @ts-expect-error — Svelte component has no declaration file
import SearchPick from './SearchPick.svelte';

let c: ReturnType<typeof mount> | null = null;
afterEach(() => { if (c) unmount(c); c = null; document.body.innerHTML = ''; });
const opts = (n: number) => Array.from({ length: n }, (_, i) => ({ value: `k${i}`, label: `svc-${i}` }));

describe('SearchPick', () => {
  it('is a themed listbox for a short list, with the placeholder as the empty choice', () => {
    const onpick = vi.fn();
    c = mount(SearchPick, { target: document.body, props: { id: 'p', label: 'Pick', options: opts(3), value: 'k1', placeholder: 'Any', onpick } });
    flushSync();
    expect(document.querySelector('select, datalist')).toBeNull();
    const lb = listbox(document.body, 'Pick');
    expect(lb.value).toBe('k1');
    expect(lb.labels()).toEqual(['Any', 'svc-0', 'svc-1', 'svc-2']);
    expect(lb.searchable).toBe(false);
    lb.pick('k2');
    expect(onpick).toHaveBeenCalledWith('k2');
  });

  it('searches a long list anywhere in a label', () => {
    const onpick = vi.fn();
    c = mount(SearchPick, { target: document.body, props: { id: 'p', label: 'Pick', options: opts(400), value: 'k5', onpick } });
    flushSync();
    const lb = listbox(document.body, 'Pick');
    expect(lb.text).toBe('svc-5');
    expect(lb.search('svc-39')).toEqual(['svc-39', ...Array.from({ length: 10 }, (_, i) => `svc-39${i}`)]);
    lb.pick('k39');
    expect(onpick).toHaveBeenLastCalledWith('k39');
    lb.pick('');
    expect(onpick).toHaveBeenLastCalledWith('');
  });
});
