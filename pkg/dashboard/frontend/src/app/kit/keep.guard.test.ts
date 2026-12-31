// R13-13 (RC83): the one dirty-form guard (kit/keep.ts). For every form the guard holds (every use:form form, through
// kit/validation.ts form, and every use:guarded panel such as a gate's rule), with input typed, each close path asks first:
// a change of address (a link, Back, a drawer or dialog the address closes) is held before any page reads it and undone
// when the person stays, and the map's Esc, its click outside and its zoom out ask before they leave (every mZoomOut call
// site calls mayClose first). Nothing typed is ever dropped silently; with nothing typed nothing asks.
import { describe, it, expect, vi, afterEach } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { guarded, mayClose, unsavedWhy } from './keep.ts';
import { form, validation } from './validation.ts';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : /\.(svelte|ts)$/.test(e.name) && !e.name.includes('.test.') ? [join(dir, e.name)] : []));
const files = walk(APP).map((f) => ({ rel: relative(APP, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }));

// the two ways a form is guarded, each mounted on a form with one field
const KINDS: [string, (n: HTMLElement) => { destroy: () => void }][] = [
  ['use:form', (n) => form(n, validation([]))],
  ['use:guarded', (n) => guarded(n, 'The gate check you are setting up')],
];
const mountForm = (mk: (n: HTMLElement) => { destroy: () => void }) => { const el = document.createElement('form'); el.innerHTML = '<input name="prov"><select name="who"><option value="">-</option><option value="a">a</option></select>'; document.body.append(el); return { el, a: mk(el) }; };
const type = (el: HTMLElement) => { const i = el.querySelector('input')!; i.value = 'security-scan'; i.dispatchEvent(new Event('input', { bubbles: true })); };
// a change of address as the browser fires it, with a page listener after the guard's
function navigate(from: string, to: string) {
  history.replaceState(null, '', to);
  const page = vi.fn();
  window.addEventListener('hashchange', page);
  window.dispatchEvent(new HashChangeEvent('hashchange', { oldURL: new URL(from, location.href).href, newURL: new URL(to, location.href).href }));
  window.removeEventListener('hashchange', page);
  return page;
}

afterEach(() => { vi.restoreAllMocks(); document.body.innerHTML = ''; });

// R15-forms (H5): there is no opt-out of the guard. A form inside any marked ancestor still holds what was typed; what
// lets a wizard move between its steps asking nothing is the draft store itself: once the store keeps what the person
// typed (data/draftStore.ts save, while they type in that form), the form holds nothing a close drops, and the next
// keystroke holds again until the store keeps it too
it('no attribute exempts a form from the guard: only the draft store keeping its input releases it (H5)', async () => {
  const ask = vi.spyOn(window, 'confirm').mockReturnValue(false);
  const marked = mountForm((n) => { n.setAttribute('data-kept', ''); return form(n, validation([])); });
  type(marked.el);
  expect(unsavedWhy(), 'a marked form holds what was typed').not.toBe('');
  marked.a.destroy(); marked.el.remove();
  const drafts = await import('../data/draftStore.ts');
  const wiz = mountForm((n) => form(n, validation([])));
  const i = wiz.el.querySelector('input')!;
  i.focus(); type(wiz.el);
  expect(unsavedWhy(), 'typed, not kept yet').not.toBe('');
  drafts.save('wizard', 'offer', { goal: 'offer', name: 'pg-small' }, { base: { rev: '' }, source: 'new', blank: { goal: 'offer', name: '' } });
  expect(unsavedWhy(), 'the draft store keeps it').toBe('');
  navigate('#/build/new?goal=offer&step=3', '#/build/new?goal=offer&step=4');
  expect(ask).not.toHaveBeenCalled();
  type(wiz.el);
  expect(unsavedWhy(), 'a new keystroke holds again').not.toBe('');
  wiz.a.destroy(); wiz.el.remove(); drafts.clear('wizard', 'offer');
});

describe('R13-13: every guarded form asks before any close drops its input (RC83)', () => {
  for (const [kind, mk] of KINDS) {
    it(`${kind}: nothing typed, nothing asks`, () => {
      const ask = vi.spyOn(window, 'confirm');
      const { a } = mountForm(mk);
      expect(unsavedWhy()).toBe('');
      expect(mayClose()).toBe(true);
      expect(navigate('#/build/path?focus=gate', '#/build/path')).toHaveBeenCalled();
      expect(ask).not.toHaveBeenCalled();
      a.destroy();
    });
    it(`${kind}: with input, a change of address (Back, a link, a closing drawer) asks; staying keeps the address and the page never sees it`, () => {
      const ask = vi.spyOn(window, 'confirm').mockReturnValue(false);
      const { el, a } = mountForm(mk);
      type(el);
      expect(unsavedWhy()).toMatch(/is not saved\.$/);
      history.replaceState(null, '', '#/build/path?focus=gate');
      const page = navigate('#/build/path?focus=gate', '#/build/path');
      expect(ask).toHaveBeenCalledTimes(1);
      expect(page, 'no page reads an address the person declined').not.toHaveBeenCalled();
      expect(location.hash).toBe('#/build/path?focus=gate');
      expect(unsavedWhy(), 'the input is still held').not.toBe('');
      a.destroy();
    });
    it(`${kind}: with input, the map's Esc asks (mayClose) and a discard lets it close`, () => {
      vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true);
      const { el, a } = mountForm(mk);
      type(el);
      expect(mayClose(), 'Stay keeps the panel open').toBe(false);
      expect(mayClose(), 'Discard closes it').toBe(true);
      expect(unsavedWhy()).toBe('');
      a.destroy();
    });
    it(`${kind}: a submit or the form leaving (saved, Cancel) releases the guard`, () => {
      const ask = vi.spyOn(window, 'confirm');
      const { el, a } = mountForm(mk);
      type(el);
      el.dispatchEvent(new Event('submit', { cancelable: true }));
      expect(unsavedWhy()).toBe('');
      type(el); a.destroy();
      expect(unsavedWhy()).toBe('');
      expect(ask).not.toHaveBeenCalled();
    });
  }
  it('every map close (each mZoomOut call site) asks the guard first', () => {
    const calls = files.flatMap((f) => f.src.split('\n').filter((l) => /\bmZoomOut\(F\)/.test(l) && !/export const mZoomOut/.test(l)).map((l) => ({ rel: f.rel, l })));
    expect(calls.length).toBeGreaterThan(0);
    for (const c of calls) expect(c.l, `${c.rel}: a close of the map's focus asks mayClose first`).toMatch(/mayClose\(\)\)\s*mZoomOut\(F\)/);
  });
  it('the gate rule panel holds the guard (use:form registers it, R15-09)', () => {
    expect(files.find((f) => f.rel === 'views/delivery/GateRule.svelte')?.src).toMatch(/use:(guarded|form)=/);
  });
});

