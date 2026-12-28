// R6-01 (RC02): one permission per person, object and operation, for every operation of both registries (data/write.ts
// WRITE and data/stageOps.ts DAY2). A new operation joins OP_VERB or this fails; a view-only person gets no enabled send
// and nothing is sent for any write; a refused send takes its "being sent" toast with it, so the refusal is what shows.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { canAct, OP_VERB, windowed, toastAct, when, type May } from './acting.ts';
// the answer read through when (RC85): allowed, and a refusal's ask ('' while allowed or loading)
const askOf = (m: May) => when(m, { loading: '', allowed: '', refused: (r) => r.ask });

import { WRITE, write, resetPending, VIEW_ONLY_SAID, type WriteOp } from '../data/write.ts';
import { DAY2 } from '../data/stageOps.ts';
import { session } from '../../lib/session.svelte.ts';
import { api } from '../../lib/api.ts';
import { ui } from '../ui.svelte.ts';

const ALICE = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] };
const VAL = { self: { agent: false, teams: [] }, mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['pacto-viewers'] };
const OPS = [...Object.keys(WRITE), ...DAY2.map(([id]) => id)];
afterEach(() => { session.data = null; session.loaded = false; ui.act = null; vi.restoreAllMocks(); resetPending(); });

describe('canAct covers every registered operation (R6-01)', () => {
  it('every write and every Stage operation names its verb', () => {
    expect(OPS.filter((op) => !OP_VERB[op])).toEqual([]);
  });
  // withdraw is the draft author's (R12-10), held by opCheck.registry.test.ts
  it.each(OPS.filter((op) => OP_VERB[op] !== 'withdraw'))('%s: Val (view-only) is denied with who can act and a working ask; Alice acts on her team', (op) => {
    session.loaded = true;
    session.data = VAL as never;
    const v = canAct('team:payments', op, 'settlement-reports');
    expect(v.may).toBe('refused');
    expect(v.who).toBe('payments');
    expect(askOf(v)).toBe('access-request');
    expect(v.why).toMatch(/view-only/);
    session.data = ALICE as never;
    expect(canAct('team:payments', op, 'settlement-reports').may).toBe('allowed');
  });
  // R13-01: while the one permission answer is first read, the control is loading (busy), never refused, and names its object
  it('nothing is allowed while the permission loads, and it says loading, never a refusal', () => {
    session.loaded = false; session.data = ALICE as never;
    expect(canAct('service:orders', 'resume')).toEqual({ may: 'loading', who: '', why: 'Pacto is still reading who may act on orders.' });
  });
});

describe('a view-only person sends nothing, whichever operation (R6-01)', () => {
  it.each(Object.keys(WRITE) as WriteOp[])('%s is refused before any request', async (op) => {
    session.loaded = true; session.data = VAL as never;
    const spy = (vi.spyOn as (o: object, k: string) => { mockResolvedValue: (v: unknown) => unknown })(api, op).mockResolvedValue({});
    await expect((write as (o: string, ...a: unknown[]) => Promise<unknown>)(op, { kind: 'service', name: 'x', namespace: 'prod', stage: 'x', serviceKey: 'service:x' }, 'x', 'x')).rejects.toMatchObject({ message: VIEW_ONLY_SAID });
    expect(spy).not.toHaveBeenCalled();
  });
  it('a refused send takes its "being sent" toast with it and says the refusal', async () => {
    const fail = vi.fn();
    toastAct('Unfreeze settlement-reports in prod', 'op:resume:x', windowed(() => Promise.reject(new Error(VIEW_ONLY_SAID)), { fail }));
    expect(ui.act?.msg).toMatch(/Unfreeze/);
    await new Promise((r) => setTimeout(r, 0));
    expect(ui.act).toBeNull();
    expect(fail).toHaveBeenCalledWith(expect.objectContaining({ message: VIEW_ONLY_SAID }));
  });
});
