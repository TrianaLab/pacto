// Flow audit round 1, lane L1 (docs/superpowers/plans/2026-12-17-flow-audit-round-1.md): the shared primitives every
// page uses. One rule each, tested here: a count opens its list (B1, B8), one scope (B2), no claim before its data
// (B3), one refusal renderer (B6), one time format (C5), one agent affordance (C4) and one not-found page (M3).
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick, createRawSnippet } from 'svelte';
import Num from './Num.svelte';
import Res from './Res.svelte';
import Refusal from './Refusal.svelte';
import Timeline from './Timeline.svelte';
import NotFound from './NotFound.svelte';
import AgentPrompt from '../AgentPrompt.svelte';
import PageHeader from '../PageHeader.svelte';
import { scope, scoped, resetScope, showCur } from './scope.ts';
import { latest, stateOf } from './resource.svelte.ts';
import { figHref, eventHref, drill } from './drill.ts';
import { whyText } from '../data/errors.ts';
import { refusalSaid } from '../data/refusal.ts';
import { asOfText, localStamp, when } from './kit.ts';
import { fact } from '../data/facts.registry.ts';
import { themeOf, nav } from '../ui.svelte.ts';
import type { AuditEvent } from '../data/api/audit.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; scope.teams = []; scope.keys = []; history.replaceState(null, '', '#/'); nav.hash = '#/'; });
const put = (C: unknown, props: Record<string, unknown>, host?: HTMLElement) => { const d = document.createElement('div'); (host ?? document.body).append(d); apps.push(mount(C as never, { target: d, props: props as never })); flushSync(); return d; };
const at = (h: string) => { history.replaceState(null, '', h); nav.hash = h; };
const settle = async () => { for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); } flushSync(); };

describe('Num: a figure only from a fact result, its unit, scope and window in words (B1, B8, RC12)', () => {
  // the registry's own selector answers the rows and total; the facts lane's result adds the scope in words and the window
  const errors = fact('services.error', ['payments-service', 'orders-service', 'fraud-service']);
  const F = { ...errors, scope: 'team payments', env: 'prod', window: '30d' };
  it('is a link to its list, its number the total of the result that draws the list, with its context in words', () => {
    const d = put(Num, { fact: F, to: '#/?group=team' });
    const a = d.querySelector('a.num')!;
    expect(a.textContent).toBe('3 services');
    expect(d.textContent!.replace(/\s+/g, ' ').trim()).toBe('3 services · team payments · prod, 30 days');
    expect(a.getAttribute('href')).toBe('#/?group=team');
    expect([a.getAttribute('data-fact'), a.getAttribute('data-fact-value'), a.getAttribute('data-fact-label')]).toEqual(['services.error', '3', 'team payments · prod, 30 days']);
    expect(put(Num, { fact: { ...F, rows: ['x'], total: 1 }, to: '#/x' }).querySelector('a')!.textContent).toBe('1 service');
    expect(put(Num, { fact: { ...F, window: undefined, env: undefined, scope: 'fleet', asOf: '2026-12-24T10:00:00Z' }, to: '#/x' }).textContent).toContain('the whole fleet · as of');
  });
  it('cannot render without a target, a key, a unit, a scope in words or a window', () => {
    expect(() => put(Num, { fact: F, to: '' })).toThrow(/needs a target/);
    expect(() => put(Num, { fact: { ...F, key: '' }, to: '#/x' })).toThrow(/fact key/);
    expect(() => put(Num, { fact: { ...F, unit: '' }, to: '#/x' })).toThrow(/unit/);
    expect(() => put(Num, { fact: errors, to: '#/x' }), 'the registry scope alone is no words').toThrow(/scope in words/);
    expect(() => put(Num, { fact: { ...F, window: undefined }, to: '#/x' })).toThrow(/window or as-of/);
  });
  it('carries the scope, and the way back when it names one', () => {
    at('#/?show=payments');
    expect(put(Num, { fact: F, to: '#/metrics/runs?metric=promotions' }).querySelector('a')!.getAttribute('href')).toBe('#/metrics/runs?metric=promotions&show=payments');
    const back = new URLSearchParams(put(Num, { fact: F, to: '#/delivery', from: 'Home' }).querySelector('a')!.getAttribute('href')!.split('?')[1]);
    expect([back.get('show'), back.get('from'), back.get('fl')]).toEqual(['payments', '#/?show=payments', 'Home']);
  });
  it('builds the figure and event targets in one place', () => {
    expect(figHref('leadTime', { svc: 'orders' })).toBe('#/metrics/runs?metric=leadTime&window=90&svc=orders');
    expect(eventHref('sha256:ab')).toBe('#/audit?focus=sha256%3Aab');
  });
});

