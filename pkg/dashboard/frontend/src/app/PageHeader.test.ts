import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import PageHeader from './PageHeader.svelte';
import { live, resetLive } from '../lib/live.svelte.ts';
import { stampText, tzLabel } from './kit/kit.ts';
import { sinceText } from '../lib/format.ts';
import HeaderWithDel from './testdata/HeaderWithDel.svelte';
import { gpDel } from './kit/del.ts';
import { AGENTS_PROPOSE } from './kit/agentGuard.ts';
import { session } from '../lib/session.svelte.ts';
import type { Fact } from './data/fact.svelte.ts';
const GS2: Fact = { state: 'known', key: 'golden.services', total: 2, more: false, unit: 'service', rows: [], scope: {}, asOf: '' };

const html = (s: string) => createRawSnippet(() => ({ render: () => s }));

describe('PageHeader', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

  it('titles the tab "<h1> - Pacto", never the product name twice (maintainer 2026-12-17 12:45)', async () => {
    const { tabTitle } = await import('./ui.svelte.ts');
    expect(tabTitle('Pacto')).toBe('Pacto');
    expect(tabTitle('  ')).toBe('Pacto');
    expect(tabTitle('payments\n 2.1.0')).toBe('payments 2.1.0 - Pacto');
    document.title = 'Pacto - Pacto';
    app = mount(PageHeader, { target: document.body, props: { title: 'Home' } });
    await vi.waitFor(() => { flushSync(); expect(document.title).toBe('Home - Pacto'); });
  });

  it('cold test 17 C3: the open to-dos are a sentence of their own after the verdict, and a link to the section that lists them', () => {
    const sec = document.createElement('h2'); sec.id = 's-pre-h'; const into = vi.fn(); sec.scrollIntoView = into; document.body.append(sec);
    app = mount(PageHeader, { target: document.body, props: { title: 'hooks', verdict: 'Runs 1.5.0.', todo: { text: 'Compliant, 1 open to-do: see Needs something Pacto does not make.', to: 's-pre-h' } } });
    flushSync();
    expect(document.querySelector('.ph-line')!.textContent).toBe('Runs 1.5.0. Compliant, 1 open to-do: see Needs something Pacto does not make.');
    document.querySelector<HTMLButtonElement>('[data-ph-todo="s-pre-h"]')!.click();
    expect(into).toHaveBeenCalled();
  });

  it('Show me how opens help for this page in place, and the guided demo only on request (cold test minor 8)', async () => {
    const { nav } = await import('./ui.svelte.ts');
    const host = vi.fn();
    (window as unknown as { __pactoShowMe?: (id: string) => void }).__pactoShowMe = host;
    nav.hash = '#/offerings';
    try {
      app = mount(PageHeader, { target: document.body, props: { title: 'Offerings' } });
      // the help loads lazily, only where a host runs the demos
      await vi.waitFor(() => { flushSync(); expect(document.querySelector('[data-show-me]')).not.toBeNull(); });
      const btn = document.querySelector<HTMLButtonElement>('[data-show-me]')!;
      expect(btn.getAttribute('aria-expanded')).toBe('false');
      btn.click(); flushSync();
      expect(host).not.toHaveBeenCalled();
      expect(btn.getAttribute('aria-expanded')).toBe('true');
      const help = document.getElementById(btn.getAttribute('aria-controls')!)!;
      expect(help.textContent).toContain('Request');
      help.querySelector<HTMLButtonElement>('[data-show-me-demo]')!.click();
      expect(host).toHaveBeenCalledWith('request');
      btn.click(); flushSync();
      expect(document.getElementById(btn.getAttribute('aria-controls')!)).toBeNull();
    } finally {
      delete (window as unknown as { __pactoShowMe?: unknown }).__pactoShowMe;
      nav.hash = '';
    }
  });

  it('draws every header the pages used to write inline: a lead, a version in the title, a tail after the as-of and a second action group', () => {
    app = mount(PageHeader, { target: document.body, props: {
      title: 'payments', asOf: '2026-12-08T10:00:00Z', hId: 'title', focusable: true,
      lead: html('<span class="av">P</span>'), heading: html('<span class="ver2">2.0.0</span>'), tail: html('<span class="t"> · 3 of 4 sources</span>'),
      actions: html('<a class="btn" href="#/x">X</a>'), actions2: html('<a class="btn" href="#/welcome">W</a>'),
    } });
    flushSync();
    const ph = document.querySelector('.ph')!;
    expect(ph.firstElementChild?.className).toBe('av');
    const h = ph.querySelector('h1')!;
    expect(h.id).toBe('title');
    expect(h.getAttribute('tabindex')).toBe('-1');
    expect(h.querySelector('.ver2')?.textContent).toBe('2.0.0');
    expect(ph.querySelector('.asof .asoflbl')?.textContent).toMatch(/^as of /);
    expect(ph.querySelector('.asof')?.lastElementChild?.className, 'R4-40: Learn more ends the as-of line').toBe('learn');
    expect(ph.querySelector('.asof .learn')?.previousElementSibling?.className, 'the tail comes before it').toBe('t');
    expect([...ph.querySelectorAll('.ph-actions')].map((g) => g.textContent)).toEqual(['X', 'W']);
  });

  it('r4 C12: the as-of follows the newest read, so a page read before a later snapshot never stays on its first time', () => {
    live.asOf = '2026-12-08T12:30:00Z';
    try {
      app = mount(PageHeader, { target: document.body, props: { title: 'payments', asOf: '2026-12-08T10:00:00Z' } });
      flushSync();
      expect(document.querySelector('.asof-t')?.textContent).toBe(stampText('2026-12-08T12:30:00Z'));
    } finally { live.asOf = ''; }
  });
  // cold test 16 C7: the browser demo's fixed clock is said to be demo data, and a real host says nothing more
  it('says demo data beside the as-of in the browser demo only', () => {
    resetLive(); // one as-of clock per session (R4-14): start this session over
    app = mount(PageHeader, { target: document.body, props: { title: 'payments', asOf: '2026-11-09T12:00:00Z' } });
    flushSync();
    expect(document.querySelector('[data-asof-demo]')).toBeNull();
    unmount(app); document.body.innerHTML = '';
    (window as unknown as { __pactoReady?: unknown }).__pactoReady = Promise.resolve();
    try {
      app = mount(PageHeader, { target: document.body, props: { title: 'payments', asOf: '2026-11-09T12:00:00Z' } });
      flushSync();
      // text diet (2026-12-29): the as-of reads relative; its stamp and zone stay in its title and its accessible text
      expect(document.querySelector('.asoflbl')?.textContent).toBe(`as of ${sinceText('2026-11-09T12:00:00Z')} (${stampText('2026-11-09T12:00:00Z')} ${tzLabel()}) (demo data)`);
    } finally { delete (window as unknown as { __pactoReady?: unknown }).__pactoReady; }
  });
  it('leaves the title unfocusable and draws no empty action group by default', () => {
    app = mount(PageHeader, { target: document.body, props: { title: 'Home' } });
    flushSync();
    expect(document.querySelector('h1')?.hasAttribute('tabindex')).toBe(false);
    expect(document.querySelector('.ph-actions')).toBeNull();
  });
});

