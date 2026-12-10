// The frame is the approved mockup's shell, character for character apart from Svelte syntax: Frame.svelte, mounted with
// the mockup's own figures, serialises to the same DOM as frame.fixture.html after the mockup's boot script ran on it.
import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import fixture from './frame.fixture.html?raw';
import Frame from './Frame.svelte';
import { ui, openDialog, openSearch, closeDialog, palette } from './ui.svelte.ts';

function canon(n: Node): string {
  if (n.nodeType === Node.TEXT_NODE) { const t = (n.textContent ?? '').replace(/\s+/g, ' '); return t.trim() ? t : ''; }
  if (n.nodeType !== Node.ELEMENT_NODE) return '';
  const el = n as Element;
  // data-tour is the browser demo's guided-tour anchor, not shell markup
  const attrs = [...el.attributes].filter((a) => a.name !== 'data-tour').map((a) => `${a.name}="${a.value}"`).sort().join(' ');
  return `<${el.tagName.toLowerCase()}${attrs ? ' ' + attrs : ''}>${[...el.childNodes].map(canon).join('')}</${el.tagName.toLowerCase()}>`;
}
const canonAll = (root: ParentNode) => [...root.childNodes].map(canon).join('');

// The mockup's boot script on its static shell, at 1440 with nothing saved, on Home: setNavC(false), the first-visit hint,
// refreshCounts(), renderView('/'). The Live button's title drops the mockup-only "Simulated live data" wording.
function booted() {
  const t = document.createElement('template');
  t.innerHTML = fixture;
  const f = t.content;
  f.querySelector('#nav-col')!.setAttribute('data-tip', '');
  f.querySelector('#hint')!.removeAttribute('hidden');
  f.querySelector('#nav-inbox')!.setAttribute('aria-label', '3 decisions waiting');
  f.querySelector('a[data-route="home"]')!.setAttribute('aria-current', 'page');
  f.querySelector('#v-overview')!.classList.add('on');
  f.querySelector('#live-toggle')!.setAttribute('title', 'Live data: the page follows what Pacto observes. Press to pause or resume.');
  return canonAll(f);
}

const props = { version: '5.0.0', user: { email: 'alice@acme.io', name: 'alice' }, level: 'platform', portal: { name: 'Backstage', host: 'catalog.acme.io' }, attention: 0, inbox: 3, sources: { current: 11, total: 12 }, overview: true };

describe('Frame', () => {
  let app: ReturnType<typeof mount> | undefined;
  beforeEach(() => {
    localStorage.clear();
    localStorage.setItem('pacto-nav', 'e');
    document.body.innerHTML = '';
  });
  afterEach(() => {
    if (app) unmount(app);
    app = undefined;
    ui.dialog = null;
    ui.palette = false;
  });

  it('renders the mockup shell, character for character', () => {
    app = mount(Frame, { target: document.body, props });
    flushSync();
    expect(canonAll(document.body)).toBe(booted());
  });

  it('leaves out a figure it cannot answer instead of inventing one', () => {
    app = mount(Frame, { target: document.body, props: {} });
    flushSync();
    for (const s of ['.who', '#nav-att', '#nav-inbox', '.side .frac', '#prof-level', '.ver']) expect(document.querySelector(s), s).toBeNull();
  });

  it('collapses the sidebar with its toggle and remembers it', () => {
    app = mount(Frame, { target: document.body, props });
    (document.querySelector('#nav-col') as HTMLButtonElement).click();
    flushSync();
    expect(document.body.classList.contains('nav-c')).toBe(true);
    expect(document.querySelector('#nav-col')!.getAttribute('aria-expanded')).toBe('false');
    expect(localStorage.getItem('pacto-nav')).toBe('c');
  });

  it('switches the theme and its label', () => {
    app = mount(Frame, { target: document.body, props });
    flushSync();
    (document.querySelector('#theme') as HTMLButtonElement).click();
    flushSync();
    expect(document.documentElement.dataset.theme).toBe('light');
    expect(document.querySelector('#theme')!.getAttribute('aria-label')).toBe('Switch to dark theme');
  });

  it('opens a dialog modal: the shell goes inert, Escape closes it', () => {
    app = mount(Frame, { target: document.body, props });
    openDialog({ kind: 'help' });
    flushSync();
    expect(document.querySelector('#dlg-root .dlg h2')!.textContent).toBe('Keyboard shortcuts');
    const inert = () => (document.querySelector('#shell-wrap') as HTMLElement & { inert?: boolean }).inert === true; // jsdom: a property, no attribute
    expect(inert()).toBe(true);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    flushSync();
    expect(document.querySelector('#dlg-root .dlg')).toBeNull();
    expect(inert()).toBe(false);
  });

  it('Escape in a drawer field closes the drawer (#600 M15c)', () => {
    app = mount(Frame, { target: document.body, props });
    const d = document.createElement('div'); d.className = 'drawer'; d.innerHTML = '<header><a href="#/vulnerabilities/x">Close</a></header><select><option>a</option></select>'; document.body.append(d);
    location.hash = '#/vulnerabilities/x?do=exception';
    d.querySelector('select')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(location.hash).toBe('#/vulnerabilities/x');
    d.remove();
  });

  it('opens the palette with Ctrl K and navigates to a result', () => {
    palette.items = [{ k: 'Service', t: 'payments-service', h: '#/services/payments-service' }];
    app = mount(Frame, { target: document.body, props });
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true }));
    flushSync();
    const inp = document.querySelector('#sq') as HTMLInputElement;
    inp.value = 'pay';
    inp.dispatchEvent(new Event('input', { bubbles: true }));
    flushSync();
    expect(document.querySelector('#sres .sp-r mark')!.textContent).toBe('pay');
    inp.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    flushSync();
    expect(location.hash).toBe('#/services/payments-service');
    expect(ui.palette).toBe(false);
  });

  it('escapes API strings in the Code view', () => {
    app = mount(Frame, { target: document.body, props });
    openDialog({ kind: 'code', code: { title: '<img src=x data-taint>', ref: 'oci://r/x:1', cmd: 'pacto fleet get x', mcp: 'pacto_fleet_get', files: [{ name: 'a.yaml', kind: 'contract', text: 'name: "<img src=x data-taint>"' }] } });
    flushSync();
    expect(document.querySelector('[data-taint]')).toBeNull();
    expect(document.querySelector('.codeview')!.textContent).toBe('name: "<img src=x data-taint>"');
    expect(document.querySelector('#dlg-root h2')!.textContent).toBe('Code: <img src=x data-taint>');
    closeDialog();
  });
});
