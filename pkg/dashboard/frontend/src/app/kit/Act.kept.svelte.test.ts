// R4-13 first click acts, and its class: a click kept while an action is busy runs after everything the answer that freed
// it lands in the same flush (the builder's rename is an edit that resets the change flow), so the click is never undone
// by the edit it waited for (journeys: Review and publish pressed while the name check ran opened nothing).
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import Act from './Act.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const label = createRawSnippet(() => ({ render: () => '<span>Review</span>' }));

it('a kept click runs after the flush that freed the action, so an edit landing with the answer never undoes it', async () => {
  const log: string[] = [];
  const p = $state({ busy: true, action: 'local', children: label, onclick: () => log.push('click') });
  // the page's own reaction (made after the control, so it runs after it in a flush) to the same answer: it edits (and resets its flow) in the flush that frees the action
  app = mount(Act, { target: document.body, props: p as never });
  const stop = $effect.root(() => { $effect(() => { if (!p.busy) log.push('edit'); }); });
  flushSync();
  document.querySelector('button')!.click();
  expect(log, 'busy: the click is kept, not run').toEqual([]);
  p.busy = false; flushSync();
  await new Promise((r) => setTimeout(r, 0));
  expect(log).toEqual(['edit', 'click']);
  stop();
});

it('busy again before its turn, the kept click waits for the next time the action is free', async () => {
  const log: string[] = [];
  const p = $state({ busy: true, action: 'local', children: label, onclick: () => log.push('click') });
  app = mount(Act, { target: document.body, props: p as never });
  flushSync();
  document.querySelector('button')!.click();
  p.busy = false; flushSync(); p.busy = true; flushSync();
  await new Promise((r) => setTimeout(r, 0));
  expect(log).toEqual([]);
  p.busy = false; flushSync();
  await new Promise((r) => setTimeout(r, 0));
  expect(log).toEqual(['click']);
});

// a double click on an action whose own click made it busy (Extend, journeys: a double click extended twice) runs it once:
// the second click is a repeat, never kept for when the action is free
it('a click while the run its own click started is busy is a repeat: dropped, so a double click acts once', async () => {
  const log: string[] = [];
  const p = $state({ busy: false, action: 'local', children: label, onclick: () => { log.push('click'); p.busy = true; } });
  app = mount(Act, { target: document.body, props: p as never });
  flushSync();
  const b = () => document.querySelector('button')!;
  b().dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1 })); flushSync();
  b().dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 2 })); flushSync();
  p.busy = false; flushSync();
  await new Promise((r) => setTimeout(r, 0));
  expect(log).toEqual(['click']);
  b().click(); flushSync();
  expect(log, 'a later click acts again').toEqual(['click', 'click']);
});

// UC-GP-ACCEPT (regression): a stepper's Continue is one control across steps; its click opens the next step, whose own
// check makes it busy at once, and the next single click 130 ms later is the person's next step, never a repeat
it('a single click that lands while busy is kept, however soon after the click before', async () => {
  const log: string[] = [];
  const p = $state({ busy: false, action: 'local', children: label, onclick: () => { log.push('click'); p.busy = true; } });
  app = mount(Act, { target: document.body, props: p as never });
  flushSync();
  const b = () => document.querySelector('button')!;
  b().dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1 })); flushSync();
  b().dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1 })); flushSync();
  p.busy = false; flushSync();
  await new Promise((r) => setTimeout(r, 0));
  expect(log).toEqual(['click', 'click']);
});

// r17 M4 (CI): the builder's plan of a new service ran past 4 s on a hosted runner, and a kept click that expired then
// opened nothing. A kept click waits as long as the action is busy; only a reason appearing drops it
it('a kept click runs however long the action stays busy, and a reason appearing drops it', async () => {
  const { vi } = await import('vitest');
  vi.useFakeTimers();
  try {
    const log: string[] = [];
    const p = $state({ busy: true, why: '', action: 'local', children: label, onclick: () => log.push('click') });
    app = mount(Act, { target: document.body, props: p as never });
    flushSync();
    document.querySelector('button')!.click();
    vi.advanceTimersByTime(60_000);
    p.busy = false; flushSync(); vi.runAllTimers();
    expect(log).toEqual(['click']);
    p.busy = true; flushSync();
    document.querySelector('button')!.click();
    p.why = 'Add or change something first.'; p.busy = false; flushSync(); vi.runAllTimers();
    expect(log, 'a reason drops the kept click').toEqual(['click']);
  } finally { vi.useRealTimers(); }
});

// Connect's Review and publish (src-test): a link pressed while the check its field's blur started runs is kept as a button's
// click is, never dropped, and opens its href once the action is free
it('a link pressed while busy is kept and opens its href once free', async () => {
  location.hash = '#/start';
  const log: string[] = [];
  const p = $state({ busy: true, action: 'local', href: '#/next', children: label, onclick: () => log.push('click') });
  app = mount(Act, { target: document.body, props: p as never });
  flushSync();
  document.querySelector('a')!.click();
  await new Promise((r) => setTimeout(r, 0));
  expect(location.hash, 'busy: the link does not open yet').toBe('#/start');
  p.busy = false; flushSync();
  await new Promise((r) => setTimeout(r, 10));
  expect(log).toEqual(['click']);
  expect(location.hash).toBe('#/next');
});
