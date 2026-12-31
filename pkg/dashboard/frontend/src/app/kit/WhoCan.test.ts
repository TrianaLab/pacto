import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import WhoCan from './WhoCan.svelte';
import { session } from '../../lib/session.svelte.ts';
import { api } from '../../lib/api.ts';

// W03 RC02: a denied action names who can act and offers a working ask: a named member by email, and the team's page
describe('WhoCan', () => {
  afterEach(() => { session.data = null; vi.restoreAllMocks(); document.body.innerHTML = ''; });
  it('asks a named member of the owning team, with the action in the subject', async () => {
    session.data = { self: { agent: false, teams: [] }, mode: 'shared', signedIn: true, user: 'val@example.com', groups: [] } as never;
    session.loaded = true;
    vi.spyOn(api, 'fleetTeam').mockResolvedValue({ members: [{ identity: 'pat@example.com', email: 'pat@example.com', role: 'member' }] } as never);
    const t = document.body.appendChild(document.createElement('div'));
    const c = mount(WhoCan, { target: t, props: { owner: 'team-platform', what: 'restart redis' } });
    for (let i = 0; i < 4; i++) { await tick(); await Promise.resolve(); } flushSync();
    const ask = t.querySelector<HTMLAnchorElement>('[data-who-can-ask]');
    // round 3 M2: a view-only person sends an access request naming the action, never lands on a bare team page
    expect(ask?.getAttribute('href')).toMatch(/^mailto:pat@example\.com\?subject=Access%20request%3A%20restart%20redis&body=.*need%20to%20restart%20redis/);
    expect(t.querySelector('[data-access-request-text]')?.textContent).toContain('restart redis');
    expect(t.querySelector('[data-access-request-copy]')).not.toBeNull();
    unmount(c);
  });
  it('asks a named member of the owning team to act for a person on another team, with the action in the subject', async () => {
    session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'sam@example.com', groups: ['team-payments'] } as never;
    session.loaded = true;
    vi.spyOn(api, 'fleetTeam').mockResolvedValue({ members: [{ identity: 'pat@example.com', email: 'pat@example.com', role: 'member' }] } as never);
    const t = document.body.appendChild(document.createElement('div'));
    const c = mount(WhoCan, { target: t, props: { owner: 'team-platform', what: 'restart redis' } });
    for (let i = 0; i < 4; i++) { await tick(); await Promise.resolve(); } flushSync();
    expect(t.querySelector('[data-who-can-ask]')?.getAttribute('href')).toBe('mailto:pat@example.com?subject=Please%20restart%20redis');
    expect(t.querySelector('a[href="#/teams/platform"]')).not.toBeNull();
    unmount(c);
  });
  // R18-04 (RC02): the reader is never the one asked: a contract naming Alice as a contact made "Ask Alice" to Alice
  it('never asks the reader themselves', async () => {
    session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
    session.loaded = true;
    vi.spyOn(api, 'fleetTeam').mockResolvedValue({ members: [{ identity: 'alice@example.com', email: 'alice@example.com', role: 'member' }, { identity: 'mo@example.com', email: 'mo@example.com', role: 'member' }] } as never);
    const t = document.body.appendChild(document.createElement('div'));
    const c = mount(WhoCan, { target: t, props: { owner: 'team-messaging', what: 'change sms-gateway' } });
    for (let i = 0; i < 4; i++) { await tick(); await Promise.resolve(); } flushSync();
    expect(t.querySelector('[data-who-can-ask]')?.getAttribute('href')).toMatch(/^mailto:mo@example\.com/);
    unmount(c);
  });
  // a part that lands with a late read says it is busy until then: the ask's email link arrives with the team read, so the
  // who-can line is aria-busy meanwhile (a crawl that listed the controls before the read missed the link on a loaded runner)
  it('says it is busy while the team read for its ask is on its way, and stops once it answers', async () => {
    session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'sam@example.com', groups: ['team-payments'] } as never;
    session.loaded = true;
    let answer!: (v: unknown) => void;
    vi.spyOn(api, 'fleetTeam').mockReturnValue(new Promise((r) => (answer = r)) as never);
    const t = document.body.appendChild(document.createElement('div'));
    const c = mount(WhoCan, { target: t, props: { owner: 'team-ledger', what: 'restart redis' } });
    for (let i = 0; i < 4; i++) { await tick(); await Promise.resolve(); } flushSync();
    expect(t.querySelector('.who-can')?.getAttribute('aria-busy')).toBe('true');
    expect(t.querySelector('[data-who-can-ask]')).toBeNull();
    answer({ members: [{ identity: 'pat@example.com', email: 'pat@example.com', role: 'member' }] });
    for (let i = 0; i < 4; i++) { await tick(); await Promise.resolve(); } flushSync();
    expect(t.querySelector('.who-can')?.hasAttribute('aria-busy')).toBe(false);
    expect(t.querySelector('[data-who-can-ask]')).not.toBeNull();
    unmount(c);
  });
});
