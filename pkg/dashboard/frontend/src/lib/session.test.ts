import { describe, it, expect, vi } from 'vitest';
import { loginUrl, signIn, hostSignsIn, actorOf } from './session.svelte.ts';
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

describe('cold test 11 m11: an identity beside the person signed in', () => {
  it('reads in full, with (you) or (not you) when only the name before the @ matches', async () => {
    const { whoSaidOf } = await import('./session.svelte.ts');
    expect(whoSaidOf('alice@northwind.example', 'alice@example.com')).toBe('alice@northwind.example (not you)');
    expect(whoSaidOf('alice@example.com', 'alice@example.com')).toBe('alice@example.com (you)');
    expect(whoSaidOf('pat@example.com', 'alice@example.com')).toBe('pat@example.com');
    expect(whoSaidOf('ci-bot', '')).toBe('ci-bot');
  });
});

