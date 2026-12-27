import { describe, it, expect, vi, beforeEach } from 'vitest';
import { runSignedWrite, resumeSignedWrite, type SignablePlan } from './signedWrite.ts';

const plan = (o: Partial<SignablePlan> = {}): SignablePlan => ({ plan: { intentDigest: 'sha256:i' }, write: { available: true }, signing: { mode: 'fresh-login' }, ...o });
const opts = (draft = vi.fn(async () => {})) => ({ verb: 'accept', key: (i: string) => `k:${i}`, keep: { v: 1 }, back: (i: string) => `#/x?signed=${i}`, draft });

describe('signed writes (frontend-08)', () => {
  beforeEach(() => { sessionStorage.clear(); delete (window as { __pactoSignIn?: unknown }).__pactoSignIn; });

  it('leaves for a fresh sign-in, keeping the inputs, and never writes before it', async () => {
    const hook = vi.fn(); (window as { __pactoSignIn?: unknown }).__pactoSignIn = hook;
    const o = opts();
    expect(await runSignedWrite(plan(), o)).toBeNull();
    expect(hook).toHaveBeenCalledWith('#/x?signed=sha256:i', true);
    expect(o.draft).not.toHaveBeenCalled();
    expect(JSON.parse(sessionStorage.getItem('k:sha256:i')!)).toEqual({ v: 1 });
  });

  it('writes a draft where the host cannot sign, unless it saves none', async () => {
    const o = opts();
    expect(await runSignedWrite(plan({ signing: { mode: 'none' } }), o)).toBeNull();
    expect(o.draft).toHaveBeenCalledWith('sha256:i');
    const o2 = opts();
    expect(await runSignedWrite(plan({ signing: { mode: 'none' }, noDraft: 'no drafts here' }), o2)).toBe('no drafts here');
    expect(o2.draft).not.toHaveBeenCalled();
  });

  it('says why when it cannot write, has no plan or cannot sign in', async () => {
    expect(await runSignedWrite(plan({ write: { available: false, reason: 'read-only' } }), opts())).toBe('read-only');
    expect(await runSignedWrite(plan({ plan: null }), opts())).toBe('Pacto returned no plan to accept');
    expect(await runSignedWrite(plan({ signing: { mode: 'fresh-login', reason: 'no IdP' } }), opts())).toBe('no IdP');
  });

  it('signs on the way back only when signed in and the plan still matches', async () => {
    const sign = vi.fn(async () => {});
    const key = (i: string) => `k:${i}`;
    expect(await resumeSignedWrite('sha256:i', { verb: 'accept', key, replan: async () => ({ self: { agent: false, teams: [] }, signedIn: true, plan: { intentDigest: 'sha256:i' } }), sign })).toBeNull();
    expect(sign).not.toHaveBeenCalled(); // nothing kept: never left for the sign-in
    sessionStorage.setItem('k:sha256:i', '{"v":1}');
    expect(await resumeSignedWrite('sha256:i', { verb: 'accept', key, replan: async () => ({ self: { agent: false, teams: [] }, signedIn: false }), sign })).toBe('Your signing login expired or was used: accept and sign again');
    expect(await resumeSignedWrite('sha256:i', { verb: 'accept', key, replan: async () => ({ self: { agent: false, teams: [] }, signedIn: true, plan: { intentDigest: 'sha256:other' } }), sign })).toBe('The plan changed while you signed in, so accept and sign again');
    const replan = vi.fn(async (k: { v: number }) => (expect(k).toEqual({ v: 1 }), { self: { agent: false, teams: [] }, signedIn: true, plan: { intentDigest: 'sha256:i' } }));
    expect(await resumeSignedWrite('sha256:i', { verb: 'accept', key, replan, sign })).toBeNull();
    expect(sign).toHaveBeenCalledTimes(1);
    expect(sessionStorage.getItem('k:sha256:i')).toBeNull();
  });
});
