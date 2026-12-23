import { describe, it, expect, vi } from 'vitest';
import { loginUrl, signIn, hostSignsIn, actorOf, canChangeOf, changeBlockedOf, PLATFORM } from './session.svelte.ts';
import type { DeliveryCaller, Session } from './api.ts';

describe('signing in', () => {
  it('builds the login URLs', () => {
    expect(loginUrl('#/delivery/inbox')).toBe('/auth/login?return=%2F%23%2Fdelivery%2Finbox');
    expect(loginUrl('/delivery/inbox', true)).toBe('/auth/login?return=%2F%23%2Fdelivery%2Finbox&fresh=1');
  });

  it('signs in through the host when it handles sign-in itself, else through /auth/login', () => {
    const w = window as unknown as { __pactoSignIn?: (h: string, f: boolean) => void };
    const assign = vi.fn();
    vi.stubGlobal('location', { assign });
    try {
      expect(hostSignsIn()).toBe(false);
      signIn('#/delivery/inbox', true);
      expect(assign).toHaveBeenCalledWith('/auth/login?return=%2F%23%2Fdelivery%2Finbox&fresh=1');
      const hook = vi.fn();
      w.__pactoSignIn = hook;
      expect(hostSignsIn()).toBe(true);
      signIn('#/delivery/inbox');
      expect(hook).toHaveBeenCalledWith('#/delivery/inbox', false);
      expect(assign).toHaveBeenCalledTimes(1);
    } finally {
      delete w.__pactoSignIn;
      vi.unstubAllGlobals();
    }
  });
});

describe('actorOf', () => {
  const S = (o: Partial<Session>) => ({ mode: 'shared', signedIn: true, ...o }) as Session;
  it('reads a person by name with the teams their groups name', () => {
    expect(actorOf(S({ name: 'Alice', user: 'alice@example.com', groups: ['team-payments', 'payments-leads', 'pacto:readers'] }))).toEqual({ name: 'Alice', agent: false, teams: ['payments', 'payments-leads'] });
  });
  it('reads an agent from delivery, else from a service account or the pacto:agents group', () => {
    expect(actorOf(S({ name: 'pay-agent', user: 'system:serviceaccount:agents:pay-agent' })).agent).toBe(true);
    expect(actorOf(S({ name: 'robot', user: 'robot@example.com', groups: ['pacto:agents'] })).agent).toBe(true);
    expect(actorOf(S({ user: 'robot@example.com' }), { class: 'agent' } as DeliveryCaller).agent).toBe(true);
    expect(actorOf(S({ user: 'system:serviceaccount:x:y' }), { class: 'human' } as DeliveryCaller).agent).toBe(false);
    expect(actorOf(null)).toEqual({ name: '', agent: false, teams: [] });
  });
});

describe('canChangeOf', () => {
  const S = (o: Partial<Session>) => ({ mode: 'shared', signedIn: true, ...o }) as Session;
  const alice = S({ user: 'alice@example.com', groups: ['team-payments'] }), pat = S({ user: 'pat@example.com', groups: ['team-platform'] });
  it('lets a person change what their team owns and nothing else', () => {
    expect(canChangeOf(alice, null, 'payments')).toBe(true);
    expect(canChangeOf(alice, null, 'team-payments')).toBe(true);
    expect(canChangeOf(alice, null, PLATFORM)).toBe(false);
    expect(canChangeOf(pat, null, PLATFORM)).toBe(true);
  });
  it('never lets an agent, and a local dashboard lets its one person change everything', () => {
    expect(canChangeOf(S({ user: 'system:serviceaccount:a:b', groups: ['team-platform'] }), null, PLATFORM)).toBe(false);
    expect(canChangeOf(S({ mode: 'local', user: 'me' }), null, PLATFORM)).toBe(true);
    expect(canChangeOf(null, null, PLATFORM)).toBe(true);
  });
});

