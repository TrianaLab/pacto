// The frame is the shell, character for character apart from Svelte syntax: Frame.svelte, mounted with
// its own figures, serialises to the same DOM as frame.fixture.html after the boot script ran on it.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import fixture from './frame.fixture.html?raw';
import Frame from './Frame.svelte';
import { ui, openDialog, openSearch, closeSearch, closeDialog, palette } from './ui.svelte.ts';
import { guardLeave } from './router.ts';
import { windowed } from './kit/acting.ts';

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

const props = { version: '5.0.0', user: { email: 'alice@acme.io', name: 'alice' }, level: 'platform', attention: { state: 'known' as const, key: 'todo.own', total: 0, more: false, rows: [], unit: 'to-do', scope: {}, asOf: '' }, overview: true };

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
    for (const s of ['#nav-att', '#user-menu', '.ver']) expect(document.querySelector(s), s).toBeNull();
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

  it('marks the section a page sits in apart from the section\'s own page (cold test 2, M8)', () => {
    const was = location.hash;
    try {
      location.hash = '#/services/payments';
      app = mount(Frame, { target: document.body, props: { ...props, overview: false } });
      flushSync();
      expect(document.querySelector('a[data-route="home"]')!.getAttribute('aria-current'), 'a service page sits under Home').toBe('true');
      unmount(app); app = undefined; document.body.innerHTML = '';
      location.hash = '#/delivery';
      app = mount(Frame, { target: document.body, props: { ...props, overview: false } });
      flushSync();
      expect(document.querySelector('a[data-route="delivery"]')!.getAttribute('aria-current')).toBe('page');
    } finally { location.hash = was; }
  });

  it('fills no sidebar item but the one you are on, so a hovered item never reads as a second active one (cold test 3, M20)', async () => {
    const { readFileSync } = await import('node:fs');
    const css = readFileSync(`${process.cwd()}/src/app/styles/shell.css`, 'utf8');
    const hover = css.match(/\.side a:hover\s*\{([^}]*)\}/)?.[1] ?? '';
    expect(hover, 'hover changes the text only').not.toMatch(/background/);
  });

  it('#706 4.1: the new-service builder sits under Build, the sidebar holding no New service', async () => {
    localStorage.setItem('pacto-nav', 'e');
    location.hash = '#/build/service';
    app = mount(Frame, { target: document.body, props: { ...props, overview: false } });
    flushSync();
    expect(document.querySelector('[data-nav-new]'), 'no New service entry').toBeNull();
    expect(document.querySelector('a[data-route="build"]')!.getAttribute('aria-current')).toBe('true');
    expect(document.body.classList.contains('nav-c'), 'the sidebar stays as the person left it').toBe(false);
    unmount(app); app = undefined as never;
    location.hash = ''; localStorage.removeItem('pacto-nav');
  });

  it('#706 4.1: the sidebar is NAV, seven entries under See, Gate and Deliver, each label a glossary label', async () => {
    const { NAV } = await import('./ui.svelte.ts');
    const NAMES = (await import('../lib/generated/names.json')).default as { labels: string[] };
    app = mount(Frame, { target: document.body, props });
    flushSync();
    const rows = [...document.querySelectorAll<HTMLAnchorElement>('.side a[data-route]')];
    expect(rows.map((a) => a.getAttribute('data-route'))).toEqual(['home', 'delivery', 'offerings', 'build', 'metrics', 'audit', 'settings']);
    expect(rows.map((a) => [a.getAttribute('data-route'), a.querySelector('.nl')?.textContent])).toEqual(NAV.map((n) => [n.route, n.label]));
    expect(NAV.map((n) => n.label).filter((l) => !NAMES.labels.includes(l)), 'labels no glossary row holds').toEqual([]);
    expect([...document.querySelectorAll('.side [role=group] > .side-h')].map((x) => x.textContent)).toEqual([...new Set(NAV.map((n) => n.group))]);
    expect(document.querySelector('[data-nav-new]')).toBeNull();
  });

  it('holds who you are in the User menu: profile, theme, Pacto mode and Connect an agent; Help sits in the top bar (#600 M16 phase 3, flow audit C12)', async () => {
    app = mount(Frame, { target: document.body, props: { ...props, attLabel: 'the payments team', attention: { state: 'known' as const, key: 'todo.own', total: 21, more: false, rows: [], unit: 'to-do', scope: {}, asOf: '' } } });
    flushSync();
    expect(document.querySelector('a[data-route="home"]')!.getAttribute('aria-label')).toBe('Home, 21 things to do for the payments team');
    // the words on screen are words of that name, in order (WCAG 2.5.3 label in name): the count is its own word
    expect(document.querySelector('a[data-route="home"]')!.textContent!.trim()).toBe('Home 21');
    expect(document.querySelectorAll('.side .count').length, 'one badge, on Home').toBe(1);
    for (const gone of ['#live-toggle', '#connect-btn', '.side-foot', '#hint']) expect(document.querySelector(gone), gone).toBeNull();
    (document.querySelector('#user-btn') as HTMLButtonElement).click();
    flushSync();
    expect([...document.querySelectorAll('#user-menu [role=menuitem]')].map((x) => x.textContent!.replace(/\s+/g, ' ').trim())).toEqual(['alice alice@acme.io', 'Switch to light theme', 'platform Pacto also serves offerings and installs producers', 'Connect an agent']);
    // maintainer finding 2026-12-24: one labelled section per job, so the menu scans at a glance
    expect([...document.querySelectorAll('#user-menu > .m-sec > .m-h')].map((x) => x.textContent)).toEqual(['Your profile', 'Theme', 'Pacto mode']);
    expect(document.querySelector('#user-menu a[role=menuitem]')!.getAttribute('href')).toBe('#/people/alice%40acme.io');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    flushSync();
    expect(document.querySelector('#user-menu')).toBeNull();
    // the Glossary is one visible click away; it opens with its title focused, as every dialog does (cold test 14 C4)
    // the Glossary loads with its first open (kit/Chunk), as every dialog off the shell's first load does
    await import('./GlossaryDialog.svelte');
    (document.querySelector('#help-btn') as HTMLButtonElement).click();
    flushSync();
    await vi.waitFor(() => expect(document.querySelector('#dlg-root h2')?.textContent).toBe('Glossary'));
    await vi.waitFor(() => expect(document.activeElement?.tagName).toBe('H2'));
    expect(location.hash, 'its address can be shared').toMatch(/[?&]glossary=1/);
    closeDialog(); flushSync();
    expect(location.hash).not.toMatch(/glossary/);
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

  it('reads every toast through the one humanizer, so a refusal code never shows (R9-27, RC22)', async () => {
    const { toast } = await import('./ui.svelte.ts');
    app = mount(Frame, { target: document.body, props });
    flushSync();
    toast('NotPermitted: break-glass is off'); flushSync();
    expect(document.querySelector('#toast')!.textContent).toContain('Break-glass is off');
    expect(document.querySelector('#toast')!.textContent).not.toContain('NotPermitted');
  });

  it('marks the person the tab acts as, says the people come once the engine starts, and re-reads them after (R9-37, RC74)', () => {
    const w = window as unknown as { __pactoPeople?: unknown; __pactoAs?: string; __pactoReady?: unknown; __pactoServe?: unknown };
    w.__pactoReady = Promise.resolve();
    app = mount(Frame, { target: document.body, props });
    flushSync();
    (document.querySelector('#user-btn') as HTMLButtonElement).click();
    flushSync();
    expect(document.querySelector('#user-menu .um-wait')?.textContent).toBe('The people appear once Pacto has started in your browser.');
    // the engine starts while the menu is open: the list comes in place
    w.__pactoServe = () => null; w.__pactoAs = 'val';
    w.__pactoPeople = [['alice', 'Alice', 'team payments'], ['val', 'Val', 'view only']];
    dispatchEvent(new Event('pacto:refresh'));
    flushSync();
    expect(document.querySelector('#user-menu .um-wait')).toBeNull();
    expect([...document.querySelectorAll('#user-menu [data-person] .um-check')].map((x) => x.textContent)).toEqual(['', '✓']);
    delete w.__pactoPeople; delete w.__pactoAs; delete w.__pactoReady; delete w.__pactoServe;
  });

  it('shows each person\'s role and what they may do as a visible line, never only in a hover title (flow audit B7, U02)', () => {
    const w = window as unknown as { __pactoPeople?: unknown; __pactoSetPersona?: (n: string) => Promise<string> };
    w.__pactoPeople = [['alice', 'Alice', 'team payments; changes that break other teams go to those teams'], ['val', 'Val', 'team payments, view only']];
    w.__pactoSetPersona = async () => '';
    app = mount(Frame, { target: document.body, props });
    (document.querySelector('#user-btn') as HTMLButtonElement).click();
    flushSync();
    expect([...document.querySelectorAll('#user-menu [data-person] .um-role')].map((x) => x.textContent)).toEqual(['team payments; changes that break other teams go to those teams', 'team payments, view only']);
    delete w.__pactoPeople; delete w.__pactoSetPersona;
  });

  it('draws the simulated sign-in in the shared dialog: sign in again as the same person, or switch to another (#600 M16 phase 4)', async () => {
    const w = window as unknown as { __pactoPeople?: unknown; __pactoAs?: string; __pactoSetPersona?: (n: string, fresh: boolean) => Promise<string> };
    const asked: [string, boolean][] = [];
    w.__pactoPeople = [['alice', 'Alice', 'team payments'], ['pat', 'Pat', 'team platform']];
    w.__pactoAs = 'alice';
    w.__pactoSetPersona = async (n, fresh) => { asked.push([n, fresh]); return ''; };
    app = mount(Frame, { target: document.body, props });
    flushSync();
    await new Promise((ok) => setTimeout(ok)); // a hashchange an earlier test queued closes dialogs: let it pass first
    // the dialog loads with the first sign-in (SignInDialog)
    const shown = async (h2: string) => { flushSync(); await vi.waitFor(() => expect(document.querySelector('#dlg-root #pacto-signin h2')?.textContent).toBe(h2)); };
    window.dispatchEvent(new CustomEvent('pacto:signin', { detail: { hash: '#/delivery', fresh: true } }));
    await shown('Sign in again to sign this change');
    expect(document.querySelector('#pacto-signin p')!.textContent, 'R18-37: the copy names the action, never "every publish" for a removal').toContain('Pacto signs every signed change');
    expect(document.querySelector('[data-testid="demo-signin-submit"]')!.textContent, 'the name the header shows, never the id').toBe('Sign in again as Alice');
    (document.querySelector('[data-testid="demo-signin-submit"]') as HTMLButtonElement).click();
    flushSync();
    await Promise.resolve(); await Promise.resolve();
    expect(asked).toEqual([['alice', true]]);
    expect(document.querySelector('#pacto-signin')).toBeNull();
    expect(location.hash).toBe('#/delivery');
    await new Promise((ok) => setTimeout(ok));
    window.dispatchEvent(new CustomEvent('pacto:signin', { detail: { hash: '', fresh: false } }));
    await shown('Switch person');
    expect(document.querySelector('[data-testid="demo-persona-alice"]')!.getAttribute('aria-current')).toBe('true');
    (document.querySelector('[data-testid="demo-persona-pat"]') as HTMLButtonElement).click();
    flushSync();
    expect(asked.at(-1)).toEqual(['pat', false]);
    window.dispatchEvent(new CustomEvent('pacto:signin', { detail: { hash: '', fresh: false } }));
    await shown('Switch person');
    (document.querySelector('[data-testid="demo-signin-cancel"]') as HTMLButtonElement).click();
    flushSync();
    expect(asked).toHaveLength(2);
    expect(document.querySelector('#pacto-signin')).toBeNull();
    delete w.__pactoPeople; delete w.__pactoAs; delete w.__pactoSetPersona;
    location.hash = '';
  });

  it('a publish asked from inside a dialog signs in inside that dialog and says why (cold test 5 C10)', async () => {
    const w = window as unknown as { __pactoPeople?: unknown; __pactoAs?: string; __pactoSetPersona?: (n: string, fresh: boolean) => Promise<string> };
    w.__pactoPeople = [['alice', 'Alice', 'team payments']];
    w.__pactoAs = 'alice';
    w.__pactoSetPersona = async () => '';
    app = mount(Frame, { target: document.body, props });
    flushSync();
    await new Promise((ok) => setTimeout(ok));
    openDialog({ kind: 'connect' });
    flushSync();
    await vi.waitFor(() => expect(document.querySelector('#dlg-root .dlg')).not.toBeNull()); // the dialog loads with its first open
    const host = document.querySelector<HTMLElement>('#dlg-root .dlg')!;
    const from = document.createElement('button'); host.append(from); from.focus();
    const heard: boolean[] = [];
    const ask = async () => { window.dispatchEvent(new CustomEvent('pacto:signin', { detail: { hash: '', fresh: true, why: 'this removal', from, done: (ok: boolean) => heard.push(ok) } })); flushSync(); await vi.waitFor(() => expect(document.querySelector('#pacto-signin')).not.toBeNull()); };
    await ask();
    expect(host.contains(document.querySelector('#pacto-signin')), 'inside the dialog that asked, never on top of it').toBe(true);
    expect(ui.dialog?.kind, 'the dialog that asked stays open').toBe('connect');
    expect(document.querySelector('#pacto-signin h2')!.textContent).toBe('Sign in again to sign this removal');
    expect(document.querySelector('[data-testid="demo-signin-submit"]')!.textContent).toBe('Sign in again as Alice');
    (document.querySelector('[data-testid="demo-signin-submit"]') as HTMLButtonElement).click();
    flushSync(); await vi.waitFor(() => expect(heard).toEqual([true]));
    expect(document.querySelector('#pacto-signin')).toBeNull();
    expect(ui.dialog?.kind).toBe('connect');
    // a busy publish disabled the control that asked, so focus left it: the open dialog still draws it
    window.dispatchEvent(new CustomEvent('pacto:signin', { detail: { hash: '', fresh: true, why: 'this revision', from: null, done: (ok: boolean) => heard.push(ok) } })); flushSync();
    await vi.waitFor(() => expect(host.contains(document.querySelector('#pacto-signin'))).toBe(true));
    (document.querySelector('[data-testid="demo-signin-cancel"]') as HTMLButtonElement).click();
    flushSync(); await vi.waitFor(() => expect(heard, 'Cancel publishes nothing').toEqual([true, false]));
    await ask();
    closeDialog(); flushSync();
    await vi.waitFor(() => expect(heard, 'the dialog that asked closed: nothing is published').toEqual([true, false, false]));
    expect(document.querySelector('#pacto-signin')).toBeNull();
    delete w.__pactoPeople; delete w.__pactoAs; delete w.__pactoSetPersona;
  });

  it('opens the Glossary over the page from #/?glossary=<word>, on that word', async () => {
    location.hash = '#/?glossary=rung';
    app = mount(Frame, { target: document.body, props });
    await new Promise((r) => setTimeout(r, 30)); // it opens once the address change is handled
    flushSync();
    expect(document.querySelector('#dlg-root h2')!.textContent).toBe('Glossary');
    expect(document.querySelector('#dlg-root .gloss .on dt')!.textContent).toBe('Step');
    expect(location.hash, 'the address keeps the word while it is open, so it can be shared (flow audit C12)').toBe('#/?glossary=rung');
    closeDialog(); flushSync();
    expect(location.hash).toBe('#/');
  });

  it('opens a dialog modal: the shell goes inert, Escape closes it', async () => {
    app = mount(Frame, { target: document.body, props });
    openDialog({ kind: 'help' });
    flushSync();
    await vi.waitFor(() => expect(document.querySelector('#dlg-root .dlg h2')?.textContent).toBe('Keyboard shortcuts'));
    const inert = () => (document.querySelector('#shell-wrap') as HTMLElement & { inert?: boolean }).inert === true; // jsdom: a property, no attribute
    expect(inert()).toBe(true);
    let escaped = 0, below = 0;
    const heard = () => escaped++, under = () => below++;
    window.addEventListener('pacto:layer-escaped', heard);
    window.addEventListener('keydown', under); // a listener under the dialog (the demo story's keys)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    flushSync();
    window.removeEventListener('pacto:layer-escaped', heard);
    window.removeEventListener('keydown', under);
    expect(document.querySelector('#dlg-root .dlg')).toBeNull();
    expect(inert()).toBe(false);
    expect([escaped, below], 'Escape closes only the topmost layer and says so').toEqual([1, 0]);
  });

  it('Escape in a drawer field closes the drawer (#600 M15c)', () => {
    app = mount(Frame, { target: document.body, props });
    const d = document.createElement('div'); d.className = 'drawer'; d.innerHTML = '<header><a href="#/vulnerabilities/x">Close</a></header><select><option>a</option></select>'; document.body.append(d);
    location.hash = '#/vulnerabilities/x?do=exception';
    d.querySelector('select')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(location.hash).toBe('#/vulnerabilities/x');
    d.remove();
  });

  it('Escape closes a drawer that closes in place through its own Close button (r13: ChangeFlow\'s Review and publish)', () => {
    app = mount(Frame, { target: document.body, props });
    const d = document.createElement('div'); d.className = 'drawer'; d.innerHTML = '<header><button type="button" aria-label="Close">x</button></header>'; document.body.append(d);
    let closed = 0; d.querySelector('button')!.addEventListener('click', () => closed++);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(closed).toBe(1);
    d.remove();
  });

  it('a single-key shortcut never fires from a field, even one that no longer holds focus (cold test 1 B7)', () => {
    app = mount(Frame, { target: document.body, props });
    for (const tag of ['input', 'textarea', 'select']) {
      const f = document.createElement(tag); document.body.append(f);
      f.dispatchEvent(new KeyboardEvent('keydown', { key: '/', bubbles: true }));
      flushSync();
      expect(ui.palette, tag).toBe(false);
      f.remove();
    }
    const ce = document.createElement('div'); ce.setAttribute('contenteditable', 'true'); ce.innerHTML = '<b>x</b>'; document.body.append(ce);
    ce.querySelector('b')!.dispatchEvent(new KeyboardEvent('keydown', { key: '/', bubbles: true }));
    flushSync();
    expect(ui.palette, 'contenteditable').toBe(false);
    ce.remove();
  });

  it('opens the palette with Ctrl K and navigates to a result', async () => {
    palette.items = [{ k: 'Service', t: 'payments-service', h: '#/services/payments-service' }];
    app = mount(Frame, { target: document.body, props });
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true }));
    flushSync();
    // the palette loads when it opens, outside the first-load budget
    await vi.waitFor(() => expect(document.querySelector('#sq')).not.toBeNull());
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

  it('says it is loading, never No match, while its search has not answered, and a failed search as such (cold test 5 M9)', async () => {
    palette.items = [];
    palette.pending = true;
    app = mount(Frame, { target: document.body, props });
    openSearch();
    await vi.waitFor(() => expect(document.querySelector('#sq')).not.toBeNull());
    const inp = document.querySelector('#sq') as HTMLInputElement;
    inp.value = 'zzz';
    inp.dispatchEvent(new Event('input', { bubbles: true }));
    flushSync();
    const said = () => document.querySelector('#sres .sp-empty')!.textContent ?? '';
    expect(said()).toContain('Loading services and teams');
    expect(said()).not.toContain('No match');
    palette.pending = false; palette.failed = true; flushSync();
    expect(said()).toContain('did not answer');
    expect(said()).not.toContain('No match');
    // R9-20 (RC15): a search that did not answer offers to search again, for the same words
    const asked: string[] = []; const was = palette.query; palette.query = (x) => { asked.push(x); };
    (document.querySelector('#sres [data-sp-retry]') as HTMLButtonElement).click(); flushSync();
    expect(asked).toEqual(['zzz']); palette.query = was;
    palette.pending = false; palette.failed = true; flushSync();
    palette.failed = false; flushSync();
    expect(said()).toContain('No match');
  });

  it('shows a neutral placeholder for the person while the session has not answered, never Menu or ? (cold test 5 M9)', () => {
    app = mount(Frame, { target: document.body, props: { ...props, user: undefined } });
    flushSync();
    const b = document.querySelector('#user-btn')!;
    expect(b.textContent).not.toMatch(/Menu|\?/);
    expect(b.getAttribute('aria-busy')).toBe('true');
    expect(b.getAttribute('aria-label')).toBe('Your menu: reading who you are');
  });

  it('R14-01 (RC85): says Loading once while it reads who you are, and never refuses a new service it cannot judge yet', async () => {
    const { frame } = await import('./data/frame.svelte.ts');
    const g = globalThis as { __pactoTestMay?: unknown }, keep = g.__pactoTestMay;
    g.__pactoTestMay = () => undefined; // the permission answer could not be read (the engine failed)
    try {
      app = mount(Frame, { target: document.body, props: { ...props, user: undefined } });
      flushSync();
      expect(document.querySelectorAll('[data-who-loading]').length).toBe(1);
      expect(document.body.textContent).not.toMatch(/cannot tell who may act|nothing is offered/);
      // Pacto stopped answering and this tab never read a person: the plain Menu, never a skeleton for ever
      frame.unreachable = true;
      flushSync();
      expect(document.querySelector('#user-btn')!.textContent!.trim()).toBe('Menu');
      expect(document.querySelector('#user-btn')!.getAttribute('aria-busy')).toBeNull();
    } finally { g.__pactoTestMay = keep; frame.unreachable = false; }
  });

  it('escapes API strings in the Code view', async () => {
    // the Code view loads with the dialog, outside the first-load budget: load it first so the dialog draws at once
    await import('./CodeDialog.svelte');
    app = mount(Frame, { target: document.body, props });
    // the address the palette test navigated to fires its hashchange in a later task, and a hashchange closes the open
    // dialog: let it land before the dialog opens (a busy runner delivered it after openDialog)
    await new Promise((r) => setTimeout(r, 0));
    openDialog({ kind: 'code', code: { title: '<img src=x data-taint>', ref: 'oci://r/x:1', cmd: 'pacto fleet get x', mcp: 'pacto_fleet_get', files: [{ name: 'a.yaml', kind: 'contract', text: 'name: "<img src=x data-taint>"' }] } });
    flushSync();
    await vi.waitFor(() => expect(document.querySelector('.codeview')).not.toBeNull());
    expect(document.querySelector('[data-taint]')).toBeNull();
    expect(document.querySelector('.codeview')!.textContent).toBe('name: "<img src=x data-taint>"');
    expect(document.querySelector('#dlg-root h2')!.textContent).toBe('Code: <img src=x data-taint>');
    closeDialog();
  });

  it('says in plain words who applies the code and what the agent line is, and names no source for a draft (cold test 3 C12)', async () => {
    await import('./CodeDialog.svelte');
    app = mount(Frame, { target: document.body, props });
    openDialog({ kind: 'code', code: { title: 'Build a', ref: '', cmd: 'pacto block plan service/a', mcp: 'pacto_block_plan', files: [{ name: 'changes.yaml', kind: 'draft', text: '# none' }] } });
    flushSync();
    await vi.waitFor(() => expect(document.querySelector('.codeview')).not.toBeNull());
    const t = document.querySelector('#dlg-root')!.textContent ?? '';
    expect(t).not.toMatch(/\bOCI\b|GitOps|operator|Read from/);
    expect(document.querySelector('#dlg-root .agentline')!.textContent).toMatch(/an AI agent/i);
    // r5 M8: one full stop, no Git or registry paragraph, and the agent's tool said in words before its name
    expect(t).not.toMatch(/\.\./);
    expect(t).not.toMatch(/\bGit\b|container registry/);
    expect(document.querySelector('#dlg-root .agentline')!.textContent!.replace(/\s+/g, ' ')).toMatch(/An AI agent connected to Pacto makes the same change with its tool:/);
    // cold test 8 C22: the tool call is its own code block, never one cut-off line
    expect(document.querySelector('#dlg-root pre[data-code-mcp]')!.textContent).toMatch(/^pacto_block_plan/);
    closeDialog();
  });

  // the one leave mechanism (router.ts guardLeave): a reload or closing the tab asks the same guard a link away asks
  it('asks before a reload only while a page guard has something to lose (cold test 5 B1 and M14)', () => {
    app = mount(Frame, { target: document.body, props });
    flushSync();
    const unload = () => { const e = new Event('beforeunload', { cancelable: true }); window.dispatchEvent(e); return e.defaultPrevented; };
    expect(unload(), 'no guard: nothing to lose').toBe(false);
    let why = 'Two changes are not published.';
    const off = guardLeave(() => why);
    expect(unload(), 'the guard has work to lose').toBe(true);
    why = '';
    expect(unload(), 'the guard lets it go').toBe(false);
    off();
  });

  it('never shows a question mark for a person it does not know yet (flow audit B3)', () => {
    app = mount(Frame, { target: document.body, props: { ...props, user: null } });
    flushSync();
    expect(document.querySelector('#user-btn')!.textContent!.trim()).toBe('Menu');
    expect(document.querySelector('#user-btn i svg')).not.toBeNull();
  });

  it('keeps what was typed before the palette loaded (flow audit B3)', async () => {
    palette.items = [{ k: 'Service', t: 'payments-service', h: '#/services/payments-service' }];
    app = mount(Frame, { target: document.body, props });
    openSearch();
    palette.typed = 'pay';
    await vi.waitFor(() => expect(document.querySelector('#sq')).not.toBeNull());
    flushSync();
    expect((document.querySelector('#sq') as HTMLInputElement).value).toBe('pay');
    closeSearch();
  });

  // cold test 13 B1: a submitted action inside its Undo window is held on the server, sent the moment it is asked: leaving
  // the tab asks nothing for it and sends nothing more
  it('asks nothing for a held action as the tab goes: the server keeps it (cold test 13 B1)', async () => {
    app = mount(Frame, { target: document.body, props });
    flushSync();
    const unload = () => { const e = new Event('beforeunload', { cancelable: true }); window.dispatchEvent(e); return e.defaultPrevented; };
    const write = vi.fn(async () => ({}));
    windowed(write);
    expect(write, 'sent at once').toHaveBeenCalledTimes(1);
    expect(unload(), 'nothing to lose').toBe(false);
    window.dispatchEvent(new Event('pagehide'));
    expect(write).toHaveBeenCalledTimes(1);
  });
});

