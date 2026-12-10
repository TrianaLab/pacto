// A service's Contract changes: filtered by the address's kind, each change with when its revision reached a Stage, and
// a partial read says a change it does not list is unknown.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import SvcChangeLog from './SvcChangeLog.svelte';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

const detail = { entity: { kind: 'service', key: 'payments', label: 'payments' }, service: { changes: { completeness: 'partial', count: 3, total: 3, truncated: false, gaps: 0, times: 'read', items: [
  { kind: 'owner', change: 'changed', from: 'team:team/payments', to: 'team:payments-team', provenance: 'declared', source: 'contract', revision: { key: 'r2', version: '2.1.0' } },
  { kind: 'dependency', subject: 'orders', change: 'added', to: '^1.0.0', provenance: 'declared', source: 'contract', revision: { key: 'r3', version: '3.0.0' }, reached: [{ at: '2026-12-09T15:15:00Z', environment: 'test', stage: 'payments' }] },
  { kind: 'owner', change: 'present', to: 'team:team/payments', provenance: 'declared', source: 'contract', revision: { key: 'r1', version: '1.0.0' } },
] } } };

describe('Contract changes', () => {
  it('opens on the kind the address names and reads with the reached times', async () => {
    const read = vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue(detail as never);
    app = mount(SvcChangeLog, { target: document.body, props: { svc: { key: 'payments', name: 'payments' }, kind: 'owner' } });
    await settle();
    expect(read).toHaveBeenCalledWith('service', 'payments', { reached: true });
    expect([...document.querySelectorAll('.t1')].map((x) => x.textContent)).toEqual(['owner: team:team/payments → team:payments-team', 'owner: team:team/payments']);
    expect(document.body.textContent).toContain('a change it does not list is unknown');
  });

  it('reads nothing until it is opened, then lists every kind with when it reached a Stage', async () => {
    const read = vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue(detail as never);
    app = mount(SvcChangeLog, { target: document.body, props: { svc: { key: 'payments', name: 'payments' } } });
    await settle();
    expect(read).not.toHaveBeenCalled();
    const fold = document.querySelector<HTMLDetailsElement>('details')!;
    fold.open = true; fold.dispatchEvent(new Event('toggle'));
    await settle();
    expect(document.querySelectorAll('.t1')).toHaveLength(3);
    expect(document.querySelector('[data-tour="service-change-reached"]')!.textContent).toMatch(/^reached test 2026-12-09/);
  });
});
