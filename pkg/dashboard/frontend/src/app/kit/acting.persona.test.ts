// M2 (unified audit round 3, RC02): one permission result per person, object and action. Every verb of the action
// registry is asked for every persona; a denied action renders disabled with who can act and a working ask, in Act and in
// ActionConfirm alike, and an allowed one is enabled. A new verb is covered the moment it joins VERBS.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet, tick } from 'svelte';
import Act from './Act.svelte';
import ActionConfirm from './ActionConfirm.svelte';
import { VERBS, may, when, type Want, type May } from './acting.ts';
// the answer read through when (RC85): allowed, and a refusal's ask ('' while allowed or loading)
const ok = (m: May) => when(m, { loading: false, allowed: true, refused: false });
const askOf = (m: May) => when(m, { loading: '', allowed: '', refused: (r) => r.ask });

import { session } from '../../lib/session.svelte.ts';
import { api } from '../../lib/api.ts';
import { ui } from '../ui.svelte.ts';

const PERSONAS = {
  alice: { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] },
  val: { self: { agent: false, teams: [] }, mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['pacto-viewers'] },
  lena: { self: { agent: false, teams: ['platform'] }, mode: 'shared', signedIn: true, user: 'lena@example.com', groups: ['platform'] },
  agent: { self: { agent: true, teams: [] }, mode: 'shared', signedIn: true, user: 'system:serviceaccount:agents:claude', groups: [] },
} as const;
const OWNERS = ['payments', 'platform'];
// withdraw is answered per draft author, never per owning team (R12-10): opCheck.registry.test.ts holds it
const verbs = VERBS.filter((v) => v !== 'local' && v !== 'withdraw');

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; session.data = null; vi.restoreAllMocks(); });
const label = createRawSnippet(() => ({ render: () => '<span>Go</span>' }));
const into = () => document.body.appendChild(document.createElement('div'));

describe('may() answers every persona for every action (M2)', () => {
  for (const [who, s] of Object.entries(PERSONAS)) for (const owner of OWNERS) for (const verb of verbs) {
    it(`${who} · ${verb} on team ${owner}'s object`, async () => {
      vi.spyOn(api, 'fleetTeam').mockResolvedValue({ members: [{ identity: 'pat@example.com', email: 'pat@example.com', role: 'member' }] } as never);
      session.data = s as never; session.loaded = true;
      const want: Want = { owner, verb, what: `${verb} orders` };
      const m = may(want);
      // the one result is consistent: allowed carries no reason; a denial names who and how to ask
      if (ok(m)) expect(m.why).toBe('');
      else { expect(m.why).toBeTruthy(); expect(m.who).toBe(owner); expect(['draft', 'access-request', 'contact']).toContain(askOf(m)); }
      // agents never decide or publish; view-only people never act
      if (who === 'agent' || who === 'val') expect(when(m, { loading: false, allowed: false, refused: true })).toBe(true);
      if (who === 'val') expect(askOf(m)).toBe('access-request');
      // Act: disabled with who can act and a working ask beside it, or enabled with nothing beside it
      const d = into(); apps.push(mount(Act, { target: d, props: { action: want, children: label, 'data-x': '1' } as never }));
      for (let i = 0; i < 4; i++) { await tick(); await Promise.resolve(); } flushSync();
      // a removal the answer refuses is not drawn at all: the owner line asks instead (destructive.hidden.test.ts)
      if (!ok(m) && verb === 'remove') { expect(d.querySelector('button[data-x]')).toBeNull(); return; }
      // the ask (WhoCan) loads with the first denied action (kit/Chunk)
      if (!ok(m)) await vi.waitFor(() => expect(d.querySelector('[data-act-why] [data-who-can]')).not.toBeNull());
      const b = d.querySelector<HTMLButtonElement>('button[data-x]')!;
      expect(b.disabled).toBe(!ok(m));
      if (!ok(m)) {
        const why = d.querySelector(`[id="${b.getAttribute('aria-describedby')}"]`)!;
        expect(why.textContent).toContain(m.why);
        expect(why.querySelector('[data-who-can]')?.getAttribute('data-who-can')).toBe(owner);
        // a working ask: a named member, the access request or the team's contacts
        expect(why.querySelector('a[href^="mailto:"], [data-access-request], a[href^="#/teams/"]')).not.toBeNull();
      } else expect(d.querySelector('[data-act-why]')).toBeNull();
      // ActionConfirm reads the same result
      ui.dialog = { kind: 'x' } as never;
      const c = into(); apps.push(mount(ActionConfirm, { target: c, props: { id: 'x:1', action: want, plan: { title: 'Do: it', plan: [], impact: '', why: '', signed: false, done: 'Done' } } }));
      flushSync();
      expect(c.querySelector<HTMLButtonElement>('[data-confirm]')!.disabled).toBe(!ok(m));
      if (!ok(m)) await vi.waitFor(() => expect(c.querySelector('[data-act-denied] [data-who-can]')).not.toBeNull());
    });
  }
  it('an action on the page alone is never asked', () => {
    session.data = PERSONAS.val as never;
    expect(may('local').may).toBe('allowed');
  });
});