// R5-36 (RC66): the phone's navigation drawer is an overlay: its toggle names its state and Escape closes it, returning
// focus to the toggle; the search button has a name of its own, never only a title
describe('the navigation drawer (R5-36)', () => {
  it('names its toggle by state and closes on Escape', () => {
    const app = mount(Frame, { target: document.body, props: { version: '', user: null } as never });
    flushSync();
    const btn = document.getElementById('menu-btn')!;
    expect(btn.getAttribute('aria-label')).toBe('Open navigation');
    btn.click(); flushSync();
    expect(btn.getAttribute('aria-expanded')).toBe('true');
    expect(btn.getAttribute('aria-label')).toBe('Close navigation');
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    flushSync();
    expect(btn.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(btn);
    expect(document.getElementById('top-search')!.getAttribute('aria-label')).toBe('Search or run a command… Ctrl K');
    unmount(app); document.body.innerHTML = '';
  });
  // r13 B7 (WCAG 2.5.3, axe label-content-name-mismatch): a control's own name holds the words it shows, so a person who
  // says what they see reaches it. Every named control of the shell whose text is drawn: its aria-label contains that text.
  it('names every shell control with the words it shows (label in name)', () => {
    const app = mount(Frame, { target: document.body, props: { version: '', user: null } as never });
    flushSync();
    const words = (t: string) => t.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, ' ').trim();
    const bad = [...document.querySelectorAll<HTMLElement>('button[aria-label], a[aria-label], [role=button][aria-label]')]
      .filter((el) => { const shown = words(el.textContent ?? ''); return shown && !words(el.getAttribute('aria-label')!).includes(shown); })
      .map((el) => `${el.id || el.className}: "${el.getAttribute('aria-label')}" lacks "${(el.textContent ?? '').trim()}"`);
    expect(bad).toEqual([]);
    unmount(app); document.body.innerHTML = '';
  });
});
