// R6-09 (RC52): URL state never leaks between routes. The Timeline's search applies once typing pauses; a pause that
// ends after the person left the page (Audit, then Metrics) must not write q onto the page they went to.
import { describe, it, expect, vi, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import TimelineFilters from './TimelineFilters.svelte';

describe('the Timeline search writes only its own page (R6-09, RC52)', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; vi.useRealTimers(); document.body.innerHTML = ''; });
  it('a search still pausing when the person leaves never reaches the next page', () => {
    vi.useFakeTimers();
    location.hash = '#/audit';
    app = mount(TimelineFilters, { target: document.body, props: { page: { events: [], facets: {} } as never, q: new URLSearchParams(), events: [] } });
    flushSync();
    const box = document.querySelector<HTMLInputElement>('input[data-f="q"]')!;
    box.value = 'payments';
    box.dispatchEvent(new Event('input', { bubbles: true }));
    location.hash = '#/metrics/runs?metric=changes';
    vi.advanceTimersByTime(1000);
    expect(location.hash).toBe('#/metrics/runs?metric=changes');
  });
  it('a pause on its own page applies the search', () => {
    vi.useFakeTimers();
    location.hash = '#/audit';
    app = mount(TimelineFilters, { target: document.body, props: { page: { events: [], facets: {} } as never, q: new URLSearchParams(), events: [] } });
    flushSync();
    const box = document.querySelector<HTMLInputElement>('input[data-f="q"]')!;
    box.value = 'payments';
    box.dispatchEvent(new Event('input', { bubbles: true }));
    vi.advanceTimersByTime(1000);
    expect(location.hash).toBe('#/audit?q=payments');
  });
});