describe('the scope store (B2)', () => {
  it('carries Showing onto every page that scopes, and leaves the rest alone', () => {
    at('#/delivery?show=payments,orders');
    expect(scoped('#/metrics')).toBe('#/metrics?show=payments%2Corders');
    expect(scoped('#/metrics?show=all'), 'a link that names its own scope keeps it').toBe('#/metrics?show=all');
    expect(scoped('#/services/orders'), 'a page that does not scope').toBe('#/services/orders');
    expect(scoped('https://example.com/'), 'a link outside the app').toBe('https://example.com/');
    expect(drill('#/delivery/history', { label: 'Delivery' })).toContain('show=payments%2Corders');
  });
  it('keeps the grouping Home was left with, so the way back is the same page', () => {
    at('#/?group=team');
    window.dispatchEvent(new HashChangeEvent('hashchange'));
    at('#/teams/payments');
    expect(scoped('#/')).toBe('#/?group=team');
  });
  it('switching person drops Showing, so the page reads as the new person\'s team', () => {
    scope.teams = ['payments'];
    at('#/?show=orders&group=team');
    expect(showCur()).toBe('orders');
    resetScope();
    expect(location.hash).toBe('#/?group=team');
    scope.teams = ['platform'];
    expect(showCur()).toBe('platform (your team)');
    at('#/?show=observed');
    resetScope();
    expect(location.hash, 'a map lens is no scope').toBe('#/?show=observed');
  });
});

describe('the resource state (B3)', () => {
  it('names five states and makes no claim before an answer', () => {
    expect(stateOf({ value: undefined, error: undefined })).toBe('loading');
    expect(stateOf({ value: [], error: undefined })).toBe('empty');
    expect(stateOf({ value: { items: [] }, error: undefined })).toBe('empty');
    expect(stateOf({ value: { items: [1], completeness: 'partial' }, error: undefined })).toBe('partial');
    expect(stateOf({ value: { items: [1], meta: { completeness: 'complete' } }, error: undefined })).toBe('ready');
    expect(stateOf({ value: [1], error: new Error('x') })).toBe('error');
  });
  it('Res says what it waits for, an error in one plain sentence with Try again, and empty only once it answered', async () => {
    let fail = true, n = 0;
    let r!: ReturnType<typeof latest<string[]>>;
    const stop = $effect.root(() => { r = latest(() => { n++; return fail ? Promise.reject(new Error('Failed to fetch dynamically imported module: http://x/assets/a-1.js')) : Promise.resolve([]); }); });
    const kids = createRawSnippet(() => ({ render: () => '<p data-kids>rows</p>' }));
    const d = put(Res, { r, waits: 'the services', empty: 'No service yet', children: kids });
    expect(d.textContent).toContain('Reading the services…');
    expect(d.querySelector('[data-res=empty], [data-kids]')).toBeNull();
    await settle();
    const err = d.querySelector('[data-res=error]')!;
    expect(err.textContent).toContain('did not load');
    expect(err.textContent).not.toMatch(/assets|http|import/);
    fail = false;
    d.querySelector<HTMLButtonElement>('[data-res=error] button')!.click();
    await settle();
    expect(n).toBe(2);
    expect(d.querySelector('[data-res=empty]')!.textContent).toContain('No service yet');
    stop();
  });
  it('whyText never shows an address or a chunk failure', () => {
    expect(whyText(new TypeError('Failed to fetch'))).toBe('Pacto did not answer: the connection dropped. Check it and try again.');
    expect(whyText(new Error('Importing a module script failed.'))).toMatch(/^A part of this page did not load/);
    expect(whyText(new Error('no such draft'))).toBe('no such draft');
  });
});

describe('the refusal renderer (B6)', () => {
  it('maps a refusal code to one cause and one next step, never the code', () => {
    for (const code of ['ParameterRequired', 'HostNotAllowed', 'no-record-store', 'TemplateNotFound', 'NameTaken', 'AdapterNotConformant', 'READINESS_BELOW_MINIMUM', 'SUCCESSOR_OUT_OF_RANGE', 'INTERFACE_REMOVED', 'VulnerabilityBlocked', 'ScanTooOld', 'NonCompliant', 'ErrorBudgetLow', 'NoRegistry', 'SomethingNew']) {
      const s = refusalSaid({ code, message: `${code}: refused`, subject: 'service:orders' });
      expect(s.cause, code).not.toContain(code);
      expect(s.cause, code).toMatch(/^[A-Z].*\.$/);
      expect(s.next.text, code).toBeTruthy();
    }
  });
  it('words the server\'s keys and keeps its detail once', () => {
    const s = refusalSaid({ code: 'HostNotAllowed', message: 'HostNotAllowed: evil.example.com is not in allowedHosts' });
    expect(s.cause).toBe('This host is not on the list of hosts Pacto may connect to. evil.example.com is not in allowed hosts.');
    expect(s.next).toEqual({ text: 'Use an allowed host, or ask a person on team platform to add this one to the allowed hosts in Settings', href: '#/settings?q=allowed%20hosts' });
    expect(refusalSaid({ code: 'ErrorBudgetLow', message: '' }).next.text, 'a person may still approve (L4 budget verdict)').toMatch(/may still approve/);
    expect(refusalSaid({ code: 'ScanTooOld', message: 'last scan 40 days ago' }).next).toEqual({ text: 'Scan again from CI', cli: 'pacto ci scan' });
  });
  it('draws the cause and a linked next step, with the code only on data-code', () => {
    const d = put(Refusal, { r: { code: 'NonCompliant', message: 'NonCompliant', subject: 'service:orders' } });
    const p = d.querySelector('[data-refusal]')!;
    expect(p.getAttribute('data-code')).toBe('NonCompliant');
    expect(p.textContent).toBe('What runs does not match its contract. See what differs.');
    expect(p.querySelector('a')!.getAttribute('href')).toBe('#/services/orders');
  });
});

