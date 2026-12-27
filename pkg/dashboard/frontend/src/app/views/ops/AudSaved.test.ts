// A saved Audit log view renames in place, refuses a name another view holds, and removes (#600 M13c2). Round 2 V18: Save
// refuses a view with no filter, the name field is labelled, and a removal offers Undo.
import { it, expect, vi, beforeEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import AudSaved from './AudSaved.svelte';
import { ui } from '../../ui.svelte.ts';

const q = <T extends Element>(s: string) => document.body.querySelector<T>(s)!;
beforeEach(() => { document.body.innerHTML = ''; ui.toast = ''; ui.tx = {}; });

it('renames and removes a saved view, with Undo', () => {
  const onrename = vi.fn(), onremove = vi.fn(), onrestore = vi.fn();
  const views = [{ n: 'promoted', h: '#/audit?act=promoted' }, { n: 'agents', h: '#/audit?actor=agent' }];
  const app = mount(AudSaved, { target: document.body, props: { views, onrename, onremove, onrestore } });
  q<HTMLButtonElement>('[data-savedren="promoted"]').click(); flushSync();
  const input = q<HTMLInputElement>('input[aria-label="Rename the saved view promoted"]');
  input.value = 'agents'; input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })); flushSync();
  expect(q('[role=alert]').textContent).toContain('already a saved view');
  expect(onrename).not.toHaveBeenCalled();
  input.value = 'prod promotions'; input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })); flushSync();
  expect(onrename).toHaveBeenCalledWith('promoted', 'prod promotions');
  q<HTMLButtonElement>('[data-savedrm="agents"]').click();
  expect(onremove).toHaveBeenCalledWith('agents');
  expect(ui.toast).toContain('Removed the saved view "agents"');
  expect(ui.tx.act?.[0]).toBe('Undo');
  ui.tx.act![1]();
  expect(onrestore).toHaveBeenCalledWith(views[1], 1);
  unmount(app);
});

it('V18: Save refuses a view with no filter, and the name field has a visible label', () => {
  const onsave = vi.fn();
  const app = mount(AudSaved, { target: document.body, props: { views: [], auto: 'Everything', filtered: false, onsave } });
  const label = q('label.fld > span');
  expect(label.classList.contains('visually-hidden')).toBe(false);
  expect(label.textContent).toBe('View name');
  q<HTMLButtonElement>('[data-aud-save]').click(); flushSync();
  expect(onsave).not.toHaveBeenCalled();
  expect(q('[data-aud-save]').getAttribute('aria-disabled')).toBe('true');
  expect(q('#aud-sv-why').textContent).toContain('Choose a filter first');
  unmount(app);
  const b = mount(AudSaved, { target: document.body, props: { views: [], auto: 'promoted', filtered: true, onsave } });
  q<HTMLButtonElement>('[data-aud-save]').click();
  expect(onsave).toHaveBeenCalledWith('promoted');
  unmount(b);
});

it('R6-40, R6-19: the saved view shown is marked, and no rule counts a name\'s characters', () => {
  const views = [{ n: 'prod', h: '#/audit?env=prod' }, { n: 'agents', h: '#/audit?actor=agent' }];
  const app = mount(AudSaved, { target: document.body, props: { views, cur: '#/audit?env=prod', auto: 'prod', filtered: true } });
  expect(q('a.chip[aria-current="page"]').textContent).toBe('✓prod, shown now');
  // R10-36: the chips are labelled, and the view shown is marked whatever the order of its filters
  expect(q('#aud-saved-l').textContent).toBe('Saved views');
  expect(document.querySelectorAll('a.chip[aria-current]').length).toBe(1);
  // R15-forms: a view lives in this browser only: no server judges its name, so no rule here counts its characters
  const input = q<HTMLInputElement>('[data-aud-name]');
  input.value = 'x'.repeat(92); input.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  expect(q('[data-aud-save]').getAttribute('aria-disabled')).toBeNull();
  unmount(app);
});

it('R10-36: the saved view shown is marked whatever the order of its filters or an empty focus', () => {
  const app = mount(AudSaved, { target: document.body, props: { views: [{ n: 'two', h: '#/audit?env=prod&act=published' }], cur: '#/audit?act=published&env=prod&focus=&ap=', auto: 'x', filtered: true } });
  expect(q('a.chip[aria-current="page"]').textContent).toContain('two');
  unmount(app);
});
