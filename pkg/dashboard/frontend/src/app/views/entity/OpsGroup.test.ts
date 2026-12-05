// A day-2 dialog reads the service's Stage in its environment; when the service has Stages only in other environments
// (a Stage named prod, the operations group asking for production), it offers them instead of saying no Stage while the
// page lists them (contracts-32).
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import OpsGroup from './OpsGroup.svelte';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

const frame = () => { const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(OpsGroup, { target: g, props: { svc: 'payments' } }));
  flushSync(); return g; };
const envs = (rows: { environment: string; stage: string; offers?: unknown[] }[], tiers: Record<string, string> = {}) =>
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environmentTiers: tiers, environments: [...rows.map((r) => ({ service: 'payments', namespace: 'payments', offers: [], ...r })), { service: 'other', environment: 'production', namespace: 'o', stage: 'o-prod' }] } as never);

describe('the day-2 operations dialog', () => {
  it('acts in the service\'s one Stage when it has none in production, and asks for an approval there', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    frame().querySelector<HTMLButtonElement>('[data-op^="break-glass|"]')!.click();
    await settle();
    const dlg = document.querySelector('[role=dialog]')!;
    expect(dlg.querySelector('h2')!.textContent).toBe('Break-glass payments in prod');
    expect(dlg.textContent).toContain('payments/payments-prod');
    expect(dlg.querySelector('select[data-opf=stage]')).toBeNull();
    expect(dlg.querySelector('select[data-opf=role]')).toBeNull();
    expect([...dlg.querySelectorAll('.actions .btn.primary')].map((b) => b.textContent)).toEqual(['Request approval']);
  });

  it('opens the operation ?op= names once, to ask again after a request is withdrawn (M13c2)', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    location.hash = '#/services/payments?op=restart';
    frame();
    await settle();
    expect(document.querySelector('[role=dialog] h2')!.textContent).toBe('Restart payments in prod');
    location.hash = '';
  });

  it('picks the prod-tier Stage among several and offers the rest only when none fits', async () => {
    envs([{ environment: 'test', stage: 'payments-test' }, { environment: 'prod', stage: 'payments-prod' }], { prod: 'prod', test: 'test' });
    frame().querySelector<HTMLButtonElement>('[data-op^="restart|"]')!.click();
    await settle();
    expect(document.querySelector('[role=dialog] h2')!.textContent).toBe('Restart payments in prod');
  });

  it('offers the Stages to pick from when several fit no environment it can tell', async () => {
    envs([{ environment: 'dev', stage: 'payments-dev' }, { environment: 'qa', stage: 'payments-qa' }]);
    frame().querySelector<HTMLButtonElement>('[data-op^="restart|"]')!.click();
    await settle();
    const dlg = document.querySelector('[role=dialog]')!;
    const sel = dlg.querySelector<HTMLSelectElement>('select[data-opf=stage]')!;
    expect([...sel.options].map((o) => o.textContent)).toEqual(['choose a Stage', 'dev: payments/payments-dev', 'qa: payments/payments-qa']);
    sel.value = '1'; sel.dispatchEvent(new Event('change', { bubbles: true }));
    flushSync();
    expect(dlg.querySelector('h2')!.textContent).toBe('Restart payments in qa');
  });

  it('plans and proposes on its one confirm, and rolls back the change the Stage runs through its undo', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod', offers: [{ action: 'undo', available: true, operation: 'op-7', reason: '' }] }], { prod: 'prod' });
    const undo = vi.spyOn(api, 'deliveryUndo').mockResolvedValue({ kind: 'rollback', note: '', operation: 'payments/op-7', plan: { type: 'delivery.pacto.trianalab.io/rollback', intentDigest: 'sha256:i', predicted: 'Approve' } } as never);
    const propose = vi.spyOn(api, 'deliveryPropose').mockResolvedValue({} as never);
    frame().querySelector<HTMLButtonElement>('[data-op^="rollback|"]')!.click();
    await settle();
    document.querySelector<HTMLButtonElement>('[role=dialog] .actions .btn.primary')!.click();
    await settle();
    expect(undo).toHaveBeenCalledWith('payments', 'op-7', 'payments-prod');
    expect(propose).toHaveBeenCalledWith(expect.objectContaining({ namespace: 'payments', stage: 'payments-prod', undoes: 'op-7', intentDigest: 'sha256:i' }));
  });

  it('keeps a refused plan in the dialog and proposes nothing', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ intentDigest: 'sha256:x', predicted: 'Rejected', verdicts: [{ gate: 'policy', result: 'Fail', message: 'no' }] } as never);
    const propose = vi.spyOn(api, 'deliveryPropose').mockResolvedValue({} as never);
    frame().querySelector<HTMLButtonElement>('[data-op^="restart|"]')!.click();
    await settle();
    document.querySelector<HTMLButtonElement>('[role=dialog] .actions .btn.primary')!.click();
    await settle();
    expect(propose).not.toHaveBeenCalled();
    expect(document.querySelector('[role=dialog]')!.textContent).toContain('policy gate');
  });
});