describe('PageHeader, the EntityPage shell (#600 M16 phase 4)', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; session.data = null; document.body.innerHTML = ''; });
  const lines = () => [...document.querySelectorAll('.owner-line')].map((e) => e.textContent);

  it('says the verdict and the owner line once; a DelMenu in the header keeps only its ask', () => {
    session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
    app = mount(HeaderWithDel, { target: document.body, props: { items: gpDel('go-http', ['a', 'b'], GS2, '1.2.0'), owner: 'platform' } });
    flushSync();
    expect(document.querySelector('.ph-verdict')?.textContent).toBe('Two services use it.');
    expect(lines()).toEqual(['Owned by team platform. Only they change it.']);
    expect(document.querySelector('[data-ask]')?.textContent).toBe('Ask to retire or delete');
    expect(document.querySelector('[data-del]')).toBeNull();
  });

  it('tells a person on the owner team they can change it, and an agent that a person publishes', () => {
    session.data = { self: { agent: false, teams: ['platform'] }, mode: 'shared', signedIn: true, user: 'pat@example.com', groups: ['team-platform'] } as never;
    app = mount(PageHeader, { target: document.body, props: { title: 'go-http', owner: 'platform' } });
    flushSync();
    expect(lines()).toEqual(['Owned by team platform. You can change it.']);
    unmount(app);
    session.data = { self: { agent: true, teams: ['platform'] }, mode: 'shared', signedIn: true, user: 'system:serviceaccount:agents:pay-agent', groups: ['team-platform'] } as never;
    app = mount(PageHeader, { target: document.body, props: { title: 'go-http', owner: 'platform' } });
    flushSync();
    expect(lines()).toEqual([AGENTS_PROPOSE]);
  });

  it('names both teams when two claim what the page shows, and never splices the fleet label into Owned by team', async () => {
    const { nav } = await import('./ui.svelte.ts');
    const was = nav.hash;
    nav.hash = '#/offerings/postgresql';
    session.data = { self: { agent: false, teams: ['platform'] }, mode: 'shared', signedIn: true, user: 'pat@example.com', groups: ['team-platform'] } as never;
    try {
      app = mount(PageHeader, { target: document.body, props: { title: 'postgresql', owner: 'platform', claims: ['data', 'platform'] } });
      flushSync();
      expect(lines()).toEqual(['Two teams say they own this offering: data and platform. Ask them to agree. Until they do, team platform decides its changes: its published contract names that team as owner.']);
      expect(document.body.textContent).not.toMatch(/Owned by team|owners claim it/);
      expect(document.querySelector('[data-ask]')).toBeNull();
    } finally { nav.hash = was; }
  });

  it('without an owner the DelMenu keeps its own line', () => {
    session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
    app = mount(HeaderWithDel, { target: document.body, props: { items: gpDel('go-http', ['a', 'b'], GS2, '1.2.0') } });
    flushSync();
    expect(lines()).toEqual(['Owned by team platform. Only they change it.']);
  });
});