describe('changeBlockedOf (builder round 10 C23)', () => {
  const S = (o: Partial<Session>) => ({ mode: 'shared', signedIn: true, ...o }) as Session;
  it('says why in words, and nothing when the person may change it', () => {
    const alice = S({ user: 'alice@example.com', groups: ['team-payments'] });
    expect(changeBlockedOf(alice, null, 'team-infra-data', 'how this offering is built')).toBe('Only team infra-data changes how this offering is built.');
    expect(changeBlockedOf(alice, null, 'payments')).toBe('');
    expect(changeBlockedOf(S({ user: 'system:serviceaccount:a:b' }), null, 'payments')).toBe('Agents propose changes; a person publishes them.');
  });
});

describe('cold test 11 m11: an identity beside the person signed in', () => {
  it('reads in full, with (you) or (not you) when only the name before the @ matches', async () => {
    const { whoSaidOf } = await import('./session.svelte.ts');
    expect(whoSaidOf('alice@northwind.example', 'alice@example.com')).toBe('alice@northwind.example (not you)');
    expect(whoSaidOf('alice@example.com', 'alice@example.com')).toBe('alice@example.com (you)');
    expect(whoSaidOf('pat@example.com', 'alice@example.com')).toBe('pat@example.com');
    expect(whoSaidOf('ci-bot', '')).toBe('ci-bot');
  });
});

// Unified audit round 1, U02 (RC02): one permission check per person and object drives every sentence, action and count
describe('accessOf', () => {
  const S = (o: Partial<Session>) => ({ mode: 'shared', signedIn: true, ...o }) as Session;
  const val = S({ user: 'val@example.com', groups: ['pacto-viewers'] });
  const alice = S({ user: 'alice@example.com', groups: ['team-payments'] });
  it('a signed-in person on no team reads every page and changes nothing: a role group is no team', async () => {
    const { accessOf, viewOnlyOf } = await import('./session.svelte.ts');
    expect(actorOf(val).teams).toEqual([]);
    expect(accessOf(val, null, 'payments')).toEqual({ may: 'view', why: 'You have view-only access. Team payments changes it: ask them.', who: 'payments' });
    expect(viewOnlyOf(val, null)).toBe(true);
    expect(changeBlockedOf(val, null, 'payments', 'the owner')).toBe('You have view-only access. Team payments changes the owner: ask them.');
  });
  it('a person on another team proposes, an agent proposes, the owner team changes', async () => {
    const { accessOf, viewOnlyOf } = await import('./session.svelte.ts');
    expect(accessOf(alice, null, 'platform').may).toBe('propose');
    expect(accessOf(alice, null, 'payments').may).toBe('change');
    expect(accessOf(S({ user: 'system:serviceaccount:a:b' }), null, 'payments').may).toBe('propose');
    expect(viewOnlyOf(alice, null)).toBe(false);
  });
  it('unknown identity counts as restricted until the session answers', async () => {
    const { accessOf, viewOnlyOf } = await import('./session.svelte.ts');
    expect(accessOf(alice, null, 'payments', false)).toEqual({ may: 'view', why: 'Pacto is still reading who you are.', who: 'payments' });
    expect(viewOnlyOf(null, null, false)).toBe(true);
  });
  it('canChange, changeBlocked, access and viewOnly agree for every person and owner', async () => {
    const m = await import('./session.svelte.ts');
    const people = [val, alice, S({ user: 'pat@example.com', groups: ['team-platform'] }), S({ user: 'system:serviceaccount:a:b' }), S({ mode: 'local', user: 'me' })];
    for (const loaded of [true, false]) for (const p of people) for (const owner of ['payments', 'platform', 'team-orders']) {
      m.session.data = p; m.session.caller = null; m.session.loaded = loaded;
      const a = m.access(owner);
      expect(m.canChange(owner)).toBe(a.may === 'change');
      expect(m.changeBlocked(owner) === '').toBe(a.may === 'change');
      if (a.may === 'view') expect(m.canChange(owner)).toBe(false);
    }
    m.session.data = null; m.session.loaded = true;
  });
});
