// The two-owners warning names each team as a link to its page (flow audit M10), in the same words as before.
// cold test 10 C24: the ask button says what it asks, from the asks themselves, never a general "Ask for this change"
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import OwnerLine from './OwnerLine.svelte';
import { session } from '../../lib/session.svelte.ts';
import { teamKey } from '../../lib/team.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

it('links every team that claims it, and names a non-team claim as written', () => {
  app = mount(OwnerLine, { target: document.body, props: { owner: 'platform', claims: ['platform', 'data', 'alice@example.com'], what: 'this offering' } });
  flushSync();
  const w = document.body.querySelector('[data-owner-conflict]')!;
  expect(w.textContent).toBe('Three owners say they own this offering: platform, data and alice@example.com. Ask them to agree. Until they do, team platform decides its changes: its published contract names that team as owner.');
  expect([...w.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['#/teams/platform', '#/teams/data']);
});

const put = (asks: { label: string; change: object }[]) => { session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never; app = mount(OwnerLine, { target: document.body, props: { owner: 'platform', asks: asks as never } }); flushSync(); return document.querySelector('[data-ask]')!.textContent!.trim(); };

describe('the ask names its changes', () => {
  it('one ask names its change, several name their verbs', () => {
    expect(put([{ label: 'Retire version 1.2.0 go-http', change: {} }])).toBe('Ask to retire version 1.2.0 go-http');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    expect(put([{ label: 'Retire version 1.2.0 go-http', change: {} }, { label: 'Delete golden path go-http', change: {} }])).toBe('Ask to retire or delete');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    expect(put([{ label: 'Retire version 1.2.0 x', change: {} }, { label: 'Deprecate service x', change: {} }, { label: 'Remove request db of x', change: {} }])).toBe('Ask to retire, deprecate or remove');
  });
});

// R7-15 (RC38): the owner line names the team by its one name, whatever spelling the contract wrote, and links its page
it('names the owner by one name under every spelling, as a link to its page', () => {
  session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'bob@example.com', groups: ['team-payments'] } as never;
  const said: string[] = [];
  for (const owner of ['commerce', 'commerce-team', 'team/commerce', 'Team Commerce', 'team:commerce', 'team-commerce']) {
    app = mount(OwnerLine, { target: document.body, props: { owner } }); flushSync();
    const a = document.querySelector('[data-owner-link]')!;
    said.push(a.textContent!);
    expect(a.getAttribute('href'), owner).toMatch(/^#\/teams\//);
    unmount(app); app = undefined; document.body.innerHTML = '';
  }
  expect(new Set(said)).toEqual(new Set(['commerce']));
});

// R8-36 detector: the owner line is an inline-flex box, so a sentence written straight into it splits into flex items and
// the space before its team link collapses ("Owned by teampayments"). Every branch keeps each sentence in one element.
it('keeps "team <name>" spaced in every branch (R8-36)', () => {
  for (const [groups, user] of [[['team-payments'], 'alice@example.com'], [['team-other'], 'bob@example.com'], [[], 'viewer@example.com']] as const) {
    session.data = { self: { agent: false, teams: groups.map(teamKey) }, mode: 'shared', signedIn: true, user, groups: [...groups] } as never;
    app = mount(OwnerLine, { target: document.body, props: { owner: 'payments' } }); flushSync();
    const line = document.querySelector<HTMLElement>('.owner-line')!;
    expect([...line.childNodes].filter((n) => n.nodeType === 3 && n.textContent!.trim()), user).toEqual([]);
    expect(line.textContent, user).toMatch(/Owned by team payments\./);
    unmount(app); app = undefined; document.body.innerHTML = '';
  }
});

// R9-30 (RC63): the same ask on the same owner renders once per screen: the page header's, never again in the part below
it('one ask per screen: the header keeps it, the part below draws none', async () => {
  session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
  session.loaded = true;
  const main = document.body.appendChild(document.createElement('main'));
  const ph = main.appendChild(document.createElement('div')); ph.className = 'ph';
  const below = main.appendChild(document.createElement('div'));
  const asks = [{ label: 'Retire offering postgresql', change: {} }, { label: 'Delete offering postgresql', change: {} }];
  const a = mount(OwnerLine, { target: below, props: { owner: 'platform', asks: asks as never } });
  const b = mount(OwnerLine, { target: ph, props: { owner: 'platform', asks: asks as never } });
  flushSync(); await Promise.resolve(); flushSync();
  const shown = [...document.querySelectorAll<HTMLElement>('[data-ask]')].filter((x) => !x.closest('[hidden]'));
  expect(shown.length).toBe(1);
  expect(shown[0].closest('.ph')).not.toBeNull();
  unmount(a); unmount(b);
});

// R17-04 (RC02): the owner line states the served rule, the same on every page ("Only they change it"), and the way to ask
// follows from that one answer: a draft of the page's changes when it offers some, else the team's contact. eu-prod read
// "drafts they review" and ap-dev "Only they change it" for the same permission, because each line read its page's controls.
describe('one rule, one ask, from the one answer', () => {
  const mountAs = (asks: { label: string; change: object }[]) => {
    session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
    app = mount(OwnerLine, { target: document.body, props: { owner: 'platform', asks: asks as never } }); flushSync();
    return { rule: document.querySelector('[data-owner-rule]')?.textContent, draft: !!document.querySelector('[data-ask]'), contact: !!document.querySelector('[data-owner-ask="contact"]') };
  };
  it('says the same rule with and without changes to ask for, and always offers a way to ask', () => {
    const withAsks = mountAs([{ label: 'Retire version 1.2.0 x', change: {} }]);
    unmount(app!); app = undefined; document.body.innerHTML = '';
    const without = mountAs([]);
    expect(withAsks.rule).toBe('Owned by team platform. Only they change it.');
    expect(without.rule).toBe(withAsks.rule);
    expect([withAsks.draft, withAsks.contact]).toEqual([true, false]);
    expect([without.draft, without.contact]).toEqual([false, true]);
  });
});
