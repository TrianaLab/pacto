// A toast with an action lasts its window (15 s, long enough to beat: cold test 6, C13) or until what it is about changes or
// the person's next action starts (R18-29); a plain one times out after about 5 s.
import { describe, it, expect, vi } from 'vitest';
import { ui, toast, toastLive, nav, nextAction } from './ui.svelte.ts';

describe('toast', () => {
  it('keeps an action toast for its window, while what it is about holds, then closes it (R18-29)', () => {
    vi.useFakeTimers();
    let holds = true;
    toast('Connected', { act: ['Undo connect', () => {}], about: () => holds });
    vi.advanceTimersByTime(10_000);
    expect(ui.toast).toBe('Connected');
    expect(toastLive()).toBe(true);
    vi.advanceTimersByTime(6_000);
    expect(ui.toast, 'no toast stays for a minute').toBe('');
    toast('Connected', { act: ['Undo connect', () => {}], about: () => holds });
    holds = false;
    expect(toastLive()).toBe(false);
    toast('Saved', 100);
    vi.advanceTimersByTime(200);
    expect(ui.toast).toBe('');
    vi.useRealTimers();
  });
  it('closes an action toast once the next action starts, never on a click inside it (R18-29)', () => {
    document.body.innerHTML = '<div id="toast"><button id="u">Undo</button></div><button id="next">Start</button><p id="txt">x</p>';
    toast('Connected', { act: ['Undo connect', () => {}] });
    nextAction(document.getElementById('u')); expect(ui.toast).toBe('Connected');
    nextAction(document.getElementById('txt')); expect(ui.toast, 'reading text is no action').toBe('Connected');
    vi.useFakeTimers(); vi.advanceTimersByTime(300);
    nextAction(document.getElementById('next')); expect(ui.toast).toBe('');
    vi.useRealTimers();
  });
  it('closes a plain toast once the next action starts, never in the click that said it (R4-40, RC63)', () => {
    vi.useFakeTimers();
    document.body.innerHTML = '<div id="toast"></div><button id="next">Start</button>';
    toast('Saved the view "prod"');
    nextAction(document.getElementById('next')); expect(ui.toast, 'the click that said it').toBe('Saved the view "prod"');
    vi.advanceTimersByTime(300);
    nextAction(document.getElementById('next')); expect(ui.toast).toBe('');
    vi.useRealTimers();
  });
  it('scopes an action toast to the page it was said on (cold test 11 m3)', () => {
    location.hash = '#/build/service/x?env=test'; nav.hash = location.hash;
    toast('Connected', { act: ['Undo connect', () => {}] });
    expect(toastLive()).toBe(true);
    location.hash = '#/delivery'; nav.hash = location.hash;
    expect(toastLive(), 'it never follows the person to another page').toBe(false);
    toast('Proposed', 5000);
    expect(toastLive(), 'a plain toast shows on the page its action moved to').toBe(true);
    location.hash = '';
  });
  // R10-36 (RC-minor): a plain toast takes its page once its own action's move is done, then never follows the person on
  it('a plain toast clears when the person leaves its page (R10-36)', () => {
    vi.useFakeTimers();
    location.hash = '#/services/orders'; nav.hash = location.hash;
    toast('Restore requested', 5000);
    location.hash = '#/services/orders?tab=history'; nav.hash = location.hash;
    vi.advanceTimersByTime(450);
    expect(toastLive(), 'the same page, another tab').toBe(true);
    location.hash = '#/delivery'; nav.hash = location.hash;
    expect(toastLive(), 'another route').toBe(false);
    vi.useRealTimers();
    location.hash = '';
  });
});

// R18-48 R18-66 detector: no toast rule spans the page under the top bar, where the page header's title and buttons are
import { readFileSync } from 'node:fs';
it('the toast never spans the full width over the page header', () => {
  const css = ['styles/kit.css', 'styles/views.css'].map((f) => readFileSync('src/app/' + f, 'utf8')).join('\n');
  const rules = [...css.matchAll(/(#toast[^{,]*)\{([^}]*)\}/g)];
  expect(rules.length).toBeGreaterThan(2);
  for (const [, sel, body] of rules) {
    if (/max-inline-size:\s*none/.test(body)) expect(/inset-block:\s*auto/.test(body), `${sel.trim()} spans the width at the top of the page`).toBe(true);
  }
});

// R9-39: an action already done in this browser never reads as held on a server ("Removed... in 4 s")
import { mount as mountT, unmount as unmountT, flushSync as flushT } from 'svelte';
import ToastActT from './kit/ToastAct.svelte';
it('says a local action is done and how long Undo stays, and a held one when it is sent', () => {
  const el = document.createElement('div'); document.body.append(el);
  let a = mountT(ToastActT, { target: el, props: { msg: 'Removed the draft of pay.', id: 'x' } }); flushT();
  expect(el.querySelector('.toast-t')!.textContent).toBe('Removed the draft of pay. Undo stays for 10 s.');
  unmountT(a);
  a = mountT(ToastActT, { target: el, props: { msg: 'Discard the preview', id: 'y' } }); flushT();
  expect(el.querySelector('.toast-t')!.textContent).toBe('Discard the preview: in 10 s, even if you leave. Nothing is signed until then.');
  unmountT(a); el.remove();
});

// R12-38 (RC-minor): the copy confirmation's live region is said once and clears on the next page, never read across routes
describe('the copy confirmation', () => {
  it('clears on a new page', () => {
    const c = Object.assign(document.createElement('span'), { id: 'copy-live', textContent: 'Copied the command' });
    document.body.append(c);
    location.hash = '#/delivery';
    window.dispatchEvent(new HashChangeEvent('hashchange'));
    location.hash = '#/audit';
    window.dispatchEvent(new HashChangeEvent('hashchange'));
    expect(c.textContent).toBe('');
    c.remove();
  });
});
