/**
 * LazyView renders a route view loaded on first use, with its props, and says
 * so when the module cannot be loaded instead of leaving a blank page.
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mount, unmount } from 'svelte';
// @ts-expect-error — Svelte component has no declaration file
import LazyView from './LazyView.svelte';
// @ts-expect-error — Svelte component has no declaration file
import EmptyState from './EmptyState.svelte';

describe('LazyView', () => {
  let target: HTMLElement;
  beforeEach(() => { target = document.createElement('div'); document.body.appendChild(target); });
  afterEach(() => { document.body.removeChild(target); });

  it('mounts the loaded view with the props it was given', async () => {
    const c = mount(LazyView, { target, props: { load: () => Promise.resolve({ default: EmptyState }), loading: true } });
    await vi.waitFor(() => expect(target.querySelector('.skeleton')).toBeTruthy());
    unmount(c);
  });

  it('marks the page as still loading while the view loads', async () => {
    let done: (v: unknown) => void = () => {};
    const c = mount(LazyView, { target, props: { load: () => new Promise((r) => { done = r; }) } });
    await vi.waitFor(() => expect(target.querySelector('[aria-busy="true"]')).toBeTruthy());
    done({ default: EmptyState });
    await vi.waitFor(() => expect(target.querySelector('[aria-busy="true"]')).toBeNull());
    unmount(c);
  });

  it('holds the block size the view will take while it loads, and only then', async () => {
    const c = mount(LazyView, { target, props: { load: () => new Promise(() => {}), reserve: '420px' } });
    await vi.waitFor(() => expect((target.querySelector('[aria-busy="true"]') as HTMLElement | null)?.style.minBlockSize).toBe('420px'));
    unmount(c);
    const plain = mount(LazyView, { target, props: { load: () => new Promise(() => {}) } });
    await vi.waitFor(() => expect(target.querySelector('[aria-busy="true"]')).toBeTruthy());
    expect((target.querySelector('[aria-busy="true"]') as HTMLElement).style.minBlockSize).toBe('');
    unmount(plain);
  });

  it('says the view could not be loaded', async () => {
    const c = mount(LazyView, { target, props: { load: () => Promise.reject(new Error('chunk gone')) } });
    await vi.waitFor(() => expect(target.querySelector('[role="alert"]')?.textContent).toContain('chunk gone'));
    unmount(c);
  });
});
