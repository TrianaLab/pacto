import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import WhoCan from './WhoCan.svelte';
import { session } from '../../lib/session.svelte.ts';
import { api } from '../../lib/api.ts';

// W03 RC02: a denied action names who can act and offers a working ask: a named member by email, and the team's page
describe('WhoCan', () => {
  afterEach(() => { session.data = null; vi.restoreAllMocks(); document.body.innerHTML = ''; });
  it('asks a named member of the owning team, with the action in the subject', async () => {
    session.data = { mode: 'shared', signedIn: true, user: 'val@example.com', groups: [] } as never;
    session.loaded = true;
    vi.spyOn(api, 'fleetTeam').mockResolvedValue({ members: [{ identity: 'pat@example.com', email: 'pat@example.com', role: 'member' }] } as never);
    const t = document.body.appendChild(document.createElement('div'));
    const c = mount(WhoCan, { target: t, props: { owner: 'team-platform', what: 'restart redis' } });
    for (let i = 0; i < 4; i++) { await tick(); await Promise.resolve(); } flushSync();
    const ask = t.querySelector<HTMLAnchorElement>('[data-who-can-ask]');
    expect(ask?.getAttribute('href')).toBe('mailto:pat@example.com?subject=Please%20restart%20redis');
    expect(t.querySelector('a[href="#/teams/platform"]')).not.toBeNull();
    unmount(c);
  });
});
