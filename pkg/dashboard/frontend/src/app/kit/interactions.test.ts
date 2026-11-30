// The kit's interaction logic, ported from the mockup's document handlers into the components: the pager, the listbox,
// the glossary tip and the range selector behave as the mockup does, in place (nothing remounts).
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick, type Component } from 'svelte';
import Table from './Table.svelte';
import Lbx from './Lbx.svelte';
import Term from './Term.svelte';
import GlossTip from './GlossTip.svelte';
import Rsel from './Rsel.svelte';
import ProbRows from './ProbRows.svelte';
import { applySel, installSelection, relations } from './selection.ts';

const $ = <T extends Element = HTMLElement>(s: string) => document.querySelector<T>(s)!;
const key = (el: Element, k: string, o: KeyboardEventInit = {}) => el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ...o }));
let apps: ReturnType<typeof mount>[] = [];
// eslint-disable-next-line @typescript-eslint/no-explicit-any
const put = (C: Component<any>, props: Record<string, unknown>) => { const t = document.createElement('div'); document.body.append(t); apps.push(mount(C, { target: t, props })); flushSync(); return t; };
afterEach(() => { apps.forEach((a) => unmount(a)); apps = []; document.body.innerHTML = ''; history.replaceState(null, '', '#/'); });

describe('Table pager', () => {
  it('moves to a page through the address, keeping the rest of the query', () => {
    history.replaceState(null, '', '#/services?ctx=team:a');
    put(Table, { cols: [{ l: 'N', v: (r: { n: string }) => r.n }], rows: Array.from({ length: 120 }, (_, i) => ({ n: 's' + i })), label: 'Services' });
    $<HTMLButtonElement>('.pager button[aria-label="Page 3"]').click();
    expect(location.hash).toBe('#/services?ctx=team%3Aa&page=3');
    expect($<HTMLButtonElement>('.pager [data-step="prev"]').disabled).toBe(true);
  });
});

describe('ProbRows Message owner', () => {
  const run = { v: { name: 'svc-a', team: 'team-a' }, pk: 'checks:svc-a:runtime', text: 'svc-a runtime: PROBE_MISSING in staging', sev: 'warn', dim: 'runtime' };
  it("opens the owner's contact point when the answer names one", () => {
    put(ProbRows, { list: [{ ...run, contact: 'mailto:team-a@acme.io' }] });
    const a = [...document.querySelectorAll<HTMLAnchorElement>('.pa a')].find((x) => x.textContent === 'Message owner')!;
    expect(a.getAttribute('href')).toBe('mailto:team-a@acme.io');
  });
  it("opens the owner's page when no contact point is known", () => {
    put(ProbRows, { list: [run] });
    const a = [...document.querySelectorAll<HTMLAnchorElement>('.pa a')].find((x) => x.textContent === 'Message owner')!;
    expect(a.getAttribute('href')).toBe('#/owners/team-a');
  });
});

describe('Lbx', () => {
  const groups = [['', [['prod', 'Production', 3], ['stg', 'Staging'], ['dev', 'Development']]]];

  it('opens, filters as you type and applies a single choice to the address', async () => {
    history.replaceState(null, '', '#/delivery?page=2');
    put(Lbx, { id: 'e', key: 'env', label: 'Environment', groups });
    $<HTMLButtonElement>('.lbx-btn').click();
    await tick();
    expect($('.lbx-pop').hidden).toBe(false);
    expect($('.lbx-btn').getAttribute('aria-expanded')).toBe('true');
    const q = $<HTMLInputElement>('.lbx-q');
    q.value = 'stag'; q.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    expect([...document.querySelectorAll<HTMLElement>('.lbx-lb [role="option"]')].filter((x) => !x.hidden).map((x) => x.dataset.v)).toEqual(['stg']);
    expect(q.getAttribute('aria-activedescendant')).toBe('e-o2');
    key(q, 'Enter'); flushSync();
    expect(location.hash).toBe('#/delivery?env=stg');
    expect($('.lbx-pop').hidden).toBe(true);
  });

  it('says so when nothing matches', async () => {
    put(Lbx, { id: 'e', key: 'env', label: 'Environment', groups });
    $<HTMLButtonElement>('.lbx-btn').click(); await tick();
    const q = $<HTMLInputElement>('.lbx-q');
    q.value = 'zzz'; q.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    expect($('.lbx-none').hidden).toBe(false);
  });

  it('toggles several values in multi mode and applies them on Enter', async () => {
    history.replaceState(null, '', '#/delivery');
    put(Lbx, { id: 't', key: 'team', label: 'Team', multi: true, groups });
    $<HTMLButtonElement>('.lbx-btn').click(); await tick();
    $<HTMLElement>('#t-o1').click(); $<HTMLElement>('#t-o3').click(); flushSync();
    expect($('.lbx').dataset.dirty).toBe('1');
    expect($('#t-o0').getAttribute('aria-selected')).toBe('false');
    expect(location.hash).toBe('#/delivery');
    key($('.lbx-q'), 'Enter'); flushSync();
    expect(location.hash).toBe('#/delivery?team=prod%2Cdev');
  });

  it('closes on Escape without applying', async () => {
    history.replaceState(null, '', '#/delivery');
    put(Lbx, { id: 't', key: 'team', label: 'Team', multi: true, groups });
    $<HTMLButtonElement>('.lbx-btn').click(); await tick();
    $<HTMLElement>('#t-o1').click(); flushSync();
    key($('.lbx-q'), 'Escape'); flushSync();
    expect($('.lbx-pop').hidden).toBe(true);
    expect($('#t-o1').getAttribute('aria-selected')).toBe('false');
    expect(location.hash).toBe('#/delivery');
  });

  it('follows the address: the summary reads the selection', () => {
    history.replaceState(null, '', '#/delivery?team=prod,stg,dev');
    put(Lbx, { id: 't', key: 'team', label: 'Team', multi: true, groups });
    expect($('.lbx-btn b').textContent).toBe('3 selected');
  });
});

