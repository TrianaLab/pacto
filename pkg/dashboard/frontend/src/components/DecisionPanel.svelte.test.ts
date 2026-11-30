/**
 * The decision on a held change: the success line says when the recorder signs
 * the decision into the registry, and the command a local dashboard offers
 * decides from the intent record when the change names one. `api` is mocked.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';

const fns = vi.hoisted(() => ({ session: vi.fn(), decide: vi.fn(), audit: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  const { sessionApi } = await import('../testkit.svelte.ts');
  return { ...actual, api: { ...sessionApi(() => fns.session(), actual.ApiError), deliveryDecide: (...a: unknown[]) => fns.decide(...a), audit: (...a: unknown[]) => fns.audit(...a) } };
});

// No undo window here: ConfirmAction's own test holds the ten seconds.
vi.mock('../lib/actions.ts', async (importOriginal) => ({ ...(await importOriginal<typeof import('../lib/actions.ts')>()), UNDO_MS: 0 }));

import { loadSession } from '../lib/session.svelte.ts';
// @ts-expect-error — Svelte component has no declaration file
import DecisionPanel from './DecisionPanel.svelte';

const INTENT = 'registry.example/records@sha256:' + 'b'.repeat(64);

async function settle() {
  for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); }
  flushSync();
}

function op(status: Record<string, unknown> = {}) {
  return { metadata: { namespace: 'prod', name: 'op1' }, spec: { stage: 'pay' }, status: { phase: 'Held', plan: { floor: { decision: 'approve' } }, ...status } };
}

async function render(props: Record<string, unknown>) {
  loadSession();
  await settle();
  const target = document.createElement('div');
  document.body.appendChild(target);
  const decided = vi.fn();
  const c = mount(DecisionPanel, { target, props: { onDecided: decided, ...props } });
  await settle();
  return { target, decided, destroy: () => { unmount(c); target.remove(); } };
}

const q = (v: { target: HTMLElement }, id: string) => document.querySelector(`[data-testid="${id}"]`) as HTMLButtonElement;
// Approve through the confirm dialog, then close it: the page hears of the decision on close.
async function approve(v: { target: HTMLElement }) {
  q(v, 'decide-approve').click();
  await settle();
  q(v, 'confirm-go').click();
  await settle();
  [...document.querySelectorAll<HTMLButtonElement>('[data-testid="confirm-action"] button')].find((b) => b.textContent === 'Close')!.click();
  await settle();
}

const shared = { mode: 'shared', login: true, signedIn: true, caller: { user: 'erin', groups: [] } };

describe('DecisionPanel', () => {
  beforeEach(() => { fns.session.mockReset(); fns.decide.mockReset(); fns.audit.mockReset(); fns.audit.mockResolvedValue({ events: [] }); sessionStorage.clear(); });

  it('says the recorder signs the decision when the server says so', async () => {
    fns.session.mockResolvedValue(shared);
    fns.decide.mockResolvedValue({ approval: 'op1-a1', signing: 'recorder' });
    const v = await render({ op: op(), actions: ['approve'] });
    await approve(v);
    expect(v.decided).toHaveBeenCalledWith('Approve recorded as op1-a1. The recorder signs it for you into the registry, and the promoter acts once it is there.');
    v.destroy();
  });

  it('keeps the plain line when the Stage keeps no records', async () => {
    fns.session.mockResolvedValue(shared);
    fns.decide.mockResolvedValue({ approval: 'op1-a1' });
    const v = await render({ op: op(), actions: ['approve'] });
    await approve(v);
    expect(v.decided).toHaveBeenCalledWith('Approve recorded as op1-a1. The promoter acts on it shortly.');
    v.destroy();
  });

  it('keeps the kubeconfig command on a local dashboard, intent record or not', async () => {
    // The --intent form needs --trust and --signers, which a copied line cannot carry.
    fns.session.mockResolvedValue({ mode: 'local', login: false, signedIn: true });
    for (const o of [op({ intentRecord: { digest: 'sha256:x', ref: INTENT } }), op()]) {
      const v = await render({ op: o });
      expect(v.target.textContent).toContain('pacto delivery approve -n prod op1 --decision approve');
      expect(v.target.textContent).not.toContain('--intent');
      v.destroy();
    }
  });

  it('decides through ConfirmAction: nothing is sent before Confirm, then a signed receipt', async () => {
    fns.session.mockResolvedValue(shared);
    fns.decide.mockResolvedValue({ approval: 'op1-a1' });
    const v = await render({ op: op(), actions: ['approve'] });
    q(v, 'decide-approve').click();
    await settle();
    const dlg = document.querySelector('[data-testid="confirm-action"]')!;
    expect(dlg.textContent).toContain('goes to prod/pay now');
    expect(fns.decide).not.toHaveBeenCalled();
    q(v, 'confirm-go').click();
    await settle();
    expect(fns.decide).toHaveBeenCalledWith('prod', 'op1', 'approve', '');
    expect(q(v, 'confirm-receipt').textContent).toContain('cannot undo');
    expect(q(v, 'confirm-receipt').textContent).toContain('op1-a1');
    expect(v.decided).not.toHaveBeenCalled();
    v.destroy();
  });

  it('says an agent tried to approve and was refused, from the Audit log', async () => {
    fns.session.mockResolvedValue(shared);
    const refused = { action: 'refused', code: 'AgentsMayNotApprove', subject: 'sha256:w2', actor: 'agent:refunds-agent on behalf of alice@acme.io', digest: 'sha256:r', time: '2026-11-29T09:43:00Z' };
    fns.audit.mockResolvedValue({ events: [refused] });
    const held = { ...op(), metadata: { namespace: 'production', name: 'op1' }, spec: { stage: 'refunds-worker', params: { to: 'oci://demo.pacto.local/refunds-worker@sha256:w2' } } };
    const v = await render({ op: held, stage: { service: { name: 'refunds-worker' } } });
    expect(fns.audit).toHaveBeenCalledWith({ object: ['refunds-worker'], action: ['refused'], limit: 10 });
    const line = document.querySelector('[data-testid="decision-agent-refused"]')!;
    expect(line.textContent).toBe('An agent tried to approve: refused with AgentsMayNotApprove; a person approves production.');
    expect(line.querySelector('span')!.getAttribute('title')).toBe('refunds-agent');
    v.destroy();
    fns.audit.mockResolvedValue({ events: [{ ...refused, subject: 'sha256:other' }] });
    const w = await render({ op: held, stage: { service: { name: 'refunds-worker' } } });
    expect(document.querySelector('[data-testid="decision-agent-refused"]')).toBeNull();
    w.destroy();
  });
});