describe('one time format (C5)', () => {
  it('writes the header as-of, the Timeline and every other time the same way', () => {
    const t = new Date(2026, 10, 9, 12, 0).toISOString();
    expect(asOfText(t)).toBe('2026-11-09 12:00');
    expect(when(t)).toBe(localStamp(t));
    expect(asOfText('')).toBe('');
  });
  it('a Timeline filtered by object shows only that object\'s events', () => {
    const ev = (i: number, object: string): AuditEvent => ({ digest: `sha256:${i}`, time: '2026-11-09T12:00:00Z', actor: 'alice', action: 'promoted', object, kind: 'k', registry: 'r', repository: 'pacto/' + object, verdict: 'verified', tags: [] } as unknown as AuditEvent);
    const d = put(Timeline, { events: [ev(1, 'orders'), ev(2, 'billing'), ev(3, 'orders')], object: 'orders' });
    expect(d.querySelectorAll('li.aud-e').length).toBe(2);
  });
});

describe('Ask an agent, one name in one place (C4)', () => {
  const spec = { goal: 'Fix orders', text: 'prompt' };
  it('draws in the page header and in a dialog, and nowhere else', async () => {
    const row = document.createElement('li'); document.body.append(row);
    const inRow = put(AgentPrompt, { spec }, row);
    const dlg = document.createElement('div'); dlg.setAttribute('role', 'dialog'); document.body.append(dlg);
    const inDlg = put(AgentPrompt, { spec }, dlg);
    const head = put(PageHeader, { title: 'orders', ask: spec });
    await settle();
    expect(inRow.querySelector('button')).toBeNull();
    // its accessible name is the name alone, its goal its description (cold test 13 M7)
    expect(inDlg.querySelector('button')!.getAttribute('aria-label')).toBe('Ask an agent');
    expect(inDlg.querySelector('button')!.getAttribute('title')).toContain('Fix orders');
    expect(head.querySelector('.ph button.apb')!.textContent).toBe('Ask an agent');
  });
  it('every page header has one, the page\'s own prompt when the page passes none, and a not-found page has none', async () => {
    const plain = put(PageHeader, { title: 'Settings' });
    const none = put(PageHeader, { title: 'Page not found', ask: null });
    await settle();
    expect(plain.querySelectorAll('.ph button.apb').length).toBe(1);
    expect(none.querySelector('.ph button.apb')).toBeNull();
  });
});

describe('one not-found page (M3)', () => {
  it('for an entity and for an address, with no as-of time', () => {
    vi.useFakeTimers();
    const e = put(NotFound, { kind: 'Service', name: 'ghost' });
    expect(e.querySelector('h1')!.textContent).toBe('Service not found');
    expect(e.querySelector('.asoflbl')).toBeNull();
    const p = put(NotFound, { kind: 'Page' });
    expect(p.querySelector('h1')!.textContent).toBe('Page not found');
    expect(p.textContent).toContain('Search for it');
    expect(p.querySelector('.asoflbl')).toBeNull();
    vi.useRealTimers();
  });
});

describe('the theme follows the system until the person picks one (M1)', () => {
  it('reads the address, then the choice, then the system', () => {
    expect(themeOf(null, null, true)).toBe('dark');
    expect(themeOf(null, null, false)).toBe('light');
    expect(themeOf('light', null, true)).toBe('light');
    expect(themeOf('light', 'dark', false)).toBe('dark');
    expect(themeOf(null, 'bogus', true)).toBe('dark');
  });
});

// U17 (RC16): a refusal names what is allowed in plain words and carries a way forward, never a bare config key
describe('unified audit round 1, U17: the refusal notice', () => {
  it('reads a config key in words, keeps a host, names the allowed values and points to Settings', async () => {
    const { refusalSaid } = await import('../data/refusal.ts');
    const s = refusalSaid({ code: 'HostNotAllowed', message: "argo.internal.example is not in sources.allowedHosts: use an allowed host, or ask a person to add it to the installation's settings", allowed: ['argocd.acme.io', 'git.acme.io'] });
    expect(s.cause).not.toMatch(/allowedHosts|sources\./);
    expect(s.cause).toContain('argo.internal.example is not in the allowed hosts list');
    expect(s.cause).toContain('Allowed: argocd.acme.io and git.acme.io.');
    expect(s.next.href).toBe('#/settings?q=allowed%20hosts');
    expect(s.next.text).toContain('ask a person on team platform');
  });
});
