import { describe, it, expect, vi } from 'vitest';
import { loginUrl, signIn, hostSignsIn, actor, session } from './session.svelte.ts';
import type { Session } from './api.ts';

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

describe('actor', () => {
  // RC38: who acts is the server's person.self record, never re-derived from the session's groups
  it('reads the served self, not the groups', () => {
    // the owner is the one the server proposes (self.owner), never the client's pick of a team
    session.data = { self: { agent: false, teams: ['commerce'], owner: 'commerce' }, mode: 'shared', signedIn: true, name: 'Carol', user: 'carol@example.com', groups: ['team-commerce-team', 'pacto:agents'] } as never;
    expect(actor()).toEqual({ name: 'Carol', agent: false, teams: ['commerce'], owner: 'commerce' });
    session.data = { self: { agent: false, teams: ['commerce', 'payments'] }, mode: 'shared', signedIn: true, user: 'dan@example.com' } as never;
    expect(actor().owner).toBe('');
    session.data = { self: { agent: true, teams: [] }, mode: 'shared', signedIn: true, user: 'robot@example.com' } as never;
    expect(actor()).toEqual({ name: 'robot@example.com', agent: true, teams: [], owner: '' });
    session.data = null;
    expect(actor()).toEqual({ name: '', agent: false, teams: [], owner: '' });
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