describe('PageHeader, the shell slots (#600 M16 phase 4)', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

  it('orders the page actions, the primary button, Ask an agent and More, then draws the tabs under the header', () => {
    app = mount(PageHeader, { target: document.body, props: {
      title: 'payments-service', actions: html('<a class="btn" href="#/a">Own</a>'), primary: html('<a class="btn primary" href="#/p">Fix it</a>'),
      ask: { goal: 'Fix payments-service', text: 'x' }, more: html('<div><button type="button" class="ovm-i" data-del="d">Retire</button></div>'),
      tabs: { items: [['Overview', '#/o', null, 'o'], ['Changes', '#/c', null, 'c']], cur: 'c' },
    } });
    flushSync();
    const row = document.querySelector('.ph-actions')!;
    expect([...row.children].map((e) => e.className.split(' ')[0])).toEqual(['btn', 'btn', 'ap', 'ovm']);
    expect(row.querySelector('.ph-more > button')?.textContent).toBe('More');
    expect(row.querySelector('.ph-more [data-del]')?.textContent).toBe('Retire');
    const tabs = document.querySelector('.ph + nav.tabs')!;
    expect(tabs.querySelector('[aria-current=page]')?.textContent).toBe('Changes');
  });
});

describe('PageHeader, a DelMenu inside More (#600 M16 phase 4)', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; session.data = null; document.body.innerHTML = ''; });
  const lines = () => [...document.querySelectorAll('.owner-line')].map((e) => e.textContent);

  it('lists the removals as the last rows of More, in red (data-del), never as a menu inside the menu', async () => {
    session.data = { self: { agent: false, teams: ['platform'] }, mode: 'shared', signedIn: true, user: 'pat@example.com', groups: ['team-platform'] } as never;
    app = mount(HeaderWithDel, { target: document.body, props: { items: gpDel('go-http', ['a', 'b'], GS2, '1.2.0'), owner: 'platform', inMore: true } });
    flushSync();
    await vi.waitFor(() => expect(document.querySelector('[data-del]')).not.toBeNull()); // More loads its removals with the page
    const rows = [...document.querySelectorAll('.ph-more .ovm-l > *')];
    expect(rows.map((e) => e.textContent)).toEqual(['Open it', 'Retire golden path', 'Delete golden path']);
    expect(rows.slice(1).every((e) => e.hasAttribute('data-del'))).toBe(true);
    expect(document.querySelectorAll('.ph-more .ovm')).toHaveLength(0);
  });

  // R13-22 (RC63): a destructive action, or the ask for one, sits under More only, never as the header's lead button
  it('shows a person without the right only the ask, under More, never a removal', async () => {
    session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
    app = mount(HeaderWithDel, { target: document.body, props: { items: gpDel('go-http', ['a', 'b'], GS2, '1.2.0'), owner: 'platform', inMore: true } });
    flushSync();
    await vi.waitFor(() => expect(document.querySelector('.ph-more [data-del-ask]')).not.toBeNull());
    expect(document.querySelector('[data-del]')).toBeNull();
    expect(lines()).toEqual(['Owned by team platform. Only they change it.']);
    expect(document.querySelector('.ph-line [data-ask]')).toBeNull();
    expect(document.querySelector('.ph-more [data-del-ask]')?.textContent).toMatch(/^Ask to /);
  });

  it('puts the ask under More when the removals are all it would hold and the person may not remove them', async () => {
    session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
    app = mount(PageHeader, { target: document.body, props: { title: 'flux', dels: gpDel('go-http', [], { state: 'loading', key: 'golden.services' }, '1.2.0') } });
    flushSync();
    await vi.waitFor(() => expect(document.querySelector('.ph-more [data-del-ask]')).not.toBeNull());
    expect(lines()).toEqual(['Owned by team platform. Only they change it.']);
    expect(document.querySelector('.ph-line [data-ask]')).toBeNull();
  });

  it('cold test 17 C3: an open to-do count is its own sentence after the verdict, a control that moves to the section it counts', () => {
    document.body.innerHTML = '<h2 id="s-pre-h" tabindex="-1">Needs</h2>';
    const t = document.createElement('div'); document.body.append(t);
    const scroll = vi.fn(); Element.prototype.scrollIntoView = scroll;
    const app = mount(PageHeader, { target: t, props: { title: 'pay', verdict: 'Runs 1.5.0.', todo: { text: 'Compliant, 1 open to-do: no DNS record for a.b yet.', to: 's-pre-h' } } }); flushSync();
    const b = t.querySelector<HTMLButtonElement>('[data-ph-todo]')!;
    expect(t.querySelector('.ph-line')?.textContent).toBe('Runs 1.5.0. Compliant, 1 open to-do: no DNS record for a.b yet.');
    b.click();
    expect(scroll).toHaveBeenCalled();
    expect(document.activeElement?.id).toBe('s-pre-h');
    unmount(app);
  });
});

