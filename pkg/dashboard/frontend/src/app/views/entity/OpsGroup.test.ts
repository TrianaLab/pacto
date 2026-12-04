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

describe('the day-2 operations dialog', () => {
  it('offers the service\'s Stages in other environments and acts in the one picked', async () => {
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [{ service: 'payments', environment: 'prod', namespace: 'payments', stage: 'payments-prod' }, { service: 'other', environment: 'production', namespace: 'o', stage: 'o-prod' }] } as never);
    const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
    apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
    apps.push(mount(OpsGroup, { target: g, props: { svc: 'payments' } }));
    flushSync();
    g.querySelector<HTMLButtonElement>('[data-op^="break-glass|"]')!.click();
    await settle();
    const dlg = document.querySelector('[role=dialog]')!;
    expect(dlg.textContent).toContain('Pacto sees no Stage of payments in production; pick one of its Stages');
    const sel = dlg.querySelector<HTMLSelectElement>('select[data-opf=stage]')!;
    expect([...sel.options].map((o) => o.textContent)).toEqual(['choose a Stage', 'prod: payments/payments-prod']);
    sel.value = '0'; sel.dispatchEvent(new Event('change', { bubbles: true }));
    flushSync();
    expect(dlg.querySelector('h2')!.textContent).toBe('Break-glass payments in prod');
    expect(dlg.textContent).toContain('payments/payments-prod');
  });
});
