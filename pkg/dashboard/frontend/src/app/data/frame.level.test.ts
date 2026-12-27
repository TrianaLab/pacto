import { describe, it, expect } from 'vitest';
import { levelOf } from './frame.svelte.ts';
import { ownsToday } from './api/fleet.ts';

const caps = (value?: string[]) => ({ installation: { profile: { value } } }) as never;

describe('the sidebar level (metrics-19)', () => {
  it('is observe, govern or platform by the rule of block.LevelOf, never the raw profile', () => {
    expect(levelOf(caps(['default']))).toBe('govern');
    expect(levelOf(caps(['hardened']))).toBe('observe');
    expect(levelOf(caps(['default', 'idp']))).toBe('platform');
    expect(levelOf(caps(['platform']))).toBe('platform');
  });
  it('is left out when the profile was not read', () => {
    expect(levelOf(null)).toBe('');
    expect(levelOf(caps(undefined))).toBe('');
  });
});

describe('the Showing team list (metrics-17)', () => {
  it('keeps only owners that answer for a service today', () => {
    expect(ownsToday({ services: 2 })).toBe(true);
    expect(ownsToday({})).toBe(false);
  });
});

describe('the person in the top bar (cold test 5 M9)', () => {
  it('is known as soon as the session answers, before the slower reads', async () => {
    const { api } = await import('../../lib/api.ts');
    const { vi } = await import('vitest');
    const { frame, loadFrame } = await import('./frame.svelte.ts');
    const never = () => new Promise<never>(() => {});
    vi.spyOn(api, 'health').mockImplementation(never as never);
    vi.spyOn(api, 'capabilities').mockImplementation(never as never);
    vi.spyOn(api, 'me').mockImplementation(never as never);
    vi.spyOn(api, 'session').mockResolvedValue({ self: { agent: false, teams: [] }, signedIn: true, user: 'alice@acme.io', name: 'Alice', mode: 'shared' } as never);
    expect(frame.user, 'unknown before the session answers').toBeUndefined();
    void loadFrame();
    await vi.waitFor(() => expect(frame.user).toEqual({ email: 'alice@acme.io', name: 'Alice' }));
    vi.restoreAllMocks();
  });
  // R11-35 (RC74): a failed session read is no answer: the person this tab last read stays, never "Menu" for nobody
  it('keeps the person through a failed session read (the error state)', async () => {
    const { api } = await import('../../lib/api.ts');
    const { vi } = await import('vitest');
    const { frame, loadFrame, keepPerson } = await import('./frame.svelte.ts');
    const down = () => Promise.reject(new TypeError('Failed to fetch'));
    for (const k of ['health', 'capabilities', 'me', 'session'] as const) vi.spyOn(api, k).mockImplementation(down as never);
    keepPerson({ email: 'alice@acme.io', name: 'Alice' });
    frame.user = undefined;
    await loadFrame();
    expect(frame.user).toEqual({ email: 'alice@acme.io', name: 'Alice' });
    keepPerson(null);
    frame.user = undefined;
    await loadFrame();
    expect(frame.user, 'a tab that never read a person shows the neutral placeholder, not nobody').toBeUndefined();
    vi.restoreAllMocks();
  }, 20_000);
});