// R5-39: Learn more ends the purpose line (what the page is), never beside "demo data" or a sources tally; a page that
// read nothing (not found) links no section
describe('Learn more (R5-39)', () => {
  afterEach(() => { document.body.innerHTML = ''; });
  it('ends the purpose line, or the as-of line on a page with no purpose, and is absent on not found', () => {
    let a = mount(PageHeader, { target: document.body, props: { title: 'Home', purpose: 'What runs and who it breaks.', tail: html('<span>3 of 12 data sources did not answer</span>') } });
    flushSync();
    expect(document.querySelectorAll('.learn').length).toBe(1);
    expect(document.querySelector('.purpose .learn')).not.toBeNull();
    unmount(a); document.body.innerHTML = '';
    a = mount(PageHeader, { target: document.body, props: { title: 'Delivery' } });
    flushSync();
    expect(document.querySelector('.asof .learn')).not.toBeNull();
    unmount(a); document.body.innerHTML = '';
    a = mount(PageHeader, { target: document.body, props: { title: 'Page not found', stamp: false, ask: null } });
    flushSync();
    expect(document.querySelector('.learn')).toBeNull();
    unmount(a);
  });
});

// R7-35 (RC34): the as-of names its zone, and a header that wrote words before it (1.2.0 · owner platform · signed) keeps
// them apart from it, never "signed as of 2026-11-09"
it('the as-of names its zone and stands apart from the words before it', () => {
  document.body.innerHTML = '';
  const sub = html('<span>1.2.0 · signed</span>');
  const a = mount(PageHeader, { target: document.body, props: { title: 'http-service', asOf: '2026-11-09T12:00:00Z', sub } });
  flushSync();
  expect(document.querySelector('.asof-z')?.textContent).toBe(tzLabel());
  expect(document.querySelector('.asof')?.textContent?.replace(/\s+/g, ' ')).toMatch(/signed · as of /);
  unmount(a);
});

// R12-25 (RC63): N mounts with the reads landing in any order give the same primary
import { headStep } from './PageHeader.svelte';
describe('the header primary', () => {
  it('is the same whatever order the reads land in', () => {
    const fix = { group: 'fix', k: 'fix the range' }, dec = { group: 'decide', k: 'approve 1.8.0' };
    const final = headStep([fix, dec], { decideRead: true });
    for (let i = 0; i < 50; i++) {
      // a partial state on the way: some parts read, in a random order
      const parts = [fix, dec].filter(() => Math.random() < 0.5), decideRead = parts.includes(dec) || Math.random() < 0.5;
      const got = headStep(parts, { decideRead: decideRead && parts.includes(dec) });
      expect(got === undefined || got === final, JSON.stringify(got)).toBe(true);
    }
    expect(final).toBe(dec);
    expect(headStep([fix], { decideRead: true })).toBe(fix);
    expect(headStep([], { decideRead: true })).toBeNull();
  });
});
