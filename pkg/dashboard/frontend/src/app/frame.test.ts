// The frame is the shell, character for character apart from Svelte syntax: Frame.svelte, mounted with
// its own figures, serialises to the same DOM as frame.fixture.html after the boot script ran on it.
import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import fixture from './frame.fixture.html?raw';
import Frame from './Frame.svelte';
import { ui, openDialog, openSearch, closeDialog, palette } from './ui.svelte.ts';

function canon(n: Node): string {
  if (n.nodeType === Node.TEXT_NODE) { const t = (n.textContent ?? '').replace(/\s+/g, ' '); return t.trim() ? t : ''; }
  if (n.nodeType !== Node.ELEMENT_NODE) return '';
  const el = n as Element;
  const attrs = [...el.attributes].map((a) => `${a.name}="${a.value}"`).sort().join(' ');
  return `<${el.tagName.toLowerCase()}${attrs ? ' ' + attrs : ''}>${[...el.childNodes].map(canon).join('')}</${el.tagName.toLowerCase()}>`;
}
const canonAll = (root: ParentNode) => [...root.childNodes].map(canon).join('');

// The boot script on its static shell, at 1440 with nothing saved, on Home: setNavC(false), renderView('/').
function booted() {
  const t = document.createElement('template');
  t.innerHTML = fixture;
  const f = t.content;
  f.querySelector('#nav-col')!.setAttribute('data-tip', '');
  f.querySelector('a[data-route="home"]')!.setAttribute('aria-current', 'page');
  f.querySelector('#v-overview')!.classList.add('on');
  return canonAll(f);
}

const props = { version: '5.0.0', user: { email: 'alice@acme.io', name: 'alice' }, level: 'platform', attention: 0, sources: { current: 11, total: 12 }, overview: true };

describe('Frame', () => {
  let app: ReturnType<typeof mount> | undefined;
  beforeEach(() => {
    localStorage.clear();
    localStorage.setItem('pacto-nav', 'e');
    document.documentElement.dataset.theme = 'dark';
    document.body.innerHTML = '';
  });
  afterEach(() => {
    if (app) unmount(app);
    app = undefined;
    ui.dialog = null;
    ui.palette = false;
  });

  it('renders the shell, character for character', () => {
    app = mount(Frame, { target: document.body, props });
    flushSync();
    expect(canonAll(document.body)).toBe(booted());
  });

  it('leaves out a figure it cannot answer instead of inventing one', () => {
    app = mount(Frame, { target: document.body, props: {} });
    flushSync();
    for (const s of ['#nav-att', '#nav-src-down', '#user-menu', '.ver']) expect(document.querySelector(s), s).toBeNull();
  });

  it('collapses the sidebar with its toggle and remembers it', () => {
    app = mount(Frame, { target: document.body, props });
    (document.querySelector('#nav-col') as HTMLButtonElement).click();
    flushSync();
    expect(document.body.classList.contains('nav-c')).toBe(true);
    expect(document.querySelector('#nav-col')!.getAttribute('aria-expanded')).toBe('false');
    expect(localStorage.getItem('pacto-nav')).toBe('c');
  });

  it('switches the theme from the User menu', () => {
    app = mount(Frame, { target: document.body, props });
    flushSync();
    (document.querySelector('#user-btn') as HTMLButtonElement).click();
    flushSync();
    (document.querySelector('#theme') as HTMLButtonElement).click();
    flushSync();
    expect(document.documentElement.dataset.theme).toBe('light');
    expect(document.querySelector('#theme')!.textContent).toBe('Switch to dark theme');
  });

  it('holds who you are in the User menu: profile, theme, Pacto mode, Connect an agent and the Glossary (#600 M16 phase 3)', () => {
    app = mount(Frame, { target: document.body, props: { ...props, attLabel: 'the payments team', attention: 21 } });
    flushSync();
    expect(document.querySelector('a[data-route="home"]')!.getAttribute('aria-label')).toBe('Home, 21 things to do for the payments team');
    expect([...document.querySelectorAll('.side [role=group] > .side-h')].map((x) => x.textContent)).toEqual(['Your work', 'Platform', 'Admin']);
    expect([...document.querySelectorAll('.side a[data-route]')].map((a) => a.getAttribute('data-route'))).toEqual(['home', 'delivery', 'offerings', 'build', 'metrics', 'sources', 'audit', 'settings']);
    expect(document.querySelectorAll('.side .count').length, 'one badge, on Home').toBe(1);
    for (const gone of ['#live-toggle', '#connect-btn', '.side-foot', '#hint']) expect(document.querySelector(gone), gone).toBeNull();
    (document.querySelector('#user-btn') as HTMLButtonElement).click();
    flushSync();
    expect([...document.querySelectorAll('#user-menu [role=menuitem]')].map((x) => x.textContent!.replace(/\s+/g, ' ').trim())).toEqual(['Your profile alice@acme.io', 'Switch to light theme', 'Pacto mode: platform', 'Connect an agent', 'Glossary']);
    expect(document.querySelector('#user-menu a[role=menuitem]')!.getAttribute('href')).toBe('#/people/alice%40acme.io');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    flushSync();
    expect(document.querySelector('#user-menu')).toBeNull();
  });

  it('lists the people a host signs in itself, so Switch person is one click from the menu', () => {
    const w = window as unknown as { __pactoPeople?: unknown; __pactoSetPersona?: (n: string) => Promise<string> };
    const asked: string[] = [];
    w.__pactoPeople = [['alice', 'Alice', 'team payments'], ['pay-agent', 'pay-agent', 'an agent']];
    w.__pactoSetPersona = async (n) => { asked.push(n); return ''; };
    app = mount(Frame, { target: document.body, props });
    flushSync();
    (document.querySelector('#user-btn') as HTMLButtonElement).click();
    flushSync();
    (document.querySelector('#user-menu [data-person="pay-agent"]') as HTMLButtonElement).click();
    flushSync();
    expect(asked).toEqual(['pay-agent']);
    expect(document.querySelector('#user-menu')).toBeNull();
    delete w.__pactoPeople; delete w.__pactoSetPersona;
  });

  it('opens the Glossary over the page from #/?glossary=<word>, on that word', () => {
    location.hash = '#/?glossary=rung';
    app = mount(Frame, { target: document.body, props });
    flushSync();
    expect(document.querySelector('#dlg-root h2')!.textContent).toBe('Glossary');
    expect(document.querySelector('#dlg-root .gloss .on dt')!.textContent).toBe('Step');
    expect(location.hash).toBe('#/');
    closeDialog();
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