describe('R13-13: a write saves what the forms held', () => {
  for (const [kind, mk] of KINDS) it(`${kind}: after a write (pacto:written from data/write.ts) nothing asks`, () => {
    const ask = vi.spyOn(window, 'confirm');
    const { el, a } = mountForm(mk);
    type(el);
    window.dispatchEvent(new Event('pacto:written'));
    expect(unsavedWhy()).toBe('');
    expect(mayClose()).toBe(true);
    expect(ask).not.toHaveBeenCalled();
    a.destroy();
  });
  it('data/write.ts tells the guard after every write', () => {
    expect(files.find((f) => f.rel === 'data/write.ts')?.src).toMatch(/new Event\('pacto:written'\)/);
  });
});

describe("R13-13: the form's own commit releases the guard", () => {
  for (const [kind, mk] of KINDS) it(`${kind}: a click on the primary action beside the form keeps what it held`, () => {
    const ask = vi.spyOn(window, 'confirm');
    const host = document.createElement('div'); document.body.append(host);
    const el = document.createElement('div'); el.innerHTML = '<input name="prov">'; host.append(el);
    const btn = document.createElement('button'); btn.className = 'btn primary'; btn.textContent = 'Add to draft'; host.append(btn);
    const a = mk(el);
    type(el);
    btn.click();
    expect(unsavedWhy()).toBe('');
    expect(mayClose()).toBe(true);
    expect(ask).not.toHaveBeenCalled();
    a.destroy();
  });
});

// Connect wizard decision: a link that carries every typed value in its address (data-keeps-input: a wizard's Back,
// Continue and step pills) loses nothing, so the guard never asks over it; any other link still asks
it('a link that carries the typed values (data-keeps-input) asks nothing; another link still asks', () => {
  const ask = vi.spyOn(window, 'confirm').mockReturnValue(false);
  const f = mountForm((n) => form(n, validation([])));
  type(f.el);
  const back = document.createElement('a'); back.href = '#/build/path/sources/connect?kind=argo&step=1&endpoint=x'; back.dataset.keepsInput = ''; document.body.append(back);
  back.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));
  expect(unsavedWhy(), 'the values ride in the address').toBe('');
  expect(navigate('#/build/path/sources/connect?step=2', '#/build/path/sources/connect?step=1').mock.calls.length, 'the page reads the step').toBe(1);
  expect(ask).not.toHaveBeenCalled();
  type(f.el);
  expect(unsavedWhy(), 'typing again holds again').not.toBe('');
  f.a.destroy();
});