describe('GlossTip', () => {
  it('shows a term sentence on focus and hides on Escape', () => {
    put(GlossTip, {});
    put(Term, { k: 'stage' });
    $<HTMLElement>('.term').focus(); flushSync();
    expect($('#gloss-tip').hidden).toBe(false);
    expect($('#gloss-tip').textContent).toContain('An environment a service promotes through');
    expect($('.term').getAttribute('aria-describedby')).toBe('gloss-tip');
    key(document.body, 'Escape'); flushSync();
    expect($('#gloss-tip').hidden).toBe(true);
  });
});

describe('Rsel', () => {
  it('moves a handle one bucket with the arrows, a big step with Shift, and commits', () => {
    const commit = vi.fn();
    put(Rsel, { id: 'r', n: 10, lo: 2, hi: 5, x0: (i: number) => i / 10, x1: (i: number) => (i + 1) / 10, at: (f: number) => Math.floor(f * 10), text: (i: number) => 'd' + i, big: 3, commit, reset() {} });
    const lo = $('.rsel-h.lo');
    key(lo, 'ArrowRight'); flushSync();
    expect(commit).toHaveBeenLastCalledWith(3, 5);
    expect(lo.getAttribute('aria-valuenow')).toBe('3');
    key(lo, 'ArrowRight', { shiftKey: true }); flushSync();
    expect(commit).toHaveBeenLastCalledWith(5, 5); // never past the other handle
    key($('.rsel-h.hi'), 'End'); flushSync();
    expect(commit).toHaveBeenLastCalledWith(5, 9);
    expect($('.rsel').parentElement!.classList.contains('rsel-host')).toBe(true);
  });
});

describe('linked selection', () => {
  const marks = () => { document.body.insertAdjacentHTML('beforeend', '<a data-ent="svc:a">a</a><a data-ent="svc:b">b</a><a data-ent="team:t">t</a><a data-ent="stage:a/production">s</a>'); };
  afterEach(() => { relations.of = () => null; });

  it('highlights what relates to the filter and dims the rest; unknown relations dim nothing', () => {
    marks();
    history.replaceState(null, '', '#/services?ctx=svc:a');
    applySel();
    expect(document.querySelectorAll('.rel, .dim').length).toBe(0);
    relations.of = (s) => (s.n === 'a' ? { svc: new Set(['a']), team: new Set(['t']) } : null);
    applySel();
    expect([...document.querySelectorAll<HTMLElement>('.rel')].map((x) => x.dataset.ent)).toEqual(['svc:a', 'team:t', 'stage:a/production']);
    expect([...document.querySelectorAll<HTMLElement>('.dim')].map((x) => x.dataset.ent)).toEqual(['svc:b']);
    expect(document.body.classList.contains('selecting')).toBe(true);
  });

  it('previews the relation on hover and pins with shift-click', () => {
    marks();
    history.replaceState(null, '', '#/services');
    relations.of = () => ({ svc: new Set(['b']) });
    const off = installSelection();
    $('[data-ent="svc:a"]').dispatchEvent(new MouseEvent('mouseover', { bubbles: true }));
    expect($('[data-ent="svc:b"]').classList.contains('hrel')).toBe(true);
    expect($('[data-ent="team:t"]').classList.contains('hdim')).toBe(true);
    $('[data-ent="svc:b"]').dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, shiftKey: true }));
    expect(location.hash).toBe('#/services?pin=svc%3Ab');
    off();
  });
});
