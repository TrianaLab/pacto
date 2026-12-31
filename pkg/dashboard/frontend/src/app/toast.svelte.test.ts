// cold test 5, C8: one toast for the whole dashboard, saying what it is about; it closes as soon as that state changes
import { describe, it, expect, vi, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Frame from './Frame.svelte';
import { ui, toast, toastLive, clearToast } from './ui.svelte.ts';

describe('the toast', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; clearToast(); vi.useRealTimers(); });

  it('closes as soon as what it is about changes, links where it says and runs its one button once', () => {
    document.body.innerHTML = '';
    app = mount(Frame, { target: document.body, props: {} });
    const st = $state({ connected: true });
    let undone = 0;
    toast('Connected: a uses cache', { ms: 6000, about: () => st.connected, act: ['Undo connect', () => undone++] });
    flushSync();
    const t = document.querySelector<HTMLElement>('#toast')!;
    expect(t.hidden).toBe(false);
    expect(t.querySelector('[data-toast-act]')!.textContent).toBe('Undo connect');
    st.connected = false;
    flushSync();
    expect(toastLive(), 'the connection is gone: so is the toast').toBe(false);
    expect(t.hidden).toBe(true);
    expect(ui.toast, 'closed for good, never back when the state returns').toBe('');
    st.connected = true;
    flushSync();
    expect(t.hidden).toBe(true);
    // a toast that names a page links to it; its button runs once and closes it
    toast('New to-do on Home: x', { href: '#/' });
    flushSync();
    expect(t.querySelector('[data-toast-link]')!.getAttribute('href')).toBe('#/');
    toast('Connected: a uses cache', { act: ['Undo connect', () => undone++] });
    flushSync();
    t.querySelector<HTMLButtonElement>('[data-toast-act]')!.click();
    flushSync();
    expect(undone).toBe(1);
    expect(t.hidden).toBe(true);
  });

  it('times out a plain toast', () => {
    vi.useFakeTimers();
    toast('Saved', 1000);
    expect(toastLive()).toBe(true);
    vi.advanceTimersByTime(1000);
    expect(toastLive()).toBe(false);
  });
});
